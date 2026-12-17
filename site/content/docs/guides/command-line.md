---
title: Single commands
description: Sign, inspect and verify from the shell, with files or pipes.
weight: 20
---

Every vault action also exists as a single command. Requests can come from a
file, a pipe or an interactive paste; passwords and approval codes always come
from the terminal (`/dev/tty`).

```bash
svault sign                          # paste interactively
svault sign -o response.json request.json
pbpaste | svault sign -o response.json && pbcopy < response.json
```

For the clipboard pipeline on macOS, type the command first, then copy the
request from the extension, then press Enter.

## Review without signing {#inspect}

```bash
svault inspect request.json                        # built-in default limits
svault inspect -vault personal.lvault request.json # this vault's limits
```

`inspect` prints the same review and any `REFUSED:` reasons, and never signs.

## Check a response independently {#verify-response}

`lvtool`, built alongside the vault, checks a response against its request
the same way the extension does:

```bash
lvtool verify request.json response.json
```

It requires a matching ID, a well-formed signed transaction whose unsigned
part is byte-identical to the request, a recovered sender equal to `from`,
and the correct hash. Any independent tool such as Foundry's
`cast decode-transaction` can decode the response too.

## Choosing the vault file {#vault-file}

Put `-vault FILE` before positional arguments. Without it the vault uses
`$SVAULT_FILE`, then the [default vault](/docs/reference/commands/#vault-file)
in your user config directory. Builds after 0.2.1 move the default file from
`LocalVault/personal.lvault` to `StealthVault/personal.lvault`.

All commands and exit codes are listed in the
[command reference](/docs/reference/commands/).
