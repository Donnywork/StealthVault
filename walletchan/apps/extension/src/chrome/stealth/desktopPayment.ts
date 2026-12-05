import type { Hex } from "viem";
import { parseLocalVaultResponse, verifyLocalVaultSignedTransaction } from "../localVault/envelope";
import type { NativeVaultClient } from "../localVault/nativeClient";

type Step = { index: number; envelope: string };
interface Payment {
  id: string;
  status: string;
  steps: { status: string }[];
  offlineRequest?: Step;
}
type Action = (action: string, fields: Record<string, unknown>) => Promise<Payment>;

// The worker alone constructs these envelopes. Keep the returned signatures
// in memory and recheck every byte against each live step before publication.
export async function reviewDesktopPayment(id: string, call: Action, client: NativeVaultClient) {
  const draft = await call("confirmSend", { id });
  const first = draft.offlineRequest;
  if (draft.id !== id || !first || first.index !== 0) throw Error("The payment changed. Open the saved payment to continue.");
  const request = JSON.parse(first.envelope);
  const plan: Hex[] = request.params.payment;
  if (!Array.isArray(plan) || ![2, 3].includes(plan.length) || plan[0] !== request.params.tx)
    throw Error("Could not prepare a complete payment.");
  const reply = JSON.parse(await client.exchange(JSON.stringify({ ...request, method: "signPrivatePayment" })));
  const transactions = reply.result?.transactions;
  if (reply.id !== request.id || !Array.isArray(transactions) || transactions.length !== plan.length)
    throw Error("StealthVault returned an incomplete payment. Nothing was submitted.");
  for (const [index, result] of transactions.entries()) {
    const signed = parseLocalVaultResponse(JSON.stringify({ v: 1, id: request.id, result }));
    if (signed.kind !== "result") throw Error("Missing payment signature.");
    await verifyLocalVaultSignedTransaction({ ...signed, from: request.params.from, unsignedTx: plan[index] });
  }
  return { draft, plan, transactions, from: request.params.from as string };
}

export async function publishDesktopPayment(
  approved: Awaited<ReturnType<typeof reviewDesktopPayment>>, call: Action,
  signal: AbortSignal, wait: () => Promise<void> = () => new Promise(resolve => setTimeout(resolve, 12000)),
) {
  const { draft, plan, transactions, from } = approved;
  let state = draft;
  let next = 0;
  const expires = Date.now() + 5 * 60_000;
  while (state.status !== "confirmed") {
    signal.throwIfAborted();
    if (state.id !== draft.id || Date.now() > expires) throw Error("Open the saved payment to check its progress.");
    if (state.steps.some(step => step.status === "reverted")) throw Error("A payment step failed. Review its receipt before retrying.");
    const step = state.offlineRequest;
    if (step) {
      const current = JSON.parse(step.envelope);
      if (step.index !== next || next >= plan.length || current.params.from !== from ||
          current.params.tx !== plan[next] || JSON.stringify(current.params.payment) !== JSON.stringify(plan))
        throw Error("Payment details changed. Review the remaining payment again in StealthVault.");
      const response = JSON.stringify({ v: 1, id: current.id, result: transactions[next] });
      next++;
      state = await call(state.status === "review" ? "confirmSend" : "resumeSend", { id: draft.id, response });
    } else if (state.steps.some(step => step.status === "pending")) {
      await wait();
      signal.throwIfAborted();
      state = await call("pollSend", { id: draft.id });
    } else {
      throw Error("Open the saved payment to review the remaining steps.");
    }
  }
}
