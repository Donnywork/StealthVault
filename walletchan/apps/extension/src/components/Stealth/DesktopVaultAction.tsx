import { Button, Text, VStack } from "@chakra-ui/react";
import { useEffect, useRef, useState } from "react";
import { getCurrentExtensionViewKind } from "@/app/extensionSurface";
import { connectNativeVault, type NativeVaultClient } from "@/chrome/localVault/nativeClient";

export function DesktopVaultAction<T>({ label, disabled, request, onResult }: {
  label: string;
  disabled?: boolean;
  request(client: NativeVaultClient): Promise<T>;
  onResult(value: T): void;
}) {
  const active = useRef<AbortController | null>(null);
  const [waiting, setWaiting] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => () => active.current?.abort(), []);

  async function run() {
    if (active.current) return;
    const controller = new AbortController();
    const { signal } = controller;
    active.current = controller;
    setWaiting(true);
    setError("");
    let client: NativeVaultClient | undefined;
    try {
      client = await connectNativeVault(signal);
      signal.throwIfAborted();
      signal.addEventListener("abort", () => client?.close(), { once: true });
      const result = await request(client);
      if (!signal.aborted) onResult(result);
    } catch (err) {
      if (!signal.aborted) setError(err instanceof Error ? err.message : "Could not connect to StealthVault.");
    } finally {
      client?.close();
      if (active.current === controller) active.current = null;
      if (!signal.aborted) setWaiting(false);
    }
  }

  if (typeof window === "undefined" || !globalThis.chrome?.runtime?.getManifest?.().optional_permissions?.includes("nativeMessaging"))
    return null;

  // The action popup disappears when the user switches to the terminal.
  if (getCurrentExtensionViewKind() === "action-popup") {
    return <VStack align="stretch" spacing={1}>
      <Button variant="outline" onClick={() => chrome.tabs.create({ url: chrome.runtime.getURL("index.html") })}>
        Open wallet tab for desktop review
      </Button>
      <Text fontSize="xs">Open this request in the wallet tab so it stays open during desktop review.</Text>
    </VStack>;
  }
  return <VStack align="stretch" spacing={1}>
    {waiting ? <>
      <Text role="status" fontSize="sm">In the unlocked StealthVault terminal, enter “requests” to review.</Text>
      <Button variant="outline" onClick={() => {
        active.current?.abort();
        active.current = null;
        setWaiting(false);
      }}>Cancel desktop request</Button>
    </> : <Button variant="outline" isDisabled={disabled} onClick={() => void run()}>{label}</Button>}
    {error && <Text role="alert" color="status.error.emphasis" fontSize="sm">{error}</Text>}
  </VStack>;
}
