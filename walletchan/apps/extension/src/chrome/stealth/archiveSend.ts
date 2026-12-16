import { assertStealthDeployments } from "./deployment";
import { assertMissingTransaction } from "./missingTransaction";
import { checkMinedReceipt } from "./receipt";
import type { ArchivedSend, StepOutcome } from "./repository";
import type { PreparedSend } from "./send";
import { assertPaymentReceipt, missingPaymentEvent, readPaymentReceipt } from "./sendExecution";
import type { StealthSession } from "./session";

// Check every submitted step before releasing the sender. An earlier receipt
// can disappear even when a later transaction is already in flight.
export async function archiveSend(
  session: StealthSession, draft: PreparedSend, hash: unknown, reason: unknown = "replaced",
) {
  const submitted = draft.steps.filter(step => step.hash);
  const last = submitted.at(-1);
  if (draft.status !== "pending" || !last || last.hash !== hash ||
      (reason !== "interrupted" && last.status !== "pending"))
    throw Error("The pending payment changed. Open it again.");
  if (reason !== "replaced" && reason !== "unverified" && reason !== "interrupted")
    throw Error("Choose a reason to archive this payment.");
  const rpc = session.client();
  await assertStealthDeployments(rpc);
  const outcomes: StepOutcome[] = [];
  let unverified: ArchivedSend["unverified"];
  for (const [index, step] of submitted.entries()) {
    if (!step.hash || step.nonce === undefined) throw Error("Missing transaction details.");
    const receipt = step === last && reason === "replaced" ? null : await readPaymentReceipt(rpc, step.hash);
    if (!receipt) {
      if (step === last && reason === "unverified")
        throw Error("Wait for the transaction receipt before checking its events.");
      await assertMissingTransaction(rpc, draft.account, step.hash, step.nonce);
      outcomes.push("unknown");
      continue;
    }
    assertPaymentReceipt(draft, index, receipt);
    const result = await checkMinedReceipt(rpc, receipt, "finalized");
    if (result.status !== "confirmed" && result.status !== "reverted")
      throw Error("Wait for every submitted step to appear in a canonical finalized block before archiving.");
    if (result.status === "reverted") {
      if (step === last && reason === "unverified")
        throw Error("Only a successful transaction can be checked for missing events.");
      outcomes.push("reverted");
      continue;
    }
    const event = missingPaymentEvent(draft, index, receipt);
    if (step === last && reason === "unverified" && !event)
      throw Error("The receipt matches the payment. Resume to continue.");
    if (step === last && event)
      unverified = { event, blockNumber: receipt.blockNumber.toString(), blockHash: receipt.blockHash };
    outcomes.push(event ? "unverified" : "confirmed");
  }
  if (outcomes.every(status => status === "confirmed"))
    throw Error("The submitted steps succeeded. Resume to update this payment.");
  await session.current();
  await session.update(state => {
    const row = state.pendingSends.findIndex(send => send.id === draft.id);
    if (row < 0 || JSON.stringify(state.pendingSends[row]) !== JSON.stringify(draft))
      throw Error("The pending payment changed. Open it again.");
    const [saved] = state.pendingSends.splice(row, 1);
    (state.archivedSends ??= []).push({ ...saved, outcomes, ...(unverified && { unverified }) });
  });
  return { id: draft.id };
}
