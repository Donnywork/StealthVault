import { getAccountById, getAccounts } from "../accounts/repository";
import { WALLET_SECRET_OPERATION_LOCK_KEY, withStorageLock } from "../storage/lock";
import { readStealthState } from "./repository";
import type { StealthSession } from "./session";

// The account router checks this before disconnecting sites and again under
// the same operation lock used for journaling a signed payment.
export async function assertStealthRemovalSafe(accountId: string) {
  const accounts = await getAccounts();
  const account = accounts.find(a => a.id === accountId);
  if (!account || !["localVault", "privateKey", "seedPhrase"].includes(account.type)) return;
  if (accounts.some(a => a.type === "localVault" && a.stealthParentId === accountId))
    throw Error("Remove the linked stealth addresses before removing their owning account.");
  const state = await readStealthState();
  if (state.pendingSends.some(send => send.accountId === accountId && send.status === "pending"))
    throw Error("Resolve the pending private payment in Send before removing this account.");
  if (state.vaultDrafts.some(draft => draft.accountId === accountId && draft.uncertainHash))
    throw Error("Resolve the pending StealthVault request in Activity before removing this account.");
}

// Earlier builds allowed removal while a payment was pending. The user must
// explicitly reconnect it to the re-added sender before any further action.
export function recoverSend(session: StealthSession, id: unknown, hash: unknown) {
  return withStorageLock(WALLET_SECRET_OPERATION_LOCK_KEY, async () => {
    const { account, address } = session;
    const state = await session.current();
    const draft = state.pendingSends.find(send => send.id === id);
    if (!draft || draft.status !== "pending" || draft.account !== address ||
        draft.accountId === account.id || !hash || draft.steps.filter(step => step.hash).at(-1)?.hash !== hash)
      throw Error("The saved payment changed. Reopen Send.");
    if (await getAccountById(draft.accountId))
      throw Error("Open the original account to recover this payment.");
    await session.update(next => {
      const row = next.pendingSends.find(send => send.id === id);
      if (!row || JSON.stringify(row) !== JSON.stringify(draft))
        throw Error("The saved payment changed. Reopen Send.");
      row.accountId = account.id;
    });
    return { id: draft.id };
  });
}
