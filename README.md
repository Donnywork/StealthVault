# StealthVault

**StealthVault** is a private Ethereum wallet split in two: a browser
extension that talks to the internet, and an offline desktop vault that holds
the keys and signs.

| Directory | Product | Language / tools | License |
| --- | --- | --- | --- |
| `vault/` | **StealthVault**: offline desktop signing vault, binary `stealthvault` (GUI, TUI, CLI, native-messaging host); formerly LocalVault | Go | GPL-3.0 |
| `walletchan/` | **StealthVault Wallet**: browser extension based on [WalletChan](https://github.com/walletchan/walletchan) | TypeScript, pnpm (its own workspace) | Extension GPL-3.0-only; rest MIT (upstream `LICENSE.md`) |
| `site/` | Website: overview, downloads, docs | Hugo + [OINK](https://github.com/pgsty/oink) v1.8.0 | Content CC BY 4.0; theme Apache-2.0 |
| `fixtures/envelope/` | Request/response vectors shared by Go and TS tests | JSON | as `vault/` |
| `docs/` | Design, roadmap, migration record | Markdown | — |

StealthVault Wallet is a modified version of WalletChan; our changes are
listed with dates in `walletchan/CHANGES.md` (GPL-3.0 §5(a)). It is not an
official WalletChan release.

```mermaid
flowchart LR
  subgraph Repo["Donnywork/StealthVault"]
    LV["vault/<br/>Go"]
    WC["walletchan/<br/>pnpm workspace"]
    SITE["site/<br/>Hugo + OINK"]
    FX["fixtures/envelope/"]
    DOCS["docs/"]
  end
  UP["walletchan/walletchan<br/>(upstream)"] -->|"git subtree pull --squash"| WC
  OINK["pgsty/oink v1.8.0<br/>(Hugo Module)"] -->|"go.mod pin"| SITE
  FX --> LV
  FX --> WC
  LV -. "docs, screenshots, release checksums" .-> SITE
  DOCS -.-> SITE
  WC <-->|"v1 envelope / native messaging"| LV
```

## Layout

```
StealthVault/
  README.md               overview, quick start, links
  LICENSE.md              licensing by component
  AGENTS.md               repo-wide rules for every coding agent; points to each component's AGENTS.md
  CLAUDE.md               one line: @AGENTS.md
  Makefile                orchestration only
  .gitignore              includes site/public/, site/resources/, site/.hugo_build.lock
  .github/workflows/
    vault.yml             paths: vault/**, fixtures/**         Go: make check (macOS, Linux; Windows later)
    extension.yml         paths: walletchan/**, fixtures/**    pnpm install, typecheck (+ lint, tests after ROADMAP W1/W2)
    integration.yml       envelope round-trip both ways (added in ROADMAP P6)
    site.yml              hugo build, deploy to GitHub Pages (added in ROADMAP S1)
  vault/                  Go module (path renamed in ROADMAP M2)
  walletchan/             squashed subtree of upstream + our changes; own pnpm workspace, lockfile, patches/
    CHANGES.md            our modifications, dated
  site/                   self-contained Hugo site (ROADMAP S1)
    hugo.yml              github_subdir: site
    go.mod, go.sum        module github.com/Donnywork/StealthVault/site; pins github.com/pgsty/oink v1.8.0
    content/              _index.md, docs/, security/, download/, release/
    data/home/en.yaml     landing-page sections
    data/download/*.yaml  install instructions per product
    assets/, static/      logo, diagrams, video poster
  fixtures/envelope/      *.request.json, *.response.json, README.md
  docs/
    DESIGN.md             architecture and target design
    MIGRATION.md          how this repo was assembled (2026-12-03)
    ROADMAP.md            ordered tasks with acceptance criteria (the agent work queue)
```

### Rules

- **One pnpm project only: `walletchan/`.** It keeps upstream's
  `pnpm-workspace.yaml`, lockfile, `packageManager` pin and `patches/`
  untouched so syncs don't conflict on them. No root `package.json`.
- **Two independent Go modules:** `vault/` and `site/` (Hugo Module
  graph only); no root module. The site's theme never enters the vault's
  dependency tree.
- **No root build tool.** The `Makefile` only calls into each directory.
- **Workflows live in the root `.github/`.** GitHub ignores
  `walletchan/.github/workflows/`; root jobs use `working-directory:`.
- **Small upstream diffs.** WalletChan changes go in new files and
  directories with thin hooks into upstream files. Branding (extension name
  "StealthVault Wallet", icons) is limited to the manifest and icon assets.
- **`fixtures/envelope/` is the contract.** A protocol change updates
  fixtures, `vault/docs/ENVELOPE.md`, Go and TS in one PR.
- **The site reads Markdown, images and checksums only**, never code.

## Commands

```sh
make check            # all components
make vault            # cd vault && make check
make extension        # cd walletchan && pnpm install --frozen-lockfile && pnpm typecheck:extension
make site             # hugo -s site --cleanDestinationDir --gc --minify --environment production --printPathWarnings
make site-dev         # hugo serve -s site
make sync-walletchan  # subtree-pull upstream on a new branch (see below)
```

Tools: Go 1.27.4+ (OINK v1.8.0's `go.mod` requires it), Hugo 0.170+ (any
edition), Node + pnpm for the extension only.

## Workflow

### Branches
- `main` is always releasable; changes land by PR or, when the maintainer
  says so, by a local rebase/fast-forward. History stays linear except for
  WalletChan subtree syncs.
- Commits use `type(scope): description` with a bullet-point body; see
  `AGENTS.md` for types and scopes.
- One PR may span components (e.g. an envelope change with its vault and
  extension sides).
- Path-filtered CI runs only affected components; `integration.yml` runs when
  either side of the envelope changes.

### Pulling upstream WalletChan

Syncing pulls **directly from upstream**; no fork is involved.

```sh
git remote add walletchan-upstream https://github.com/walletchan/walletchan.git   # once

git fetch walletchan-upstream master
git switch -c sync/walletchan-$(date +%Y-%m-%d) main
git subtree pull --prefix=walletchan walletchan-upstream master --squash \
  -m "chore(wallet): sync WalletChan to $(git rev-parse --short walletchan-upstream/master)"
# resolve conflicts: usually files listed in walletchan/CHANGES.md
make check   # plus test:sa1 and lint once ROADMAP W1/W2 are done
git push -u origin HEAD   # PR "chore(wallet): sync WalletChan to <sha>"
```

```mermaid
sequenceDiagram
  participant U as walletchan/walletchan
  participant B as sync branch
  participant M as main
  U->>B: git subtree pull --prefix=walletchan --squash (3-way merge)
  B->>B: resolve conflicts, pnpm install, typecheck, tests
  B->>B: make check (vault + integration fixtures)
  B->>M: PR "chore(wallet): sync WalletChan to <sha>"
```

- Monthly, or sooner for upstream security fixes.
- Each sync adds two commits: a squashed upstream snapshot and a merge.
  Upstream's own history stays on GitHub.
- **Never pull from a branch that already contains our changes** (such as the
  old fork's `add-localvault`): a squashed pull from it silently reverts our
  edits (verified 2026-12-03).
- `pnpm-lock.yaml` conflict: take upstream's, run `pnpm install`, commit.

### Sending a fix upstream (optional)

Only generic WalletChan fixes, not StealthVault-specific work. GitHub PRs need
a branch you can push to, so keep `Donnywork/walletchan` for this:

```sh
# in a checkout of Donnywork/walletchan
git fetch https://github.com/walletchan/walletchan.git master
git switch -c fix/<topic> FETCH_HEAD
git -C ../stealthvault format-patch -1 <commit> --relative=walletchan --stdout | git am
git push -u origin fix/<topic>   # PR against walletchan/walletchan
```

### Releases

Tags use a dash, not a slash, so OINK can parse exact-tag release URLs and
download links stay simple.

| Product | Tag | Output |
| --- | --- | --- |
| StealthVault (desktop) | `vault-vX.Y.Z` | per-OS installers + `SHA256SUMS` (DESIGN §17.5) |
| StealthVault Wallet | `wallet-vX.Y.Z` | Chrome Web Store upload + zip |
| Site | deploy on merge to `main` | GitHub Pages |

Release steps that touch the site:
1. Publish the GitHub release with assets and `SHA256SUMS`.
2. Add `site/content/release/vault-X.Y.Z.md` with
   `release_url: https://github.com/Donnywork/StealthVault/releases/tag/vault-vX.Y.Z`,
   `{{< release-card >}}` and the `SHA256SUMS` lines in a ` ```checksums ` fence.
3. Update the version in `data/download/stealthvault.yaml`. Merge; the site
   redeploys. The build never contacts GitHub.

## Working with agents

The repository, not any one agent's memory, holds the context:
`AGENTS.md` (rules, read by Claude Code via `CLAUDE.md`, and by Codex and
OpenCode directly), `docs/DESIGN.md` and `docs/ROADMAP.md`.

- **Start a task:** open an agent in the repo and name a roadmap ID
  ("Do ROADMAP task P1"). One task = one `task/<ID>-…` branch = one PR.
- **Parallel work:** one git worktree per task
  (`git worktree add ../sv-P3 -b task/P3-tty-windows`), one agent per
  worktree, only tasks in different roadmap lanes.
- **Review and land:** agents open PRs with the template in `AGENTS.md`;
  CI runs per component; the maintainer reviews and merges. Agents never
  merge.
- **Hand-back:** an unfinished task ends with a draft PR whose "Not done"
  section says exactly where to resume.

## Website (`site/`)

Hugo + OINK v1.8.0 (Apache-2.0). No Node.js, npm or CDN: CSS, fonts,
search, Mermaid and the video player are vendored in the theme, and
theme network features stay off unless configured, matching the desktop app's
no-internet stance.

Audience: people who want to **understand** StealthVault and **download** it.

| Page | Built with | Content |
| --- | --- | --- |
| Home | Landing sections in `data/home/en.yaml` | One-line pitch ("The browser handles the internet. The vault handles the keys."), demo video, how it works in 3 steps, download buttons, Sepolia/testnet notice |
| Download | `download` shortcode + `data/download/*.yaml` | StealthVault per OS, StealthVault Wallet from the Chrome Web Store, "Connect" step, system requirements |
| Releases | `layout: releases`, `release-card`, `checksums` fence | One page per release, checksummed asset table, how to verify |
| How it works | Docs pages, Mermaid fences | Architecture, signing flow, stealth payments in plain language |
| Security | Docs page, callouts | What it protects and what it doesn't; the no-internet guarantee and how to check it; link to `docs/DESIGN.md` |
| Docs | Docs shell, offline search | Getting started on Sepolia, GUI/TUI/CLI guides, FAQ, troubleshooting |
| Open source | Docs page | Repository, licenses, credit to WalletChan and OINK |

- **Video:** OINK's video component with a local MP4 and poster (YouTube
  cards stay offline until clicked). Keep large media out of git: attach it
  to a release or use object storage, and reference it by URL.
- **Diagrams:** Mermaid fences render with the theme's local runtime, so the
  diagrams in `docs/DESIGN.md` can be reused.
- **Setup:** start from [`pgsty/oink-starter`](https://github.com/pgsty/oink-starter)
  copied into `site/` (not as a template repo), set `github_subdir: site`,
  and pin the theme:

  ```sh
  cd site
  hugo mod init github.com/Donnywork/StealthVault/site
  hugo mod get github.com/pgsty/oink@v1.8.0
  ```

- **Upgrades:** OINK releases often (v1.5 → v1.8 in November 2026). Pin the
  exact tag in `site/go.mod`; upgrade in its own PR after reading the OINK
  upgrade guide.
- **Extension distribution:** normal users need the Chrome Web Store
  (unpacked extensions require developer mode). StealthVault's
  native-messaging manifest pins the extension ID, so releases use the Web
  Store ID and development uses a fixed `key` in the dev manifest.

## Why this layout

| Option | Upstream sync | Cross-component change | Size | Upstream PRs | Verdict |
| --- | --- | --- | --- | --- | --- |
| **Subtree, `--squash`, added from upstream** | `git subtree pull --squash`; correct 3-way merge | One PR | Small; 2 commits per sync | `format-patch --relative` onto the fork | **Chosen** |
| Subtree, full history | Same | One PR | +107 MB, ~1,170 upstream commits in `git log` | `subtree split` (slow) | Rejected: noise and size |
| Submodule → fork | Sync in fork, bump pointer | Two PRs | Small | Easy | Rejected: no atomic changes, `--recursive` clones |
| Repo is the WalletChan fork | `git merge upstream/master` | One PR | Largest | Easy | Rejected: upstream root files collide with ours |
| Separate repos | Normal fork | Three repos | — | Easy | Rejected: not one repository |

## Decided

- Names: **StealthVault** (desktop app, binary `stealthvault`, repo
  `Donnywork/StealthVault`) and **StealthVault Wallet** (extension).
- Site content license CC BY 4.0; hosted on GitHub Pages at
  `https://donnywork.github.io/StealthVault/` (custom domain later is a
  `baseURL` change).
- Toolchain verified 2026-12-03: Go 1.27.4, Hugo 0.171.0.
