import { Button, Text, VStack } from "@chakra-ui/react";
import { useState } from "react";
import type { Wallet } from "./useStealthWallet";
import type { CheckedReceipt } from "./receiptStatus";

export function ArchiveVault({ hash, wallet, onArchived }: {
  hash: string;
  wallet: Wallet;
  onArchived(receipt: CheckedReceipt): void;
}) {
  const [selected, select] = useState<string>();
  if (selected !== hash) return (
    <Button variant="link" isDisabled={wallet.busy} onClick={() => select(hash)}>
      Was this transaction replaced?
    </Button>
  );
  return (
    <VStack align="stretch">
      <Text fontSize="sm">
        Verify that a finalized transaction used this nonce and the original hash is missing.
        The outcome stays unknown in Activity. Check the address before trying again.
      </Text>
      <Button variant="secondary" isDisabled={wallet.busy} onClick={() => void wallet.run(async () => {
        onArchived(await wallet.call<CheckedReceipt>("archiveVault", { hash }));
      })}>Verify nonce and archive</Button>
      <Button variant="ghost" isDisabled={wallet.busy} onClick={() => select(undefined)}>Keep checking</Button>
    </VStack>
  );
}
