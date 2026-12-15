import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { connectNativeVault, DesktopVaultError, NativeVaultClient } from "../../src/chrome/localVault/nativeClient";

function fixture(name: string) {
  return JSON.parse(readFileSync(new URL(`../../../../../fixtures/envelope/${name}.json`, import.meta.url), "utf8"));
}

function mockPort() {
  const sent: { id: string; method: string }[] = [];
  let reply: (message: unknown) => void;
  let disconnected: () => void;
  let closed = 0;
  const port = {
    onMessage: { addListener(fn: typeof reply) { reply = fn; } },
    onDisconnect: { addListener(fn: typeof disconnected) { disconnected = fn; } },
    postMessage(message: (typeof sent)[number]) { sent.push(message); },
    disconnect() { closed++; },
  };
  const client = new NativeVaultClient(port as unknown as chrome.runtime.Port);
  return { client, port, sent, reply: (message: unknown) => reply(message),
    disconnect: () => disconnected(), closed: () => closed };
}
const ping = fixture("ping.request");
const accounts = fixture("getAccounts.request");
const send = (client: NativeVaultClient, request: object) => client.exchange(JSON.stringify(request));

test("matches concurrent replies by ID and transports the shared envelopes as objects", async () => {
  const { client, reply, sent } = mockPort();
  const a = send(client, ping);
  const b = send(client, accounts);
  assert.deepEqual(sent, [ping, accounts]);
  reply(fixture("getAccounts.response"));
  reply(fixture("ping.response"));
  assert.deepEqual(JSON.parse(await a), fixture("ping.response"));
  assert.deepEqual(JSON.parse(await b), fixture("getAccounts.response"));
});

test("a five-minute review timeout closes its port without resending", async t => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const { client, sent, closed } = mockPort();
  const waiting = assert.rejects(client.review(c => c.ping()), (err: unknown) =>
    err instanceof DesktopVaultError && err.code === "timeout");
  t.mock.timers.tick(299999);
  assert.equal(closed(), 0);
  t.mock.timers.tick(1);
  await waiting;
  assert.equal(closed(), 1);
  assert.equal(sent.length, 1);
});

test("reports protocol error codes per request and leaves other requests pending", async () => {
  const { client, reply } = mockPort();
  const waiting = send(client, { ...ping, id: "still_waiting" });
  for (const code of ["browser_off", "unavailable", "locked", "rejected", "refused", "invalid", "busy", "internal", "future"]) {
    const error = code === "future" ? { ...ping, error: { code, message: "Future error" } } : fixture(`error-${code}.response`);
    const request = send(client, { ...ping, id: error.id });
    reply({ v: 1, id: error.id, error: error.error });
    await assert.rejects(request, new RegExp(code));
  }
  reply({ ...fixture("ping.response"), id: "still_waiting" });
  await waiting;
});

test("rejects duplicate IDs, oversized input and overflow before sending", async () => {
  const { client, sent } = mockPort();
  const pending = Array.from({ length: 32 }, (_, i) => send(client, { ...ping, id: String(i) }));
  await assert.rejects(send(client, { ...ping, id: "0" }), /already pending/);
  await assert.rejects(send(client, ping), /Too many/);
  await assert.rejects(send(client, { ...ping, extra: "é".repeat(16400) }), /32 KiB/);
  await assert.rejects(send(client, { ...ping, id: "bad id" }), /Invalid/);
  assert.equal(sent.length, 32);
  client.close();
  for (const request of pending) await assert.rejects(request, /closed/);
});

test("an invalid response or unexpected ID closes the port and fails every pending request", async () => {
  for (const message of [
    null, { ...fixture("ping.response"), v: 2 }, { ...fixture("ping.response"), id: "unknown" },
    { ...fixture("ping.response"), error: {} }, { ...fixture("ping.response"), result: "bad" },
    { v: 1, id: ping.id, error: { code: "invalid" } },
    { ...fixture("ping.response"), result: { bytes: "é".repeat(16400) } },
  ]) {
    const { client, reply, closed } = mockPort();
    const a = send(client, ping);
    const b = send(client, accounts);
    reply(message);
    await assert.rejects(a);
    await assert.rejects(b);
    assert.equal(closed(), 1);
  }
});

test("a disconnect or failed send terminates the port without replay", async (t) => {
  t.after(() => Reflect.deleteProperty(globalThis, "chrome"));
  Object.assign(globalThis, { chrome: { runtime: { lastError: { message: "Native host has exited" } } } });
  const { client, disconnect, sent } = mockPort();
  const a = send(client, ping);
  const b = send(client, accounts);
  disconnect();
  await assert.rejects(a, /Native host has exited/);
  await assert.rejects(b, /history/);
  await assert.rejects(send(client, ping), /closed/);
  assert.equal(sent.length, 2);
  const next = mockPort();
  next.port.postMessage = () => { throw new Error("closed"); };
  await assert.rejects(send(next.client, ping), /deliver/);
  assert.equal(next.closed(), 1);
});

test("account discovery checks readiness before requesting a checksummed account list", async () => {
  for (const [list, valid] of [
    [fixture("getAccounts.response").result.accounts, true], [[], true], [["bad"], false],
    [[fixture("getAccounts.response").result.accounts[0].toLowerCase()], false],
    [Array(2).fill(fixture("getAccounts.response").result.accounts[0]), false],
  ] as const) {
    const { client, sent, reply } = mockPort();
    const addresses = client.accounts();
    assert.equal(sent[0].method, "ping");
    reply({ ...fixture("ping.response"), id: sent[0].id });
    await new Promise<void>((resolve) => setImmediate(resolve));
    assert.equal(sent[1].method, "getAccounts");
    assert.notEqual(sent[0].id, sent[1].id);
    reply({ v: 1, id: sent[1].id, result: { accounts: list } });
    if (valid) assert.deepEqual(await addresses, list);
    else await assert.rejects(addresses, /invalid account list/);
  }
  const { client, sent, reply } = mockPort();
  const pending = client.accounts();
  reply({ v: 1, id: sent[0].id, result: { ready: false } });
  await assert.rejects(pending, /readiness/);
  assert.equal(sent.length, 1);
});

test("the release connects with its install permission on the first click", async (t) => {
  const { port } = mockPort();
  t.after(() => Reflect.deleteProperty(globalThis, "chrome"));
  Object.assign(globalThis, { chrome: { runtime: {
    getManifest: () => ({ permissions: ["nativeMessaging"] }),
    connectNative: (host: string) => { assert.equal(host, "com.donnywork.stealthvault"); return port; },
  } } });
  (await connectNativeVault(new AbortController().signal)).close();
});

test("permission denial or leaving during the prompt never starts the host", async (t) => {
  let allowed = false;
  const hosts: string[] = [];
  const { port } = mockPort();
  t.after(() => Reflect.deleteProperty(globalThis, "chrome"));
  Object.assign(globalThis, { chrome: {
    permissions: { request: async (options: unknown) => {
      assert.deepEqual(options, { permissions: ["nativeMessaging"] });
      return allowed;
    } },
    runtime: { connectNative: (host: string) => { hosts.push(host); return port; } },
  } });
  const controller = new AbortController();
  await assert.rejects(connectNativeVault(controller.signal), /Allow native messaging/);
  allowed = true;
  const opening = connectNativeVault(controller.signal);
  controller.abort();
  await assert.rejects(opening, /abort/i);
  assert.deepEqual(hosts, []);
  (await connectNativeVault(new AbortController().signal)).close();
  assert.deepEqual(hosts, ["com.donnywork.stealthvault"]);
});

test("heartbeat accepts only enrolled public profiles and sends exact Sepolia base units", async () => {
  const { client, sent, reply } = mockPort();
  const balance = fixture("walletBalances.request");
  const { account, ethWei, usdcUnits } = balance.params;
  const meta = "st:eth:0x" +
    "0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798" +
    "02c6047f9441ed7d6d3045406e95c07cd85c778e4b8cef3ca7abac09b95c709ee5";
  const report = (result: object) => {
    const promise = client.reportWalletAccounts([account]);
    reply({ v: 1, id: sent.at(-1)!.id, result });
    return promise;
  };
  assert.deepEqual(await report({}), { shared: [], profiles: {} });
  assert.deepEqual(await report({ shared: [account], profiles: { [account]: meta } }), { shared: [account], profiles: { [account]: meta } });
  await assert.rejects(report({ profiles: { [account]: meta } }), /Unexpected public profile/);
  await assert.rejects(report({ shared: [account], profiles: { [account]: "private-key" } }), /public profile/);
  const sentBalance = client.reportBalance(account, BigInt(ethWei), BigInt(usdcUnits));
  assert.deepEqual(sent.at(-1), { ...balance, id: sent.at(-1)!.id });
  reply({ v: 1, id: sent.at(-1)!.id, result: {} });
  await sentBalance;
});

test("account holdings use the saved Sepolia portfolio and only this owner's distinct private addresses", async () => {
  const { accountHoldings } = await import("../../src/chrome/localVault/holdings");
  const { profileId } = await import("../../src/chrome/localVault/desktopProfiles");
  const meta = "st:eth:0x02" + "11".repeat(32) + "03" + "22".repeat(32);
  const { params, ...header } = fixture("walletBalances-holdings.request");
  const { tokens, privateAddresses, scanBlock, portfolioAt } = params.holdings;
  const [row] = tokens;
  const [received] = privateAddresses;
  const match = { account: params.account, stealthAddress: received.address, blockNumber: received.block, balanceAt: received.balanceAt,
    balances: received.balances.map((b: { asset: string; units: string }) => ({ asset: b.asset, amount: b.units })) };
  const state = { matches: [match, match, { ...match, account: received.address }], desktopScans: {
    [params.account.toLowerCase()]: { profileId:profileId(meta), checkpoint: scanBlock, pendingScan: null, cursor: null, startBlock: null },
  } };
  assert.equal(accountHoldings(received.address, meta, state, null).scanBlock, undefined);
  const token = { contractAddress: row.asset, symbol: row.symbol, decimals: row.decimals, balance: "1.2345e2", chainId: 11155111,
    name: "Test", balanceFormatted: "", priceUsd: 0, valueUsd: 0 };
  const portfolio = { tokens: [token, { ...token, chainId: 1 }], timestamp: portfolioAt };
  assert.equal(accountHoldings(params.account, meta, state, portfolio).privateAddresses?.[0].balanceAt, undefined);
  assert.equal(accountHoldings(params.account, meta.replace("11", "33"), state, portfolio).scanBlock, undefined);
  const report = accountHoldings(params.account, meta, state, portfolio, true);
  assert.deepEqual(report, params.holdings);
  assert.equal(accountHoldings(params.account, undefined, state, portfolio).privateAddresses, undefined);
  const { client, sent, reply } = mockPort();
  const done = client.reportBalance(params.account, BigInt(params.ethWei), BigInt(params.usdcUnits), report);
  assert.deepEqual(sent.at(-1), { ...header, id: sent.at(-1)!.id, params });
  reply({ v: 1, id: sent.at(-1)!.id, result: {} });
  await done;
});

test("newly granted desktop permission can require one Chrome runtime restart", async () => {
  const previous = globalThis.chrome;
  try {
    Object.assign(globalThis, { chrome: { permissions: { request: async () => true }, runtime: {} } });
    await assert.rejects(connectNativeVault(new AbortController().signal),
      (error: unknown) => error instanceof DesktopVaultError && error.code === "restart_required");
  } finally { Object.assign(globalThis, { chrome: previous }); }
});

test("a desktop restart reopens only a fixed wallet screen and consumes the marker once", async () => {
  const { reopenAfterDesktopRestart, restartForDesktop } = await import("../../src/chrome/localVault/restart");
  const previous = globalThis.chrome;
  const state: Record<string, unknown> = {};
  const opened: string[] = [];
  let reloads = 0;
  try {
    Object.assign(globalThis, { chrome: {
      storage: { local: { set: async (value: object) => Object.assign(state, value),
        get: async () => ({ ...state }), remove: async (key: string) => { delete state[key]; } } },
      alarms: { create: async () => {} },
      runtime: { reload: () => reloads++, getURL: (path: string) => "extension/" + path },
      tabs: { query: async () => [], create: async ({ url }: { url: string }) => opened.push(url) },
    } });
    await restartForDesktop("onboarding");
    assert.equal(reloads, 1);
    await reopenAfterDesktopRestart();
    await reopenAfterDesktopRestart();
    state.stealthVaultRestartScreen = "https://untrusted.invalid";
    await reopenAfterDesktopRestart();
    assert.deepEqual(opened, ["extension/onboarding.html?connect=desktop"]);
    assert.deepEqual(state, {});
  } finally { Object.assign(globalThis, { chrome: previous }); }
});

test("the selected receiving profile travels in the desktop scan request", async () => {
  const { buildScanEnvelope } = await import("../../src/chrome/localVault/stealthScan");
  const request = fixture("stealthScan-owner.request");
  assert.deepEqual(JSON.parse(buildScanEnvelope(request.id, request.params.announcements, request.params.account)), request);
});
