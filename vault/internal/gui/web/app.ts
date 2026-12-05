import { backupInfo } from "./backup-info.mjs"
import { api } from "./api"
import type { History, HistoryEntry, Request, Requests, Settings, Signed, Status, Submitted } from "./api"
import { closeReceive, loadAccounts, setBackupReady, showSharing } from "./accounts"
import { avatar, button, control, copy, el, input, node, shortAddress, show, text } from "./dom"
import { Review, sameRequest } from "./review"

const root = document.documentElement
const systemTheme = window.matchMedia("(prefers-color-scheme: dark)")
function updateSystemTheme() { root.dataset.systemTheme = systemTheme.matches ? "dark" : "light" }
updateSystemTheme()
systemTheme.addEventListener("change", updateSystemTheme)

function appearance(choice: string) {
  root.dataset.appearance = choice
  for (const item of document.querySelectorAll<HTMLButtonElement>("[data-appearance-choice]")) {
    const selected = item.dataset.appearanceChoice === choice
    item.setAttribute("aria-pressed", String(selected))
    if (selected) text("appearance-value", item.querySelector("strong")!.textContent!)
  }
}
appearance(root.dataset.appearance || "auto")
for (const item of document.querySelectorAll<HTMLButtonElement>("[data-appearance-choice]")) {
  item.onclick = () => void action(async () => {
    const previous = root.dataset.appearance!
    const choice = item.dataset.appearanceChoice!
    appearance(choice)
    try { await api("appearance", { choice }) }
    catch (e) { appearance(previous); throw e }
  })
}

const pages = ["home", "private-payments", "paste", "connection", "queue", "waiting-list", "result", "history", "settings", "backup"]
let page = "home"
let unlocked = false
let missing = false
let browserOff = false
let backupParent = "settings"
let origin = "home"
let originScroll = 0
let originFocus: HTMLElement | null = null
let revision = 0
let busy = false
let polling = false
let lockRequested = false
let before = 0
let listed: Request[] = []
let guardUntil = 0
const review = new Review(approve, refuse)

function error(message = "") {
  text("error", message)
  show("error", !!message)
}
function guard() { guardUntil = performance.now() + 1000 }
// A fresh screen must not move an action under a pointer already in flight.
// Lock, cancel and refusal remain immediately available.
function guarded(e: MouseEvent) {
  const target = e.target instanceof Element && e.target.closest("button, summary")
  return target && !["lock", "cancel", "reject", "close-receive"].includes(target.id)
    && e.isTrusted && e.detail > 0 && performance.now() < guardUntil
}
document.addEventListener("click", e => {
  if (guarded(e)) { e.preventDefault(); e.stopImmediatePropagation() }
}, true)

function selectPage(next: string) {
  review.clear()
  page = next
  listed = []
  text("listed", "")
  guard()
  for (const name of pages) show(name, name === page)
  const parent = next === "connection" ? origin : next
  const tab = parent === "backup" ? "settings" : parent === "history" || parent === "settings" ? parent : "home"
  for (const nav of document.querySelectorAll<HTMLElement>("#tabs button")) {
    if (nav.dataset.page === tab) nav.setAttribute("aria-current", "page")
    else nav.removeAttribute("aria-current")
  }
  document.querySelector("main")!.scrollTop = 0
}
function outcome(title: string, hint: string, value = "") {
  selectPage("result")
  text("result-label", title)
  text("result-hint", hint)
  text("response", value)
  show("reply", !!value)
  el<HTMLDetailsElement>("reply").open = false
  show("copy-reply", !!value)
}
function wipe() {
  review.clear()
  closeReceive()
  for (const id of ["password", "confirm", "envelope", "fee", "gas"]) input(id).value = ""
  for (const id of ["location", "backup-file", "backup-place", "backup-summary", "backup-status", "backup-description", "total-assets", "balance-source", "addresses", "entries", "response", "result-label", "result-hint", "count-title", "notice", "account-count", "queue-status", "last-contact", "registered-wallet", "setup-reason", "scan-report"]) text(id, "")
  for (const detail of document.querySelectorAll("details")) detail.open = false
  reveal(false)
  before = 0
  el("wallet-accounts").replaceChildren()
  showSharing()
  input("wallet-id").value = ""
  show("setup-form", false)
  originFocus = null
  document.title = "StealthVault"
  selectPage("home")
}
function reveal(on: boolean) {
  input("password").type = on ? "text" : "password"
  text("reveal", on ? "Hide" : "Show")
  button("reveal").setAttribute("aria-pressed", String(on))
}
button("reveal").onclick = () => reveal(input("password").type === "password")
function updateStatus(s: Status) {
  const wasOpen = unlocked
  unlocked = s.unlocked
  browserOff = s.browserOff
  missing = s.missing
  if (!unlocked && wasOpen) {
    const forceLocked = !el("error").hidden
    wipe()
    if (forceLocked) error("StealthVault locked to protect its file. Open it and check History before approving again.")
  }
  show("workspace", unlocked)
  show("tabs", unlocked)
  show("locked", !unlocked)
  button("lock").disabled = !unlocked
  text("lock-label", unlocked ? "Lock" : "Locked")
  const last = s.lastContact ? new Date(s.lastContact) : undefined
  const recent = last && Date.now() - last.getTime() < 60000
  const setup = unlocked && !browserOff && !s.listening
  const connection = !unlocked ? "Unlock to approve" : browserOff ? "Browser wallet: Off" : setup ? "Set up browser wallet" : recent ? "Browser wallet: On" : "Open Chrome"
  text("connection-label", connection)
  button("connection-light").className = "pill" + (setup || (s.listening && !recent) ? " wait" : s.listening ? " on" : "")
  if (!unlocked) {
    text("greeting", missing ? "Welcome to StealthVault" : "Welcome back")
    text("open-label", missing ? "Create my first account" : "Open")
    for (const id of ["create", "welcome-copy", "rule"]) show(id, missing)
    show("forgot", !missing)
    input("confirm").required = missing
    input("password").minLength = missing ? s.minPasswordLength : 0
    if (missing) text("password-minimum", String(s.minPasswordLength))
    if (wasOpen) input("password").focus()
    return
  }
  text("location", s.vault)
  const state = browserOff ? "Off" : "On"
  text("setting-connection", state)
  text("switch-label", "Browser wallet: " + state)
  text("switch-hint", browserOff ? "Your browser wallet can’t send payments here. Turn on to use it." : "Chrome can send you payments to approve. You approve each one here.")
  button("listen").setAttribute("aria-checked", String(!browserOff))
  show("off-banner", browserOff)
  show("wallet-setup", setup)
  text("setup-reason", setup ? s.setupError || "Set up StealthVault Wallet in Chrome on this computer." : "")
  if (setup) show("setup-form", true)
  show("chrome-help", s.listening && !recent)
  show("registered-wallet", !!s.extensionId)
  text("registered-wallet", s.extensionId ? "Registered wallet ID: " + s.extensionId : "")
  text("last-contact", last ? "Last seen " + last.toLocaleString() : "No check-in yet.")
  showSharing(s)
  const reportedBlocks = Object.values(s.balances ?? {}).flatMap(balance => balance.holdings?.scanBlock ?? [])
  text("scan-report", reportedBlocks.length
    ? "Latest scan block reported by your browser wallet: " + Math.max(...reportedBlocks).toLocaleString() + "."
    : "Your browser wallet hasn’t reported a completed scan here yet.")
  const b = s.backup
  const configured = !!b?.folder
  setBackupReady(!!b?.saved && !b.outdated && !b.error)
  show("backup-warning", !b?.saved || !!b.outdated || !!b.error)
  text("backup-warning-text", b?.error ? "Your backup needs attention." : b?.outdated ? "Recent changes still need a backup." : "Save a backup before receiving money.")
  const info = backupInfo(b)
  text("backup-summary", info.summary)
  el("backup-summary").dataset.tone = info.tone
  text("backup-status", info.title)
  text("backup-description", info.description)
  el("backup-state").dataset.tone = info.tone
  el("backup-glyph").setAttribute("href", "#i-" + info.glyph)
  text("backup-place", info.place)
  const file = b?.file || ""
  if (el("backup-file").textContent !== file) text("backup-file", file)
  show("backup-config", configured)
  input("backup-auto").checked = !!b?.automatic
  show("backup-folder", !configured)
  show("backup-save", configured)
  show("queue-status", s.pending >= 2)
  show("see-waiting", s.pending >= 2)
  text("waiting-hint", s.pending === 1 ? "Open it when you’re ready." : s.pending + " requests to review.")
  show("waiting", s.pending > 0 && page !== "queue" && page !== "waiting-list")
  text("queue-status", "1 of " + s.pending + " waiting")
  document.title = s.pending ? "(" + s.pending + ") StealthVault" : "StealthVault"
}
async function refresh(epoch: number) {
  const s = await api<Status>("status")
  if (epoch !== revision) return
  const wasOpen = unlocked
  updateStatus(s)
  if (!unlocked) return
  if (!wasOpen) { selectPage("home"); await loadAccounts(action, () => unlocked && epoch === revision) }
  const displayed = review.current
  if (page !== "queue" || !displayed) return
  const { requests } = await api<Requests>("requests")
  if (epoch === revision && review.current === displayed && !sameRequest(displayed, requests[0])) {
    outcome("This request has ended", "Look in your browser wallet for the next step.")
  }
}
async function action(fn: () => Promise<void>) {
  if (busy) return
  busy = true
  const epoch = ++revision
  document.body.setAttribute("aria-busy", "true")
  error()
  text("notice", "")
  try { await fn() } catch (e) { error(e instanceof Error ? e.message : String(e)) }
  try { await refresh(epoch) } catch (e) {
    if (page === "queue") outcome("Review interrupted", "Open the request again to review it.")
    error(String(e))
  }
  busy = false
  document.body.setAttribute("aria-busy", "false")
  if (lockRequested) { lockRequested = false; lock() }
}
function lock() {
  review.clear()
  if (busy) { lockRequested = true; return }
  void action(async () => { await api("lock", {}) })
}
button("lock").onclick = lock
function form(id: string, fn: () => Promise<void>) {
  el(id).addEventListener("submit", e => { e.preventDefault(); void action(fn) })
}
function click(id: string, fn: () => Promise<void>) { button(id).onclick = () => void action(fn) }

form("unlock-form", async () => {
  const password = input("password").value
  const confirm = input("confirm").value
  try {
    if (missing) {
      const minimum = input("password").minLength
      if (Array.from(password).length < minimum) throw new Error(`Choose at least ${minimum} characters.`)
      if (password !== confirm) throw new Error("Type the same password in both fields.")
    }
    await api("unlock", { password, confirm: missing ? confirm : "", firstAccount: missing })
  } catch (err) {
    input("password").focus()
    if (err instanceof Error && err.message.includes("wrong password")) throw new Error("That password didn’t open StealthVault. Check Caps Lock and try again. If the password is right, try a backup copy.")
    throw err
  } finally {
    input("password").value = ""
    input("confirm").value = ""
    reveal(false)
  }
})
async function openReview() {
  const { requests } = await api<Requests>("requests")
  if (!requests.length) { outcome("No requests waiting", "The request may have ended in your browser wallet."); return }
  selectPage("queue")
  show("waiting", false)
  review.open(requests[0])
}
click("open-review", openReview)
click("first-request", openReview)
async function openWaitingList() {
  const { requests } = await api<Requests>("requests")
  selectPage("waiting-list")
  listed = requests
  const root = el("listed")
  for (const r of listed) {
    const row = node("div", "", "setting")
    row.append(node("strong", r.transfer?.amount || r.kind), node("span", r.browser ? "Browser request" : "Pasted request"), node("code", r.id))
    root.append(row)
  }
  if (!listed.length) root.append(node("p", "No requests waiting."))
  button("refuse-all").disabled = !listed.length
  button("first-request").disabled = !listed.length
}
click("see-waiting", openWaitingList)
click("refuse-all", async () => {
  for (const r of listed) {
    // Closing a port or refusing account sharing may have removed several.
    const { requests } = await api<Requests>("requests")
    if (requests.some(other => sameRequest(r, other))) await api("reject", { id: r.id, ticket: r.ticket })
  }
  outcome("You said no", "The requests shown were refused. Nothing was signed.")
})
form("submit-form", async () => {
  const pasted = el<HTMLTextAreaElement>("envelope")
  const submitted = await api<Submitted>("requests", pasted.value)
  pasted.value = ""
  if (submitted.refused) outcome("This request was stopped", submitted.refused)
  else await openReview()
})
function refuse(r: Request) {
  void action(async () => {
    outcome("Refusing request", "")
    try { await api("reject", { id: r.id, ticket: r.ticket }) }
    catch (e) { outcome("This request has ended", "Check your browser wallet."); throw e }
    if (r.kind === "accounts") { outcome("No accounts shared", "You can share accounts later from Browser wallet."); return }
    outcome("You said no", r.browser ? "Your browser wallet has been told. Nothing was signed." : "Nothing was signed.")
  })
}
function approve(r: Request, accounts?: string[]) {
  void action(async () => {
    outcome("Completing your request", "")
    try {
      const s = await api<Signed>("approve", { id: r.id, digest: r.digest, ticket: r.ticket, accounts })
      if (r.kind === "accounts") {
        outcome(accounts?.length ? "Account sharing saved" : "No accounts shared", "You can change your selection in Browser wallet.")
        return
      }
      if (r.kind === "viewing") { outcome("Viewing access approved", "Return to the extension to see scanning status."); return }
      const hint = s.historyId ? "Signed and saved in History. " : ""
      outcome(r.kind === "payment" ? "Payment approved" : r.kind === "transaction" ? "Transaction signed" : "Approved", hint + (r.browser ? "Continue in your browser wallet." : "Copy the reply into your browser wallet."), r.browser ? "" : s.response)
    } catch (e) {
      outcome("This request was stopped", "Check History before trying again.")
      throw e
    }
  })
}
click("copy-share-review", async () => { if (!review.current) return; await copy(review.current.review); text("notice", "Review copied.") })
click("copy-review", async () => { if (!review.current) return; await copy(review.current.review); text("notice", "Review copied.") })
click("copy-reply", async () => { await copy(el("response").textContent || ""); text("notice", "Reply copied.") })
click("new-account", async () => { await api("accounts", {}); await loadAccounts(action); text("notice", "Account created. Back up StealthVault’s file.") })

function entryRow(entry: HistoryEntry) {
  const row = node("details", "", "record")
  const head = node("summary")
  const who = node("div", entry.summary)
  who.append(node("small", new Date(entry.signedAt).toLocaleString()))
  head.append(avatar(entry.to), who, node("span", "Approved", "tag"))
  row.append(head, node("p", "From " + shortAddress(entry.from) + " to " + shortAddress(entry.to)), node("p", "Approved and saved on this computer. Check your browser wallet for delivery."), node("strong", "Transaction hash"), node("code", entry.hash), control("Copy signed reply", () => void action(async () => { await copy(entry.response); text("notice", "Reply copied.") })))
  return row
}
async function history(older = false) {
  const h = await api<History>(older ? "history?before=" + before : "history")
  const entries = el("entries")
  if (!older) entries.replaceChildren()
  if (!older && !h.entries.length) entries.append(node("p", "No approved transactions yet."))
  for (const entry of h.entries) { entries.append(entryRow(entry)); before = entry.id }
  show("older", h.more)
}
click("older", () => history(true))
async function chooseBackupFolder() { await api("backup/folder", {}) }
click("backup-folder", chooseBackupFolder)
click("backup-change", chooseBackupFolder)
click("backup-save", async () => { await api("backup/save", {}); text("notice", "Encrypted backup is up to date.") })
input("backup-auto").onchange = () => void action(async () => { await api("backup/automatic", { enabled: input("backup-auto").checked }) })
async function settings() {
  const s = await api<Settings>("settings")
  input("gas").value = s.maxGasText
  input("fee").value = s.maxFeePerGasGwei
  const recommended = s.maxGasText === String(s.recommendedMaxGas) && s.maxFeePerGasGwei === s.recommendedMaxFeePerGasGwei
  text("fee-summary", recommended ? "Recommended" : "Custom")
  text("gas-default", "Recommended " + s.recommendedMaxGas.toLocaleString())
  text("fee-default", "Recommended " + s.recommendedMaxFeePerGasGwei + " gwei")
}
async function changeListening(enabled: boolean, repair = false, releaseWallet = false) {
  const extensionId = repair && !releaseWallet ? input("wallet-id").value.trim() : ""
  updateStatus(await api<Status>("listening", { enabled, extensionId, repair, releaseWallet }))
  input("wallet-id").value = ""
  show("setup-form", false)
}
click("listen", () => changeListening(browserOff))
click("turn-on", () => changeListening(true))
click("setup-again", async () => { show("setup-form", true); button("connect-release-wallet").focus() })
click("connect-release-wallet", () => changeListening(true, true, true))
click("setup-wallet", () => changeListening(true, true))
for (const [id, key] of [["gas", "maxGas"], ["fee", "maxFeePerGasGwei"]]) {
  form(id + "-form", async () => {
    const value = input(id).value
    if (!/^[1-9][0-9]{0,19}$/.test(value)) throw new Error("Enter a positive whole number.")
    await api("settings", '{"key":' + JSON.stringify(key) + ',"value":' + value + '}')
    await settings()
    text("notice", "Safety limit saved.")
  })
}
async function navigate(next: string) {
  if (next === "connection" && page !== "connection") {
    origin = page
    originScroll = document.querySelector("main")!.scrollTop
    originFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null
  }
  if (next === "backup") {
    backupParent = page === "home" ? "home" : "settings"
    text("backup-parent", backupParent === "home" ? "Home" : "Settings")
  }
  selectPage(next)
  if (next === "backup") el("backup-title").focus()
  if (next === "connection") button("wallet-back").focus()
  if (next === "private-payments") el("private-title").focus()
  if (next === "paste") {
    show("scan-back", false)
    text("paste-title", "Paste a request")
    text("paste-help", "In your browser wallet, copy the request you just made.")
  }
  if (next === "home") await loadAccounts(action)
  if (next === "history") await history()
  if (next === "settings") await settings()
}
for (const nav of document.querySelectorAll<HTMLElement>("[data-page]")) {
  nav.onclick = () => void action(() => navigate(nav.dataset.page!))
}
click("connection-light", async () => {
  if (unlocked) await navigate("connection")
  else input("password").focus()
})
async function backFromWallet() {
  if (origin === "queue") await openReview()
  else if (origin === "waiting-list") await openWaitingList()
  else selectPage(origin)
  document.querySelector("main")!.scrollTop = originScroll
  originFocus?.focus({ preventScroll: true })
}
click("wallet-back", backFromWallet)
async function backFromBackup() {
  await navigate(backupParent)
  if (backupParent === "settings") button("settings-backup").focus()
  else if (!el("backup-warning").hidden) button("home-backup").focus()
  else document.querySelector<HTMLButtonElement>('#tabs [data-page="home"]')!.focus()
}
click("backup-back", backFromBackup)
document.addEventListener("keydown", e => {
  if (e.key !== "Escape") return
  if (page === "connection") { e.preventDefault(); void action(backFromWallet) }
  if (page === "backup") { e.preventDefault(); void action(backFromBackup) }
})
click("find-private", () => navigate("private-payments"))
click("paste-scan", async () => {
  await navigate("paste")
  show("scan-back", true)
  text("paste-title", "Paste a scan request")
  text("paste-help", "Paste the scan request you copied from your browser wallet to check its announcements in StealthVault.")
  el("envelope").focus()
})
async function poll() {
  if (busy || polling) return
  polling = true
  const epoch = revision
  try { await refresh(epoch) } catch (e) {
    if (epoch === revision) {
      if (page === "queue") outcome("Review interrupted", "Open the request again to review it.")
      error(String(e))
    }
  } finally { polling = false }
}
for (const type of ["dragover", "drop"]) document.addEventListener(type, e => e.preventDefault())
document.addEventListener("visibilitychange", () => { if (!document.hidden) void poll() })
void poll()
window.setInterval(() => { if (!document.hidden) void poll() }, 900)
