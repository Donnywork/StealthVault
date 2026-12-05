import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium, expect } from "@playwright/test";

const extension = fileURLToPath(new URL("../build/", import.meta.url));
const address = "0x09DaF397905914ED84fAB19D1F93df7488620ea5";
const profile = await mkdtemp(join(tmpdir(), "stealthvault-smoke-"));
let browser;

async function assertShield(container) {
  const image = container.locator('img[src="/stealthvault-icon.png"]').last();
  await expect(image).toBeVisible();
  await expect.poll(() => image.evaluate(el => el.complete && el.naturalWidth > 0)).toBe(true);
}

try {
  browser = await chromium.launchPersistentContext(profile, {
    executablePath: process.argv[2] ?? chromium.executablePath(),
    headless: true,
    args: [
      "--disable-extensions-except=" + extension, "--load-extension=" + extension,
      "--disable-background-networking", "--host-resolver-rules=MAP * ~NOTFOUND",
    ],
    ignoreDefaultArgs: ["--disable-extensions"],
  });
  const worker = browser.serviceWorkers()[0] ?? await browser.waitForEvent("serviceworker");
  const origin = "chrome-extension://" + new URL(worker.url()).host;
  const page = await browser.newPage();
  await page.goto(origin + "/onboarding.html");
  await assertShield(page);
  await page.getByRole("button", { name: "Connect StealthVault desktop" }).click();
  await page.getByRole("textbox", { name: "StealthVault address" }).fill(address);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  const password = randomUUID() + "aA1!";
  const fields = page.locator('input[type="password"]');
  await fields.first().fill(password);
  await fields.last().fill(password);
  await page.getByRole("button", { name: "Create wallet", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Your wallet is ready" })).toBeVisible({ timeout: 20_000 });
  await assertShield(page.getByRole("img", { name: "Wallet ready" }));

  await page.goto(origin + "/index.html");
  const link = page.getByRole("link", { name: "View active address on Ethereum Sepolia explorer" });
  await expect(link).toHaveAttribute("href", "https://sepolia.etherscan.io/address/" + address.toLowerCase());
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(page.getByRole("button", { name: /Network Ethereum Sepolia/ })).toBeVisible();

  const lock = await page.evaluate(() => chrome.runtime.sendMessage({ type: "lockWallet" }));
  assert.equal(lock.success, true);
  await page.reload();
  await expect(page.getByRole("button", { name: "Unlock", exact: true })).toBeVisible();
  await assertShield(page);
  console.log("Passed desktop-account onboarding, success and lock artwork, Sepolia explorer and Send.");
} finally {
  await browser?.close();
  await rm(profile, { recursive: true, force: true });
}
