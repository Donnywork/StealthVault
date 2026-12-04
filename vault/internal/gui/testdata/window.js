// Appended to the embedded bundle only in the native test process.
;(async () => {
  const el = id => document.getElementById(id)
  const delay = ms => new Promise(resolve => setTimeout(resolve, ms))
  async function until(label, condition) {
    for (let i = 0; i < 160; i++) {
      if (!el("error").hidden) throw new Error(label + ": " + el("error").textContent)
      if (condition() && document.body.getAttribute("aria-busy") !== "true") return
      await delay(50)
    }
    throw new Error("Timed out waiting for " + label)
  }
  const nav = name => document.querySelector('[data-page="' + name + '"]').click()
  let report = "ok"
  try {
    await until("unlock screen", () => !el("locked").hidden)
    el("password").value = "format vector" // public keystore fixture
    el("unlock-form").requestSubmit()
    await until("unlocked workspace", () => !el("workspace").hidden)
    nav("accounts")
    await until("stealth profile", () => el("addresses").textContent.includes("st:eth:0x"))
    nav("settings")
    await until("loaded settings", () => !!el("gas").value)
    el("gas").value = "350000"
    el("gas-form").requestSubmit()
    await until("saved limit", () => el("notice").textContent.includes("saved"))
    nav("history")
    await until("history", () => !!el("entries").textContent)
    nav("queue")
    await delay(150)
    el("envelope").value = await (await fetch("/test-request")).text()
    el("submit-form").requestSubmit()
    await until("decoded review", () => !el("review-card").hidden)
    const approve = el("approve")
    if (!approve.disabled || approve.tabIndex >= 0 || !el("review").textContent.includes("window-review")) throw new Error("Invalid review or initial approval state")
    await until("approval delay", () => !approve.disabled)
    approve.click()
    if (!el("result").hidden) throw new Error("Synthetic click produced an approval")
    el("reject").click()
    await until("rejection", () => el("review-card").hidden && el("count").textContent === "0")
    el("lock").click()
    await until("relocked vault", () => !el("locked").hidden && !el("review").textContent)
  } catch (err) {
    report = String(err)
  }
  await fetch("/test-result", { method: "POST", body: report })
})()
