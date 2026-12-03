/** Run against the packaged extension. An optional CLI argument selects a local Chromium executable. */
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { chromium, expect } from "@playwright/test";
import { encodeAbiParameters, keccak256, numberToHex, parseTransaction, type Hex } from "viem";
import { generatePrivateKey, privateKeyToAccount } from "viem/accounts";
import { completeOnboarding, getOnboardingPage, waitForExtensionWorker } from "./extension-runtime-qa-support";

const fixture = async (file: string) => JSON.parse(await readFile(new URL(`../tests/stealth/${file}`, import.meta.url), "utf8"));
const runtime = await fixture("sepolia-runtime.json");
const keys: Hex = (await fixture("sdk_vectors.json")).vectors[0].metaAddress;
const metaAddress = `st:eth:${keys}`;
const signer = privateKeyToAccount(generatePrivateKey());
const rpcUrl = "https://registration.qa.invalid/";
const build = fileURLToPath(new URL("../build", import.meta.url));
const blockHash = (number: bigint) => numberToHex(number, { size: 32 });
let finalized = false;
let receiptsRateLimited = false;
let transactionHash: Hex | undefined;
let broadcasts = 0;

const context = await chromium.launchPersistentContext("", {
  channel: "chromium", executablePath: process.argv[2], headless: true,
  viewport: { width: 390, height: 760 },
  args: [`--disable-extensions-except=${build}`, `--load-extension=${build}`],
});
try {
  await context.route(/^https?:/, async (route) => {
    if (route.request().url() !== rpcUrl) return route.abort();
    const { method, params, id } = route.request().postDataJSON();
    let result;
    switch (method) {
      case "eth_chainId": result = "0xaa36a7"; break;
      case "eth_getCode": result = params[0].toLowerCase().startsWith("0x6538") ? runtime.registry : runtime.announcer; break;
      case "eth_call":
        assert.equal(params[1], "finalized");
        result = encodeAbiParameters([{ type: "bytes" }], [finalized ? keys : "0x"]);
        break;
      case "eth_getTransactionCount": result = "0x0"; break;
      case "eth_getBalance": result = "0xde0b6b3a7640000"; break;
      case "eth_maxPriorityFeePerGas": case "eth_gasPrice": result = "0x10"; break;
      case "eth_estimateGas": result = "0xc350"; break;
      case "eth_getBlockByNumber": {
        const number = params[0] === "finalized" ? (finalized ? 105n : 95n) : 100n;
        result = { number: numberToHex(number), hash: blockHash(number), timestamp: "0x65000000", gasLimit: "0x1c9c380", baseFeePerGas: "0x100", transactions: [] };
        break;
      }
      case "eth_sendRawTransaction":
        broadcasts++;
        transactionHash = keccak256(params[0]);
        result = transactionHash;
        break;
      case "eth_getTransactionReceipt":
        if (receiptsRateLimited) {
          return route.fulfill({ status: 429, body: "Rate limited" });
        }
        assert.equal(params[0], transactionHash);
        result = { transactionHash, blockHash: blockHash(100n), blockNumber: "0x64", status: "0x1", type: "0x2", logs: [], from: signer.address };
        break;
      default: throw Error(`Unexpected RPC method ${method}`);
    }
    return route.fulfill({ contentType: "application/json", body: JSON.stringify({ jsonrpc: "2.0", id, result }) });
  });

  const worker = await waitForExtensionWorker(context);
  const extensionId = new URL(worker.url()).host;
  const helper = await getOnboardingPage(context, extensionId);
  await completeOnboarding(helper, "privateKey");
  const message = async (fields: Record<string, unknown>) => {
    const result = await helper.evaluate((msg) => chrome.runtime.sendMessage(msg), fields);
    assert.equal(result?.success, true, result?.error);
    return result;
  };
  const { account } = await message({ type: "addLocalVaultAccount", address: signer.address });
  await message({ type: "setActiveAccount", accountId: account.id });
  await message({ type: "stealthWallet", action: "configure", accountId: account.id, enabled: true, rpcUrl });
  const openReceive = async () => {
    const page = await context.newPage();
    await page.goto(`chrome-extension://${extensionId}/index.html`);
    await page.getByRole("button", { name: "Receive", exact: true }).click();
    return page;
  };
  let page = await openReceive();
  await page.getByLabel("StealthVault meta-address").fill(metaAddress);
  await page.getByRole("button", { name: "Prepare registration" }).click();
  const copyAddress = () => page.getByRole("button", { name: "Copy meta-address", exact: true });
  await expect(copyAddress()).toContainText(metaAddress);
  const request = JSON.parse(await page.locator("textarea[readonly]").inputValue());
  const tx = parseTransaction(request.params.tx);
  if (tx.type !== "eip1559") throw Error("Expected a Sepolia registration envelope");
  const signedTx = await signer.signTransaction(tx);
  await page.getByLabel("Response from StealthVault").fill(JSON.stringify({
    v: 1, id: request.id, result: { signedTx, hash: keccak256(signedTx) },
  }));
  await page.getByRole("button", { name: "Verify and broadcast" }).click();
  await expect(page.getByRole("link", { name: "View transaction" })).toBeVisible();
  await expect(copyAddress()).toContainText(metaAddress);
  await expect(page.getByRole("link", { name: "Public registry" })).toBeHidden();
  await expect(page.getByText("Registered", { exact: true })).toBeHidden();
  await page.close();

  finalized = true;
  receiptsRateLimited = true;
  page = await openReceive();
  // Both deadlines are shorter than the worker's one-minute alarm. No manual receipt check or forced alarm.
  await expect(page.getByText("Tracking delayed", { exact: true })).toBeVisible({ timeout: 5_000 });
  await expect(copyAddress()).toContainText(metaAddress);
  receiptsRateLimited = false;
  await expect(page.getByText("Registered", { exact: true })).toBeVisible({ timeout: 15_000 });
  await expect(page.getByRole("button", { name: "Copy registered meta-address" })).toContainText(metaAddress);
  await expect(page.getByRole("button", { name: "Prepare registration" })).toBeHidden();
  assert.equal(broadcasts, 1);
  console.log("Verified draft, submitted and registered meta-addresses, reopen, and receipt retry in Chromium.");
} finally {
  await context.close();
}
