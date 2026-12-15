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
make site        # Production documentation build
make check       # All three
```

## Workflow

Open a PR for each change. Use a Conventional Commit subject and a bullet-point body so the release bot can determine the version. Start the PR description with a Summary explaining what changes and why. The maintainer reviews it and merges with **Create a merge commit** to preserve commit IDs and WalletChan subtree history. See the [contributor instructions](AGENTS.md) and [PR template](.github/pull_request_template.md).

CI runs checks for the components a change affects. Changes to shared envelope fixtures run both desktop and Chrome checks. Changes to Hugo pages run the site build.

### Pulling upstream WalletChan

Start from an up-to-date local `main` and run `make sync-walletchan`. This creates a dated branch and pulls a squashed snapshot directly from upstream `walletchan/walletchan` into `walletchan/`. Pulling from a fork that already contains our changes can revert them.

Resolve conflicts using the [fork change log](walletchan/CHANGES.md). For lockfile conflicts, take the upstream lockfile and run `pnpm install` inside `walletchan/`. Run `make check`, then push the branch and open a PR. Sync monthly or sooner for upstream security fixes.

### Sending a fix upstream

For a generic WalletChan fix, start a branch from upstream `master` in a checkout of your WalletChan fork. Export the fix from this repository with `git format-patch -1 <commit> --relative=walletchan --stdout` and apply it with `git am` in the fork. Push the branch and open a PR against `walletchan/walletchan`.

### Releases

Release Please proposes one version for the desktop packages and Chrome ZIP. A fix or performance improvement bumps the patch, a compatible feature bumps the minor version, and a breaking change bumps the major version, including before 1.0.

When the maintainer merges the release PR, the **Release** workflow creates the `vault-vX.Y.Z` tag, opens a draft release and builds both packages from that revision. Download the artifacts from the workflow run. If a build fails, rerun its failed jobs. For a tag using this workflow, rebuild either package with `gh workflow run vault.yml --ref vault-vX.Y.Z` or `gh workflow run extension.yml --ref vault-vX.Y.Z`.

See [Chrome release builds and the historical 0.1.1 exception](site/content/docs/get-started/build.md) before comparing ZIPs.

Verify the packages and combined checksums, complete signing for a production release, then attach the files and publish the draft. Publishing locks the tag and assets and generates the release attestation. See the [packaging and signing guide](vault/docs/PACKAGING.md) and [site release instructions](site/README.md#publish-desktop-release-notes).
