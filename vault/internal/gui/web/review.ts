import { accountChoice } from "./accounts"
import { ForegroundCountdown } from "./countdown.mjs"
import type { Request, ReviewDetail } from "./api"
import { avatar, button, el, grouped, node, show, text } from "./dom"

const labels: Record<string, [string, string, string]> = {
  payment: ["Review private payment", "Approve payment…", "Don’t send"],
  transaction: ["Review transaction", "Approve…", "Don’t approve"],
  message: ["Review the message to sign", "Sign message", "Don’t sign"],
  accounts: ["Let your browser wallet see these accounts?", "Allow", "Not now"],
  viewing: ["Let this wallet find private payments?", "Allow viewing access", "Not now"],
  scan: ["Find private payments", "Check for payments", "Don’t check"],
}
export function sameRequest(a: Request, b?: Request) {
  return !!b && a.ticket === b.ticket && a.id === b.id && a.digest === b.digest && a.review === b.review
}

function detailGroup(title: string, fields: ReviewDetail[]) {
  const section = node("section", "", "review-details")
  const list = node("dl")
  for (const field of fields) {
    const value = node("dd", field.value)
    if (field.hint) value.append(node("small", field.hint))
    list.append(node("dt", field.label), value)
  }
  section.append(node("h2", title), list)
  return section
}

// Only review gestures can enter this state. Each control captures its own
// request at pointerdown, before a poll or a page change can replace it.
export class Review {
  current?: Request
  private armTimer = 0
  private frame = 0
  private clock?: ForegroundCountdown
  constructor(private accept: (r: Request, accounts?: string[]) => void, private refuse: (r: Request) => void) {
    this.pointer("approve", r => (r.kind === "transaction" || r.kind === "payment") ? this.count(r) : this.finish(r))
    this.pointer("send-now", r => this.finish(r))
    for (const id of ["reject", "cancel"]) button(id).onclick = () => this.decline()
    document.addEventListener("keydown", e => {
      if (!this.clock || (e.key !== "Escape" && e.key !== "Enter")) return
      e.preventDefault()
      this.decline()
    })
    const focusChanged = () => {
      this.clock?.pause()
      this.disarm()
      if (!this.current || document.hidden || !document.hasFocus()) return
      this.arm(this.current)
    }
    window.addEventListener("blur", focusChanged)
    window.addEventListener("focus", focusChanged)
    document.addEventListener("visibilitychange", focusChanged)
  }
  private pointer(id: string, fn: (r: Request) => void) {
    const target = button(id)
    let pressed: Request | undefined
    target.addEventListener("pointerdown", e => {
      e.preventDefault()
      pressed = e.isTrusted && e.isPrimary && e.button === 0 && !target.disabled ? this.current : undefined
    })
    target.addEventListener("pointercancel", () => { pressed = undefined })
    target.addEventListener("click", e => {
      const r = pressed
      pressed = undefined
      if (r && r === this.current && e.isTrusted && e.detail > 0 && !target.disabled && !document.hidden && document.hasFocus()) fn(r)
    })
  }
  private disarm() {
    clearTimeout(this.armTimer)
    button("approve").disabled = true
    button("send-now").disabled = true
  }
  private arm(r: Request) {
    const id = this.clock ? "send-now" : "approve"
    requestAnimationFrame(() => requestAnimationFrame(() => {
      if (this.current !== r || document.hidden || (id === "send-now") !== !!this.clock) return
      clearTimeout(this.armTimer)
      this.armTimer = window.setTimeout(() => {
        if (this.current === r && !document.hidden && (id === "send-now") === !!this.clock) button(id).disabled = false
      }, 1000)
    }))
  }
  clear() {
    this.disarm()
    cancelAnimationFrame(this.frame)
    this.current = undefined
    this.clock = undefined
    for (const id of ["transfer", "review", "review-sections", "count-hint", "review-source", "review-accounts", "share-number"]) text(id, "")
    show("review-card", false)
    show("countdown", false)
  }
  open(r: Request) {
    this.clear()
    this.current = r
    const [title, yes, no] = labels[r.kind] || ["Review request", "Allow", "Don’t allow"]
    const send = r.kind === "transaction" && r.transfer && !r.transfer.contract
    text("kind", send ? "Send money" : title)
    text("approve", send ? "Send…" : yes)
    text("reject", send ? "Don’t send" : no)
    text("review-source", r.browser ? "From your browser wallet" : "Pasted request")
    // The payment summary covers the bundle. Its full review includes each signing hash and fee calculation.
    const fullReview = r.kind === "payment" || (!r.transfer && !r.viewing && r.kind !== "accounts")
    text("review", fullReview ? r.review : "")
    show("review", fullReview)
    const details = el<HTMLDetailsElement>("all-details")
    const sharing = r.kind === "accounts"
    show("share-review", sharing)
    show("share-more", sharing)
    show("all-details", !sharing && !r.viewing)
    show("review-source", !sharing)
    el<HTMLDetailsElement>("share-details").open = false
    if (sharing) {
      for (const [index,address] of (r.accounts || []).entries()) el("review-accounts").append(accountChoice(address, index, true))
      text("share-number", "Request " + r.id + " · from StealthVault Wallet in Chrome")
    }
    details.open = !r.transfer && !sharing
    if (r.viewing) {
      el("transfer").append(node("p", "The extension will store a viewing key for this account. It can recognize past and future private payments while StealthVault is closed. Spending still requires your approval here."), detailGroup("Confirm the wallet", r.viewing))
    }
    if (r.transfer) {
      const t = r.transfer
      const root = el("transfer")
      root.append(node("h2", t.amount, "amount"))
      const who: ReviewDetail[] = []
      for (const [label, address] of [["From", t.from], [r.kind === "payment" ? "One-time recipient" : t.contract ? "Contract" : "To", t.to]]) {
        const line = node("div", "", "who")
        const identity = node("div")
        const account = Array.from(document.querySelectorAll<HTMLElement>(".account")).find(item => item.dataset.address === address)
        const name = account?.querySelector("h2")?.textContent
        if (name) identity.append(node("strong", name))
        const fullAddress = "0x" + grouped(address).join(" ")
        identity.append(node("code", fullAddress))
        who.push({ label, value: fullAddress, hint: name })
        line.append(node("span", label), avatar(address), identity)
        root.append(line)
      }
      if (t.operation?.length) root.append(detailGroup("What you’re approving", t.operation))
      el("review-sections").append(detailGroup("Who", who), detailGroup("Money", t.money), detailGroup("Technical", t.technical))
      for (const [label, amount] of [["Fee, at most", t.fee], [r.kind === "payment" || t.contract ? "ETH total, at most" : "Total, at most", t.total]]) {
        const row = node("div", "", "money-row")
        row.append(node("span", label), node("strong", amount))
        root.append(row)
      }
      for (const warning of t.warnings || []) root.append(node("p", warning, "banner warn"))
      root.append(node("p", r.kind === "payment" ? "✓ Every transaction was checked against this payment." : "✓ Checked against the transaction to be signed.", "checked"))
    }
    show("review-card", true)
    this.arm(r)
  }
  private decline() {
    const r = this.current
    if (r) { this.clear(); this.refuse(r) }
  }
  private finish(r: Request) {
    const accounts = r.kind === "accounts" ? Array.from(document.querySelectorAll<HTMLInputElement>("#review-accounts input:checked"), box => box.value) : undefined
    this.clear()
    this.accept(r, accounts)
  }
  private count(r: Request) {
    this.disarm()
    this.clock = new ForegroundCountdown()
    show("review-card", false)
    show("countdown", true)
    const send = r.kind === "transaction" && r.transfer && !r.transfer.contract
    text("count-title", r.kind === "payment" ? "Send " + r.transfer!.amount + " privately?" : send ? "Send " + r.transfer!.amount + "?" : "Approve this transaction?")
    text("count-hint", (r.transfer ? "To " + r.transfer.to + ". " : "") + "Approves when the countdown reaches zero. Switching windows pauses the timer.")
    text("send-now", send ? "Send now" : "Approve now")
    text("seconds", "15")
    el("arc").setAttribute("stroke-dashoffset", "0")
    button("cancel").focus()
    this.arm(r)
    const tick = (now: number) => {
      if (!this.clock || this.current !== r) return
      const left = this.clock.tick(now, !document.hidden && document.hasFocus())
      if (left === 0) { this.finish(r); return }
      text("seconds", String(Math.ceil(left / 1000)))
      el("arc").setAttribute("stroke-dashoffset", String(100 * (1 - left / 15000)))
      this.frame = requestAnimationFrame(tick)
    }
    this.frame = requestAnimationFrame(tick)
  }
}
