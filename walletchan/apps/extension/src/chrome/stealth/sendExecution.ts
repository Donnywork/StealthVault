import {
  encodeAbiParameters,
  encodeEventTopics,
  getAddress,
  keccak256,
  TransactionNotFoundError,
  TransactionReceiptNotFoundError,
  type Hex,
  type TransactionReceipt,
  type TransactionSerializableEIP1559,
} from "viem";
import { releaseUnpublishedNonce, reserveNextObservedNonce } from "../forceInclusion/nonceManager";
import { ANNOUNCER, announcerAbi, assertStealthDeployments } from "./deployment";
import type { StealthClient } from "./rpc";
import { checkMinedReceipt } from "./receipt";
import { hasExactTransfer } from "./transferEvent";
import { checkRecipientCode } from "./transferData";
import { activeBatchDelegate, assertSend, coversPayment, paymentCalls, type PreparedSend } from "./send";

type Signer =
  | { sign: (tx: TransactionSerializableEIP1559) => Promise<Hex>; offlineSign?: never }
  | { offlineSign: (tx: TransactionSerializableEIP1559, index: number, payment: PreparedSend) => Promise<Hex | null>; sign?: never };

type Effects = Signer & {
  save: (s: PreparedSend, claim?: {nonce: number; recoveringHash?: Hex}) => Promise<void>;
  assertCurrent: () => Promise<void>;
  /** A receipt poll can advance a mined payment, but only an explicit Resume may repost a missing hash. */
  pollPendingReceipt?: boolean;
};

export function assertPaymentReceipt(s: PreparedSend, index: number, receipt: TransactionReceipt) {
  if (
    receipt.transactionHash.toLowerCase() !== s.steps[index].hash ||
    getAddress(receipt.from) !== s.account ||
    !receipt.to ||
    getAddress(receipt.to) !== paymentCalls(s)[index].to
  )
    throw Error("Receipt does not match the signed payment step");
}

export function missingPaymentEvent(s: PreparedSend, index: number, receipt: TransactionReceipt) {
  if (s.asset !== "eth" && (s.atomic || index === 1) &&
      !hasExactTransfer(receipt, s.asset, s.account, s.stealthAddress, s.amount))
    return "transfer" as const;
  if (s.atomic || index === s.steps.length - 1) {
    const event = encodeEventTopics({
      abi: announcerAbi,
      eventName: "Announcement",
      args: { schemeId: 1n, stealthAddress: s.stealthAddress, caller: s.account },
    });
    const expectedData = encodeAbiParameters(
      [{ type: "bytes" }, { type: "bytes" }],
      [s.ephemeralPublicKey, s.metadata],
    );
    if (
      !receipt.logs.some(
        (log) =>
          !log.removed && log.topics.length === event.length && getAddress(log.address) === ANNOUNCER &&
          log.data.toLowerCase() === expectedData.toLowerCase() &&
          event.every((t, i) => log.topics[i]?.toLowerCase() === t),
      )
    )
      return "announcement" as const;
  }
}

export async function readPaymentReceipt(client: StealthClient, hash: Hex) {
  return client.getTransactionReceipt({ hash }).catch(error => {
    if (!(error instanceof TransactionReceiptNotFoundError)) throw error;
    return null;
  });
}

function confirmStep(send: PreparedSend, index: number, receipt: TransactionReceipt) {
  const missing = missingPaymentEvent(send, index, receipt);
  if (missing) throw Error(missing === "transfer"
    ? "Mined token call did not emit the reviewed Transfer. Check the saved hash before archiving."
    : "Mined call is missing its ERC-5564 announcement. Check the saved hash before archiving.");
  const step = send.steps[index];
  if (step.status === "confirmed" && step.blockNumber === receipt.blockNumber.toString()) return false;
  step.status = "confirmed";
  step.blockNumber = receipt.blockNumber.toString();
  if (index === send.steps.length - 1) send.status = "confirmed";
  return true;
}

// A reorganization can turn an included revert into a successful payment.
// Verify it again even when applying a previously prepared desktop reply.
async function originalSucceeded(
  client: StealthClient, send: PreparedSend, index: number, receipt: TransactionReceipt, save: Effects["save"],
) {
  assertPaymentReceipt(send, index, receipt);
  const result = await checkMinedReceipt(client, receipt, "finalized");
  const step = send.steps[index];
  const attempts = step.attempts!;
  const attempt = attempts.at(-1)!;
  const base = BigInt(send.maximumFees) - BigInt(attempt.fee);
  if (result.status === "confirmed") {
    confirmStep(send, index, receipt);
    // Remove only the superseded failure. Earlier attempts still cost gas.
    send.maximumFees = base.toString();
    attempts.pop();
    if (!attempts.length) delete step.attempts;
    await save(send);
    return true;
  }
  if (result.status !== "reverted")
    throw Error("Wait for the original transaction to finalize before retrying.");
  const fee = receipt.gasUsed * receipt.effectiveGasPrice;
  if (fee.toString() !== attempt.fee) {
    send.maximumFees = (base + fee).toString();
    attempt.fee = fee.toString();
    assertSend(send);
    await save(send);
    throw Error("The finalized fee changed. Review the new total before retrying.");
  }
  return false;
}

/** Journal the signed hash and nonce before dispatch. A recovered missing transaction is
 * re-created with identical bytes. A retry can use a new nonce only after a finalized revert. */
export async function runSend(client: StealthClient, draft: PreparedSend, effects: Effects) {
  const send = structuredClone(draft);
  assertSend(send);
  if (send.status === "confirmed") return send;
  await effects.assertCurrent();
  await assertStealthDeployments(client);
  if (send.status === "review") {
    if (!(await coversPayment(client, send))) throw Error("Insufficient ETH for payment and maximum fees");
    delete send.insufficientBalance;
  }
  const calls = paymentCalls(send);
  send.status = "pending";
  for (const [i, step] of send.steps.entries()) {
    const call = calls[i];
    let receipt: TransactionReceipt | null = null;
    const retry = step.status === "reverted";
    if (step.hash) {
      receipt = await readPaymentReceipt(client, step.hash);
      if (!receipt && (retry || step.status === "confirmed"))
        throw Error("A prior receipt disappeared. Check all steps before archiving this payment.");
      if (!receipt && effects.pollPendingReceipt && step.status === "pending") return send;
      if (retry && receipt) {
        if (await originalSucceeded(client, send, i, receipt, effects.save)) return send;
        receipt = null;
      }
    }
    if (!receipt) {
      let seen = false;
      if (step.status === "pending" && step.hash) {
        seen = await client
          .getTransaction({ hash: step.hash })
          .then((tx) => tx.hash === step.hash)
          .catch((error) => {
            if (!(error instanceof TransactionNotFoundError)) throw error;
            return false;
          });
      }
      if (!seen) {
        if (i === 0 && (send.transferData || (call.label === "Send ETH" && step.gas === "21000")))
          await checkRecipientCode(client, send.stealthAddress);
        if (send.atomic && (await activeBatchDelegate(client, send.account)) !== send.delegate)
          throw Error("EIP-7702 delegation changed. Review the atomic send again");
        const pending = await client.getTransactionCount({
          address: send.account,
          blockTag: "pending",
        });
        if (retry && (!Number.isSafeInteger(pending) || pending <= step.nonce!))
          throw Error("The Sepolia nonce has not advanced past the reverted transaction.");
        const recovering = step.status === "pending";
        if (recovering && pending > step.nonce!)
          throw Error("A transaction consumed the saved nonce. Check its hash before resuming");
        const nonce = recovering
          ? step.nonce!
          : effects.offlineSign ? pending : reserveNextObservedNonce(send.account, 11155111, pending);
        let signed: Hex | null;
        let hash: Hex;
        try {
          const tx: TransactionSerializableEIP1559 = {
            type: "eip1559",
            chainId: 11155111,
            nonce,
            to: call.to,
            value: call.value,
            data: call.data,
            gas: BigInt(step.gas),
            maxFeePerGas: BigInt(send.maxFeePerGas),
            maxPriorityFeePerGas: BigInt(send.maxPriorityFeePerGas),
          };
          signed = effects.offlineSign ? await effects.offlineSign(tx, i, send) : await effects.sign(tx);
          if (signed === null) {
            return send.steps.every(step => step.status === "ready") ? draft : send;
          }
          hash = keccak256(signed);
          if (recovering && hash !== step.hash)
            throw Error("Recovered signature differs from the journaled hash");
          Object.assign(step, { nonce, hash, status: "pending" });
          await effects.save(send, {nonce, recoveringHash: recovering ? hash : undefined});
        } catch (error) {
          if (!recovering && !effects.offlineSign) releaseUnpublishedNonce(send.account, 11155111, nonce);
          throw error;
        }
        await effects.assertCurrent();
        const returned = await client.sendRawTransaction({ serializedTransaction: signed });
        if (returned.toLowerCase() !== hash)
          throw Error(
            "Unexpected transaction hash from the configured RPC; resume using the saved hash",
          );
      }
      try {
        receipt = await client.waitForTransactionReceipt({
          hash: step.hash!,
          confirmations: 1,
          timeout: 60_000,
          checkReplacement: false,
        });
      } catch (error) {
        if (error instanceof Error && error.name === "WaitForTransactionReceiptTimeoutError")
          return send;
        throw error;
      }
    }
    assertPaymentReceipt(send, i, receipt);
    const outcome = await checkMinedReceipt(client, receipt, "included");
    if (outcome.status === "pending") {
      if (step.status === "confirmed") throw Error("A prior receipt changed blocks. Check its hash before continuing.");
      return send;
    }
    if (outcome.status === "reverted") {
      if (step.status === "confirmed")
        throw Error("An earlier step now shows a revert. Check all steps before archiving this payment.");
      const fee = receipt.gasUsed * receipt.effectiveGasPrice;
      step.attempts = [...(step.attempts ?? []), { hash: step.hash!, fee: fee.toString() }];
      send.maximumFees = (BigInt(send.maximumFees) + fee).toString();
      step.status = "reverted";
      await effects.save(send);
      return send;
    }
    if (confirmStep(send, i, receipt)) await effects.save(send);
  }
  return send;
}
