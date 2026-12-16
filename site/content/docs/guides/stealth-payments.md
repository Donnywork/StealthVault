---
title: Stealth payments
description: Register a meta-address, send to one, find incoming payments and spend them.
weight: 30
---

A stealth payment arrives at a fresh address that your vault can spend from. Follow the steps below with Sepolia test funds, or watch the desktop vault and Chrome wallet side by side.

## Watch the demo {#demo}

![Send, find and spend private ETH and USDC on Sepolia]({{% ref path="/" outputFormat="html" %}}media/stealthvault_0.1.1_demo.mp4)
{poster="{{% ref path="/" outputFormat="html" %}}media/stealthvault_0.1.1_demo.jpg" width="1920" height="1080" caption="StealthVault 0.1.1 · 2 min 55 sec · on-screen instructions, no audio"}

| Time | In the recording |
| --- | --- |
| 0:00 | Install the desktop app and connect the Chrome wallet |
| 0:44 | Receive and send private ETH |
| 1:10 | Send USDC with ETH to cover the recipient’s gas |
| 1:42 | Find incoming payments |
| 2:07 | Spend from the one-time addresses |

## Send with one desktop approval

With matching desktop and Chrome builds that support payment approval, select **Send → Send stealth payment**, enter the recipient and amount, and choose **Review private payment → Review payment in StealthVault**. On the desktop, compare the one-time recipient, payment amount and maximum network fee. For USDC, the screen also shows how much test ETH you are giving the recipient to move the tokens later.

Choose **Approve payment** once. Leave the Chrome wallet tab open while it sends each step, checks the included receipt and displays **Payment confirmed**. A token payment includes the ETH funding, USDC transfer and payment notice. If it stops, reopen the saved payment and inspect the completed steps before resuming. A new fee or transaction number may require another review. The original 0.1.0 desktop release uses a separate approval for every step.

You can find incoming payments in the vault or grant Chrome viewing access. See [how stealth payments work](/docs/overview/how-it-works/#stealth).

> [!NOTE]
> The extension needs a Sepolia RPC URL for stealth features. Set it under
> **Receive → Network → Enable Stealth network**.

## 1. Create a stealth profile {#profile}

In the desktop window, choose **Private: Off → Turn on private receiving** on the account card, then back up the updated vault. If you use the terminal:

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
   and click **Prepare registration**. For the terminal steps below, enable **Settings → Security → StealthVault terminal mode** in the extension, then expand **Use the terminal (CLI/TUI)** and choose **Copy request**.
1. In the vault, `sign` and paste. The review shows the action *Register
   stealth meta-address*, your full meta-address and zero ETH value. The vault
   re-derives the meta-address from its own profile and refuses a mismatch.
1. Paste the response into **Response from StealthVault** and click **Verify and
   broadcast**. The extension shows **Registered** after the successful transaction appears in a Sepolia block. Discovery scans use finalized announcements.
{.steps}

If registration is still processing, **Receive** continues checking its transaction hash. To spend an existing private payment, open the funded address and choose **Send**. Each address has its own nonce and approval. **Activity** lists pending requests so you can reopen either one. Retrying the registration with its saved signed response uses the original fee.

## 3. Send a stealth payment {#send}

Any funded account in the extension can pay a registered recipient.

1. **Send → Send stealth payment**. Paste the recipient's ordinary address
   or meta-address and check the meta-address the extension shows.
1. Choose ETH or a token, enter the amount and click **Review private
   payment**. A payment has two steps (ETH) or three (token: ETH for gas, the
   token transfer, then the announcement).
1. For a desktop account with a matching wallet version, choose **Review payment in StealthVault**. Check the full recipient, amount, funding and maximum fee, then approve once. Chrome submits each transaction after checking the previous receipt. When the desktop supports only the original signing method, use **Continue with separate approvals**.
{.steps}

In current source builds, changing a gas or fee limit cancels pending
transaction reviews. Request a fresh review and check each step’s warnings,
fees and signing hash. Terminal sessions ask for separate approvals.

### If a payment stays pending

Open the payment in **Activity** and check which steps have confirmed.
If another transaction used the same nonce, choose **Was this transaction
replaced? → Verify nonce and archive**. This option is available in source
builds after 0.1.1. The wallet checks that a finalized transaction
used the nonce and that the original transaction and receipt are both missing.

Archiving checks every submitted step. A transaction that could still settle
keeps the payment open. Activity shows which steps succeeded or reverted
and marks missing transactions **outcome unknown**. Archiving cannot undo a
transfer or cancel a signed transaction. Check the hashes and the recipient’s
balance before paying again.

Current source builds also offer these recovery options.

- **Retry a reverted step.** Wait for Sepolia to finalize the revert. Review
  the total fees and choose **Retry reverted step**. If the original transfer
  succeeded in a replacement block, the wallet updates its receipt and stops.
  Choose **Resume payment** to continue any remaining steps.
- **Stop a failed payment.** Choose **Stop after a revert → Verify all steps
  and archive** to keep the history and free the sender for another payment.
- **An earlier receipt disappeared.** Choose **Check an earlier receipt →
  Verify all steps and archive**. If the wallet can verify that every
  submitted step succeeded, resume the payment instead.
- **Account removed.** Add the same sender again, open the private payment
  screen and check the address and saved hash. **Reconnect payment** lets
  you review the steps without signing or sending. Resolve pending payments
  before removing an account.
- **Missing payment event.** Choose **Missing transfer or announcement
  event? → Verify finalized receipt and archive**. If the expected event
  is absent from a finalized receipt, Activity keeps the hash and marks the
  event unverified.
- **Replaced registration, withdrawal, approval or swap.** In Receive or
  Activity, choose **Verify nonce and archive**. A missing original hash
  stays visible with its outcome unknown once the replacement is finalized.
- **Token transfer unverified.** A mined transaction can lack the expected
  token transfer. Check the recipient’s balance and the transaction hash
  before considering another withdrawal.

## 4. Find incoming payments {#scan}

Registration and sending a private payment each need one block confirmation. A payment with several steps waits for one successful receipt per step. The receiving address can be used as soon as **Registered** appears. Browser scanning becomes available once the registration block finalizes.

**To scan in the extension**, open the account’s **Receive** screen. When it shows **Registered**, tick **Let this wallet scan for private payments**. You can reopen Receive or Scan to see the same code or cancel setup until it expires after five minutes. Match the code shown in the extension and StealthVault, then choose **Allow viewing access** in StealthVault. This gives the extension the ability to recognize this account’s past and future private payments. Spending still requires the vault.

The unlocked browser wallet checks Sepolia in the background about once a minute, even with StealthVault closed. Open **Scan** for the last successful check. Choose **Check now** to check immediately, or **Pause scan** to stop checks and save your place. **Resume scan** continues from the saved block. A failed check shows what to do next. From the desktop, **Find private payments** shows the latest reported block. **Turn off browser scanning** works even with Sepolia disabled and removes the saved viewing key from this extension. Payments already found stay in the account’s activity.

**To scan with the desktop vault:**

1. On the recipient account, open **Receive → Scan → Scan now**. The
   extension reads the latest Sepolia block, then scans newest first through up to 7 days. The cutoff uses block timestamps. Only finalized announcements go to StealthVault. Scan again after a recent payment finalizes.
1. When a batch is ready, check it with the desktop vault. For the terminal, enable **Settings → Security → StealthVault terminal mode** in the extension, then expand **Use the terminal (CLI/TUI)**, copy the scan request, and paste it into `stealth` → `scan`.
1. In source builds after 0.1.1, check the receiving account shown for review.
   The vault checks only that profile. When connecting directly to the desktop
   app, share that account with the wallet first. In terminal mode the vault
   prints the matches and copies the JSON response. The scan leaves the vault
   file unchanged.
1. Paste it into **Scan → Response from StealthVault** and choose **Apply
   matches**. Found addresses appear under **Assets → Stealth addresses**.
{.steps}

Use **Pause scan** to stop after the current batch. **Continue scan** resumes where you left off. A new scan after completion checks newer blocks. To find an older payment, open **Search older payments** and choose **Search from block** or **Search full history**.

**Upgrading from 0.1.1** — Update both components together. Older desktops
reject the new receiving-account field. The first scan checks the last seven
days again for each account and preserves payments already found. Restart any
older search from its original block. Later scans remember each account’s
progress separately.

**Switching vaults** — A paired desktop check-in restarts discovery if the
same account has a different public receiving profile. Saved matches stay
visible. When using only the terminal, choose **Start a new 7-day scan**
after switching profiles, or **Search full history** for older payments.

**Checking a balance** — In current source builds, **Balance checked** under
a stealth address shows the last successful balance read. A recent scan can
still show an older balance. Rechecking an announcement refreshes that
address. With browser scanning enabled, an idle scan checks one address at a
time, starting with the oldest balance at least five minutes old.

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

Some free endpoints accept only ten blocks per log request. A first seven-day scan can take a while. Recent payments appear as soon as they are found. If the provider limits requests, Scan shows when checks can resume and keeps your place across closing and reopening the wallet. You can pause at any time. **Caught up through block** shows where the completed check ended.

On Home, a desktop account shows its Sepolia holdings under Assets. The quantities beneath the portfolio value include the public account and its discovered private addresses. Refresh checks public ETH and test USDC through the Sepolia endpoint you selected. The test coins have a displayed dollar value of zero. If a public balance is unavailable, the wallet identifies amounts known only from private addresses.
