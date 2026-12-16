import assert from "node:assert/strict";
import test from "node:test";
import type { Hex } from "viem";
import { decodeFunctionData, encodeAbiParameters } from "viem";
import runtimes from "./sepolia-runtime.json";
import vectors from "./sdk_vectors.json";
import { ANNOUNCER_START_BLOCK, REGISTRY, PINNED_TOKEN, registryAbi } from "../../src/chrome/stealth/deployment";
import { routeStealthMessage } from "../../src/chrome/background/stealthRouter";
import { classifyBackgroundMessage } from "../../src/chrome/background/messageAccessPolicy";

const local: Record<string, unknown> = {};
function memory(data: Record<string, unknown>) {
  return {
    async get(key: string | string[], callback?: (value: unknown) => void) {
      const result = Object.fromEntries(
        [key]
          .flat()
          .filter((k) => Object.hasOwn(data, k))
          .map((k) => [k, structuredClone(data[k])]),
      );
      callback?.(result);
      return result;
    },
    async set(value: Record<string, unknown>) {
      Object.assign(data, structuredClone(value));
    },
    async remove(keys: string | string[]) {
      for (const key of [keys].flat()) delete data[key];
    },
  };
}
Object.defineProperty(globalThis, "chrome", {
  configurable: true,
  value: {
    runtime: { sendMessage: async () => undefined },
    storage: {
      local: memory(local),
      sync: memory({}),
      session: memory({}),
      onChanged: { addListener() {} },
    },
  },
});

const { setCachedPasswordType, setCurrentSessionId } =
  await import("../../src/chrome/sessionCache");
const { decodeStealthState } = await import("../../src/chrome/stealth/repository");
const { getWalletLocalStorageKeysToRemove } =
  await import("../../src/chrome/storage/resetManifest");
const endpoint = "https://sa1-test.example.invalid/";
const account = {
  id: "vault-test",
  type: "localVault",
  address: "0x1111111111111111111111111111111111111111",
  createdAt: 1,
};
const meta = vectors.vectors[0].metaAddress as Hex;

function route(action: string, fields: Record<string, unknown> = {}, trusted = true): Promise<any> {
  return new Promise((resolve) =>
    routeStealthMessage(
      { type: "stealthWallet", action, accountId: account.id, ...fields },
      trusted,
      resolve,
    ),
  );
}

test("wallet-only route, RPC opt-in, deployment checks, explicit lookup and disable via the actual handlers", async (t) => {
  local.accounts = [account];
  setCachedPasswordType("master");
  setCurrentSessionId("sa1-regression");
  const methods: string[] = [];
  let chain = "0xaa36a7";
  let registry = runtimes.registry;
  let registeredKeys = meta;
  const registryBlockTags: string[] = [];
  t.mock.method(globalThis, "fetch", async (url: URL | string, init: RequestInit) => {
    assert.equal(String(url), endpoint);
    assert.equal(init.redirect, "error");
    assert.equal(init.credentials, "omit");
    const request = JSON.parse(String(init.body));
    methods.push(request.method);
    let result: unknown;
    switch (request.method) {
      case "eth_chainId":
        result = chain;
        break;
      case "eth_getCode":
        result =
          request.params[0].toLowerCase() === REGISTRY.toLowerCase()
            ? registry
            : runtimes.announcer;
        break;
      case "eth_call":
        registryBlockTags.push(request.params[1]);
        assert.equal(request.params[0].to.toLowerCase(), REGISTRY.toLowerCase());
        assert.deepEqual(decodeFunctionData({ abi: registryAbi, data: request.params[0].data }).args, [account.address, 1n]);
        result = encodeAbiParameters([{ type: "bytes" }], [registeredKeys]);
        break;
      case "eth_blockNumber":
        result = "0xabcdef";
        break;
      default:
        throw Error("Unexpected request " + request.method);
    }
    return Response.json({ jsonrpc: "2.0", id: request.id, result });
  });
  assert.equal(classifyBackgroundMessage("stealthWallet"), "wallet-ui");
  assert.equal(
    (await route("configure", { enabled: true, rpcUrl: endpoint }, false)).error,
    "Unauthorized",
  );
  assert.equal((await route("state")).data.enabled, false);
  for (const action of ["lookup", "registration", "scan", "refresh", "register", "withdraw"]) {
    assert.equal((await route(action, { recipient: account.address })).success, false);
  }
  assert.equal((await route("configure", { enabled: true, rpcUrl: "" })).success, false);
  assert.deepEqual(methods, []);
  chain = "0x1";
  assert.equal((await route("configure", { enabled: true, rpcUrl: endpoint })).success, false);
  assert.equal((await route("state")).data.enabled, false);
  chain = "0xaa36a7";
  registry = "0x00";
  assert.equal((await route("configure", { enabled: true, rpcUrl: endpoint })).success, false);
  registry = runtimes.registry;
  const configured = await route("configure", { enabled: true, rpcUrl: endpoint });
  assert.equal(configured.success, true, configured.error);
  assert.equal(configured.data.startBlock, null);
  const found = await route("lookup", { recipient: account.address });
  assert.equal(found.data.metaAddress, `st:eth:${meta}`);
  const registered = await route("registration", { recipient: REGISTRY });
  assert.equal(registered.data, `st:eth:${meta}`);
  assert.deepEqual(registryBlockTags, ["latest", "latest"]);
  registeredKeys = "0x";
  assert.deepEqual(await route("registration"), { success: true, data: null });
  assert.equal((await route("lookup", { recipient: account.address })).success, false);
  registeredKeys = "0x01";
  assert.equal((await route("registration")).success, false);
  chain = "0x1";
  assert.equal((await route("registration")).success, false);
  const off = await route("configure", { enabled: false });
  assert.equal(off.data.enabled, false);
  methods.length = 0;
  assert.equal((await route("lookup", { recipient: account.address })).success, false);
  assert.deepEqual(methods, []);
  assert.ok(getWalletLocalStorageKeysToRemove(local).includes("stealthV1"));
  assert.throws(() =>
    decodeStealthState({ ...(local.stealthV1 as object), pendingScan: { id: "wrong" } }),
  );
  assert.throws(() => decodeStealthState({ ...(local.stealthV1 as object), pendingSends: [{}] }));
  assert.equal(PINNED_TOKEN.address, "0x1c7D4B196Cb0C7B01d743Fbc6116a902379C7238");
  assert.equal(PINNED_TOKEN.decimals, 6);
});

test("scan and endpoint settings handle free-tier HTTP and JSON-RPC failures through the real transport", async (t) => {
  setCachedPasswordType("master");
  setCurrentSessionId("stealth-rpc-errors");
  local.accounts = [account];
  local.stealthV1 = decodeStealthState(undefined);
  const start = ANNOUNCER_START_BLOCK;
  const end = start + 16;
  const key = "test-provider-key";
  const secretUrl = endpoint + key;
  const spans: number[][] = [];
  let rpcCalls = 0;
  let failure: "internal" | "range" | "quota" | "access" = "internal";
  t.mock.method(globalThis, "fetch", async (_url: URL, init: RequestInit) => {
    rpcCalls++;
    const { id, method, params } = JSON.parse(String(init.body));
    const ok = (result: unknown) => Response.json({ id, jsonrpc: "2.0", result });
    const fail = (status: number, code: number, message: string) =>
      Response.json({ id, jsonrpc: "2.0", error: { code, message: message + " " + secretUrl } }, { status, headers: status === 429 ? { "Retry-After": "120" } : undefined });
    if (method === "eth_chainId") return ok("0xaa36a7");
    if (method === "eth_getCode") {
      if (failure === "internal") return fail(200, -32603, "Internal error");
      return ok(params[0].toLowerCase() === REGISTRY.toLowerCase() ? runtimes.registry : runtimes.announcer);
    }
    if (method === "eth_getBlockByNumber")
      return ok({ number: "0x" + end.toString(16), hash: "0x" + "11".repeat(32), transactions: [] });
    assert.equal(method, "eth_getLogs");
    const from = Number(BigInt(params[0].fromBlock)), to = Number(BigInt(params[0].toBlock));
    spans.push([from, to]);
    if (failure === "quota") return fail(429, -32005, "Too many requests");
    if (failure === "access") return fail(403, -32600, "Forbidden");
    if (to - from + 1 > 5) return fail(400, -32602, "block range too large");
    return ok([]);
  });
  const config = { enabled: true, rpcUrl: secretUrl, startBlock: start };
  const internal = await route("configure", config);
  assert.match(internal.error, /eth_getCode.*RPC -32603/);
  assert.doesNotMatch(internal.error, /test-provider-key|viem@/);
  assert.equal((await route("state")).data.enabled, false);
  failure = "range";
  assert.equal((await route("configure", config)).success, true);
  for (const [mode, message] of [["access", /API key.*HTTP 403/], ["quota", /quota.*HTTP 429/]] as const) {
    failure = mode;
    spans.length = 0;
    const started = Date.now();
    const failed = await route("scan");
    assert.match(failed.error, message);
    assert.ok(!failed.error.includes(key));
    if (mode === "quota") {
      const limited = decodeStealthState(local.stealthV1);
      assert.ok(limited.scanCooldown && limited.scanCooldown.until >= started + 120_000);
      const beforeRetry = rpcCalls;
      assert.match((await route("scan")).error, /progress is saved/);
      assert.deepEqual((await route("scanInWallet")).data, { retryAt: limited.scanCooldown.until });
      assert.equal(rpcCalls, beforeRetry);
      // The saved deadline survives rereading storage and blocks another RPC request.
      assert.deepEqual(spans, [[start, start + 9]]);
      limited.scanCooldown.until = Date.now() - 1;
      local.stealthV1 = limited;
    }
    assert.deepEqual(spans, [[start, start + 9]]);
    assert.equal((await route("state")).data.checkpoint, null);
  }
  failure = "range";
  spans.length = 0;
  assert.deepEqual((await route("scan")).data, { done: true, throughBlock: end });
  assert.deepEqual(spans, [[start, start + 9], [start, start + 4], [start + 5, start + 9],
    [start + 10, start + 14], [start + 15, end]]);
  assert.equal((await route("state")).data.checkpoint, end);
});

test("opt a matched address into the dapp picker, reject revoked prompts and deliver the exact approved message once", async () => {
  const { IDBFactory, IDBKeyRange } = await import("fake-indexeddb");
  const { privateKeyToAccount } = await import("viem/accounts");
  const { setCachedVaultKey } = await import("../../src/chrome/sessionCache");
  const { pinnedSignatureRequest } = await import("../../src/chrome/requests/pinnedRequest");
  const { setTabAccount } = await import("../../src/chrome/accountStorage");
  const origin = "https://example.invalid";
  Object.assign(globalThis, {indexedDB:new IDBFactory(),IDBKeyRange});
  Object.assign(chrome,{tabs:{get:async()=>({url:origin})}});
  Object.keys(local).forEach(k=>delete local[k]);
  setCachedVaultKey(await crypto.subtle.generateKey({name:"AES-GCM",length:256},false,["encrypt","decrypt"]));
  setCachedPasswordType("master");
  setCurrentSessionId("address-test");
  const v=vectors.vectors[0];
  const signer=privateKeyToAccount(v.stealthPrivateKey as Hex);
  local.accounts=[account];
  const state=decodeStealthState(undefined);
  local.stealthV1={...state,matches:[{account:account.address,stealthAddress:v.stealthAddress,ephemeralPubKey:v.ephemeralPublicKey,
    metadata:v.viewTag,viewTag:Number(v.viewTag),balances:[],blockNumber:ANNOUNCER_START_BLOCK,transactionHash:"0x"+"22".repeat(32),logIndex:0}]};
  const added=await route("enableAddressForDapps",{stealthAddress:v.stealthAddress});
  assert.equal(added.success,true,added.error);
  const child=(local.accounts as any[])[1];
  assert.equal(child.stealthParentId,account.id);
  await setTabAccount(3,child.id);
  const pending=pinnedSignatureRequest(child,{id:"s1",chainName:"Sepolia",origin,senderOrigin:origin,tabId:3,frameId:0,favicon:null,timestamp:Date.now(),signature:{method:"personal_sign",params:["Hello",signer.address],chainId:11155111}});
  local.pendingSignatureRequests=[pending];
  const fields={accountId:child.id,sigId:pending.id};
  assert.equal((await route("prepareDappMessage",fields)).success,false);
  local.dappPermissions={[origin]:{origin,approvedAt:1,lastConnectedAt:1,hostname:"example.invalid"}};
  const ready=await route("prepareDappMessage",fields);
  assert.equal(ready.success,true,ready.error);
  const envelope=JSON.parse(ready.data.envelope);
  assert.equal(envelope.params.from,signer.address);
  const signature=await signer.signMessage({message:"Hello"});
  const response=JSON.stringify({v:1,id:envelope.id,result:{signature}});
  await setTabAccount(3,account.id);
  assert.equal((await route("submitDappMessage",{...fields,response})).success,false);
  assert.equal(local["sigResult:s1"],undefined);
  await setTabAccount(3,child.id);
  const delivered=await route("submitDappMessage",{...fields,response});
  assert.equal(delivered.success,true,delivered.error);
  assert.deepEqual((local["sigResult:s1"] as any).result,{success:true,signature});
  assert.deepEqual(local.pendingSignatureRequests,[]);
  assert.equal((await route("submitDappMessage",{...fields,response})).success,false);
});

test("a registered account pairs once, discovers a private payment with the desktop closed, and deletes its key on disable", async (t) => {
  const { setCachedVaultKey } = await import("../../src/chrome/sessionCache");
  const { bytesToHex, encodeEventTopics, hexToBytes, numberToHex } = await import("viem");
  const { announcerAbi, ANNOUNCER } = await import("../../src/chrome/stealth/deployment");
  const { viewingCode } = await import("../../src/chrome/stealth/viewingKey");
  const vector = vectors.vectors[0];
  const key = await crypto.subtle.generateKey({ name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]);
  setCachedPasswordType("master");
  setCurrentSessionId("browser-scan-test");
  setCachedVaultKey(key);
  const head = ANNOUNCER_START_BLOCK + 10;
  const hash = "0x" + "ac".repeat(32);
  local.accounts = [account];
  local.stealthV1 = { ...decodeStealthState(undefined), enabled: true, rpcUrl: endpoint, networkId: "scan" };
  let registered = false;
  let privateBalance = "0x4";
  let pairingCode = "", ports = 0, requests = 0, disconnected = 0;
  let rpcFailure = false;
  let onPairRequest: (() => void) | undefined;
  let holdRegistry: (() => Promise<void>) | undefined;
  const secret = hexToBytes(vector.viewingPrivateKey as Hex);
  t.mock.method(globalThis, "fetch", async (url: URL, init: RequestInit) => {
    assert.equal(String(url), endpoint);
    requests++;
    if (rpcFailure) throw new TypeError("Failed to fetch");
    assert.ok(!String(init.body).includes(vector.viewingPrivateKey.slice(2)));
    const { method, id, params } = JSON.parse(String(init.body));
    if (method === "eth_call" && holdRegistry) await holdRegistry();
    let result: unknown;
    switch (method) {
      case "eth_chainId": result = "0xaa36a7"; break;
      case "eth_getCode": result = params[0].toLowerCase() === REGISTRY.toLowerCase() ? runtimes.registry : runtimes.announcer; break;
      case "eth_call": result = params[0].to.toLowerCase() === REGISTRY.toLowerCase()
        ? encodeAbiParameters([{ type: "bytes" }], [registered ? meta : "0x"])
        : encodeAbiParameters([{ type: "uint256" }], [0n]); break;
      case "eth_getBlockByNumber": {
        const n = params[0].startsWith("0x") ? Number(BigInt(params[0])) : head;
        result = { number: numberToHex(n), timestamp: numberToHex(n * 12), hash, transactions: [] };
        break;
      }
      case "eth_blockNumber": result = numberToHex(head); break;
      case "eth_getBalance": result = privateBalance; break;
      case "eth_getLogs":
        result = [{ address: ANNOUNCER, blockHash: hash, blockNumber: numberToHex(head),
          transactionHash: hash, logIndex: "0x0", removed: false,
          topics: encodeEventTopics({ abi: announcerAbi, eventName: "Announcement", args: {
            schemeId: 1n, stealthAddress: vector.stealthAddress as Hex, caller: account.address as Hex } }),
          data: encodeAbiParameters([{ type: "bytes" }, { type: "bytes" }], [vector.ephemeralPublicKey as Hex, vector.viewTag as Hex]) }];
        break;
      default: throw new Error("Unexpected RPC " + method);
    }
    return Response.json({ jsonrpc: "2.0", id, result });
  });
  let receiver: (message: unknown) => void;
  Object.assign(chrome.runtime, { connectNative: () => {
    ports++;
    return { onMessage: { addListener: (f: typeof receiver) => { receiver = f; } }, onDisconnect: { addListener() {} }, disconnect() { disconnected++; },
      postMessage: async (request: { id: string; method: string; params: { recipient: string } }) => {
        const profile = "st:eth:" + meta.toLowerCase();
        let result;
        if (request.method === "walletAccounts") result = { shared: [account.address], profiles: { [account.address]: profile } };
        else {
          assert.equal(request.method, "pairViewingKey");
          if (onPairRequest) { onPairRequest(); return; }
          const der = Uint8Array.from(atob(request.params.recipient), c => c.charCodeAt(0));
          assert.equal(viewingCode(await crypto.subtle.digest("SHA-256", der)), pairingCode);
          const pub = await crypto.subtle.importKey("spki", der, { name: "RSA-OAEP", hash: "SHA-256" }, false, ["encrypt"]);
          const label = new TextEncoder().encode(`stealthvault/viewing/v1/${request.id}/${account.address}/${profile}`);
          const ciphertext = await crypto.subtle.encrypt({ name: "RSA-OAEP", label }, pub, new Uint8Array(secret));
          result = { metaAddress: profile, ciphertext: Buffer.from(ciphertext).toString("base64") };
        }
        receiver({ v: 1, id: request.id, result });
      } };
  } });
  assert.equal((await route("prepareWalletScan", {}, false)).error, "Unauthorized");
  assert.equal((await route("prepareWalletScan")).success, false);
  registered = true;
  const initial = (await route("prepareWalletScan")).data;
  const waiting = new Promise<void>(resolve => { onPairRequest = resolve; });
  const transfer = route("enableWalletScan", { code: initial.code });
  await waiting;
  const pending = (await route("state")).data.pairing;
  assert.deepEqual(pending, { code: initial.code, expires: initial.expires, waitingForDesktop: true });
  assert.equal((await route("cancelWalletScanPairing", { code: initial.code })).success, true);
  assert.equal((await transfer).success, true);
  assert.equal(disconnected, 1);
  assert.equal((await route("state")).data.pairing, undefined);
  assert.equal((await route("enableWalletScan", { code: initial.code })).success, false);
  onPairRequest = undefined;
  const preparation = await route("prepareWalletScan");
  assert.equal(preparation.success, true, preparation.error);
  pairingCode = preparation.data.code;
  assert.equal((await route("enableWalletScan", { code: "wrong" })).success, false);
  const enabled = await route("enableWalletScan", { code: pairingCode });
  assert.equal(enabled.success, true, enabled.error);
  const view = (await route("state")).data;
  assert.ok(view.walletScan && !JSON.stringify(view).includes("ciphertext"));
  assert.ok(!JSON.stringify(local.stealthV1).includes(bytesToHex(secret).slice(2)));
  const { registerBrowserScans } = await import("../../src/chrome/stealth/browserScanAlarm");
  let onAlarm!: (alarm: { name: string }) => Promise<void>;
  let created!: (name: string) => void;
  const scheduled = new Promise<string>(resolve => { created = resolve; });
  Object.assign(chrome, { alarms: {
    onAlarm: { addListener: (f: typeof onAlarm) => { onAlarm = f; } },
    get: async () => undefined,
    create: async (name: string, options: { periodInMinutes: number }) => {
      assert.equal(options.periodInMinutes, 1);
      created(name);
    },
  } });
  registerBrowserScans();
  const alarm = { name: await scheduled };
  setCachedPasswordType("agent");
  await onAlarm(alarm);
  assert.equal((local.stealthV1 as { matches: unknown[] }).matches.length, 0);
  setCachedPasswordType("master");
  await onAlarm(alarm);
  const scanned = (await route("state")).data;
  assert.equal(scanned.matches.length, 1);
  assert.equal(scanned.matches[0].stealthAddress.toLowerCase(), vector.stealthAddress.toLowerCase());
  assert.equal(scanned.walletScan.checkpoint, head);
  assert.equal(ports, 2);
  assert.equal((await route("scanInWallet")).data.done, true);
  assert.ok(scanned.matches[0].balanceAt);
  privateBalance = "0x0";
  await onAlarm(alarm);
  assert.equal((await route("state")).data.matches[0].balances[0].amount, "4");
  const stale = decodeStealthState(local.stealthV1);
  delete stale.matches[0].balanceAt;
  local.stealthV1 = stale;
  await onAlarm(alarm);
  const refreshed = (await route("state")).data.matches[0];
  assert.deepEqual(refreshed.balances, []);
  assert.ok(refreshed.balanceAt);
  const checkedAt = (await route("state")).data.walletScan.checkedAt;
  rpcFailure = true;
  await onAlarm(alarm);
  const failed = (await route("state")).data.walletScan;
  assert.equal(failed.issue, "check");
  assert.equal(failed.checkedAt, checkedAt);
  rpcFailure = false;
  await onAlarm(alarm);
  assert.equal((await route("state")).data.walletScan.issue, undefined);
  registered = false;
  await onAlarm(alarm);
  assert.equal((await route("state")).data.walletScan.issue, "registration");
  registered = true;
  let release!: () => void;
  const blocked = new Promise<void>(resolve => { release = resolve; });
  let entered!: () => void;
  const started = new Promise<void>(resolve => { entered = resolve; });
  holdRegistry = () => { entered(); return blocked; };
  const active = route("scanInWallet");
  await started;
  assert.equal((await route("pauseWalletScan")).success, true);
  release();
  assert.equal((await active).success, false);
  const paused = (await route("state")).data.walletScan;
  assert.equal(paused.paused, true);
  assert.equal(paused.checkpoint, head);
  const before = requests;
  await onAlarm(alarm);
  assert.equal(requests, before);
  holdRegistry = undefined;
  assert.equal((await route("resumeWalletScan")).success, true);
  await onAlarm(alarm);
  assert.equal((await route("state")).data.walletScan.issue, undefined);
  assert.equal((await route("configure", { enabled: false })).success, true);
  const offline = requests;
  assert.equal((await route("disableWalletScan")).success, true);
  assert.equal((await route("scanInWallet")).success, false);
  assert.equal(requests, offline);
  assert.deepEqual((local.stealthV1 as { viewingScanners: unknown[] }).viewingScanners, []);
  assert.equal((await route("state")).data.matches.length, 1);
});

test("private send recovery requires explicit reconnection to the same live payer under the wallet lock", async () => {
  const { assertStealthRemovalSafe } = await import("../../src/chrome/stealth/sendRecovery");
  const { WALLET_SECRET_OPERATION_LOCK_KEY, withStorageLock } = await import("../../src/chrome/storage/lock");
  setCachedPasswordType("master");
  setCurrentSessionId("sender-recovery");
  const id = "12".repeat(16);
  const hash = `0x${"34".repeat(32)}` as Hex;
  const other = "0x2222222222222222222222222222222222222222";
  for (const type of ["privateKey", "seedPhrase", "localVault"]) {
    const sender = { ...account, type };
    const state = decodeStealthState(undefined);
    state.pendingSends.push({
      accountId: "removed", id, account: account.address as Hex, asset: "eth", amount: "1",
      atomic: false, stealthAddress: other, ephemeralPublicKey: meta.slice(0,68) as Hex,
      metadata: `0x00${"ee".repeat(24)}${"1".padStart(64,"0")}`,
      topUpWei: "0", maxFeePerGas: "1", maxPriorityFeePerGas: "0", maximumFees: "42000",
      status: "pending", steps: [
        { status: "pending", label: "Send ETH", gas: "21000", hash, nonce: 0 },
        { status: "ready", label: "Publish ERC-5564 announcement", gas: "21000" },
      ],
    });
    local.stealthV1 = state;
    local.accounts = [{ ...sender, type: "impersonator" }];
    assert.equal((await route("state")).data.recoverableSend, undefined);
    assert.equal((await route("recoverSend", { id, hash })).success, false);
    local.accounts = [{ ...sender, address: other }];
    assert.equal((await route("recoverSend", { id, hash })).success, false);
    local.accounts = [sender, { ...sender, id: "removed", address: other }];
    assert.match((await route("recoverSend", { id, hash })).error, /original account/);
    local.accounts = [sender];
    const view = (await route("state")).data;
    assert.equal(view.recoverableSend?.id, id);
    assert.equal(view.pendingSends.length, 0);
    assert.equal((await route("resumeSend", { id })).success, false);
    assert.equal((await route("recoverSend", { id, hash: "other" })).success, false);
    const restore = () => route("recoverSend", { id, hash });
    let pending!: ReturnType<typeof restore>;
    await withStorageLock(WALLET_SECRET_OPERATION_LOCK_KEY, async () => {
      pending = restore();
      await new Promise(resolve => setImmediate(resolve));
      local.accounts = [];
    });
    assert.equal((await pending).success, false);
    local.accounts = [sender];
    assert.equal((await restore()).success, true);
    assert.equal((await restore()).success, false);
    const saved = decodeStealthState(local.stealthV1);
    assert.deepEqual(saved.pendingSends, [{ ...state.pendingSends[0], accountId: account.id }]);
    await assert.rejects(assertStealthRemovalSafe(sender.id), /pending private payment/);
    saved.archivedSends = saved.pendingSends;
    saved.pendingSends = [];
    await assertStealthRemovalSafe(sender.id);
    assert.equal((await route("state")).data.archivedSends[0].id, id);
  }
  local.accounts = [account, { ...account, address: other, id: "child", stealthParentId: account.id }];
  await assert.rejects(assertStealthRemovalSafe(account.id), /linked stealth addresses/);
  await assertStealthRemovalSafe("child");
});
