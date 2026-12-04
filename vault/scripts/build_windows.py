"""Build a GUI-subsystem exe with its matching console launcher embedded."""

import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path


def build(output, wallet_id=""):
    root = Path(__file__).resolve().parents[1]
    env = {**os.environ, "GOOS": "windows", "CGO_ENABLED": "0"}
    version = env.get("VERSION")
    link = "-s -w -H windowsgui"
    if wallet_id:
        link += f" -X github.com/Donnywork/localvault/internal/gui.buildExtensionID={wallet_id}"
    if version:
        link += f" -X main.version={version}"
    with tempfile.TemporaryDirectory() as temp:
        launcher = Path(temp) / "svault.com"
        overlay = Path(temp) / "overlay.json"
        subprocess.run(
            [
                "go",
                "build",
                "-trimpath",
                "-buildvcs=false",
                "-ldflags=-s -w",
                "-o",
                launcher,
                "./cmd/svault-launcher",
            ],
            cwd=root,
            env=env,
            check=True,
        )
        overlay.write_text(json.dumps({"Replace": {str(root / "svault.com"): str(launcher)}}))
        subprocess.run(
            [
                "go",
                "build",
                "-trimpath",
                "-buildvcs=true",
                f"-overlay={overlay}",
                "-tags=production,bundledlauncher",
                f"-ldflags={link}",
                "-o",
                output,
                ".",
            ],
            cwd=root,
            env=env,
            check=True,
        )


if __name__ == "__main__":
    build(Path(sys.argv[1]).resolve(), *sys.argv[2:])
