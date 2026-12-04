import { Button, FormControl, FormLabel, Text, Textarea, useClipboard, VStack } from "@chakra-ui/react";
import { useState } from "react";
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
  const [response, setResponse] = useState("");
  const { hasCopied, onCopy } = useClipboard(envelope);
  return (
    <VStack align="stretch" spacing={3}>
      {allowDesktop && <DesktopVaultAction key={envelope} label="Review in desktop vault"
        disabled={busy || !!response.trim()} request={(client) => client.exchange(envelope)} onResult={setResponse} />}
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
      <Button isDisabled={busy || !response.trim()} onClick={() => submit(response.trim())}>
        {submitLabel}
      </Button>
    </VStack>
  );
}
