"""发布同源商城和登录页。先安装带哈希的静态资源，再原子切换入口。"""
import argparse
import fcntl
import hashlib
import os
from pathlib import Path
import re
import tempfile


SITE = Path("/data/nginx/html3")
INDEX = SITE / "index.html"


def replace_file(path, data, mode=0o644):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as staged:
        temp = Path(staged.name)
        try:
            os.fchmod(staged.fileno(), mode)
            staged.write(data)
            staged.flush()
            os.fsync(staged.fileno())
            os.replace(temp, path)
        finally:
            temp.unlink(missing_ok=True)


def switch(action, release, backup, expected):
    before = backup / "index.before"
    page = (release / "site/index.html").read_bytes()
    current = INDEX.read_bytes()
    if action == "revert":
        if current != page:
            raise ValueError("current index differs from this release")
        target = before.read_bytes()
    else:
        if hashlib.sha256(current).hexdigest() != expected:
            raise ValueError("site changed since preflight")
        if before.exists() and before.read_bytes() != current:
            raise ValueError("backup differs from current index")
        if not before.exists():
            replace_file(before, current, 0o600)
        assets = list((release / "site/assets").iterdir())
        referenced = re.findall(rb'(?:src|href)="\./assets/([^"]+)"', page)
        if not referenced or not set(referenced) <= {p.name.encode() for p in assets}:
            raise ValueError("release entry references missing assets")
        for source in assets:
            if source.is_symlink() or not source.is_file():
                raise ValueError("invalid release asset")
            dest = SITE / "assets" / source.name
            data = source.read_bytes()
            if dest.is_symlink() or (dest.exists() and dest.read_bytes() != data):
                raise ValueError(f"asset collision: {source.name}")
            if not dest.exists():
                replace_file(dest, data)
        target = page
    replace_file(INDEX, target)
    print(action, "index sha256", hashlib.sha256(target).hexdigest())


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=("publish", "revert"))
    parser.add_argument("release", type=Path)
    parser.add_argument("backup", type=Path)
    parser.add_argument("--expected", help="SHA-256 from preflight")
    args = parser.parse_args()
    with open(SITE.parent / ".hy10-site.lock", "a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        switch(args.action, args.release, args.backup, args.expected)
