---
title: "StealthVault 0.2.1 testnet prerelease"
date: 2026-12-16T17:42:45Z
draft: false
release_url: https://github.com/Donnywork/StealthVault/releases/tag/vault-v0.2.1
---

This Sepolia prerelease pairs the desktop vault and Chrome wallet at version 0.2.1. It improves payment recovery, account scans and desktop backups. [Download and install](/download/)

{{< release-card >}}

## Upgrading from 0.1.1

Update both components together. The new wallet tells the desktop which receiving account to scan. Older desktop versions reject that request.

Close Chrome and replace the extension files in their original unpacked folder. The first scan rechecks the last seven days for each account and keeps previously found payments. Restart older searches from the original block. [Scan and recovery guide](/docs/guides/stealth-payments/)

If you use the folder-based 0.1.0 wallet, keep that installation and its backup. Connect the new release in a separate Chrome profile.

## What changed

- The vault shows each private payment step and rechecks limits before approval.
- The desktop verifies encrypted backup copies and remembers the backup destination across saves.
- The Chrome wallet tracks each receiving account’s scan progress and shows when it last checked a private balance.
- You can recover interrupted payments by sender. The wallet rechecks receipts before retrying or archiving a payment, handles replaced transactions and verifies token withdrawals.

## Verify your download

Compare the SHA-256 digest of each download with the matching entry below or in [SHA256SUMS](https://github.com/Donnywork/StealthVault/releases/download/vault-v0.2.1/SHA256SUMS). The macOS app has an ad hoc signature and no Apple notarization. The Windows executable, Linux packages and checksum list are unsigned.

```checksums {algo="sha256" group="auto"}
3297b18c243e025466ba796b708fba0fd10f175f37d8feb3901c5a98cdc493fb  StealthVault-0.2.1-darwin-arm64.zip
a95693546d5bc428204ccdfdadc3ab825ce00b89b88771e4498aff674a57ec3d  StealthVault-0.2.1-linux-amd64.deb
d7a7c5e66468a918c90df0f4985615c891fb3fc98ea7313827960042115c7b59  StealthVault-0.2.1-windows-amd64.zip
e4a751495bf2670deeee280b50a092fbed38dea7af54c2f1700fc7e471e698b8  StealthVault-Wallet-Chrome-Extension-0.2.1.zip
d5340efc295dae1c3e25f3264cc56eb0b7327cd1a7668f3b3f36d85214ae68f7  svault-nogui-0.2.1-linux-amd64.tar.gz
```
