---
title: Download StealthVault
description: Get the Sepolia desktop vault for your computer and connect it to the Chrome wallet.
type: docs
menus:
  main:
    identifier: download
    weight: 5
    params:
      icon: fa-solid fa-download
---

StealthVault 0.1.0 is a public testnet prerelease. Use a fresh Ethereum Sepolia test account. Download your platform’s package under **Assets** on GitHub, or [build from source](/docs/get-started/build/).

{{< download "stealthvault" >}}

## Verify and open your download

Download `SHA256SUMS` from the same release. On macOS, run `shasum -a 256 StealthVault-0.1.0-darwin-arm64.zip`. On Linux, run `sha256sum` followed by your package filename. On Windows, use PowerShell’s `Get-FileHash .\StealthVault-0.1.0-windows-amd64.zip -Algorithm SHA256`. Compare the output with the entry for your file before opening it. The checksum list for this prerelease is unsigned. [Published checksums](/release/vault-0.1.0/)

| Computer | Open the vault |
| --- | --- |
| macOS 13+ on Apple silicon | Extract the ZIP. Drag **StealthVault.app** to **Applications**, then double-click it. Moving it before pairing lets Chrome remember its permanent location. The app has an ad-hoc signature and hasn’t been notarized by Apple. |
| Windows x64 with WebView2 | Extract the ZIP to an empty folder you can keep. Double-click **svault.exe**. It creates **svault.com** beside it for terminal commands. The executable has no Windows publisher signature. |
| Debian or Ubuntu on x86-64 | From the directory containing the package, run `sudo apt install ./StealthVault-*-linux-amd64.deb` with just the selected version in that directory. Open **StealthVault** from the applications menu. APT installs the required GTK and WebKitGTK libraries. |
| Linux x86-64, terminal only | Extract the `svault-nogui-…tar.gz` archive, then run `./svault-nogui tui` in the extracted directory. |

On macOS, terminal users can choose **Tools → Install command-line tool** to create `~/.local/bin/svault`. This step is optional for desktop use.

## Install and connect the Chrome wallet {#chrome-wallet}

1. Download the [StealthVault Wallet 4.4.0 ZIP for Chrome](https://github.com/Donnywork/StealthVault/releases/download/vault-v0.1.0/StealthVault-Wallet-Chrome-Extension-4.4.0.zip) from the same prerelease as the desktop app. Compare its SHA-256 digest with the entry in `SHA256SUMS`.
2. Extract it to a folder you plan to keep. In Chrome, open `chrome://extensions`, turn on **Developer mode**, and click **Load unpacked**. Select the extracted folder containing `manifest.json`.
3. Copy the ID on the **StealthVault Wallet** card. Unlock the desktop app, open **Browser wallet → Set up again → Wallet extension ID**, paste the ID and choose **Set up browser wallet**. In Chrome, click **Get addresses from desktop vault** and approve the accounts you want to share in StealthVault.

Chrome uses the folder path to identify this unpacked wallet. For an update, replace the files in the same folder and click **Reload** on the wallet card. Moving to another folder creates a separate extension with its own storage and ID. [Build and load the extension](/docs/get-started/build/#build-the-extension) · [Desktop walkthrough](/docs/get-started/desktop/)
