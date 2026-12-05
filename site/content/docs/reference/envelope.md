---
title: Request format
description: The JSON envelope the extension and the vault exchange.
weight: 20
---

The **envelope** is the only contract between the extension and the vault.
Chrome carries requests over native messaging. Signing and offline-scan requests also support manual copy and paste. The normative specification is
[`vault/docs/ENVELOPE.md`](https://github.com/Donnywork/StealthVault/blob/main/vault/docs/ENVELOPE.md).

```json {title="signTransaction request"}
{"v":1,"id":"b131c05447ebbd5ae51f1f33b90f4281","method":"signTransaction","params":{"chainId":11155111,"from":"0xeD8d1d9b6995297bCEB0D42Ac782d4bF15E4103c","tx":"0x02f283aa36a7808459682f008506fc23ac00825208941111111111111111111111111111111111111111872386f26fc1000080c0"}}
```

## Encoding rules {#encoding}

- One compact UTF-8 JSON object on one line, at most 32 768 bytes.
- `v` is the number `1`; `id` is 1–64 characters of `[A-Za-z0-9_-]` and is
  echoed in the response.
- Byte strings are `0x` hex with an even number of digits; integers are plain
  JSON numbers.
- The vault refuses unknown or duplicate keys at any depth, missing members,
  `null` values, trailing data and invalid UTF-8.

## Methods {#methods}

| Method | Parameters | Result |
| --- | --- | --- |
| `signTransaction` | `chainId`, `from`, `tx` (unsigned EIP-1559 bytes, ≤ 8 KiB); optional `stealth {account, ephemeralPubKey}`, `payment` (2–3 steps), `recipientPublicKey` | `{signedTx, hash}` |
| `personal_sign` | `chainId` (Sepolia), `from`, required `stealth {…}`, `message` (1–4096 bytes, hex) | `{signature}` |
| `stealthScan` | `chainId` (Sepolia), `announcements` (≤ 150 × `{stealthAddress, ephemeralPubKey, viewTag}`) | `{matches: [{account, stealthAddress}]}` |
| `ping`, `getAccounts` | No parameters, native messaging | Readiness or the approved ordinary public addresses |
| `walletAccounts` | `accounts` (saved ordinary StealthVault addresses), native messaging | Optional `shared` accounts and `profiles` with their public private-receiving addresses |
| `walletBalances` | Sepolia chain ID, shared enrolled account, ETH wei and USDC base units (decimal strings), optional portfolio and private scan holdings when supported | `{}`. Updates the in-memory balance on Home |

`chainId` and `from` are expectations the vault cross-checks, never trusted
input. A rejection produces no output at all.

## What the extension checks {#response}

Before broadcasting, the extension requires: the same `id`; a canonical
signed EIP-1559 transaction whose unsigned part is byte-identical to `tx`;
a recovered low-S signer equal to `from`; and `hash = keccak256(signedTx)`.
It then re-checks the chain and nonce. Request and response examples shared
by both test suites will live in
[`fixtures/envelope/`](https://github.com/Donnywork/StealthVault/tree/main/fixtures/envelope)
(ROADMAP P6).
