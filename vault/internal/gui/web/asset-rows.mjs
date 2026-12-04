export const usdc = "0x1c7d4b196cb0c7b01d743fbc6116a902379c7238"
/** @typedef {{ asset: string, label: string, decimals?: number, ready?: bigint, privateAmount?: bigint, total: bigint }} AssetRow */

/** @param {import("./api").AccountBalance} report @returns {AssetRow[]} */
export function assetRows(report) {
  /** @type {Map<string, AssetRow>} */
  const rows = new Map()
  const holdings = report.holdings
  /** @param {string} asset @param {string} label @param {number} [decimals] @param {string} [ready] */
  function add(asset, label, decimals, ready) {
    const key = asset.toLowerCase()
    /** @type {AssetRow} */
    const r = { asset: key, label, decimals, ready: ready === undefined ? undefined : BigInt(ready),
      privateAmount: holdings?.privateAddresses ? 0n : undefined, total: BigInt(ready ?? "0") }
    rows.set(key, r)
    return r
  }
  add("eth", "ETH", 18, report.ethWei)
  add(usdc, "USDC", 6, report.usdcUnits)
  for (const t of holdings?.tokens ?? []) add(t.asset, t.symbol || "ERC-20", t.decimals, t.ready)
  for (const p of holdings?.privateAddresses ?? []) {
    for (const b of p.balances) {
      const row = rows.get(b.asset.toLowerCase()) ?? add(b.asset, "ERC-20")
      const units = BigInt(b.units)
      row.privateAmount = (row.privateAmount ?? 0n) + units
      row.total += units
    }
  }
  return [...rows.values()].filter(row => row.total > 0n)
}

/** @param {bigint} units @param {AssetRow} row */
export function formatHolding(units, row) {
  if (row.decimals === undefined) return units.toString() + " raw units"
  if (row.decimals === 0) return units.toString()
  const digits = units.toString().padStart(row.decimals + 1, "0")
  const fraction = digits.slice(-row.decimals).replace(/0+$/, "")
  return digits.slice(0, -row.decimals) + (fraction ? "." + fraction : "")
}

/** @param {import("./api").Status | undefined} wallet @param {string} address */
export function missingBalanceHint(wallet, address) {
  if (wallet?.browserOff) return "Turn on Browser wallet to see balances here."
  if (!wallet?.listening) return "Open Browser wallet to set up the connection."
  if (!wallet.sharedAccounts?.includes(address)) return "Turn on Browser sharing for this account to see its balance."
  if (wallet.accountsToAdd?.includes(address)) return "Add this account in StealthVault Wallet to see its balance."
  if (wallet.confirmedAccounts?.includes(address)) return "Waiting for a Sepolia balance from StealthVault Wallet."
  return "Open StealthVault Wallet to check this account."
}
