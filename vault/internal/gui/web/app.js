"use strict";
(() => {
  var __defProp = Object.defineProperty;
  var __defNormalProp = (obj, key, value) => key in obj ? __defProp(obj, key, { enumerable: true, configurable: true, writable: true, value }) : obj[key] = value;
  var __publicField = (obj, key, value) => __defNormalProp(obj, typeof key !== "symbol" ? key + "" : key, value);

  // api.ts
  async function api(path, body) {
    const init = { cache: "no-store", redirect: "error" };
    if (body !== void 0) {
      init.method = "POST";
      init.headers = { "Content-Type": "application/json" };
      init.body = typeof body === "string" ? body : JSON.stringify(body);
    }
    const res = await fetch("/api/" + path, init);
    const value = await res.json();
    if (!res.ok) throw new Error(value.error || "Vault request failed");
    return value;
  }

  // dom.ts
  var el = (id) => document.getElementById(id);
  var input = (id) => el(id);
  var button = (id) => el(id);
  var show = (id, visible) => {
    el(id).hidden = !visible;
  };
  var text = (id, value) => {
    el(id).textContent = value;
  };
  function node(tag, value = "", className = "") {
    const item = document.createElement(tag);
    item.textContent = value;
    item.className = className;
    return item;
  }
  function icon(id) {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    const use = document.createElementNS(svg.namespaceURI, "use");
    use.setAttribute("href", "#i-" + id);
    svg.setAttribute("class", "icon");
    svg.setAttribute("aria-hidden", "true");
    svg.append(use);
    return svg;
  }
  function control(label, activate, glyph) {
    const item = node("button", label);
    item.type = "button";
    item.onclick = activate;
    if (glyph) {
      item.prepend(icon(glyph));
      item.className = "icon-button";
      item.title = label;
    }
    return item;
  }
  function grouped(address) {
    return address.slice(2).match(/.{1,4}/g) || [];
  }
  function shortAddress(address) {
    const groups = grouped(address);
    return "0x" + groups.slice(0, 2).join(" ") + " \u2026 " + groups.slice(-2).join(" ");
  }
  function avatar(address) {
    const colors = ["", "b", "c"];
    const item = node("span", "", "avatar " + colors[parseInt(address.slice(-2), 16) % colors.length]);
    item.setAttribute("aria-hidden", "true");
    return item;
  }
  async function copy(value) {
    try {
      await navigator.clipboard.writeText(value);
      return;
    } catch {
    }
    const field = node("textarea");
    field.value = value;
    const focus = document.activeElement;
    const host = document.querySelector("dialog[open]") || document.body;
    host.append(field);
    field.select();
    const copied = document.execCommand("copy");
    field.remove();
    if (focus instanceof HTMLElement) focus.focus();
    if (!copied) throw new Error("Select the full text and copy it using your keyboard.");
  }

  // accounts.ts
  var dialog = el("receive");
  var content = el("receive-body");
  function closeReceive() {
    if (dialog.open) dialog.close();
    content.replaceChildren();
    text("receive-notice", "");
  }
  el("close-receive").onclick = closeReceive;
  dialog.addEventListener("click", (e) => {
    if (e.target === dialog) {
      const r = dialog.getBoundingClientRect();
      if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) closeReceive();
    }
  });
  dialog.addEventListener("close", () => {
    if (!dialog.open) {
      content.replaceChildren();
      text("receive-notice", "");
    }
  });
  function displayCode(code, privateAddress) {
    const canvas = node("canvas");
    const n = code.rows.length;
    canvas.width = canvas.height = n * 6;
    canvas.setAttribute("role", "img");
    canvas.setAttribute("aria-label", "Scan to receive at the address shown below");
    const pen = canvas.getContext("2d");
    pen.fillStyle = "white";
    pen.fillRect(0, 0, canvas.width, canvas.height);
    pen.fillStyle = "black";
    code.rows.forEach((row, y) => {
      for (let x = 0; x < n; x++) if (row[x] === "1") pen.fillRect(6 * x, 6 * y, 6, 6);
    });
    const address = node("code");
    if (privateAddress) address.textContent = code.address;
    else {
      const groups = grouped(code.address);
      address.append(node("strong", "0x" + groups.slice(0, 2).join(" ")), " " + groups.slice(2, -2).join(" ") + " ", node("strong", groups.slice(-2).join(" ")));
    }
    return [canvas, address];
  }
  async function receive(address, name, hasProfile, run) {
    text("receive-title", "Receive \xB7 " + name);
    const load = async (isPrivate) => {
      const code = await api("receive", { address, private: isPrivate });
      if (!dialog.open) return;
      text("receive-title", isPrivate ? "Receive privately" : "Receive \xB7 " + name);
      const copyButton = control("Copy address", () => run(async () => {
        await copy(code.address);
        text("receive-notice", "Address copied.");
      }), "cp");
      content.replaceChildren(
        ...displayCode(code, isPrivate),
        node("p", isPrivate ? "Use a wallet that supports private payments. Compare the full address before sending." : "Check that the bold start and end match on the sender\u2019s screen."),
        copyButton,
        node("p", "Keep a backup of StealthVault\u2019s file before receiving money.")
      );
    };
    dialog.showModal();
    if (!hasProfile) {
      await load(false);
      return;
    }
    content.replaceChildren(node("p", "How should people pay you?"));
    for (const [label, hint, privateAddress] of [
      ["Normal address", "Works everywhere. Anyone can see payments to this address.", false],
      ["Private address", "The sender\u2019s wallet must support private payments.", true]
    ]) {
      const option = control(label, () => run(() => load(privateAddress)));
      option.className = "option";
      option.append(node("span", hint));
      content.append(option);
    }
  }
  function accountName(index) {
    return index === 0 ? "My main account" : "Account " + (index + 1);
  }
  async function loadAccounts(run, active = () => true) {
    const [{ accounts }, { profiles }] = await Promise.all([api("accounts"), api("profiles")]);
    if (!active()) return;
    const list = el("addresses");
    list.replaceChildren();
    text("account-count", accounts.length === 0 ? "Nothing here yet" : accounts.length === 1 ? "1 account" : accounts.length + " accounts");
    if (!accounts.length) list.append(node("p", "Add an account to receive your first payment."));
    accounts.forEach((address, index) => {
      const name = accountName(index);
      const profile = profiles[address];
      const item = node("article", "", "account");
      item.dataset.address = address;
      const heading = node("div", "", "account-head");
      heading.append(avatar(address), node("h2", name));
      const line = node("div", "", "address-line");
      line.append(node("code", shortAddress(address)), control("Copy", () => run(async () => {
        await copy(address);
        text("notice", "Address copied.");
      }), "cp"), control("Receive", () => run(() => receive(address, name, !!profile, run)), "qr"));
      const panel = node("div");
      panel.hidden = true;
      panel.append(node("p", profile ? "Choose Receive, then Private address to share your private payment address." : "Create a private address to receive from wallets that support private payments."));
      if (!profile) panel.append(control("Create private address", () => run(async () => {
        await api("profiles", { address });
        await loadAccounts(run);
        text("notice", "Private address created. Back up StealthVault\u2019s file before sharing it.");
      })));
      const chip = control(profile ? "\u2713 Private address ready" : "Private address off", () => {
        panel.hidden = !panel.hidden;
        chip.setAttribute("aria-expanded", String(!panel.hidden));
      });
      chip.className = "chip" + (profile ? " on" : "");
      chip.setAttribute("aria-expanded", "false");
      const more = node("details");
      more.append(node("summary", "More"), node("strong", "Full account address"), node("code", address));
      if (profile) more.append(node("strong", "Private payment address"), node("code", profile));
      item.append(heading, line, chip, panel, more);
      list.append(item);
    });
  }

  // countdown.mjs
  var ForegroundCountdown = class {
    constructor() {
      __publicField(this, "remaining", 15e3);
      /** @type {number | undefined} */
      __publicField(this, "previous");
    }
    pause() {
      this.previous = void 0;
    }
    /** @param {number} now @param {boolean} foreground */
    tick(now, foreground) {
      if (!foreground) {
        this.pause();
        return this.remaining;
      }
      if (this.previous !== void 0) {
        const elapsed = now - this.previous;
        if (elapsed > 0 && elapsed < 1e3) this.remaining = Math.max(0, this.remaining - elapsed);
      }
      this.previous = now;
      return this.remaining;
    }
  };

  // review.ts
  var labels = {
    transaction: ["Review transaction", "Approve\u2026", "Don\u2019t approve"],
    message: ["Review the message to sign", "Sign message", "Don\u2019t sign"],
    accounts: ["Share your accounts with your browser wallet?", "Allow", "Don\u2019t allow"],
    scan: ["Find private payments", "Check for payments", "Don\u2019t check"]
  };
  function sameRequest(a, b) {
    return !!b && a.ticket === b.ticket && a.id === b.id && a.digest === b.digest && a.review === b.review;
  }
  var Review = class {
    constructor(accept, refuse2) {
      __publicField(this, "accept", accept);
      __publicField(this, "refuse", refuse2);
      __publicField(this, "current");
      __publicField(this, "armTimer", 0);
      __publicField(this, "frame", 0);
      __publicField(this, "clock");
      this.pointer("approve", (r) => r.kind === "transaction" ? this.count(r) : this.finish(r));
      this.pointer("send-now", (r) => this.finish(r));
      for (const id of ["reject", "cancel"]) button(id).onclick = () => this.decline();
      document.addEventListener("keydown", (e) => {
        if (!this.clock || e.key !== "Escape" && e.key !== "Enter") return;
        e.preventDefault();
        this.decline();
      });
      const focusChanged = () => {
        this.clock?.pause();
        this.disarm();
        if (!this.current || document.hidden || !document.hasFocus()) return;
        this.arm(this.current);
      };
      window.addEventListener("blur", focusChanged);
      window.addEventListener("focus", focusChanged);
      document.addEventListener("visibilitychange", focusChanged);
    }
    pointer(id, fn) {
      const target = button(id);
      let pressed;
      target.addEventListener("pointerdown", (e) => {
        e.preventDefault();
        pressed = e.isTrusted && e.isPrimary && e.button === 0 && !target.disabled ? this.current : void 0;
      });
      target.addEventListener("pointercancel", () => {
        pressed = void 0;
      });
      target.addEventListener("click", (e) => {
        const r = pressed;
        pressed = void 0;
        if (r && r === this.current && e.isTrusted && e.detail > 0 && !target.disabled && !document.hidden && document.hasFocus()) fn(r);
      });
    }
    disarm() {
      clearTimeout(this.armTimer);
      button("approve").disabled = true;
      button("send-now").disabled = true;
    }
    arm(r) {
      const id = this.clock ? "send-now" : "approve";
      requestAnimationFrame(() => requestAnimationFrame(() => {
        if (this.current !== r || document.hidden || id === "send-now" !== !!this.clock) return;
        clearTimeout(this.armTimer);
        this.armTimer = window.setTimeout(() => {
          if (this.current === r && !document.hidden && id === "send-now" === !!this.clock) button(id).disabled = false;
        }, 1e3);
      }));
    }
    clear() {
      this.disarm();
      cancelAnimationFrame(this.frame);
      this.current = void 0;
      this.clock = void 0;
      for (const id of ["transfer", "review", "count-hint", "review-source"]) text(id, "");
      show("review-card", false);
      show("countdown", false);
    }
    open(r) {
      this.clear();
      this.current = r;
      const [title, yes, no] = labels[r.kind] || ["Review request", "Allow", "Don\u2019t allow"];
      text("kind", r.transfer ? "Send money" : title);
      text("approve", r.transfer ? "Send\u2026" : yes);
      text("reject", r.transfer ? "Don\u2019t send" : no);
      text("review-source", r.browser ? "From your browser wallet" : "Pasted request");
      text("review", r.review);
      const details = el("all-details");
      details.open = !r.transfer;
      if (r.transfer) {
        const t = r.transfer;
        const root2 = el("transfer");
        root2.append(node("h2", t.amount, "amount"));
        for (const [label, address] of [["From", t.from], ["To", t.to]]) {
          const line = node("div", "", "who");
          const identity = node("div");
          const account = Array.from(document.querySelectorAll(".account")).find((item) => item.dataset.address === address);
          const name = account?.querySelector("h2")?.textContent;
          if (name) identity.append(node("strong", name));
          identity.append(node("code", "0x" + grouped(address).join(" ")));
          line.append(node("span", label), avatar(address), identity);
          root2.append(line);
        }
        for (const [label, amount] of [["Fee, at most", t.fee], ["Total, at most", t.total]]) {
          const row = node("div", "", "money-row");
          row.append(node("span", label), node("strong", amount));
          root2.append(row);
        }
        for (const warning of t.warnings || []) root2.append(node("p", warning, "banner warn"));
        root2.append(node("p", "\u2713 Checked against the transaction to be signed.", "checked"));
      }
      show("review-card", true);
      this.arm(r);
    }
    decline() {
      const r = this.current;
      if (r) {
        this.clear();
        this.refuse(r);
      }
    }
    finish(r) {
      this.clear();
      this.accept(r);
    }
    count(r) {
      this.disarm();
      this.clock = new ForegroundCountdown();
      show("review-card", false);
      show("countdown", true);
      text("count-title", r.transfer ? "Send " + r.transfer.amount + "?" : "Approve this transaction?");
      text("count-hint", (r.transfer ? "To " + r.transfer.to + ". " : "") + "Approves when the countdown reaches zero. Switching windows pauses the timer.");
      text("send-now", r.transfer ? "Send now" : "Approve now");
      text("seconds", "15");
      el("arc").setAttribute("stroke-dashoffset", "0");
      button("cancel").focus();
      this.arm(r);
      const tick = (now) => {
        if (!this.clock || this.current !== r) return;
        const left = this.clock.tick(now, !document.hidden && document.hasFocus());
        if (left === 0) {
          this.finish(r);
          return;
        }
        text("seconds", String(Math.ceil(left / 1e3)));
        el("arc").setAttribute("stroke-dashoffset", String(100 * (1 - left / 15e3)));
        this.frame = requestAnimationFrame(tick);
      };
      this.frame = requestAnimationFrame(tick);
    }
  };

  // app.ts
  var root = document.documentElement;
  var systemTheme = window.matchMedia("(prefers-color-scheme: dark)");
  function updateSystemTheme() {
    root.dataset.systemTheme = systemTheme.matches ? "dark" : "light";
  }
  updateSystemTheme();
  systemTheme.addEventListener("change", updateSystemTheme);
  function appearance(choice) {
    root.dataset.appearance = choice;
    for (const item of document.querySelectorAll("[data-appearance-choice]")) {
      const selected = item.dataset.appearanceChoice === choice;
      item.setAttribute("aria-pressed", String(selected));
      if (selected) text("appearance-value", item.querySelector("strong").textContent);
    }
  }
  appearance(root.dataset.appearance || "auto");
  for (const item of document.querySelectorAll("[data-appearance-choice]")) {
    item.onclick = () => void action(async () => {
      const previous = root.dataset.appearance;
      const choice = item.dataset.appearanceChoice;
      appearance(choice);
      try {
        await api("appearance", { choice });
      } catch (e) {
        appearance(previous);
        throw e;
      }
    });
  }
  var pages = ["home", "paste", "connection", "queue", "waiting-list", "result", "history", "settings"];
  var page = "home";
  var unlocked = false;
  var missing = false;
  var listening = false;
  var revision = 0;
  var busy = false;
  var polling = false;
  var lockRequested = false;
  var before = 0;
  var listed = [];
  var guardUntil = 0;
  var review = new Review(approve, refuse);
  function error(message = "") {
    text("error", message);
    show("error", !!message);
  }
  function guard() {
    guardUntil = performance.now() + 1e3;
  }
  function guarded(e) {
    const target = e.target instanceof Element && e.target.closest("button, summary");
    return target && !["lock", "cancel", "reject", "close-receive"].includes(target.id) && e.isTrusted && e.detail > 0 && performance.now() < guardUntil;
  }
  document.addEventListener("click", (e) => {
    if (guarded(e)) {
      e.preventDefault();
      e.stopImmediatePropagation();
    }
  }, true);
  function selectPage(next) {
    review.clear();
    page = next;
    listed = [];
    text("listed", "");
    guard();
    for (const name of pages) show(name, name === page);
    const tab = ["history", "settings"].includes(next) ? next : next === "connection" ? "settings" : "home";
    for (const nav of document.querySelectorAll("#tabs button")) {
      if (nav.dataset.page === tab) nav.setAttribute("aria-current", "page");
      else nav.removeAttribute("aria-current");
    }
    document.querySelector("main").scrollTop = 0;
  }
  function outcome(title, hint, value = "", canCopy = false) {
    selectPage("result");
    text("result-label", title);
    text("result-hint", hint);
    text("response", value);
    show("reply", !!value);
    el("reply").open = !!value && !canCopy;
    show("copy-reply", canCopy && !!value);
  }
  function wipe() {
    review.clear();
    closeReceive();
    for (const id of ["password", "confirm", "envelope", "fee", "gas"]) input(id).value = "";
    for (const id of ["location", "addresses", "entries", "response", "result-label", "result-hint", "count-title", "notice", "account-count", "queue-status", "last-contact"]) text(id, "");
    for (const detail of document.querySelectorAll("details")) detail.open = false;
    reveal(false);
    before = 0;
    document.title = "StealthVault";
    selectPage("home");
  }
  function reveal(on) {
    input("password").type = on ? "text" : "password";
    text("reveal", on ? "Hide" : "Show");
    button("reveal").setAttribute("aria-pressed", String(on));
  }
  button("reveal").onclick = () => reveal(input("password").type === "password");
  function updateStatus(s) {
    const wasOpen = unlocked;
    unlocked = s.unlocked;
    listening = s.listening;
    missing = s.missing;
    if (!unlocked && wasOpen) {
      const forceLocked = !el("error").hidden;
      wipe();
      if (forceLocked) error("StealthVault locked to protect its file. Open it and check History before approving again.");
    }
    show("workspace", unlocked);
    show("tabs", unlocked);
    show("locked", !unlocked);
    button("lock").disabled = !unlocked;
    button("connection-light").disabled = !unlocked;
    text("lock-label", unlocked ? "Lock" : "Locked");
    const last = s.lastContact ? new Date(s.lastContact) : void 0;
    const recent = last && Date.now() - last.getTime() < 6e4;
    const connection = !unlocked ? "Locked" : !listening ? "Browser requests off" : recent ? "Connected" : "Waiting for Chrome";
    text("connection-label", connection);
    button("connection-light").className = "pill" + (listening ? recent ? " on" : " wait" : "");
    if (!unlocked) {
      text("greeting", missing ? "Welcome to StealthVault" : "Welcome back");
      text("open-label", missing ? "Create my first account" : "Open");
      for (const id of ["create", "welcome-copy", "rule"]) show(id, missing);
      show("forgot", !missing);
      input("confirm").required = missing;
      input("password").minLength = missing ? s.minPasswordLength : 0;
      if (missing) text("password-minimum", String(s.minPasswordLength));
      if (wasOpen) input("password").focus();
      return;
    }
    text("location", s.vault);
    text("setting-connection", listening ? "On \u203A" : "Off \u203A");
    text("conn-title", connection);
    text("conn-hint", !listening ? "Turn on to register this vault with Google Chrome and accept wallet requests." : "In StealthVault Wallet, choose Get addresses from desktop vault or Review in desktop vault.");
    show("wallet-id-options", !listening);
    show("registered-wallet", !!s.extensionId);
    text("registered-wallet", s.extensionId ? "Registered wallet ID: " + s.extensionId : "");
    text("last-contact", last ? "Last check-in at " + last.toLocaleTimeString() : "");
    show("last-contact", !!last);
    show("share-status", s.sharing);
    button("listen").setAttribute("aria-checked", String(listening));
    show("off-banner", !listening);
    show("wait-banner", listening && !recent);
    text("waiting-hint", s.pending === 1 ? "Open it when you\u2019re ready." : s.pending + " requests to review.");
    show("waiting", s.pending > 0 && page !== "queue" && page !== "waiting-list");
    text("queue-status", "1 of " + s.pending + " waiting");
    document.title = s.pending ? "(" + s.pending + ") StealthVault" : "StealthVault";
  }
  async function refresh(epoch) {
    const s = await api("status");
    if (epoch !== revision) return;
    const wasOpen = unlocked;
    updateStatus(s);
    if (!unlocked) return;
    if (!wasOpen) {
      selectPage("home");
      await loadAccounts(action, () => unlocked && epoch === revision);
    }
    const displayed = review.current;
    if (page !== "queue" || !displayed) return;
    const { requests } = await api("requests");
    if (epoch === revision && review.current === displayed && !sameRequest(displayed, requests[0])) {
      outcome("This request has ended", "Look in your browser wallet for the next step.");
    }
  }
  async function action(fn) {
    if (busy) return;
    busy = true;
    const epoch = ++revision;
    document.body.setAttribute("aria-busy", "true");
    error();
    text("notice", "");
    try {
      await fn();
    } catch (e) {
      error(e instanceof Error ? e.message : String(e));
    }
    try {
      await refresh(epoch);
    } catch (e) {
      if (page === "queue") outcome("Review interrupted", "Open the request again to review it.");
      error(String(e));
    }
    busy = false;
    document.body.setAttribute("aria-busy", "false");
    if (lockRequested) {
      lockRequested = false;
      lock();
    }
  }
  function lock() {
    review.clear();
    if (busy) {
      lockRequested = true;
      return;
    }
    void action(async () => {
      await api("lock", {});
    });
  }
  button("lock").onclick = lock;
  function form(id, fn) {
    el(id).addEventListener("submit", (e) => {
      e.preventDefault();
      void action(fn);
    });
  }
  function click(id, fn) {
    button(id).onclick = () => void action(fn);
  }
  form("unlock-form", async () => {
    const password = input("password").value;
    const confirm = input("confirm").value;
    try {
      if (missing) {
        const minimum = input("password").minLength;
        if (Array.from(password).length < minimum) throw new Error(`Choose at least ${minimum} characters.`);
        if (password !== confirm) throw new Error("Type the same password in both fields.");
      }
      await api("unlock", { password, confirm: missing ? confirm : "", firstAccount: missing });
    } catch (err) {
      input("password").focus();
      if (err instanceof Error && err.message.includes("wrong password")) throw new Error("That password didn\u2019t open StealthVault. Check Caps Lock and try again. If the password is right, try a backup copy.");
      throw err;
    } finally {
      input("password").value = "";
      input("confirm").value = "";
      reveal(false);
    }
  });
  async function openReview() {
    const { requests } = await api("requests");
    if (!requests.length) {
      outcome("No requests waiting", "The request may have ended in your browser wallet.");
      return;
    }
    selectPage("queue");
    show("waiting", false);
    review.open(requests[0]);
  }
  click("open-review", openReview);
  click("first-request", openReview);
  click("see-waiting", async () => {
    const { requests } = await api("requests");
    selectPage("waiting-list");
    listed = requests;
    const root2 = el("listed");
    for (const r of listed) {
      const row = node("div", "", "setting");
      row.append(node("strong", r.transfer?.amount || r.kind), node("span", r.browser ? "Browser request" : "Pasted request"), node("code", r.id));
      root2.append(row);
    }
    if (!listed.length) root2.append(node("p", "No requests waiting."));
    button("refuse-all").disabled = !listed.length;
    button("first-request").disabled = !listed.length;
  });
  click("refuse-all", async () => {
    for (const r of listed) {
      const { requests } = await api("requests");
      if (requests.some((other) => sameRequest(r, other))) await api("reject", { id: r.id, ticket: r.ticket });
    }
    outcome("You said no", "The requests shown were refused. Nothing was signed.");
  });
  form("submit-form", async () => {
    const pasted = el("envelope");
    const submitted = await api("requests", pasted.value);
    pasted.value = "";
    if (submitted.refused) outcome("This request was stopped", submitted.refused, submitted.request.review);
    else await openReview();
  });
  function refuse(r) {
    void action(async () => {
      outcome("Refusing request", "");
      try {
        await api("reject", { id: r.id, ticket: r.ticket });
      } catch (e) {
        outcome("This request has ended", "Check your browser wallet.");
        throw e;
      }
      outcome("You said no", r.browser ? "Your browser wallet has been told. Nothing was signed." : "Nothing was signed.");
    });
  }
  function approve(r) {
    void action(async () => {
      outcome("Completing your request", "");
      try {
        const s = await api("approve", { id: r.id, digest: r.digest, ticket: r.ticket });
        const hint = s.historyId ? "Signed and saved in History. " : "";
        outcome("Approved", hint + (r.browser ? "Continue in your browser wallet." : "Copy the reply into your browser wallet."), s.response, !r.browser);
      } catch (e) {
        outcome("This request was stopped", "Check History before trying again.");
        throw e;
      }
    });
  }
  click("copy-review", async () => {
    await copy(el("review").textContent || "");
    text("notice", "Review copied.");
  });
  click("copy-reply", async () => {
    await copy(el("response").textContent || "");
    text("notice", "Reply copied.");
  });
  click("new-account", async () => {
    await api("accounts", {});
    await loadAccounts(action);
    text("notice", "Account created. Back up StealthVault\u2019s file.");
  });
  function entryRow(entry) {
    const row = node("details", "", "record");
    const head = node("summary");
    const who = node("div", entry.summary);
    who.append(node("small", new Date(entry.signedAt).toLocaleString()));
    head.append(avatar(entry.to), who, node("span", "Approved", "tag"));
    row.append(head, node("p", "From " + shortAddress(entry.from) + " to " + shortAddress(entry.to)), node("p", "Approved and saved on this computer. Check your browser wallet for delivery."), node("strong", "Transaction hash"), node("code", entry.hash), node("pre", entry.review), control("Copy signed reply", () => void action(async () => {
      await copy(entry.response);
      text("notice", "Reply copied.");
    })), node("pre", entry.response));
    return row;
  }
  async function history(older = false) {
    const h = await api(older ? "history?before=" + before : "history");
    const entries = el("entries");
    if (!older) entries.replaceChildren();
    if (!older && !h.entries.length) entries.append(node("p", "No approved transactions yet."));
    for (const entry of h.entries) {
      entries.append(entryRow(entry));
      before = entry.id;
    }
    show("older", h.more);
  }
  click("older", () => history(true));
  async function settings() {
    const s = await api("settings");
    input("gas").value = s.maxGasText;
    input("fee").value = s.maxFeePerGasGwei;
    text("gas-default", "Recommended " + s.recommendedMaxGas);
    text("fee-default", "Recommended " + s.recommendedMaxFeePerGasGwei + " gwei");
  }
  click("listen", async () => {
    const extensionId = input("wallet-id").value.trim();
    const status = await api("listening", { enabled: !listening, extensionId: listening ? "" : extensionId });
    input("wallet-id").value = "";
    updateStatus(status);
  });
  click("stop-sharing", async () => {
    await api("sharing/reset", {});
    text("notice", "The next request for accounts will ask your permission.");
  });
  for (const [id, key] of [["gas", "maxGas"], ["fee", "maxFeePerGasGwei"]]) {
    form(id + "-form", async () => {
      const value = input(id).value;
      if (!/^[1-9][0-9]{0,19}$/.test(value)) throw new Error("Enter a positive whole number.");
      await api("settings", '{"key":' + JSON.stringify(key) + ',"value":' + value + "}");
      await settings();
      text("notice", "Safety limit saved.");
    });
  }
  async function navigate(next) {
    selectPage(next);
    if (next === "paste") {
      text("paste-title", "Paste a request");
      text("paste-help", "In your browser wallet, copy the request you just made.");
    }
    if (next === "home") await loadAccounts(action);
    if (next === "history") await history();
    if (next === "settings") await settings();
  }
  for (const nav of document.querySelectorAll("[data-page]")) {
    nav.onclick = () => void action(() => navigate(nav.dataset.page));
  }
  click("connection-light", () => navigate("connection"));
  click("find-private", async () => {
    await navigate("paste");
    text("paste-title", "Find private payments");
    text("paste-help", "In your browser wallet, copy the private payment scan request. Paste it here to check for payments to your private addresses.");
  });
  async function poll() {
    if (busy || polling) return;
    polling = true;
    const epoch = revision;
    try {
      await refresh(epoch);
    } catch (e) {
      if (epoch === revision) {
        if (page === "queue") outcome("Review interrupted", "Open the request again to review it.");
        error(String(e));
      }
    } finally {
      polling = false;
    }
  }
  for (const type of ["dragover", "drop"]) document.addEventListener(type, (e) => e.preventDefault());
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) void poll();
  });
  void poll();
  window.setInterval(() => {
    if (!document.hidden) void poll();
  }, 900);
})();
