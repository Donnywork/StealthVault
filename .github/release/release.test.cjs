const assert = require("node:assert/strict");
const { execFileSync } = require("node:child_process");
const { createHash } = require("node:crypto");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const test = require("node:test");
const { collect, packages, publish } = require("./publish.cjs");
const { pages, propose } = require("./website.cjs");

const version = "0.2.10";
const tag = "vault-v" + version;
const sha = "a".repeat(40);
const digest = data => createHash("sha256").update(data).digest("hex");
const repo = { owner: "Donnywork", repo: "StealthVault" };
const files = Object.fromEntries(Object.values(packages(version)).flat().map(n => [n, Buffer.from(n)]));

test("accept the actual artifact layout and reject missing, corrupt or stale packages", t => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "sv-release-"));
  t.after(() => fs.rmSync(tmp, { recursive: true, force: true }));
  const root = path.join(tmp, "candidates");
  for (const [runner, platform] of [
    ["Windows-X64", "windows-amd64"], ["Linux-X64", "linux-amd64"], ["macOS-ARM64", "darwin-arm64"],
  ]) {
    const dir = path.join(root, "vault-candidate-" + runner, version, platform);
    fs.mkdirSync(dir, { recursive: true });
    let sums = "";
    for (const [name, data] of Object.entries(files)) {
      if (!name.includes(platform)) continue;
      fs.writeFileSync(path.join(dir, name), data);
      sums += `${digest(data)}  ${name}\n`;
    }
    fs.writeFileSync(path.join(dir, "SHA256SUMS"), sums);
  }
  assert.throws(() => collect(root, version, sha));
  const wallet = path.join(root, "chrome-extension");
  fs.mkdirSync(wallet);
  const key = fs.readFileSync("vault/internal/chromereg/release-public-key.der", "base64");
  fs.writeFileSync(path.join(tmp, "manifest.json"), JSON.stringify({ version, key, permissions: ["nativeMessaging"] }));
  fs.writeFileSync(path.join(tmp, "SOURCE_CODE.txt"),
    `Corresponding source: https://github.com/Donnywork/StealthVault/tree/${sha}/walletchan\n`);
  execFileSync("zip", ["-q", path.join(wallet, `StealthVault-Wallet-Chrome-Extension-${version}.zip`),
    "manifest.json", "SOURCE_CODE.txt"], { cwd: tmp });
  assert.equal(Object.keys(collect(root, version, sha)).length, 5);
  assert.throws(() => collect(root, version, "b".repeat(40)));
  fs.writeFileSync(path.join(root, "vault-candidate-Linux-X64", version, "linux-amd64",
    `StealthVault-${version}-linux-amd64.deb`), "tampered");
  assert.throws(() => collect(root, version, sha));
});

function mock() {
  const draft = { id: 10, target_commitish: sha, tag_name: tag, draft: true, prerelease: true, assets: [] };
  const ref = { object: { sha } };
  const uploads = {};
  const repos = {
    listReleases: async () => ({ data: [draft] }),
    getRelease: async () => ({ data: structuredClone(draft) }),
    uploadReleaseAsset: async ({ release_id, data, name }) => {
      assert.equal(release_id, draft.id);
      assert(!uploads[name]);
      uploads[name] = data;
      draft.assets.push({ name, state: "uploaded", digest: "sha256:" + digest(data) });
    },
    updateRelease: async options => {
      assert.equal(options.release_id, draft.id);
      assert.equal(options.make_latest, "false");
      assert.equal(options.prerelease, true);
      assert.equal(options.draft, false);
      assert.equal(draft.assets.length, 6);
      assert.match(options.body, /unsigned/);
      Object.assign(draft, options, { published_at: "2026-12-16T00:00:00Z" });
      return { data: draft };
    },
  };
  const git = { getRef: async () => ({ data: ref }) };
  const run = () => publish({ rest: { git, repos } }, repo, version, sha, files);
  return { draft, ref, repos, uploads, run };
}

test("resume a partial upload and verify the five hashes before publishing once", async () => {
  const { run, repos, uploads, draft } = mock();
  const upload = repos.uploadReleaseAsset;
  repos.uploadReleaseAsset = async options => {
    if (draft.assets.length === 2) throw Error("interrupted");
    await upload(options);
  };
  await assert.rejects(run, /interrupted/);
  assert(draft.draft);
  repos.uploadReleaseAsset = upload;
  const site = await run();
  assert(!draft.draft);
  assert.equal(site.sums, uploads.SHA256SUMS.toString());
  assert.equal(site.sums, Object.keys(files).sort().map(n => digest(files[n]) + "  " + n + "\n").join(""));
  repos.updateRelease = () => assert.fail("republished");
  assert.deepEqual(await run(), site);
});

test("reject production, wrong tag, wrong target and mismatched draft assets", async () => {
  for (const changes of [{ prerelease: false }, { tag_name: "other" }, { target_commitish: "main" },
    { assets: [{ name: "other" }] }, { assets: [{ name: "SHA256SUMS", state: "uploaded", digest: "wrong" }] }]) {
    const { draft, run, uploads } = mock();
    Object.assign(draft, changes);
    await assert.rejects(run);
    assert(draft.draft);
    assert.deepEqual(uploads, {});
  }
});

test("a moved tag or changed server digest after upload leaves the release unpublished", async () => {
  for (const mutate of [
    ({ ref }) => { ref.object.sha = "b".repeat(40); },
    ({ draft }) => { draft.assets[0].digest = "sha256:wrong"; },
  ]) {
    const ctx = mock();
    const upload = ctx.repos.uploadReleaseAsset;
    ctx.repos.uploadReleaseAsset = async options => {
      await upload(options);
      if (options.name === "SHA256SUMS") mutate(ctx);
    };
    await assert.rejects(ctx.run);
    assert(ctx.draft.draft);
  }
});

test("generate the release page and current links without downgrading the website", async () => {
  const site = await mock().run();
  const read = file => fs.readFileSync(file, "utf8");
  const data = "site/data/download/stealthvault.yaml";
  const previous = read(data).match(/^version: "([^"]+)"/m)[1];
  const changes = pages(site, file => read(file).replaceAll(previous, "0.2.9"));
  assert(changes[data].includes("tag: " + tag));
  assert(changes["site/content/download.md"].includes(`/${tag}/StealthVault-Wallet-Chrome-Extension-${version}.zip`));
  assert(changes["site/content/docs/overview/status.md"].includes(version));
  assert(changes[`site/content/release/vault-${version}.md`].includes(site.sums));
  assert.equal(pages(site, file => changes[file]), undefined);
  assert.equal(pages(site, file => changes[file].replaceAll(version, "0.3.0")), undefined);
  assert.throws(() => packages("../0.2.1"));
});

test("open one website PR and recover if the PR request fails after branch creation", async () => {
  const release = { ...await mock().run(), version: "99.0.0" };
  const branches = [], requests = [];
  const git = {
    listMatchingRefs: async () => ({ data: branches }),
    createTree: async ({ tree }) => {
      assert.equal(tree.length, 4);
      assert(tree.every(f => f.path.startsWith("site/")));
      return { data: { sha: "tree" } };
    },
    createCommit: async () => ({ data: { sha: "commit" } }),
    createRef: async ({ ref }) => branches.push({ ref }),
  };
  const pulls = {
    list: async () => ({ data: requests }),
    create: async () => { throw Error("interrupted"); },
  };
  const run = () => propose({ rest: { git, pulls } }, repo, release);
  await assert.rejects(run, /interrupted/);
  pulls.create = async options => requests.push(options);
  await run();
  await run();
  assert.equal(branches.length, 1);
  assert.equal(requests.length, 1);
  assert.equal(requests[0].base, "main");
  assert.equal(requests[0].head, "site/vault-v99.0.0");
});
