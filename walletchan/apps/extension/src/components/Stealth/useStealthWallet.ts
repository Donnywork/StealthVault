import { useCallback, useEffect, useRef, useState } from "react";
import type { Match, ScanResult, Submission, VaultRequest } from "./model";
import type { SendPreview } from "./sendModel";

import type { ArchivedSend } from "@/chrome/stealth/repository";
import type { PaymentProof } from "@/chrome/stealth/paymentProof";

export interface WalletState {
  receivedProofs?: PaymentProof[];
  pairing?: { code: string; expires: number; waitingForDesktop: boolean };
  walletScan?: {
    meta: string; retryAt?: number; checkedAt?: number; paused?: boolean; issue?: "registration" | "check";
    nextBlock?: number; recent?: { latestBlock: number; floorBlock: number }; checkpoint: number | null;
  };
  enabled: boolean;
  rpcUrl: string;
  startBlock: number | null;
  checkpoint: number | null;
  pendingScan?: Extract<ScanResult, { envelope: string }> | null;
  hasMoreScanBlocks?: boolean;
  scanProgress?: { nextBlock: number; endBlock: number; recent?: { latestBlock: number; floorBlock: number } } | null;
  matches: Match[];
  recoverableSend?: SendPreview;
  archivedSends?: (SendPreview & Pick<ArchivedSend, "unverified" | "outcomes">)[];
  pendingSends: SendPreview[];
  withdrawals: (Submission & { kind: "register" | "withdraw" | "swap" | "approve"; account: string; from: string; metaAddress?: string; transfer?: {asset: import("./model").Asset; amount: string; recipient: string} })[];
  pendingVaults?: VaultRequest[];
  pendingVault?: VaultRequest | null;
}

export function pendingVaultRequests(state: WalletState | null) {
  return state?.pendingVaults ?? (state?.pendingVault ? [state.pendingVault] : []);
}

function message<T>(
  accountId: string,
  action: string,
  fields: Record<string, unknown> = {},
): Promise<T> {
  return new Promise((resolve, reject) => {
    chrome.runtime.sendMessage({ ...fields, type: "stealthWallet", accountId, action }, (result) => {
      if (chrome.runtime.lastError || !result?.success) {
        reject(
          new Error(chrome.runtime.lastError?.message || result?.error || "Stealth request failed."),
        );
      } else resolve(result.data as T);
    });
  });
}

export function useStealthWallet(accountId: string) {
  const [state, setState] = useState<WalletState | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const active = useRef(0);
  const latestRead = useRef(0);
  const inFlight = useRef(false);
  const call = useCallback(
    <T>(action: string, fields?: Record<string, unknown>) => message<T>(accountId, action, fields),
    [accountId],
  );
  const refresh = useCallback(async () => {
    const generation = active.current;
    const read = ++latestRead.current;
    const current = await call<WalletState>("state");
    if (generation === active.current && read === latestRead.current) setState(current);
  }, [call]);
  const run = useCallback(
    async (work: () => Promise<void>, independent = false) => {
      if (!independent && inFlight.current) return;
      const generation = active.current;
      if (!independent) { inFlight.current = true; setBusy(true); }
      setError("");
      try {
        await work();
      } catch (cause) {
        if (generation === active.current)
          setError(cause instanceof Error ? cause.message : "Stealth request failed.");
      } finally {
        if (generation === active.current) {
          try {
            await refresh();
          } catch (cause) {
            if (generation === active.current)
              setError(
                (previous) =>
                  previous ||
                  (cause instanceof Error ? cause.message : "Could not read Stealth settings."),
              );
          }
          if (!independent && generation === active.current) {
            inFlight.current = false;
            setBusy(false);
          }
        }
      }
    },
    [refresh],
  );
  useEffect(() => {
    const token = ++active.current;
    setState(null);
    setBusy(false);
    setError("");
    const update = () => void refresh().catch((cause) => {
      if (token === active.current) setError(String(cause.message || cause));
    });
    const onChanged = (changes: Record<string, chrome.storage.StorageChange>, area: string) => {
      if (area === "local" && "stealthV1" in changes) update();
    };
    chrome.storage.onChanged.addListener(onChanged);
    update();
    return () => {
      chrome.storage.onChanged.removeListener(onChanged);
      active.current = token + 1;
      inFlight.current = false;
    };
  }, [refresh]);
  const pendingCode = state?.pairing?.code;
  useEffect(() => {
    if (!pendingCode) return;
    // Pairing is deliberately transient worker memory, so storage changes alone miss cancellation or expiry.
    const timer = setInterval(() => void refresh().catch(() => {}), 1500);
    return () => clearInterval(timer);
  }, [pendingCode, refresh]);
  return { state, busy, error, call, run, refresh };
}
export type Wallet = ReturnType<typeof useStealthWallet>;
