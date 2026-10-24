#!/usr/bin/env python3
"""服务器多账号只读HTTP压测。标准库登录与预检，wrk产生负载，不写业务数据。"""

import argparse
import concurrent.futures
import datetime
import getpass
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import threading
import urllib.error
import urllib.parse
import urllib.request


ALLOWED_PATHS = {
    "/api/social/friends?page=1&pageSize=20",
    "/api/social/groups?limit=20",
    "/api/im/conversations?limit=20",
}


class BenchError(Exception):
    pass


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def arguments(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--users", type=int, default=100, help="默认100个已有账号")
    parser.add_argument("--prefix", default="wsbench")
    parser.add_argument("--first", type=int, default=1, help="默认从0001开始，至少补齐4位")
    parser.add_argument("--accounts", type=Path, help="可选已有WS JSON清单，替代生成的账号范围")
    parser.add_argument("--login-api", default="http://127.0.0.1:8888")
    parser.add_argument("--api", default="http://127.0.0.1:8889")
    parser.add_argument("--path", default="/api/social/friends?page=1&pageSize=20")
    parser.add_argument("--levels", default="20,30,50", help="递增总并发，不乘账号数")
    parser.add_argument("--duration", type=int, default=120, help="每档秒数，1至3600")
    parser.add_argument("--threads", type=int, default=2, help="wrk线程数，1至16且不大于最小并发")
    parser.add_argument("--timeout", type=int, default=5, help="登录/预检及wrk超时，单位秒")
    parser.add_argument("--output", type=Path, default=Path(__file__).resolve().parent / "results")
    parser.add_argument("--dry-run", action="store_true", help="仅检查参数，不登录/运行wrk/生成报告")
    args = parser.parse_args(argv)
    for field in ("api", "login_api"):
        value = getattr(args, field).rstrip("/")
        url = urllib.parse.urlsplit(value)
        try:
            port = url.port
        except ValueError:
            raise BenchError("服务端口无效") from None
        if (url.scheme not in ("http", "https") or not url.hostname or url.username is not None
                or url.password is not None or url.query or url.fragment or url.path
                or any(ch.isspace() for ch in value) or port == 0):
            raise BenchError("API地址只允许协议、主机和端口，不含凭据/路径/查询参数")
        setattr(args, field, value)
    if args.path not in ALLOWED_PATHS:
        raise BenchError("只支持好友列表、群列表或最近会话三个固定只读路径")
    if not re.fullmatch(r"\d+(,\d+)*", args.levels):
        raise BenchError("并发档位须用英文逗号分隔，例如20,30,50")
    args.levels = [int(value) for value in args.levels.split(",")]
    if (not 1 <= len(args.levels) <= 8 or args.levels != sorted(set(args.levels))
            or args.levels[0] < 1 or args.levels[-1] > 10000):
        raise BenchError("需要1至8个严格递增的并发档位，每档1至10000")
    if not 1 <= args.threads <= min(16, args.levels[0]):
        raise BenchError("线程数须为1至16且不超过最小并发档位")
    if not 1 <= args.duration <= 3600 or not 1 <= args.timeout <= 60:
        raise BenchError("时长1至3600秒，超时1至60秒")
    if not 2 <= args.users <= 10000 or not 0 <= args.first <= 99999:
        raise BenchError("账号数2至10000，起始编号0至99999")
    if not re.fullmatch(r"[A-Za-z0-9_]{1,16}", args.prefix):
        raise BenchError("账号前缀须为1至16位字母、数字或下划线")
    return args


def accounts_for(args):
    if args.accounts:
        try:
            if args.accounts.stat().st_size > 1024 * 1024:
                raise BenchError("账号清单不能超过1MB")
            raw = json.loads(args.accounts.read_text(encoding="utf-8-sig"))
            entries = raw if isinstance(raw, list) else raw.get("accounts", [])
            if not isinstance(entries, list):
                raise BenchError("accounts必须是账号数组")
            phones = [item if isinstance(item, str) else item.get("phone") for item in entries]
        except (OSError, ValueError, AttributeError, TypeError):
            raise BenchError("无法读取账号JSON，请使用字符串数组或包含accounts的WS清单") from None
    else:
        phones = [f"{args.prefix}{i:04d}" for i in range(args.first, args.first + args.users)]
    if not 2 <= len(phones) <= 10000:
        raise BenchError("实际账号清单必须包含2至10000项")
    if any(not isinstance(p, str) or not p or len(p) > 20 or re.search(r"\s", p) for p in phones):
        raise BenchError("账号必须是1至20字符、不含空白的字符串")
    if len(set(phones)) != len(phones):
        raise BenchError("账号清单存在重复项")
    return phones


def request_json(url, timeout, data=None, token=None):
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    headers = {"Accept": "application/json"}
    if data is not None:
        headers["Content-Type"] = "application/json"
    if token:
        headers["Authorization"] = "Bearer " + token
    request = urllib.request.Request(url, data=None if data is None else json.dumps(data).encode(), headers=headers)
    try:
        with opener.open(request, timeout=timeout) as response:
            if not 200 <= response.status < 300:
                raise BenchError(f"HTTP {response.status}")
            body = response.read((4 << 20) + 1)
            if len(body) > 4 << 20:
                raise BenchError("响应超过4MiB")
            return json.loads(body)
    except urllib.error.HTTPError as error:
        raise BenchError(f"HTTP {error.code}") from None
    except (urllib.error.URLError, TimeoutError, OSError):
        raise BenchError("连接失败、证书错误或超时") from None
    except (ValueError, UnicodeError):
        raise BenchError("响应不是有效JSON") from None


def login_pool(args, phones, password):
    if not password or len(password.encode()) > 72 or re.search(r"\s", password):
        raise BenchError("统一密码须为1至72字节且不含空白")
    stop = threading.Event()
    tokens = [None] * len(phones)
    ids = set()

    def login(index):
        if stop.is_set():
            return None
        try:
            result = request_json(args.login_api + "/api/user/login", args.timeout,
                                  {"phone": phones[index], "password": password})
            user_id, token, expires = result.get("id"), result.get("accessToken"), result.get("accessExpire")
            if (type(user_id) is not int or user_id <= 0 or not isinstance(token, str) or not token
                    or "\n" in token or "\r" in token or type(expires) is not int
                    or expires <= datetime.datetime.now(datetime.timezone.utc).timestamp()):
                raise BenchError("登录身份或令牌有效期无效")
            return user_id, token
        except (BenchError, AttributeError) as error:
            stop.set()
            reason = str(error) if isinstance(error, BenchError) else "登录响应结构无效"
            raise BenchError(f"第{index + 1}个账号登录失败：{reason}；未开始压测") from None

    with concurrent.futures.ThreadPoolExecutor(max_workers=4) as executor:
        futures = {executor.submit(login, i): i for i in range(len(phones))}
        completed = 0
        try:
            for future in concurrent.futures.as_completed(futures):
                result = future.result()
                if result is None:
                    continue
                user_id, token = result
                if user_id in ids:
                    raise BenchError("多个账号登录为同一用户，停止测试")
                ids.add(user_id)
                tokens[futures[future]] = token
                completed += 1
                if completed % 10 == 0 or completed == len(phones):
                    print(f"登录进度：{completed}/{len(phones)}", flush=True)
        except BaseException:
            stop.set()
            for future in futures:
                future.cancel()
            raise
    if not all(tokens):
        raise BenchError("账号未全部登录成功，停止测试")
    return tokens


def run(args):
    phones = accounts_for(args)
    settings = {
        "loginAPI": args.login_api, "api": args.api, "path": args.path,
        "accountMode": "multi", "accountCount": len(phones), "levels": args.levels,
        "durationSeconds": args.duration, "threads": args.threads, "timeoutSeconds": args.timeout,
        "preflightAccounts": 1, "validation": "HTTP status during wrk; JSON only in preflight",
    }
    if args.dry_run:
        print(json.dumps(settings, ensure_ascii=False, indent=2))
        return 0
    wrk = shutil.which("wrk")
    if not wrk:
        raise BenchError("未找到wrk，请先安装：apt-get install -y wrk")
    lua = Path(__file__).with_name("multi-account.lua").resolve()
    if not lua.is_file():
        raise BenchError("缺少同目录multi-account.lua，请上传完整工具目录")
    password = os.environ.get("BAIYUN_HTTP_PASSWORD")
    if password is None:
        password = getpass.getpass("请输入这批账号的统一密码：")
    tokens = login_pool(args, phones, password)
    password = None
    # 仅预检第一个身份：验证200和JSON，不把整个池自动预热为热缓存。
    request_json(args.api + args.path, args.timeout, token=tokens[0])
    print("账号全部登录成功，首账号查询预检通过。", flush=True)
    args.output.mkdir(parents=True, exist_ok=True)
    stamp = datetime.datetime.now(datetime.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    output = Path(tempfile.mkdtemp(prefix=f"multi-{stamp}-", dir=args.output)).resolve()
    report = {"model": "server-wrk-multi-closed-loop", "startedAt": stamp,
              "settings": settings, "status": "running", "results": []}
    summary_path = output / "summary.json"

    def save():
        summary_path.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    save()
    try:
        with tempfile.TemporaryDirectory(prefix="baiyun-http-tokens-") as private:
            token_file = Path(private) / "tokens.txt"
            fd = os.open(token_file, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            with os.fdopen(fd, "w", encoding="utf-8") as file:
                file.write("\n".join(tokens) + "\n")
            tokens = None
            env = dict(os.environ)
            for key in list(env):
                if key.lower() in {"http_proxy", "https_proxy", "all_proxy"} or key == "BAIYUN_HTTP_PASSWORD":
                    env.pop(key)
            env["BAIYUN_HTTP_TOKEN_FILE"] = str(token_file)
            env["BAIYUN_HTTP_THREADS"] = str(args.threads)
            for level in args.levels:
                stage_file = output / f"concurrency-{level}.json"
                env["BAIYUN_HTTP_STAGE_REPORT"] = str(stage_file)
                print(f"\n开始：{len(phones)}账号，总并发{level}，{args.duration}秒", flush=True)
                command = [wrk, f"-t{args.threads}", f"-c{level}", f"-d{args.duration}s",
                           "--timeout", f"{args.timeout}s", "--latency", "-s", str(lua), args.api + args.path]
                completed = subprocess.run(command, env=env, check=False)
                if completed.returncode or not stage_file.is_file():
                    raise BenchError("wrk未正常结束或缺少报告，停止后续档位")
                stage = json.loads(stage_file.read_text(encoding="utf-8"))
                stage["concurrency"] = level
                stage["accountCount"] = len(phones)
                report["results"].append(stage)
                save()
                if stage.get("statuses", {}).get("401", 0):
                    raise BenchError("观察到HTTP401，停止后续档位；当前档位各线程在遇到401后停止")
            has_errors = any(stage.get("non2xx", 0) or stage.get("httpResponses", 0) == 0
                             or any(stage.get("socketErrors", {}).values()) for stage in report["results"])
            report["status"] = "completed_with_errors" if has_errors else "completed"
    except KeyboardInterrupt:
        report["status"] = "stopped"
        print("\n已停止，已完成档位报告保留；未完成档位可能没有完整统计。", flush=True)
    except (BenchError, ValueError, OSError):
        report["status"] = "failed"
        raise
    finally:
        save()
        print(f"\n汇总报告：{summary_path}")
    if report["status"] == "stopped":
        return 130
    return 1 if report["status"] == "completed_with_errors" else 0


def main(argv=None):
    try:
        return run(arguments(argv))
    except BenchError as error:
        print(f"失败：{error}", file=sys.stderr)
        return 1
    except (OSError, ValueError):
        print("失败：文件、参数或工具报告无效，请检查输出目录权限和工具安装。", file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        print("已取消，未开始或未完成压测。", file=sys.stderr)
        return 130


if __name__ == "__main__":
    sys.exit(main())
