import { api } from "./api"
import type { Accounts, History, HistoryEntry, Profiles, Request, Requests, Settings, Signed, Status, Submitted } from "./api"

const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T
const input = (id: string) => el<HTMLInputElement>(id)
const button = (id: string) => el<HTMLButtonElement>(id)
const show = (id: string, visible: boolean) => { el(id).hidden = !visible }
const text = (id: string, value: string) => { el(id).textContent = value }
function node(tag: string, value: string) {
  const item = document.createElement(tag)
  item.textContent = value
  return item
}
const pages = ["queue", "accounts", "history", "settings"]
let page = "queue"
let unlocked = false
let listening = false
let busy = false
let revision = 0
let before = 0
let current: Request | undefined
let timer = 0
let armed = false
let pressed: Request | undefined
let pendingCount = 0

function error(message = "") {
  text("error", message)
  show("error", !!message)
}
function result(label: string, value: string) {
  text("result-label", label)
  text("response", value)
  show("result", !!value)
}
function resetApproval() {
  clearTimeout(timer)
  pressed = undefined
  armed = false
  button("approve").disabled = true
}
function armAfterPaint(request: Request) {
  if (document.hidden || page !== "queue") return
  requestAnimationFrame(() => requestAnimationFrame(() => {
    if (current !== request || document.hidden || page !== "queue") return
    timer = window.setTimeout(() => {
      if (current !== request || document.hidden || page !== "queue") return
      armed = true
      button("approve").disabled = false
    }, 1000)
  }))
}
function drawReview(request?: Request) {
  if (current && request && current.ticket === request.ticket && current.id === request.id && current.digest === request.digest && current.review === request.review) return
  resetApproval()
  current = request
  text("review", request?.review || "")
  show("review-card", !!request)
  if (!request) return
  const names: Record<string, string> = { transaction: "Review transaction", message: "Review message", accounts: "Share accounts", scan: "Review stealth scan" }
  text("kind", (names[request.kind] || "Review request") + (request.browser ? " · WalletChan" : " · Pasted"))
  armAfterPaint(request)
}
function selectPage(next: string) {
  page = next
  drawReview()
  for (const name of pages) show(name, name === next)
  for (const item of document.querySelectorAll<HTMLElement>("[data-page]")) {
    if (item.dataset.page === next) item.setAttribute("aria-current", "page")
    else item.removeAttribute("aria-current")
  }
}
function status(s: Status) {
  const wasOpen = unlocked
  unlocked = s.unlocked
  listening = s.listening
  show("workspace", unlocked)
  show("locked", !unlocked)
  show("lock", unlocked)
  text("location", s.vault)
  text("count", String(s.pending))
  text("listen", listening ? "Turn listening off" : "Turn listening on")
  if (!unlocked && wasOpen) {
    drawReview()
    result("", "")
    for (const id of ["envelope", "password", "confirm", "fee", "gas"]) input(id).value = ""
    for (const id of ["addresses", "entries", "notice"]) text(id, "")
    el<HTMLDetailsElement>("create").open = false
    before = 0
    pendingCount = 0
    document.title = "StealthVault"
    selectPage("queue")
    input("password").focus()
  }
  if (unlocked && !wasOpen) selectPage("queue")
}
async function refresh(epoch: number) {
  const state = await api<Status>("status")
  if (epoch !== revision) return
  status(state)
  if (!unlocked) return
  if (state.pending > pendingCount && page !== "queue") text("notice", "A request is waiting in Requests.")
  pendingCount = state.pending
  document.title = state.pending ? "(" + state.pending + ") StealthVault" : "StealthVault"
  if (page !== "queue") return
  const { requests } = await api<Requests>("requests")
  if (epoch !== revision) return
  text("queue-status", requests.length ? "Reviewing request 1 of " + requests.length : "No requests waiting.")
  drawReview(requests[0])
}
async function action(fn: () => Promise<void>) {
  if (busy) return
  busy = true
  document.body.setAttribute("aria-busy", "true")
  const epoch = ++revision
  error()
  text("notice", "")
  try { await fn() } catch (e) { error(e instanceof Error ? e.message : String(e)) }
  try { await refresh(epoch) } catch (e) { drawReview(); error(String(e)) }
  busy = false
  document.body.setAttribute("aria-busy", "false")
}
function form(id: string, fn: () => Promise<void>) {
  el(id).addEventListener("submit", event => { event.preventDefault(); void action(fn) })
}
function click(id: string, fn: () => Promise<void>) { el(id).onclick = () => void action(fn) }

form("unlock-form", async () => {
  const body = { password: input("password").value, confirm: el<HTMLDetailsElement>("create").open ? input("confirm").value : "" }
  input("password").value = ""
  input("confirm").value = ""
  await api("unlock", body)
})
click("lock", async () => { await api("lock", {}) })
form("submit-form", async () => {
  const pasted = el<HTMLTextAreaElement>("envelope")
  const submitted = await api<Submitted>("requests", pasted.value)
  pasted.value = ""
  if (submitted.refused) result("Request refused", submitted.request.review + "\n\n" + submitted.refused)
})
click("reject", async () => {
  if (!current) return
  await api("reject", { id: current.id, ticket: current.ticket })
  drawReview()
})
const approve = button("approve")
approve.addEventListener("pointerdown", e => {
  e.preventDefault()
  pressed = e.isTrusted && e.isPrimary && e.button === 0 && armed ? current : undefined
})
approve.addEventListener("pointercancel", () => { pressed = undefined })
approve.addEventListener("click", e => {
  const reviewed = pressed
  pressed = undefined
  if (!e.isTrusted || e.detail === 0 || !reviewed || reviewed !== current || !armed || busy) return
  void action(async () => {
    drawReview()
    const signed = await api<Signed>("approve", { id: reviewed.id, digest: reviewed.digest, ticket: reviewed.ticket })
    result(signed.historyId ? "Recorded transaction · " + signed.historyId : "Approved response", signed.response)
  })
})
document.addEventListener("visibilitychange", () => { drawReview(); if (!document.hidden) void poll() })
el("dismiss").onclick = () => result("", "")

async function accounts() {
  const { accounts: addresses } = await api<Accounts>("accounts")
  const { profiles } = await api<Profiles>("profiles")
  const list = el("addresses")
  list.replaceChildren()
  if (!addresses.length) list.append(node("p", "This vault has no accounts."))
  for (const address of addresses) {
    const item = document.createElement("article")
    item.append(node("code", address))
    if (profiles[address]) {
      item.append(node("h2", "Stealth meta-address"), node("code", profiles[address]))
    } else {
      const create = node("button", "Create stealth profile")
      create.onclick = () => void action(async () => {
        await api("profiles", { address })
        await accounts()
        text("notice", "Back up the vault file before sharing the new meta-address.")
      })
      item.append(create)
    }
    list.append(item)
  }
}
click("new-account", async () => { await api("accounts", {}); await accounts() })

function entryRow(entry: HistoryEntry) {
  const row = document.createElement("details")
  row.className = "panel"
  row.append(node("summary", entry.summary + " · " + entry.signedAt), node("p", entry.hash), node("pre", entry.review), node("h2", "Signed response"), node("pre", entry.response))
  return row
}
async function history(older = false) {
  const data = await api<History>(older ? "history?before=" + before : "history")
  const entries = el("entries")
  if (!older) entries.replaceChildren()
  if (!older && !data.entries.length) entries.append(node("p", "No signed transactions."))
  for (const entry of data.entries) { entries.append(entryRow(entry)); before = entry.id }
  show("older", data.more)
}
click("older", () => history(true))
async function settings() {
  const s = await api<Settings>("settings")
  input("gas").value = s.maxGasText
  input("fee").value = s.maxFeePerGasGwei
  text("gas-default", "Recommended " + s.recommendedMaxGas)
  text("fee-default", "Recommended " + s.recommendedMaxFeePerGasGwei + " gwei")
}
click("listen", async () => { await api("listening", { enabled: !listening }) })
for (const [id, key] of [["gas", "maxGas"], ["fee", "maxFeePerGasGwei"]]) {
  form(id + "-form", async () => {
    const value = input(id).value
    if (!/^[1-9][0-9]{0,19}$/.test(value)) throw new Error("Enter a positive whole number.")
    // Go validates the uint64. Keep its decimal digits exact across the JS boundary.
    await api("settings", '{"key":' + JSON.stringify(key) + ',"value":' + value + '}')
    await settings()
    text("notice", "Signing limit saved.")
  })
}
for (const nav of document.querySelectorAll<HTMLElement>("[data-page]")) {
  nav.onclick = () => void action(async () => {
    selectPage(nav.dataset.page!)
    if (page === "accounts") await accounts()
    if (page === "history") await history()
    if (page === "settings") await settings()
  })
}
let polling = false
async function poll() {
  if (busy || polling) return
  polling = true
  const epoch = revision
  try { await refresh(epoch) } catch (e) {
    if (epoch === revision) { drawReview(); error(String(e)) }
  } finally { polling = false }
}
// A dropped URL must never replace the embedded document.
for (const type of ["dragover", "drop"]) document.addEventListener(type, e => e.preventDefault())
selectPage("queue")
void poll()
window.setInterval(() => { if (!document.hidden) void poll() }, 900)
