---
title: How it works
description: The split design, the signing flow, and stealth payments in plain language.
weight: 10
---

StealthVault splits preparing a transaction from authorizing it.

| Component | What it handles |
| --- | --- |
| **StealthVault Wallet** in Chrome | Uses the selected RPC, reads balances, prepares transactions and broadcasts signatures. It sees the accounts you share. You can also grant a viewing key for private-payment scans. |
| **StealthVault** on your computer | Holds spending keys in the encrypted vault file, decodes the request, displays the review and signs after your approval. |

See the [architecture diagrams](architecture.md) for the components inside each app and the steps they take to complete a private USDC payment.

## Who trusts whom {#trust}

Everything that reaches the vault is treated as untrusted input: the
extension, the clipboard, files and pipes. The vault trusts only the bytes it
decodes itself and your approval in the desktop window or terminal.

```mermaid
flowchart LR
  subgraph U["Untrusted"]
    WC["Browser extension · web pages · RPC"]
    IN["clipboard · files · pipes"]
  end
  subgraph T["Trusted: the vault"]
    P["strict request parser"] --> S["decode + policy"] --> R["review"]
    TTY["your desktop window or terminal"]
    V[("encrypted vault file<br/>keys · profiles · history")]
    R --> TTY --> V
  end
  WC -->|"JSON request"| P
  IN -->|"JSON request"| P
```

## Signing a transaction {#signing}

With **Browser wallet** on, Chrome passes the request to the unlocked vault through a local native messaging host. The extension can also exchange requests manually when you enable terminal mode.

```mermaid
sequenceDiagram
  participant W as Chrome wallet
  participant V as Desktop vault
  actor U as You
  W->>V: Unsigned Sepolia transaction
  V->>V: Decode and check policy and fee limits
  V-->>U: Display amount, addresses, network and maximum fee
  U->>V: Approve the reviewed payment
  V->>V: Sign, verify and save to History
  V-->>W: Signed response
  W->>W: Verify signer, check nonce and broadcast
```

Three rules make this safe even if the browser is compromised:

1. **What is shown is what is signed.** The vault re-derives the signing hash
   from the fields it decoded and requires it to match the request's bytes.
   The review contains only those decoded values.
2. **Claims are expectations.** The request names a chain and a sender; the
   vault checks both against the transaction bytes and its own keys.
3. **Only you approve.** The desktop requires your local approval for each payment. Terminal signing prompts for a fresh code on the controlling terminal.

The extension does the parts that need the internet: it reads the nonce and
fees before building the request, and after signing it checks that the
response matches the request and was signed by the expected address before
broadcasting.

## Stealth payments in plain language {#stealth}

A normal Ethereum address is public: anyone who pays you can see every other
payment you received. A **stealth payment** lands at a brand-new address that
your viewing key can recognize and your vault can spend from.

1. **You publish a meta-address.** The vault creates a *stealth profile* for
   one of your accounts: a spending key and a viewing key. Their public halves
   form a meta-address (`st:eth:0x…`), which you register once in the public
   ERC-6538 registry.
1. **A sender derives a one-time address.** The sender's wallet looks up your
   meta-address, picks a random number, and computes a fresh address from it.
   It sends the funds there and posts a short *announcement* (ERC-5564) so
   you can find it.
1. **You discover the payment.** Chrome reads announcements from Sepolia. You can match them in the offline vault or grant Chrome viewing access for this account so it can scan while the desktop app is closed.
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
  alt Scan in the vault
    W->>V: scan request
    V-->>W: matches (address, owning account)
  else Browser scanning allowed
    W->>W: match with the granted account viewing key
  end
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
