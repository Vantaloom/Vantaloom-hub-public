"""在 Linux Hub 上校验并原子切换桌面发行目录。"""
import argparse
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import tempfile
from urllib.request import urlopen


def require(condition, message):
    if not condition:
        raise ValueError(message)


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def validate(folder, tag, checksum):
    manifest_path = folder / "release.json"
    require(not folder.is_symlink() and not manifest_path.is_symlink(), "发行目录或清单是软链接")
    require(digest(manifest_path) == checksum, "发行清单摘要不一致")
    manifest = json.loads(manifest_path.read_bytes())
    require("v" + manifest["version"] == tag, "发行版本不符")
    files = manifest["files"]
    require({p.name for p in folder.iterdir()} == set(files) | {"release.json"}, "发行文件缺失或多余")
    for name, expected in files.items():
        path = folder / name
        require(path.is_file() and not path.is_symlink() and digest(path) == expected, f"校验失败 {name}")
        if name.endswith(".sha256"):
            archive = name.removesuffix(".sha256")
            fields = path.read_text(encoding="ascii").split()
            require(archive in files and fields in ([files[archive]], [files[archive], archive]),
                    f"安装包与摘要不符 {archive}")
    require(manifest["targets"], "清单没有桌面平台")
    for target in manifest["targets"]:
        require(re.fullmatch(r"(windows|linux|darwin)-(amd64|arm64)", target), "平台无效")
        seed = f"vantaloom-seed-{target}" + (".zip" if target.startswith("windows-") else ".tar.gz")
        require(seed in files and seed + ".sha256" in files, f"缺少 {seed} 或摘要")
    return set(manifest["targets"])


def switch(root, tag):
    with tempfile.NamedTemporaryFile(dir=root, delete=False) as temp:
        temp.write((tag + "\n").encode())
        temp.flush()
        os.fchmod(temp.fileno(), 0o644)
        os.fsync(temp.fileno())
    os.replace(temp.name, root / "stable")


def check_origin(origin, tag, platforms):
    with urlopen(origin + "/api/downloads/latest", timeout=45) as response:
        info = json.load(response)
    require(set(info["seeds"]) == platforms, "Hub 平台列表不一致")
    if tag == "off":
        return
    require("v" + info["version"] == tag, "Hub 版本不一致")
    for asset in info["seeds"].values():
        require(asset["url"] == f"/releases/{tag}/" + asset["name"], "下载地址不一致")
        with urlopen(origin + asset["url"], timeout=15) as response:
            require(int(response.headers["Content-Length"]) == asset["size"], "下载长度不符")
    for script in ("install.sh", "install.ps1"):
        with urlopen(origin + "/" + script, timeout=15) as response:
            require(tag[1:].encode() in response.read(), "安装脚本版本不一致")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path, help="HUB_RELEASES_DIR")
    parser.add_argument("tag", help="例如 v1.0.1，off 关闭新下载")
    parser.add_argument("--sha256", help="构建机 release.json 的 SHA-256")
    parser.add_argument("--from-tag", required=True, help="当前版本，首次发布填 off")
    parser.add_argument("--origin", default="http://127.0.0.1:9800")
    args = parser.parse_args()
    root, tag = args.root, args.tag
    require(tag == "off" or re.fullmatch(r"v[1-9]\d*\.(0|[1-9]\d*)\.(0|[1-9]\d*)", tag), "版本格式错误")
    with (root / ".publish.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        old = (root / "stable").read_text().strip()
        require(old == args.from_tag, f"当前为 {old}，请重新核对")
        platforms = set()
        if tag != "off":
            final = root / tag
            staging = root / (tag + ".incoming")
            source = final if final.exists() else staging
            platforms = validate(source, tag, args.sha256)
            if source != final:
                staging.rename(final)
        switch(root, tag)
        try:
            check_origin(args.origin.rstrip("/"), tag, platforms)
        except BaseException:
            switch(root, old)
            print(f"验证失败，已恢复 {old}")
            raise
        print(f"Hub 桌面版 {old} -> {tag}")


if __name__ == "__main__":
    main()
