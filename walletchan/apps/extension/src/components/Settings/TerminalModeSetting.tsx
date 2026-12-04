import { Badge, Icon, Spacer, Switch, Text, VStack } from "@chakra-ui/react";
import { useState } from "react";
import { ListItem, ListItemContent, ListItemDescription, ListItemTitle, ListSurface } from "@/components/ui";
import { saveTerminalMode, useTerminalMode } from "../Stealth/terminalMode";
import { SettingsRow } from "./SettingsRow";
import { SettingsScreenFrame } from "./SettingsScreenFrame";
import type { LeafEntry } from "./settingsRegistry";

export const terminalModeEntry = {
  id: "terminalMode",
  title: "StealthVault terminal mode",
  subtitle: "Copy and paste requests between the wallet and terminal",
  keywords: ["terminal", "manual", "cli", "tui", "signing", "stealthvault"],
  group: "security",
} satisfies LeafEntry;

export function TerminalModeSettingsRow({ onOpen }: { onOpen: () => void }) {
  const enabled = useTerminalMode();
  return (
    <SettingsRow
      title={terminalModeEntry.title}
      subtitle={terminalModeEntry.subtitle}
      icon={
        <Icon boxSize={5} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.7} aria-hidden>
          <rect x="3" y="4.5" width="18" height="15" rx="2.5" />
          <path d="m7 9 3 3-3 3m6 0h4" strokeLinecap="round" strokeLinejoin="round" />
        </Icon>
      }
      iconBg="surface.sunken"
      iconColor="fg.secondary"
      badge={<Badge>{enabled ? "ON" : "OFF"}</Badge>}
      showChevron
      onClick={onOpen}
    />
  );
}

export function TerminalModeSetting({ onBack }: { onBack: () => void }) {
  const enabled = useTerminalMode();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  async function toggle(next: boolean) {
    setSaving(true);
    setError("");
    try {
      await saveTerminalMode(next);
    } catch {
      setError("Couldn’t save this setting. Try again.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <SettingsScreenFrame title={terminalModeEntry.title} onBack={onBack} backLabel="Back to Security">
      <VStack align="stretch" spacing={4}>
        <ListSurface aria-label="Terminal preference">
          <ListItem>
            <ListItemContent>
              <ListItemTitle><label htmlFor="terminal-mode">Show terminal controls</label></ListItemTitle>
              <ListItemDescription id="terminal-mode-hint">
                Adds “Use the terminal (CLI/TUI)” to StealthVault requests so you can copy the request and paste the response.
              </ListItemDescription>
            </ListItemContent>
            <Spacer />
            <Switch
              id="terminal-mode"
              aria-describedby="terminal-mode-hint"
              isChecked={enabled}
              isDisabled={saving}
              onChange={event => void toggle(event.target.checked)}
            />
          </ListItem>
        </ListSurface>
        {error && <Text role="alert" fontSize="sm" color="status.error.emphasis">{error}</Text>}
      </VStack>
    </SettingsScreenFrame>
  );
}
