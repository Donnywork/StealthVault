"""Check a packaged executable and its native messaging registration in isolation."""

import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

HOST = "com.donnywork.stealthvault"


def check(binary, version, home):
    env = {
        **os.environ,
        "HOME": str(home),
        "XDG_CONFIG_HOME": str(home / ".config"),
        "LOCALAPPDATA": str(home),
        "XDG_RUNTIME_DIR": str(home),
    }
    for name in ("CHROME_USER_DATA_DIR", "CHROME_CONFIG_HOME"):
        env.pop(name, None)

    def execute(*args, ok=True):
        result = subprocess.run(
            [binary, *args], env=env, capture_output=True, text=True, check=False
        )
        if (result.returncode == 0) != ok:
            raise AssertionError(f"{args}: status {result.returncode}, {result.stderr}")
        return result.stdout.strip()

    if execute("version") != f"svault {version}":
        raise AssertionError("incorrect package version")
    default_id = env.get("WALLET_EXTENSION_ID", "")
    receipt = execute("browser", "install", ok=bool(default_id))
    if default_id and default_id not in receipt:
        raise AssertionError("the packaged wallet ID did not register")
    wallet = "abcdefghijklmnopabcdefghijklmnop"
    execute("browser", "install", wallet)
    execute("browser", "install", "*", ok=False)
    execute("browser", "install")
    if sys.platform == "win32":
        import winreg

        with winreg.OpenKey(winreg.HKEY_CURRENT_USER, windows_key()) as key:
            manifest = Path(winreg.QueryValue(key, None))
        expected = home / "StealthVault/NativeMessagingHosts" / f"{HOST}.json"
    elif sys.platform == "darwin":
        expected = manifest = (
            home / "Library/Application Support/Google/Chrome/NativeMessagingHosts" / f"{HOST}.json"
        )
    else:
        expected = manifest = home / ".config/google-chrome/NativeMessagingHosts" / f"{HOST}.json"
    data = json.loads(manifest.read_bytes())
    if manifest != expected or data["name"] != HOST or data["type"] != "stdio":
        raise AssertionError("wrong host registration")
    if not binary.samefile(data["path"]) or data["allowed_origins"] != [
        f"chrome-extension://{wallet}/"
    ]:
        raise AssertionError("wrong executable or extension in manifest")


def windows_key():
    return rf"Software\Google\Chrome\NativeMessagingHosts\{HOST}"


def main():
    if sys.platform == "win32":
        import winreg

        if os.environ.get("RUNNER_ENVIRONMENT") != "github-hosted":
            raise SystemExit("Windows smoke test needs a disposable hosted runner.")
        try:
            with winreg.OpenKey(winreg.HKEY_CURRENT_USER, windows_key()):
                raise SystemExit("A pre-existing Chrome registration is present.")
        except FileNotFoundError:
            pass
    try:
        with tempfile.TemporaryDirectory() as temp:
            check(Path(sys.argv[1]).resolve(), sys.argv[2], Path(temp).resolve())
    finally:
        if sys.platform == "win32":
            try:
                winreg.DeleteKey(winreg.HKEY_CURRENT_USER, windows_key())
            except FileNotFoundError:
                pass


if __name__ == "__main__":
    main()
