import { finishScanBatch, prepareScanBatch, refreshMatchBalances } from "./announcements";
import { ANNOUNCER_START_BLOCK } from "./deployment";
import { desktopScan, editDesktopScan, validBlock } from "./repository";
import { checkScanCooldown } from "./scanPacing";
import { publicScanBatch } from "./scanState";
import type { StealthSession } from "./session";

export async function scanAction(s: StealthSession, msg: Record<string, unknown>) {
  if (s.account.type !== "localVault" || s.account.stealthParentId) throw new Error("Select a StealthVault account to scan");
  const client = s.client(checkScanCooldown);
  const state = desktopScan(s.state, s.address);
  if (msg.action === "rescan") {
    const start = msg.startBlock === undefined ? ANNOUNCER_START_BLOCK : msg.startBlock;
    if (!validBlock(start) || (msg.recent !== undefined && msg.recent !== true) || (msg.recent && msg.startBlock !== undefined)) throw new Error("Invalid Sepolia rescan block");
    await s.update((current) => {
      const next = editDesktopScan(current, s.address);
      if (next.profileId !== state.profileId || next.pendingScan?.id !== state.pendingScan?.id || next.checkpoint !== state.checkpoint ||
          next.scanMode !== state.scanMode || next.startBlock !== state.startBlock || JSON.stringify(next.cursor) !== JSON.stringify(state.cursor))
        throw new Error("Scan progress changed. Reopen the current scan before starting another search.");
      if (msg.recent) {
        delete next.scanMode;
        next.startBlock = null;
      } else {
        next.scanMode = "history";
        next.startBlock = start;
      }
      next.checkpoint = null;
      next.pendingScan = null;
      next.cursor = null;
    });
  }
  if (msg.action === "refresh") {
    const match = s.state.matches.find(
      (m) =>
        m.account.toLowerCase() === s.address.toLowerCase() &&
        m.stealthAddress.toLowerCase() === String(msg.stealthAddress).toLowerCase(),
    );
    if (!match) throw new Error("Unknown stealth address for this account");
    const updated = await refreshMatchBalances(client, match);
    await s.update((next) => {
      const index = next.matches.findIndex(
        (m) => m.stealthAddress === match.stealthAddress && m.account === match.account,
      );
      if (index < 0 || JSON.stringify(next.matches[index]) !== JSON.stringify(match))
        throw new Error("Stealth match changed. Open it again to refresh.");
      next.matches[index] = updated;
    });
    return updated;
  }
  const pending = msg.action === "rescan" ? null : state.pendingScan;
  if (msg.action === "finishScan") {
    if (!pending || pending.id !== msg.id || typeof msg.response !== "string")
      throw new Error("Scan request changed");
    if (pending.owner !== s.address) throw new Error("Scan owner changed. Start a new scan.");
    const matches = await finishScanBatch(client, pending, msg.response, [s.address], s.state.matches);
    await s.update((current) => {
      const next = editDesktopScan(current, s.address);
      if (next.profileId !== state.profileId || next.pendingScan?.id !== pending.id) throw new Error("Scan request changed");
      for (const match of matches) {
        const index = current.matches.findIndex(
          (m) => m.account === match.account && m.stealthAddress === match.stealthAddress,
        );
        const before = s.state.matches.find(
          (m) => m.account === match.account && m.stealthAddress === match.stealthAddress,
        );
        if (index >= 0 && JSON.stringify(current.matches[index]) !== JSON.stringify(before))
          throw new Error("A match was refreshed. Apply this scan response again.");
        if (index < 0) current.matches.push(match);
        else current.matches[index] = match;
      }
      next.cursor = pending.nextCursor;
      if (!pending.nextCursor) {
        next.checkpoint = pending.endBlock;
        delete next.scanMode;
      }
      next.pendingScan = null;
    });
    if (!pending.nextCursor) return { done: true, throughBlock: pending.endBlock };
  } else if (pending) return publicScanBatch(pending);

  const next = desktopScan(await s.current(), s.address);
  const history = next.scanMode === "history";
  const batch = history
    ? await prepareScanBatch(client, next.startBlock ?? ANNOUNCER_START_BLOCK, next.cursor, null, s.address)
    : await prepareScanBatch(client, null, next.cursor?.recent ? next.cursor : null, next.checkpoint, s.address);
  if ("done" in batch) return batch;
  await s.update((current) => {
    const latest = editDesktopScan(current, s.address);
    if (
      latest.profileId !== next.profileId || latest.pendingScan ||
      latest.scanMode !== next.scanMode || latest.startBlock !== next.startBlock ||
      latest.checkpoint !== next.checkpoint ||
      JSON.stringify(latest.cursor) !== JSON.stringify(next.cursor)
    )
      throw new Error("Scan changed. Reopen the current batch.");
    if (!history) latest.startBlock = null;
    if (!batch.rows.length) {
      latest.cursor = batch.nextCursor;
      if (!batch.nextCursor) {
        latest.checkpoint = batch.endBlock;
        delete latest.scanMode;
      }
    } else {
      latest.cursor = batch.startCursor;
      latest.pendingScan = batch;
    }
  });
  if (batch.rows.length) return publicScanBatch(batch);
  return batch.nextCursor
    ? { more: true, throughBlock: batch.throughBlock }
    : { done: true, throughBlock: batch.endBlock, ...(batch.startCursor.recent && { fromBlock: batch.startCursor.recent.floorBlock }) };
}
