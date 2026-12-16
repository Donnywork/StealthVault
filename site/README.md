# Run the StealthVault website locally

The website uses Hugo. The repository's [Makefile](../Makefile) has two site targets. Use `make site-dev` while editing and `make site` to check the production build.

## Start the preview

Install Git, GNU Make, Go and Hugo. To match CI, use Go 1.27.4 and Hugo 0.171.0. The [site module](go.mod) pins the OINK theme and the [Site workflow](../.github/workflows/site.yml) pins Hugo.

From a fresh checkout, run these commands. If you already have the repository, run just `make site-dev` from its root.

```sh
git clone https://github.com/Donnywork/StealthVault.git
cd StealthVault
make site-dev
```

The first run needs internet access to download the theme. Open the address Hugo prints, normally [http://localhost:1313/StealthVault/](http://localhost:1313/StealthVault/). Choose **Get started** on the homepage to see the desktop and wallet guides.

## Make an edit

| To change | Edit |
| --- | --- |
| Homepage copy, sections and buttons | [data/home/en.yaml](data/home/en.yaml) |
| Getting-started guides and reference pages | [content/docs/](content/docs/) |
| Site colors and layout overrides | [assets/css/project.css](assets/css/project.css) |
| Navigation settings, theme options and the production URL | [hugo.yml](hugo.yml) |

Leave the preview running, save a source file, and check the updated page in your browser. Press **Ctrl+C** in the terminal to stop the server.

## Build for GitHub Pages

From the repository root, run the same production build that CI runs on site changes.

```sh
make site
```

The generated homepage is at `site/public/index.html`. Hugo rebuilds this directory, and Git ignores it. Commit your changes to the source files. After a site change merges to `main`, the Site workflow publishes the build to [GitHub Pages](https://donnywork.github.io/StealthVault/).

If your terminal is already in `site/`, use `make -C .. site-dev` to preview or `make -C .. site` to build.

## Publish desktop release notes

The Download page links to the tagged GitHub release. Its channel title identifies whether the download is a testnet prerelease or a signed production release.

For a Sepolia prerelease, the Release workflow opens a website PR after publication. Review the version and links on Download and Project status, add any migration instructions to the release note and check its five entries against the published `SHA256SUMS`. Run `make site` at the repository root. Merge with **Create a merge commit** to deploy through Pages. If opening the PR failed, rerun the website job. It reuses the version branch and skips an existing PR.

For production releases or a manual update, follow these steps.

1. Publish the desktop packages and companion Chrome ZIP on the tagged GitHub release. To reproduce the ZIP locally, check out the tag and run `pnpm install --frozen-lockfile` and `SVAULT_VERSION=X.Y.Z pnpm zip` in `walletchan/`, using the tag’s version. Check the manifest version and packaged source notice, and include the ZIP’s SHA-256 in the shared `SHA256SUMS`. Link the ready-to-load ZIP from the Download page. For testnet prereleases, mark the release as a prerelease and state the signing status of the packages and checksum list. For production releases, follow the [signing guide](../vault/docs/PACKAGING.md#sign-a-production-release).
2. From `site/`, generate the release note with `hugo new content release/vault-X.Y.Z.md`, using the numeric version in place of `X.Y.Z`. The archetype creates a draft with the matching tag. Add the changes and upgrade steps, replace the checksum placeholder with the exact published lines, then set `draft: false`.
3. In `data/download/stealthvault.yaml`, set the version, tag and channel title for that release and set `published: true`. Update the Download and Project status pages. Run `make -C .. site` and check the asset links and checksums against the published files before merging.
