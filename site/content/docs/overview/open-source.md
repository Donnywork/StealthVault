---
title: Open source
description: Repository layout, licences and credits.
weight: 30
---

StealthVault is developed in one repository,
[Donnywork/StealthVault](https://github.com/Donnywork/StealthVault).

| Directory | Product | Licence |
| --- | --- | --- |
| `vault/` | StealthVault desktop vault (Go) | GPL-3.0 |
| `walletchan/` | StealthVault Wallet, the Chrome extension | Extension GPL-3.0-only; rest of the workspace MIT |
| `site/` | This website | Content CC BY 4.0 |
| `fixtures/envelope/` | Request and response examples for both apps' tests (planned, ROADMAP P6) | GPL-3.0 |
| `docs/` | Design, roadmap and migration record | GPL-3.0 |

## Credits {#credits}

- **[WalletChan](https://github.com/walletchan/walletchan)** © Apoorv Lathey
  and contributors. StealthVault Wallet is a modified version of WalletChan,
  not an official WalletChan release. Every change is listed with its date in
  [`walletchan/CHANGES.md`](https://github.com/Donnywork/StealthVault/blob/main/walletchan/CHANGES.md).
- **[go-ethereum](https://github.com/ethereum/go-ethereum)** library packages
  (LGPL-3.0) for transaction encoding and secp256k1.
- **[OINK](https://github.com/pgsty/oink)** (Apache-2.0), the Hugo theme of
  this website.
- The stealth-address test vectors come from the public ERC-5564 SDK.

## Contributing {#contributing}

Read
[`AGENTS.md`](https://github.com/Donnywork/StealthVault/blob/main/AGENTS.md)
and the workflow section of the
[README](https://github.com/Donnywork/StealthVault#workflow) before opening a
pull request. Every page on this site has an **Edit this page** link.
