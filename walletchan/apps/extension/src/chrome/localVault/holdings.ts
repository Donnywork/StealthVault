import { isAddress } from "viem";
import type { PortfolioToken } from "../portfolio/api";
import type { StealthState } from "../stealth/repository";
import { profileId } from "./desktopProfiles";
import { PINNED_TOKEN } from "../stealth/deployment";

export interface HoldingToken { asset: string; symbol?: string; decimals?: number; ready?: string }
export interface PrivateHolding { balanceAt?: number; address: string; block: number; balances: { asset: string; units: string }[] }
export interface AccountHoldings {
  tokens: HoldingToken[];
  privateAddresses?: PrivateHolding[];
  scanBlock?: number;
  portfolioAt?: number;
  partial?: boolean;
}

// Portfolio quantities are token-denominated decimal text, sometimes in scientific notation.
function baseUnits(text: string, decimals: number) {
  if (text.length > 512) return;
  const parts = /^(\d+)(?:\.(\d*))?(?:e([+-]?\d+))?$/i.exec(text);
  if (!parts) return;
  const fraction = parts[2] ?? "";
  const digits = (parts[1] + fraction).replace(/^0+/, "");
  if (!digits) return "0";
  const shift = decimals + Number(parts[3] ?? 0) - fraction.length;
  if (shift <= -digits.length || digits.length + shift > 78) return;
  if (shift < 0 && /[1-9]/.test(digits.slice(shift))) return;
  const raw = shift < 0 ? digits.slice(0, shift) : digits + "0".repeat(shift);
  return BigInt(raw) < 2n ** 256n ? raw : undefined;
}

export function accountHoldings(owner: string, profile: string | undefined, state: Pick<StealthState, "matches" | "desktopScans" | "viewingScanners">,
  portfolio: { tokens: PortfolioToken[]; timestamp: number } | null, balanceTimes = false): AccountHoldings {
  const tokens = new Map<string, HoldingToken>();
  for (const row of portfolio?.tokens ?? []) {
    const asset = row.contractAddress.toLowerCase();
    if (row.chainId !== 11155111 || !isAddress(asset) || asset === PINNED_TOKEN.address.toLowerCase()) continue;
    const decimals = Number.isInteger(row.decimals) && row.decimals >= 0 && row.decimals <= 255 ? row.decimals : undefined;
    const symbol = /^[a-zA-Z0-9._-]{1,20}$/.test(row.symbol) ? row.symbol : undefined;
    tokens.set(asset, { asset, decimals, symbol, ready: decimals === undefined ? undefined : baseUnits(row.balance, decimals) });
  }
  const report: AccountHoldings = { tokens: [...tokens.values()] };
  if (report.tokens.length && portfolio) report.portfolioAt = portfolio.timestamp;
  if (profile) {
    const addresses = new Map<string, PrivateHolding>();
    for (const match of state.matches) {
      if (match.account.toLowerCase() !== owner.toLowerCase()) continue;
      const address = match.stealthAddress.toLowerCase();
      if (!addresses.has(address)) addresses.set(address, { address: match.stealthAddress, block: match.blockNumber,
        ...(balanceTimes && match.balanceAt && { balanceAt: match.balanceAt }),
        balances: match.balances.map(b => ({ asset: b.asset.toLowerCase(), units: b.amount })) });
    }
    const browser = state.viewingScanners?.find(r => r.address.toLowerCase() === owner.toLowerCase());
    const desktop = state.desktopScans?.[owner.toLowerCase()];
    const checkpoint = Math.max(
      browser?.meta === profile ? browser.checkpoint ?? 0 : 0,
      desktop?.profileId === profileId(profile) ? desktop.checkpoint ?? 0 : 0,
    );
    if (checkpoint || addresses.size) report.privateAddresses = [...addresses.values()];
    if (checkpoint) report.scanBlock = checkpoint;
  }
  // Keep the core balance report available even when a portfolio exceeds one native frame.
  const size = (value: unknown) => new TextEncoder().encode(JSON.stringify(value)).length;
  if (size(report) > 31500) {
    report.partial = true;
    const rows = report.privateAddresses ?? [];
    let bytes = size({ ...report, tokens: [], privateAddresses: [] });
    const fits = (entry: unknown) => {
      const n = size(entry) + 1;
      if (bytes + n > 31500) return false;
      bytes += n;
      return true;
    };
    report.tokens = report.tokens.filter(fits);
    if (report.privateAddresses) report.privateAddresses = rows.filter(fits);
  }
  return report;
}
