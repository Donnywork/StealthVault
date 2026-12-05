# Package and install StealthVault

The Vault workflow builds a desktop candidate on macOS, Windows and Ubuntu for each relevant PR and each `vault-vX.Y.Z` tag. The workflow artifacts include the package and its SHA-256 checksum. Packages include the vault license and a link to their exact source revision. A candidate lets testers exercise installation. Production distribution additionally requires the release signatures below.

## Install a desktop package

| System | Package | Installation |
| --- | --- | --- |
| macOS 13 or newer | `StealthVault-X.Y.Z-darwin-ARCH.zip` | Extract and move **StealthVault.app** to Applications before opening it or pairing Chrome. Choose **Tools → Install command-line tool** to create `~/.local/bin/svault`. Include that directory in your shell’s PATH to run `svault` by name. |
| Windows with WebView2 | `StealthVault-X.Y.Z-windows-ARCH.zip` | Extract the ZIP to an empty, permanent folder writable by your user. For an upgrade, use a fresh folder so the new release creates its matching launcher. Run `svault.exe` once. It creates `svault.com` alongside it. Use `.\svault.com tui` in PowerShell. |
| Debian or Ubuntu with GTK 3 and WebKitGTK 4.1 | `StealthVault-X.Y.Z-linux-ARCH.deb` | Run `sudo apt install ./StealthVault-X.Y.Z-linux-ARCH.deb`. Open **StealthVault** in the applications menu or run `/usr/bin/svault`. APT checks the runtime library versions required by that build. |
| Linux terminal | `svault-nogui-X.Y.Z-linux-ARCH.tar.gz` | After verification, extract the archive and run `./svault-nogui tui`. This cgo-free build also runs on machines without WebKitGTK. |

Match the architecture in the filename to your computer. CI tests the native architecture of each runner. macOS CI candidates carry a local ad-hoc signature and Windows CI candidates have no publisher signature. Until the project has production certificates, users who require a trusted publisher can [build from source](../README.md#build).

### Connect the Chrome wallet

For a release offering two extension ZIPs, new users choose `StealthVault-Wallet-Chrome-Extension-X.Y.Z.zip`. Extract it to a folder you can keep, then choose **Load unpacked** in Chrome’s developer mode and select the folder containing `manifest.json`. Unlock the matching desktop app and choose **Connect StealthVault desktop → Get addresses from desktop vault** in Chrome. Allow the accounts you want to share. Either product can be installed first. Chrome grants native messaging at installation. The desktop registers the release on unlock when **Browser wallet** is On.

**Upgrading from 0.1.0 or a folder-based build with wallet data?** Choose the ZIP ending in **Legacy-Upgrade** for every update. Close Chrome, replace the extension program files inside the original unpacked folder, and reopen the same Chrome profile. Keep the original folder path and extension entry. Using Chrome’s **Remove** action can delete that wallet’s storage. The updated desktop reuses the existing registration. The old password, saved accounts and permissions stay with their existing ID.

A fresh profile that shares a computer with an earlier pairing can switch using **Browser wallet → Set up again → Connect release wallet**. This selects the normal release ZIP and clears the prior account grants. For custom builds, expand **Other wallet or development build**. A terminal user can run `svault browser install` while the desktop is closed or locked (Windows: `.\svault.com browser install`). An explicit ID selects a different wallet. [Chrome native messaging](https://developer.chrome.com/docs/extensions/develop/concepts/native-messaging)

## Build and verify a candidate

From `vault/`, use the [vault build prerequisites](../README.md#build), Python 3.9+, and the tools for the target OS. Linux additionally needs `dpkg-dev` and the distribution's library metadata. Windows uses Git Bash. On macOS install the Xcode Command Line Tools. Build on the OS and architecture that will run the package.

```sh
make package VERSION=0.0.0
```

The package and `SHA256SUMS` appear in `dist/candidates/0.0.0/<os>-<arch>/`. Set `OUT_DIR` for another staging directory. The GitHub workflow uses the checked-in public release key for both artifacts. A custom distributor can override the desktop default with `WALLET_EXTENSION_ID` and must provide its matching extension. The official ZIP uses ID `chdonllkebcdekknfckbcfldgfhmglaj`. Changing the public key would create a new Chrome storage namespace. It is a routing identity for unpacked builds. Verify the download checksums independently. Use a fresh output directory when rebuilding the same version. Packaging assembles and verifies the files in a temporary directory before publishing the result.

In the extracted workflow artifact directory run `shasum -a 256 -c SHA256SUMS` on macOS or `sha256sum -c SHA256SUMS` on Linux or Git Bash. PowerShell users can compare the digest printed by `Get-FileHash .\StealthVault-X.Y.Z-windows-ARCH.zip -Algorithm SHA256` with its entry. A checksum from the same download detects corruption. A trusted signature on the checksum list establishes its publisher.

After installing, run `svault version`, pair Chrome, and complete the [offline release check](OFFLINE_RELEASE.md) with a disposable Sepolia vault. Record the digest of the exact candidate tested. The PR workflow installs the Debian package, extracts both ZIPs, exercises registration using the packaged executable, and compares the Linux terminal binary with a second build. To reproduce the terminal executable use the same source revision, Go patch version, GOOS, GOARCH, VERSION and WALLET_EXTENSION_ID with `make release-nogui`. It uses `CGO_ENABLED=0`, `-trimpath` and `-buildvcs=false`.

## Application artwork

The original image is `packaging/StealthVault.png`. The macOS bundle references
`StealthVault.icns` in its Info.plist. Debian installs the 256 px PNG in hicolor.
Windows includes the multi-size `StealthVault.ico` as executable resources.
The architecture-specific Go resource objects can be regenerated from
`packaging/appicon.rc` with LLVM on any build machine. From `vault/packaging` run:

```sh
llvm-rc /FO appicon.res appicon.rc
llvm-cvtres /MACHINE:X64 /TIMESTAMP:0 /OUT:../appicon_windows_amd64.syso appicon.res
llvm-cvtres /MACHINE:ARM64 /TIMESTAMP:0 /OUT:../appicon_windows_arm64.syso appicon.res
llvm-cvtres /MACHINE:X86 /TIMESTAMP:0 /OUT:../appicon_windows_386.syso appicon.res
```

The desktop header and window, wallet extension and public WalletConnect icon use the same 256 px PNG. After replacing the extension PNG, run `pnpm --filter @walletchan/extension icons` from `walletchan/` on macOS to update the toolbar sizes and the embedded dapp discovery icon.

## Sign a production release

Build from a clean checkout of the reviewed tag. On each platform run `make package-signed VERSION=vault-vX.Y.Z`. The result goes under `dist/signed/X.Y.Z/<os>-<arch>/`. Only the release tools contact signing services. The distributed vault stays offline.

| Host | Preparation | Checks run by the packaging target |
| --- | --- | --- |
| macOS | Install the Developer ID Application identity in Keychain. Set `MAC_SIGN_IDENTITY` to its public identity name. Use `xcrun notarytool store-credentials PROFILE` interactively and set `MAC_NOTARY_PROFILE` to that profile name. Install Xcode with notarytool and stapler. | Sign the bundle with hardened runtime and secure timestamp, verify the signature, submit it to Apple, require acceptance, staple and validate the ticket, then run Gatekeeper assessment and create the final ZIP. [Apple notarization workflow](https://developer.apple.com/documentation/security/customizing-the-notarization-workflow) |
| Windows | Install the publisher's code-signing certificate in Current User → Personal and put the Windows SDK `signtool.exe` on PATH. Set `WINDOWS_CERT_THUMBPRINT` to the certificate's public SHA-1 thumbprint. | Authenticode-sign and timestamp the console launcher before embedding it. Sign the outer GUI executable and verify both with Windows policy. The file digest and RFC 3161 timestamp use SHA-256. [Microsoft SignTool](https://learn.microsoft.com/en-us/windows/win32/seccrypto/signtool) |
| Debian/Ubuntu | Install GnuPG and provision the release key locally. Set `GPG_SIGN_KEY` to its public fingerprint. GnuPG handles unlock through its agent. | Create and verify `SHA256SUMS.asc` over the Linux package and terminal binary. The Debian package records the runtime dependencies detected from its executable. [Debian package format](https://manpages.debian.org/bookworm/dpkg/dpkg-deb.1.en.html) |

To publish, collect the verified packages in a clean release directory. Check each platform's `SHA256SUMS` against its files. Combine those manifests into one `SHA256SUMS` with one entry per asset and verify it again from the combined directory. Sign that final list with `gpg --armor --detach-sign --local-user "$GPG_SIGN_KEY" SHA256SUMS`. Confirm the release key fingerprint through an independently trusted channel and verify with `gpg --verify SHA256SUMS.asc SHA256SUMS`. Attach the packages, Linux terminal binary, combined manifest and detached signature to the matching GitHub release using the repository's [release workflow](../../README.md#releases). A tag build uploads CI candidates to Actions. Publishing the GitHub release is a separate maintainer action.
