import { api } from "./api"
import type { Accounts, BackupStatus, Profiles, ReceiveCode, Status } from "./api"
import { avatar, control, copy, el, grouped, node, shortAddress, text } from "./dom"

import { assetRows, formatHolding, missingBalanceHint, type AssetRow } from "./asset-rows.mjs"
import { renderHoldings } from "./holdings"

type Run = (fn: () => Promise<void>) => void
const dialog = el<HTMLDialogElement>("receive")
const content = el("receive-body")

export function closeReceive() {
  if (dialog.open) dialog.close()
  content.replaceChildren()
  text("receive-notice", "")
}
el("close-receive").onclick = closeReceive
dialog.addEventListener("click", e => { if (e.target === dialog) {
  const r = dialog.getBoundingClientRect()
  if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) closeReceive()
} })
dialog.addEventListener("close", () => {
  if (!dialog.open) { content.replaceChildren(); text("receive-notice", "") }
})

function displayCode(code: ReceiveCode, privateAddress: boolean) {
  const canvas = node("canvas")
  const n = code.rows.length
  canvas.width = canvas.height = n * 6
  canvas.setAttribute("role", "img")
  canvas.setAttribute("aria-label", "Scan to receive at the address shown below")
  const pen = canvas.getContext("2d")!
  pen.fillStyle = "white"
  pen.fillRect(0, 0, canvas.width, canvas.height)
  pen.fillStyle = "black"
  code.rows.forEach((row, y) => {
    for (let x = 0; x < n; x++) if (row[x] === "1") pen.fillRect(6 * x, 6 * y, 6, 6)
  })
  const address = node("code")
  if (privateAddress) address.textContent = code.address
  else {
    const groups = grouped(code.address)
    address.append(node("strong", "0x" + groups.slice(0, 2).join(" ")), " " + groups.slice(2, -2).join(" ") + " ", node("strong", groups.slice(-2).join(" ")))
  }
  return [canvas, address]
}
let backupReady = false
export function setBackupReady(ready: boolean) { backupReady = ready }

async function receive(address: string, name: string, hasProfile: boolean, run: Run, privateQR = false) {
  text("receive-title", "Receive · " + name)
  const load = async (isPrivate: boolean) => {
    const code = await api<ReceiveCode>("receive", { address, private: isPrivate })
    if (!dialog.open) return
    text("receive-title", isPrivate ? "Receive privately" : "Receive · " + name)
    const copyButton = control("Copy address", () => run(async () => {
      await copy(code.address)
      text("receive-notice", "Address copied.")
    }), "cp")
    content.replaceChildren(...displayCode(code, isPrivate),
      node("p", isPrivate ? "Use a wallet that supports private payments. Compare the full address before sending." : "Check that the bold start and end match on the sender’s screen."),
      copyButton, node("p", "Keep a backup of StealthVault’s file before receiving money."))
  }
  text("receive-title", backupReady ? "Receive · " + name : "Back up your vault")
  dialog.showModal()
  async function showAddresses() {
    text("receive-title", "Receive · " + name)
    if (privateQR || !hasProfile) { await load(privateQR); return }
    content.replaceChildren(node("p", "How should people pay you?"))
    for (const [label, hint, privateAddress] of [
      ["Normal address", "Works everywhere. Anyone can see payments to this address.", false],
      ["Private address", "The sender’s wallet must support private payments.", true],
    ] as const) {
      const option = control(label, () => run(() => load(privateAddress)))
      option.className = "option"
      option.append(node("span", hint))
      content.append(option)
    }
  }
  if (backupReady) { await showAddresses(); return }
  const save = control("Save backup…", () => run(async () => {
    text("receive-notice", "")
    try {
      const b = await api<BackupStatus>("backup/folder", {})
      if (b.saved && !b.error && !b.outdated && dialog.open) await showAddresses()
    } catch (e) {
      if (dialog.open) text("receive-notice", e instanceof Error ? e.message : "Couldn’t save the backup. Try another folder.")
    }
  }))
  save.className = "primary"
  const actions = node("div", "", "receive-actions")
  const skip = control("Continue without backup", () => run(showAddresses))
  actions.append(save, skip)
  content.replaceChildren(node("p", "Save an encrypted copy so you can recover this account if you lose this computer."), actions)
}
export function accountName(index: number) {
  return index === 0 ? "My main account" : "Account " + (index + 1)
}
let shared: string[] = []
let wallet: Status | undefined

function showBalances() {
  const cards = document.querySelectorAll<HTMLElement>("[data-balance-address]")
  const totals = new Map<string, AssetRow>()
  let known = 0
  let partial = false
  for (const card of cards) {
    const address = card.dataset.balanceAddress!
    const balance = wallet?.balances?.[address]
    const amount = card.querySelector("strong")!
    const source = card.querySelector("small")!
    const rows = balance ? assetRows(balance) : []
    const details = card.closest("article")!.querySelector<HTMLElement>(".account-assets")!
    renderHoldings(details, balance, rows, card.dataset.private === "on")
    if (!balance) {
      amount.textContent = "Balance unavailable"
      source.textContent = missingBalanceHint(wallet, address)
      continue
    }
    known++
    if (balance.holdings?.partial) partial = true
    amount.textContent = rows.length ? rows.map(r => formatHolding(r.total, r) + " " + r.label).join(" · ") : "No positive balances reported"
    const updated = new Date(balance.seen)
    source.textContent = rows.length + (rows.length === 1 ? " asset" : " assets") + (balance.holdings?.partial ? " in a partial report" : "") + " · Browser wallet · " + (Date.now() - updated.getTime() > 90000 ? "Last check-in " : "Checked in ") + updated.toLocaleString()
    for (const r of rows) {
      const sum = totals.get(r.asset)
      if (!sum) totals.set(r.asset, { ...r })
      else {
        sum.total += r.total
        if (sum.decimals !== r.decimals) sum.decimals = undefined
      }
    }
  }
  text("total-assets", Array.from(totals.values(), r => formatHolding(r.total, r) + " " + r.label).join(" · ") || (known ? "No positive balances reported" : ""))
  text("balance-source", known ? "Sepolia · " + (partial ? "Partial balances for " : "Reported balances for ") + known + " of " + cards.length + " accounts." : "Sepolia balances appear when your browser wallet reports them.")
}

export function showSharing(status?: Status) {
  wallet = status
  shared = status?.sharedAccounts ?? []
  showBalances()
  for (const box of document.querySelectorAll<HTMLInputElement>("#wallet-accounts input")) box.checked = shared.includes(box.value)
  for (const chip of document.querySelectorAll<HTMLButtonElement>("[data-share-address]")) {
    const address = chip.dataset.shareAddress!
    const on = shared.includes(address)
    const state = on ? "on" : "off"
    if (chip.dataset.state === state) continue
    chip.dataset.state = state
    chip.className = on ? "chip on" : "chip"
    chip.textContent = on ? "Browser sharing: On" : "Browser sharing: Off"
    const panel = el(chip.getAttribute("aria-controls")!)
    panel.querySelector("strong")!.textContent = on ? "You’ve allowed your browser wallet to see this address." : "Share this account’s address?"
    panel.querySelector("p")!.textContent = on
      ? "Stopping sharing removes this address from future requests. Your wallet can keep an address you already added."
      : "Your browser wallet can show the balance. You still approve every payment in StealthVault."
    const action = panel.querySelector("button")!
    action.textContent = on ? "Stop sharing" : "Share with browser wallet"
    action.className = on ? "" : "primary"
  }
}

export function accountChoice(address: string, index: number, checked: boolean) {
  const label = node("label", "", "account-choice")
  const box = node("input")
  box.type = "checkbox"
  box.value = address
  box.checked = checked
  const identity = node("span")
  identity.append(node("strong", accountName(index)), node("small", shortAddress(address)))
  label.append(box, avatar(address), identity)
  return label
}

export async function loadAccounts(run: Run, active: () => boolean = () => true) {
  const [{ accounts }, { profiles }] = await Promise.all([api<Accounts>("accounts"), api<Profiles>("profiles")])
  if (!active()) return
  const list = el("addresses")
  list.replaceChildren()
  el("wallet-accounts").replaceChildren()
  text("account-count", accounts.length === 0 ? "Nothing here yet" : accounts.length === 1 ? "1 account" : accounts.length + " accounts")
  if (!accounts.length) list.append(node("p", "Add an account to receive your first payment."))
  accounts.forEach((address, index) => {
    const name = accountName(index)
    const choice = accountChoice(address, index, shared.includes(address))
    const tick = choice.querySelector("input")!
    const setShared = (value: boolean) => run(async () => { await api("sharing", { address, shared: value }) })
    tick.onchange = () => { const value = tick.checked; tick.checked = shared.includes(address); setShared(value) }
    el("wallet-accounts").append(choice)
    const profile = profiles[address]
    const item = node("article", "", "account")
    item.dataset.address = address
    const heading = node("div", "", "account-head")
    const identity = node("div")
    identity.append(node("h2", name), node("span", "$0.00 · Testnet", "account-value"))
    heading.append(avatar(address), identity)
    const line = node("div", "", "address-line")
    const tools = node("div", "", "address-tools")
    const copyAddress = control("", () => run(async () => {
      await copy(address)
      text("notice", "Address copied.")
    }), "cp")
    copyAddress.title = "Copy address"
    copyAddress.setAttribute("aria-label", "Copy address")
    const receiveAddress = control("", () => run(() => receive(address, name, !!profile, run)), "qr")
    receiveAddress.title = "Receive"
    receiveAddress.setAttribute("aria-label", "Receive")
    tools.append(copyAddress, receiveAddress)
    const addressGroup = node("div", "", "address-controls")
    addressGroup.append(node("code", shortAddress(address)), tools)

    const statuses = node("div", "", "account-statuses")
    const sharePanel = node("div", "", "account-panel")
    const privatePanel = node("div", "", "account-panel")
    sharePanel.id = "sharing-" + index
    privatePanel.id = "private-" + index
    const shareChip = control("", () => openPanel(sharePanel.hidden ? sharePanel : undefined))
    shareChip.dataset.shareAddress = address
    shareChip.setAttribute("aria-controls", sharePanel.id)
    const privateChip = control(profile ? "✓ Private: On" : "Private: Off", () => openPanel(privatePanel.hidden ? privatePanel : undefined))
    privateChip.className = "chip" + (profile ? " on" : "")
    privateChip.setAttribute("aria-controls", privatePanel.id)
    function openPanel(panel?: HTMLElement) {
      sharePanel.hidden = panel !== sharePanel
      privatePanel.hidden = panel !== privatePanel
      shareChip.setAttribute("aria-expanded", String(!sharePanel.hidden))
      privateChip.setAttribute("aria-expanded", String(!privatePanel.hidden))
    }
    openPanel()
    statuses.append(shareChip, privateChip)
    line.append(addressGroup, statuses)
    sharePanel.append(node("strong"), node("p"), control("", () => run(async () => {
      const allow = !shared.includes(address)
      await api("sharing", { address, shared: allow })
      const returnFocus = sharePanel.contains(document.activeElement)
      openPanel()
      if (returnFocus) shareChip.focus()
      text("notice", allow ? name + " is shared with your browser wallet." : "Stopped sharing " + name + ".")
    })))
    privatePanel.append(node("strong", profile ? "Private receiving is on." : "Set up private receiving?"),
      node("p", profile ? "Show your private address to someone paying you from a supported wallet." : "Create a private address to receive payments from wallets that support private payments."))
    if (profile) {
      privatePanel.append(control("Receive privately", () => run(() => receive(address, name, true, run, true))))
    } else {
      const create = control("Turn on private receiving", () => run(async () => {
        await api("profiles", { address })
        await loadAccounts(run)
        text("notice", "Private address created. Back up StealthVault’s file before sharing it.")
      }))
      create.className = "primary"
      privatePanel.append(create)
    }
    const more = node("details")
    const summary = node("summary", "More")
    more.ontoggle = () => { summary.textContent = more.open ? "Less" : "More" }
    more.className = "account-more"
    more.append(summary, node("div", "", "account-assets"))
    const holdings = node("div", "", "holdings")
    holdings.dataset.balanceAddress = address
    holdings.dataset.private = profile ? "on" : "off"
    holdings.append(node("strong"), node("small"))
    item.append(heading, holdings, line, sharePanel, privatePanel, more)
    list.append(item)
  })
  showSharing(wallet)
}
