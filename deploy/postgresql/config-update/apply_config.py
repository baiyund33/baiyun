#!/usr/bin/env python3
"""仅调整已迁移项目的两个RPC配置；标准库运行，不导入或清空数据。"""
import argparse
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import shlex
import shutil
import subprocess
import tempfile

ROOT_KEY = re.compile(r"^([A-Za-z_][A-Za-z0-9_]*):")


def sections(text):
    lines = text.splitlines()
    result = {}
    for i, line in enumerate(lines):
        match = ROOT_KEY.match(line)
        if match:
            key = match.group(1)
            if key in result:
                raise ValueError("YAML存在重复顶层键，请先消除重复配置")
            result[key] = i
    return lines, result


def bounds(lines, found, key):
    start = found[key]
    # 修改器只接受本项目使用的普通块映射；不展开YAML锚点或行内映射。
    if not re.fullmatch(re.escape(key) + r":\s*(?:#.*)?", lines[start]):
        raise ValueError("目标配置段不是普通块映射，停止以免误改")
    end = min((i for i in found.values() if i > start), default=len(lines))
    return start, end


def remove_mysql(text):
    lines, found = sections(text)
    if "Mysql" not in found:
        return text
    start, end = bounds(lines, found, "Mysql")
    # 只去掉紧邻的历史MySQL标题，不删除其他配置说明。
    if start > 0 and lines[start-1].strip() in ("# MySQL 配置", "# MySQL配置"):
        start -= 1
    del lines[start:end]
    return "\n".join(lines) + "\n"


def put_section(text, key, values):
    lines, found = sections(text)
    if key not in found:
        if lines and lines[-1] != "":
            lines.append("")
        lines.append(key + ":")
        start, end = len(lines)-1, len(lines)
    else:
        start, end = bounds(lines, found, key)
    block = lines[start+1:end]
    for field, value in values.items():
        pattern = re.compile(r"^  " + re.escape(field) + r":")
        matches = [i for i, line in enumerate(block) if pattern.match(line)]
        # 拒绝不同缩进或重复字段，不能追加出多个含义不清的同名键。
        any_indent = re.compile(r"^[ \t]+" + re.escape(field) + r":")
        if len(matches) > 1 or any(any_indent.match(line) and not pattern.match(line) for line in block):
            raise ValueError("目标字段缩进或重复项异常，请先核对YAML")
        replacement = "  " + field + ": " + json.dumps(value, ensure_ascii=False)
        if matches:
            block[matches[0]] = replacement
        else:
            while block and not block[-1].strip():
                block.pop()
            block.append(replacement)
    lines[start+1:end] = block
    return "\n".join(lines).rstrip() + "\n"


def transform(text, scope, settings):
    text = remove_mysql(text)
    text = put_section(text, "Postgres", {
        "MaxOpenConns": settings["maxOpenConns"], "DataSource": "",
    })
    text = put_section(text, "ReadCache", {"Prefix": settings["readPrefix"]})
    if scope == "social":
        text = put_section(text, "PermissionCache", {"Prefix": settings["permissionPrefix"]})
    sections(text)
    return text


def parse_dotenv(text):
    values = {}
    for line in text.splitlines():
        key, sep, raw = line.partition("=")
        key = key.strip()
        if not sep or key not in ("BAIYUN_USER_POSTGRES_DSN", "BAIYUN_SOCIAL_POSTGRES_DSN"):
            continue
        if key in values:
            raise ValueError(".env有重复PostgreSQL变量")
        raw = raw.strip()
        if raw.startswith("'") and raw.endswith("'"):
            value = raw[1:-1]
        elif raw.startswith('"'):
            value = json.JSONDecoder().raw_decode(raw)[0]
        else:
            value = raw
        values[key] = value
    return values


def preflight(root, settings):
    # 仅检查本机文件，绝不打印DSN；不连接数据库。
    env = parse_dotenv((root / ".env").read_text(encoding="utf-8-sig"))
    compose = (root / "docker-compose.yml").read_text(encoding="utf-8-sig")
    planned = []
    for scope in ("user", "social"):
        key = "BAIYUN_" + scope.upper() + "_POSTGRES_DSN"
        dsn = env.get(key, "")
        # 这里仅处理本项目已配置的keyword DSN，不转换URL或重写密码。
        parsed = dict(part.split("=", 1) for part in shlex.split(dsn) if "=" in part)
        if (parsed.get("host") != settings["host"] or parsed.get("port") != str(settings["port"])
                or parsed.get("dbname") != settings["database"] or not parsed.get("user")
                or not parsed.get("password")):
            raise ValueError(".env的PG地址、库名或凭据未按迁移目标配置，未输出连接串")
        pattern = r"(?ms)^  " + scope + r"-rpc:\s*\n(.*?)(?=^  [A-Za-z0-9_-]+:|\Z)"
        match = re.search(pattern, compose)
        if not match or not re.search(r"^      - " + key + r"=", match.group(1), re.M):
            raise ValueError("Compose没有给对应RPC传递PG连接变量，请先核对Compose")
        path = root / ("apps/" + scope + "/rpc/etc/" + scope + ".yaml")
        before = path.read_text(encoding="utf-8-sig")
        after = transform(before, scope, settings)
        planned.append((scope, path, before, after))
    return planned


def require_stopped():
    try:
        result = subprocess.run(
            ["docker", "inspect", "--format", "{{.Name}} {{.State.Running}}", "user-rpc", "social-rpc"],
            capture_output=True, text=True, timeout=15,
        )
    except (OSError, subprocess.TimeoutExpired):
        raise ValueError("无法确认RPC停止状态；请在服务器检查Docker") from None
    lines = result.stdout.splitlines()
    if result.returncode or len(lines) != 2 or any(not line.endswith(" false") for line in lines):
        raise ValueError("两个RPC必须先停止；先执行docker compose stop user-rpc social-rpc")


def atomic_write(path, text):
    fd, name = tempfile.mkstemp(prefix=".pg-config-", dir=path.parent)
    try:
        with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as stream:
            stream.write(text)
            stream.flush()
            os.fsync(stream.fileno())
        os.chmod(name, 0o600)
        os.replace(name, path)
    finally:
        if os.path.exists(name):
            os.unlink(name)


def apply(planned, backup_parent):
    changed = [row for row in planned if row[2] != row[3]]
    if not changed:
        return None
    backup_parent.mkdir(parents=True, exist_ok=True)
    stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    backup = Path(tempfile.mkdtemp(prefix="pg-config-" + stamp + "-", dir=backup_parent))
    os.chmod(backup, 0o700)
    for scope, path, before, after in changed:
        shutil.copyfile(path, backup / (scope + ".yaml"))
        os.chmod(backup / (scope + ".yaml"), 0o600)
    written = []
    try:
        for scope, path, before, after in changed:
            atomic_write(path, after)
            written.append((scope, path))
    except Exception:
        restored = True
        for scope, path in written:
            try:
                shutil.copyfile(backup / (scope + ".yaml"), path)
            except Exception:
                restored = False
        message = "写入失败，已恢复修改前文件" if restored else "写入及部分恢复失败，请从备份恢复"
        raise ValueError(message + "；备份目录：" + str(backup)) from None
    return backup


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path("/data/baiyun"))
    modes = parser.add_mutually_exclusive_group(required=True)
    modes.add_argument("--check", action="store_true", help="只读预检")
    modes.add_argument("--apply", action="store_true", help="停止两个RPC后备份并应用")
    args = parser.parse_args()
    try:
        settings = json.loads(Path(__file__).with_name("settings.json").read_text(encoding="utf-8"))
        if settings["maxOpenConns"] != 32:
            raise ValueError("本包固定每RPC32连接，不接受未验证的连接预算")
        root = args.root.resolve()
        planned = preflight(root, settings)
        for scope, path, before, after in planned:
            state = "需要更新" if before != after else "已符合目标"
            print(scope + "-rpc：" + state + "；PG连接变量和Compose传递检查通过")
        print("目标：两个RPC各32连接；共用读缓存前缀；社交权限缓存使用PG前缀。")
        if args.check:
            print("只读预检完成，没有修改文件、停止服务或连接数据库。")
            return 0
        require_stopped()
        backup = apply(planned, root.parent / "baiyun-backups")
        print("配置已更新；备份：" + str(backup) if backup else "配置已是目标状态，无需重复写入。")
        print(".env、Compose和其他配置字段保留；下一步验证Compose并重新创建两个RPC。")
        return 0
    except Exception as exc:
        # 只输出我们自己的脱敏业务错误；第三方解析错误可能含原配置片段。
        if isinstance(exc, ValueError) and not isinstance(exc, json.JSONDecodeError):
            print("停止：" + str(exc))
        else:
            print("停止：配置读取或解析失败，未输出文件内容；请核对路径、权限及文件格式。")
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
