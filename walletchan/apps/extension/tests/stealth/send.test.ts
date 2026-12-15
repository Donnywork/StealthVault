import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { IDBFactory, IDBKeyRange } from "fake-indexeddb";
import { clearHistoryDatabase } from "../../src/chrome/history/database";
import {
  encodeAbiParameters,
  encodeEventTopics,
  erc20Abi,
  keccak256,
  numberToHex,
  parseTransaction,
  TransactionNotFoundError,
  TransactionReceiptNotFoundError,
  type Address,
  type Hex,
  type TransactionSerializableEIP1559,
} from "viem";
import { privateKeyToAccount } from "viem/accounts";
import { clearAllNonces } from "../../src/chrome/forceInclusion/nonceManager";
import {
  ANNOUNCER,
  announcerAbi,
  PINNED_TOKEN,
  REGISTRY,
} from "../../src/chrome/stealth/deployment";
import type { StealthClient } from "../../src/chrome/stealth/rpc";
import {
  assertSend,
  prepareSend,
  paymentCalls,
  publicSend,
  reviseSend,
  withdrawalTopUp,
  type PreparedSend,
} from "../../src/chrome/stealth/send";
import { offlinePaymentRequest } from "../../src/chrome/stealth/offlinePayment";
import { readSendFunds } from "../../src/chrome/stealth/sendFunds";
import { estimateFeeTiers } from "../../src/chrome/gas/feeEstimator";
import { decodeStealthState } from "../../src/chrome/stealth/repository";
import { runSend } from "../../src/chrome/stealth/sendExecution";
import { sendAction } from "../../src/chrome/stealth/sendActions";
import type { StealthSession } from "../../src/chrome/stealth/session";

const file = (name: string) => JSON.parse(readFileSync(new URL(name, import.meta.url), "utf8"));
const meta = "st:eth:" + file("./sdk_vectors.json").vectors[0].metaAddress;
const runtime = file("./sepolia-runtime.json");
const signer = privateKeyToAccount(("0x" + "01".padStart(64, "0")) as Hex);
const delegate = "0x2222222222222222222222222222222222222222";
const token = PINNED_TOKEN.address;
const amount = 1234n;

function fixture() {
  clearAllNonces();
  const payloads: { hash: Hex; to: Address }[] = [];
  const receipts = new Map<Hex, object>();
  let current: PreparedSend,
    nonce = 0;
  const options = { atomic: false, revertOnce: -1, interruptOnce: -1, dropBeforePostOnce: false };
  const log = (name: "Transfer" | "Announcement") =>
    name === "Transfer"
      ? {
          address: token,
          topics: encodeEventTopics({
            abi: erc20Abi,
            eventName: name,
            args: { from: signer.address, to: current.stealthAddress },
          }),
          data: numberToHex(amount, { size: 32 }),
        }
      : {
          address: ANNOUNCER,
          topics: encodeEventTopics({
            abi: announcerAbi,
            eventName: name,
            args: { schemeId: 1n, stealthAddress: current.stealthAddress, caller: signer.address },
          }),
          data: encodeAbiParameters(
            [{ type: "bytes" }, { type: "bytes" }],
            [current.ephemeralPublicKey, current.metadata],
          ),
        };
  const api = {
    getChainId: async () => 11155111,
    getCode: async ({ address }: { address: Address }) =>
      address === ANNOUNCER
        ? runtime.announcer
        : address === REGISTRY
          ? runtime.registry
          : address === signer.address
            ? options.atomic
              ? "0xef0100" + delegate.slice(2)
              : undefined
            : "0x1234",
    getBlock: async ({ blockNumber, blockTag }: { blockNumber?: bigint; blockTag?: string } = {}) => {
      assert.notEqual(blockTag, "finalized", "private sends settle on inclusion");
      const number = blockNumber ?? 120n;
      return { number, hash: numberToHex(number, { size: 32 }), baseFeePerGas: 100n, gasLimit: 1000000n, gasUsed: 500000n };
    },
    call: async () => ({ data: numberToHex(1n, { size: 32 }) }),
    estimateMaxPriorityFeePerGas: async () => 5n,
    estimateGas: async () => 30000n,
    getBalance: async () => 10n ** 20n,
    readContract: async ({ functionName }: { functionName: string }) =>
      functionName === "supportsExecutionMode" ? true : 999999n,
    getTransactionCount: async () => nonce,
    getTransaction: async ({ hash }: { hash: Hex }) => {
      throw new TransactionNotFoundError({ hash });
    },
    getTransactionReceipt: async ({ hash }: { hash: Hex }) => {
      const r = receipts.get(hash);
      if (!r) throw new TransactionReceiptNotFoundError({ hash });
      return r;
    },
    sendRawTransaction: async ({ serializedTransaction }: { serializedTransaction: Hex }) => {
      if (options.dropBeforePostOnce) {
        options.dropBeforePostOnce = false;
        throw Error("disconnected before post");
      }
      const decoded = parseTransaction(serializedTransaction),
        hash = keccak256(serializedTransaction);
      assert.equal(
        current.steps.find((s) => s.hash === hash)?.status,
        "pending",
        "hash stored before posting",
      );
      assert.equal(decoded.nonce, nonce++);
      payloads.push({ hash, to: decoded.to as Address });
      const isRevert = options.revertOnce === payloads.length - 1;
      const logs = [];
      if (current.atomic || decoded.to?.toLowerCase() === token.toLowerCase())
        logs.push(log("Transfer"));
      if (current.atomic || decoded.to?.toLowerCase() === ANNOUNCER.toLowerCase())
        logs.push(log("Announcement"));
      const r = {
        transactionHash: hash,
        blockNumber: BigInt(120 + payloads.length),
        blockHash: numberToHex(120 + payloads.length, { size: 32 }),
        gasUsed: 21000n,
        effectiveGasPrice: 100n,
        from: signer.address,
        to: decoded.to,
        status: isRevert ? "reverted" : "success",
        logs,
      };
      receipts.set(hash, r);
      if (options.interruptOnce === payloads.length - 1) throw Error("response lost");
      return hash;
    },
    waitForTransactionReceipt: async ({ hash, confirmations }: { hash: Hex; confirmations: number }) => {
      assert.equal(confirmations, 1);
      return receipts.get(hash);
    },
  };
  const client = api as unknown as StealthClient;
  const effects = {
    sign: signer.signTransaction,
    save: async (s: PreparedSend) => {
      assertSend(s);
      current = structuredClone(s);
    },
    assertCurrent: async () => {},
  };
  const prepare = async (atomic = false) => {
    const draft = await prepareSend(
      client,
      "acc",
      signer.address,
      { asset: token, amount: amount.toString(), recipient: meta, atomic },
      60000n,
    );
    current = structuredClone(draft);
    return draft;
  };
  return { options, api, client, effects, prepare, payloads, saved: () => current };
}

test("withdrawal fuel rounds upward to fixed 0.0001 ETH multiples", () => {
  assert.equal(withdrawalTopUp(50000n, 1000000000n, 0n), 100000000000000n);
  assert.equal(withdrawalTopUp(50000n, 1000000000n, 1n), 200000000000000n);
  assert.throws(() => withdrawalTopUp(0n, 1n, 1n), /measurement/);
});
test("ordered send journals each leg, stops on revert, and only retries the failed leg", async () => {
  const f = fixture(),
    draft = await f.prepare();
  f.options.revertOnce = 1;
  const interrupted = await runSend(f.client, draft, f.effects);
  assert.deepEqual(
    interrupted.steps.map((s) => s.status),
    ["confirmed", "reverted", "ready"],
  );
  assert.equal(BigInt(interrupted.maximumFees), BigInt(draft.maximumFees) + 21000n * 100n);
  assert.equal(interrupted.steps[1].attempts?.[0].hash, f.payloads[1].hash);
  const complete = await runSend(f.client, interrupted, f.effects);
  assert.equal(complete.status, "confirmed");
  assert.deepEqual(
    f.payloads.map((p) => p.to.toLowerCase()),
    [draft.stealthAddress, token, token, ANNOUNCER].map((s) => s.toLowerCase()),
  );
});
test("a receipt from a replaced block does not advance a payment or repost the funded step", async () => {
  const f = fixture(), draft = await f.prepare();
  const getBlock = f.api.getBlock;
  f.api.getBlock = async args => {
    const block = await getBlock(args);
    return args?.blockNumber === undefined ? block : { ...block, hash: numberToHex(0, { size: 32 }) };
  };
  const pending = await runSend(f.client, draft, f.effects);
  assert.equal(pending.steps[0].status, "pending");
  assert.equal(f.payloads.length, 1);
  f.api.getBlock = getBlock;
  const done = await runSend(f.client, pending, f.effects);
  assert.equal(done.status, "confirmed");
  assert.equal(f.payloads.length, draft.steps.length);
  assert.equal(f.payloads.filter(p => p.to.toLowerCase() === draft.stealthAddress.toLowerCase()).length, 1);
});

test("accepted POST with lost response and crash before dispatch both resume without duplicate funding", async () => {
  for (const before of [true, false]) {
    const f = fixture(),
      draft = await f.prepare();
    if (before) f.options.dropBeforePostOnce = true;
    else f.options.interruptOnce = 0;
    await assert.rejects(runSend(f.client, draft, f.effects));
    const journaledHash = f.saved().steps[0].hash;
    assert.equal(f.saved().steps[0].status, "pending");
    const completed = await runSend(f.client, f.saved(), f.effects);
    assert.equal(completed.status, "confirmed");
    assert.equal(completed.steps[0].hash, journaledHash);
    assert.equal(f.payloads.length, 3);
  }
});
test("receipt polling waits for the saved hash, then confirms without funding twice", async () => {
  const f = fixture();
  const draft = await f.prepare();
  const wait = f.api.waitForTransactionReceipt;
  f.api.waitForTransactionReceipt = async () => {
    throw Object.assign(new Error("timeout"), { name: "WaitForTransactionReceiptTimeoutError" });
  };
  const pending = await runSend(f.client, draft, f.effects);
  const hash = pending.steps[0].hash!;
  const read = f.api.getTransactionReceipt;
  f.api.getTransactionReceipt = async () => { throw new TransactionReceiptNotFoundError({ hash }); };
  const poll = { ...f.effects, pollPendingReceipt: true };
  assert.deepEqual(await runSend(f.client, pending, poll), pending);
  assert.equal(f.payloads.length, 1);
  f.api.getTransactionReceipt = read;
  f.api.waitForTransactionReceipt = wait;
  const done = await runSend(f.client, pending, poll);
  assert.equal(done.status, "confirmed");
  assert.deepEqual(done.steps.map(s => s.blockNumber), ["121", "122", "123"]);
  assert.equal(done.steps[0].hash, hash);
  assert.equal(f.payloads.length, 3);
});

test("a reopened sender keeps its confirmed receipt until Done", async () => {
  const f = fixture();
  const done = await runSend(f.client, await f.prepare(), f.effects);
  const journal = structuredClone(done);
  journal.status = "pending";
  journal.steps.at(-1)!.status = "pending";
  delete journal.steps.at(-1)!.blockNumber;
  const state = { pendingSends: [journal] };
  const session = {
    account: { type: "privateKey", id: journal.accountId }, address: journal.account,
    current: async () => state, client: () => f.client,
    update: async (change: (s: typeof state) => void) => change(state),
  } as unknown as StealthSession;
  const act = (action: string) => sendAction(session, { action, id: journal.id });
  await assert.rejects(act("dismissSend"), /Only a confirmed/);
  await act("resumeSend");
  assert.equal(state.pendingSends[0].status, "confirmed");
  assert.deepEqual(state.pendingSends[0].steps, done.steps);
  await act("resumeSend");
  assert.equal(f.payloads.length, 3);
  await act("dismissSend");
  assert.deepEqual(state.pendingSends, []);
});
test("atomic option requires active delegation and submits exactly one batch", async () => {
  const f = fixture();
  await assert.rejects(f.prepare(true), /one-time EIP-7702 delegation/);
  assert.equal(f.payloads.length, 0);
  f.options.atomic = true;
  const draft = await f.prepare(true);
  assert.equal(draft.steps.length, 1);
  assert.equal((await runSend(f.client, draft, f.effects)).status, "confirmed");
  assert.equal(f.payloads.length, 1);
  assert.equal(f.payloads[0].to.toLowerCase(), signer.address.toLowerCase());
});
test("decoder rejects a saved token, amount or step order mismatched to the review", async () => {
  const f = fixture(),
    draft = await f.prepare();
  assert.throws(() => assertSend({ ...draft, amount: "15" }));
  assert.throws(() => assertSend({ ...draft, steps: [...draft.steps].reverse() }));
});

test("unknown tokens require ordered execution and a false-returning token never funds or announces", async () => {
  const f = fixture();
  const input = {
    recipient: meta,
    asset: delegate as Address,
    amount: amount.toString(),
    atomic: true,
  };
  await assert.rejects(prepareSend(f.client, "acc", signer.address, input, 60000n), /ordered send/);
  f.api.call = async () => ({ data: numberToHex(0n, { size: 32 }) });
  await assert.rejects(
    prepareSend(f.client, "acc", signer.address, { ...input, atomic: false }, 60000n),
    /did not return success/,
  );
  assert.deepEqual(f.payloads, []);
});

test("ETH-only sends use the reviewed custom caps and two transactions without withdrawal fuel", async () => {
  const f = fixture();
  const input = {
    recipient: meta,
    asset: "eth" as const,
    amount: "77",
    atomic: false,
    fees: { gasTier: "custom" as const, maxFeePerGas: "150", maxPriorityFeePerGas: "5" },
  };
  const draft = await prepareSend(f.client, "acc", signer.address, input, 0n);
  assert.equal(draft.topUpWei, "0");
  assert.deepEqual(
    draft.steps.map((step) => step.label),
    ["Send ETH", "Publish ERC-5564 announcement"],
  );
  const unsigned: Parameters<typeof signer.signTransaction>[0][] = [];
  const result = await runSend(f.client, draft, {
    ...f.effects,
    sign: async (tx) => {
      unsigned.push(tx);
      return signer.signTransaction(tx);
    },
  });
  assert.equal(result.status, "confirmed");
  assert.deepEqual(
    unsigned.map((tx) => [tx.value, tx.maxFeePerGas, tx.maxPriorityFeePerGas]),
    [
      [77n, 150n, 5n],
      [0n, 150n, 5n],
    ],
  );
});
test("durable journal or live-authority failure prevents publication", async () => {
  const f = fixture();
  const draft = await f.prepare();
  await assert.rejects(
    runSend(f.client, draft, {
      ...f.effects,
      save: async () => {
        throw Error("storage full");
      },
    }),
    /storage full/,
  );
  assert.equal(f.payloads.length, 0);
  let calls = 0;
  await assert.rejects(
    runSend(f.client, draft, {
      ...f.effects,
      assertCurrent: async () => {
        if (calls++) throw Error("locked");
      },
    }),
    /locked/,
  );
  assert.equal(f.payloads.length, 0);
  assert.equal(f.saved().steps[0].nonce, 0, "failed storage did not leave a gap");
});
test("revising a review preserves the recipient, replaces the quote and invalidates stale approvals", async () => {
  const f = fixture();
  const original = await f.prepare();
  delete original.gasTier; // A saved review created before fee selection moved here.
  const state = { pendingSends: [original] };
  const session = {
    account: { type: "privateKey", id: original.accountId },
    address: original.account,
    current: async () => state,
    client: () => f.client,
    update: async (change: (s: typeof state) => void) => change(state),
  } as unknown as StealthSession;
  const revise = (id: string, atomic: boolean, fees?: unknown) =>
    sendAction(session, { action: "reviseSend", id, atomic, fees });
  await assert.rejects(revise(original.id, true), /delegation/);
  assert.equal(state.pendingSends[0], original);
  await revise(original.id, false, {
    gasTier: "custom",
    maxFeePerGas: "155",
    maxPriorityFeePerGas: "5",
  });
  const updated = state.pendingSends[0];
  assert.notEqual(updated.id, original.id);
  for (const key of ["stealthAddress", "ephemeralPublicKey", "metadata", "asset", "amount"] as const)
    assert.equal(updated[key], original[key]);
  assert.equal(updated.maxFeePerGas, "155");
  assert.equal(updated.gasTier, "custom");
  assert.equal(
    BigInt(updated.maximumFees),
    updated.steps.reduce((sum, s) => sum + BigInt(s.gas) * 155n, 0n),
  );
  await assert.rejects(
    sendAction(session, { action: "confirmSend", id: original.id }),
    /no longer available/,
  );
  f.options.atomic = true;
  await revise(updated.id, true);
  const combined = state.pendingSends[0];
  assert.equal(combined.steps.length, 1);
  assert.equal(combined.maxFeePerGas, "155");
  assert.equal(combined.stealthAddress, original.stealthAddress);
  assert.equal(f.payloads.length, 0);
  combined.status = "pending";
  await assert.rejects(revise(combined.id, false), /Only unsigned/);
});

test("a sender can review an unaffordable fee but cannot submit the payment", async () => {
  const f = fixture();
  f.api.getBalance = async () => 0n;
  const draft = await f.prepare();
  assert.equal(draft.insufficientBalance, true);
  await assert.rejects(runSend(f.client, draft, f.effects), /Insufficient ETH/);
  assert.deepEqual(f.payloads, []);
  assert.equal(f.saved().status, "review");
});

test("StealthVault reviews each ordered step offline and resumes after a reverted announcement", async () => {
  const f = fixture();
  const draft = await f.prepare();
  const state = { pendingSends: [draft], networkId: "test-network", submissions: [] };
  Object.assign(globalThis, {
    indexedDB: new IDBFactory(), IDBKeyRange,
    chrome: {runtime: {sendMessage: async () => {}}, storage: {local: {
      get: async (key: string) => key === "stealthV1" ? {stealthV1:structuredClone(state)} : {},
      remove: async () => {},
    }}},
  });
  await clearHistoryDatabase();
  const auth = {binding:"session", assertCurrent() {}};
  const session = {
    auth, account:{type:"localVault", id:draft.accountId}, address:draft.account, client:() => f.client,
    current:async () => structuredClone(state),
    update:async (mutate:(s:typeof state)=>void) => {
      mutate(state);
      await f.effects.save(state.pendingSends[0]);
    },
  } as unknown as StealthSession;
  const advance = async (response?: string) => {
    const payment = state.pendingSends[0];
    const retry = payment.steps.find(step => step.status === "reverted");
    return await sendAction(session, {id:payment.id, action:payment.status === "review" ? "confirmSend":"resumeSend", response, retryHash:retry?.hash}) as
      {status: string; offlineRequest?: {index:number; envelope:string}};
  };
  const sign = async (request: string) => {
    const {id, params} = JSON.parse(request);
    assert.equal(params.payment.length, 3);
    const signedTx = await signer.signTransaction(parseTransaction(params.tx) as TransactionSerializableEIP1559);
    return JSON.stringify({v:1,id,result:{signedTx,hash:keccak256(signedTx)}});
  };
  let preview = await advance();
  assert.equal(preview.offlineRequest?.index,0);
  const stale = await sign(preview.offlineRequest!.envelope);
  auth.binding="new-session";
  await assert.rejects(advance(stale), /expired request/);
  assert.equal(f.payloads.length,0);
  preview=await advance();
  const first=await sign(preview.offlineRequest!.envelope);
  preview=await advance(first);
  assert.equal(preview.offlineRequest?.index,1);
  await assert.rejects(advance(first), /another step/);
  assert.equal(f.payloads.length,1);
  preview=await advance(await sign(preview.offlineRequest!.envelope));
  assert.equal(preview.offlineRequest?.index,2);
  f.options.revertOnce=2;
  preview=await advance(await sign(preview.offlineRequest!.envelope));
  assert.equal(preview.status,"pending");
  assert.equal(state.pendingSends[0].steps[2].status,"reverted");
  preview=await advance();
  assert.equal(preview.offlineRequest?.index,2);
  preview=await advance(await sign(preview.offlineRequest!.envelope));
  assert.equal(preview.status,"confirmed");
  assert.deepEqual(f.payloads.map(p=>p.to.toLowerCase()),[draft.stealthAddress,token,ANNOUNCER,ANNOUNCER].map(s=>s.toLowerCase()));
});

test("private amount controls reserve the transfer and announcement gas and keep exact token balances", async () => {
  const f = fixture();
  const calls: Address[] = [];
  const client = {
    ...f.api,
    estimateGas: async ({ to }: { to: Address }) => {
      calls.push(to);
      return to === ANNOUNCER ? 43_000n : 210_000n;
    },
  } as unknown as StealthClient;
  const cap = (await estimateFeeTiers(client, 11155111))!.tiers.fast.maxFeePerGas;
  const funds = await readSendFunds(client, signer.address, "eth");
  assert.equal(funds.balance, (10n ** 20n).toString());
  assert.equal(BigInt(funds.fees!), (43_000n + 210_000n) * 120n / 100n * cap);
  assert.equal(calls.length, 2);
  assert.ok(calls.includes(ANNOUNCER));
  assert.deepEqual(f.payloads, []);
  f.api.readContract = async () => (2n ** 150n) + 1n;
  assert.deepEqual(await readSendFunds(f.client, signer.address, token), {
    balance: ((2n ** 150n) + 1n).toString(), fees: "0",
  });
  f.api.estimateGas = async () => { throw Error("estimate unavailable"); };
  assert.deepEqual(await readSendFunds(f.client, signer.address, "eth"), { balance: funds.balance, fees: null });
  f.api.getBalance = async () => 0n;
  assert.deepEqual(await readSendFunds(f.client, signer.address, "eth"), { balance: "0", fees: "0" });
  f.api.getChainId = async () => 1;
  await assert.rejects(readSendFunds(f.client, signer.address, token), /Sepolia/);
});

test("private ETH data survives MAX, review, re-quote and both signing paths", async () => {
  const f = fixture();
  const estimates: Hex[] = [];
  const client = {
    ...f.api,
    getCode: async ({ address }: { address: Address }) =>
      address === ANNOUNCER || address === REGISTRY ? f.api.getCode({ address }) : "0x",
    estimateGas: async ({ data }: { data: Hex }) => { estimates.push(data); return 30_000n; },
  } as unknown as StealthClient;
  const input = { asset: "eth" as const, amount: "75", atomic: false, recipient: meta, transferData: "0xcafe" as Hex };
  await readSendFunds(client, signer.address, "eth", input.transferData);
  assert.equal(estimates[0], input.transferData);
  const draft = await prepareSend(client, "acc", signer.address, input);
  const revised = await reviseSend(client, draft, false, { gasTier: "fast" });
  assert.equal(publicSend(revised).transferData, input.transferData);
  assert.deepEqual(paymentCalls(revised), paymentCalls(draft));
  const [fund, notice] = paymentCalls(revised);
  assert.equal(fund.data, input.transferData);
  assert.equal(notice.to, ANNOUNCER);
  const request = offlinePaymentRequest(revised, {
    type: "eip1559", chainId: 11155111, nonce: 0, to: fund.to, data: fund.data,
    value: fund.value, gas: BigInt(revised.steps[0].gas), maxFeePerGas: BigInt(revised.maxFeePerGas),
    maxPriorityFeePerGas: BigInt(revised.maxPriorityFeePerGas),
  }, 0, "session", "network");
  const { params } = JSON.parse(request.envelope);
  assert.equal(params.recipientPublicKey, revised.recipientPublicKey);
  assert.equal(parseTransaction(params.tx).data, input.transferData);
  assert.equal(parseTransaction(params.payment[1]).data, notice.data.toLowerCase());
  const signed: (Hex | undefined)[] = [];
  await runSend(client, revised, { ...f.effects, sign: async tx => {
    signed.push(tx.data);
    return signer.signTransaction(tx);
  } });
  assert.deepEqual(signed, [fund.data, notice.data]);
  assert.throws(() => assertSend({ ...draft, transferData: "  0xcafe " as Hex }), /Invalid saved/);
  assert.throws(() => assertSend({ ...draft, recipientPublicKey: undefined }), /public key/);
  await assert.rejects(prepareSend(client, "acc", signer.address, { ...input, asset: token }), /ETH payment/);
  await assert.rejects(prepareSend(client, "acc", signer.address, { ...input, transferData: "0x1" }), /Invalid ETH/);
  await assert.rejects(prepareSend(f.client, "acc", signer.address, input), /executable code/);
});

test("plain ETH uses 21000 gas only after an empty-code check and successful bounded simulation", async () => {
  const f = fixture();
  const input = { asset: "eth" as const, amount: "75000000000000000", atomic: false, recipient: meta };
  const simulated: bigint[] = [];
  let rejectSimulation = false;
  const client = {
    ...f.api,
    getCode: async ({ address }: { address: Address }) =>
      address === ANNOUNCER || address === REGISTRY ? f.api.getCode({ address }) : undefined,
    call: async ({ gas, value }: { gas: bigint; value: bigint }) => {
      assert.equal(value, BigInt(input.amount));
      simulated.push(gas);
      if (rejectSimulation) throw Error("simulation failed");
      return {};
    },
    estimateGas: async ({ to }: { to: Address }) => to === ANNOUNCER ? 36_098n : 207_391n,
  } as unknown as StealthClient;
  const draft = await prepareSend(client, "acc", signer.address, input);
  assert.deepEqual(draft.steps.map(s => s.gas), ["21000", "43318"]);
  rejectSimulation = true;
  const fallback = await reviseSend(client, draft, false);
  assert.equal(fallback.steps[0].gas, "248870");
  assert.deepEqual(simulated, [21_000n, 21_000n]);

  // An existing expensive review goes straight to the offline request, with
  // the displayed and encoded fees coming from the same saved quote.
  rejectSimulation = false;
  const state = { pendingSends: [fallback], networkId: "test-network" };
  const session = {
    account: { type: "localVault", id: fallback.accountId }, address: signer.address,
    auth: { binding: "session", assertCurrent() {} }, client: () => client,
    current: async () => structuredClone(state),
    update: async (change: (s: typeof state) => void) => change(state),
  } as unknown as StealthSession;
  const request = await sendAction(session, { action: "confirmSend", id: fallback.id }) as
    { maximumFees: string; offlineRequest: { envelope: string } };
  const saved = state.pendingSends[0];
  assert.deepEqual(saved.steps.map(step => step.gas), ["21000", "43318"]);
  assert.equal(saved.maximumFees, request.maximumFees);
  assert.equal(saved.maximumFees, (64_318n * BigInt(saved.maxFeePerGas)).toString());
  assert.equal(saved.stealthAddress, fallback.stealthAddress);
  assert.equal(saved.maxFeePerGas, fallback.maxFeePerGas);
  assert.equal(parseTransaction(JSON.parse(request.offlineRequest.envelope).params.tx).gas, 21_000n);
  assert.equal(saved.status, "review");
  assert.deepEqual(f.payloads, []);
});

test("only a missing step past the finalized nonce can leave the queue, preserving partial history", async () => {
  const f = fixture();
  const draft = await f.prepare();
  const hash = numberToHex(99n, { size: 32 });
  const state = decodeStealthState(undefined);
  draft.status = "pending";
  Object.assign(draft.steps[0], { status: "confirmed", hash: numberToHex(98n, { size: 32 }), nonce: 6 });
  Object.assign(draft.steps[1], { status: "pending", hash, nonce: 7 });
  state.pendingSends.push(draft);
  let count = 7;
  let found = false;
  let receipt = false;
  const session = {
    account: { id: "acc", type: "localVault" }, address: signer.address,
    current: async () => state,
    update: async (change: (s: typeof state) => void) => change(state),
    client: () => ({
      ...f.api,
      getTransactionCount: async ({blockTag}: {blockTag:string}) => {
        assert.equal(blockTag, "finalized");
        return count;
      },
      getTransaction: () => found ? Promise.resolve({hash}) : f.api.getTransaction({hash}),
      getTransactionReceipt: () => receipt ? Promise.resolve({transactionHash:hash}) : f.api.getTransactionReceipt({hash}),
    }),
  } as unknown as StealthSession;
  const archive = (expected = hash) => sendAction(session, { action:"archiveSend", id:draft.id, hash:expected });
  await assert.rejects(archive(draft.steps[0].hash), /changed/);
  await assert.rejects(archive(), /finalized/);
  count = 8;
  found = true;
  await assert.rejects(archive(), /still available/);
  found = false;
  receipt = true;
  await assert.rejects(archive(), /still available/);
  receipt = false;
  assert.equal(state.pendingSends.length, 1);
  await archive();
  assert.equal(state.pendingSends.length, 0);
  assert.deepEqual(decodeStealthState(structuredClone(state)).archivedSends, [draft]);
  await assert.rejects(archive(), /no longer available/);
  assert.equal(f.payloads.length, 0);
});

test("only a finalized mismatched event can be archived without reporting a payment or retrying it", async () => {
  for (const [atomic, index, event] of [
    [false, 1, "transfer"], [false, 2, "announcement"], [true, 0, "transfer"], [true, 0, "announcement"],
  ] as const) {
    const f = fixture();
    f.options.atomic = atomic;
    f.options.interruptOnce = index;
    await assert.rejects(runSend(f.client, await f.prepare(atomic), f.effects), /response lost/);
    const draft = f.saved();
    const hash = draft.steps[index].hash!;
    const receipt = await f.client.getTransactionReceipt({ hash });
    const incomplete = { ...receipt, logs: receipt.logs.filter(log =>
      log.address.toLowerCase() !== (event === "transfer" ? token : ANNOUNCER).toLowerCase(),
    ) };
    const read = f.api.getTransactionReceipt;
    f.api.getTransactionReceipt = async request => request.hash === hash ? incomplete : read(request);
    await assert.rejects(runSend(f.client, draft, f.effects), /Mined/);

    const state = decodeStealthState(undefined);
    state.pendingSends = [draft];
    let observed = receipt;
    let finalized = receipt.blockNumber;
    const session = {
      account: { id: draft.accountId, type: "privateKey" }, address: draft.account,
      current: async () => state,
      update: async (change: (s: typeof state) => void) => change(state),
      client: () => ({
        ...f.api,
        getBlock: async ({ blockTag, blockNumber }: { blockTag?: string; blockNumber?: bigint }) => {
          const number = blockTag === "finalized" ? finalized : blockNumber!;
          return { number, hash: numberToHex(number, { size: 32 }) };
        },
        getTransactionReceipt: async () => observed,
      }),
    } as unknown as StealthSession;
    const archive = (reason = "unverified") => sendAction(session, { action: "archiveSend", id: draft.id, hash, reason });
    await assert.rejects(archive("replaced"), /still available/);
    await assert.rejects(archive(), /matches the payment/);
    observed = { ...incomplete, from: delegate };
    await assert.rejects(archive(), /does not match/);
    observed = { ...incomplete, status: "reverted" };
    await assert.rejects(archive(), /successful/);
    observed = { ...incomplete, blockHash: numberToHex(4, { size: 32 }) };
    await assert.rejects(archive(), /finalized/);
    observed = incomplete;
    finalized--;
    await assert.rejects(archive(), /finalized/);
    assert.equal(state.pendingSends.length, 1);
    finalized += 2n;
    await archive();
    assert.deepEqual(state.pendingSends, []);
    assert.deepEqual(decodeStealthState(structuredClone(state)).archivedSends, [{
      ...draft, unverified: { event, blockNumber: receipt.blockNumber.toString(), blockHash: receipt.blockHash },
    }]);
    assert.equal(state.paymentProofs, undefined);
    assert.equal(f.payloads.length, index + 1);
    state.archivedSends![0].unverified!.blockHash = "0x01";
    assert.throws(() => decodeStealthState(state));
  }
});
