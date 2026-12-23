#!/usr/bin/env python3
"""
WeBook 仓库编码规范与练习目录可选归档脚本：
1. 默认去除全仓库源码文件的 UTF-8 BOM 头（跳过 node_modules / .git）。
2. 传入 --move-examples 时，将根目录下的独立教学实验目录（channel/gin/gorm/sarama 等）归档移入 examples/，并自动修正内部 import 路径。
"""
import argparse
import os
import shutil

DEMO_DIRS = [
    "channel", "context", "cronjob", "es", "gin", "gorm", "grpc",
    "mongo", "opentelemetry", "oss", "sarama", "time", "websocket", "wire",
]
SKIP_DIRS = {".git", "node_modules", ".next", "logs"}

def strip_boms(root: str) -> int:
    count = 0
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = [d for d in dirnames if d not in SKIP_DIRS]
        for fname in filenames:
            fpath = os.path.join(dirpath, fname)
            try:
                with open(fpath, "rb") as f:
                    data = f.read()
                if data.startswith(b"\xef\xbb\xbf"):
                    with open(fpath, "wb") as f:
                        f.write(data[3:])
                    count += 1
            except OSError:
                pass
    return count

def archive_demos(root: str) -> list[str]:
    moved = []
    examples_dir = os.path.join(root, "examples")
    os.makedirs(examples_dir, exist_ok=True)
    for d in DEMO_DIRS:
        src = os.path.join(root, d)
        dst = os.path.join(examples_dir, d)
        if os.path.isdir(src) and not os.path.exists(dst):
            shutil.move(src, dst)
            moved.append(d)
    # 同步修正 wire 练习目录内的自引用包路径
    wire_dir = os.path.join(examples_dir, "wire")
    if os.path.isdir(wire_dir):
        for dirpath, _, filenames in os.walk(wire_dir):
            for fname in filenames:
                if fname.endswith(".go"):
                    p = os.path.join(dirpath, fname)
                    with open(p, "r", encoding="utf-8") as f:
                        c = f.read()
                    nc = c.replace("github.com/webook-project/webook/wire/", "github.com/webook-project/webook/examples/wire/")
                    if nc != c:
                        with open(p, "w", encoding="utf-8") as f:
                            f.write(nc)
    return moved

if __name__ == "__main__":
    parser = argparse.ArgumentParser(description="Clean UTF-8 BOMs and optionally move demo folders to examples/")
    parser.add_argument("--move-examples", action="store_true", help="Move root practice folders into examples/")
    args = parser.parse_args()

    repo_root = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
    bom_fixed = strip_boms(repo_root)
    print(f"[OK] Stripped UTF-8 BOM from {bom_fixed} file(s).")
    if args.move_examples:
        moved_dirs = archive_demos(repo_root)
        print(f"[OK] Moved {len(moved_dirs)} practice folder(s) into examples/: {', '.join(moved_dirs)}")
