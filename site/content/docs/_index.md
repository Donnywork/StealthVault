---
title: Docs
description: Understand StealthVault, set it up on Sepolia, and look up exact behaviour.
type: docs
icon: fa-solid fa-book
sidebar_root_for: self
sidebar_root_link_self: true
menus:
  main:
    identifier: docs
    weight: 10
cascade:
  type: docs
  footer_style: slim
---

StealthVault keeps Ethereum keys in an offline program on your computer. Its
browser extension, **StealthVault Wallet**, builds transactions and talks to
the network; the vault decodes each one, shows what it will sign, and signs
only after you approve.

- [Overview](/docs/overview/) — What StealthVault is, how the two halves work together, and what is finished.
- [Get started](/docs/get-started/) — Build both apps and send your first Sepolia transfer.
- [Guides](/docs/guides/) — The terminal session, single commands, stealth payments, backups and fee limits.
- [Reference](/docs/reference/) — Commands, exit codes, the request format, the vault file, FAQ and troubleshooting.
{.cards}

> [!NOTE] Names in this release
> The vault's command is `svault` (formerly `localvault`) and its vault-file
> variable is `SVAULT_FILE`. The desktop vault was called **LocalVault** and
> the extension is based on **WalletChan**; until their rename is finished,
> the extension's screens and some vault messages still say *WalletChan* and
> *LocalVault*. These docs use the names you will actually see.
