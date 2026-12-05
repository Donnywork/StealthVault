import type { StealthState } from "./repository";
import { stealthReadFailure } from "./rpc";
import type { StealthSession } from "./session";

// On endpoints that accept only a few blocks, a seven-day scan needs thousands
// of log reads. Share the schedule across tabs and accounts in this worker.
let nextLogAt = 0;
export async function paceNarrowLogRead() {
  const now = performance.now();
  const slot = Math.max(now, nextLogAt);
  nextLogAt = slot + 400;
  if (slot > now) await new Promise(resolve => setTimeout(resolve, slot - now));
}

export class ScanCooldownError extends Error {
  constructor(readonly until: number, reason = "The provider is limiting scans.") {
    super(reason + " Your progress is saved. Next scan after " + new Date(until).toLocaleTimeString() + ".");
  }
}

export function checkScanCooldown(state: StealthState) {
  const until = state.scanCooldown?.until ?? 0;
  if (until > Date.now()) {
    throw new ScanCooldownError(until);
  }
}

export async function withScanCooldown<T>(s: StealthSession, read: () => Promise<T>): Promise<T> {
  const state = await s.current();
  checkScanCooldown(state);
  try {
    const result = await read();
    if (state.scanCooldown) await s.update(next => {
      if (next.scanCooldown?.until === state.scanCooldown?.until) delete next.scanCooldown;
    });
    return result;
  } catch (error) {
    const failure = stealthReadFailure(error);
    if (!failure?.limited) throw error;
    const until = await s.update(next => {
      const now = Date.now();
      const previous = next.scanCooldown;
      if (previous && previous.until > now) return previous.until;
      const retries = Math.min((previous?.retries ?? 0) + 1, 5);
      const delay = Math.max(60_000 * 2 ** (retries - 1), failure.retryAfterMs ?? 0);
      next.scanCooldown = { retries, until: now + delay };
      return next.scanCooldown.until;
    });
    throw new ScanCooldownError(until, failure.message);
  }
}
