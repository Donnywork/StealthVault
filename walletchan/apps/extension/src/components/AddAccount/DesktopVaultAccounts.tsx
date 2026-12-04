import { FormControl, FormLabel, Select, Text } from "@chakra-ui/react";
import { useEffect, useState } from "react";
import { DesktopVaultAction } from "@/components/Stealth/DesktopVaultAction";

import { DesktopVaultError, type NativeVaultClient } from "@/chrome/localVault/nativeClient";
import { getSessionItems, setSessionItems } from "@/chrome/session/storage";

const declinedKey = "desktopAccountSharingDeclined";

export function DesktopVaultAccounts({ address, onSelect }: { address: string; onSelect(address: string): void }) {
  const [accounts, setAccounts] = useState<string[]>();
  const [declined, setDeclined] = useState(false);
  const [loaded, setLoaded] = useState(false);
  useEffect(() => {
    let mounted = true;
    void getSessionItems<boolean>(declinedKey).then(values => {
      if (mounted) setDeclined(values[declinedKey] === true);
    }).catch(() => {}).finally(() => { if (mounted) setLoaded(true); });
    return () => { mounted = false; };
  }, []);

  async function ask(client: NativeVaultClient) {
    try {
      return await client.accounts();
    } catch (err) {
      if (err instanceof DesktopVaultError && err.code === "rejected") return null;
      throw err;
    }
  }
  function received(result: string[] | null) {
    setAccounts(result ?? undefined);
    setDeclined(result === null);
    void setSessionItems({ [declinedKey]: result === null }).catch(() => {});
  }
  return <>
    {declined && <Text role="status">No accounts here yet. Open Browser wallet in StealthVault and tick the accounts you want to share, or ask again here.</Text>}
    <DesktopVaultAction label={declined ? "Ask StealthVault again" : "Get addresses from desktop vault"} disabled={!loaded} request={ask} onResult={received} />
    {accounts && (accounts.length ? <FormControl>
      <FormLabel>Shared vault addresses</FormLabel>
      <Select value={accounts.includes(address) ? address : ""} onChange={(event) => onSelect(event.target.value)}>
        <option value="">Choose an address</option>
        {accounts.map((account) => <option key={account} value={account}>{account}</option>)}
      </Select>
    </FormControl> : <Text role="status" fontSize="sm">No accounts here yet. In StealthVault, open Browser wallet and tick the accounts you want it to see.</Text>)}
  </>;
}
