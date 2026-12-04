export const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T
export const input = (id: string) => el<HTMLInputElement>(id)
export const button = (id: string) => el<HTMLButtonElement>(id)
export const show = (id: string, visible: boolean) => { el(id).hidden = !visible }
export const text = (id: string, value: string) => { el(id).textContent = value }
export function node<K extends keyof HTMLElementTagNameMap>(tag: K, value = "", className = "") {
  const item = document.createElement(tag)
  item.textContent = value
  item.className = className
  return item
}
export function icon(id: string) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg")
  const use = document.createElementNS(svg.namespaceURI, "use")
  use.setAttribute("href", "#i-" + id)
  svg.setAttribute("class", "icon")
  svg.setAttribute("aria-hidden", "true")
  svg.append(use)
  return svg
}
export function control(label: string, activate: () => void, glyph?: string) {
  const item = node("button", label)
  item.type = "button"
  item.onclick = activate
  if (glyph) {
    item.prepend(icon(glyph))
    item.className = "icon-button"
    item.title = label
  }
  return item
}
export function grouped(address: string) {
  return address.slice(2).match(/.{1,4}/g) || []
}
export function shortAddress(address: string) {
  const groups = grouped(address)
  return "0x" + groups.slice(0, 2).join(" ") + " … " + groups.slice(-2).join(" ")
}
export function avatar(address: string) {
  const colors = ["", "b", "c"]
  const item = node("span", "", "avatar " + colors[parseInt(address.slice(-2), 16) % colors.length])
  item.setAttribute("aria-hidden", "true")
  return item
}
export async function copy(value: string) {
  try {
    await navigator.clipboard.writeText(value)
    return
  } catch { /* Some in-process webview origins expose only the native copy command. */ }
  const field = node("textarea")
  field.value = value
  const focus = document.activeElement
  const host = document.querySelector("dialog[open]") || document.body
  host.append(field)
  field.select()
  const copied = document.execCommand("copy")
  field.remove()
  if (focus instanceof HTMLElement) focus.focus()
  if (!copied) throw new Error("Select the full text and copy it using your keyboard.")
}
