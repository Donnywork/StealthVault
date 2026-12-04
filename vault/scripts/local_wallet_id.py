"""Print Chrome's unpacked extension ID for the wallet in this checkout."""

import base64
import hashlib
import json
import os
from pathlib import Path


def local_wallet_id():
    wallet = Path(__file__).resolve().parents[2] / "walletchan/apps/extension"
    source = wallet / "public/manifest.json"
    if not source.is_file():
        return ""  # A standalone vault build pairs by ID in the desktop window.
    manifest = json.loads(source.read_text(encoding="utf-8"))
    if key := manifest.get("key"):
        identity = base64.b64decode(key, validate=True)
    else:
        # Chromium GenerateIdForPath hashes the native absolute path. Windows
        # uses UTF-16 code units and capitalizes the drive letter.
        path = str((wallet / "build").resolve())
        if os.name == "nt":
            if path[1:2] == ":":
                path = path[0].upper() + path[1:]
            identity = path.encode("utf-16-le")
        else:
            identity = os.fsencode(path)
    digest = hashlib.sha256(identity).hexdigest()[:32]
    return digest.translate(str.maketrans("0123456789abcdef", "abcdefghijklmnop"))


if __name__ == "__main__":
    print(local_wallet_id())
