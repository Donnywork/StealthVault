import { api } from "./api"
import type { Accounts, Profiles, ReceiveCode } from "./api"
import { avatar, control, copy, el, grouped, node, shortAddress, text } from "./dom"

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
async function receive(address: string, name: string, hasProfile: boolean, run: Run) {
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
  dialog.showModal()
  if (!hasProfile) { await load(false); return }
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
function accountName(index: number) {
  return index === 0 ? "My main account" : "Account " + (index + 1)
}
export async function loadAccounts(run: Run, active: () => boolean = () => true) {
  const [{ accounts }, { profiles }] = await Promise.all([api<Accounts>("accounts"), api<Profiles>("profiles")])
  if (!active()) return
  const list = el("addresses")
  list.replaceChildren()
  text("account-count", accounts.length === 0 ? "Nothing here yet" : accounts.length === 1 ? "1 account" : accounts.length + " accounts")
  if (!accounts.length) list.append(node("p", "Add an account to receive your first payment."))
  accounts.forEach((address, index) => {
    const name = accountName(index)
    const profile = profiles[address]
    const item = node("article", "", "account")
    item.dataset.address = address
    const heading = node("div", "", "account-head")
    heading.append(avatar(address), node("h2", name))
    const line = node("div", "", "address-line")
    line.append(node("code", shortAddress(address)), control("Copy", () => run(async () => {
      await copy(address)
      text("notice", "Address copied.")
    }), "cp"), control("Receive", () => run(() => receive(address, name, !!profile, run)), "qr"))
    const panel = node("div")
    panel.hidden = true
    panel.append(node("p", profile ? "Choose Receive, then Private address to share your private payment address." : "Create a private address to receive from wallets that support private payments."))
    if (!profile) panel.append(control("Create private address", () => run(async () => {
      await api("profiles", { address })
      await loadAccounts(run)
      text("notice", "Private address created. Back up StealthVault’s file before sharing it.")
    })))
    const chip = control(profile ? "✓ Private address ready" : "Private address off", () => {
      panel.hidden = !panel.hidden
      chip.setAttribute("aria-expanded", String(!panel.hidden))
    })
    chip.className = "chip" + (profile ? " on" : "")
    chip.setAttribute("aria-expanded", "false")
    const more = node("details")
    more.append(node("summary", "More"), node("strong", "Full account address"), node("code", address))
    if (profile) more.append(node("strong", "Private payment address"), node("code", profile))
    item.append(heading, line, chip, panel, more)
    list.append(item)
  })
}
