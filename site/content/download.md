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

StealthVault signs Ethereum Sepolia transactions. Use a fresh test account. The first public desktop release is pending. Test packages are available from GitHub Actions. You can also [build from source](/docs/get-started/build/).

{{< download "stealthvault" >}}

## Open a test package

Sign in to GitHub, open the test build above and choose your platform under **Artifacts**. Extract the downloaded artifact once to find the platform package and its `SHA256SUMS` file. In that directory run `shasum -a 256 -c SHA256SUMS` on macOS or `sha256sum -c SHA256SUMS` on Linux or Git Bash. On Windows you can also compare the output of PowerShell’s `Get-FileHash .\StealthVault-*-windows-amd64.zip -Algorithm SHA256` with the value in the file.

| Computer | Open the vault |
| --- | --- |
| macOS 13+ on Apple silicon | Extract the inner ZIP. Drag **StealthVault.app** to **Applications**, then double-click it. The app runs directly. Moving it before pairing lets Chrome remember its permanent location. The test app has an ad-hoc signature and hasn’t been notarized by Apple. |
| Windows x64 with WebView2 | Extract the inner ZIP to an empty folder you can keep. Double-click **svault.exe**. It creates **svault.com** beside it for terminal commands. The test executable has no Windows publisher signature. |
| Debian or Ubuntu on x86-64 | From the directory containing the package, run `sudo apt install ./StealthVault-*-linux-amd64.deb` with just the selected version in that directory. Open **StealthVault** from the applications menu. APT installs the required GTK and WebKitGTK libraries. |
| Linux x86-64, terminal only | Extract the `svault-nogui-…tar.gz` archive, then run `./svault-nogui tui` in the extracted directory. |

On macOS, terminal users can choose **Tools → Install command-line tool** to create `~/.local/bin/svault`. This step is optional for desktop use.

The checksums above detect download corruption. For a public release, the release notes will identify the signed checksum list. [Release notes](/release/)

## Connect the Chrome wallet

You can open the vault and create an account offline. For browser transfers, build **StealthVault Wallet** from source and choose **Load unpacked** in Chrome. Unlock the vault, open **Browser wallet** and select the accounts you want to share. When using a test package with an unpacked wallet, enter its ID from `chrome://extensions` under **Set up again → Wallet extension ID**. [Build and load the extension](/docs/get-started/build/#build-the-extension) · [Desktop walkthrough](/docs/get-started/desktop/)
