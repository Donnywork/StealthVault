import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import test from "node:test"
import { assetRows, formatHolding, missingBalanceHint, usdc } from "../web/asset-rows.mjs"

const { params } = JSON.parse(readFileSync(new URL("../../../../fixtures/envelope/walletBalances-holdings.request.json", import.meta.url)))
test("group each asset by contract and split ordinary and private base units exactly", () => {
  const rows = assetRows(params)
  assert.deepEqual(rows.map(row => row.label), ["ETH", "TEST"])
  const [eth, token] = rows
  assert.equal(formatHolding(eth.total, eth), "1.284567890123456789")
  assert.equal(formatHolding(token.ready, token), "123.45")
  assert.equal(formatHolding(token.privateAmount, token), "0.15")
  assert.equal(formatHolding(token.total, token), "123.6")
})
test("an old wallet report cannot claim a zero private balance", () => {
  const [eth] = assetRows({ ethWei: "1", usdcUnits: "0" })
  assert.equal(eth.ready, 1n)
  assert.equal(eth.privateAmount, undefined)
})

test("omit zero-only assets and include tokens held only at private addresses", () => {
  const empty = { ethWei: "0", usdcUnits: "0" }
  assert.deepEqual(assetRows(empty), [])
  const report = { ...empty, holdings: { tokens: [{ asset: "other", symbol: "ZERO", ready: "0" }],
    privateAddresses: [{ balances: [{ asset: usdc, units: "5" }, { asset: "other", units: "0" }] }] } }
  const rows = assetRows(report)
  assert.deepEqual(rows.map(row => [row.label, row.ready, row.privateAmount]), [["USDC", 0n, 5n]])
})

test("only a recent account list can tell the user to add the account", () => {
  const shared = { listening: true, sharedAccounts: ["mine"] }
  assert.match(missingBalanceHint({ ...shared, browserOff: true }, "mine"), /Turn on Browser wallet/)
  assert.match(missingBalanceHint({ listening: false }, "mine"), /set up the connection/)
  assert.match(missingBalanceHint(shared, "another"), /Turn on Browser sharing/)
  assert.match(missingBalanceHint({ ...shared, confirmedAccounts: ["another"] }, "mine"), /Open StealthVault Wallet/)
  assert.match(missingBalanceHint({ ...shared, accountsToAdd: ["mine"] }, "mine"), /Add this account/)
  assert.match(missingBalanceHint({ ...shared, confirmedAccounts: ["mine"] }, "mine"), /Waiting for a Sepolia balance/)
})
