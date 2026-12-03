---
title: Project status
description: What works today, what is next, and where the work is tracked.
weight: 20
---

> [!WARNING] Testnet software
> StealthVault signs only for Ethereum Sepolia. It has not been audited. Use
> fresh test keys and never move real funds into it.

## Works today {#today}

- **The vault** runs on macOS and Linux as a terminal session (`svault tui`) and as single commands (`svault sign`, `inspect`, `verify`, …).
- **The extension** adds a *StealthVault* account type to the wallet: it builds
  requests, takes the signed response, verifies it and broadcasts. It also
  sends, discovers and spends Sepolia stealth payments.
- **The link** between them is copy and paste, a file or a pipe.
- Both apps are built from source; there are no installers or store listing
  yet.

## Next {#next}

The agreed target design ([DESIGN §17](https://github.com/Donnywork/StealthVault/blob/main/docs/DESIGN.md#17-target-architecture-desktop-gui-cli-and-native-messaging)):

| Change | What you get |
| --- | --- |
| Desktop app (Wails, HTML/TypeScript) | Unlock, a request queue, review and one-click approval, history and settings in a window. The terminal session and commands stay. |
| Native messaging link | The extension sends requests straight to the running app through a keyless relay and a local Unix socket. No copy and paste, still no network. A switch in the app turns listening on and off. |
| Windows support | Windows ports of the terminal and file-locking code; a Windows CI runner. |
| Packaging | Signed installers per OS with published checksums; `svault browser install` registers the link with Chrome. |
| Rename | The remaining *LocalVault* wording in vault messages, the default `LocalVault/` folder and the extension icons. The command (`svault`) and the extension name are done. Existing vault files keep working. |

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
