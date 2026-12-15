import type { LeafEntry } from "./settingsRegistry";

export const terminalModeEntry = {
  id: "terminalMode",
  title: "StealthVault terminal mode",
  subtitle: "Copy and paste requests between the wallet and terminal",
  keywords: ["terminal", "manual", "cli", "tui", "signing", "stealthvault"],
  group: "security",
} satisfies LeafEntry;
