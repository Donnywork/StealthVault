import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import {
  encodeAbiParameters,
  encodeEventTopics,
  getAddress,
  numberToHex,
  parseAbiParameters,
  type Address,
  type Hex,
} from "viem";
import {
  assertFundedMatch,
  assertPendingScan,
  finishScanBatch,
  prepareScanBatch,
  refreshMatchBalances,
  type PendingScan,
} from "../../src/chrome/stealth/announcements";
import {
  ANNOUNCER,
  ANNOUNCER_START_BLOCK as START,
  PINNED_TOKEN,
  announcerAbi,
} from "../../src/chrome/stealth/deployment";
import type { StealthClient } from "../../src/chrome/stealth/rpc";
import { RpcResponseError } from "../../src/chrome/network/rpcClient";

import { storeDesktopProfiles, profileId } from "../../src/chrome/localVault/desktopProfiles";
import { scanAction } from "../../src/chrome/stealth/scanActions";
import { decodeStealthState, desktopScan, editDesktopScan, migrateDesktopScans } from "../../src/chrome/stealth/repository";
import type { StealthSession } from "../../src/chrome/stealth/session";

const runtime = JSON.parse(
  readFileSync(new URL("./sepolia-runtime.json", import.meta.url), "utf8"),
);
const vector = JSON.parse(readFileSync(new URL("./sdk_vectors.json", import.meta.url), "utf8"))
  .vectors[0];
const blockHash = ("0x" + "aa".repeat(32)) as Hex;
const account = getAddress("0x2222222222222222222222222222222222222222");
const stealth = getAddress(vector.stealthAddress);
const unknown = getAddress("0x7777777777777777777777777777777777777777");
function metadata(asset: Address) {
  return (vector.viewTag +
    "a9059cbb" +
    asset.slice(2).toLowerCase() +
    numberToHex(123n, { size: 32 }).slice(2)) as Hex;
}
function event(
  block: number,
  index: number,
  address: Address = stealth,
  ephemeral: Hex = vector.ephemeralPublicKey,
  meta: Hex = metadata(unknown),
) {
  return {
    blockNumber: numberToHex(block),
    blockHash,
    logIndex: numberToHex(index),
    transactionHash: numberToHex(index + 1, { size: 32 }),
    address: ANNOUNCER,
    topics: encodeEventTopics({
      abi: announcerAbi,
      eventName: "Announcement",
      args: { schemeId: 1n, stealthAddress: address, caller: account },
    }),
    data: encodeAbiParameters(parseAbiParameters("bytes,bytes"), [ephemeral, meta]),
    removed: false,
  };
}

function fixture(initialLogs: ReturnType<typeof event>[], head = START + 10) {
  const ranges: number[][] = [],
    assetChecks: string[] = [];
  const receipts: Hex[] = [];
  let maxSpan: number | undefined;
  const raw = {
    getCode: async ({ address }: { address: Address }) =>
      address === ANNOUNCER ? runtime.announcer : runtime.registry,
    getChainId: async () => 11155111,
    getBlock: async ({ blockNumber }: { blockNumber?: bigint; blockTag?: string }) => ({
      number: blockNumber ?? BigInt(head),
      timestamp: (blockNumber ?? BigInt(head)) * 12n,
      hash: blockHash,
    }),
    getBlockNumber: async () => BigInt(head),
    request: async ({
      method,
      params,
    }: {
      method: string;
      params: [{ address: string; fromBlock: Hex; toBlock: Hex; topics: Hex[] }];
    }) => {
      if (method === "eth_getTransactionReceipt") {
        const hash = params[0] as unknown as Hex;
        receipts.push(hash);
        return { logs: initialLogs.filter((x) => x.transactionHash === hash) };
      }
      assert.equal(method, "eth_getLogs");
      const [filter] = params;
      assert.equal(filter.address, ANNOUNCER);
      assert.deepEqual(
        filter.topics,
        encodeEventTopics({ abi: announcerAbi, eventName: "Announcement", args: { schemeId: 1n } }),
      );
      const from = Number(BigInt(filter.fromBlock)),
        to = Number(BigInt(filter.toBlock));
      ranges.push([from, to]);
      if (maxSpan !== undefined && to - from + 1 > maxSpan)
        throw new RpcResponseError(`Only a ${maxSpan} block range is allowed for this plan`, -32602, method);
      return initialLogs.filter(
        (x) => Number(BigInt(x.blockNumber)) >= from && Number(BigInt(x.blockNumber)) <= to,
      );
    },
    getBalance: async () => {
      assetChecks.push("eth");
      return 100n;
    },
    readContract: async ({ address }: { address: Address }): Promise<bigint> => {
      assetChecks.push(address);
      return address === unknown ? 5n : 10n;
    },
  };
  return {
    client: raw as unknown as StealthClient,
    raw,
    ranges,
    assetChecks,
    receipts,
    limit: (n: number) => {
      maxSpan = n;
    },
  };
}
function pending(value: Awaited<ReturnType<typeof prepareScanBatch>>): PendingScan {
  assert.ok("envelope" in value);
  return value;
}
function reply(p: PendingScan, matches: unknown[] = [{ account, stealthAddress: stealth }]) {
  return JSON.stringify({ v: 1, id: p.id, result: { matches } });
}

test("fixed finalized end, adaptive RPC chunking, and paste before an empty checkpoint", async () => {
  const f = fixture([], START + 46);
  f.limit(5);
  const p = pending(await prepareScanBatch(f.client, START));
  assert.equal(p.endBlock, START + 46);
  assert.equal(p.throughBlock, START + 46);
  assert.deepEqual(p.rows, []);
  assertPendingScan(JSON.parse(JSON.stringify(p)));
  assert.deepEqual(await finishScanBatch(f.client, p, reply(p, []), [account]), []);
  assert.deepEqual(f.ranges.slice(0, 2), [[START, START + 9], [START, START + 4]]);
  assert.ok(f.ranges.every(([a, b]) => b - a + 1 <= 10));
  assert.deepEqual(f.assetChecks, []);
  assert.deepEqual(await prepareScanBatch(f.client, START + 47), {
    done: true,
    throughBlock: START + 46,
  });
});

test("split repeated addresses without skipping later logs from the same block, even for spoofed ephemeral data", async () => {
  const alternate = vector.metaAddress.slice(0, 68) as Hex;
  const f = fixture([
    event(START, 0),
    event(START, 1, stealth, alternate),
    event(START + 1, 0, unknown),
  ]);
  const first = pending(await prepareScanBatch(f.client, START));
  assertPendingScan(first);
  assert.equal(first.throughBlock, START - 1);
  assert.equal(first.rows.length, 1);
  assert.equal(first.rows[0].ephemeralPubKey, vector.ephemeralPublicKey);
  assert.ok(first.nextCursor);
  const [match] = await finishScanBatch(f.client, first, reply(first), [account]);
  assert.equal(match.ephemeralPubKey, vector.ephemeralPublicKey);
  assert.equal(match.metadata, metadata(unknown));
  f.raw.getBlock = async ({ blockNumber }) => ({
    number: blockNumber ?? BigInt(START + 100),
    timestamp: 1n,
    hash: blockHash,
  });
  const second = pending(await prepareScanBatch(f.client, START, first.nextCursor));
  assertPendingScan(second);
  assert.equal(second.endBlock, START + 10);
  assert.equal(second.rows[0].ephemeralPubKey, alternate);
  assert.deepEqual(
    second.rows.map((x) => x.logIndex),
    [1, 0],
  );
  assert.equal(second.nextCursor, null);
  assert.deepEqual(
    await finishScanBatch(f.client, second, reply(second, []), [account], [match]),
    [],
  );
});

test("only valid curve points enter bounded Go-compatible batches", async () => {
  const rows = [
    event(START, 0, stealth, ("0x02" + "ff".repeat(32)) as Hex),
    event(START, 1, stealth, "0x02"),
  ];
  for (let i = 0; i < 151; i++)
    rows.push(event(START + 1, i, getAddress(numberToHex(i + 1, { size: 20 }))));
  const f = fixture(rows);
  const a = pending(await prepareScanBatch(f.client, START));
  assert.equal(a.rows.length, 150);
  assert.ok(a.nextCursor);
  assert.ok(Buffer.byteLength(a.envelope) < 32768);
  assert.equal(a.rows[0].viewTag, parseInt(vector.viewTag.slice(2), 16));
  assert.equal(a.rows[0].blockNumber, START + 1);
  const b = pending(await prepareScanBatch(f.client, START, a.nextCursor));
  assert.equal(b.rows.length, 1);
  assert.equal(b.rows[0].logIndex, 150);
  assert.equal(b.nextCursor, null);
});

test("reject unrelated, duplicate, malformed or stale results before balance RPCs", async () => {
  const f = fixture([event(START, 0)]);
  const p = pending(await prepareScanBatch(f.client, START));
  const good = { account, stealthAddress: stealth };
  const variants = [
    reply(p, [{ ...good, stealthAddress: unknown }]),
    reply(p, [{ ...good, account: unknown }]),
    reply(p, [good, good]),
    reply(p, [{ ...good, ephemeralPubKey: vector.ephemeralPublicKey }]),
    reply(p).replace(p.id, "wrong"),
    reply(p).replace('"v":1', '"v":3,"v":1'),
    " ".repeat(32768) + reply(p),
  ];
  for (const input of variants) {
    await assert.rejects(finishScanBatch(f.client, p, input, [account]));
  }
  assert.throws(() => assertPendingScan({ ...p, throughBlock: p.endBlock - 1 }));
  assert.throws(() => assertPendingScan({ ...p, rows: [{ ...p.rows[0], viewTag: 134 }] }));
  f.raw.getBlock = async () => ({
    number: BigInt(p.endBlock),
    timestamp: 1n,
    hash: ("0x" + "11".repeat(32)) as Hex,
  });
  await assert.rejects(finishScanBatch(f.client, p, reply(p), [account]), /snapshot changed/);
  assert.deepEqual(f.assetChecks, []);
});

test("refresh ETH, pinned and hinted balances on a repeated event, including spent addresses", async () => {
  const f = fixture([event(START, 0)]);
  const p = pending(await prepareScanBatch(f.client, START));
  const [m] = await finishScanBatch(f.client, p, reply(p), [account]);
  assert.equal(m.balances.length, 3);
  assert.deepEqual(f.assetChecks, ["eth", PINNED_TOKEN.address, unknown]);
  assert.ok(m.balanceAt && m.balanceAt <= Date.now());
  assert.throws(() => assertFundedMatch({...m, balanceAt: -1}));
  f.raw.getBalance = async () => 0n;
  f.raw.readContract = async () => 0n;
  assert.deepEqual((await refreshMatchBalances(f.client, m)).balances, []);
  const [spent] = await finishScanBatch(f.client, p, reply(p), [account], [m]);
  assert.equal(m.balances.length, 3);
  assert.ok(spent.balanceAt && spent.balanceAt >= m.balanceAt);
  assert.deepEqual(spent.balances, []);
  assert.equal(spent.transactionHash, m.transactionHash);
  f.raw.getBalance = async () => {
    throw Error("offline");
  };
  await assert.rejects(finishScanBatch(f.client, p, reply(p), [account]), /offline/);
});

test("retain later matched token hints for the same address, identify replays by source event", async () => {
  const token = getAddress("0x8888888888888888888888888888888888888888");
  const f = fixture([
    event(START, 0),
    event(START, 1, stealth, vector.ephemeralPublicKey, metadata(token)),
  ]);
  const a = pending(await prepareScanBatch(f.client, START));
  const [first] = await finishScanBatch(f.client, a, reply(a), [account]);
  assert.ok(a.nextCursor);
  const b = pending(await prepareScanBatch(f.client, START, a.nextCursor));
  const [merged] = await finishScanBatch(f.client, b, reply(b), [account], [first]);
  assertFundedMatch(JSON.parse(JSON.stringify(merged)));
  assert.deepEqual(
    merged.balances.map((x) => x.asset),
    ["eth", PINNED_TOKEN.address, unknown, token],
  );
  assert.equal(merged.ephemeralPubKey, first.ephemeralPubKey);
  assert.deepEqual(merged.additionalAnnouncements, b.rows);
  assert.throws(() =>
    assertFundedMatch({
      ...merged,
      additionalAnnouncements: [{ ...b.rows[0], stealthAddress: unknown }],
    }),
  );
  assert.throws(() => assertFundedMatch({ ...merged, additionalAnnouncements: [] }));
  f.assetChecks.length = 0;
  for (const batch of [a,b]) {
    const [again] = await finishScanBatch(f.client, batch, reply(batch), [account], [merged]);
    assert.deepEqual(again, {...merged, balanceAt: again.balanceAt});
    assert.deepEqual(f.assetChecks, ["eth", PINNED_TOKEN.address, unknown, token]);
    f.assetChecks.length = 0;
  }
  await refreshMatchBalances(f.client, merged);
  assert.deepEqual(f.assetChecks, ["eth", PINNED_TOKEN.address, unknown, token]);
});

test("store only tag and digest of oversized announcements until the vault identifies a match", async () => {
  const large = (vector.viewTag + "ab".repeat(200_000)) as Hex;
  const logs = [event(START, 0, stealth, vector.ephemeralPublicKey, large)];
  const f = fixture(logs);
  const p = pending(await prepareScanBatch(f.client, START));
  assertPendingScan(p);
  assert.equal(p.rows[0].metadata, vector.viewTag);
  assert.ok(Buffer.byteLength(JSON.stringify(p)) < 32768);
  assert.deepEqual(await finishScanBatch(f.client, p, reply(p, []), [account]), []);
  assert.deepEqual(f.receipts, []);
  const [m] = await finishScanBatch(f.client, p, reply(p), [account]);
  assertFundedMatch(m);
  assert.equal(m.metadata, large);
  assert.equal(m.metadataHash, undefined);
  assert.deepEqual(f.receipts, [m.transactionHash]);
  const [refreshed] = await finishScanBatch(f.client, p, reply(p), [account], [m]);
  assert.ok(m.balanceAt && refreshed.balanceAt && refreshed.balanceAt >= m.balanceAt);
  assert.deepEqual(refreshed, { ...m, balanceAt: refreshed.balanceAt });
  assert.equal(f.receipts.length, 1);
  logs[0] = event(START, 0, stealth, vector.ephemeralPublicKey, (large + "ff") as Hex);
  await assert.rejects(
    finishScanBatch(f.client, p, reply(p), [account]),
    /differs from its saved digest/,
  );
});

test("default scan reads the chain tip first and stops at the exact 7-day boundary", async () => {
  const head = START + 500_000, floor = head - 50_400;
  const finalized = head - 10;
  const f = fixture([event(head - 3, 0), event(head - 20, 1), event(head - 30, 2, unknown),
    event(floor, 0), event(floor - 1, 1)], head);
  const tags: string[] = [];
  f.raw.getBlock = async ({ blockNumber, blockTag }) => {
    if (blockTag) tags.push(blockTag);
    const n = blockNumber ?? BigInt(blockTag === "finalized" ? finalized : head);
    return { number: n, hash: blockHash, timestamp: n * 12n };
  };
  const blocks: number[] = [];
  let part = pending(await prepareScanBatch(f.client, null));
  assert.equal(part.startCursor.recent?.floorBlock, floor);
  for (;;) {
    assertPendingScan(part);
    blocks.push(...part.rows.map(r => r.blockNumber));
    if (!part.nextCursor) break;
    part = pending(await prepareScanBatch(f.client, null, part.nextCursor));
  }
  assert.deepEqual(tags, ["latest", "finalized"]);
  assert.deepEqual(blocks, [head - 20, head - 30, floor]);
  assert.equal(part.endBlock, finalized);
  assert.equal(f.ranges[0][1], finalized);
  assert.equal(f.ranges.at(-1)?.[0], floor);
  f.ranges.slice(1).forEach((range, i) => assert.equal(range[1], f.ranges[i][0] - 1));
  // The former unfinalized announcement is eligible on the next scan.
  f.raw.getBlock = async ({ blockNumber }) => {
    const n = blockNumber ?? BigInt(head);
    return { number: n, hash: blockHash, timestamp: n * 12n };
  };
  const update = pending(await prepareScanBatch(f.client, null, null, finalized));
  assert.deepEqual(update.rows.map(r => r.blockNumber), [head - 3]);
});

test("a skipped slot at the 7-day boundary excludes the last older block", async () => {
  const head = START + 500_000, floor = head - 50_400 + 1;
  const f = fixture([], head);
  f.raw.getBlock = async ({ blockNumber }) => {
    const n = blockNumber ?? BigInt(head);
    return { number: n, hash: blockHash, timestamp: n * 12n + (n >= BigInt(floor) ? 24n : 0n) };
  };
  const batch = pending(await prepareScanBatch(f.client, null));
  assert.equal(batch.startCursor.recent?.floorBlock, floor);
});

test("recent scan resumes duplicate addresses within one block with a restricted provider", async () => {
  const head = START + 4000;
  const f = fixture([event(head, 1), event(head, 2), event(head - 1, 1, unknown)], head);
  f.limit(10);
  const first = pending(await prepareScanBatch(f.client, null));
  assertPendingScan(first);
  assert.deepEqual(first.rows.map(r => r.logIndex), [1]);
  assert.ok(first.nextCursor);
  assert.equal(first.nextCursor.recent!.rangeSize, 10);
  assert.deepEqual(f.ranges.slice(0, 2), [[head - 2047, head], [head - 9, head]]);
  const second = pending(await prepareScanBatch(f.client, null, first.nextCursor));
  assertPendingScan(second);
  assert.deepEqual(second.rows.map(r => [r.blockNumber, r.logIndex]), [[head, 2], [head - 1, 1]]);
  assert.throws(() => assertPendingScan({ ...first, nextCursor: { ...first.nextCursor,
    recent: { ...first.nextCursor!.recent, floorBlock: START + 1 } } }));
});

test("an old automatic deployment cursor starts a recent scan without advancing the checkpoint", async () => {
  const head = START + 500_000;
  const f = fixture([], head), state = decodeStealthState(undefined);
  state.cursor = { nextBlock: START + 480, endBlock: head - 500, endHash: blockHash, afterLogIndex: -1 };
  state.startBlock = START;
  const session = { address: account, account: { type: "localVault" }, state, client: () => f.client,
    current: async () => state, update: async (change: (s: typeof state) => void) => change(state) } as unknown as StealthSession;
  const result = await scanAction(session, { action: "scan" });
  assert.ok("more" in result);
  assert.equal(f.ranges[0][1], head);
  assert.equal(desktopScan(state, account).cursor?.recent?.floorBlock, head - 50_400);
  assert.equal(desktopScan(state, account).checkpoint, null);
  assert.equal(desktopScan(state, account).startBlock, null);
});

test("a full history search needs no block input and empty ranges advance without a StealthVault exchange", async () => {
  const head = START + 20;
  const f = fixture([], head);
  const state = decodeStealthState(undefined);
  state.startBlock = START + 10;
  state.checkpoint = START + 15;
  const session = {
    address: account, account: { type: "localVault" },
    state,
    client: () => f.client,
    current: async () => state,
    update: async (change: (s: typeof state) => void) => change(state),
  } as unknown as StealthSession;
  assert.deepEqual(await scanAction(session, { action: "rescan" }), { done: true, throughBlock: head });
  assert.deepEqual(f.ranges, [[START, START + 9], [START + 10, START + 19], [head, head]]);
  assert.equal(desktopScan(state, account).checkpoint, head);
  assert.equal(desktopScan(state, account).pendingScan, null);
  await scanAction(session, { action: "scan" });
  assert.equal(f.ranges.length, 3);
});

test("large empty ranges persist a continuation and resume without rereading the checked blocks", async () => {
  const head = START + 160;
  const f = fixture([], head);
  const state = decodeStealthState(undefined);
  Object.assign(editDesktopScan(state, account), {startBlock: START, scanMode: "history"});
  const session = {address: account, account: {type: "localVault"}, state, client: () => f.client, current: async () => state,
    update: async (change: (s: typeof state) => void) => change(state)} as unknown as StealthSession;
  const part = await scanAction(session, {action: "scan"});
  assert.ok(part && "more" in part);
  assert.equal(desktopScan(state, account).pendingScan, null);
  const next = desktopScan(state, account).cursor!.nextBlock;
  assert.equal(next, part.throughBlock + 1);
  const i = f.ranges.length;
  assert.equal(i, 12);
  assert.equal(next, START + 120);
  assert.deepEqual(await scanAction(session, {action: "scan"}), {done: true, throughBlock: head});
  assert.equal(f.ranges[i][0], next);
  assert.equal(desktopScan(state, account).checkpoint, head);
});

test("desktop scan progress cannot skip another owner's first week or reuse its response", async () => {
  const head = START + 100_000;
  const state = decodeStealthState(undefined);
  state.checkpoint = head; // Unscoped data from the old wallet.
  const f = fixture([event(head - 5, 0)], head);
  const session = (address: Address) => ({
    account: { type: "localVault" }, address, state, client: () => f.client,
    current: async () => state, update: async (change: (s: typeof state) => void) => change(state),
  } as unknown as StealthSession);
  editDesktopScan(state, account).checkpoint = head;
  await scanAction(session(unknown), {action:"scan"});
  const saved = decodeStealthState(structuredClone(state));
  const batch = desktopScan(saved, unknown).pendingScan!;
  assert.equal(batch.owner, unknown);
  assert.equal(JSON.parse(batch.envelope).params.account, unknown);
  await assert.rejects(scanAction(session(unknown), {action:"finishScan", id:batch.id, response:reply(batch)}), /unknown StealthVault account/);
  assert.equal(desktopScan(state, unknown).pendingScan?.id, batch.id);
  assert.equal(batch.startCursor.recent?.floorBlock, head - 50_400);
  assert.equal(desktopScan(saved, account).checkpoint, head);
  assert.equal(desktopScan(saved, account).pendingScan, null);
  await assert.rejects(scanAction(session(account), {action:"finishScan", id:batch.id, response:""}), /changed/);
  assert.throws(() => decodeStealthState({...saved, desktopScans:{bad:desktopScan(saved, account)}}));
});

test("upgrade rewinds an unscoped per-owner batch and preserves unrelated rows", async t => {
  const head = START + 100_000;
  const state = decodeStealthState(undefined);
  const f = fixture([event(head - 5, 0)], head);
  const batch = await prepareScanBatch(f.client, null, null, null);
  if ("done" in batch || !batch.rows.length) throw Error("missing batch");
  const prior = editDesktopScan(state, account);
  prior.cursor = batch.startCursor;
  prior.pendingScan = batch;
  editDesktopScan(state, unknown).checkpoint = head;
  let saved = structuredClone(state);
  let writes = 0;
  const local = {
    get: async () => ({ stealthV1: structuredClone(saved) }),
    set: async (items: {stealthV1: typeof state}) => { saved = items.stealthV1; writes++; },
  };
  Object.assign(globalThis, {chrome:{storage:{local}}});
  t.after(() => Reflect.deleteProperty(globalThis, "chrome"));
  const recovered = decodeStealthState(structuredClone(saved));
  assert.equal(desktopScan(recovered,account).pendingScan,null);
  assert.deepEqual(desktopScan(recovered,account).cursor,batch.startCursor);
  await migrateDesktopScans();
  await migrateDesktopScans();
  assert.equal(writes, 1);
  assert.deepEqual(saved, recovered);
  assert.equal(desktopScan(saved,unknown).checkpoint, head);
  const session = { address:account, account:{type:"localVault"}, state:saved, client:()=>f.client,
    current:async()=>saved, update:async(change:(next:typeof state)=>void)=>change(saved) } as unknown as StealthSession;
  await scanAction(session,{action:"scan"});
  const fresh = desktopScan(saved,account).pendingScan!;
  assert.notEqual(fresh.id,batch.id);
  assert.equal(fresh.owner,account);
  assert.deepEqual(fresh.rows,batch.rows);
  const bad = structuredClone(saved);
  editDesktopScan(bad,unknown).pendingScan = fresh;
  assert.throws(()=>decodeStealthState(bad), /Invalid saved Stealth state/);
  // First pairing cannot prove who checked the earlier blocks. The fresh
  // search must still include the interrupted batch after a long delay.
  Object.assign(chrome.storage, { session: { get: async () => ({}), set: async () => {} } });
  await storeDesktopProfiles({ [account]: "st:eth:" + vector.metaAddress });
  const restart = desktopScan(saved, account);
  assert.equal(restart.pendingScan, null);
  assert.equal(restart.scanMode, "history");
  assert.equal(restart.startBlock, batch.startCursor.recent!.floorBlock);
  prior.pendingScan.envelope += " ";
  assert.throws(()=>decodeStealthState(state), /envelope/);
});

test("switching the receiving profile of the same owner invalidates only its scan", async t => {
  const head = START + 100_000;
  const f = fixture([event(head - 5, 0)], head);
  let saved = decodeStealthState(undefined);
  const batch = await prepareScanBatch(f.client, null, null, null, account);
  if ("done" in batch || !batch.rows.length) throw Error("missing batch");
  const profile = "st:eth:" + vector.metaAddress;
  const other = "st:eth:0x" + vector.metaAddress.slice(68) + vector.metaAddress.slice(2,68);
  Object.assign(editDesktopScan(saved,account), {profileId:profileId(profile),checkpoint:head - 3,cursor:batch.startCursor,pendingScan:batch});
  editDesktopScan(saved,unknown).checkpoint = head;
  let writes = 0;
  const local = {
    get:async()=>({stealthV1:structuredClone(saved)}),
    set:async(items:{stealthV1:typeof saved})=>{saved = items.stealthV1;writes++;},
  };
  const session = {get:async()=>({}),set:async()=>{}};
  Object.assign(globalThis,{chrome:{storage:{session,local}}});
  t.after(()=>Reflect.deleteProperty(globalThis, "chrome"));
  await storeDesktopProfiles({[account]:profile});
  assert.equal(writes,0);
  await storeDesktopProfiles({[account]:other});
  await storeDesktopProfiles({[account]:other});
  assert.equal(writes,1);
  const scan = desktopScan(decodeStealthState(saved),account);
  assert.equal(scan.profileId,profileId(other));
  assert.equal(scan.pendingScan,null);
  assert.equal(scan.cursor,null);
  assert.equal(scan.checkpoint,null);
  assert.equal(desktopScan(saved,unknown).checkpoint,head);
});
