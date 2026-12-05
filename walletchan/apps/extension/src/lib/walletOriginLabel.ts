// These internal origins are also stored in older activity records.
const walletOrigins = new Set([
  "WalletChan", "WalletChan swap", "WalletChan Shield", "WalletChan Shield Recovery",
  "WalletChan Public Exit", "WalletChan Receiver-paid Unshield", "WalletChan Unshield",
]);

export function walletOriginLabel(origin: string): string {
  return walletOrigins.has(origin) ? origin.replace("WalletChan", "StealthVault Wallet") : origin;
}
