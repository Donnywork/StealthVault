const assert = require("node:assert/strict");
const { execFileSync } = require("node:child_process");
const { createHash } = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");

const digest = data => createHash("sha256").update(data).digest("hex");
const signing = "The macOS app has an ad hoc signature and no Apple notarization. " +
  "The Windows executable, Linux packages and checksum list are unsigned.";

function packages(version) {
  assert.match(version, /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/);
  return {
    "vault-candidate-Linux-X64": [
      `StealthVault-${version}-linux-amd64.deb`, `svault-nogui-${version}-linux-amd64.tar.gz`,
    ],
    "vault-candidate-Windows-X64": [`StealthVault-${version}-windows-amd64.zip`],
    "vault-candidate-macOS-ARM64": [`StealthVault-${version}-darwin-arm64.zip`],
    "chrome-extension": [`StealthVault-Wallet-Chrome-Extension-${version}.zip`],
  };
}

function checksums(files) {
  return Object.keys(files).sort().map(name => `${files[name]}  ${name}\n`).join("");
}

// Only consume the four artifacts from this workflow run. Keep platform
// directories separate so one SHA256SUMS cannot overwrite another.
function collect(root, version, sha) {
  const groups = packages(version);
  assert.deepEqual(fs.readdirSync(root).sort(), Object.keys(groups).sort());
  const files = {};
  for (const [group, names] of Object.entries(groups)) {
    const chrome = group === "chrome-extension";
    const platform = names[0].match(/-(linux-amd64|darwin-arm64|windows-amd64)\./)?.[1];
    const dir = chrome ? path.join(root, group) : path.join(root, group, version, platform);
    const expected = chrome ? names : [...names, "SHA256SUMS"];
    assert.deepEqual(fs.readdirSync(dir).sort(), expected.sort(), group);
    const hashes = {};
    for (const name of names) {
      const file = path.join(dir, name);
      assert(fs.lstatSync(file).isFile() && fs.statSync(file).size > 0, name);
      files[name] = fs.readFileSync(file);
      hashes[name] = digest(files[name]);
      if (chrome) {
        const read = entry => execFileSync("unzip", ["-p", file, entry], { encoding: "utf8" });
        const manifest = JSON.parse(read("manifest.json"));
        assert.equal(manifest.version, version);
        assert.equal(manifest.key, fs.readFileSync("vault/internal/chromereg/release-public-key.der", "base64"));
        assert(manifest.permissions.includes("nativeMessaging"));
        assert(read("SOURCE_CODE.txt").split("\n").includes(
          `Corresponding source: https://github.com/Donnywork/StealthVault/tree/${sha}/walletchan`));
      }
    }
    if (!chrome) assert.equal(fs.readFileSync(path.join(dir, "SHA256SUMS"), "utf8"), checksums(hashes));
  }
  return files;
}

// A retry may reuse identical files. Never replace or delete a draft asset.
function missing(assets, hashes) {
  const remaining = new Set(Object.keys(hashes));
  for (const asset of assets) {
    assert(remaining.delete(asset.name), `Unexpected or duplicate asset: ${asset.name}`);
    assert.equal(asset.state, "uploaded", asset.name);
    assert.equal(asset.digest, "sha256:" + hashes[asset.name], asset.name);
  }
  return [...remaining];
}

async function publish(github, repo, version, sha, files) {
  const tag = "vault-v" + version;
  const names = Object.values(packages(version)).flat();
  assert.deepEqual(Object.keys(files).sort(), names.sort());
  const hashes = Object.fromEntries(names.map(name => [name, digest(files[name])]));
  const sums = checksums(hashes);
  const assets = { ...files, SHA256SUMS: Buffer.from(sums) };
  hashes.SHA256SUMS = digest(sums);

  // getReleaseByTag only returns published releases. Find the draft by tag.
  const { data: releases } = await github.rest.repos.listReleases({ ...repo, per_page: 100 });
  const release = releases.find(r => r.tag_name === tag);
  assert(release, `No release found for ${tag}`);
  const target = { ...repo, release_id: release.id };
  async function check() {
    const { data: ref } = await github.rest.git.getRef({ ...repo, ref: "tags/" + tag });
    assert.equal(ref.object.sha, sha, "Release tag moved");
    const { data: current } = await github.rest.repos.getRelease(target);
    assert.equal(current.tag_name, tag);
    assert.equal(current.target_commitish, sha);
    assert.equal(current.prerelease, true, "Production releases require maintainer signing and approval");
    return current;
  }

  let current = await check();
  for (const name of missing(current.assets, hashes)) {
    assert(current.draft, "Published release is missing files");
    await github.rest.repos.uploadReleaseAsset({
      ...target, name, data: assets[name],
      headers: { "content-type": "application/octet-stream", "content-length": assets[name].length },
    });
  }
  current = await check();
  assert.deepEqual(missing(current.assets, hashes), []);
  if (current.draft) {
    const intro = "**Sepolia testnet only.** Use fresh test accounts. Upgrade the desktop and Chrome wallet together.";
    const { data } = await github.rest.repos.updateRelease({
      ...target, draft: false, prerelease: true, make_latest: "false",
      body: [intro, signing, current.body].join("\n\n"),
    });
    current = data;
  }
  assert(!current.draft && current.prerelease && current.published_at);
  assert.deepEqual(missing(current.assets, hashes), []);
  return { version, date: current.published_at, sums };
}

module.exports = { collect, publish, signing, packages, checksums };
