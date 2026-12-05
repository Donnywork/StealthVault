import { ACCOUNTS_STORAGE_KEY, getAccountsByType } from "../accounts/repository";
import { withStorageLock } from "../storage/lock";
import { readStealthState, updateStealthState } from "./repository";
import { openStealthSession } from "./session";
import { scanWithViewingKey } from "./browserScan";

const ALARM = "stealth-wallet-viewing-scan";
export function registerBrowserScans() {
  const sync = () => withStorageLock(ALARM, async () => {
    const state = await readStealthState();
    const records = state.viewingScanners ?? [];
    if (records.length) {
      const accounts = await getAccountsByType("localVault");
      const active = new Set(accounts.filter(a => !("stealthParentId" in a && a.stealthParentId)).map(a => a.id + "/" + a.address.toLowerCase()));
      const removed = new Set(records.filter(r => !active.has(r.accountId + "/" + r.address.toLowerCase())).map(r => r.ciphertext));
      if (removed.size) await updateStealthState(() => {}, next => {
        next.viewingScanners = next.viewingScanners?.filter(r => !removed.has(r.ciphertext));
      });
    }
    const alarm = await chrome.alarms.get(ALARM);
    if (state.enabled && records.some(r => !r.paused)) {
      if (!alarm) await chrome.alarms.create(ALARM, { periodInMinutes: 1 });
    } else if (alarm) await chrome.alarms.clear(ALARM);
  }).catch(() => {});
  let busy = false;
  chrome.alarms.onAlarm.addListener(async alarm => {
    if (alarm.name !== ALARM || busy) return;
    busy = true;
    try {
      const state = await readStealthState();
      if ((state.scanCooldown?.until ?? 0) > Date.now()) return;
      if (state.enabled) for (const scan of state.viewingScanners ?? []) {
        if (scan.paused) continue;
        try { await scanWithViewingKey(await openStealthSession(scan.accountId)); }
        catch { /* A locked session waits for unlock. Scan failures are recorded on the account. */ }
      }
    } finally { busy = false; }
  });
  chrome.storage.onChanged.addListener((changes, area) => {
    if (area === "local" && (changes.stealthV1 || changes[ACCOUNTS_STORAGE_KEY])) void sync();
  });
  void sync();
}
