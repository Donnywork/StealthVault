"""Build a native desktop package. Signing credentials stay in the OS key store."""

import argparse
import hashlib
import json
import os
import plistlib
import re
import shutil
import subprocess
import tarfile
import tempfile
import zipfile
from pathlib import Path

from build_windows import build as build_windows
from build_windows import sign_windows

ROOT = Path(__file__).resolve().parents[1]
APP_ID = "com.donnywork.stealthvault"


def run(*args, **kwargs):
    return subprocess.run(args, check=True, **kwargs)


def setting(name):
    value = os.environ.get(name)
    if not value:
        raise SystemExit(f"Signed packaging requires {name}. See vault/docs/PACKAGING.md.")
    return value


def mac_package(binary, work, dest, version, signed):
    app = work / "StealthVault.app"
    contents = app / "Contents"
    resources = contents / "Resources"
    resources.mkdir(parents=True)
    shutil.copyfile(ROOT / "packaging/StealthVault.icns", resources / "StealthVault.icns")
    shutil.copy2(ROOT / "LICENSE", resources / "LICENSE.txt")
    shutil.copy2(work / "NOTICE.txt", resources / "NOTICE.txt")
    (contents / "MacOS").mkdir()
    shutil.copy2(binary, contents / "MacOS/svault")
    plist = {
        "CFBundleIdentifier": APP_ID,
        "CFBundleName": "StealthVault",
        "CFBundleExecutable": "svault",
        "CFBundlePackageType": "APPL",
        "CFBundleIconFile": "StealthVault.icns",
        "CFBundleShortVersionString": version,
        "CFBundleVersion": version,
        "LSMinimumSystemVersion": "13.0",
        "NSHighResolutionCapable": True,
    }
    (contents / "Info.plist").write_bytes(plistlib.dumps(plist))
    identity = setting("MAC_SIGN_IDENTITY") if signed else "-"
    signing = ["--options", "runtime", "--timestamp"] if signed else []
    run("codesign", "--force", "--sign", identity, *signing, app)
    run("codesign", "--verify", "--strict", "--deep", app)
    if signed:
        profile = setting("MAC_NOTARY_PROFILE")
        submission = work / "submission.zip"
        run("ditto", "-c", "-k", "--keepParent", app, submission)
        reply = run(
            "xcrun",
            "notarytool",
            "submit",
            submission,
            "--keychain-profile",
            profile,
            "--wait",
            "--output-format",
            "json",
            capture_output=True,
        )
        result = json.loads(reply.stdout)
        if result["status"] != "Accepted":
            raise SystemExit(f"Apple notarization {result['id']}: {result['status']}")
        run("xcrun", "stapler", "staple", app)
        run("xcrun", "stapler", "validate", app)
        run("spctl", "--assess", "--type", "execute", app)
    run("ditto", "-c", "-k", "--keepParent", app, dest)


def linux_package(binary, work, dest, version, arch):
    tree = work / "deb"
    for directory in [
        "DEBIAN",
        "usr/bin",
        "usr/share/applications",
        "usr/share/doc/stealthvault",
        "usr/share/icons/hicolor/256x256/apps",
    ]:
        (tree / directory).mkdir(parents=True)
    shutil.copy2(binary, tree / "usr/bin/svault")
    documentation = tree / "usr/share/doc/stealthvault"
    copyright_text = (work / "NOTICE.txt").read_bytes() + b"\n" + (ROOT / "LICENSE").read_bytes()
    (documentation / "copyright").write_bytes(copyright_text)
    shutil.copy2(ROOT / "packaging" / f"{APP_ID}.desktop", tree / "usr/share/applications")
    shutil.copy2(
        ROOT / "internal/gui/web/app-icon.png",
        tree / f"usr/share/icons/hicolor/256x256/apps/{APP_ID}.png",
    )
    # Let dpkg discover the runtime library versions from this executable's ELF imports.
    (work / "debian").mkdir()
    maintainer = "StealthVault maintainers <donnywork@users.noreply.github.com>"
    (work / "debian/control").write_text(
        f"Source: stealthvault\nMaintainer: {maintainer}\n\nPackage: stealthvault\nArchitecture: any\n",
        encoding="utf-8",
    )
    deps = run("dpkg-shlibdeps", "-O", binary, cwd=work, stdout=subprocess.PIPE, text=True)
    depends = deps.stdout.strip().removeprefix("shlibs:Depends=")
    if "libwebkit2gtk-4.1" not in depends:
        raise SystemExit(f"Expected WebKitGTK 4.1 in detected runtime dependencies: {depends}")
    (tree / "DEBIAN/control").write_text(
        f"Package: stealthvault\nVersion: {version}\nArchitecture: {arch}\n"
        f"Maintainer: {maintainer}\nSection: utils\nPriority: optional\nDepends: {depends}\n"
        "Description: Offline Sepolia signing vault with a desktop and terminal interface\n",
        encoding="utf-8",
    )
    run("dpkg-deb", "--root-owner-group", "--build", tree, dest)


def package(version, signed, work, output):
    platform, arch, host, host_arch = subprocess.check_output(
        ["go", "env", "GOOS", "GOARCH", "GOHOSTOS", "GOHOSTARCH"], text=True
    ).splitlines()
    if (platform, arch) != (host, host_arch) or platform not in {"darwin", "windows", "linux"}:
        raise SystemExit("Run packaging on the target OS and architecture.")
    stage = work / "assets"
    stage.mkdir()
    revision = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
    (work / "NOTICE.txt").write_text(
        "StealthVault is distributed under GNU GPL version 3. See the included license.\n"
        f"Source: https://github.com/Donnywork/StealthVault/tree/{revision}\n",
        encoding="utf-8",
    )
    stem = f"StealthVault-{version}-{platform}-{arch}"
    binary_dir = work / f"{platform}-{arch}"
    options = [f"VERSION={version}", f"OUT_DIR={work}"]
    wallet_id = os.environ.get("WALLET_EXTENSION_ID", "")
    if wallet_id and not re.fullmatch("[a-p]{32}", wallet_id):
        raise SystemExit("WALLET_EXTENSION_ID must be the public 32-letter Chrome extension ID.")
    if platform == "windows":
        binary = binary_dir / "svault.exe"
        binary.parent.mkdir()
        thumbprint = setting("WINDOWS_CERT_THUMBPRINT") if signed else None
        build_windows(binary, wallet_id, thumbprint=thumbprint, version=version)
        if signed:
            sign_windows(binary, thumbprint)
        with zipfile.ZipFile(stage / f"{stem}.zip", "w", zipfile.ZIP_DEFLATED) as archive:
            archive.write(binary, "svault.exe")
            archive.write(ROOT / "LICENSE", "LICENSE.txt")
            archive.write(work / "NOTICE.txt", "NOTICE.txt")
    else:
        run("make", "release-gui", *options, cwd=ROOT)
        binary = binary_dir / "svault"
        if platform == "darwin":
            mac_package(binary, work, stage / f"{stem}.zip", version, signed)
        else:
            linux_package(binary, work, stage / f"{stem}.deb", version, arch)
            run("make", "release-nogui", *options, cwd=ROOT)
            with tarfile.open(
                stage / f"svault-nogui-{version}-linux-{arch}.tar.gz", "w:gz"
            ) as archive:
                archive.add(binary_dir / "svault-nogui", arcname="svault-nogui")
                archive.add(ROOT / "LICENSE", arcname="LICENSE.txt")
                archive.add(work / "NOTICE.txt", arcname="NOTICE.txt")
    sums = stage / "SHA256SUMS"
    sums.write_bytes(
        "".join(
            f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.name}\n"
            for p in sorted(stage.iterdir())
        ).encode("ascii")
    )
    if signed and platform == "linux":
        run("gpg", "--armor", "--detach-sign", "--local-user", setting("GPG_SIGN_KEY"), sums)
        run("gpg", "--verify", stage / "SHA256SUMS.asc", sums)
    # Publish the directory only after every build, signing and checksum step succeeded.
    target = output / ("signed" if signed else "candidates") / version / f"{platform}-{arch}"
    target.parent.mkdir(parents=True, exist_ok=True)
    stage.rename(target)
    print(f"Created {target}", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--signed", action="store_true")
    args = parser.parse_args()
    version = os.environ.get("VERSION", "").removeprefix("vault-v")
    if not re.fullmatch(r"(?:0|[1-9][0-9]*)(?:\.(?:0|[1-9][0-9]*)){2}", version):
        parser.error("set VERSION to X.Y.Z or vault-vX.Y.Z")
    output = Path(os.environ.get("OUT_DIR") or "dist").resolve()
    output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=output) as temp:
        package(version, args.signed, Path(temp), output)


if __name__ == "__main__":
    main()
