// Appended to the embedded bundle only in the native test process.
;(async () => {
  const el = id => document.getElementById(id)
  const delay = ms => new Promise(resolve => setTimeout(resolve, ms))
  async function until(label, condition) {
    for (let i = 0; i < 200; i++) {
      if (!el("error").hidden) throw new Error(label + ": " + el("error").textContent)
      if (condition() && document.body.getAttribute("aria-busy") !== "true") return
      await delay(50)
    }
    throw new Error("Timed out waiting for " + label)
  }
  const nav = name => document.querySelector('[data-page="' + name + '"]').click()
  let report = "ok"
  try {
    await until("Open screen", () => !el("locked").hidden)
    el("password").value = "format vector" // Public snapshot fixture.
    el("unlock-form").requestSubmit()
    await until("Home with a private address", () => !el("home").hidden && el("addresses").textContent.includes("st:eth:0x"))
    const card = [...el("addresses").children].find(e => e.textContent.includes("st:eth:0x"))
    for (const index of [0, 1]) {
      card.querySelector('button[title="Receive"]').click()
      await until("receive options", () => el("receive").open && el("receive-body").querySelectorAll(".option").length === 2)
      el("receive-body").querySelectorAll(".option")[index].click()
      await until("local QR", () => el("receive-body").querySelector("canvas"))
      const address = el("receive-body").querySelector("code").textContent.replaceAll(" ", "")
      if (!card.textContent.includes(address) || !address.startsWith(index ? "st:eth:0x" : "0x")) throw new Error("Wrong receiving address")
      el("close-receive").click()
      await until("dialog closed", () => !el("receive").open)
    }
    nav("settings")
    await until("loaded settings", () => !!el("gas").value)
    el("gas").value = "350000"
    el("gas-form").requestSubmit()
    await until("saved limit", () => el("notice").textContent.includes("saved"))
    nav("history")
    await until("history", () => !!el("entries").textContent)
    // A newly arrived request must not switch tabs or arm approval.
    const raw = await (await fetch("/test-request")).text()
    await fetch("/api/requests", {method:"POST", headers:{"Content-Type":"application/json"}, body:raw})
    await until("waiting banner", () => !el("waiting").hidden && !el("history").hidden && el("review-card").hidden)
    el("open-review").click()
    await until("decoded review", () => !el("review-card").hidden)
    const approve = el("approve")
    if (!approve.disabled || approve.tabIndex >= 0 || !el("review").textContent.includes("window-review") || !el("transfer").textContent.includes("Total, at most")) throw new Error("Invalid initial review")
    await until("approval delay", () => !approve.disabled)
    approve.click()
    if (!el("countdown").hidden || !el("result").hidden) throw new Error("Synthetic click started a send")
    el("reject").click()
    await until("rejection", () => !el("result").hidden && el("result-label").textContent.includes("said no"))
    nav("paste")
    await until("paste", () => !el("paste").hidden)
    el("envelope").value = raw
    el("submit-form").requestSubmit()
    await until("pasted request", () => !el("review-card").hidden && el("review-source").textContent === "Pasted request")
    el("lock").click()
    await until("locked and cleared", () => !el("locked").hidden && !el("review").textContent && !el("addresses").textContent && el("tabs").hidden)
  } catch (err) {
    report = String(err)
  }
  await fetch("/test-result", { method: "POST", body: report })
})()
