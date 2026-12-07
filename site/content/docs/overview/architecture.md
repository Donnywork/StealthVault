---
title: Architecture
description: How the Chrome wallet, local relay and desktop vault work together to send and find private payments on Sepolia.
weight: 15
---

## Browser extension

StealthVault Wallet uses the Sepolia node you choose to read balances, estimate fees and submit signed transactions. It also fetches public payment notices. By default, the desktop vault checks which notices belong to you. If you grant the extension a viewing key for one account, it can find that account’s payments while the desktop is closed. Spending them still requires your approval in the vault.

```mermaid
flowchart TB
    accTitle: StealthVault Wallet extension architecture
    subgraph Extension["StealthVault Wallet in Chrome"]
        UI["Wallet screens"] --> Pay["Payment preparation<br/>and submission"]
        UI --> Scan["Incoming payment scanner"]
        Pay <-->|Signing requests and replies| Client["Native messaging client"]
        Scan <-->|Vault-assisted matching| Client
    end
    Pay <-->|Fees, transactions and receipts| Node["User-selected Sepolia node"]
    Scan <-->|Finalized announcements| Node
    Client <--> Relay["Local desktop relay"]
```

## Desktop vault

While the vault is unlocked and **Browser wallet** is on, a local relay can deliver requests from Chrome. The vault decodes the transaction bytes, applies its fee limits and shows you the recipient, amount and maximum fee. The desktop window and terminal use the same signer. After you approve, the vault signs and saves the result in its encrypted history before returning it to Chrome.

```mermaid
flowchart TB
    accTitle: Desktop vault components and encrypted storage
    Listener["Local request listener"] --> Session["Vault session"]
    UI["Desktop or terminal interface"] <-->|Review and user decision| Session
    Session --> Check["Transaction decoder<br/>and fee policy"]
    Session --> Match["Stealth address matcher"]
    Session -->|After approval| Sign["Signer and verifier"]
    Match -->|Read viewing profile| Store[("Encrypted vault file")]
    Sign -->|Read keys and save history| Store
```

## One approval for a private USDC payment

A sender paying in USDC can include ETH so the recipient can later pay the network fee to spend those tokens. The extension prepares three transactions for one review. It sends the fee money to the one-time address, transfers USDC there, then posts the public notice the recipient’s wallet uses to find the payment.

```mermaid
sequenceDiagram
    accTitle: Paying a USDC invoice with ETH for the recipient’s fee
    actor P as Payer
    participant E as Extension
    participant R as Local relay
    participant V as Desktop vault
    participant N as Sepolia node
    P->>E: Enter payment
    E->>R: Unsigned plan
    R->>V: Forward over local socket
    V->>P: Show destination, amounts and fee limit
    P->>V: Approve once
    V->>V: Sign, verify and record
    V-->>R: Signed transactions
    R-->>E: Forward reply
    E->>E: Verify all signatures
    loop Each of the three steps
        E->>N: Submit signed transaction
        N-->>E: Return receipt after block inclusion
        E->>E: Check receipt
    end
```

If you decline in the vault, the extension submits nothing. If you approve, the extension checks every signature and waits for each transaction’s receipt before submitting the next. If the USDC arrives but the notice fails, you can retry just the notice. The recipient gets paid once.

To try this flow, follow the [stealth payments guide](../guides/stealth-payments.md).
