import { useEffect, useState } from "react";

const key = "stealthVaultTerminalMode";

export function observeTerminalMode(update: (enabled: boolean) => void) {
  const storage = globalThis.chrome?.storage;
  if (!storage?.local) return;
  let current = true;
  let changed = false;
  const listener = (changes: Record<string, chrome.storage.StorageChange>, area: string) => {
    if (area === "local" && key in changes) {
      changed = true;
      update(changes[key].newValue === true);
    }
  };
  storage.onChanged.addListener(listener);
  void storage.local.get(key).then(values => {
    if (current && !changed) update(values[key] === true);
  }).catch(() => {});
  return () => {
    current = false;
    storage.onChanged.removeListener(listener);
  };
}

export function useTerminalMode() {
  const [enabled, setEnabled] = useState(false);
  useEffect(() => observeTerminalMode(setEnabled), []);
  return enabled;
}

export function saveTerminalMode(enabled: boolean) {
  return chrome.storage.local.set({ [key]: enabled });
}
