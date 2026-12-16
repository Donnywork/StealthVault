import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { signAsync } from "@noble/secp256k1";
import { IDBFactory, IDBKeyRange } from "fake-indexeddb";
import {
  keccak256,
  numberToHex,
  parseTransaction,
  serializeTransaction,
  TransactionReceiptNotFoundError,
  TransactionNotFoundError,
  type Hex,
} from "viem";
import { privateKeyToAccount } from "viem/accounts";
import { ANNOUNCER, ANNOUNCER_START_BLOCK } from "../../src/chrome/stealth/deployment";
import { decodeStealthState, type StealthState } from "../../src/chrome/stealth/repository";
import type { StealthClient } from "../../src/chrome/stealth/rpc";
import { walletStateView, type StealthSession } from "../../src/chrome/stealth/session";
import { vaultAction } from "../../src/chrome/stealth/vaultActions";
import { registerStealthRegistrationTracking, settleStealthRegistrations } from "../../src/chrome/stealth/registrationTracking";
import { addTxToHistory, getTxHistory } from "../../src/chrome/txHistoryStorage";
import { clearHistoryDatabase } from "../../src/chrome/history/database";
import { WALLET_SECRET_OPERATION_LOCK_KEY, withStorageLock } from "../../src/chrome/storage/lock";

const fixture = (name: string) => JSON.parse(readFileSync(new URL(name, import.meta.url), "utf8"));
const runtime = fixture("./sepolia-runtime.json");
const metaAddress = "st:eth:" + fixture("./sdk_vectors.json").vectors[0].metaAddress;
const key = numberToHex(1, { size: 32 });
const owner = privateKeyToAccount(key);

async function journal() {
  let state = decodeStealthState(undefined);
  Object.assign(globalThis, {
    indexedDB: new IDBFactory(),
    IDBKeyRange,
    chrome: {
      runtime: { sendMessage: async () => {} },
      storage: {
        local: {
          get: async (key: string) =>
            key === "stealthV1" ? { stealthV1: structuredClone(state) } : {},
          remove: async () => {},
        },
      },
    },
  });
  await clearHistoryDatabase();
  state.enabled = true;
  state.rpcUrl = "https://rpc.invalid";
  state.networkId = "network-1";
  let sessionNumber = 0;
  const posts: Hex[] = [];
  const options = { accepted: false, nonce: 0, receipt: "missing", finalized: 5n };
  const rpc = {
    getChainId: async () => 11155111,
    getCode: async ({ address }: { address: string }) =>
      address === ANNOUNCER ? runtime.announcer : runtime.registry,
    getTransactionCount: async () => options.nonce,
    getTransaction: async ({ hash }: { hash: Hex }) => { throw new TransactionNotFoundError({ hash }); },
    estimateFeesPerGas: async () => ({ maxFeePerGas: 100n, maxPriorityFeePerGas: 10n }),
    estimateGas: async () => 50_000n,
    getBalance: async () => 10n ** 18n,
    getBlock: async ({ blockNumber = options.finalized }: { blockNumber?: bigint }) => ({
      number: blockNumber, hash: numberToHex(blockNumber, { size: 32 }),
    }),
    request: async ({ method, params }: { method: string; params: [Hex] }) => {
      assert.equal(method, "eth_sendRawTransaction");
      const hash = keccak256(params[0]);
      assert(state.vaultDrafts.some((draft) => draft.uncertainHash === hash), "recovery hash present before posting");
      assert.equal(state.submissions[0].hash, hash);
      posts.push(hash);
      if (!options.accepted) throw Error("connection dropped");
      return hash;
    },
    getTransactionReceipt: async ({ hash }: { hash: Hex }) => {
      if (options.receipt === "missing") throw new TransactionReceiptNotFoundError({ hash });
      if (options.receipt === "offline") throw Error("Receipt temporarily unavailable");
      return {
        transactionHash: hash,
        status: options.receipt,
        blockNumber: 5n,
        blockHash: numberToHex(5, { size: 32 }),
      };
    },
  };
  // Each invocation rebuilds a master session over freshly decoded durable state, as after a worker restart.
  const newSession = () =>
    ({
      address: owner.address,
      account: { id: "vault", type: "localVault", address: owner.address },
      auth: { binding: "master-" + sessionNumber, assertCurrent() {} },
      state: decodeStealthState(structuredClone(state)),
      client: () => rpc as unknown as StealthClient,
      current: async () => decodeStealthState(structuredClone(state)),
      update: async <T>(mutate: (s: StealthState) => T) => {
        const next = structuredClone(state);
        const result = mutate(next);
        state = decodeStealthState(next);
        return result;
      },
    }) as StealthSession;
  await vaultAction(newSession(), { action: "register", metaAddress });
  const prepared = state.vaultDrafts[0].request;
  const tx = parseTransaction(prepared.unsignedTx);
  assert.equal(tx.type, "eip1559");
  const payload = (signedTx: Hex) =>
    JSON.stringify({ v: 1, id: prepared.id, result: { signedTx, hash: keccak256(signedTx) } });
  const signed = await owner.signTransaction(tx);
  const hash = keccak256(signed);
  // An alternative valid low-s signature for identical fields has a distinct transaction hash.
  const alternate = await signAsync(keccak256(prepared.unsignedTx).slice(2), key.slice(2), {
    extraEntropy: new Uint8Array(32).fill(7),
  });
  const other = serializeTransaction(tx, {
    r: numberToHex(alternate.r, { size: 32 }),
    s: numberToHex(alternate.s, { size: 32 }),
    yParity: alternate.recovery,
  });
  assert.notEqual(hash, keccak256(other));
  return {
    state: () => state,
    options,
    posts,
    hash,
    newSession,
    restart: () => {
      sessionNumber++;
    },
    submit: (different = false) =>
      vaultAction(newSession(), {
        action: "submitVault",
        id: prepared.id,
        response: payload(different ? other : signed),
      }),
    check: () => vaultAction(newSession(), { action: "checkReceipt", hash }),
  };
}

test("retry after a dropped POST requires the exact signed hash and unchanged nonce after restart", async () => {
  const f = await journal();
  await assert.rejects(f.submit(), /saved transaction hash/);
  f.restart();
  await assert.rejects(f.submit(true), /already uses this nonce/);
  f.options.nonce = 1;
  await assert.rejects(f.submit(), /nonce changed/);
  assert.deepEqual(f.posts, [f.hash]);
  assert.deepEqual(await f.check(), { hash: f.hash, status: "pending", receipt: "missing" });
  assert.equal(f.state().vaultDrafts[0].uncertainHash, f.hash);
  f.options.nonce = 0;
  f.options.accepted = true;
  f.options.receipt = "success";
  assert.deepEqual(await f.submit(), { hash: f.hash, status: "confirmed" });
  assert.deepEqual(f.posts, [f.hash, f.hash]);
  assert.deepEqual(await getTxHistory(), [], "stealth submissions stay out of Activity");
  assert.equal(f.state().vaultDrafts.length, 0);
  assert.equal(f.state().submissions.length, 1);
  assert.equal(f.state().submissions[0].status, "confirmed");
});

test("a pending registration and a withdrawal from a separate sender recover independently", async () => {
  const f = await journal();
  await assert.rejects(f.submit(), /saved transaction hash/);
  const registration = structuredClone(f.state().vaultDrafts[0]);
  const child = privateKeyToAccount(numberToHex(2, { size: 32 }));
  const withdraw = { action: "withdraw", stealthAddress: child.address, asset: "eth", amount: "1", recipient: owner.address };
  await assert.rejects(vaultAction(f.newSession(), withdraw), /matched stealth address belonging to this account/);
  f.state().matches.push({
    account: owner.address, stealthAddress: child.address, ephemeralPubKey: metaAddress.slice(7, 75) as Hex,
    viewTag: 0, metadata: "0x00", blockNumber: ANNOUNCER_START_BLOCK, logIndex: 0,
    transactionHash: numberToHex(3, { size: 32 }), balances: [{ asset: "eth", amount: "2" }],
  });
  await vaultAction(f.newSession(), withdraw);
  await assert.rejects(vaultAction(f.newSession(), { action: "cancelVault", id: registration.request.id }), /pending transaction/);
  const payment = f.state().vaultDrafts[1].request;
  assert.equal(payment.from, child.address);
  assert.equal(payment.nonce, registration.request.nonce);
  await assert.rejects(vaultAction(f.newSession(), withdraw), /this address’s pending/);
  await assert.rejects(vaultAction(f.newSession(), { action: "register", metaAddress }), /already uses this nonce/);
  f.options.nonce++;
  await assert.rejects(vaultAction(f.newSession(), { action: "register", metaAddress }), /pending signed transaction from this address/);
  f.options.nonce--;

  const signed = await child.signTransaction(parseTransaction(payment.unsignedTx));
  const hash = keccak256(signed);
  const response = JSON.stringify({ v: 1, id: payment.id, result: { signedTx: signed, hash } });
  f.options.accepted = true;
  assert.deepEqual(await vaultAction(f.newSession(), { action: "submitVault", id: payment.id, response }),
    { hash, status: "pending", receipt: "missing" });
  f.restart();
  const drafts = walletStateView(f.newSession()).pendingVaults;
  assert.deepEqual(drafts.map((row) => [row.from, row.uncertainHash]), [[owner.address, f.hash], [child.address, hash]]);
  f.options.receipt = "success";
  await vaultAction(f.newSession(), { action: "checkReceipt", hash });
  assert.deepEqual(f.state().vaultDrafts, [registration]);
  assert.deepEqual(await f.check(), { hash: f.hash, status: "confirmed" });
  assert.equal(f.state().vaultDrafts.length, 0);
  assert.deepEqual(f.state().submissions.map((row) => row.status), ["confirmed", "confirmed"]);
  assert.deepEqual(f.posts, [f.hash, hash]);
});

test("manual receipt check resolves an interrupted submission and clears its recovery marker", async () => {
  const f = await journal();
  await assert.rejects(f.submit(), /saved transaction hash/);
  f.restart();
  f.options.receipt = "reverted";
  assert.deepEqual(await f.check(), { hash: f.hash, status: "reverted" });
  f.options.receipt = "missing";
  assert.deepEqual(
    await f.check(),
    { hash: f.hash, status: "reverted" },
    "a stale pending receipt read cannot downgrade a stored terminal outcome",
  );
  assert.equal(f.state().vaultDrafts.length, 0);
  assert.equal(f.state().submissions[0].status, "reverted");
  await assert.rejects(f.submit(), /fresh request/);
  assert.deepEqual(f.posts, [f.hash]);
});

test("ordinary durable nonce claim prevents a competing signed stealth registration from being posted", async () => {
  const f = await journal();
  let release!: () => void;
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  const m2 = withStorageLock(WALLET_SECRET_OPERATION_LOCK_KEY, async () => {
    await hold;
    await addTxToHistory({
      id: "ordinary-transfer",
      txHash: numberToHex(123, { size: 32 }),
      status: "pending",
      tx: { chainId: 11155111, from: owner.address, to: owner.address, nonce: 0, value: "0x1" },
      chainId: 11155111,
      chainName: "Sepolia",
      origin: "Send ETH",
      favicon: null,
      createdAt: 1,
      accountType: "localVault",
    });
  });
  const registration = f.submit();
  release();
  await m2;
  await assert.rejects(registration, /already uses this nonce/);
  assert.deepEqual(f.posts, []);
  assert.deepEqual(f.state().submissions, []);
  assert.deepEqual(
    (await getTxHistory()).map((x) => x.id),
    ["ordinary-transfer"],
  );
});

test("a known submission remains recoverable after a failed or missing receipt read", async () => {
  const f = await journal();
  f.options.accepted = true;
  f.options.receipt = "offline";
  await assert.rejects(f.submit(), /Receipt temporarily unavailable/);
  f.restart();
  assert.equal(f.state().vaultDrafts[0].uncertainHash, f.hash);
  f.options.receipt = "missing";
  assert.deepEqual(await f.check(), { hash: f.hash, status: "pending", receipt: "missing" });
  assert.equal(f.state().submissions[0].status, "pending");
  assert.deepEqual(await f.submit(), { hash: f.hash, status: "pending", receipt: "missing" });
  assert.equal(f.state().vaultDrafts[0]?.uncertainHash, f.hash);
  f.options.receipt = "success";
  assert.deepEqual(await f.check(), { hash: f.hash, status: "confirmed" });
  assert.deepEqual(f.posts, [f.hash, f.hash]);
  assert.equal(f.state().vaultDrafts.length, 0);
});

test("an included registration settles before finality without reposting after restart", async () => {
  const f = await journal();
  f.options.accepted = true;
  f.options.receipt = "success";
  f.options.finalized = 3n;
  assert.deepEqual(await f.submit(), { hash: f.hash, status: "confirmed" });
  f.restart();
  assert.deepEqual(await f.check(), { hash: f.hash, status: "confirmed" });
  assert.equal(f.state().vaultDrafts.length, 0);
  assert.deepEqual(f.posts, [f.hash]);
});

test("the worker settles reopened registrations on the first canonical block, without another broadcast", async () => {
  for (const execution of ["success", "reverted"]) {
    const f = await journal();
    f.options.accepted = true;
    await f.submit();
    f.restart();
    const settle = () => settleStealthRegistrations(f.state(), f.newSession);
    f.options.receipt = "offline";
    await settle();
    f.options.receipt = execution;
    f.options.finalized = 3n;
    assert.equal(f.state().submissions[0].status, "pending");
    let sessionOpens = 0;
    await settleStealthRegistrations({ ...f.state(), enabled: false }, async () => {
      sessionOpens++;
      return f.newSession();
    });
    assert.equal(sessionOpens, 0);
    await settleStealthRegistrations(f.state(), async () => { throw Error("wallet locked"); });
    assert.equal(f.state().vaultDrafts[0].uncertainHash, f.hash);
    await settle();
    assert.equal(f.state().submissions[0].status, execution === "success" ? "confirmed" : "reverted");
    assert.equal(f.state().submissions[0].metaAddress, metaAddress.toLowerCase());
    assert.equal(f.state().vaultDrafts.length, 0);
    assert.deepEqual(f.posts, [f.hash]);
  }
});

test("worker startup restores one registration alarm and clears it when the journal settles", async () => {
  const f = await journal();
  f.options.accepted = true;
  await f.submit();
  let alarmName: string | undefined;
  let changes!: (changes: Record<string, unknown>, area: string) => void;
  const creates: string[] = [];
  Object.assign(chrome, { alarms: {
    onAlarm: { addListener() {} },
    get: async () => alarmName && { name: alarmName },
    create: async (name: string) => { alarmName = name; creates.push(name); },
    clear: async () => { alarmName = undefined; },
  } });
  Object.assign(chrome.storage, { onChanged: { addListener(fn: typeof changes) { changes = fn; } } });
  registerStealthRegistrationTracking();
  await new Promise<void>((resolve) => setImmediate(resolve));
  assert.ok(alarmName);
  changes({ stealthV1: {} }, "local");
  f.options.receipt = "success";
  await f.check();
  changes({ stealthV1: {} }, "local");
  await new Promise<void>((resolve) => setImmediate(resolve));
  assert.equal(creates.length, 1);
  assert.equal(alarmName, undefined);
});

test("a replaced registration is archived only at finality and cannot be retried", async () => {
  const f = await journal();
  await assert.rejects(f.submit(), /saved transaction hash/);
  const archive = (s = f.newSession(), hash = f.hash) => vaultAction(s, { action: "archiveVault", hash });
  await assert.rejects(archive(), /finalized/);
  f.options.nonce = 1;
  await assert.rejects(archive(f.newSession(), numberToHex(0, {size:32})), /changed/);
  const s = f.newSession();
  const rpc = s.client();
  s.client = () => ({
    ...rpc, getTransaction: async () => ({hash: f.hash}),
  } as unknown as StealthClient);
  await assert.rejects(archive(s), /still available/);
  f.options.receipt = "success";
  await assert.rejects(archive(), /still available/);
  f.options.receipt = "offline";
  await assert.rejects(archive(), /temporarily unavailable/);
  assert.equal(f.state().vaultDrafts.length, 1);
  f.options.receipt = "missing";
  f.restart();
  assert.deepEqual(await archive(), { hash: f.hash, status: "unknown" });
  assert.equal(walletStateView(f.newSession()).withdrawals[0].status, "unknown");
  assert.equal(f.state().vaultDrafts.length, 0);
  assert.deepEqual(await f.check(), { hash:f.hash, status:"unknown" });
  await assert.rejects(archive(), /changed/);
  await assert.rejects(f.submit(), /fresh request/);
  await vaultAction(f.newSession(), {action:"register", metaAddress});
  assert.equal(f.state().vaultDrafts[0].request.nonce, 1);
  assert.deepEqual(f.posts, [f.hash]);
});

test("a receipt settling during archive wins and the sender nonce is checked for a child", async () => {
  const f = await journal();
  await assert.rejects(f.submit(), /saved transaction hash/);
  f.options.nonce = 1;
  const session = f.newSession();
  const update = session.update;
  session.update = async change => {
    f.options.receipt = "success";
    await f.check();
    return update(change);
  };
  await assert.rejects(vaultAction(session, {action:"archiveVault",hash:f.hash}), /changed/);
  assert.equal(f.state().submissions[0].status,"confirmed");

  const from = privateKeyToAccount(numberToHex(2,{size:32})).address;
  const hash = numberToHex(77n,{size:32});
  f.state().submissions.push({ account: owner.address, from, hash, kind:"swap", status:"pending", nonce:3 });
  const child = f.newSession();
  const rpc = child.client();
  child.client = () => ({
    ...rpc, getTransactionCount: async ({address, blockTag}) => {
      assert.equal(address, from);
      assert.equal(blockTag, "finalized");
      return 4;
    },
  });
  f.options.receipt = "missing";
  assert.deepEqual(await vaultAction(child,{action:"archiveVault",hash}),{hash,status:"unknown"});
  assert.equal(f.state().submissions[0].status,"confirmed");
});

test("a mined withdrawal without the token effect retains the hash without claiming delivery", async () => {
  const f = await journal();
  const hash = numberToHex(77n,{size:32});
  const from = privateKeyToAccount(numberToHex(2,{size:32})).address;
  const transfer = {asset:numberToHex(55n,{size:20}),recipient:owner.address,amount:"4500"};
  f.state().submissions.push({kind:"withdraw",account:owner.address,from,nonce:0,hash,transfer,status:"pending"});
  f.options.receipt = "success";
  const result = await vaultAction(f.newSession(),{action:"checkReceipt",hash});
  assert.equal(result?.status,"unverified");
  f.restart();
  const row = walletStateView(f.newSession()).withdrawals.find(r => r.hash === hash);
  assert.equal(row?.status,"unverified");
  assert.deepEqual(row?.transfer, transfer);
  assert.deepEqual(f.posts, []);
});
