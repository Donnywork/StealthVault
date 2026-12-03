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

Still stuck? [Open an issue](https://github.com/Donnywork/StealthVault/issues)
with the exact message. Never paste passwords, keys or vault files into an
issue.
