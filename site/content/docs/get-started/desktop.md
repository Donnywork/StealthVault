---
title: Get started with the desktop app
description: Open StealthVault, create and back up an account, receive test ETH, and review your first Sepolia transfer in the window.
weight: 25
---

You can create an account, back it up and display a receiving QR code offline. To send a transfer, you’ll also need StealthVault Wallet in Chrome and enough Sepolia test ETH to cover the amount and the fee. Use a fresh test account.

## Open the desktop window

With a downloaded package, open **StealthVault.app** from Applications on macOS, **svault.exe** from its extracted folder on Windows, or **StealthVault** from the Linux applications menu. [Downloads and system requirements](/download/)

If you built from source, open the binary from the output folder printed by the build. On macOS or Linux, the example output path gives this command.

```sh
"$HOME/stealthvault/svault"
```

On Windows, double-click **svault.exe** in that folder. The window opens with an amber **Test money only · not real** strip. **Welcome to StealthVault** means the selected file is new. **Welcome back** means StealthVault found an existing file and needs its password.

## Create an account and save a backup

1. On **Welcome to StealthVault**, enter a new password of at least 8 characters, enter it again, then choose **Create my first account**. Enter passwords directly in the window.
2. On **Home**, find **My main account**. Choose **Receive** to view its full address. **Copy** beside the address copies it. The **$0.00 · Testnet** beneath the account name is its dollar value on Sepolia. **More** shows the tokens you hold, including balances held only in private addresses.
3. Choose **Settings → Backup → Choose a folder**. Pick another drive or an existing sync folder. Check the saved filename and time. Keep the vault password where you can recover it.
4. Leave **Update after every change** selected, or turn it off and use **Back up now** yourself. **Change folder** saves a copy to a different place. [Verify and restore a backup](../guides/history-and-backups.md)

In **Settings → Appearance**, choose **Match this computer**, **Light**, or **Dark**. Match this computer follows changes to the system theme. The preference applies immediately and is remembered on this computer the next time you open the app.

## Connect a new Chrome wallet

For a release with two Chrome ZIPs, new users choose the regular **Chrome Extension** ZIP and load its extracted folder in Chrome. Unlock the matching desktop app. Choose **Connect StealthVault desktop** on the Chrome welcome screen. Choose **Get addresses from desktop vault** and allow the intended accounts on the desktop. Select one address and create the password for the browser wallet. The wallet opens on Ethereum Sepolia.

For a wallet already set up with 0.1.0, download **Legacy-Upgrade**, close Chrome, replace the files inside the original unpacked folder, then reopen the same profile. Keep the extension installed so its wallet storage and password survive. Source and legacy builds use Chrome’s first-use permission prompt. If the wallet offers **Restart wallet**, use it once, then choose **Get addresses from desktop vault** again. If asked to set up the host, copy the extension ID shown in Chrome into the desktop’s **Browser wallet** page. The regular ZIP from a release with both downloads connects automatically. On a computer paired to an earlier wallet, choose **Browser wallet → Set up again → Connect release wallet** and select which accounts to share. On the 0.1.0 prerelease, desktop accounts are added from **Accounts → Add account → StealthVault** after initial browser wallet setup.

## Receive Sepolia test ETH

1. On your account card, choose **Receive**. With a private profile already set up, choose **Normal address** for an ordinary Sepolia transfer.
2. Scan the QR or choose **Copy address**. Compare the full address with the one on the sender’s screen, including the bold groups at the start and end.
3. Send a small amount of Sepolia test ETH to that address. To see its balance in Chrome, open **Accounts → Add account → StealthVault** in the extension, paste the public address, give it a name and choose **Add account**. For an enrolled, shared account the desktop Home card shows reported Sepolia assets and the wallet check-in time. Open **More** for **Ready to spend** at the main address and **In private addresses** from the wallet’s last scan. ETH and USDC use the ordinary balance report. Other tokens come from the wallet’s cached Sepolia portfolio, with its own timestamp. Open a private address to inspect its reported balances and announcement block. Home totals identify how many accounts have reported. Unlock the wallet and enable Sepolia or configure its Sepolia RPC if amounts are unavailable.

For private receiving, choose **Private: Off → Turn on private receiving** on the account card. Back up the updated vault file. On the next Chrome check-in, the shared, enrolled account’s public private-receiving address appears in the extension’s Receive screen. Publishing it on Sepolia is a separate approval. To show the QR locally, choose **Receive → Private address**. A compatible sender scans that QR or copies the full `st:eth:` address. [Stealth payments](../guides/stealth-payments.md)

## Review and send your first transfer

1. In Chrome, select the enrolled StealthVault account. Choose **Send → Sepolia → ETH**, enter the destination and amount, confirm, then choose **Review in desktop vault**.
2. In StealthVault, open the waiting request. Compare the amount, sender, recipient, maximum fee and total. The main review shows every digit of both addresses. Expand **Show all details** for the fee calculation and signing hash.
3. Choose **Don’t send** if anything differs. **Send…** starts a 15-second foreground countdown. **Cancel**, Enter or Escape refuses. **Send now** completes approval early.
4. After **Transaction signed**, return to Chrome and choose **Send signed transaction**. Chrome verifies the signature and broadcasts. Check Activity in Chrome for delivery. Desktop History keeps the signed reply for recovery.
5. For CLI/TUI, first enable **Settings → Security → StealthVault terminal mode** in the extension. Then expand **Use the terminal (CLI/TUI)** in Chrome. Copy the request and paste the signed response there. [Terminal walkthrough](first-transfer.md)

## Connect Chrome to the desktop vault

1. Unlock StealthVault. **Browser wallet** starts On and registers the running app with Chrome when it has a saved or built-in wallet ID. On a fresh 0.1.0 prerelease install, enter the unpacked wallet’s ID as described below. Click the status button at the top (or **Settings → Browser wallet**) to see the switch, last check-in and shared accounts.
2. In StealthVault Wallet, choose **Get addresses from desktop vault**. Allow Chrome’s native messaging permission if prompted. In StealthVault, choose **Review**, tick the accounts you want to share and choose **Allow**. Select and add one of those addresses in Chrome. **Not now** shares nothing. Choose **Ask StealthVault again** when ready.
3. After you add the account, Chrome checks in every 30 seconds, including when the wallet tab is closed. **Browser wallet: On** means the desktop heard from it recently. **Open Chrome** appears after about a minute without contact. Open Chrome again to resume check-ins. **Browser sharing: On** on an account card means you allowed the wallet to see its address. If its balance is missing, the card tells you to open the wallet, add the account, or wait for its Sepolia balance based on Chrome’s latest account list.
4. To change the selection later, click the top status button and change the ticks under **Accounts it can see**. New accounts start unshared. Turning the switch Off prevents browser requests immediately. The switch and your selection are remembered on this computer after locking and restarting. Locking closes the listener. Every payment still needs your approval in StealthVault.

A source build knows the unpacked wallet from the same checkout. If you loaded the wallet from a different folder, open `chrome://extensions`, enable **Developer mode**, and copy the ID for StealthVault Wallet. In the desktop app choose **Browser wallet → Set up again → Other wallet or development build**, enter the ID and choose **Set up browser wallet**. Repeating setup repairs registration after moving the executable. Selecting a different extension ID requires sharing accounts again.

## If you get stuck

| What you see | What to do |
| --- | --- |
| **Welcome back** when you expected a new account | You opened an existing vault file. Use its password. To choose a separate file, set `SVAULT_FILE` to a new file path before launching the desktop app. |
| **Open Chrome** | Keep StealthVault unlocked and click **Get addresses from desktop vault** in Chrome. If Chrome reports that the host is missing or forbidden, [check or reset the Chrome pairing](../reference/troubleshooting.md#chrome-pairing). |
| **This request was stopped** | Read the reason. Check the network and fees in Chrome and prepare a fresh request. |
| **Approved** in the desktop app, but no transfer in Chrome | Recover the reply from History and check Chrome’s Activity before starting another transfer. The desktop records the signature before the browser sends it. |
