import { withStorageLock } from "../storage/lock";
import { readStealthState, type StealthState } from "./repository";
import { openStealthSession } from "./session";
import { vaultAction } from "./vaultActions";

const ALARM = "stealth-registration-finality";

function pendingRegistrations(state: StealthState) {
  if (!state.enabled) return [];
  return state.vaultDrafts.filter(
    (draft) => draft.request.intent.kind === "register" && draft.uncertainHash,
  );
}

export async function settleStealthRegistrations(
  state: StealthState,
  openSession = openStealthSession,
) {
  for (const draft of pendingRegistrations(state)) {
    try {
      const session = await openSession(draft.accountId);
      const current = pendingRegistrations(session.state).find(
        (candidate) => candidate.request.id === draft.request.id,
      );
      if (current?.uncertainHash !== draft.uncertainHash) continue;
      await vaultAction(session, { action: "checkReceipt", hash: draft.uncertainHash });
    } catch {
      // A locked session or unavailable endpoint leaves the journal intact for the next wake.
    }
  }
}

export function registerStealthRegistrationTracking() {
  const syncAlarm = () => withStorageLock(ALARM, async () => {
    const pending = pendingRegistrations(await readStealthState());
    const alarm = await chrome.alarms.get(ALARM);
    if (pending.length && !alarm) {
      await chrome.alarms.create(ALARM, { periodInMinutes: 1 });
    } else if (!pending.length && alarm) {
      await chrome.alarms.clear(ALARM);
    }
  });
  const sync = () => void syncAlarm().catch(() => {});
  let checking = false;
  chrome.alarms.onAlarm.addListener((alarm) => {
    if (alarm.name !== ALARM || checking) return;
    checking = true;
    void readStealthState()
      .then((state) => settleStealthRegistrations(state))
      .catch(() => {})
      .finally(() => { checking = false; });
  });
  chrome.storage.onChanged.addListener((changes, area) => {
    if (area === "local" && changes.stealthV1) sync();
  });
  sync();
}
