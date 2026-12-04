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
