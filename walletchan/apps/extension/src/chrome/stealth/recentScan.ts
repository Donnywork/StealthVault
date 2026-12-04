import { ANNOUNCER_START_BLOCK } from "./deployment";
import type { StealthClient } from "./rpc";
import { hashPattern, RECENT_RANGE_SIZE, validInt, type ScanCursor } from "./scanState";

const WEEK_SECONDS = 7n * 24n * 60n * 60n;

// Resolve the cutoff by chain time. Missed slots make a fixed block count inaccurate.
export async function recentScanStart(client: StealthClient, checkpoint: number | null) {
  const latest = await client.getBlock({ blockTag: "latest" });
  const finalized = await client.getBlock({ blockTag: "finalized" });
  const latestBlock = Number(latest.number);
  const endBlock = Number(finalized.number);
  if (
    latest.number == null || finalized.number == null || !validInt(latestBlock) ||
    !validInt(endBlock) || !finalized.hash || !hashPattern.test(finalized.hash) ||
    typeof latest.timestamp !== "bigint" || latestBlock < endBlock
  ) {
    throw new Error("The Sepolia endpoint returned inconsistent block headers. Try scanning again.");
  }
  let low = Math.max(ANNOUNCER_START_BLOCK, (checkpoint ?? 0) + 1);
  if (low > endBlock) return { done: true as const, throughBlock: endBlock, fromBlock: low };
  const cutoff = latest.timestamp - WEEK_SECONDS;
  const timestampAt = async (n: number) => {
    const b = await client.getBlock({ blockNumber: BigInt(n) });
    if (b.number !== BigInt(n) || typeof b.timestamp !== "bigint")
      throw new Error("Missing Sepolia block timestamp. Try scanning again.");
    return b.timestamp;
  };
  // Start near the cutoff so ordinary scans need no header from the deployment era.
  let high = latestBlock;
  let probe = Math.max(low, high - Number(WEEK_SECONDS / 12n));
  while (low < high) {
    const time = await timestampAt(probe);
    if (time === cutoff || (probe === low && time > cutoff)) {
      low = probe;
      break;
    }
    if (time < cutoff) low = probe + 1;
    else high = probe;
    probe = low + Math.floor((high - low) / 2);
  }
  if (low > endBlock) return { done: true as const, throughBlock: endBlock, fromBlock: low };
  const cursor: ScanCursor = {
    nextBlock: latestBlock, afterLogIndex: -1, endBlock, endHash: finalized.hash,
    recent: { days: 7, latestBlock, floorBlock: low, rangeSize: RECENT_RANGE_SIZE },
  };
  return cursor;
}
