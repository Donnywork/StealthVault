---
title: Troubleshooting
description: Messages you may see and what to do about them.
weight: 50
---

| You see | Meaning and fix |
| --- | --- |
| `Vault is in use` | Another session holds the file. Type `lock` or `quit` there. |
| A `REFUSED:` line in the review | Policy or your fee limits stop this request; nothing can be approved. Read the reason. For a gas or fee limit, see [Gas and fee limits](/docs/guides/fee-limits/). |
| Paste refused | The paste held more than one request, trailing text, or non-printable characters. Copy the request again and paste only that. Over a slow SSH link, paste locally instead. |
| `Clipboard copy requested` | The terminal was asked to copy (OSC 52) but the vault cannot confirm it. Paste to check; type `copy` to retry or `show` to copy the JSON by hand. |
| `unknown field "params.payment"` | The vault binary is older than the extension. Rebuild the vault. |
| Scan finds nothing | Make sure you opened the vault that holds the recipient's stealth profile, and compare the payment's one-time address with the `stealthAddress` values you pasted. |
| Scan refused: no stealth profiles | This vault has no stealth profile. Open the recipient's vault. |
| Durability uncertain after signing | The vault could not confirm the save. Reopen the session, open `history` and look for the reported request ID and hash before signing again. |
| File changed since unlock | The vault file was replaced (for example, a backup restored). The session locks; unlock again. |
| Vault too large | The file would exceed 128 MiB. Clear older history and retry; the previous file stays usable. |
| Interrupted after approving | The record may already be saved. Check `history` before signing the same request again. |

## Chrome cannot connect after moving the wallet or desktop app {#chrome-pairing}

Chrome uses a native messaging host manifest to find the desktop executable. Its `path` names the executable and its `allowed_origins` names the Chrome extension allowed to launch it. The regular 0.1.1 Chrome ZIP keeps the same ID in any folder. Source and Legacy-Upgrade builds take their ID from the folder path. On unlock, StealthVault reuses the ID in an existing registration. Chrome may then report that access to the host is forbidden. A missing manifest or an executable that has moved can also leave the host unavailable.

**To reconnect**, move the desktop app to its permanent location and unlock it. If it was previously paired with another wallet, open **Browser wallet → Set up again → Connect release wallet** for the regular 0.1.1 Chrome ZIP. For a source or legacy wallet, choose **Other wallet or development build** and enter the ID shown in `chrome://extensions` with **Developer mode** enabled. To verify the connection, choose **Get addresses from desktop vault** in Chrome, approve one account in StealthVault and check that its address appears in Chrome.

### Remove the old pairing on macOS for a clean-install test {#reset-chrome-pairing-macos}

1. Quit every running copy of StealthVault to release the browser listener and its in-memory sharing grants.
2. In Terminal, inspect the registration for your macOS user. Note the old extension ID in `allowed_origins` and check which copy of the app `path` points to.

   ```sh
   host_manifest="$HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts/com.donnywork.stealthvault.json"
   plutil -p "$host_manifest"
   ```

3. Once you have confirmed this is the old registration, remove that single file and verify its absence.

   ```sh
   rm -i "$host_manifest"
   test ! -e "$host_manifest" && echo "Chrome host registration removed"
   ```

4. For a test that must also forget prior account consent, inspect the per-vault JSON files in `~/Library/Application Support/StealthVault/browser-wallet/` while the app is closed. In each file whose `wallet` value exactly matches the old extension ID, remove the `wallet`, `decided` and `grants` fields, preserving valid JSON and the existing `off` setting. These preference files are separate from the encrypted `.lvault` file. Regular re-pairing with a different extension ID already asks for fresh consent.

For a fresh-install test, open only the new app and follow the reconnect steps above.

Still stuck? [Open an issue](https://github.com/Donnywork/StealthVault/issues)
with the exact message. Never paste passwords, keys or vault files into an
issue.
