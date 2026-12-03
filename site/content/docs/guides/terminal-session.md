---
title: The terminal session
description: Unlock once, then sign, browse history and manage accounts from one menu.
weight: 10
---

`localvault tui` opens a menu-driven session. You unlock the vault once; each
signature still needs its own review and approval code.

```bash
localvault tui                         # default vault file
localvault tui -vault ./personal.lvault
```

Type a command at the `>` prompt and press Enter. Empty Enter shows a fresh
prompt.

## Commands by state {#commands}

| State | Commands |
| --- | --- |
| Locked | `unlock`, `verify`, `quit` |
| Unlocked, no accounts yet | `new`, `import`, `verify`, `lock`, `quit` |
| Ready | `sign`, `history`, `accounts`, `stealth` (`init`, `show`, `scan`), `new`, `import`, `export`, `verify`, `config`, `lock`, `quit` |
| After a signature | also `show`, `copy`, `save`, `dismiss` |

```mermaid
stateDiagram-v2
  [*] --> Locked
  Locked --> Unlocked: unlock (or create with a new password)
  Unlocked --> Locked: lock
  state Unlocked {
    [*] --> NoAccounts
    [*] --> Ready
    NoAccounts --> Ready: new or import
  }
  Locked --> [*]: quit
  Unlocked --> [*]: quit
```

If the file does not exist, the locked menu says `Creating new vault` and
`unlock` asks for a new password twice. Otherwise it shows `Active vault` and
the path.

## Signing {#sign}

1. Copy the request from the extension. Type `sign`, paste the one-line JSON
   and press Enter. Enter on an empty paste goes back.
1. Check the full addresses, amount, fees and maximum cost. `WARNING:` lines
   point out unusual values; a `REFUSED:` line stops the request before
   approval.
1. Type the displayed code to approve, or press Enter to reject.
1. Paste the response into the extension before copying anything else.
{.steps}

The last signed response stays in memory: `show` prints it, `copy` copies it
again, `save` writes it to a new file and `dismiss` forgets it. A new `sign`,
`lock` or `quit` also clears it. Copies in the clipboard, saved files and
terminal scrollback remain.

## Paste safety {#paste}

- **One request per paste.** After the pasted line the vault waits for half a
  second of quiet input. If anything other than whitespace followed, the whole
  paste is refused, so a clipboard holding `request⏎yes⏎…` cannot answer
  later prompts.
- **Queued input is discarded** before every prompt.
- **Long pastes work.** The paste is read in raw mode, so requests longer than
  the 1024-byte terminal line limit are not cut off.
- **Printable ASCII only.** Control characters in a paste are refused.
- JSON typed at the `>` menu prompt is refused with a hint to use `sign`.

## Interrupting {#interrupt}

Ctrl-C closes the session and restores the terminal (exit code 130). If you
had already approved a request, open `history` and look for it before
signing again; the record is saved before the response is shown.

## Locking {#lock}

Only one process can hold a vault file at a time; another session sees
`Vault is in use`. `lock` releases the file without quitting.
