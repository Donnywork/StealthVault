import assert from "node:assert/strict";
import test from "node:test";
import { numberToHex, TransactionReceiptNotFoundError, type Hex } from "viem";
import { fixture, token } from "./sendFixture";
import { decodeStealthState } from "../../src/chrome/stealth/repository";
import type { PreparedSend } from "../../src/chrome/stealth/send";
import { sendAction } from "../../src/chrome/stealth/sendActions";
import { runSend } from "../../src/chrome/stealth/sendExecution";
import type { StealthSession } from "../../src/chrome/stealth/session";

type Fixture = ReturnType<typeof fixture>;

function recovery(f: Fixture, payment: PreparedSend, type = "localVault") {
  const state = decodeStealthState(undefined);
  state.pendingSends.push(payment);
  const session = {
    auth: { binding: "fixture", assertCurrent() {} },
    account: { id: payment.accountId, type },
    address: payment.account,
    client: () => f.client,
    current: async () => structuredClone(state),
    update: async (change: (s: typeof state) => void) => {
      change(state);
      decodeStealthState(structuredClone(state));
    },
  } as unknown as StealthSession;
  const call = (action: string, fields: Record<string, unknown> = {}) =>
    sendAction(session, { action, id: payment.id, ...fields });
  const last = payment.steps.filter(step => step.hash).at(-1)!;
  const archive = () => call("archiveSend", { hash: last.hash, reason: "interrupted" });
  return { state, call, archive };
}

async function reverted(atomic = false) {
  const f = fixture();
  f.options.atomic = atomic;
  f.options.revertOnce = atomic ? 0 : 1;
  const draft = await f.prepare(atomic);
  const failed = await runSend(f.client, draft, f.effects);
  const step = failed.steps[f.options.revertOnce];
  assert.equal(step.status, "reverted");
  const hash = step.hash!;
  const receipt = await f.client.getTransactionReceipt({ hash });
  return { f, draft, failed, hash, receipt };
}

test("a canonical successful transfer supersedes the revert without signing or resending", async () => {
  for (const atomic of [false, true]) {
    const { f, draft, failed, hash, receipt } = await reverted(atomic);
    const read = f.api.getTransactionReceipt;
    const replacement = { ...receipt, status: "success", blockNumber: 128n, blockHash: numberToHex(128n, { size: 32 }) };
    f.api.getTransactionReceipt = async request => request.hash === hash ? replacement : read(request);
    f.options.finalized = 128n;
    const result = await runSend(f.client, failed, { ...f.effects, sign: async () => assert.fail("duplicate signature") });
    const step = result.steps[f.options.revertOnce];
    assert.equal(step.hash, hash);
    assert.equal(step.status, "confirmed");
    assert.equal(step.blockNumber, "128");
    assert.equal(step.attempts, undefined);
    assert.equal(result.maximumFees, draft.maximumFees);
    assert.equal(result.status, atomic ? "confirmed" : "pending");
    assert.deepEqual(f.saved(), result);
    assert.equal(f.payloads.length, atomic ? 1 : 2);
    if (!atomic) {
      assert.equal(result.steps[2].status, "ready");
      const done = await runSend(f.client, result, f.effects);
      assert.equal(done.status, "confirmed");
      assert.equal(f.payloads.filter(row => row.to.toLowerCase() === token.toLowerCase()).length, 1);
    }
  }
});

test("a desktop reply is ignored if the original succeeds between review and submission", async () => {
  const { f, failed, receipt, hash } = await reverted();
  f.options.finalized = 122n;
  const { state, call } = recovery(f, failed);
  const preview = await call("resumeSend", { retryHash: hash }) as { offlineRequest: { index: number } };
  assert.equal(preview.offlineRequest.index, 1);
  const read = f.api.getTransactionReceipt;
  f.api.getTransactionReceipt = async request => request.hash === hash ? { ...receipt, status: "success" } : read(request);
  await call("resumeSend", { retryHash: hash, response: "stale reply must not be used" });
  assert.deepEqual(state.pendingSends[0].steps.map(s => s.status), ["confirmed", "confirmed", "ready"]);
  assert.equal(f.payloads.length, 2);
});

test("retry requires a matching canonical finalized revert and a fresh nonce", async () => {
  const { f, failed, hash, receipt } = await reverted();
  const read = f.api.getTransactionReceipt;
  const retry = () => runSend(f.client, failed, { ...f.effects, sign: async () => assert.fail("unexpected signing") });
  f.options.finalized = 121n;
  await assert.rejects(retry(), /finalize/);
  f.options.finalized = 125n;
  f.api.getTransactionReceipt = async request => {
    if (request.hash === hash) throw new TransactionReceiptNotFoundError({ hash });
    return read(request);
  };
  await assert.rejects(retry(), /disappeared/);
  for (const [change, error] of [
    [{ blockHash: numberToHex(1n, { size: 32 }) }, /finalize/],
    [{ transactionHash: numberToHex(5n, { size: 32 }) }, /does not match/],
    [{ from: failed.stealthAddress }, /does not match/],
    [{ status: "success", logs: [] }, /did not emit/],
  ] as const) {
    f.api.getTransactionReceipt = async request => request.hash === hash ? { ...receipt, ...change } : read(request);
    await assert.rejects(retry(), error);
  }
  f.api.getTransactionReceipt = read;
  f.api.getTransactionCount = async () => 1;
  await assert.rejects(retry(), /nonce has not advanced/);
  assert.deepEqual(f.saved(), failed);
  assert.equal(f.payloads.length, 2);
});

test("a corrected revert fee requires a fresh review and is counted exactly once", async () => {
  const { f, draft, failed, hash, receipt } = await reverted(true);
  f.options.finalized = 130n;
  f.api.getTransactionReceipt = async () => ({ ...receipt, effectiveGasPrice: 101n });
  await assert.rejects(runSend(f.client, failed, f.effects), /finalized fee changed/);
  const corrected = f.saved();
  assert.equal(corrected.steps[0].attempts?.length, 1);
  assert.equal(corrected.steps[0].attempts?.[0].hash, hash);
  assert.equal(BigInt(corrected.maximumFees), BigInt(draft.maximumFees) + 21000n * 101n);
  assert.equal(f.payloads.length, 1);
  assert.equal((await runSend(f.client, corrected, f.effects)).status, "confirmed");
});

test("a finalized revert can be archived without retry, including after losing batch support", async () => {
  for (const atomic of [false, true]) {
    const { f, failed } = await reverted(atomic);
    f.options.atomic = false;
    const { state, call, archive } = recovery(f, failed, atomic ? "privateKey" : "localVault");
    f.options.finalized = 120n;
    await assert.rejects(archive(), /finalized/);
    assert.equal(state.pendingSends.length, 1);
    f.options.finalized = 130n;
    await archive();
    assert.deepEqual(state.pendingSends, []);
    assert.deepEqual(state.archivedSends, [{
      ...failed, outcomes: atomic ? ["reverted"] : ["confirmed", "reverted"],
    }]);
    assert.equal(state.paymentProofs, undefined);
    assert.equal(f.payloads.length, atomic ? 1 : 2);
    await assert.rejects(archive(), /no longer available/);
    if (!atomic) {
      const next = await f.prepare();
      state.pendingSends.push(next);
      const review = await call("confirmSend", { id: next.id }) as { offlineRequest: { index: number } };
      assert.equal(review.offlineRequest.index, 0);
    }
  }
});

async function fundingOnly(f: Fixture) {
  return runSend(f.client, await f.prepare(), {
    assertCurrent: f.effects.assertCurrent, save: f.effects.save,
    offlineSign: async tx => tx.nonce === 0 ? f.effects.sign(tx) : null,
  });
}

function hideReceipt(f: Fixture, hash: Hex) {
  const read = f.api.getTransactionReceipt;
  f.api.getTransactionReceipt = async request => {
    if (request.hash === hash) throw new TransactionReceiptNotFoundError({ hash });
    return read(request);
  };
}

test("recover missing funding with an unsigned next step only after nonce finality", async () => {
  const f = fixture();
  const draft = await fundingOnly(f);
  assert.deepEqual(draft.steps.map(s => s.status), ["confirmed", "ready", "ready"]);
  const { state, call, archive } = recovery(f, draft);
  f.options.finalized = 130n;
  await assert.rejects(archive(), /succeeded/);
  hideReceipt(f, draft.steps[0].hash!);
  await assert.rejects(call("resumeSend"), /disappeared/);
  f.api.getTransactionCount = async () => 0;
  await assert.rejects(archive(), /finalized/);
  f.api.getTransactionCount = async () => 1;
  await archive();
  assert.deepEqual(state.archivedSends, [{ ...draft, outcomes: ["unknown"] }]);
  assert.deepEqual(state.pendingSends, []);
  assert.equal(f.payloads.length, 1);
  state.archivedSends![0].outcomes = ["confirmed"];
  assert.throws(() => decodeStealthState(state));
  state.archivedSends![0].outcomes = ["unknown", "unknown"];
  assert.throws(() => decodeStealthState(state));
});

test("an earlier disappearance cannot hide a later live transaction or a changed journal", async () => {
  const f = fixture();
  f.options.interruptOnce = 1;
  await assert.rejects(runSend(f.client, await f.prepare(), f.effects), /response lost/);
  const draft = f.saved();
  const { state, archive } = recovery(f, draft, "seedPhrase");
  hideReceipt(f, draft.steps[0].hash!);
  f.options.finalized = 121n;
  await assert.rejects(archive(), /finalized/);
  const read = f.api.getTransactionReceipt;
  f.options.finalized = 130n;
  hideReceipt(f, draft.steps[1].hash!);
  f.api.getTransactionCount = async () => 1;
  await assert.rejects(archive(), /finalized/);
  assert.equal(state.pendingSends.length, 1);
  f.api.getTransactionReceipt = async request => {
    if (request.hash === draft.steps[1].hash) state.pendingSends[0].steps[1].status = "confirmed";
    return read(request);
  };
  await assert.rejects(archive(), /changed/);
  assert.equal(state.pendingSends.length, 1);
  f.api.getTransactionReceipt = read;
  state.pendingSends[0].steps[1].status = "pending";
  await archive();
  assert.deepEqual(state.archivedSends, [{ ...draft, outcomes: ["unknown", "confirmed"] }]);
  assert.equal(f.payloads.length, 2);
});
