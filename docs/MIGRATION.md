# Migration record (2026-12-03)

How `Donnywork/StealthVault` was assembled from the earlier repositories.

## Sources

| Into | From | Commit | History |
| --- | --- | --- | --- |
| `vault/` | `Donnywork/localvault` `main` | `7859bb2` | Full (subtree add) |
| `walletchan/` | `walletchan/walletchan` `master` | `77787744` | Squashed snapshot |
| `walletchan/` (our changes) | `Donnywork/walletchan` `add-localvault` | `368ba112` | One commit; the 12 original commits are listed in its message |

## Steps run

```sh
git subtree add --prefix=vault <localvault repo> main
git subtree add --prefix=walletchan <walletchan repo> 77787744 --squash
git -C <walletchan repo> diff --binary 77787744 368ba112 > walletchan-localvault.patch
git apply --index --directory=walletchan walletchan-localvault.patch
git commit   # "StealthVault Wallet: LocalVault integration on WalletChan"
```

## Verification

- `walletchan/` matches `add-localvault` (`368ba112`) file for file
  (3,826 files, identical blob hashes).
- `git subtree pull --squash` from upstream `77787744` reports "Subtree is
  already at commit", so future syncs find the base.
- `make vault`: format, lint, `go vet`, race tests (12 packages) and 13 PTY
  tests pass.
- `make extension`: install and typecheck pass. `test:sa1` (153/154) and
  `pnpm lint` fail exactly as on the source branch; tracked as ROADMAP W1
  and W2.

## Changes made during migration

- Root files added: `README.md`, `LICENSE.md`, `AGENTS.md`, `CLAUDE.md`,
  `Makefile`, `.gitignore`, `docs/`, `fixtures/envelope/`.
- `vault/.github/workflows/ci.yml` replaced by root
  `.github/workflows/vault.yml`; `extension.yml` added.
- `walletchan/CHANGES.md` added (GPL notice and map of modified upstream
  files).
- No code changed. The Go module path is still
  `github.com/Donnywork/localvault`; renaming is ROADMAP M2.

## Uncommitted work from the source checkouts

Work in progress that was never committed in the source checkouts was saved
as patches in `../pending-wip/`, tested, and merged on 2026-12-03:

| Patch | Source | Merged as |
| --- | --- | --- |
| `localvault-uncommitted.patch` | `localvault/`, 4 files | `feat(vault): echo scan pastes and explain unmatched scans` |
| `walletchan-uncommitted.patch` | WalletChan worktree, branch `codex/stealth-registration-progress`, 22 files (18 modified, 4 new) | `feat(wallet): track stealth registration until Sepolia finality` |

Test results before merging:
- Vault: `make vault` passed (12 Go packages, 13 PTY tests).
- Wallet: typecheck passed; `test:sa1` 155/156, the one failure being the
  pre-existing `TokenTransfer.tsx` size budget (ROADMAP W1); ESLint on the
  16 changed TS files found only the pre-existing `useStealthWallet.ts`
  warning (ROADMAP W2).

## Old repositories

- `Donnywork/localvault`: archive with a README pointing here, after M1 is
  pushed.
- `Donnywork/walletchan`: keep, only for PRs to upstream WalletChan.
