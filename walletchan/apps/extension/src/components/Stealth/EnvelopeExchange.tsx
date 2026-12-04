import { Box, Button, FormControl, FormLabel, Text, Textarea, useClipboard, VStack } from "@chakra-ui/react";
import { useState } from "react";
import { useTerminalMode } from "./terminalMode";
import { DesktopVaultAction } from "./DesktopVaultAction";

export function EnvelopeExchange({
  envelope,
  instruction,
  submitLabel,
  requestLabel = "Request for StealthVault",
  copyLabel = "Copy request",
  allowDesktop = true,
  busy,
  submit,
}: {
  envelope: string;
  instruction: string;
  submitLabel: string;
  requestLabel?: string;
  copyLabel?: string;
  allowDesktop?: boolean;
  busy: boolean;
  submit(response: string): void;
}) {
  const terminalMode = useTerminalMode();
  const [response, setResponse] = useState("");
  const { hasCopied, onCopy } = useClipboard(envelope);
  if (!allowDesktop && !terminalMode) return (
    <Text fontSize="sm">To recover a signed response, turn on StealthVault terminal mode in Settings → Security.</Text>
  );
  return (
    <VStack align="stretch" spacing={3}>
      {allowDesktop && <DesktopVaultAction key={envelope} label="Review in desktop vault"
        disabled={busy || !!response.trim()} request={(client) => client.exchange(envelope)} onResult={setResponse} />}
      {response.trim() && <Text role="status" fontSize="sm">Response ready to verify.</Text>}
      {terminalMode && <Box as="details">
        <Box as="summary" cursor="pointer" fontSize="sm">{allowDesktop ? "Use the terminal (CLI/TUI)" : "Recover a signed response"}</Box>
        <VStack align="stretch" spacing={3} mt={3}>
          <Text fontSize="sm">{instruction}</Text>
          <FormControl>
            <FormLabel>{requestLabel}</FormLabel>
            <Textarea fontFamily="mono" fontSize="xs" rows={3} isReadOnly value={envelope} />
          </FormControl>
          <Button variant="outline" onClick={onCopy}>
            {hasCopied ? "Copied" : copyLabel}
          </Button>
          <FormControl>
            <FormLabel>Response from StealthVault</FormLabel>
            <Textarea
              fontFamily="mono"
              fontSize="xs"
              rows={3}
              spellCheck={false}
              value={response}
              onChange={(e) => setResponse(e.target.value)}
            />
          </FormControl>
        </VStack>
      </Box>}
      <Button isDisabled={busy || !response.trim()} onClick={() => submit(response.trim())}>
        {submitLabel}
      </Button>
    </VStack>
  );
}
