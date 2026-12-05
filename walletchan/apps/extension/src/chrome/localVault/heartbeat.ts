import { ACCOUNTS_STORAGE_KEY, getAccountsByType } from "../accounts/repository";
import { DESKTOP_RESTART_ALARM, reopenAfterDesktopRestart } from "./restart";
import { withStorageLock } from "../storage/lock";
import { NATIVE_VAULT_HOST, NativeVaultClient } from "./nativeClient";

import { DESKTOP_PROFILES, storeDesktopProfiles, type DesktopProfiles } from "./desktopProfiles";

const ALARM = "stealthvault-desktop-heartbeat";

// A short-lived readiness check lets the worker suspend between alarms.
// Account lists and reviews continue to use their own user-initiated ports.
export function registerVaultHeartbeat() {
  if (!chrome.runtime.getManifest().optional_permissions?.includes("nativeMessaging")) return;

  const reopen = () => void withStorageLock(DESKTOP_RESTART_ALARM, reopenAfterDesktopRestart).catch(() => {});
  reopen();

  let active: NativeVaultClient | undefined;
  let enrolled = "";
  function ping(addresses: string[]) {
    if (active) return;
    const client = new NativeVaultClient(chrome.runtime.connectNative(NATIVE_VAULT_HOST));
    active = client;
    const end = () => {
      client.close();
      if (active === client) active = undefined;
    };
    let timeout = setTimeout(end, 5000);
    void client.ping().then(() => client.reportWalletAccounts(addresses)).then(async ({ shared, profiles, holdings }) => {
      if (active !== client) return;
      await storeDesktopProfiles(profiles);
      if (!shared.length || active !== client) return;
      clearTimeout(timeout);
      timeout = setTimeout(end, 25000);
      const { reportDesktopBalances } = await import("./desktopBalances");
      await reportDesktopBalances(client, shared, () => active === client, holdings ? profiles : undefined);
    }).catch(() => {
      // Lock, listen-off and a missing host are retried on the next alarm.
    }).finally(() => {
      clearTimeout(timeout);
      end();
    });
  }

  function sync(checkNow = false) {
    void withStorageLock(ALARM, async () => {
      const permitted = await chrome.permissions.contains({ permissions: ["nativeMessaging"] });
      const saved = permitted ? await getAccountsByType("localVault") : [];
      const addresses = saved.filter(account => !("stealthParentId" in account && account.stealthParentId)).map(account => account.address);
      const key = JSON.stringify(addresses);
      if (enrolled !== key) {
        active?.close();
        active = undefined;
        enrolled = key;
        const keep = new Set(addresses.map(address => address.toLowerCase()));
        const stored: DesktopProfiles = (await chrome.storage.session.get(DESKTOP_PROFILES))[DESKTOP_PROFILES] ?? {};
        await storeDesktopProfiles(Object.fromEntries(Object.entries(stored).filter(([address]) => keep.has(address))));
      }
      const enabled = addresses.length > 0;
      const alarm = await chrome.alarms.get(ALARM);
      if (!enabled) {
        active?.close();
        active = undefined;
        if (alarm) {
          await chrome.alarms.clear(ALARM);
          if (permitted) ping([]);
        }
        return;
      }
      if (!alarm) await chrome.alarms.create(ALARM, { periodInMinutes: 0.5 });
      if (checkNow || !alarm) ping(addresses);
    }).catch(() => {
      // Worker teardown or a revoked permission may race the Chrome API calls.
    });
  }

  chrome.alarms.onAlarm.addListener(alarm => {
    if (alarm.name === ALARM) sync(true);
    if (alarm.name === DESKTOP_RESTART_ALARM) reopen();
  });
  chrome.storage.onChanged.addListener((changes, area) => {
    if (area === "local" && ACCOUNTS_STORAGE_KEY in changes) sync(true);
  });
  const permissionChanged = (change: chrome.permissions.Permissions) => {
    if (change.permissions?.includes("nativeMessaging")) sync();
  };
  chrome.permissions.onAdded.addListener(permissionChanged);
  chrome.permissions.onRemoved.addListener(permissionChanged);
  chrome.runtime.onStartup.addListener(() => sync(true));
  sync();
}
