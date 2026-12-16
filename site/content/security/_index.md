---
title: Security
description: What StealthVault protects, what it cannot, and how to check the no-internet claim.
type: docs
icon: fa-solid fa-shield-halved
sidebar_root_for: self
menus:
  main:
    identifier: security
    weight: 20
---

StealthVault moves keys out of the browser into an offline program that trusts
the transaction bytes it decodes and the approval you give in its window or terminal. This page says what that protects and
where its limits are. The full threat model is in
[`docs/DESIGN.md` §2](https://github.com/Donnywork/StealthVault/blob/main/docs/DESIGN.md#2-trust-model-and-invariants).

> [!WARNING]
> StealthVault is testnet software and has not been audited.

## What it protects {#protects}

| Threat | Protection |
| --- | --- |
| A malicious page or compromised extension asks for a harmful transaction | The vault decodes the bytes itself and shows the real recipient, amount and fees. You approve or reject. |
| A request lies about the chain or sender | `chainId` and `from` are checked against the transaction bytes and the vault's keys. |
| The review and the signature disagree | The vault re-derives the signing hash from the decoded fields and refuses a mismatch. |
| Hidden or unusual calldata | Only known operations are decoded; anything else is refused. |
| Fees drained by a careless approval | Your `maxGas` and `maxFeePerGasGwei` limits refuse anything above them. |
| Clipboard or keystroke injection approves a request | In the terminal, approval needs a fresh random code; queued input is flushed before every prompt; a paste with trailing text is refused. |
| Passwords leak through process lists or shell history | The desktop takes the password in its window. The terminal reads passwords from its controlling terminal with echo off. |
| Delivery of a signed transaction fails | Recover the signed response from History. The vault saves it before showing, copying or writing it. |
| Stolen vault file | scrypt and AES-256-GCM; the password is needed to read even the addresses. |

## What the vault refuses {#refuses}

The vault fails closed. It refuses unknown or duplicate JSON fields, unknown
methods, non-canonical encodings, every chain except Sepolia, every
transaction type except EIP-1559, access lists, contract creation, calldata
it cannot decode, and fees or gas above your limits. A refusal shows its
reason and produces no output.

## What it cannot protect {#limits}

Personal-message signatures (`personal_sign`) last only for the current session. History and backups cannot recover them.

- **A compromised computer.** Malware running as you can read the terminal,
  log keystrokes or alter what is displayed.
- **Chain state.** The offline vault cannot see nonces, balances or whether a
  recipient is a contract. The extension re-checks the chain and nonce before
  broadcasting.
- **What you approve.** An ordinary Ethereum key has unrestricted authority.
  If you approve a transfer to the wrong address, it is signed.
- **Privacy beyond the protocol.** The receiving address is fresh for each payment. Public amounts, timing and later transfers can still connect addresses. If you grant Chrome the viewing key, it can recognize this account’s past and future payments. The RPC operator can observe the queries it receives.

## The no-internet guarantee {#no-internet}

The desktop loads its interface from embedded files. Chrome talks to the vault over a user-only local socket. The extension makes the internet requests. The desktop webview’s content security policy restricts what it can load.

From the `vault/` directory, run the source check for the desktop and the dependency check for the terminal-only build.

```sh
go test -run '^(TestOfflineSource|TestNoNetworkingPackages)$' -v .
```

The Vault CI job also exercises the native window and samples the vault and webview helpers for open IP sockets on macOS, Windows and Linux. Before publication, the release checklist repeats the observation on the exact packaged build through an unlock, browser approval and lock. [Offline release check](https://github.com/Donnywork/StealthVault/blob/main/vault/docs/OFFLINE_RELEASE.md)

## Reporting a problem {#report}

Please report security issues privately through
[GitHub security advisories](https://github.com/Donnywork/StealthVault/security/advisories/new)
rather than a public issue.
