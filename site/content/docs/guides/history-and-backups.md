---
title: History and backups
description: Recover signed responses, clear old records, copy and verify the vault file.
weight: 40
---

One `.lvault` file holds your accounts, stealth profiles, fee limits and the
transaction history. Every save replaces the whole file atomically, so a
plain copy is always a consistent backup.

## Transaction history {#history}

Every approved transaction is saved with its request, the exact response
bytes, the signing time and the limits in force **before** the response is
shown, copied or written. If delivery fails, open History to recover the
signed transaction. Personal-message signatures (`personal_sign`) are
available only during the current session.

In the unlocked session, `history` lists signatures newest first, ten per page
(`next` for older ones). Enter an entry's number to see its full review, then
`show`, `copy` or `save` to recover the original response. Unlocking
re-verifies every record.

## Clearing history {#clear}

```bash
svault history clear -vault personal.lvault -older-than 30d
svault history clear -vault personal.lvault -all
```

The preview shows the file path, the cutoff in local time and the counts
across all accounts, then asks for a confirmation code. `clear` on a history
page does the same. Record IDs are never reused.

## Backing up {#backup}

Open **Settings → Backup → Choose a folder**. Pick a USB drive, a second disk or a local folder your computer already syncs. The first copy saves immediately. The Backup row shows the folder name and save day. Open it for the last successful save time. Expand **File details** for the full path. **Update after every change** keeps this copy current while you use the desktop, including after you add an account, enable private receiving or sign. To make copies on demand, turn off the switch and choose **Back up now**. **Change folder** saves a copy in another place.

If Home flags the backup, open Settings to see the reason. Reconnect a missing drive and choose **Back up now**. If a different program changed the destination file, choose a fresh folder. Opening a restored or externally changed source can create a separate backup filename. Keep the filename shown in Settings with your recovery records.

In current source builds, the desktop checks the encrypted copy when you unlock the vault, even with automatic updates off. A changed file can take up to a minute to trigger a warning if its file details look unchanged. Saving a new copy always checks the destination again.

To restore, copy the saved file to a fresh working location. Run `svault verify 'recovery copy.lvault'`, enter the original password when prompted, and open that working copy. Restoring a snapshot recovers the accounts, profiles and history that existed when it was saved.

Copy the file with Finder or `cp`, even while it is unlocked, and check the
copy:

```bash
cp personal.lvault 'backup 2026-12-03.lvault'
svault verify 'backup 2026-12-03.lvault'
```

`verify` unlocks the copy read-only and checks every key, profile, setting and
history record. Back up again after creating a key or a stealth profile,
importing a key or changing a limit.

If you restore an older copy over a file that another session has unlocked,
that session refuses its next save and asks you to reopen the file.

## Moving one account {#export}

```bash
svault export -vault personal.lvault -format v3 0xYourAddress account.json
svault import -vault other.lvault account.json
```

`export` writes one ordinary account under its own password, which it asks
for in the terminal. Use `-format v3` for the standard Web3 Secret
Storage format that geth and Foundry read. `svault import FILE` adds an
account from either format. An export never includes stealth profiles or
history; copy the whole vault for those.
