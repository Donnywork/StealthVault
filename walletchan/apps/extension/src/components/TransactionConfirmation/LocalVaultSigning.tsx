/**
 * Copy-paste signing for StealthVault accounts on the single-transaction
 * confirmation screen: desktop review with an optional terminal handoff.
 * State lives in `useLocalVaultSigning`.
 */
import { useEffect, useRef, type ReactNode } from "react";
import { Box, Button, Heading, HStack, Text, Textarea, VStack } from "@chakra-ui/react";
import { ViewOnlySigningNotice } from "@/components/shared/ViewOnlySigningNotice";
import { shouldConfirmSimulationFailure } from "@/components/RequestConfirmation/simulationFailure";
import { useTheme } from "@/theme";
import { useTerminalMode } from "../Stealth/terminalMode";
import { DesktopVaultAction } from "@/components/Stealth/DesktopVaultAction";
import { ConfirmActionButton } from "./ConfirmationActions";
import { CopyButton } from "./CopyButton";
import type { LocalVaultSigning } from "./useLocalVaultSigning";

const stepHeadingProps = {
  as: "h2",
  fontFamily: "body",
  fontSize: "sm",
  fontWeight: "semibold",
  lineHeight: "short",
} as const;

/** `children` carries the shared review notices (e.g. asset preview unavailable). */
export function LocalVaultActionNotice({ signing, children }: { signing: LocalVaultSigning; children?: ReactNode }) {
  const terminalMode = useTerminalMode();
  const { tokens } = useTheme();
  const requestHeading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (signing.envelope) {
      requestHeading.current?.focus({ preventScroll: true });
      requestHeading.current?.scrollIntoView({ block: "start" });
    }
  }, [signing.envelope]);
  if (signing.unsupportedReason) {
    return <ViewOnlySigningNotice message={signing.unsupportedReason} />;
  }
  const envelope = signing.envelope;
  const fieldProps = {
    fontFamily: "body",
    fontSize: "sm",
    resize: "vertical" as const,
    bg: "surface.sunken",
    color: "fg.primary",
    border: tokens.borders.thin,
    borderColor: "border.default",
    borderRadius: tokens.radii.input,
    _placeholder: { color: "fg.muted" },
  };
  return (
    <VStack as="section" aria-label="StealthVault signing" align="stretch" spacing={3}
      bg="surface.raised" border={tokens.borders.thin} borderColor="border.default"
      borderRadius={tokens.radii.modal} p={4}>
      {children}
      {!envelope ? (
        <Text fontSize="sm" color="fg.secondary">
          Choose Confirm to prepare this transaction for review in StealthVault.
        </Text>
      ) : (
        <>
          <HStack justify="space-between">
            <Heading {...stepHeadingProps} ref={requestHeading} tabIndex={-1}>
              {signing.response.trim() ? "Response ready to verify" : "Approve in StealthVault"}
            </Heading>
            <Button size="sm" variant="ghost" onClick={signing.edit} isDisabled={signing.busy !== null}>Edit transaction</Button>
          </HStack>
          {!signing.response.trim() && <DesktopVaultAction key={envelope} label="Review in desktop vault"
            disabled={signing.busy !== null} request={(client) => client.exchange(envelope)} onResult={signing.setResponse} />}
          {terminalMode && <Box as="details" key={envelope}>
            <Box as="summary" cursor="pointer" fontSize="sm">Use the terminal (CLI/TUI)</Box>
            <VStack align="stretch" spacing={2} mt={3}>
              <HStack justify="space-between" flexWrap="wrap" rowGap={1}>
                <Heading {...stepHeadingProps}>Request for StealthVault</Heading>
                <CopyButton label="Copy StealthVault request" value={envelope} />
              </HStack>
              <Textarea {...fieldProps} value={envelope} isReadOnly rows={3}
                aria-label="StealthVault request" onFocus={(event) => event.target.select()} />
              <Heading {...stepHeadingProps}>Signed response</Heading>
              <Textarea {...fieldProps} value={signing.response} rows={4}
                placeholder="Paste the response from StealthVault" aria-label="StealthVault signed response"
                isDisabled={signing.busy !== null}
                onChange={(event) => signing.setResponse(event.target.value)} />
            </VStack>
          </Box>}
        </>
      )}
      {signing.error && (
        <Text role="alert" fontSize="xs" color="status.error.emphasis">{signing.error}</Text>
      )}
    </VStack>
  );
}

export function LocalVaultConfirmAction({
  signing,
  disabledReason,
  reviewLoading,
  simulationReverted,
}: {
  signing: LocalVaultSigning;
  disabledReason: string | null;
  reviewLoading: boolean;
  simulationReverted: boolean;
}) {
  if (!signing.envelope) {
    return (
      <ConfirmActionButton
        state={signing.busy === "preparing" ? "submitting" : "ready"}
        confirmDisabledReason={signing.unsupportedReason ?? disabledReason}
        simulationFailed={shouldConfirmSimulationFailure({ simulationReverted })}
        isReviewLoading={reviewLoading}
        label="Confirm"
        onConfirm={() => void signing.prepare()}
      />
    );
  }
  return (
    <Button
      variant="secondary"
      w="full"
      onClick={() => void signing.submit()}
      isLoading={signing.busy === "submitting"}
      loadingText="Sending"
      isDisabled={!signing.response.trim()}
    >
      Send signed transaction
    </Button>
  );
}
