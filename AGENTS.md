# StealthVault — instructions for coding agents

This file applies to every agent (Claude Code, Codex, OpenCode, …) working in
this repository. Component rules are in `vault/AGENTS.md` and
`walletchan/AGENTS.md`; read the one for the directory you change.

## What this repository is

| Directory | Product | Check command |
| --- | --- | --- |
| `vault/` | StealthVault desktop app (Go): offline signer, GUI/TUI/CLI, native-messaging host | `make vault` |
| `walletchan/` | StealthVault Wallet: Chrome extension based on upstream WalletChan (pnpm workspace) | `make extension` |
| `site/` | Website (Hugo + OINK, pinned in `site/go.mod`) | `make site` |
| `fixtures/envelope/` | Envelope vectors shared by Go and TS tests | `make check` |

Read before changing anything substantial:
- `docs/DESIGN.md` — architecture, invariants, target design (§17).
- `docs/ROADMAP.md` — the task queue. Work on one task at a time.
- `README.md` (Workflow) — branches, upstream sync, releases.

## Non-negotiable rules

1. **The desktop app never connects to the internet.** No TCP/UDP dial or
   listen, no HTTP client, no remote content in the webview. The only socket
   is the AF_UNIX one in `vault/internal/ipc`.
2. **What is shown is what is signed.** Reviews come only from bytes the vault
   decoded. Record before release. Only the user approves; the extension
   never can.
3. **Never put secrets on a command line, in env vars or in shell history.**
   No passwords, private keys or vault input in `argv`, `export`, or
   `echo … |`. Use test fixtures and Sepolia test keys only; never commit
   real keys.
4. **Do not rename stored identifiers**: file magic `LVVAULT`/`LVKEYEX`,
   `localvault/...` HKDF/AAD labels, `.lvault`, `type: "localVault"`.
   User-facing names are StealthVault.
5. **`walletchan/` is upstream code.** Keep changes in new files with thin
   hooks into upstream files, list every changed upstream file in
   `walletchan/CHANGES.md`, and don't touch its lockfile, `patches/`,
   `pnpm-workspace.yaml` or `.github/` except during a sync.
6. **Sync WalletChan only from upstream** with
   `git subtree pull --prefix=walletchan … --squash`, never from a fork
   branch: that silently reverts our changes.
7. **Keep it simple.** Minimal, readable changes; no new layers, frameworks
   or dependencies without a reason written in the PR. New Go or npm
   dependencies need explicit approval.

## How to work

- One roadmap task per worktree, branch and PR:
  `git worktree add ../sv-<ID> -b task/<ID>-<short-name> main`
  (e.g. `task/P1-core`). Run tasks in parallel only if their roadmap lanes
  differ.
- Stay inside the task's listed directories. If you need to change something
  outside them, stop and say so in the PR.
- Run the check command for every component you touched, plus
  `make check` when touching `fixtures/` or the envelope. Report the exact
  commands and results; never claim a check you did not run.
- Update docs in the same PR: `docs/DESIGN.md` for behaviour or architecture,
  `vault/docs/ENVELOPE.md` for wire changes, `walletchan/CHANGES.md` for
  upstream-file edits, and tick the task in `docs/ROADMAP.md`.
- Agents open PRs; **only the human maintainer merges.** An unfinished task
  ends as a draft PR whose review notes say where to resume.
- PRs land with GitHub's **Create a merge commit**, never squash or
  rebase-merge. Merging keeps each commit's ID, so stacked PRs retarget to
  `main` cleanly, `git log --first-parent main` shows one entry per PR, and
  `git revert -m 1 <merge>` undoes a whole PR. A WalletChan sync must be
  merged this way: squashing it destroys the subtree merge that the next
  `git subtree pull` relies on.
- Tidy a branch (rebase onto `main`, reorder or fix up commits) only before
  review starts. After that, add commits on top and bring in `main` with
  `git merge main`; never force-push a branch someone is reviewing.
- When one task needs another's unmerged work, stack the PR: base it on the
  other task's branch and name that dependency in the review notes. GitHub
  retargets it to `main` when the first PR merges.

### Commit messages

Every commit: subject `type(scope): description`, then a body of `- `
bullet points only (attribution trailers go after the bullets).

Release Please reads these subjects to version the desktop app and Chrome
ZIP together. Use `fix` or `perf` for a patch and `feat` for a compatible
feature. For a breaking change, add `!` before the colon (for example,
`feat(vault)!: change the export format`) and explain the migration in the
body. A breaking change bumps the major version even before 1.0.

```
feat(vault): echo scan pastes like signing pastes

- Remove ReadScanPaste; scan requests use ReadPaste
- Error when a non-empty scan meets a vault with no stealth profiles
```

| Part | Values |
| --- | --- |
| type | `feat`, `fix`, `docs`, `test`, `refactor`, `perf`, `build`, `ci`, `chore` |
| scope | `vault`, `wallet` (`walletchan/`), `site`, `fixtures`, `ci`, `docs`, `repo` (root files, several components) |
| description | imperative, lower case, no final period, ≤ 72 characters with the prefix |

Exceptions: release commits generated by Release Please, GitHub's
`Merge pull request #N from …` commits, git-subtree's
generated `Squashed 'walletchan/' …` commits (their trailers locate the
upstream base) and imported upstream history.
For a WalletChan sync, pass the merge subject with `-m "chore(wallet): sync
WalletChan to <sha>"`.

### PR description

Use the [pull request template](.github/pull_request_template.md) for web,
CLI and agent-created PRs. Give the PR a title that names the change.

- **Summary.** Start the description with `## Summary` and a short paragraph
  explaining the problem or goal, who it affects, and what this PR does.
  Link the roadmap item or issue by its descriptive title when applicable.
  Include its ID alongside the title if one exists.
- **What changed.** Describe the behavior or decisions a reviewer should
  examine. Link any documentation updated as part of the change.
- **Verification.** List the commands run and their results. Identify the
  test that covers the original problem and any checks still outstanding.
- **Review notes.** Include remaining work, dependencies or special merge
  instructions when applicable. For a draft, say where to resume.

Before merging, the maintainer checks that the Summary is visible and
explains the change. If it is missing, empty or only names a task ID, ask
the author to revise it.
