import { Button, Heading, VStack } from "@chakra-ui/react";
import { LocalVaultAccountSection } from "@/components/AddAccount/LocalVaultAccountSection";
import { isValidLocalVaultAddress } from "@/components/AddAccount/localVaultAccount";
import { OnboardingCanvas, OnboardingHeader } from "./OnboardingShell";

export function DesktopSetupStep({ address, onAddressChange, onBack, onContinue }: {
  address: string;
  onAddressChange: (address: string) => void;
  onBack: () => void;
  onContinue: () => void;
}) {
  return (
    <OnboardingCanvas currentStep={1} header={<OnboardingHeader onBack={onBack} step={1} />}>
      <VStack align="stretch" spacing={5}>
        <Heading as="h1" size="lg">Connect StealthVault desktop</Heading>
        <LocalVaultAccountSection address={address} onAddressChange={onAddressChange} />
        <Button variant="brand" isDisabled={!isValidLocalVaultAddress(address)} onClick={onContinue}>Continue</Button>
      </VStack>
    </OnboardingCanvas>
  );
}
