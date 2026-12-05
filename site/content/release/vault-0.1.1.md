---
title: "StealthVault 0.1.1 testnet prerelease"
date: 2026-12-05T12:11:09-05:00
draft: false
release_url: https://github.com/Donnywork/StealthVault/releases/tag/vault-v0.1.1
---

This Sepolia prerelease pairs desktop 0.1.1 with StealthVault Wallet 4.4.0 for Chrome. New installations connect automatically when you unlock the desktop. Choose which accounts to share and approve each payment in the desktop vault. [Download and install](/download/)

{{< release-card >}}

## Private payments

- Approve a private ETH or USDC payment once. For USDC, the review shows the ETH the recipient receives to cover their network fees. Chrome sends the transfers and posts the payment notice.
- The Chrome payment screen gives the desktop approval instructions a full row. You can spend from a funded one-time address while your main account’s registration is pending.
- Scans on rate-limited Sepolia endpoints pause and resume from saved progress.

## Choose your Chrome ZIP

For a new wallet, choose the regular **Chrome Extension** ZIP. To keep an existing 0.1.0 browser wallet, use **Legacy-Upgrade**. Close Chrome, replace the files inside the original unpacked folder, and reopen the same profile with the extension still installed. [Chrome installation and upgrade instructions](/download/#chrome-wallet)

## Verify your download

Compare your package’s SHA-256 digest with the matching entry below. The same six digests are included in the release’s `SHA256SUMS`. The macOS app is ad-hoc signed and lacks Apple notarization. The Windows executable, Linux packages and checksum list are unsigned.

```checksums {algo="sha256" group="auto"}
c11e7ccdb93b3723fe6bf9d3251010d5e61004974102370a956e13a1e764c7e5  StealthVault-0.1.1-darwin-arm64.zip
a1ab290551a73d64261aaa4cdebe2bde378ab863d493119f2e19d352a7f89be4  StealthVault-0.1.1-linux-amd64.deb
81e1c1a01f625b1856458b3f3932c8d95d10cf6d0b9bc894528196b1e9633575  StealthVault-0.1.1-windows-amd64.zip
19b2aeb25447d0f88f335a1e0f68d4938176bdd306e6051cad1f4396fed804cb  StealthVault-Wallet-Chrome-Extension-4.4.0-Legacy-Upgrade.zip
6d480847d69d23660c0827d1d224098a1a3fb03432c0f879cb34a4c086277fbb  StealthVault-Wallet-Chrome-Extension-4.4.0.zip
265bc4eb9d667e4c09d220d614eaadcb02bd0546a6874468005caf329f70e328  svault-nogui-0.1.1-linux-amd64.tar.gz
```
