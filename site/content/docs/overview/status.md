---
title: Project status
description: What works today, what is next, and where the work is tracked.
weight: 20
---

> [!WARNING] Testnet software
> StealthVault signs only for Ethereum Sepolia. It has not been audited. Use
> fresh test keys and never move real funds into it.

## Works today {#today}

- **The vault** runs on macOS, Linux and Windows. Open `svault` for the desktop window, `svault tui` for the terminal session, or use single commands such as `svault inspect`. [Desktop getting started](../get-started/desktop.md)
- **The extension** adds a *StealthVault* account type to the wallet: it builds
  requests, takes the signed response, verifies it and broadcasts. It also
  sends, discovers and spends Sepolia stealth payments.
- **Desktop review** receives requests from Chrome over a local connection. The vault displays the decoded transaction and returns the signed response after approval. The CLI also accepts a file or a pipe.
- **Desktop 0.1.1** is available as a public Sepolia prerelease for macOS, Windows and Linux. It includes the Chrome wallet for new installations and an in-place upgrade for existing 0.1.0 wallets. [Downloads](/download/)

## Next {#next}

The agreed target design ([DESIGN §17](https://github.com/Donnywork/StealthVault/blob/main/docs/DESIGN.md#17-target-architecture-desktop-gui-cli-and-native-messaging)):

| Change | What you get |
| --- | --- |
| Packaging | A production release still needs Apple Developer ID signing and notarization, Windows publisher signing, and verification of the signed packages. |
| Rename | The desktop app and browser wallet share a name and icon. Existing vault files remain compatible. The legacy default config folder and internal module name are still tracked on the roadmap. |

```mermaid
flowchart LR
  RPC["Ethereum RPC"]
  subgraph CH["Chrome"]
    WC["StealthVault Wallet"]
  end
  NH["native-host relay<br/>no keys"]
  subgraph APP["StealthVault app"]
    IPC["local socket<br/>on/off switch"]
    GUI["window: review + Approve"]
    CORE["signing core"]
  end
  V[("vault file")]
  WC <-->|HTTPS| RPC
  WC <-->|"native messaging"| NH
  NH <-->|"Unix socket, user-only"| IPC
  IPC --> CORE
  GUI --> CORE
  CORE --> V
```

The ordered task list is
[`docs/ROADMAP.md`](https://github.com/Donnywork/StealthVault/blob/main/docs/ROADMAP.md).
