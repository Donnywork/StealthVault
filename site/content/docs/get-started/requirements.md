---
title: Requirements
description: Operating system, tools and test funds you need before building.
weight: 10
---

If you use a [desktop test package](/download/), check the desktop and browser rows. The compiler and build tools are for source builds. Building the unpacked Chrome extension still requires Git, Node.js and pnpm.

| Need | Version or note |
| --- | --- |
| Desktop | macOS 13 Ventura or later with WKWebView, Linux with GTK 3 and WebKitGTK 4.1, or Windows with the WebView2 Runtime. Use a graphical session to open the window. |
| Browser | Google Chrome for the wallet extension. You can create the desktop account and display its receiving address offline. |
| Git | Any recent version |
| Go | 1.27.3 or newer, to build the vault |
| Build tools | Make, Python 3 and a POSIX shell. On macOS, install the Xcode Command Line Tools for cgo. On Ubuntu, install `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`. On Windows, use Git Bash, GNU Make, and Python 3 available as `python3` to build the launcher. |
| Node.js and pnpm | Node 23 (see `walletchan/.nvmrc`) and pnpm 10.34.9 through Corepack, to build the extension |
| Sepolia ETH | Only needed to broadcast a transfer. Fund the public receiving address with test ETH for the amount and fee. |

> [!CAUTION] Test keys only
> StealthVault refuses every chain except Sepolia. Do not import a key that
> has ever held real funds.

On macOS and Linux, the terminal test suite (`make check`) also uses Python 3.9+ and pip.
