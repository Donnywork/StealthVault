---
title: First Sepolia transfer with the terminal
description: Create a vault, add its account to the extension, and send 0.001 Sepolia ETH.
weight: 30
---

You will create a vault with one account, add that account's public address
to the extension, and send 0.001 Sepolia ETH to another address. Keep a
terminal and Chrome side by side.

## 1. Create the vault and an account {#vault}

Start the terminal session in the build directory:

```bash
cd "$HOME/stealthvault"
./svault tui -vault "$PWD/personal.lvault"
```

The menu shows `Creating new vault` because the file does not exist yet.

1. Type `unlock`, choose a vault password (at least eight characters) and
   repeat it. The empty vault is saved.
1. Type `new`. The vault generates a key and prints the account address
   (`0x…`). Copy it.
1. Keep the session open. It stays unlocked until you type `lock` or `quit`.
{.steps}

> [!IMPORTANT] Back up now
> In another terminal, `cp personal.lvault 'personal backup.lvault'`. A copy
> of the file is a complete backup; see
> [History and backups](/docs/guides/history-and-backups/).

## 2. Add the account to the extension {#add}

In the extension, open **Accounts → Add account → StealthVault**, paste the
address, give it a name and click **Add account**. The extension stores only
the public address.

Send a little Sepolia ETH to that address from a faucet or another test
account, and wait until it is confirmed.

## 3. Send, review, approve {#send}

1. In the extension, choose **Send**, pick **Sepolia** and **ETH**, enter a
   recipient and `0.001`, and confirm. For this terminal walkthrough, first enable **Settings → Security → StealthVault terminal mode** in the extension. Then expand **Use the terminal (CLI/TUI)** to reveal the request and signed response. For a window-based review choose **Review in desktop vault**. [Desktop walkthrough](desktop.md)

1. Click **Copy StealthVault request**.
1. In the vault session, type `sign`, paste the request and press Enter.
1. Read the review. It is decoded from the transaction bytes, not from what
   the extension claims. Shortened example:

   ```text
   Transaction request (decoded by LocalVault from the request bytes)
     Network:                 Sepolia, chain ID 11155111
     Type:                    EIP-1559 ETH transfer
     From:                    0x…   your vault account
     To:                      0x…   the recipient you entered
     Amount:                  0.001 ETH  (1000000000000000 wei)
     Nonce:                   0
     Gas limit:               25200
     Max fee per gas:         …
     Max network fee:         …
     Max total cost:          …
   ```

1. If everything matches, type the four-character code shown in the prompt.
   To reject, press Enter instead; nothing is signed or saved.
1. The vault saves the signature to its history, prints the signed response
   and copies it to the clipboard. Paste it into box 2 straight away, before
   copying anything else.
1. Click **Send signed transaction**. The extension checks the response
   against the request, then broadcasts. Follow it under **Activity**.
{.steps}

> [!NOTE] Clipboard
> On a local macOS session the vault writes the pasteboard and reads it back,
> reporting `Copied to clipboard`. On Linux, over SSH or in tmux it asks the
> terminal to copy (`Clipboard copy requested`); paste to check. Type `copy`
> to retry or `show` to print the JSON again.

## Where next {#next}

- [The terminal session](/docs/guides/terminal-session/) — every menu command.
- [Stealth payments](/docs/guides/stealth-payments/) — receive at one-time addresses.
- [Gas and fee limits](/docs/guides/fee-limits/) — why a request may be refused.
