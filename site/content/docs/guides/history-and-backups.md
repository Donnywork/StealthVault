---
title: History and backups
description: Recover signed responses, clear old records, copy and verify the vault file.
weight: 40
---

One `.lvault` file holds your accounts, stealth profiles, fee limits and the
full signing history. Every save replaces the whole file atomically, so a
plain copy is always a consistent backup.

## Transaction history {#history}

Every approved transaction is saved with its request, the exact response
bytes, the signing time and the limits in force **before** the response is
shown, copied or written. If delivery fails, the signature is not lost.

In the unlocked session, `history` lists signatures newest first, ten per page
(`next` for older ones). Enter an entry's number to see its full review, then
`show`, `copy` or `save` to recover the original response. Unlocking
re-verifies every record.

## Clearing history {#clear}

```bash
localvault history clear -vault personal.lvault -older-than 30d
localvault history clear -vault personal.lvault -all
```

The preview shows the file path, the cutoff in local time and the counts
across all accounts, then asks for a confirmation code. `clear` on a history
page does the same. Record IDs are never reused.

## Backing up {#backup}

Copy the file with Finder or `cp`, even while it is unlocked, and check the
copy:

```bash
cp personal.lvault 'backup 2026-12-03.lvault'
localvault verify 'backup 2026-12-03.lvault'
```

`verify` unlocks the copy read-only and checks every key, profile, setting and
history record. Back up again after creating a key or a stealth profile,
importing a key or changing a limit.

If you restore an older copy over a file that another session has unlocked,
that session refuses its next save and asks you to reopen the file.

## Moving one account {#export}

```bash
localvault export -vault personal.lvault -format v3 0xYourAddress account.json
localvault import -vault other.lvault account.json
```

`export` writes one ordinary account under its own password, which it asks
for in the terminal. Use `-format v3` for the standard Web3 Secret
Storage format that geth and Foundry read. `localvault import FILE` adds an
account from either format. An export never includes stealth profiles or
history; copy the whole vault for those.
