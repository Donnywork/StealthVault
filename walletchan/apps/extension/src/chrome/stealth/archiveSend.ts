import { TransactionNotFoundError, TransactionReceiptNotFoundError } from "viem";
import { assertStealthDeployments } from "./deployment";
import type { PreparedSend } from "./send";
import type { StealthSession } from "./session";

// A missing hash alone is ambiguous. Only a finalized nonce can establish
// that the old signature is no longer usable. Never infer payment success.
export async function archiveSend(session: StealthSession, draft: PreparedSend, hash: unknown) {
  const step = draft.steps.find(s => s.status !== "confirmed");
  if (draft.status !== "pending" || step?.status !== "pending" || !step.hash ||
      step.hash !== hash || step.nonce === undefined)
    throw Error("The pending payment changed. Open it again.");
  const rpc = session.client();
  await assertStealthDeployments(rpc);
  const count = await rpc.getTransactionCount({ address: draft.account, blockTag: "finalized" });
  if (!Number.isSafeInteger(count) || count <= step.nonce)
    throw Error("Wait until a finalized transaction has used this nonce.");
  const transaction = await rpc.getTransaction({ hash: step.hash }).catch(error => {
    if (!(error instanceof TransactionNotFoundError)) throw error;
    return null;
  });
  const receipt = await rpc.getTransactionReceipt({ hash: step.hash }).catch(error => {
    if (!(error instanceof TransactionReceiptNotFoundError)) throw error;
    return null;
  });
  if (transaction !== null || receipt !== null)
    throw Error("The original transaction is still available. Resume payment to check its receipt.");
  await session.current();
  await session.update(state => {
    const index = state.pendingSends.findIndex(row => row.id === draft.id);
    if (index < 0 || JSON.stringify(state.pendingSends[index]) !== JSON.stringify(draft))
      throw Error("The pending payment changed. Open it again.");
    (state.archivedSends ??= []).push(state.pendingSends.splice(index, 1)[0]);
  });
  return { id: draft.id };
}
