---
title: Stealth payments
description: Register a meta-address, send to one, find incoming payments and spend them.
weight: 30
---

Stealth payments let someone pay you at a one-time address that only your
vault can find and spend. The ideas are explained in
[How it works](/docs/overview/how-it-works/#stealth); this guide walks through
the screens. Everything runs on Sepolia.

> [!NOTE]
> The extension needs a Sepolia RPC URL for stealth features. Set it under
> **Receive → Network → Enable Stealth network**.

## 1. Create a stealth profile {#profile}

In the unlocked vault session:

1. `stealth`, then `init`, then the account number. The vault creates a
   spending key and a viewing key for that account and prints its
   meta-address, `st:eth:0x…`.
1. Copy the vault file now. The profile exists only in the vault file; an
   older backup does not contain it.
{.steps}

`stealth show` prints the meta-address again. Each account has at most one
profile.

## 2. Register the meta-address {#register}

Registration publishes the link between your ordinary address and your
meta-address in the ERC-6538 registry, so senders can look it up.

1. Add the account to the extension (**Accounts → Add account → StealthVault**)
   and fund it with enough Sepolia ETH for the registration fee.
1. Open **Receive**. Paste the meta-address into **StealthVault meta-address**
   and click **Prepare registration**, then **Copy request**.
1. In the vault, `sign` and paste. The review shows the action *Register
   stealth meta-address*, your full meta-address and zero ETH value. The vault
   re-derives the meta-address from its own profile and refuses a mismatch.
1. Paste the response into **Response from StealthVault** and click **Verify and
   broadcast**. The extension tracks the transaction until Sepolia finalizes
   it and then shows **Registered**.
{.steps}

## 3. Send a stealth payment {#send}

Any funded account in the extension can pay a registered recipient.

1. **Send → Send stealth payment**. Paste the recipient's ordinary address
   or meta-address and check the meta-address the extension shows.
1. Choose ETH or a token, enter the amount and click **Review private
   payment**. A payment has two steps (ETH) or three (token: ETH for gas, the
   token transfer, then the announcement).
1. For a vault sender, sign each step in the vault. The review names the step
   (`Signing this step: 1 of 2 …`), the one-time recipient, the private amount,
   the announcer contract and the maximum fees for all steps. The vault
   rebuilds the announcement byte for byte and refuses any difference.
{.steps}

## 4. Find incoming payments {#scan}

1. On the recipient account, open **Receive → Scan → Scan now**. The
   extension fetches announcements from finalized blocks.
1. **Copy scan request**. In the vault: `stealth`, `scan`, paste.
1. The vault checks every announcement against every profile in the file and
   prints the matches. Nothing is written to the vault. The JSON response is
   copied to the clipboard.
1. Paste it into **Scan → Response from StealthVault** and choose **Apply
   matches**. Found addresses appear under **Assets → Stealth addresses**.
{.steps}

If nothing matches, compare the one-time address on the sender's payment with
the `stealthAddress` values in the request, and make sure you opened the vault
that holds the recipient's profile.

## 5. Spend from a stealth address {#spend}

Open a found address and use **Send**, **Swap** or **Sign** as with a normal
account. The vault derives the address's key from the profile and the
announcement, checks it produces the requested sender, and shows
`Ownership: From a stealth address of account 0x…` in the review.

| Action | Notes |
| --- | --- |
| Send ETH | Gas ceiling of 245 520 on top of your own limit |
| Send tokens | USDC shown in 6 decimals; any other token is shown as **UNKNOWN TOKEN** in the review and the prompt |
| Swap | Uniswap V2 ETH↔USDC only; the review shows input, minimum output, beneficiary (always the sender) and deadline. Selling USDC may first need an exact allowance. |
| Sign message | `personal_sign`, shown line by line; the signature is kept for the session only, not in history |

> [!WARNING] Linking addresses
> Sending from a stealth address to one of your own vault accounts publicly
> links the two. The review warns when it happens.
