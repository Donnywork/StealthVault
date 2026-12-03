import { Button, HStack, Spinner, Text, VStack, useClipboard } from "@chakra-ui/react";
import { CheckCircleIcon, CheckIcon, CopyIcon, WarningIcon } from "@chakra-ui/icons";
import type { ReactNode } from "react";
import { InlineDisclosure, OutcomeCard } from "@/components/ui";
import { Explorer, RegistryLink } from "./Explorer";

function MetaAddress({ value, registered }: { value: string; registered: boolean }) {
  const { onCopy, hasCopied } = useClipboard(value);
  return (
    <Button
      variant="ghost"
      h="auto"
      minW={0}
      w="full"
      py={2.5}
      px={3}
      gap={3}
      bg="surface.sunken"
      color="fg.primary"
      textAlign="start"
      whiteSpace="normal"
      aria-label={registered ? "Copy registered meta-address" : "Copy meta-address"}
      onClick={onCopy}
    >
      <Text as="span" flex={1} minW={0} fontFamily="mono" fontSize="xs" fontWeight="normal" overflowWrap="anywhere">
        {value}
      </Text>
      {hasCopied ? <CheckIcon aria-hidden color="accent.highlight" /> : <CopyIcon aria-hidden color="fg.secondary" />}
    </Button>
  );
}

interface RegistrationCardProps {
  title: string;
  message?: string;
  progress?: "busy" | "success" | "warning" | "error";
  metaAddress?: string;
  hash?: string;
  recovery?: ReactNode;
  children?: ReactNode;
}

export function RegistrationCard({ title, message, progress, metaAddress, hash, recovery, children }: RegistrationCardProps) {
  return (
    <OutcomeCard
      label="Stealth registration"
      outcome={
        <HStack as="span" role="status" spacing={2}>
          {progress === "busy" && <Spinner aria-hidden boxSize={5} thickness="2px" color="status.info.emphasis" />}
          {progress === "success" && <CheckCircleIcon aria-hidden boxSize={5} color="status.success.emphasis" />}
          {(progress === "warning" || progress === "error") && (
            <WarningIcon aria-hidden boxSize={5} color={`status.${progress}.emphasis`} />
          )}
          <Text as="span">{title}</Text>
        </HStack>
      }
      context={
        <VStack align="stretch" spacing={3}>
          {message && <Text>{message}</Text>}
          {metaAddress && <MetaAddress value={metaAddress} registered={progress === "success"} />}
          {children}
          {hash && <Explorer path={`/tx/${hash}`}>View transaction</Explorer>}
          <InlineDisclosure label="Details">
            <VStack align="stretch" spacing={3} px={2}>
              <RegistryLink />
              {recovery && <InlineDisclosure label="Recover transaction">{recovery}</InlineDisclosure>}
            </VStack>
          </InlineDisclosure>
        </VStack>
      }
    />
  );
}
