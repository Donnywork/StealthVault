// The desktop returns only public receiving addresses for currently shared, enrolled accounts.
export const DESKTOP_PROFILES = "stealthVaultDesktopProfiles";
export type DesktopProfiles = Record<string, string>;

export async function storeDesktopProfiles(profiles: DesktopProfiles) {
  const previous: DesktopProfiles = (await chrome.storage.session.get(DESKTOP_PROFILES))[DESKTOP_PROFILES] ?? {};
  if (Object.keys(previous).length === Object.keys(profiles).length &&
      Object.entries(profiles).every(([account, meta]) => previous[account] === meta)) return;
  if (Object.keys(profiles).length) await chrome.storage.session.set({ [DESKTOP_PROFILES]: profiles });
  else await chrome.storage.session.remove(DESKTOP_PROFILES);
}
