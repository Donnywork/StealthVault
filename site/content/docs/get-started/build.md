---
title: Build from source
description: Build the vault binary and the Chrome extension, then load the extension.
weight: 20
---

Check the [platform requirements](requirements.md) before starting.

1. Clone the repository.

   ```bash
   git clone https://github.com/Donnywork/StealthVault.git
   cd StealthVault
   ```

1. On macOS or Linux, build the vault. `OUT_DIR` is where the `svault` binary and the
   `lvtool` helper go; the directory is created if needed.

   ```bash
   make -C vault build OUT_DIR="$HOME/stealthvault"
   "$HOME/stealthvault/svault" version
   ```

   For Windows, use Git Bash with GNU Make and Python 3.

   ```bash
   make -C vault SHELL=bash build OUT_DIR="$HOME/stealthvault"
   ```

   Launch `svault.exe` from the output folder. On its first run it also creates
   `svault.com` alongside it for terminal commands. Use a writable folder.

   Without `OUT_DIR`, the build asks for a directory in the terminal.
{.steps}

## Build the extension {#build-the-extension}

For the ready-to-use extension ZIP, follow the [Chrome installation steps](/download/#chrome-wallet). To build it yourself, start at the root of the StealthVault checkout.

1. Build the extension.

   ```bash
   cd walletchan
   nvm install && nvm use          # or any Node 23
   corepack enable pnpm
   pnpm install --frozen-lockfile
   pnpm build:extension
   ```

   The unpacked extension is written to `walletchan/apps/extension/build/`.

1. Load it in Chrome. Open `chrome://extensions`, turn on **Developer mode**,
   choose **Load unpacked** and select `walletchan/apps/extension/build`.
   After a rebuild, click the extension's **Reload** icon instead. The desktop build uses Python 3 to derive this checkout’s unpacked Chrome extension ID. It embeds only the ID. Unlock the running vault to register the installed executable. **Browser wallet** starts On. If you previously turned it off, choose **Turn on** on Home. [Connect Chrome to the desktop vault](desktop.md#connect-chrome-to-the-desktop-vault)

1. Open the extension and finish onboarding. The wallet it creates is
   separate from the vault; you will add a vault account to it next.
{.steps}

> [!TIP] Optional checks
> `make vault` runs the vault's formatting, lint, race tests and terminal
> tests; `make extension` type-checks the extension and runs its tests.

## Build a release ZIP {#release-zip}

For releases that use the current packaging workflow, start from a clean
checkout of the exact release commit. Follow the Node and pnpm setup above,
then run these commands from `walletchan/`.

```bash
pnpm zip
ls apps/extension/zip/StealthVault-Wallet-Chrome-Extension-*.zip
```

The default version comes from the repository’s `.release-please-manifest.json`.
The ZIP uses the release ID. The unpacked development build uses a folder ID
and has separate storage. Before comparing two builds, use the same source
commit, toolchain and platform. Check the version in `manifest.json` and the
commit in `SOURCE_CODE.txt` inside the ZIP. CI builds twice on the same runner
and compares SHA-256 digests.

**Historical exception for 0.1.1** — The published Chrome ZIP identifies
[`ac4babd2`](https://github.com/Donnywork/StealthVault/tree/ac4babd2ebfb7b5c2517b2a942afa04fe358ed2d/walletchan)
as its source. Running the original packaging script at that tag keeps
the upstream version `4.4.0`. The published ZIP reports `0.1.1`. Use the
[published checksum](/release/vault-0.1.1/) to verify that historical download.
The current build procedure applies to subsequent releases.

## macOS build settings

The standard `make -C vault build` command applies the macOS settings automatically. It builds both `svault` and `lvtool`. The native release target, `make -C vault release-gui`, uses the same settings, as do the race suite in `make vault` and the native UI check in `make -C vault test-window`. Direct `go build` and `go test` invocations bypass these Makefile settings.

| Setting | Value and purpose |
| --- | --- |
| Minimum macOS | **13.0 (Ventura)** for both Intel and Apple silicon. Go 1.27 requires macOS 13 or later. [Go release notes](https://go.dev/doc/go1.27#darwin) |
| Go and Wails | The vault module requires **Go 1.27.3** or later and pins **Wails v3.1.0**. This build was verified with Go 1.27.4. |
| Apple tools | Install the Xcode Command Line Tools with `xcode-select --install` if needed. They supply Apple Clang, the linker, the SDK and `vtool`. A newer SDK can build for the 13.0 deployment target. |
| C compiler | Make appends `-mmacosx-version-min=13.0` to the Go toolchain’s `CGO_CFLAGS` so native C objects declare the same minimum as Go. |
| Final link | Make passes `-extldflags=-mmacosx-version-min=13.0` through Go’s `-ldflags`. This sets the deployment target for Apple’s linker even though Wails supplies older target flags. |

To check your tools, run `go version`, `xcrun clang --version` and `xcrun --show-sdk-version`. After building with the example output directory, check each executable’s declared minimum.

```bash
xcrun vtool -show-build "$HOME/stealthvault/svault"
xcrun vtool -show-build "$HOME/stealthvault/lvtool"
```

Each should show `platform MACOS` and `minos 13.0`. The `sdk` line reports the SDK used for the build. If an older checkout warns that `go.o` was built for 13.0 but linked for 11.0, update to the revision with these Makefile settings and rerun the build.

Next, [open the desktop app](desktop.md) or [use the terminal for your first transfer](first-transfer.md).
