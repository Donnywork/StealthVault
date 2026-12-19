# Roadmap

Use this queue to find related work and dependencies. Start with the
maintainer’s request, even if it has no entry yet. Otherwise pick a ready
task. Lanes help coordinate parallel work. Check dependencies and shared
files before splitting work across branches.

Design references are to `docs/DESIGN.md`.

## M — Migration (maintainer, with agent help)

- [x] **M1 Create repository.** The desktop and wallet imports, agent guides
  and component workflows are in place. See [migration history](MIGRATION.md).
- [x] **M2 Move the default vault to StealthVault.** Upgrade the previous
  single-file default in place, preserve backup settings and keep explicit
  paths unchanged. See [DESIGN §17](DESIGN.md#17-target-architecture-desktop-gui-cli-and-native-messaging).
- [ ] **M2b Rename the internal Go module.** The module remains
  `github.com/Donnywork/localvault`. Preserve the on-disk identifiers in §17.

## W — Extension baseline

- [x] **W1 Green `test:sa1`.** The extension suite passes with the module
  size budget enforced. Both `make extension` and `extension.yml` run it.
- [x] **W2 Lint baseline.** The extension passes `pnpm lint` with zero warnings. Both `make extension` and `extension.yml` enforce it.
- [x] **W3 Quiet extension installs.** Skip the eight known dependency install
  scripts and keep pnpm warnings enabled for newly encountered packages.
- [x] **W4 Remove diamond-shaped tooltip arrows.** Keep hover and keyboard
  labels visible in both extension themes.

## P — Desktop app (DESIGN §17)

| ID | Task | Directories | Depends on | Lane |
| --- | --- | --- | --- | --- |
| P1 ✓ | Extract `internal/core` (unlock, prepare, approve, sign, record) from `approval.go`/`tui.go` | `vault/` (root, `internal/core`) | M1 | A |
| P2 ✓ | `cli.Main`, `version` var via `-ldflags -X`, `gui_on`/`gui_off` build tags, release Makefile targets | `vault/` (root, `internal/cli`) | P1 | A |
| P3 ✓ | Windows port of `internal/tty` (CONIN$/CONOUT$, console modes) | `vault/internal/tty` | M1 | B |
| P4 ✓ | Windows port of `internal/vaultlock` (LockFileEx, FILE_SHARE_DELETE, MoveFileEx); revisit `/tmp` reservation | `vault/internal/vaultlock` | M1 | C |
| P5 ✓ | Extend Windows CI to the desktop app; `.com` launcher | `.github/`, `vault/` | P2, P3, P4 | A |
| P6 ✓ | M3 envelope spec + fixtures (`ping`, `getAccounts`, error responses) | `vault/docs/ENVELOPE.md`, `fixtures/envelope/` | M1 | D |
| P7 ✓ | `internal/ipc` (AF_UNIX) + `internal/nmhost` relay + listening switch, TUI as first consumer | `vault/internal/{ipc,nmhost}`, TUI | P1, P6 | A |
| P8 ✓ | Extension side: `connectNative`, request queue, error handling | `walletchan/` (new files + hooks) | P6 | D |
| P9 ✓ | JSON API over core, tested with `httptest` | `vault/internal/gui` (no Wails yet) | P1 | B |
| P10 ✓ | Wails v3.1.0 shell + TypeScript UI (unlock, queue, review/approve, history, settings) and Chrome registration from the connection switch | `vault/internal/gui`, `vault/internal/gui/web` | P9 | B |
| P11 ✓ | No-internet enforcement: source test, CSP, release network check | `vault/` | P10 | B |
| P12 | Native packaging, signing targets and `svault browser install` implemented. First production Apple/Windows signature verification awaits certificates ([release guide](../vault/docs/PACKAGING.md)) | `vault/`, `.github/` | P5, P10 | A |

- [x] **R9 Verify desktop backups and preserve the last saved copy across lock and unlock.**

P10 clean-install follow-up covers direct desktop onboarding, native permission recovery and bounded event queries on free RPC endpoints.

| Follow-up | Deliverable | Scope |
| --- | --- | --- |
| P10-RECOVERY ✓ | Track pending registration and spending separately by source address, with independent recovery for funded one-time addresses. | `walletchan/`, design and user guides |
| R11 ✓ | Resolve replaced desktop submissions and verify token withdrawal receipts. | `walletchan/`, design and user guides |
| P12-PAIR ✓ | Automatic pairing for the GitHub ZIP in either install order, one version-matched Chrome ZIP, stable-ID wallet updates, and real Chrome release checks. | Desktop and extension packaging, CI, product guides |
| P10-HOME ✓ | Use the selected Sepolia RPC for desktop account balances and combine public and private holdings on the wallet home screen. | `walletchan/`, design and user guides |
| P10-SCAN ✓ | Pace narrow event queries, share the provider cooldown, and resume without discarding scan progress. | `walletchan/`, release acceptance and user guides |
| P10-PAY ✓ | One local approval for an exact Sepolia private ETH or USDC payment, including recipient fee funding and maximum total network fees. The wallet submits and verifies the steps in order. | `vault/`, `walletchan/`, protocol fixtures and user guides |
| R8 ✓ | Cancel queued payments on safety limit changes, show warnings and signing details for every step, and offer separate approvals in terminal sessions. | `vault/`, design |

Acceptance for every P task: component checks pass; behaviour matches the
DESIGN section named in the task; new behaviour has tests; DESIGN updated if
the design changed.

## S — Website (`site/`)

| ID | Task | Depends on |
| --- | --- | --- |
| S1 ✓ | Scaffold from `pgsty/oink-starter`, pin OINK v1.8.0, `github_subdir: site`, GitHub Pages workflow | M1 |
| S2 ✓ | Home landing (`data/home/en.yaml`), How it works, Security pages; Docs (getting started, guides, reference) | S1 |
| S3 | Download page, release index and draft template implemented and build-tested. Desktop/mobile light and dark visual review pending. | S1 |
| S4 ✓ | Publish the StealthVault 0.1.1 private-payments demo and poster with the site, on the homepage and in the stealth-payments guide. Upgrade OINK to v1.9.0. | P10 |
| S5 ✓ | Publish the 0.2.1 Sepolia downloads, verified checksums and upgrade notes. | S3 |

*Done when:* `make site` builds with no warnings and the page reads well on
mobile and desktop in light and dark mode.

## B — Backlog (DESIGN §16)

- [x] Automate desktop and Chrome version proposals, release tags, and candidate builds.
- [ ] Dependency allowlist test + `govulncheck`
- [ ] Approval-code modulo bias fix
- [ ] `password` command (re-wrap)
- [ ] Drop `core/types` and geth `accounts/keystore` (geth as test oracle)
- [x] Linux CI compares two `nogui` builds. Prereleases include `SHA256SUMS`.
- [ ] Unlock/save benchmarks (1k, 10k records)
- [ ] Monthly WalletChan sync (recurring)
  - [x] December 2026 — synced upstream master through `6bcbaa26`.

## Reliability follow-ups

Group related fixes in one review. A check mark records implementation. The [release notes](../site/content/release/) identify published builds.

- [x] **R1 Recover a private payment after nonce replacement.**
- [x] **R10 Recover private sends after account removal or a missing payment event.**
- [x] **R14 Recheck payment receipts before retry and resolve interrupted steps at finality.** (`walletchan/`, design and payment guide)
- [x] **R2 Isolate desktop scan progress by owner.**
- [x] **R3 Limit desktop discovery to the selected account.**
- [x] **R12 Migrate interrupted desktop scans and reset progress when the receiving profile changes.**
- [x] **R4 Report private balance freshness independently.**
- [x] **W2 Enforce extension lint.** See [extension baseline](#w--extension-baseline).
- [x] **R6 Verify release provenance and historical Chrome upgrades.**
- [x] **R7 Align the product guides, names and roadmap with current behaviour.**
- [x] **R13 Correct the recovery guides and remove duplicate draft release notes.**
- [x] **R15 Automate verified Sepolia prereleases and website PRs.** (`.github/`, release configuration, release and packaging guides)
- [x] **R16 Align agent guidance and verify packaged Chrome upgrades locally and in CI.**
