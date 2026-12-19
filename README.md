# StealthVault

StealthVault is an Ethereum wallet for the **Sepolia testnet**. Its Chrome extension prepares transactions and broadcasts them. The offline desktop vault holds the spending keys, decodes each request and shows you the amount, recipient and fees before you approve. Use fresh testnet keys.

[Download the desktop app and Chrome wallet](https://donnywork.github.io/StealthVault/download/) · [Get started](https://donnywork.github.io/StealthVault/docs/get-started/) · [Watch the private-payments demo (2 min 55 sec)](https://donnywork.github.io/StealthVault/#demo)

## Repository

| Directory | What’s inside |
| --- | --- |
| [vault/](vault/) | Offline signer in Go. The `svault` binary provides the desktop app, terminal interface, CLI and native-messaging host. |
| [walletchan/](walletchan/) | StealthVault Wallet, a modified version of [WalletChan](https://github.com/walletchan/walletchan). The [change log](walletchan/CHANGES.md) records our modifications. |
| [fixtures/envelope/](fixtures/envelope/) | Shared request and response examples tested by the vault and extension. |
| [site/](site/README.md) | Hugo documentation site and local preview instructions. |
| [docs/](docs/) | [Architecture](docs/DESIGN.md), [roadmap](docs/ROADMAP.md) and [migration history](docs/MIGRATION.md). |

Licenses vary by component. See the [license overview](LICENSE.md).

## Build and test

Follow the [build guide](site/content/docs/get-started/build.md) for prerequisites and platform-specific steps. From the repository root, run the check for the component you changed.

```sh
make vault       # Desktop checks
make extension   # Chrome wallet lint, typecheck and integration tests
make extension-ci # Also rebuild the ZIP twice and test Chromium onboarding, pairing and upgrades
make site        # Production documentation build
make check       # Desktop, extension and site checks without packaged Chrome tests
```

For Chrome changes, run `make extension-ci` on macOS or Linux before handoff.
It includes `make extension`, installs the Playwright Chromium build, downloads
two checksum-pinned historical ZIPs and uses disposable browser profiles.
See [release checks](docs/SEPOLIA_RELEASE_QA.md#automated-check-for-each-proposed-release)
for prerequisites and troubleshooting.

## Workflow

Open a PR for each change. Use a Conventional Commit subject and a bullet-point body so the release bot can determine the version. Start the PR description with a Summary explaining what changes and why. The maintainer reviews it and merges with **Create a merge commit** to preserve commit IDs and WalletChan subtree history. See the [contributor instructions](AGENTS.md) and [PR template](.github/pull_request_template.md).

CI runs checks for the components a change affects. Changes to shared envelope fixtures run both desktop and Chrome checks. Changes to Hugo pages run the site build.

After each push, confirm the expected checks started for the current PR commit.
Watch them with `gh pr checks <PR> --watch` and read the first failing step with
`gh run view <run-id> --log-failed`. Report readiness only after the latest
commit passes the applicable checks. Record any failed attempt and its resolution.

### Pulling upstream WalletChan

Start from an up-to-date local `main` and run `make sync-walletchan`. This creates a dated branch and pulls a squashed snapshot directly from upstream `walletchan/walletchan` into `walletchan/`. Pulling from a fork that already contains our changes can revert them.

Resolve conflicts using the [fork change log](walletchan/CHANGES.md). For lockfile conflicts, take the upstream lockfile and run `pnpm install` inside `walletchan/`. Run `make check` and `make extension-ci`, then push the branch and open a PR. Sync monthly or sooner for upstream security fixes.

### Sending a fix upstream

For a generic WalletChan fix, start a branch from upstream `master` in a checkout of your WalletChan fork. Export the fix from this repository with `git format-patch -1 <commit> --relative=walletchan --stdout` and apply it with `git am` in the fork. Push the branch and open a PR against `walletchan/walletchan`.

### Releases

Release Please proposes one version for the desktop packages and Chrome ZIP. A fix or performance improvement bumps the patch, a compatible feature bumps the minor version, and a breaking change bumps the major version, including before 1.0.

Review the version and notes before merging the release PR. **Merging authorizes automatic publication of the Sepolia prerelease.** The [Release workflow](.github/workflows/release.yml) creates the tag and draft, then builds the desktop packages and Chrome ZIP from that commit. It checks the artifacts, combines the five SHA-256 hashes, uploads the files and `SHA256SUMS`, and compares GitHub's digests before publishing. Publication locks the tag and assets. The workflow then opens a [website PR](site/README.md#publish-desktop-release-notes) for maintainer review.

If a build or upload fails, rerun failed jobs on the original Release run. Identical uploads are reused. Inspect any mismatched or unexpected draft files before retrying. A failed website step can be retried independently after publication. Standalone Vault and Extension runs only build candidates.

Keep `draft: true` in [release-please-config.json](release-please-config.json). For a production proposal, set `prerelease` to `false` and review the proposal text. Production drafts require separate [signing, verification and maintainer approval](vault/docs/PACKAGING.md#sign-a-production-release).

See [Chrome release builds and the historical 0.1.1 exception](site/content/docs/get-started/build.md) before comparing ZIPs. Run `node --test .github/release/*.test.cjs` from the repository root to exercise publication and recovery without contacting GitHub.
