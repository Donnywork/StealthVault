import type { AccountBalance } from "./api"
import { grouped, node, shortAddress } from "./dom"

import { formatHolding, usdc, type AssetRow } from "./asset-rows.mjs"

function privateAmount(row: AssetRow, hasProfile: boolean, partial: boolean) {
  if (row.privateAmount === undefined) return hasProfile ? "Not reported" : "—"
  if (partial && row.privateAmount === 0n) return "Not reported"
  const value = formatHolding(row.privateAmount, row)
  return partial ? "At least " + value : value
}

function holdingsTable(rows: AssetRow[], hasProfile: boolean, partial: boolean) {
  const table = node("table")
  table.append(node("caption", "Account holdings"))
  const head = table.createTHead().insertRow()
  for (const label of ["Token", "Ready to spend", "In private addresses"]) {
    const th = node("th", label); th.scope = "col"; head.append(th)
  }
  const body = table.createTBody()
  for (const row of rows) {
    const tr = body.insertRow()
    const th = node("th", row.label)
    th.scope = "row"
    if (row.asset !== "eth" && row.asset !== usdc) {
      const contract = node("small", shortAddress(row.asset))
      contract.title = row.asset
      th.append(contract)
    }
    tr.append(th, node("td", row.ready !== undefined ? formatHolding(row.ready, row) : "Not reported"),
      node("td", privateAmount(row, hasProfile, partial)))
  }
  return table
}

// A status poll must preserve keyboard focus and expanded private addresses.
const rendered = new WeakMap<HTMLElement, string>()
export function renderHoldings(root: HTMLElement, report: AccountBalance | undefined, rows: AssetRow[], hasProfile: boolean) {
  const h = report?.holdings
  const key = JSON.stringify([report?.ethWei, report?.usdcUnits, h, hasProfile])
  if (rendered.get(root) === key) return
  rendered.set(root, key)
  const opened = new Set(Array.from(root.querySelectorAll<HTMLDetailsElement>("details[open]"), d => d.dataset.address))
  const focus = root.contains(document.activeElement) ? document.activeElement?.closest("details")?.dataset.address : undefined
  root.replaceChildren()
  if (!report) { root.append(node("p", "Your browser wallet hasn’t reported holdings for this account.")); return }
  if (rows.length) root.append(holdingsTable(rows, hasProfile, h?.partial ?? false))
  else root.append(node("p", "No positive balances reported."))
  if (h?.portfolioAt) root.append(node("small", "Additional token balances from the wallet portfolio · " + new Date(h.portfolioAt).toLocaleString()))
  if (h?.partial) root.append(node("p", "Showing part of a large wallet report. Open your browser wallet for the full list."))
  if (!hasProfile) return
  root.append(node("h3", "Private addresses"))
  if (h?.scanBlock !== undefined) root.append(node("small", "Browser wallet scan through Sepolia block " + h.scanBlock.toLocaleString()))
  if (!h?.privateAddresses?.length) {
    root.append(node("p", h?.partial ? "See the full private address list in your wallet." : h?.privateAddresses ? "No private addresses found in the reported scan." : "Your browser wallet hasn’t reported a private payment scan for this account."))
    return
  }
  const byAsset = new Map(rows.map(r => [r.asset, r]))
  h.privateAddresses.forEach((p, i) => {
    const detail = node("details")
    detail.dataset.address = p.address
    detail.open = opened.has(p.address)
    const summary = node("summary", "Private address " + (i + 1) + " · " + shortAddress(p.address))
    const amounts = p.balances.filter(b => BigInt(b.units) > 0n).map(b => {
      const row = byAsset.get(b.asset.toLowerCase())!
      return formatHolding(BigInt(b.units), row) + " " + row.label
    })
    detail.append(summary, node("code", "0x" + grouped(p.address).join(" ")), node("p", amounts.join(" · ") || "No balance at the last balance check."),
      node("small", "Payment announcement at block " + p.block.toLocaleString()),
      node("small", p.balanceAt ? "Balance checked " + new Date(p.balanceAt).toLocaleString() : "Balance check time unavailable"))
    root.append(detail)
    if (focus === p.address) summary.focus({ preventScroll: true })
  })
}
