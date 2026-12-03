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
only what it decodes and what you type. This page says what that protects and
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
| Clipboard or keystroke injection approves a request | Approval needs a fresh random code read from the terminal; queued input is flushed before every prompt; a paste with trailing text is refused. |
| Passwords leak through process lists or shell history | Passwords and codes are read from `/dev/tty` with echo off, never from arguments, environment or stdin. |
| A signature is lost after approval | It is saved durably to history before it is shown, copied or written. |
| Stolen vault file | scrypt and AES-256-GCM; the password is needed to read even the addresses. |

## What the vault refuses {#refuses}

The vault fails closed. It refuses unknown or duplicate JSON fields, unknown
methods, non-canonical encodings, every chain except Sepolia, every
transaction type except EIP-1559, access lists, contract creation, calldata
it cannot decode, and fees or gas above your limits. A refusal shows its
reason and produces no output.

## What it cannot protect {#limits}

- **A compromised computer.** Malware running as you can read the terminal,
  log keystrokes or alter what is displayed.
- **Chain state.** The offline vault cannot see nonces, balances or whether a
  recipient is a contract. The extension re-checks the chain and nonce before
  broadcasting.
- **What you approve.** An ordinary Ethereum key has unrestricted authority.
  If you approve a transfer to the wrong address, it is signed.
- **Privacy beyond the protocol.** Stealth payments hide the link between a
  payment and your other addresses, but spending carelessly (for example,
  sending a stealth balance to one of your known accounts) re-links them.

## The no-internet guarantee {#no-internet}

The vault never opens a network connection. Its test suite includes
`TestNoNetworkingPackages`, which fails if the binary links `net/http`,
`crypto/tls`, `net/rpc`, `net/smtp`, `os/exec` or go-ethereum's RPC, client
or peer-to-peer packages. Go's base `net` package is linked, because a
dependency (`google/uuid`) imports it, but no code path dials or listens.

You can check this yourself:

```bash {tab="Run the test"}
cd vault
go test -run TestNoNetworkingPackages -v .
```

```bash {tab="macOS: deny all network"}
nonet() { sandbox-exec -p '(version 1)(allow default)(deny network*)' "$@"; }
nonet ./svault tui     # works exactly as without the sandbox
```

```bash {tab="Linux: no network namespace"}
unshare -rn ./svault tui   # a new user and network namespace with no interfaces
```

The planned desktop window adds a web view, so the release process adds a
content-security policy that allows only embedded content, a source test that
our code never opens a TCP or UDP socket, and a recorded check with `lsof -i`
or `ss -p` that the running app has no network sockets. The only socket it
will ever open is a user-only local Unix socket for the extension link.

## Reporting a problem {#report}

Please report security issues privately through
[GitHub security advisories](https://github.com/Donnywork/StealthVault/security/advisories/new)
rather than a public issue.
