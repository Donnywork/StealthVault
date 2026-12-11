# StealthVault

**StealthVault** is a private Ethereum wallet split in two: a browser
extension that talks to the internet, and an offline desktop vault that holds
the keys and signs.

| Directory | Product | Language / tools | License |
| --- | --- | --- | --- |
| `vault/` | **StealthVault**: offline desktop signing vault, binary `svault` (GUI, TUI, CLI, native-messaging host); formerly LocalVault | Go | GPL-3.0 |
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
    vault.yml             desktop and shared envelope checks on Linux, macOS and Windows
    extension.yml         Chrome tests, packaging and desktop pairing
    walletchan-website.yml unit tests for WalletChan's website and API
    site.yml              Hugo build and deployment to GitHub Pages
    release.yml           version proposals and release builds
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
  directories with thin hooks into upstream files. The extension identifies itself
  as StealthVault Wallet in its interface, browser prompts and dapp pickers.
  Upstream credits, third-party products and token names keep their own identities.
- **`fixtures/envelope/` is the contract.** A protocol change updates
  fixtures, `vault/docs/ENVELOPE.md`, Go and TS in one PR.
- **The site reads Markdown, images and checksums only**, never code.

## Getting started

- [Build and open the desktop app](site/content/docs/get-started/desktop.md) to create a Sepolia account, back it up, and review a transfer.
- [Run the website locally](site/README.md) to preview documentation changes and build the site for GitHub Pages.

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

### Pull request descriptions

Start every PR with a `## Summary` that explains the problem and the
proposed change. Maintainers check the summary before merging.
Use the [PR template](.github/pull_request_template.md) and
[contributor instructions](AGENTS.md#pr-description) for the remaining sections.

### Branches
- `main` is always releasable; every change lands by PR, merged with a merge
  commit (no squash or rebase-merge), so commit IDs never change and each PR
  stays one revertable unit. Rules for updating and stacking branches are in
  `AGENTS.md`.
- Commits use `type(scope): description` with a bullet-point body; see
  `AGENTS.md` for types and scopes.
- One PR may span components (e.g. an envelope change with its vault and
  extension sides).
- Contributor guides and design notes skip the product builds. Hugo page
  edits run the Site workflow. WalletChan website and API edits run website
  unit tests. The desktop and Chrome workflows both check shared envelope
  fixtures. Chrome also checks the notices it bundles and the README files
  used by its architecture tests. Release builds run for the tagged commit
  regardless of which paths changed.

### Pulling upstream WalletChan

Syncing pulls **directly from upstream**; no fork is involved.

```sh
git remote add walletchan-upstream https://github.com/walletchan/walletchan.git   # once

git fetch walletchan-upstream master
git switch -c sync/walletchan-$(date +%Y-%m-%d) main
git subtree pull --prefix=walletchan walletchan-upstream master --squash \
  -m "chore(wallet): sync WalletChan to $(git rev-parse --short walletchan-upstream/master)"
# resolve conflicts: usually files listed in walletchan/CHANGES.md
make check   # plus lint once ROADMAP W2 is done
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

Release Please proposes one version for the desktop packages and the Chrome
ZIP. As releasable commits land on `main`, the bot opens or updates a release
PR with the proposed number and changelog. The largest change since the last
release determines the bump.

| Change | Example commit | Next version from 0.1.1 |
| --- | --- | --- |
| Bug fix or performance improvement | `fix(wallet): read every balance page` | `0.1.2` |
| Compatible feature | `feat(vault): export transaction history` | `0.2.0` |
| Breaking change | `feat(vault)!: change the export format` | `1.0.0` |

When ready to release, the maintainer merges the bot's PR with **Create a
merge commit**. The **Release** workflow creates the `vault-vX.Y.Z` tag at the
release commit, opens a draft GitHub release, and runs the desktop and Chrome
builds for that revision. Their packages appear under **Artifacts** in that
workflow run. If a build fails, rerun its failed jobs. To rebuild an existing
tag independently, run `gh workflow run vault.yml --ref vault-vX.Y.Z` or
`gh workflow run extension.yml --ref vault-vX.Y.Z`.

Verify the packages, complete the signing steps for a production release,
and attach the final files and combined checksums to the draft. Publishing
locks the tag and assets and generates GitHub's release attestation.
[Packaging and signing guide](vault/docs/PACKAGING.md)

| Product | Tag | Output |
| --- | --- | --- |
| StealthVault (desktop) | `vault-vX.Y.Z` | desktop packages + Chrome extension ZIP + `SHA256SUMS` (DESIGN §17.5) |
| StealthVault Wallet | `wallet-vX.Y.Z` | Chrome Web Store upload + zip |
| Site | deploy on merge to `main` | GitHub Pages |

Release steps that touch the site:
1. Publish the desktop packages and one stable-ID Chrome ZIP with a combined `SHA256SUMS`. A `vault-vX.Y.Z` tag sets the Chrome manifest and filename to the same X.Y.Z. For a local tagged build, run `pnpm install --frozen-lockfile` and `SVAULT_VERSION=X.Y.Z pnpm zip` in `walletchan/`.
2. From `site/`, run `hugo new content release/vault-X.Y.Z.md`. Complete the generated draft at `site/content/release/vault-X.Y.Z.md` with
   `release_url: https://github.com/Donnywork/StealthVault/releases/tag/vault-vX.Y.Z`,
   `{{< release-card >}}` and the `SHA256SUMS` lines in a ` ```checksums ` fence.
3. Update the version, tag and publication status in `site/data/download/stealthvault.yaml`. Check the links with `make site`. Merging to main deploys the website. See the [site release instructions](site/README.md#publish-desktop-release-notes). The build never contacts GitHub.

## Working with agents

Agent rules are in `AGENTS.md` (Claude Code reads it through `CLAUDE.md`);
the task queue is `docs/ROADMAP.md`. Start a task by naming its ID ("Do
ROADMAP task P1"). Agents open PRs; the maintainer reviews and merges.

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
- **Upgrades:** OINK releases often (v1.5 → v1.8 in November 2026). Pin the
  exact tag in `site/go.mod`; upgrade in its own PR after reading the OINK
  upgrade guide.
- **Extension distribution:** normal users need the Chrome Web Store
  (unpacked extensions require developer mode). StealthVault's
  official desktop packages and GitHub extension ZIP share one public release identity. Source builds use the unpacked build folder; the release wallet retains its stable ID across updates. See the [install and upgrade guide](vault/docs/PACKAGING.md#connect-the-chrome-wallet).

## Decided

- Names: **StealthVault** (desktop app, binary `svault`, repo
  `Donnywork/StealthVault`) and **StealthVault Wallet** (extension).
- Site content license CC BY 4.0; hosted on GitHub Pages at
  `https://donnywork.github.io/StealthVault/` (custom domain later is a
  `baseURL` change).
- Toolchain verified 2026-12-03: Go 1.27.4, Hugo 0.171.0.
