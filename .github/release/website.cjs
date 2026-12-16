const assert = require("node:assert/strict");
const fs = require("node:fs");
const { execFileSync } = require("node:child_process");
const { signing, packages } = require("./publish.cjs");

function pages({ version, date, sums }, read) {
  packages(version); // Validate before constructing paths.
  const data = "site/data/download/stealthvault.yaml";
  const download = "site/content/download.md";
  const status = "site/content/docs/overview/status.md";
  const note = `site/content/release/vault-${version}.md`;
  const settings = read(data);
  const previous = settings.match(/^version: "(\d+\.\d+\.\d+)"$/m)?.[1];
  assert(previous && settings.includes(`tag: vault-v${previous}\n`));
  assert(settings.includes("title: Desktop testnet prerelease"), "Check the download channel");
  if (previous.localeCompare(version, "en", { numeric: true }) >= 0) return;
  const url = `https://github.com/Donnywork/StealthVault/releases/tag/vault-v${version}`;
  const changes = {
    [data]: settings.replaceAll(previous, version),
    [note]: `---
title: "StealthVault ${version} testnet prerelease"
date: ${new Date(date).toISOString()}
draft: false
release_url: ${url}
---

Upgrade the desktop vault and Chrome wallet together to version ${version}.
[See what changed on GitHub](${url}) or [download and install](/download/).

{{< release-card >}}

## Verify your download

Compare the SHA-256 digest of your download with the matching entry below.
${signing}

\`\`\`checksums {algo="sha256" group="auto"}
${sums}\`\`\`
`,
  };
  for (const file of [download, status]) {
    const before = read(file);
    assert(before.includes(previous), `Check the version in ${file}`);
    changes[file] = before.replaceAll(previous, version);
  }
  return changes;
}

async function propose(github, repo, release) {
  const { version } = release;
  const changes = pages(release, file => fs.readFileSync(file, "utf8"));
  if (!changes) return;
  const branch = `site/vault-v${version}`;
  const head = repo.owner + ":" + branch;
  const { data: pulls } = await github.rest.pulls.list({ ...repo, head, base: "main", state: "all" });
  if (pulls.length) return;
  // Recover a branch created before a failed PR request without force-pushing.
  const { data: refs } = await github.rest.git.listMatchingRefs({ ...repo, ref: "heads/" + branch });
  if (!refs.some(r => r.ref === "refs/heads/" + branch)) {
    const rev = ref => execFileSync("git", ["rev-parse", ref], { encoding: "utf8" }).trim();
    const { data: tree } = await github.rest.git.createTree({
      ...repo, base_tree: rev("HEAD^{tree}"),
      tree: Object.entries(changes).map(([path, content]) => ({ path, content, mode: "100644", type: "blob" })),
    });
    const { data: commit } = await github.rest.git.createCommit({
      ...repo, tree: tree.sha, parents: [rev("HEAD")],
      message: `docs(site): update downloads for StealthVault ${version}\n\n- Link the Sepolia prerelease and list the published checksums`,
    });
    await github.rest.git.createRef({ ...repo, ref: "refs/heads/" + branch, sha: commit.sha });
  }
  await github.rest.pulls.create({
    ...repo, head: branch, base: "main", title: `Update Sepolia downloads for StealthVault ${version}`,
    body: `## Summary

Point visitors to the [published Sepolia prerelease](https://github.com/Donnywork/StealthVault/releases/tag/vault-v${version}).

## What changed

Update the Download and Project status pages and add the ${version} release note.

## Verification

Release CI verified all five files and the combined SHA256SUMS against GitHub. Check the Site build before merging.

## Review notes

Add any version-specific migration instructions. Use **Create a merge commit**.`,
  });
}

module.exports = { pages, propose };
