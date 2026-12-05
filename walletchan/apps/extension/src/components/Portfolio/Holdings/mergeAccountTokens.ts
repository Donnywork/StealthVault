import type { PortfolioToken } from "@/chrome/portfolio/api";
import { isNativeToken } from "@/chrome/portfolio/catalogTransforms";
import { getPortfolioTokenKey } from "@/chrome/portfolio/hiddenTokens";

// Zero is authoritative too: remove a stale indexed row if the RPC reports zero.
export function mergeAccountTokens(indexed: PortfolioToken[], account: readonly PortfolioToken[], hidden: ReadonlySet<string>) {
  const key = (token: PortfolioToken) => getPortfolioTokenKey(token.chainId, isNativeToken(token) ? "native" : token.contractAddress);
  const replacements = new Set(account.map(key));
  const prior = indexed.filter(token => replacements.has(key(token)));
  const funded = account.filter(token => {
    if (token.balance === "0" || hidden.has(key(token))) return false;
    return !isNativeToken(token) || !hidden.has(getPortfolioTokenKey(token.chainId, "0x0000000000000000000000000000000000000000"));
  });
  const value = (rows: PortfolioToken[]) => rows.reduce((sum, token) => sum + token.valueUsd, 0);
  return {
    tokens: [...indexed.filter(token => !replacements.has(key(token))), ...funded],
    valueChange: value(funded) - value(prior),
  };
}
