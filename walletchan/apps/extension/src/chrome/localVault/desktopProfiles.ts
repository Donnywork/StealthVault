import { keccak256, type Hex } from "viem";

// The desktop returns only public receiving addresses for currently shared, enrolled accounts.
export const DESKTOP_PROFILES = "stealthVaultDesktopProfiles";
export type DesktopProfiles = Record<string, string>;

export async function storeDesktopProfiles(profiles: DesktopProfiles) {
  const previous: DesktopProfiles = (await chrome.storage.session.get(DESKTOP_PROFILES))[DESKTOP_PROFILES] ?? {};
  // Session storage can be empty after a browser restart. Compare against
  // the persisted profile before reporting coverage or accepting an old reply.
  if (Object.keys(profiles).length) {
    const { bindDesktopProfiles } = await import("../stealth/repository");
    const ids = Object.entries(profiles).map(([owner, meta]) => [owner, profileId(meta)] as const);
    await bindDesktopProfiles(Object.fromEntries(ids));
  }
  if (Object.keys(previous).length === Object.keys(profiles).length &&
      Object.entries(profiles).every(([account, meta]) => previous[account] === meta)) return;
  if (Object.keys(profiles).length) await chrome.storage.session.set({ [DESKTOP_PROFILES]: profiles });
  else await chrome.storage.session.remove(DESKTOP_PROFILES);
}

export function profileId(meta: string) {
  return keccak256(meta.slice("st:eth:".length) as Hex);
}
