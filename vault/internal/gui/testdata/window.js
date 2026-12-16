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
  function checkPalette() {
    const style = getComputedStyle(document.documentElement)
    function luminance(token) {
      let hex = style.getPropertyValue("--" + token).trim().slice(1)
      if (hex.length === 3) hex = [...hex].map(c => c + c).join("")
      const rgb = hex.match(/../g).map(x => parseInt(x, 16) / 255).map(x => x <= .04045 ? x / 12.92 : ((x + .055) / 1.055) ** 2.4)
      return .2126 * rgb[0] + .7152 * rgb[1] + .0722 * rgb[2]
    }
    for (const [a, b, min] of [
      ["ink", "surface", 4.5], ["muted", "soft", 4.5], ["muted", "grey-bg", 4.5],
      ["go", "green-bg", 4.5], ["warn", "warn-bg", 4.5], ["danger", "danger-bg", 4.5],
      ["button-ink", "go", 4.5], ["control", "surface", 3], ["control", "soft", 3],
    ]) {
      const x = luminance(a), y = luminance(b)
      if ((Math.max(x, y) + .05) / (Math.min(x, y) + .05) < min) throw new Error("Insufficient contrast: " + a + " on " + b)
    }
  }
  let report = "ok"
  try {
    await until("Open screen", () => !el("locked").hidden)
    // data: has no network side effects. Require an actual CSP violation,
    // independently of the Go policy constants or ordinary fetch failures.
    async function blocked(doc, directive, action) {
      let violation = false
      const listener = event => { if (event.effectiveDirective === directive) violation = true }
      doc.addEventListener("securitypolicyviolation", listener)
      try {
        await action()
        await until("CSP " + directive, () => violation)
      } finally { doc.removeEventListener("securitypolicyviolation", listener) }
    }
    await blocked(document, "connect-src", async () => {
      try { await fetch("data:text/plain,offline-test") } catch { return }
      throw new Error("External fetch succeeded")
    })
    if (window === window.top || !window.frameElement?.hasAttribute("sandbox")) throw new Error("Missing navigation sandbox")
    if (window.open("about:blank") !== null) throw new Error("Unexpected popup")
    const frame = parent.document.createElement("iframe")
    try {
      await blocked(parent.document, "frame-src", () => {
        frame.src = "data:text/html,offline-test"
        parent.document.body.append(frame)
      })
    } finally { frame.remove() }
    const root = document.documentElement
    if (await (await fetch("/test-phase")).text() === "reopen") {
      if (root.dataset.appearance !== "dark" || getComputedStyle(root).colorScheme !== "dark") throw new Error("Appearance did not survive native process restart")
      if (el("password").minLength !== 8 || !el("rule").textContent.includes("at least 8 characters")) throw new Error("Wrong first-run password minimum")
      const eight = "fixture8"
      el("password").value = el("confirm").value = eight
      el("unlock-form").requestSubmit()
      await until("first account with eight characters", () => !el("home").hidden && el("account-count").textContent === "1 account")
      el("lock").click()
      await until("existing vault", () => !el("locked").hidden && el("rule").hidden && el("password").minLength === 0)
      el("password").value = eight
      el("unlock-form").requestSubmit()
      await until("reopened account", () => !el("home").hidden && el("account-count").textContent === "1 account")
      await fetch("/test-result", { method: "POST", body: "ok" })
      return
    }
    if (root.dataset.appearance !== "auto") throw new Error("The default must match the computer")
    el("password").value = "format vector" // Public snapshot fixture.
    el("unlock-form").requestSubmit()
    await until("Home with a private address", () => !el("home").hidden && !!el("addresses").querySelector('[data-private="on"]'))
    el("connection-light").click()
    await until("browser settings", () => !el("connection").hidden)
    await until("registered wallet", () => el("listen").getAttribute("aria-checked") === "true" && el("registered-wallet").textContent.includes("abcdefghijklmnopabcdefghijklmnop"))
    await fetch("/test-payment", { method: "POST" })
    await until("private payment pending", () => !el("waiting").hidden)
    el("open-review").click()
    await until("private payment review", () => !el("review-card").hidden)
    if (!el("transfer").textContent.includes("Step 1 · gas limit")) throw new Error("Missing payment warning")
    el("all-details").open = true
    const review = el("review")
    if (!review.getClientRects().length || review.textContent.match(/Signing hash:\s+0x[0-9a-f]{64}/gi)?.length !== 3 || review.textContent.match(/Max network fee:/g)?.length !== 3) throw new Error("Missing payment hashes or fees")
    el("reject").click()
    await until("payment rejected", () => !el("result").hidden)
    nav("home")
    await until("return from payment", () => !el("home").hidden)
    el("connection-light").click()
    await until("browser settings after payment", () => !el("connection").hidden)
    el("listen").click()
    await until("stopped listening", () => el("listen").getAttribute("aria-checked") === "false")
    el("wallet-back").click()
    await until("Home with off notice", () => !el("home").hidden && !el("off-banner").hidden)
    nav("settings")
    await until("appearance settings", () => !el("settings").hidden && !!el("gas").value)
    el("appearance").open = true
    for (const choice of ["dark", "light", "auto", "dark"]) {
      const option = document.querySelector('[data-appearance-choice="' + choice + '"]')
      option.click()
      await until("theme " + choice, () => root.dataset.appearance === choice && option.getAttribute("aria-pressed") === "true")
      checkPalette()
      if (choice !== "auto" && getComputedStyle(root).colorScheme !== choice) throw new Error("Native controls use the wrong theme")
    }
    nav("home")
    await until("return to Home", () => !el("home").hidden)
    const profileMap = (await (await fetch("/api/profiles")).json()).profiles
    const card = [...el("addresses").children].find(e => profileMap[e.dataset.address])
    const [sharing, privacy] = card.querySelectorAll(".account-statuses button")
    if (sharing.textContent !== "Browser sharing: Off") throw new Error("Fresh account shows the wrong sharing permission")
    if (card.querySelector(".account-value")?.textContent !== "$0.00 · Testnet") throw new Error("Missing Sepolia account value")
    const sharePanel = el(sharing.getAttribute("aria-controls"))
    const privatePanel = el(privacy.getAttribute("aria-controls"))
    if (!sharePanel.hidden || !privatePanel.hidden) throw new Error("Account panels start open")
    sharing.click()
    if (sharePanel.hidden || sharing.getAttribute("aria-expanded") !== "true") throw new Error("Sharing panel did not open")
    const row = card.querySelector(".account-statuses").getBoundingClientRect()
    if (!card.querySelector(".address-line .account-statuses")) throw new Error("Account status controls are detached")
    if (card.clientWidth > 700 && row.top >= card.querySelector(".address-controls").getBoundingClientRect().bottom) throw new Error("Status buttons wrapped on a wide card")
    if (sharePanel.getBoundingClientRect().top < row.bottom + 6) throw new Error("Sharing panel crowds the status buttons")
    privacy.click()
    if (!sharePanel.hidden || privatePanel.hidden || sharing.getAttribute("aria-expanded") !== "false") throw new Error("Card has conflicting open panels")
    privacy.click()
    if (!privatePanel.hidden) throw new Error("Private panel did not close")
    for (const index of [0, 1]) {
      card.querySelector('button[title="Receive"]').click()
      await until("backup reminder", () => el("receive").open && el("receive-body").textContent.includes("Continue without backup"))
      ;[...el("receive-body").querySelectorAll("button")].find(b => b.textContent === "Continue without backup").click()
      await until("receive options", () => el("receive").open && el("receive-body").querySelectorAll(".option").length === 2)
      el("receive-body").querySelectorAll(".option")[index].click()
      await until("local QR", () => el("receive-body").querySelector("canvas"))
      const qr = el("receive-body").querySelector("canvas")
      if (getComputedStyle(qr).backgroundColor !== "rgb(255, 255, 255)" || qr.getContext("2d").getImageData(0, 0, 1, 1).data.some(v => v !== 255)) throw new Error("QR quiet zone must stay white")
      const address = el("receive-body").querySelector("code").textContent.replaceAll(" ", "")
      if (address !== (index ? profileMap[card.dataset.address] : card.dataset.address)) throw new Error("Wrong receiving address")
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
    const decoded = (await (await fetch("/api/requests")).json()).requests[0].transfer
    const displayed = [...el("transfer").querySelectorAll(".who code")].map(code => code.textContent.replaceAll(" ", ""))
    if (displayed[0] !== decoded.from || displayed[1] !== decoded.to) throw new Error("Primary review shortened a decoded address")
    const approve = el("approve")
    if (!approve.disabled || approve.tabIndex >= 0 || el("review").textContent || el("all-details").open || !el("review-sections").textContent.includes("Signing hash") || !el("transfer").textContent.includes("Total, at most")) throw new Error("Invalid initial review")
    await until("approval delay", () => !approve.disabled)
    approve.click()
    if (!el("countdown").hidden || !el("result").hidden) throw new Error("Synthetic click started a send")
    el("reject").click()
    await until("rejection", () => !el("result").hidden && el("result-label").textContent.includes("said no"))
    el("connection-light").click()
    await until("browser wallet page", () => !el("connection").hidden)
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
