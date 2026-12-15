"""Build the companion Chrome ZIP for a StealthVault desktop release."""

import base64
import json
import os
import re
import tempfile
import zipfile
from pathlib import Path

EXTENSION = Path(__file__).resolve().parents[1]
PUBLIC_KEY = EXTENSION.parents[2] / "vault/internal/chromereg/release-public-key.der"


def package(build, dest, version):
    if not re.fullmatch(r"(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}", version):
        raise ValueError("Expected a numeric desktop release such as 0.1.1")
    if not any(map(int, version.split("."))) or max(map(int, version.split("."))) > 65535:
        raise ValueError("Desktop version is outside the Chrome manifest version range")
    manifest = json.loads((build / "manifest.json").read_bytes())
    if "key" in manifest or "nativeMessaging" not in manifest["optional_permissions"]:
        raise ValueError("Expected the unpacked source build")
    manifest["version"] = version
    manifest["key"] = base64.b64encode(PUBLIC_KEY.read_bytes()).decode("ascii")
    manifest["optional_permissions"].remove("nativeMessaging")
    if not manifest["optional_permissions"]:
        del manifest["optional_permissions"]
    manifest["permissions"].append("nativeMessaging")
    notice = (build / "SOURCE_CODE.txt").read_text().split("\n", 1)[1]
    metadata = {
        "manifest.json": (json.dumps(manifest, indent=2) + "\n").encode(),
        "SOURCE_CODE.txt": f"StealthVault Wallet Chrome Extension {version}\n{notice}".encode(),
    }
    dest.mkdir(exist_ok=True)
    target = dest / f"StealthVault-Wallet-Chrome-Extension-{version}.zip"
    with tempfile.TemporaryDirectory(dir=dest) as tmp:
        staged = Path(tmp) / target.name
        with zipfile.ZipFile(staged, "w") as archive:
            for file in sorted(p for p in build.rglob("*") if p.is_file()):
                name = file.relative_to(build).as_posix()
                info = zipfile.ZipInfo(name)
                info.create_system = 3
                info.external_attr = 0o100644 << 16
                archive.writestr(info, metadata[name] if name in metadata else file.read_bytes(),
                                 compress_type=zipfile.ZIP_DEFLATED)
        staged.replace(target)
    return target


if __name__ == "__main__":
    build = EXTENSION / "build"
    tag = os.environ.get("GITHUB_REF", "")
    prefix = "refs/tags/vault-v"
    version = os.environ.get("SVAULT_VERSION")
    if tag.startswith(prefix):
        if version and version != tag[len(prefix):]:
            raise SystemExit("Desktop tag and requested wallet version disagree")
        version = tag[len(prefix):]
    if version is None:
        version = json.loads((EXTENSION.parents[2] / ".release-please-manifest.json").read_bytes())["."]
    package(build, EXTENSION / "zip", version)
