---
title: "StealthVault 0.1.1 testnet prerelease"
date: 2026-12-05T12:11:09-05:00
draft: false
release_url: https://github.com/Donnywork/StealthVault/releases/tag/vault-v0.1.1
---

This Sepolia prerelease pairs desktop 0.1.1 with StealthVault Wallet 0.1.1 for Chrome. New installations connect automatically when you unlock the desktop. Choose which accounts to share and approve each payment in the desktop vault. [Download and install](/download/)

{{< release-card >}}

## Private payments

[Watch the 0.1.1 demo](/docs/guides/stealth-payments/#demo) to see a private ETH and USDC payment from both the sender’s and recipient’s screens.

- Approve a private ETH or USDC payment once. For USDC, the review shows the ETH the recipient receives to cover their network fees. Chrome sends the transfers and posts the payment notice.
- The Chrome payment screen gives the desktop approval instructions a full row. You can spend from a funded one-time address while your main account’s registration is pending.
- Scans on rate-limited Sepolia endpoints pause and resume from saved progress.

## Install the Chrome wallet

Install the Chrome extension ZIP from this release, unlock desktop 0.1.1 and select the accounts Chrome can see. [Chrome installation instructions](/download/#chrome-wallet)

## Verify your download

Compare your package’s SHA-256 digest with the matching entry below. The same five digests are included in the release’s `SHA256SUMS`. The macOS app is ad-hoc signed and lacks Apple notarization. The Windows executable, Linux packages and checksum list are unsigned.

```checksums {algo="sha256" group="auto"}
c11e7ccdb93b3723fe6bf9d3251010d5e61004974102370a956e13a1e764c7e5  StealthVault-0.1.1-darwin-arm64.zip
a1ab290551a73d64261aaa4cdebe2bde378ab863d493119f2e19d352a7f89be4  StealthVault-0.1.1-linux-amd64.deb
81e1c1a01f625b1856458b3f3932c8d95d10cf6d0b9bc894528196b1e9633575  StealthVault-0.1.1-windows-amd64.zip
f53d7d0e69159ba72db0fe5ae60044157a459bc42eb03d28f969e938253953dd  StealthVault-Wallet-Chrome-Extension-0.1.1.zip
265bc4eb9d667e4c09d220d614eaadcb02bd0546a6874468005caf329f70e328  svault-nogui-0.1.1-linux-amd64.tar.gz
```
