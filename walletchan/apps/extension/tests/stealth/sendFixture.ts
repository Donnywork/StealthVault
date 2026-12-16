import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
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
import { assertSend, prepareSend, type PreparedSend } from "../../src/chrome/stealth/send";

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
  const options = { atomic: false, revertOnce: -1, interruptOnce: -1, dropBeforePostOnce: false, finalized: undefined as bigint | undefined };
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
      if (blockTag === "finalized") assert.ok(options.finalized, "normal sends settle on inclusion");
      const number = blockTag === "finalized" ? options.finalized! : blockNumber ?? 120n;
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

export { amount, delegate, fixture, meta, signer, token };
