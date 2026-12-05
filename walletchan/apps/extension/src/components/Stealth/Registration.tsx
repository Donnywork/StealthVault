import { Button, FormControl, FormLabel, Input, Text } from "@chakra-ui/react";
import { useEffect, useState, type ReactNode } from "react";
import type { VaultRequest } from "./model";
import { CopyValue } from "./CopyValue";
import { WalletScanningChoice } from "./WalletScanning";
import { RegistrationCard } from "./RegistrationCard";
import { useRegistrationReceipt } from "./useRegistrationReceipt";
import type { Wallet, WalletState } from "./useStealthWallet";

import { DESKTOP_PROFILES, type DesktopProfiles } from "@/chrome/localVault/desktopProfiles";

interface RegistrationProps {
  owner: string;
  wallet: Wallet;
  state: WalletState;
  submitting: boolean;
  submission?: WalletState["withdrawals"][number];
  draft?: VaultRequest;
  recovery: ReactNode;
  onPrepared(): void;
}

export function Registration(props: RegistrationProps) {
  return <>
    <RegistrationInfo {...props} />
    {(props.state.walletScan || props.state.pairing) && <WalletScanningChoice wallet={props.wallet} state={props.state} />}
  </>;
}

function RegistrationInfo({ owner, wallet, state, submitting, submission, draft, recovery, onPrepared }: RegistrationProps) {
  const { call } = wallet;
  const pending = submission?.status === "pending";
  const hash = draft ? draft.uncertainHash : submission?.hash;
  const saved = draft?.intent?.kind === "register" ? draft.intent.metaAddress : submission?.metaAddress;
  const { receipt, delayed } = useRegistrationReceipt(wallet, state.enabled && pending && !submitting ? hash : undefined);
  const [lookup, setLookup] = useState<{ metaAddress: string | null } | "loading" | "failed">("loading");
  const [attempt, setAttempt] = useState(0);
  const [typed, setTyped] = useState<string>();
  const [synced, setSynced] = useState<string>();
  useEffect(() => {
    if (!globalThis.chrome?.storage?.session) return;
    let revision = 0;
    const update = (profiles?: DesktopProfiles) => setSynced(profiles?.[owner.toLowerCase()]);
    const listener = (changes: Record<string, chrome.storage.StorageChange>, area: string) => {
      if (area === "session" && DESKTOP_PROFILES in changes) { revision++; update(changes[DESKTOP_PROFILES].newValue); }
    };
    chrome.storage.onChanged.addListener(listener);
    void chrome.storage.session.get(DESKTOP_PROFILES).then(values => {
      if (revision === 0) update(values[DESKTOP_PROFILES]);
    }).catch(() => {});
    return () => { revision++; chrome.storage.onChanged.removeListener(listener); };
  }, [owner]);
  const meta = typed ?? saved ?? synced ?? "";
  const readRegistry = state.enabled && !draft && !pending && !submitting;

  useEffect(() => {
    if (!readRegistry) return;
    let active = true;
    let revision = 0;
    const check = () => {
      const read = ++revision;
      void call<string | null>("registration").then(
        (metaAddress) => { if (active && read === revision) setLookup({ metaAddress }); },
        () => { if (active && read === revision) setLookup("failed"); },
      );
    };
    check();
    window.addEventListener("focus", check);
    return () => { active = false; window.removeEventListener("focus", check); };
  }, [call, readRegistry, attempt]);

  if (!state.enabled) {
    return (
      <RegistrationCard
        title={pending ? "Tracking paused" : "Network disabled"}
        message={synced ? "Private receiving address synced from StealthVault. Enable Sepolia in Network to check registration." : "Enable the Sepolia RPC in Network to check registration."}
        metaAddress={saved ?? synced}
        hash={hash}
      />
    );
  }
  if (pending || submitting) {
    let message = hash ? "Waiting for a Sepolia block." : "Submitting to Sepolia.";
    if (delayed) message = "Couldn’t check the receipt. Retrying automatically.";
    else if (receipt?.status === "pending" && receipt.receipt === "missing") message = "Waiting for a Sepolia receipt. You can still send from a funded private address.";
    return (
      <RegistrationCard
        title={delayed ? "Tracking delayed" : "Processing"}
        progress={delayed ? "warning" : "busy"}
        message={message}
        metaAddress={saved ?? synced}
        hash={hash}
        recovery={!delayed && receipt?.status === "pending" && receipt.receipt === "missing" ? recovery : undefined}
      />
    );
  }
  if (draft) return <RegistrationCard title="Ready to sign" metaAddress={saved ?? synced} />;
  if (lookup === "failed") {
    return (
      <RegistrationCard title="Couldn’t check registration" progress="warning" metaAddress={saved ?? synced} hash={hash}>
        <Button variant="outline" onClick={() => {
          setLookup("loading");
          setAttempt((n) => n + 1);
        }}>Retry</Button>
      </RegistrationCard>
    );
  }
  if (lookup === "loading") {
    return <RegistrationCard title="Checking registration" progress="busy" metaAddress={saved ?? synced} hash={hash} />;
  }
  if (lookup.metaAddress) {
    return (
      <RegistrationCard
        title="Registered"
        progress="success"
        message={synced && synced.toLowerCase() !== lookup.metaAddress.toLowerCase()
          ? "Sepolia has a different receiving address registered for this account."
          : "Share this meta-address to receive stealth payments on Sepolia."}
        metaAddress={lookup.metaAddress}
        hash={hash}
      >
        {state.walletScan && state.walletScan.meta !== lookup.metaAddress &&
          <Text fontSize="sm">Browser scanning is paused because the registration changed. Turn it off and set it up again for the new address.</Text>}
        {!state.walletScan && !state.pairing && (!synced || synced.toLowerCase() === lookup.metaAddress.toLowerCase()) &&
          <WalletScanningChoice wallet={wallet} state={state} />}
        {synced && synced.toLowerCase() !== lookup.metaAddress.toLowerCase() && <>
          <Text fontSize="sm">Receiving address synced from StealthVault</Text>
          <CopyValue value={synced} label="synced receiving address" />
        </>}
      </RegistrationCard>
    );
  }

  const reverted = submission?.status === "reverted";
  return (
    <RegistrationCard
      title={reverted ? "Registration failed" : "Unregistered"}
      progress={reverted ? "error" : undefined}
      message={reverted ? "The transaction reverted on Sepolia." : undefined}
      hash={hash}
    >
      <FormControl>
        <FormLabel>StealthVault meta-address</FormLabel>
        <Input value={meta} onChange={(e) => setTyped(e.target.value)} placeholder="st:eth:0x…" spellCheck={false} />
        <Text fontSize="xs" mt={1}>{synced && meta === synced ? "Synced from StealthVault. Preparing registration lets you review a separate Sepolia transaction." : "Turn on private receiving for this shared account in StealthVault, or paste its public receiving address."}</Text>
      </FormControl>
      <Button
        variant="brand"
        isDisabled={wallet.busy || !!draft || !meta.trim()}
        onClick={() => void wallet.run(async () => {
          await call("register", { metaAddress: meta.trim() });
          onPrepared();
        })}
      >
        Prepare registration
      </Button>
    </RegistrationCard>
  );
}
