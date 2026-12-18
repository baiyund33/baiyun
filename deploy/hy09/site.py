"""既有 nginx-web 宿主机入口。保留其他域名、旧静态资源与原 WS/用户/社交代理。"""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

MARK = b"    # HY-09 market API"
ROUTE = MARK + b"""
    location ~ ^/api/(game-account-info|remark|inquiries|coupons|codes|user-coupons|orders)(/|$) {
        access_log off;
        proxy_pass http://127.0.0.1:13010;
    }

"""

def patch(raw):
    start = b"    server_name im.heiyao.icu;"
    anchor = b"    location /api/user/ {"
    if raw.count(start) != 2 or MARK in raw:
        raise ValueError("unexpected site")
    prefix, block = raw.rsplit(start, 1)
    section = block.split(b"\n}", 1)[0]
    if b"root /usr/share/nginx/html3;" not in section or section.count(anchor) != 1:
        raise ValueError("unexpected site layout")
    return prefix + start + block.replace(anchor, ROUTE + anchor, 1)


def nginx(*args):
    subprocess.run(["docker", "exec", "nginx-web", "nginx", *args], check=True)


def replace_file(path, data):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as f:
        f.write(data)
        os.fchmod(f.fileno(), 0o644)
    os.replace(f.name, path)


def switch(action, release, backup):
    conf = Path("/data/nginx/conf/nginx.conf")
    site = Path("/data/nginx/html3")
    index = site / "index.html"
    baseline = (backup / "nginx.conf").read_bytes()
    updated = patch(baseline)
    old = backup / "index.before"
    new = (release / "site/index.html").read_bytes()
    previous, current = conf.read_bytes(), index.read_bytes()
    if action == "publish":
        if previous != baseline or (old.exists() and old.read_bytes() != current):
            raise ValueError("site changed since backup")
        if not old.exists():
            shutil.copyfile(index, old)
        for asset in (release / "site/assets").iterdir():
            dest = site / "assets" / asset.name
            if not asset.is_file() or not dest.parent.is_dir():
                raise ValueError("unexpected asset")
            data = asset.read_bytes()
            if dest.exists() and dest.read_bytes() != data:
                raise ValueError("asset collision")
            if not dest.exists():
                replace_file(dest, data)
        target, page = updated, new
    else:
        if previous != updated or current != new:
            raise ValueError("refusing to overwrite newer site")
        target, page = baseline, old.read_bytes()
    try:
        # 单文件 bind mount 需保留 inode。Nginx 通过语法检查后才重载。
        conf.write_bytes(target)
        nginx("-t")
        nginx("-s", "reload")
        replace_file(index, page)
    except Exception:
        conf.write_bytes(previous)
        nginx("-t")
        nginx("-s", "reload")
        raise
    print(action, "index sha256", hashlib.sha256(page).hexdigest())


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=("publish", "revert"))
    parser.add_argument("release", type=Path)
    parser.add_argument("backup", type=Path)
    args = parser.parse_args()
    switch(args.action, args.release, args.backup)

