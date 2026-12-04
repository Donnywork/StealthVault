---
title: Build from source
description: Build the vault binary and the Chrome extension, then load the extension.
weight: 20
---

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

1. To use Chrome for a transfer, build the extension. You can already open the desktop app after step 2.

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
   After a rebuild, click the extension's **Reload** icon instead.

1. Open the extension and finish onboarding. The wallet it creates is
   separate from the vault; you will add a vault account to it next.
{.steps}

> [!TIP] Optional checks
> `make vault` runs the vault's formatting, lint, race tests and terminal
> tests; `make extension` type-checks the extension and runs its tests.

Next, [open the desktop app](desktop.md) or [use the terminal for your first transfer](first-transfer.md).
