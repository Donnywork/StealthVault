import { Button, FormControl, FormLabel, Input, Text } from "@chakra-ui/react";
import { useEffect, useState, type ReactNode } from "react";
import { RegistrationCard } from "./RegistrationCard";
import { useRegistrationReceipt } from "./useRegistrationReceipt";
import type { Wallet, WalletState } from "./useStealthWallet";

interface RegistrationProps {
  wallet: Wallet;
  state: WalletState;
  submitting: boolean;
  submission?: WalletState["withdrawals"][number];
  recovery: ReactNode;
  onPrepared(): void;
}

export function Registration({ wallet, state, submitting, submission, recovery, onPrepared }: RegistrationProps) {
  const { call } = wallet;
  const draft = state.pendingVault?.kind === "register" ? state.pendingVault : undefined;
  const pending = submission?.status === "pending";
  const hash = draft ? draft.uncertainHash : submission?.hash;
  const saved = draft?.intent?.kind === "register" ? draft.intent.metaAddress : submission?.metaAddress;
  const { receipt, delayed } = useRegistrationReceipt(wallet, state.enabled && pending && !submitting ? hash : undefined);
  const [lookup, setLookup] = useState<{ metaAddress: string | null } | "loading" | "failed">("loading");
  const [attempt, setAttempt] = useState(0);
  const [meta, setMeta] = useState(saved ?? "");
  const readRegistry = state.enabled && !draft && !pending && !submitting;

  useEffect(() => {
    if (!readRegistry) return;
    let active = true;
    call<string | null>("registration").then(
      (metaAddress) => { if (active) setLookup({ metaAddress }); },
      () => { if (active) setLookup("failed"); },
    );
    return () => { active = false; };
  }, [call, readRegistry, attempt]);

  if (!state.enabled) {
    return (
      <RegistrationCard
        title={pending ? "Tracking paused" : "Network disabled"}
        message="Enable the Sepolia RPC in Network to check registration."
        metaAddress={saved}
        hash={hash}
      />
    );
  }
  if (pending || submitting) {
    let message = hash ? "Waiting for Sepolia finality." : "Submitting to Sepolia.";
    if (delayed) message = "Couldn’t check the receipt. Retrying automatically.";
    else if (receipt?.status === "pending" && receipt.receipt === "missing") message = "Waiting for a Sepolia receipt.";
    return (
      <RegistrationCard
        title={delayed ? "Tracking delayed" : "Processing"}
        progress={delayed ? "warning" : "busy"}
        message={message}
        metaAddress={saved}
        hash={hash}
        recovery={!delayed && receipt?.status === "pending" && receipt.receipt === "missing" ? recovery : undefined}
      />
    );
  }
  if (draft) return <RegistrationCard title="Ready to sign" metaAddress={saved} />;
  if (lookup === "failed") {
    return (
      <RegistrationCard title="Couldn’t check registration" progress="warning" metaAddress={saved} hash={hash}>
        <Button variant="outline" onClick={() => {
          setLookup("loading");
          setAttempt((n) => n + 1);
        }}>Retry</Button>
      </RegistrationCard>
    );
  }
  if (lookup === "loading") {
    return <RegistrationCard title="Checking registration" progress="busy" metaAddress={saved} hash={hash} />;
  }
  if (lookup.metaAddress) {
    return (
      <RegistrationCard
        title="Registered"
        progress="success"
        message="Share this meta-address to receive stealth payments on Sepolia."
        metaAddress={lookup.metaAddress}
        hash={hash}
      />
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
        <Input value={meta} onChange={(e) => setMeta(e.target.value)} placeholder="st:eth:0x…" spellCheck={false} />
        <Text fontSize="xs" mt={1}>In StealthVault, choose stealth → show. Choose init first if this account has no profile.</Text>
      </FormControl>
      <Button
        variant="brand"
        isDisabled={wallet.busy || !!state.pendingVault || !meta.trim()}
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
