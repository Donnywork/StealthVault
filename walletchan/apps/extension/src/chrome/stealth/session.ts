import { getAddress, parseTransaction, type Address } from "viem";
import { getAccountById } from "../accountStorage";
import { assertLocalAccountEffectBinding } from "../accounts/localEffectBoundary";
import { captureLocalVaultSession } from "../localVault/authority";
import { pendingViewingPair } from "./viewingPair";
import { paymentProof } from "./paymentProof";
import { publicSend } from "./send";
import { publicScanBatch } from "./scanState";
import { createStealthClient } from "./rpc";
import { desktopScan, readStealthState, updateStealthState, type StealthState } from "./repository";

export async function openStealthSession(accountId: unknown) {
  if (typeof accountId !== "string") throw new Error("Select your wallet account");
  const auth = await captureLocalVaultSession();
  const account = await getAccountById(accountId);
  if (!account) throw new Error("This wallet account no longer exists");
  const state = await readStealthState();
  auth.assertCurrent();
  const address: Address = getAddress(account.address);
  const current = async () => {
    await assertLocalAccountEffectBinding(account);
    const now = await readStealthState();
    if (now.networkId !== state.networkId) throw new Error("Stealth network configuration changed");
    auth.assertCurrent();
    return now;
  };
  return {
    account,
    address,
    state,
    auth,
    current,
    client: (beforeRead?: (now: StealthState) => void) => createStealthClient(state, async () => {
      const now = await current();
      beforeRead?.(now);
      return now;
    }, auth.assertCurrent),
    update: <T>(change: Parameters<typeof updateStealthState<T>>[1]) =>
      updateStealthState(auth.assertCurrent, (now) => {
        if (now.networkId !== state.networkId) throw new Error("Stealth network configuration changed");
        return change(now);
      }),
  };
}

export type StealthSession = Awaited<ReturnType<typeof openStealthSession>>;

export function walletStateView(session: StealthSession) {
  const { state, address, account, auth } = session;
  const desktop = desktopScan(state, address);
  const scan = state.viewingScanners?.find(r => account.type === "localVault" && r.accountId === account.id && r.address === address);
  const sameOwner = (row: { account: string }) => row.account.toLowerCase() === address.toLowerCase();
  const drafts = state.vaultDrafts.filter(
    (d) =>
      d.accountId === account.id &&
      (d.uncertainHash || (d.networkId === state.networkId && d.session === auth.binding)),
  );
  const pendingVaults = drafts.map(({ request, ownDestination, uncertainHash }) => {
    const tx = parseTransaction(request.unsignedTx);
    return {
      id: request.id, from: request.from, kind: request.intent.kind, intent: request.intent,
      maxFeeWei: String((tx.gas ?? 0n) * (tx.maxFeePerGas ?? 0n)),
      envelope: request.envelope, ownDestination, uncertainHash,
    };
  });
  const matches = account.type === "localVault" ? state.matches.filter(sameOwner) : [];
  const sender = account.type === "localVault" || account.type === "privateKey" || account.type === "seedPhrase";
  const disconnected = sender && state.pendingSends.find(send =>
    send.accountId !== account.id && send.account === address && send.status === "pending",
  );
  const proofs = [
    ...(state.paymentProofs ?? []),
    ...state.pendingSends.flatMap((send) => paymentProof(send) ?? []),
  ];
  const receivedProofs = proofs.filter((p) =>
    matches.some(
      (m) =>
        m.stealthAddress.toLowerCase() === p.address.toLowerCase() &&
        [m, ...(m.additionalAnnouncements ?? [])].some(
          (row) => row.transactionHash.toLowerCase() === p.announcement.toLowerCase(),
        ),
    ),
  );
  return {
    receivedProofs,
    pairing: pendingViewingPair(session),
    walletScan: scan ? {
      retryAt: state.scanCooldown?.until,
      meta: scan.meta, checkedAt: scan.checkedAt, paused: scan.paused, issue: scan.issue,
      nextBlock: scan.cursor?.nextBlock, recent: scan.cursor?.recent, checkpoint: scan.checkpoint,
    } : undefined,
    enabled: state.enabled,
    rpcUrl: state.rpcUrl,
    startBlock: desktop.scanMode === "history" ? desktop.startBlock : null,
    checkpoint: desktop.checkpoint,
    pendingScan:
      account.type === "localVault" && desktop.pendingScan ? publicScanBatch(desktop.pendingScan) : null,
    hasMoreScanBlocks: account.type === "localVault" && !!desktop.cursor && (desktop.scanMode === "history" || !!desktop.cursor.recent),
    scanProgress:
      account.type === "localVault" && desktop.cursor && (desktop.scanMode === "history" || desktop.cursor.recent)
        ? { nextBlock: desktop.cursor.nextBlock, endBlock: desktop.cursor.endBlock, recent: desktop.cursor.recent }
        : null,
    matches,
    recoverableSend: disconnected ? publicSend(disconnected) : undefined,
    archivedSends: state.archivedSends?.filter(s => sender && s.account === address)
      .map(s => ({ ...publicSend(s), unverified: s.unverified, outcomes: s.outcomes })),
    pendingSends: state.pendingSends.filter((s) => s.accountId === account.id).map(publicSend),
    withdrawals: state.submissions.filter(sameOwner),
    pendingVaults,
    pendingVault: pendingVaults[0],
  };
}
