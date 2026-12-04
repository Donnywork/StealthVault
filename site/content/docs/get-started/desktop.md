---
title: Get started with the desktop app
description: Open StealthVault, create and back up an account, receive test ETH, and review your first Sepolia transfer in the window.
weight: 25
---

You can create an account, back it up and display a receiving QR code offline. To send a transfer, you’ll also need StealthVault Wallet in Chrome and enough Sepolia test ETH to cover the amount and the fee. Use a fresh test account.

## Open the desktop window

Build the desktop binary for your operating system. The build guide also covers loading the extension into Chrome. [Requirements](requirements.md) · [Build from source](build.md)

Open the binary from the output folder printed by the build. On macOS or Linux, the example output path gives this command.

```sh
"$HOME/stealthvault/svault"
```

On Windows, double-click **svault.exe** in that folder. The window opens with an amber **Test money only · not real** strip. **Welcome to StealthVault** means the selected file is new. **Welcome back** means StealthVault found an existing file and needs its password.

## Create an account and save a backup

1. On **Welcome to StealthVault**, enter a new password of at least 8 characters, enter it again, then choose **Create my first account**. Enter passwords directly in the window.
2. On **Home**, find **My main account**. Open **More** for its full public address. **Copy** copies that address.
3. Open **Settings → File location and backup** and note the file path. Choose **Lock**, then use Finder, File Explorer or your Linux file manager to copy the `.lvault` file to a backup location you control. Keep the password somewhere you can recover it.
4. Enter your password and choose **Open**. The same account should appear. Make a fresh backup whenever you add an account or create a private address. [History and backups](../guides/history-and-backups.md)

In **Settings → Appearance**, choose **Match this computer**, **Light**, or **Dark**. Match this computer follows changes to the system theme. The preference applies immediately and is remembered on this computer the next time you open the app.

## Receive Sepolia test ETH

1. On your account card, choose **Receive**. With a private profile already set up, choose **Normal address** for an ordinary Sepolia transfer.
2. Scan the QR or choose **Copy address**. Compare the full address with the one on the sender’s screen, including the bold groups at the start and end.
3. Send a small amount of Sepolia test ETH to that address. To see its balance in Chrome, open **Accounts → Add account → StealthVault** in the extension, paste the public address, give it a name and choose **Add account**. Check the balance on Sepolia in the extension.

For private receiving, choose **Private address off → Create private address** on the account card. Back up the updated vault file. Then choose **Receive → Private address**. A compatible sender scans that QR or copies the full `st:eth:` address. [Stealth payments](../guides/stealth-payments.md)

## Review and send your first transfer

1. **In Chrome**, select the StealthVault account you added. Choose **Send**, **Sepolia** and **ETH**, enter a second test account’s address and an amount such as `0.001 ETH`, then confirm to prepare the request. Choose **Copy StealthVault request**.
2. **In StealthVault**, choose **Home → Paste a request**, paste the request you just made and choose **Review request**. Compare the amount, From, To, **Fee, at most** and **Total, at most** with the transfer you intended. **Show all details** includes the decoded transaction and signing hash.
3. Choose **Don’t send** if anything differs. To approve, click **Send…** after it becomes available. You have 15 seconds of foreground time to cancel. **Cancel**, Enter or Escape refuses the transaction. **Send now** completes approval early.
4. Once the window says **Approved**, choose **Copy reply**. **In Chrome**, paste it into **Signed response**, then choose **Send signed transaction**. The extension verifies the reply and broadcasts the transfer. Check **Activity** in Chrome for delivery.
5. **In StealthVault**, open **History** and expand the newest transaction. It contains the locally approved review, transaction hash and signed reply. If you lose the reply before pasting it, use **Copy signed reply** from this record. Choose **Lock** when you finish.

## Connect Chrome to the desktop vault

1. Unlock StealthVault and open **Settings → Browser connection**. Turn on **Accept requests from my browser wallet**. The app registers its current location with Google Chrome for your OS user and shows the registered wallet ID.
2. In StealthVault Wallet, choose **Get addresses from desktop vault**. Allow Chrome’s native messaging permission if prompted. In the desktop window, open **Review** and approve sharing your public addresses. Pick your account in Chrome.
3. For a transfer, choose **Review in desktop vault** in Chrome and review the request in StealthVault. Locking the vault or turning the switch off stops requests and clears account-sharing consent.

A vault built with `make -C vault build` knows the unpacked wallet from the same checkout. If you loaded a wallet from a different folder or downloaded a standalone vault build, copy the **ID** for **StealthVault Wallet** from `chrome://extensions` (enable **Developer mode** to see it). With the connection off, enter the ID under **Wallet extension ID**, then turn the switch on. StealthVault remembers your selection. If you move the executable, turn the switch on from its new location to update Chrome.

## If you get stuck

| What you see | What to do |
| --- | --- |
| **Welcome back** when you expected a new account | You opened an existing vault file. Use its password. To choose a separate file, set `SVAULT_FILE` to a new file path before launching the desktop app. |
| **Waiting for Chrome** | Keep StealthVault unlocked and click **Get addresses from desktop vault** in Chrome. If Chrome reports the host is forbidden, compare the registered wallet ID with the ID in `chrome://extensions`. |
| **This request was stopped** | Read the reason. Check the network and fees in Chrome and prepare a fresh request. |
| **Approved** in the desktop app, but no transfer in Chrome | Recover the reply from History and check Chrome’s Activity before starting another transfer. The desktop records the signature before the browser sends it. |
