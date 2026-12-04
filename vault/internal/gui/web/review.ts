import type { Request } from "./api"
import { avatar, button, el, grouped, node, show, text } from "./dom"

const labels: Record<string, [string, string, string]> = {
  transaction: ["Review transaction", "Approve…", "Don’t approve"],
  message: ["Review the message to sign", "Sign message", "Don’t sign"],
  accounts: ["Share your accounts with your browser wallet?", "Allow", "Don’t allow"],
  scan: ["Find private payments", "Check for payments", "Don’t check"],
}
export function sameRequest(a: Request, b?: Request) {
  return !!b && a.ticket === b.ticket && a.id === b.id && a.digest === b.digest && a.review === b.review
}

// Only review gestures can enter this state. Each control captures its own
// request at pointerdown, before a poll or a page change can replace it.
export class Review {
  current?: Request
  private armTimer = 0
  private frame = 0
  private remaining = 0
  private lastFrame = 0
  private counting = false
  constructor(private accept: (r: Request) => void, private refuse: (r: Request) => void) {
    this.pointer("approve", r => r.kind === "transaction" ? this.count(r) : this.finish(r))
    this.pointer("send-now", r => this.finish(r))
    for (const id of ["reject", "cancel"]) button(id).onclick = () => this.decline()
    document.addEventListener("keydown", e => {
      if (!this.counting || (e.key !== "Escape" && e.key !== "Enter")) return
      e.preventDefault()
      this.decline()
    })
    const focusChanged = () => {
      this.lastFrame = 0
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
    const id = this.counting ? "send-now" : "approve"
    requestAnimationFrame(() => requestAnimationFrame(() => {
      if (this.current !== r || document.hidden || (id === "send-now") !== this.counting) return
      clearTimeout(this.armTimer)
      this.armTimer = window.setTimeout(() => {
        if (this.current === r && !document.hidden && (id === "send-now") === this.counting) button(id).disabled = false
      }, 1000)
    }))
  }
  clear() {
    this.disarm()
    cancelAnimationFrame(this.frame)
    this.current = undefined
    this.counting = false
    this.lastFrame = 0
    for (const id of ["transfer", "review", "count-hint", "review-source"]) text(id, "")
    show("review-card", false)
    show("countdown", false)
  }
  open(r: Request) {
    this.clear()
    this.current = r
    const [title, yes, no] = labels[r.kind] || ["Review request", "Allow", "Don’t allow"]
    text("kind", r.transfer ? "Send money" : title)
    text("approve", r.transfer ? "Send…" : yes)
    text("reject", r.transfer ? "Don’t send" : no)
    text("review-source", r.browser ? "From your browser wallet" : "Pasted request")
    text("review", r.review)
    const details = el<HTMLDetailsElement>("all-details")
    details.open = !r.transfer
    if (r.transfer) {
      const t = r.transfer
      const root = el("transfer")
      root.append(node("h2", t.amount, "amount"))
      for (const [label, address] of [["From", t.from], ["To", t.to]]) {
        const line = node("div", "", "who")
        const identity = node("div")
        const account = Array.from(document.querySelectorAll<HTMLElement>(".account")).find(item => item.dataset.address === address)
        const name = account?.querySelector("h2")?.textContent
        if (name) identity.append(node("strong", name))
        identity.append(node("code", "0x" + grouped(address).join(" ")))
        line.append(node("span", label), avatar(address), identity)
        root.append(line)
      }
      for (const [label, amount] of [["Fee, at most", t.fee], ["Total, at most", t.total]]) {
        const row = node("div", "", "money-row")
        row.append(node("span", label), node("strong", amount))
        root.append(row)
      }
      for (const warning of t.warnings || []) root.append(node("p", warning, "banner warn"))
      root.append(node("p", "✓ Checked against the transaction to be signed.", "checked"))
    }
    show("review-card", true)
    this.arm(r)
  }
  private decline() {
    const r = this.current
    if (r) { this.clear(); this.refuse(r) }
  }
  private finish(r: Request) {
    this.clear()
    this.accept(r)
  }
  private count(r: Request) {
    this.disarm()
    this.counting = true
    this.remaining = 15000
    this.lastFrame = 0
    show("review-card", false)
    show("countdown", true)
    text("count-title", r.transfer ? "Send " + r.transfer.amount + "?" : "Approve this transaction?")
    text("count-hint", (r.transfer ? "To " + r.transfer.to + ". " : "") + "Approves when the countdown reaches zero. Switching windows pauses the timer.")
    text("send-now", r.transfer ? "Send now" : "Approve now")
    text("seconds", "15")
    el("arc").setAttribute("stroke-dashoffset", "0")
    button("cancel").focus()
    this.arm(r)
    const tick = (now: number) => {
      if (!this.counting || this.current !== r) return
      if (document.hidden || !document.hasFocus()) this.lastFrame = 0
      else {
        // A suspended window may skip blur/visibility events on system sleep.
        if (this.lastFrame && now - this.lastFrame < 1000) this.remaining -= now - this.lastFrame
        this.lastFrame = now
        if (this.remaining <= 0) { this.finish(r); return }
      }
      text("seconds", String(Math.ceil(this.remaining / 1000)))
      el("arc").setAttribute("stroke-dashoffset", String(100 * (1 - this.remaining / 15000)))
      this.frame = requestAnimationFrame(tick)
    }
    this.frame = requestAnimationFrame(tick)
  }
}
