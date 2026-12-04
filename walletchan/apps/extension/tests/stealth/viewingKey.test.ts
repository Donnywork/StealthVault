import assert from "node:assert/strict";
import test from "node:test";
import { hexToBytes, type Address, type Hex } from "viem";
import vectors from "./sdk_vectors.json";
import { decodeStealthState } from "../../src/chrome/stealth/repository";
import { findViewedPayments, openViewingKey, sealViewingKey } from "../../src/chrome/stealth/viewingKey";

test("encrypted viewing material is bound to its account, local wallet and registered profile", async () => {
  const v = vectors.vectors[0], meta = "st:eth:" + v.metaAddress;
  const secret = new Uint8Array(hexToBytes(v.viewingPrivateKey as Hex));
  const master = () => crypto.subtle.generateKey({ name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]);
  const key = await master();
  const address = "0x1111111111111111111111111111111111111111";
  const stored = await sealViewingKey(key, secret, "first", address, meta);
  const opened = await openViewingKey(key, stored);
  assert.ok(opened.every((b, i) => b === secret[i]));
  await assert.rejects(openViewingKey(key, { ...stored, accountId: "second" }));
  await assert.rejects(openViewingKey(key, { ...stored, meta: "st:eth:" + vectors.vectors[1].metaAddress + "00" }));
  await assert.rejects(openViewingKey(await master(), stored));
  await assert.rejects(sealViewingKey(key, new Uint8Array(hexToBytes(v.spendingPrivateKey as Hex)), "first", address, meta));
  const item = { ephemeralPubKey: v.ephemeralPublicKey as Hex, viewTag: Number(v.viewTag), stealthAddress: v.stealthAddress as Address };
  assert.deepEqual(findViewedPayments(opened, meta, [item, { ...item, stealthAddress: address }, { ...item, viewTag: item.viewTag ^ 1 }]), [item.stealthAddress]);
  opened.fill(0); secret.fill(0);
});

test("an unfinished month scan resets once without discarding a completed checkpoint or an explicit history search", () => {
  const start = 6_000_000;
  const cursor = { nextBlock: start, afterLogIndex: -1, endBlock: start + 100, endHash: ("0x" + "ab".repeat(32)) as Hex };
  const state = decodeStealthState(undefined);
  state.checkpoint = start - 30;
  state.cursor = { ...cursor, recent: { latestBlock: start + 200, floorBlock: start - 1000, rangeSize: 10 } };
  const migrated = decodeStealthState(state);
  assert.equal(migrated.cursor, null);
  assert.equal(migrated.checkpoint, start - 30);
  assert.deepEqual(decodeStealthState(migrated), migrated);
  assert.deepEqual(decodeStealthState({ ...state, scanMode: "history", cursor }).cursor, cursor);
});
