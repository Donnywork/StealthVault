import { getAddress, isAddress, type Hex } from "viem";
import { quoteSwap } from "./swap";
import { assertStealthDeployments } from "./deployment";
import { assertMissingTransaction } from "./missingTransaction";
import { scanAction } from "./scanActions";
import { parseMetaAddress } from "./sdk";
import { getAccounts } from "../accountStorage";
import { WALLET_SECRET_OPERATION_LOCK_KEY, withStorageLock } from "../storage/lock";
import { assertNonceAvailable } from "../localVault/nonceReservation";
import { sepolia } from "viem/chains";
import type { StealthSession } from "./session";
import {
  prepareStealthVaultRequest,
  stealthVaultReceipt,
  verifyAndBroadcastStealthVaultRequest,
  type StealthVaultIntent,
} from "./vaultFlow";

async function saveReceipt(
  s: StealthSession,
  hash: Hex,
  observed: Awaited<ReturnType<typeof stealthVaultReceipt>>,
) {
  if (observed.status === "pending") {
    // Keep the recovery draft while waiting for a canonical receipt.
    const state = await s.current();
    const row = state.submissions.find((r) => r.account === s.address && r.hash === hash);
    if (!row) throw new Error("Unknown stealth transaction hash");
    return row.status === "pending" ? { hash, ...observed } : { hash, status: row.status };
  }
  const { receipt, refreshAddress } = await s.update((state) => {
    const row = state.submissions.find((r) => r.account === s.address && r.hash === hash);
    if (!row) throw new Error("Unknown stealth transaction hash");
    // Concurrent terminal reads preserve the first settled outcome.
    if (row.status === "pending") row.status = observed.status;
    if (row.kind === "register" && !row.metaAddress) {
      const draft = state.vaultDrafts.find((d) => d.uncertainHash === hash);
      if (draft?.request.intent.kind === "register") {
        row.metaAddress = `st:eth:${parseMetaAddress(draft.request.intent.metaAddress)}`;
      }
    }
    state.vaultDrafts = state.vaultDrafts.filter((d) => d.uncertainHash !== hash);
    const receipt = { hash, status: row.status };
    return {
      receipt,
      refreshAddress: row.kind !== "register" ? row.from : null,
    };
  });
  if (refreshAddress) {
    try {
      await scanAction(s, { action: "refresh", stealthAddress: refreshAddress });
    } catch {
      return { ...receipt, balanceRefreshFailed: true };
    }
  }
  return receipt;
}

export async function vaultAction(s: StealthSession, msg: Record<string, unknown>) {
  if (s.account.type !== "localVault" || s.account.stealthParentId)
    throw new Error("Select the owning StealthVault account");
  if (msg.action === "cancelVault") {
    await s.update((state) => {
      const draft = state.vaultDrafts.find((d) => d.accountId === s.account.id && d.request.id === msg.id);
      if (!draft) throw new Error("This request has already changed");
      if (draft.uncertainHash)
        throw new Error("Check the pending transaction before discarding its recovery request");
      state.vaultDrafts = state.vaultDrafts.filter((d) => d !== draft);
    });
    return;
  }
  const client = s.client();
  if (msg.action === "archiveVault") {
    return withStorageLock("operation:stealth-vault:" + s.address, async () => {
      const current = await s.current();
      const row = current.submissions.find(r => r.account === s.address && r.hash === msg.hash);
      if (!row || row.status !== "pending") throw Error("The pending transaction changed. Open it again.");
      await assertStealthDeployments(client);
      await assertMissingTransaction(client, row.from, row.hash, row.nonce);
      await s.current();
      return s.update(state => {
        const saved = state.submissions.find(r => r.account === s.address && r.hash === row.hash);
        if (!saved || saved.status !== "pending" || saved.from !== row.from || saved.nonce !== row.nonce)
          throw Error("The pending transaction changed. Check its receipt.");
        // Keep the consumed nonce and original hash in Activity. Never infer delivery.
        saved.status = "unknown";
        state.vaultDrafts = state.vaultDrafts.filter(d => d.uncertainHash !== row.hash);
        return { hash: row.hash, status: saved.status };
      });
    });
  }
  if (msg.action === "checkReceipt") {
    const row = s.state.submissions.find((r) => r.account === s.address && r.hash === msg.hash);
    if (!row) throw new Error("Unknown stealth transaction hash");
    const status = await stealthVaultReceipt(client, row.hash, row.kind, row);
    return saveReceipt(s, row.hash, status);
  }
  if (msg.action === "submitVault") {
    if (typeof msg.response !== "string") throw new Error("Paste the signed response");
    const response = msg.response;
    return withStorageLock("operation:stealth-vault:" + s.address, async () => {
      const current = await s.current();
      const draft = current.vaultDrafts.find(
        (d) =>
          d.accountId === s.account.id &&
          d.request.id === msg.id &&
          (d.uncertainHash || (d.session === s.auth.binding && d.networkId === current.networkId)),
      );
      if (!draft) throw new Error("Prepare a fresh request in this master session");
      const hash = await verifyAndBroadcastStealthVaultRequest(
        client,
        draft.request,
        response,
        async (hash: Hex) => {
          await withStorageLock(WALLET_SECRET_OPERATION_LOCK_KEY, async () => {
            await assertNonceAvailable(
              sepolia.id,
              draft.request.from,
              draft.request.nonce,
              draft.uncertainHash === hash ? hash : undefined,
            );
            await s.current();
            await s.update((next) => {
              const saved = next.vaultDrafts.find((d) => d.request.id === draft.request.id);
              if (!saved) throw new Error("The prepared request has changed");
              const existing = next.submissions.find(
                (r) => r.from.toLowerCase() === draft.request.from.toLowerCase() && r.nonce === draft.request.nonce,
              );
              if (existing) {
                if (existing.status !== "pending" || saved.uncertainHash !== hash || existing.hash !== hash) {
                  throw new Error("A different transaction already holds this nonce");
                }
                return;
              }
              if (saved.uncertainHash) throw new Error("Missing transaction recovery record");
              saved.uncertainHash = hash;
              const intent = draft.request.intent;
              next.submissions.unshift({
                hash,
                kind: intent.kind,
                ...(intent.kind === "withdraw"
                  ? { transfer: { asset: intent.asset, amount: intent.amount, recipient: intent.recipient } }
                  : {}),
                from: draft.request.from,
                account: s.address,
                nonce: draft.request.nonce,
                status: "pending",
              });
            });
          });
        },
      );
      const { intent, from } = draft.request;
      const status = await stealthVaultReceipt(client, hash, intent.kind,
        intent.kind === "withdraw" ? { from, transfer: intent } : undefined);
      return saveReceipt(s, hash, status);
    });
  }
  let intent: StealthVaultIntent;
  let ownDestination = false;
  if (msg.action === "register") {
    if (typeof msg.metaAddress !== "string") throw new Error("Paste your StealthVault meta-address");
    intent = { kind: "register", account: s.address, metaAddress: msg.metaAddress };
  } else {
    const match = s.state.matches.find(
      (m) =>
        m.account.toLowerCase() === s.address.toLowerCase() &&
        m.stealthAddress.toLowerCase() === String(msg.stealthAddress).toLowerCase(),
    );
    if (!match) throw new Error("Select a matched stealth address belonging to this account");
    if (msg.action === "quoteSwap") return quoteSwap(client, match.stealthAddress, msg.sell, msg.amount);
    if (msg.action === "swap" || msg.action === "approve") {
      if (
        (msg.sell !== "eth" && msg.sell !== "usdc") ||
        typeof msg.amount !== "string" ||
        typeof msg.minimum !== "string" ||
        typeof msg.wrapped !== "string" ||
        !isAddress(msg.wrapped) ||
        typeof msg.deadline !== "number"
      )
        throw new Error("Get a new swap quote");
      const block = await client.getBlock({ blockTag: "latest" });
      if (msg.deadline <= Number(block.timestamp) || msg.deadline > Number(block.timestamp) + 1200)
        throw new Error("Get a fresh swap quote");
      intent = {
        kind: msg.action,
        account: s.address,
        stealthAddress: match.stealthAddress,
        ephemeralPubKey: match.ephemeralPubKey,
        sell: msg.sell,
        amount: msg.amount,
        minimum: msg.minimum,
        wrapped: getAddress(msg.wrapped),
        deadline: msg.deadline,
      };
    } else {
      if (typeof msg.recipient !== "string" || !isAddress(msg.recipient))
        throw new Error("Enter a valid destination address");
      const recipient = getAddress(msg.recipient);

      if (
        typeof msg.amount !== "string" ||
        (msg.asset !== "eth" && (typeof msg.asset !== "string" || !isAddress(msg.asset)))
      )
        throw new Error("Invalid transfer");
      if (!match.balances.some((b) => b.asset.toLowerCase() === String(msg.asset).toLowerCase()))
        throw new Error("Select an asset from this match");
      ownDestination = (await getAccounts()).some((a) => getAddress(a.address) === recipient);
      intent = {
        kind: "withdraw",
        account: s.address,
        recipient,
        stealthAddress: match.stealthAddress,
        ephemeralPubKey: match.ephemeralPubKey,
        amount: msg.amount,
        asset: msg.asset === "eth" ? "eth" : getAddress(msg.asset),
      };
    }
  }
  const request = await prepareStealthVaultRequest(client, intent);
  await withStorageLock(WALLET_SECRET_OPERATION_LOCK_KEY, async () => {
    await assertNonceAvailable(sepolia.id, request.from, request.nonce);
    await s.current();
    await s.update((state) => {
      const sender = request.from.toLowerCase();
      if (state.submissions.some((r) => r.from.toLowerCase() === sender && r.nonce === request.nonce && r.status === "pending")) {
        throw new Error("Check the pending transaction from this address before preparing another request.");
      }
      const sameSender = state.vaultDrafts.filter((d) => d.request.from.toLowerCase() === sender);
      if (sameSender.some((d) => d.uncertainHash)) {
        throw new Error("Resolve the pending signed transaction from this address first.");
      }
      if (sameSender.some((d) => d.session === s.auth.binding && d.networkId === state.networkId)) {
        throw new Error("Open or discard this address’s pending StealthVault request first.");
      }
      // Expired unsigned drafts can be replaced. Signed recovery records survive session changes.
      state.vaultDrafts = state.vaultDrafts.filter((d) =>
        d.uncertainHash || d.accountId !== s.account.id ||
        (d.session === s.auth.binding && d.networkId === state.networkId),
      );
      state.vaultDrafts.push({
        accountId: s.account.id,
        session: s.auth.binding,
        networkId: state.networkId,
        request,
        ownDestination,
      });
    });
  });
  return { id: request.id, envelope: request.envelope, ownDestination };
}
