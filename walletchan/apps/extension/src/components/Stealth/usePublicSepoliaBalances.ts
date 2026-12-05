import { useEffect, useState } from "react";
import type { PortfolioToken } from "@/chrome/portfolio/api";
import { USDC } from "./model";
import { stealthPortfolioToken } from "./stealthPortfolioToken";
import type { Wallet } from "./useStealthWallet";

export function usePublicSepoliaBalances(call: Wallet["call"], network: string | undefined, refreshTrigger = 0) {
  const [refreshCount, setRefreshCount] = useState(0);
  const [result, setResult] = useState<{ network: string; tokens?: PortfolioToken[]; failed?: boolean }>();
  useEffect(() => {
    if (!network) { setResult(undefined); return; }
    let current = true;
    void call<{ eth: string; usdc: string }>("homeBalances").then(({ eth, usdc }) => {
      if (current) setResult({ network, tokens: [stealthPortfolioToken("eth", eth), stealthPortfolioToken(USDC, usdc)] });
    }).catch(() => { if (current) setResult({ network, failed: true }); });
    return () => { current = false; };
  }, [call, network, refreshCount, refreshTrigger]);
  return { ...(result?.network === network ? result : undefined), refresh: () => setRefreshCount(n => n + 1) };
}
