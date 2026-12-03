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

1. Build the vault. `OUT_DIR` is where the `localvault` binary and the
   `lvtool` helper go; the directory is created if needed.

   ```bash
   make -C vault build OUT_DIR="$HOME/stealthvault"
   "$HOME/stealthvault/localvault" version
   ```

   Without `OUT_DIR`, the build asks for a directory in the terminal.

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
   After a rebuild, click the extension's **Reload** icon instead.

1. Open the extension and finish onboarding. The wallet it creates is
   separate from the vault; you will add a vault account to it next.
{.steps}

> [!TIP] Optional checks
> `make vault` runs the vault's formatting, lint, race tests and terminal
> tests; `make extension` type-checks the extension and runs its tests.

Next: [send your first Sepolia transfer](/docs/get-started/first-transfer/).
