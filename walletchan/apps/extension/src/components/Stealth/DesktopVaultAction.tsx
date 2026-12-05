import { Button, Text, useClipboard, VStack } from "@chakra-ui/react";
import { useEffect, useRef, useState } from "react";
import { restartForDesktop } from "@/chrome/localVault/restart";
import { getCurrentExtensionViewKind } from "@/app/extensionSurface";
import { bundledDesktopAccess, supportsDesktopAccess, connectNativeVault, DesktopVaultError, type NativeVaultClient } from "@/chrome/localVault/nativeClient";

export function DesktopReviewPending({ instruction, onCancel }: { instruction?: string; onCancel(): void }) {
  return <VStack align="stretch" spacing={3}>
    <VStack role="status" align="start" spacing={1}>
      <Text fontWeight="semibold">Open the StealthVault desktop app</Text>
      <Text fontSize="sm" color="fg.secondary">{instruction ?? "Review the request there, then return to your browser wallet."}</Text>
    </VStack>
    <Button variant="outline" onClick={onCancel}>Cancel desktop request</Button>
  </VStack>;
}

export function DesktopVaultAction<T>({ label, disabled, request, onResult, onUnsupported, waitingInstruction }: {
  label: string;
  waitingInstruction?: string;
  disabled?: boolean;
  request(client: NativeVaultClient): Promise<T>;
  onResult(value: T): void;
  onUnsupported?(): void;
}) {
  const extensionId = globalThis.chrome?.runtime?.id ?? "";
  const { hasCopied, onCopy } = useClipboard(extensionId);
  const active = useRef<AbortController | null>(null);
  const [waiting, setWaiting] = useState(false);
  const [failure, setFailure] = useState<{ code: string; message: string }>();
  useEffect(() => () => active.current?.abort(), []);

  async function run() {
    if (active.current) return;
    const controller = new AbortController();
    const { signal } = controller;
    active.current = controller;
    setWaiting(true);
    setFailure(undefined);
    let client: NativeVaultClient | undefined;
    try {
      client = await connectNativeVault(signal);
      signal.throwIfAborted();
      signal.addEventListener("abort", () => client?.close(), { once: true });
      const result = await client.review(request);
      if (!signal.aborted) onResult(result);
    } catch (err) {
      if (!signal.aborted) setFailure({ code: err instanceof DesktopVaultError ? err.code : "connection", message: err instanceof Error ? err.message : "Could not connect to StealthVault." });
    } finally {
      client?.close();
      if (active.current === controller) active.current = null;
      if (!signal.aborted) setWaiting(false);
    }
  }

  if (typeof window === "undefined" || !supportsDesktopAccess())
    return null;

  // The action popup disappears when the user switches to the desktop app.
  if (getCurrentExtensionViewKind() === "action-popup") {
    return <VStack align="stretch" spacing={1}>
      <Button variant="outline" onClick={() => chrome.tabs.create({ url: chrome.runtime.getURL("index.html") })}>
        Open wallet tab for desktop review
      </Button>
      <Text fontSize="xs">Open this request in the wallet tab so it stays open during desktop review.</Text>
    </VStack>;
  }
  if (failure) {
    let heading = "Couldn’t complete the desktop request";
    let hint = failure.message;
    if (failure.code === "restart_required") {
      return <VStack align="stretch" spacing={2}>
        <Text role="status">{hint} Open StealthVault Wallet from the Chrome toolbar if it doesn’t reopen. Then request the connection again.</Text>
        <Button onClick={() => void restartForDesktop(window.location.pathname === "/onboarding.html" ? "onboarding" : "wallet").catch(() => setFailure({ code: "connection", message: "Open Chrome’s Extensions page, reload StealthVault Wallet, and reopen the wallet." }))}>Restart wallet</Button>
      </VStack>;
    }
    if (failure.code === "browser_off") {
      heading = "StealthVault’s browser wallet is off";
      hint = "Nothing was sent. Open StealthVault and press Turn on.";
    } else if (onUnsupported && /unsupported native request method/i.test(failure.message)) {
      return <VStack align="stretch" spacing={2}>
        <Text role="status">This version of StealthVault reviews each transaction separately.</Text>
        <Button onClick={onUnsupported}>Continue with separate approvals</Button>
      </VStack>;
    } else if (failure.code === "rejected") {
      heading = "Request declined in StealthVault";
      hint = "You can go back or try again when you’re ready.";
    } else if (failure.code === "invalid" && /unsupported native request method/i.test(failure.message)) {
      heading = "Update StealthVault desktop";
      hint = "This desktop version cannot approve a private payment in one review. Install the matching desktop release, then try again.";
    } else if (failure.code === "refused") {
      heading = "StealthVault stopped this request";
      hint = failure.message.replace(/^refused: /, "");
      const gas = /^unsupported request: gas limit (\d+) is above your maxGas limit of (\d+)/.exec(hint);
      if (gas) hint = `This request needs a limit of ${BigInt(gas[1]).toLocaleString()} gas. Your vault allows ${BigInt(gas[2]).toLocaleString()}. Nothing was signed. Check the expected fee in your wallet. Your saved limit is in StealthVault’s Settings → Fee safety limits.`;
    } else if (failure.code === "setup") {
      heading = "Connect to StealthVault desktop";
      if (bundledDesktopAccess()) hint = "Open and unlock the desktop app from the same release, then try again. If it was paired with another wallet, choose Browser wallet → Set up again → Connect release wallet.";
    } else if (failure.code === "unavailable") {
      heading = "Open StealthVault on this computer";
      hint = "Unlock it and check Browser wallet at the top. Then try again.";
    } else if (failure.code === "timeout") {
      heading = failure.message;
      hint = "If you requested a payment, check History before retrying.";
    }
    return <VStack align="stretch" spacing={1}>
      <Text role="alert" fontWeight="semibold">{heading}</Text>
      {failure.code === "setup" && !bundledDesktopAccess() && <VStack align="start" spacing={1}>
        <Text fontSize="sm" userSelect="all">This wallet’s extension ID: {extensionId}</Text>
        <Button size="sm" variant="outline" onClick={onCopy}>{hasCopied ? "Copied" : "Copy extension ID"}</Button>
      </VStack>}
      {failure.code === "timeout" && <ol style={{ paddingInlineStart: "1.5em" }}>
        <li>Is StealthVault open on this computer?</li>
        <li>Is it unlocked?</li>
        <li>Does the top say “Browser wallet: On”?</li>
        <li>Still stuck? Open Settings → Browser wallet → Set up again.</li>
      </ol>}
      <Text fontSize="sm">{hint}</Text>
      <Button variant="outline" onClick={() => setFailure(undefined)}>{failure.code === "refused" ? "OK" : "Cancel"}</Button>
      {failure.code !== "refused" && <Button isDisabled={disabled} onClick={() => void run()}>Try again</Button>}
    </VStack>;
  }
  if (waiting) return <DesktopReviewPending instruction={waitingInstruction} onCancel={() => {
    active.current?.abort();
    active.current = null;
    setWaiting(false);
  }} />;
  return <Button w="full" variant="outline" isDisabled={disabled} onClick={() => void run()}>{label}</Button>;
}
