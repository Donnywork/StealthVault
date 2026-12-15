import { assertStealthDeployments } from "./deployment";
import { assertMissingTransaction } from "./missingTransaction";
import { checkMinedReceipt } from "./receipt";
import type { ArchivedSend } from "./repository";
import type { PreparedSend } from "./send";
import { assertPaymentReceipt, missingPaymentEvent } from "./sendExecution";
import type { StealthSession } from "./session";

// Both paths need explicit user confirmation. Neither path treats a mined
// transaction as proof of a payment without its expected events.
export async function archiveSend(
  session: StealthSession, draft: PreparedSend, hash: unknown, reason: unknown = "replaced",
) {
  const index = draft.steps.findIndex(s => s.status !== "confirmed");
  const step = draft.steps[index];
  if (draft.status !== "pending" || step?.status !== "pending" || !step.hash ||
      step.hash !== hash || step.nonce === undefined)
    throw Error("The pending payment changed. Open it again.");
  const rpc = session.client();
  await assertStealthDeployments(rpc);
  let unverified: ArchivedSend["unverified"];
  if (reason === "unverified") {
    const receipt = await rpc.getTransactionReceipt({ hash: step.hash });
    assertPaymentReceipt(draft, index, receipt);
    if ((await checkMinedReceipt(rpc, receipt, "finalized")).status !== "confirmed")
      throw Error("Only a successful transaction in a finalized block can be checked for missing events.");
    const event = missingPaymentEvent(draft, index, receipt);
    if (!event) throw Error("The receipt matches the payment. Resume to continue.");
    unverified = { event, blockNumber: receipt.blockNumber.toString(), blockHash: receipt.blockHash };
  } else if (reason === "replaced") {
    await assertMissingTransaction(rpc, draft.account, step.hash, step.nonce);
  } else {
    throw Error("Choose a reason to archive this payment.");
  }
  await session.current();
  await session.update(state => {
    const row = state.pendingSends.findIndex(send => send.id === draft.id);
    if (row < 0 || JSON.stringify(state.pendingSends[row]) !== JSON.stringify(draft))
      throw Error("The pending payment changed. Open it again.");
    const [saved] = state.pendingSends.splice(row, 1);
    (state.archivedSends ??= []).push(unverified ? { ...saved, unverified } : saved);
  });
  return { id: draft.id };
}
