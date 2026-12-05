// The restart marker carries only a trusted return screen. Requests and secrets never enter it.
const restartKey = "stealthVaultRestartScreen";
export const DESKTOP_RESTART_ALARM = "stealthvault-finish-desktop-restart";
type Screen = "onboarding" | "wallet";

export async function restartForDesktop(screen: Screen) {
  await chrome.storage.local.set({ [restartKey]: screen });
  await chrome.alarms.create(DESKTOP_RESTART_ALARM, { delayInMinutes: 0.5 });
  chrome.runtime.reload();
}

export async function reopenAfterDesktopRestart() {
  const screen = (await chrome.storage.local.get(restartKey))[restartKey];
  if (screen === undefined) return;
  await chrome.storage.local.remove(restartKey);
  if (screen !== "onboarding" && screen !== "wallet") return;
  const url = chrome.runtime.getURL(screen === "onboarding" ? "onboarding.html?connect=desktop" : "index.html");
  await chrome.tabs.create({ url });
}
