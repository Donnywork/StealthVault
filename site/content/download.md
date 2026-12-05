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

StealthVault 0.1.1 is a public testnet prerelease. Use a fresh Ethereum Sepolia test account. Download your platform’s package under **Assets** on GitHub, or [build from source](/docs/get-started/build/).

{{< download "stealthvault" >}}

## Verify and open your download

Download `SHA256SUMS` from the same release. On macOS, run `shasum -a 256 StealthVault-0.1.1-darwin-arm64.zip`. On Linux, run `sha256sum` followed by your package filename. On Windows, use PowerShell’s `Get-FileHash .\StealthVault-0.1.1-windows-amd64.zip -Algorithm SHA256`. Compare the output with the entry for your file before opening it. The checksum list for this prerelease is unsigned. [Published checksums](/release/vault-0.1.1/)

| Computer | Open the vault |
| --- | --- |
| macOS 13+ on Apple silicon | Extract the ZIP. Drag **StealthVault.app** to **Applications**, then double-click it. Moving it before pairing lets Chrome remember its permanent location. The app has an ad-hoc signature and hasn’t been notarized by Apple. |
| Windows x64 with WebView2 | Extract the ZIP to an empty folder you can keep. Double-click **svault.exe**. It creates **svault.com** beside it for terminal commands. The executable has no Windows publisher signature. |
| Debian or Ubuntu on x86-64 | From the directory containing the package, run `sudo apt install ./StealthVault-*-linux-amd64.deb` with just the selected version in that directory. Open **StealthVault** from the applications menu. APT installs the required GTK and WebKitGTK libraries. |
| Linux x86-64, terminal only | Extract the `svault-nogui-…tar.gz` archive, then run `./svault-nogui tui` in the extracted directory. |

On macOS, terminal users can choose **Tools → Install command-line tool** to create `~/.local/bin/svault`. This step is optional for desktop use.

## Install and connect the Chrome wallet {#chrome-wallet}

### New installation

1. Download the regular Chrome ZIP and compare its digest with the entry in `SHA256SUMS`. [StealthVault Wallet 4.4.0 for Chrome](https://github.com/Donnywork/StealthVault/releases/download/vault-v0.1.1/StealthVault-Wallet-Chrome-Extension-4.4.0.zip)
2. Extract it to a folder you plan to keep. Open `chrome://extensions`, turn on **Developer mode**, choose **Load unpacked** and select the folder containing `manifest.json`.
3. Unlock the desktop app. On the Chrome welcome screen choose **Connect StealthVault desktop**, then **Get addresses from desktop vault**. The app recognizes the regular ZIP automatically. Approve the accounts Chrome can see and choose one in the wallet.

### Upgrade an existing 0.1.0 wallet

Download the **Legacy-Upgrade** ZIP and verify its checksum. Close Chrome, replace the program files inside the original unpacked folder, then reopen the same Chrome profile. Keep the extension installed and use that folder for future legacy upgrades so Chrome preserves the wallet’s accounts, password and permissions. [Legacy-Upgrade ZIP](https://github.com/Donnywork/StealthVault/releases/download/vault-v0.1.1/StealthVault-Wallet-Chrome-Extension-4.4.0-Legacy-Upgrade.zip) · [Desktop walkthrough](/docs/get-started/desktop/)
