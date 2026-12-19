# StealthVault — instructions for coding agents

This file applies to every agent (Claude Code, Codex, OpenCode, …) working in
this repository. Component rules are in `vault/AGENTS.md` and
`walletchan/AGENTS.md`; read the one for the directory you change.

## Start with the requested outcome

Use the [design](docs/DESIGN.md#17-target-architecture-desktop-gui-cli-and-native-messaging)
for product boundaries, the [roadmap](docs/ROADMAP.md) for dependencies and
the [workflow](README.md#workflow) for branches and releases. A user request
can start work without a pre-existing roadmap entry. Read the relevant parts
of each guide and check them against the code and active workflows.

Choose the approach, tools and level of refactoring that best serve the task.
Include necessary changes across components, tests, CI and docs. Investigate
failures and fix their causes within scope. Keep unrelated work separate and
preserve local edits. Ask for a decision only when it affects user intent,
authority, protected data or a consequential tradeoff you cannot resolve.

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
5. **Keep WalletChan syncable.** Prefer focused upstream edits and isolate
   fork-specific logic where it helps future syncs. Record changed upstream
   files in `walletchan/CHANGES.md`. Keep upstream infrastructure, patches and
   lockfiles intact unless the task specifically requires changing them.
6. **Sync WalletChan only from upstream** with
   `git subtree pull --prefix=walletchan … --squash`. Pulling from a fork
   branch can silently revert our changes.

## How to work

- Fetch the latest base and start an isolated worktree for a new change.
  For example, run `git fetch origin main` then
  `git worktree add --no-track ../sv-<ID> -b task/<ID>-<short-name> origin/main`.
  Use a descriptive slug when there is no ID. Continue review fixes on the
  existing branch. Independent work can proceed in parallel.
- Keep a PR focused on one outcome. Combine related fixes and verification.
  Use existing libraries when practical. Explain new dependencies, their
  maintenance cost and security implications. Obtain explicit approval for
  new runtime Go or npm dependencies in the wallet or signer.
- Update the docs that change with the work. Record architecture and behaviour
  in `docs/DESIGN.md`, wire changes in `vault/docs/ENVELOPE.md` and progress on
  tracked tasks in `docs/ROADMAP.md`.
- Agents open PRs. **Only the human maintainer merges.** An unfinished task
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

## Verify before handoff

Run focused tests during development. Reproduce a reported defect and check
the fix against the original failure. For UI changes, exercise the real
interaction in a disposable browser profile or a fixture preview.

| Change | Local checks from the repository root |
| --- | --- |
| Offline desktop signer, GUI, TUI or CLI in `vault/` | `make vault` plus affected platform checks |
| Chrome wallet in `walletchan/` or its build, pairing or CI | `make extension` while iterating, then `make extension-ci` before handoff |
| Hugo website in `site/` | `make site` and inspect affected pages |
| Shared fixtures or envelope | `make check` and `make extension-ci` |
| Documentation only | Verify examples, links and `git diff --check` |

1. Check the affected [workflows](.github/workflows). Run applicable checks,
   including packaging and upgrades. Report exact commands and outcomes.
   If a platform is unavailable locally, identify the corresponding CI result
   or state the remaining gap.
2. After each push, confirm the PR head matches `git rev-parse HEAD` and the
   expected workflows have started. Use `gh pr checks <PR> --watch`. Recheck
   the head and results before reporting readiness. A missing expected run,
   pending job or success on an earlier commit leaves verification incomplete.
3. On failure, read the failed step with `gh run view <run-id> --log-failed`.
   Reproduce it, fix the cause and add regression coverage. If the logs show
   a transient failure, rerun that commit to confirm the diagnosis. Record
   the original failure and the rerun. Keep assertions and release gates intact.
4. Report the verified commit and link the PR and CI results. Distinguish
   local progress from readiness. If checks are blocked, report what remains
   and why. Never claim a check you did not run.

## Commit messages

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

## PR description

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
