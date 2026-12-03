import { Button } from "@chakra-ui/react";
import type { Account } from "@/chrome/types";
import type { TransferAccountType } from "@/components/Transfer/types";
import { RegistryOffer } from "./RegistryOffer";

// Shown under the recipient when it is not a plain address for this chain.
export function StealthRecipientOptions({
  account,
  accountType,
  recipient,
  chainId,
  open,
}: {
  account: Account;
  accountType: TransferAccountType;
  recipient: string;
  chainId: number;
  open(recipient: string): void;
}) {
  return (
    <>
      <RegistryOffer accountId={account.id} recipient={recipient} chainId={chainId} open={open} />
      <Button alignSelf="flex-start" mt={2} size="sm" variant="link" onClick={() => open(recipient)}>
        {accountType === "localVault" ? "Send stealth payment" : "Stealth payments on Sepolia"}
      </Button>
    </>
  );
}
