"""Package the Chrome wallet for new installations and in-place legacy upgrades."""

import base64
import json
import tempfile
import zipfile
from pathlib import Path

EXTENSION = Path(__file__).resolve().parents[1]
PUBLIC_KEY = EXTENSION.parents[2] / "vault/internal/chromereg/release-public-key.der"


def package():
    build = EXTENSION / "build"
    original = (build / "manifest.json").read_bytes()
    manifest = json.loads(original)
    if "key" in manifest or "nativeMessaging" not in manifest["optional_permissions"]:
        raise SystemExit("Expected the source wallet to use its folder ID and optional native access.")
    name = f"StealthVault-Wallet-Chrome-Extension-{manifest['version']}"
    manifest["key"] = base64.b64encode(PUBLIC_KEY.read_bytes()).decode("ascii")
    manifest["optional_permissions"].remove("nativeMessaging")
    if not manifest["optional_permissions"]:
        del manifest["optional_permissions"]
    manifest["permissions"].append("nativeMessaging")
    dest = EXTENSION / "zip"
    dest.mkdir(exist_ok=True)
    files = sorted(p for p in build.rglob("*") if p.is_file() and p != build / "manifest.json")
    variants = {name: json.dumps(manifest, indent=2) + "\n", name + "-Legacy-Upgrade": original}
    with tempfile.TemporaryDirectory(dir=dest) as temp:
        for stem, header in variants.items():
            with zipfile.ZipFile(Path(temp) / (stem + ".zip"), "w", zipfile.ZIP_DEFLATED) as archive:
                archive.writestr("manifest.json", header)
                for file in files:
                    archive.write(file, file.relative_to(build))
        for stem in variants:
            archive = Path(temp) / (stem + ".zip")
            archive.replace(dest / archive.name)


if __name__ == "__main__":
    package()
