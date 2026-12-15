import { getCachedVaultKey } from "../sessionCache";
import { withStorageLock } from "../storage/lock";
import { finishScanBatch, prepareScanBatch, refreshMatchBalances } from "./announcements";
import { checkScanCooldown, withScanCooldown } from "./scanPacing";
import { lookupRegistration } from "./registry";
import type { ViewingScanner } from "./repository";
import type { StealthSession } from "./session";
import { findViewedPayments, openViewingKey } from "./viewingKey";

export async function scanWithViewingKey(s: StealthSession, restart = false) {
  return withStorageLock("operation:stealth-view-scan:" + s.account.id, () => withScanCooldown(s, async () => {
    const state = await s.current();
    const scan = state.viewingScanners?.find(r => r.accountId === s.account.id && r.address === s.address);
    const key = getCachedVaultKey();
    if (!scan || !key || s.account.type !== "localVault" || s.account.stealthParentId)
      throw new Error("Unlock the wallet and enable scanning for this account.");
    if (!state.enabled || scan.paused) throw new Error("Browser scanning is paused.");
    const eligible = (row?: ViewingScanner) => row?.ciphertext === scan.ciphertext && !row.paused && row.iv === scan.iv && getCachedVaultKey() === key;
    let issue: NonNullable<ViewingScanner["issue"]> = "check";
    try {
      const client = s.client(now => {
        checkScanCooldown(now);
        if (!eligible(now.viewingScanners?.find(r => r.accountId === s.account.id))) throw new Error("Browser scanning was turned off.");
      });
      if (await lookupRegistration(client, s.address, "finalized") !== scan.meta) {
        issue = "registration";
        throw new Error("Private receiving registration changed. Turn browser scanning off and set it up again.");
      }
      const batch = await prepareScanBatch(client, null, restart ? null : scan.cursor, restart ? null : scan.checkpoint);
      const done = "done" in batch || !batch.nextCursor;
      let matches: typeof state.matches = [];
      if (!("done" in batch) && batch.rows.length) {
        const secret = await openViewingKey(key, scan);
        let addresses;
        try {
          s.auth.assertCurrent();
          addresses = findViewedPayments(secret, scan.meta, batch.rows);
        } finally { secret.fill(0); }
        const response = JSON.stringify({ v: 1, id: batch.id, result: { matches: addresses.map(stealthAddress => ({ account: s.address, stealthAddress })) } });
        matches = await finishScanBatch(client, batch, response, [s.address], state.matches);
      }
      // Refresh at most one stale address on an idle check. Discovery and its
      // cursor always take priority, including during an initial history scan.
      if ("done" in batch) {
        const cutoff = Date.now() - 5 * 60_000;
        const oldest = state.matches
          .filter(m => m.account === s.address && (m.balanceAt ?? 0) <= cutoff)
          .sort((a, b) => (a.balanceAt ?? 0) - (b.balanceAt ?? 0))[0];
        if (oldest) matches = [await refreshMatchBalances(client, oldest)];
      }
      await s.current();
      await s.update(next => {
        const record = next.viewingScanners?.find(r => r.accountId === s.account.id);
        if (!record || !eligible(record)) throw new Error("Browser scanning was turned off.");
        for (const match of matches) {
          const same = (m: typeof match) => m.account === match.account && m.stealthAddress === match.stealthAddress;
          const idx = next.matches.findIndex(same);
          if (JSON.stringify(next.matches[idx]) !== JSON.stringify(state.matches.find(same))) throw new Error("A payment changed. Scan again.");
          if (idx < 0) next.matches.push(match);
          else next.matches[idx] = match;
        }
        record.cursor = "done" in batch ? null : batch.nextCursor;
        if (done && !("done" in batch)) record.checkpoint = batch.endBlock;
        delete record.issue;
        record.checkedAt = Date.now();
      });
      return done ? { done: true, throughBlock: batch.throughBlock } : { more: true, throughBlock: batch.throughBlock };
    } catch (error) {
      // Never attach an old failure to a replaced grant or network.
      await s.update(next => {
        const row = next.viewingScanners?.find(r => r.accountId === s.account.id);
        if (row && eligible(row) && next.enabled) row.issue = issue;
      }).catch(() => {});
      throw error;
    }
  }));
}
