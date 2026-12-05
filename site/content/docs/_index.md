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
- [Get started](/docs/get-started/) — Set up the desktop vault and Chrome extension and send your first Sepolia transfer.
- [Guides](/docs/guides/) — The terminal session, single commands, stealth payments, backups and fee limits.
- [Reference](/docs/reference/) — Commands, exit codes, the request format, the vault file, FAQ and troubleshooting.
{.cards}

> [!NOTE] Names in this release
> The desktop vault was called **LocalVault**; its command is now `svault`
> and its vault-file variable `SVAULT_FILE`. StealthVault Wallet is based on
> **WalletChan**. Some vault messages and the default vault folder
> (`LocalVault/`) still use the old name; these docs show what you will
> actually see.
