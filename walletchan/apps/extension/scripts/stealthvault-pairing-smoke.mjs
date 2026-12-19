// Run from the extension directory with the packaged svault path, release version and directory containing both historical ZIPs.
import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { createHash, randomUUID } from "node:crypto";
import { mkdir, mkdtemp, readFile, readdir, rm } from "node:fs/promises";
import { once } from "node:events";
import { createInterface } from "node:readline";
import { join, resolve } from "node:path";
import { chromium, expect } from "@playwright/test";
import { beginLegacyOnboarding } from "./stealthvault-legacy-onboarding.mjs";

const [binary, version, priorDir, executablePath] = process.argv.slice(2);
const host = "com.donnywork.stealthvault";
const releaseID = "chdonllkebcdekknfckbcfldgfhmglaj";
const release = `zip/StealthVault-Wallet-Chrome-Extension-${version}.zip`;

const root = await mkdtemp("/tmp/sv-pair-");

function unpack(zip, directory) {
  execFileSync("unzip", ["-qo", zip, "-d", directory]);
}
async function unpackPrior(priorVersion, expectedHash, directory) {
  const zip = join(priorDir, `StealthVault-Wallet-Chrome-Extension-${priorVersion}.zip`);
  const digest = createHash("sha256").update(await readFile(zip)).digest("hex");
  assert.equal(digest, expectedHash, "Unexpected historical ZIP for " + priorVersion);
  unpack(zip, directory);
}
function paths(name) {
  const home = join(root, name);
  // Use Chrome's per-user registration location as this isolated Chromium profile.
  const profile = process.platform === "darwin"
    ? join(home, "Library/Application Support/Google/Chrome")
    : join(home, ".config/google-chrome");
  const env = {
    ...process.env, HOME: home, CHROME_USER_DATA_DIR: profile,
    XDG_RUNTIME_DIR: home, XDG_CONFIG_HOME: join(home, ".config"),
  };
  return { profile, env };
}
function install(env, id) {
  execFileSync(binary, ["browser", "install", ...(id ? [id] : [])], { env });
}
async function withWallet(directory, { profile, env }, test) {
  await mkdir(profile, { recursive: true });
  const browser = await chromium.launchPersistentContext(profile, {
    executablePath: executablePath ?? chromium.executablePath(),
    headless: true,
    env,
    args: [
      "--load-extension=" + directory, "--disable-extensions-except=" + directory,
      "--disable-background-networking", "--host-resolver-rules=MAP * ~NOTFOUND",
    ],
    ignoreDefaultArgs: ["--disable-extensions"],
  });
  try {
    const worker = browser.serviceWorkers()[0] ?? await browser.waitForEvent("serviceworker");
    const page = await browser.newPage();
    const id = new URL(worker.url()).hostname;
    await page.goto(`chrome-extension://${id}/onboarding.html`);
    await test(page, id);
  } finally {
    await browser.close();
  }
}
async function ping(page) {
  return page.evaluate(host => new Promise(resolve => {
    const port = chrome.runtime.connectNative(host);
    port.onDisconnect.addListener(() => resolve({ error: chrome.runtime.lastError?.message }));
    port.onMessage.addListener(reply => {
      resolve(reply);
      port.disconnect();
    });
    port.postMessage({ v: 1, id: "qa", method: "ping" });
  }), host);
}
async function shareAccount(page, env) {
  const terminal = spawn("python3", [resolve("../../../vault/tests/chrome_release.py"), binary], {
    env, stdio: ["pipe", "pipe", "inherit"],
  });
  const ended = once(terminal, "exit");
  const lines = createInterface({ input: terminal.stdout });
  try {
    const { value: address } = await lines[Symbol.asyncIterator]().next();
    assert.match(address ?? "", /^0x[0-9a-fA-F]{40}$/);
    assert.deepEqual(await ping(page), ready);
    await page.getByRole("button", { name: "Get addresses from desktop vault" }).click();
    terminal.stdin.write("share\n");
    await expect(page.getByRole("option", { name: address })).toBeAttached();
  } finally {
    terminal.stdin.end();
    lines.close();
    const [code] = await ended;
    assert.equal(code, 0, "disposable terminal failed");
  }
}

const ready = { v: 1, id: "qa", result: { ready: true } };
try {
  for (const first of ["desktop", "extension"]) {
    const location = paths(first);
    const dir = join(root, first + " install", "wallet");
    await mkdir(dir, { recursive: true });
    unpack(release, dir);
    await mkdir(location.env.HOME, { mode: 0o700 });
    if (first === "desktop") install(location.env);
    await withWallet(dir, location, async (page, id) => {
      assert.equal(id, releaseID);
      assert.equal(await page.evaluate(() => chrome.runtime.getManifest().version), version);
      await page.getByRole("button", { name: "Connect StealthVault desktop" }).click();
      await expect(page.getByRole("button", { name: "Get addresses from desktop vault" })).toBeVisible();
      assert.equal(await page.evaluate(() => chrome.permissions.contains({ permissions: ["nativeMessaging"] })), true);
      if (first === "extension") {
        const before = await ping(page);
        assert.match(before.error, /host not found/i);
        install(location.env);
      }
      await shareAccount(page, location.env);
    });
    console.log("Release connected on first use with " + first + " installed first.");
  }

  // The 0.1.0 asset has a folder-derived ID. Updating its files cannot migrate storage.
  const legacy = paths("legacy");
  const legacyDir = join(root, "legacy wallet");
  await unpackPrior("4.4.0", "854bf50d12d6c28dc778e9403370a84f4dd01b0d18f307d1e970d13e8fb5a87c", legacyDir);
  await withWallet(legacyDir, legacy, async (page, id) => {
    assert.notEqual(id, releaseID);
    assert.equal(await page.evaluate(() => chrome.runtime.getManifest().version), "4.4.0");
  });
  console.log("The 0.1.0 wallet uses a separate Chrome origin.");

  const location = paths("upgrade");
  await mkdir(location.env.HOME, { mode: 0o700 });
  const dir = join(root, "old wallet folder");
  await unpackPrior("0.1.1", "f53d7d0e69159ba72db0fe5ae60044157a459bc42eb03d28f969e938253953dd", dir);
  const password = randomUUID() + "aA1!";
  const address = "0x09DaF397905914ED84fAB19D1F93df7488620ea5";
  let previousID;
  await withWallet(dir, location, async (page, id) => {
    assert.equal(id, releaseID);
    assert.equal(await page.evaluate(() => chrome.runtime.getManifest().version), "0.1.1");
    previousID = id;
    install(location.env);
    const initializationId = await beginLegacyOnboarding(page);
    await page.evaluate(async ({ address, password, initializationId }) => {
      const call = async message => {
        const reply = await chrome.runtime.sendMessage(message);
        if (!reply?.success) throw Error(reply?.error || "Could not create disposable legacy account");
        return reply;
      };
      await call({ type: "initializeOnboardingCredential", initializationId, credential: "pk-only-mode", password });
      await call({ type: "addLocalVaultAccount", address, displayName: "Legacy QA" });
      await call({ type: "completeOnboardingInitialization", initializationId });
      await call({ type: "lockWallet" });
    }, { address, password, initializationId });
  });
  // Replace only extension program files while Chrome is closed. Leave its profile untouched.
  for (const entry of await readdir(dir)) await rm(join(dir, entry), { recursive: true, force: true });
  unpack(release, dir);
  install(location.env); // Upgrading the desktop must preserve the existing authorization.
  const manifest = JSON.parse(await readFile(join(location.profile, "NativeMessagingHosts", host + ".json")));
  assert.deepEqual(manifest.allowed_origins, ["chrome-extension://" + previousID + "/"]);
  await withWallet(dir, location, async (page, id) => {
    assert.equal(id, previousID);
    assert.equal(await page.evaluate(() => chrome.runtime.getManifest().version), version);
    await page.goto(`chrome-extension://${id}/index.html`);
    await page.locator('input[type="password"]').fill(password);
    await page.getByRole("button", { name: "Unlock", exact: true }).click();
    await expect(page.getByRole("link", { name: "View active address on Ethereum Sepolia explorer" }))
      .toHaveAttribute("href", "https://sepolia.etherscan.io/address/" + address.toLowerCase());
  });
  console.log("Stable-ID wallet updated from 0.1.1 in place with the same origin, desktop registration, account and password.");
} finally {
  await rm(root, { recursive: true, force: true });
}
