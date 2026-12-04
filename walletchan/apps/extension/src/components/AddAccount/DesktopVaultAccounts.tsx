import { FormControl, FormLabel, Select, Text } from "@chakra-ui/react";
import { useState } from "react";
import { DesktopVaultAction } from "@/components/Stealth/DesktopVaultAction";

export function DesktopVaultAccounts({ address, onSelect }: { address: string; onSelect(address: string): void }) {
  const [accounts, setAccounts] = useState<string[]>();
  return <>
    <DesktopVaultAction label="Get addresses from desktop vault" request={(client) => client.accounts()} onResult={setAccounts} />
    {accounts && (accounts.length ? <FormControl>
      <FormLabel>Shared vault addresses</FormLabel>
      <Select value={accounts.includes(address) ? address : ""} onChange={(event) => onSelect(event.target.value)}>
        <option value="">Choose an address</option>
        {accounts.map((account) => <option key={account} value={account}>{account}</option>)}
      </Select>
    </FormControl> : <Text role="status" fontSize="sm">This vault has no ordinary accounts.</Text>)}
  </>;
}
