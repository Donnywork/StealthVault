---
title: Commands
description: Every vault command, the vault file lookup, exit codes and signals.
weight: 10
---

`svault help COMMAND` prints the arguments and flags of each command.
Place `-vault FILE` before positional arguments.

| Command | What it does |
| --- | --- |
| `tui` | Open the [terminal session](/docs/guides/terminal-session/): unlock once, then sign, browse history and manage accounts |
| `browser install [EXTENSION_ID]` | Register this executable with Chrome for the current user. Lock the vault or stop browser listening first. The normal download pairs on desktop unlock. With no ID the command reuses an existing registration or selects the release wallet. An explicit ID selects a custom build. |
| `new` | Generate a key from OS randomness and add it, creating the vault on first use. Prints the address |
| `accounts` | List the vault's addresses (needs the password: addresses are encrypted) |
| `stealth init ADDRESS` | Create the account's stealth profile and print its meta-address |
| `stealth show ADDRESS` | Print the account's meta-address |
| `config` | Show and explain the gas and fee limits |
| `config set KEY VALUE` | Change `maxGas` or `maxFeePerGasGwei` after a confirmation code |
| `inspect [FILE\|-]` | Review a request without signing; built-in default limits unless `-vault` is given |
| `sign [-o FILE] [FILE\|-]` | Review, approve, sign and record; write the response to stdout or a new file |
| `verify FILE` | Unlock read-only and check every key, profile, setting and history record |
| `history clear (-all \| -older-than Nd)` | Preview removal across all accounts, then confirm with a code |
| `export [-format localvault\|v3] ADDRESS FILE` | Export one ordinary account under its own password |
| `import FILE` | Add one ordinary account from a native (`localvault` format) or Web3 v3/v1 key file |
| `version`, `help [COMMAND]` | |

## Vault file {#vault-file}

1. Use `-vault FILE` if given.
1. Otherwise use `$SVAULT_FILE` if set.
1. Otherwise use `StealthVault/personal.lvault` under the user config directory
   (`~/Library/Application Support` on macOS, `$XDG_CONFIG_HOME` or
   `~/.config` on Linux, `%APPDATA%` on Windows).

**Upgrading from 0.2.1 or earlier.** These versions use
`LocalVault/personal.lvault`. Close the older app first. On first use of the
default, newer builds move that encrypted file into `StealthVault/` and keep
your backup settings. If both files exist, choose the one you want with
`-vault FILE` or `SVAULT_FILE`. Explicitly selected files stay where they are.
If you go back to an older app, select the new path explicitly.

## Exit codes {#exit-codes}

| Code | Meaning |
| --- | --- |
| `0` | Signed or OK |
| `1` | Error, including a wrong password |
| `2` | Usage error |
| `3` | Rejected by you or refused by policy, including a refused paste. Nothing is written |
| `130` | Interrupted (Ctrl-C, Ctrl-D, or a termination signal) |

If `sign` is interrupted after you approved, the record may already be in
history: check it in the terminal session before signing again. A failed
file or stdout write reports the request ID and transaction hash for
recovery.

## Helper: `lvtool` {#lvtool}

A development helper built next to the vault; it is not part of a release.

| Command | What it does |
| --- | --- |
| `lvtool request -from ADDR -to ADDR -value ETH -nonce N` | Build a plain transfer request for testing |
| `lvtool verify REQUEST RESPONSE` | Check a response against its request as the extension does |
