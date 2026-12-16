---
title: Vault file
description: How the .lvault file is encrypted and laid out.
weight: 30
---

One `.lvault` file (mode `0600`, at most 128 MiB) holds accounts, stealth
profiles, fee limits and transaction history. The normative byte layout, with a test
vector, is
[`vault/docs/VAULT_FORMAT.md`](https://github.com/Donnywork/StealthVault/blob/main/vault/docs/VAULT_FORMAT.md).

## Keys {#keys}

```mermaid
flowchart LR
  PW["password"] -->|"scrypt N=2^18, r=8, p=1"| KEK["key-encryption key"]
  KEK -->|"AES-256-GCM"| M["master key<br/>random, fixed for the vault's life"]
  M -->|"HKDF-SHA256"| PK["payload key"]
  PK -->|"AES-256-GCM, fresh nonce per save"| PL["payload"]
  M -->|"AES-256-GCM per item"| SEALS["address · private key · stealth profile"]
```

- The password wraps a random master key; changing what is stored never
  re-derives it.
- Each save encrypts the whole snapshot with a fresh nonce and authenticates
  the full header.
- Inside the payload, every address, private key and stealth profile is
  sealed again under the master key, bound to its address. Keys stay sealed
  in memory until one operation needs one.
- The header is checked against the file size before any key derivation, and
  readers cap scrypt cost, so a crafted file cannot demand more than 256 MiB.

## Layout {#layout}

| Part | Contents |
| --- | --- |
| Header, 134 bytes | Magic `LVVAULT\0`, version 1, scrypt parameters, salt, wrapped master key, payload length, snapshot nonce |
| Payload prefix | `maxGas`, `maxFeePerGasGwei`, history high-water ID, account and record counts |
| Account frames | Sealed address, private key and optional stealth profile |
| History frames | ID, signing time, exact request, limits, exact response bytes |

## Locking and saving {#locking}

A session takes an exclusive lock on the file. Saves go to a staged file that
is synced and atomically renamed over the original, so a crash leaves either
the old or the new version. If the file was replaced by someone else since it
was unlocked, the next save is refused.

The stored identifiers (`LVVAULT`, `.lvault`, `localvault/…` labels) keep
their names after the rename to StealthVault, so existing vaults keep working.
