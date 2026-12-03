---
title: How it works
description: The split design, the signing flow, and stealth payments in plain language.
weight: 10
---

Most wallets keep your keys inside the browser, next to every web page you
open. StealthVault splits the wallet in two:

| Half | Runs | Has | Does not have |
| --- | --- | --- | --- |
| **StealthVault Wallet** (Chrome extension) | In the browser | Internet access, live chain data, your public addresses | Private keys |
| **StealthVault** (desktop vault) | On your computer, offline | Private keys, stealth profiles, signing history | Any network code |

> *The browser handles the internet. The vault handles the keys.*

## Who trusts whom {#trust}

Everything that reaches the vault is treated as untrusted input: the
extension, the clipboard, files and pipes. The vault trusts only the bytes it
decodes itself and the person typing at its terminal.

```mermaid
flowchart LR
  subgraph U["Untrusted"]
    WC["Browser extension · web pages · RPC"]
    IN["clipboard · files · pipes"]
  end
  subgraph T["Trusted: the vault"]
    P["strict request parser"] --> S["decode + policy"] --> R["review"]
    TTY["your terminal: password + approval"]
    V[("encrypted vault file<br/>keys · profiles · history")]
    R --> TTY --> V
  end
  WC -->|"JSON request"| P
  IN -->|"JSON request"| P
```

## Signing a transaction {#signing}

Today the two halves exchange one JSON message each way by copy and paste (or
a file). A direct link through Chrome native messaging is planned; see
[Project status](/docs/overview/status/).

```mermaid
sequenceDiagram
  autonumber
  participant W as StealthVault Wallet
  actor U as You
  participant L as Vault (terminal)
  participant F as Vault file
  W->>W: build unsigned EIP-1559 transaction, wrap it in a request
  W-->>U: copy request
  U->>L: paste request
  U->>L: password (once per session)
  L->>F: unlock
  L->>L: decode bytes, apply policy and your fee limits
  L-->>U: review: network, from, to, amount, fees, maximum cost
  U->>L: type the 4-character approval code
  L->>L: sign, then verify its own signature
  L->>F: save the request and response (before showing it)
  L-->>U: signed response, copied to the clipboard
  U->>W: paste response
  W->>W: verify signer and hash, re-check nonce, broadcast
```

Three rules make this safe even if the browser is compromised:

1. **What is shown is what is signed.** The vault re-derives the signing hash
   from the fields it decoded and requires it to match the request's bytes.
   The review contains only those decoded values.
2. **Claims are expectations.** The request names a chain and a sender; the
   vault checks both against the transaction bytes and its own keys.
3. **Only you approve.** Passwords and approval codes come from the terminal,
   never from the request, arguments, environment or standard input. Each
   approval needs a fresh random code.

The extension does the parts that need the internet: it reads the nonce and
fees before building the request, and after signing it checks that the
response matches the request and was signed by the expected address before
broadcasting.

## Stealth payments in plain language {#stealth}

A normal Ethereum address is public: anyone who pays you can see every other
payment you received. A **stealth payment** lands at a brand-new address that
only you can find and spend from.

1. **You publish a meta-address.** The vault creates a *stealth profile* for
   one of your accounts: a spending key and a viewing key. Their public halves
   form a meta-address (`st:eth:0x…`), which you register once in the public
   ERC-6538 registry.
1. **A sender derives a one-time address.** The sender's wallet looks up your
   meta-address, picks a random number, and computes a fresh address from it.
   It sends the funds there and posts a short *announcement* (ERC-5564) so
   you can find it.
1. **Your vault finds the payment.** The extension collects announcements from
   the chain; the vault checks each one with your viewing key. Matching is
   read-only and happens offline.
1. **Your vault spends it.** For each found address the vault derives that
   address's private key from your spending key and the announcement, and
   signs from it like any other account.
{.steps}

```mermaid
sequenceDiagram
  participant S as Sender
  participant C as Sepolia
  participant W as Your extension
  participant V as Your vault
  V->>W: meta-address (public)
  W->>C: register meta-address (signed by the vault)
  S->>C: look up meta-address
  S->>C: pay one-time address + post announcement
  W->>C: fetch announcements
  W->>V: scan request
  V-->>W: matches (address, owning account)
  W->>V: spend from the one-time address
  V-->>W: signed transaction
```

Stealth addresses can send ETH, transfer ERC-20 tokens (USDC is recognised;
other tokens are flagged as **UNKNOWN TOKEN**), swap ETH↔USDC on Uniswap V2 and
sign personal messages. See the [stealth payments guide](/docs/guides/stealth-payments/).

## What the vault accepts {#scope}

| Area | Supported today |
| --- | --- |
| Network | Ethereum **Sepolia only** (chain ID 11155111) |
| Transaction type | EIP-1559 only; legacy, EIP-2930, EIP-4844 and EIP-7702 are refused |
| Ordinary accounts | ETH transfers; registering the account's own meta-address; outgoing stealth payments (ETH or token) |
| Stealth addresses | ETH transfers, ERC-20 `transfer`, Uniswap V2 ETH↔USDC swaps and exact USDC approval, `personal_sign` |
| Scanning | Match announcements to the vault's stealth profiles (read-only) |
| Anything else | Refused, with the reason shown |

The full rules are in the [Security](/security/) page and in
[`docs/DESIGN.md`](https://github.com/Donnywork/StealthVault/blob/main/docs/DESIGN.md).
