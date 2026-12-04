"use strict";
(() => {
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

  // app.ts
  var el = (id) => document.getElementById(id);
  var input = (id) => el(id);
  var button = (id) => el(id);
  var show = (id, visible) => {
    el(id).hidden = !visible;
  };
  var text = (id, value) => {
    el(id).textContent = value;
  };
  function node(tag, value) {
    const item = document.createElement(tag);
    item.textContent = value;
    return item;
  }
  var pages = ["queue", "accounts", "history", "settings"];
  var page = "queue";
  var unlocked = false;
  var listening = false;
  var busy = false;
  var revision = 0;
  var before = 0;
  var current;
  var timer = 0;
  var armed = false;
  var pressed;
  var pendingCount = 0;
  function error(message = "") {
    text("error", message);
    show("error", !!message);
  }
  function result(label, value) {
    text("result-label", label);
    text("response", value);
    show("result", !!value);
  }
  function resetApproval() {
    clearTimeout(timer);
    pressed = void 0;
    armed = false;
    button("approve").disabled = true;
  }
  function armAfterPaint(request) {
    if (document.hidden || page !== "queue") return;
    requestAnimationFrame(() => requestAnimationFrame(() => {
      if (current !== request || document.hidden || page !== "queue") return;
      timer = window.setTimeout(() => {
        if (current !== request || document.hidden || page !== "queue") return;
        armed = true;
        button("approve").disabled = false;
      }, 1e3);
    }));
  }
  function drawReview(request) {
    if (current && request && current.ticket === request.ticket && current.id === request.id && current.digest === request.digest && current.review === request.review) return;
    resetApproval();
    current = request;
    text("review", request?.review || "");
    show("review-card", !!request);
    if (!request) return;
    const names = { transaction: "Review transaction", message: "Review message", accounts: "Share accounts", scan: "Review stealth scan" };
    text("kind", (names[request.kind] || "Review request") + (request.browser ? " \xB7 WalletChan" : " \xB7 Pasted"));
    armAfterPaint(request);
  }
  function selectPage(next) {
    page = next;
    drawReview();
    for (const name of pages) show(name, name === next);
    for (const item of document.querySelectorAll("[data-page]")) {
      if (item.dataset.page === next) item.setAttribute("aria-current", "page");
      else item.removeAttribute("aria-current");
    }
  }
  function status(s) {
    const wasOpen = unlocked;
    unlocked = s.unlocked;
    listening = s.listening;
    show("workspace", unlocked);
    show("locked", !unlocked);
    show("lock", unlocked);
    text("location", s.vault);
    text("count", String(s.pending));
    text("listen", listening ? "Turn listening off" : "Turn listening on");
    if (!unlocked && wasOpen) {
      drawReview();
      result("", "");
      for (const id of ["envelope", "password", "confirm", "fee", "gas"]) input(id).value = "";
      for (const id of ["addresses", "entries", "notice"]) text(id, "");
      el("create").open = false;
      before = 0;
      pendingCount = 0;
      document.title = "StealthVault";
      selectPage("queue");
      input("password").focus();
    }
    if (unlocked && !wasOpen) selectPage("queue");
  }
  async function refresh(epoch) {
    const state = await api("status");
    if (epoch !== revision) return;
    status(state);
    if (!unlocked) return;
    if (state.pending > pendingCount && page !== "queue") text("notice", "A request is waiting in Requests.");
    pendingCount = state.pending;
    document.title = state.pending ? "(" + state.pending + ") StealthVault" : "StealthVault";
    if (page !== "queue") return;
    const { requests } = await api("requests");
    if (epoch !== revision) return;
    text("queue-status", requests.length ? "Reviewing request 1 of " + requests.length : "No requests waiting.");
    drawReview(requests[0]);
  }
  async function action(fn) {
    if (busy) return;
    busy = true;
    document.body.setAttribute("aria-busy", "true");
    const epoch = ++revision;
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
      drawReview();
      error(String(e));
    }
    busy = false;
    document.body.setAttribute("aria-busy", "false");
  }
  function form(id, fn) {
    el(id).addEventListener("submit", (event) => {
      event.preventDefault();
      void action(fn);
    });
  }
  function click(id, fn) {
    el(id).onclick = () => void action(fn);
  }
  form("unlock-form", async () => {
    const body = { password: input("password").value, confirm: el("create").open ? input("confirm").value : "" };
    input("password").value = "";
    input("confirm").value = "";
    await api("unlock", body);
  });
  click("lock", async () => {
    await api("lock", {});
  });
  form("submit-form", async () => {
    const pasted = el("envelope");
    const submitted = await api("requests", pasted.value);
    pasted.value = "";
    if (submitted.refused) result("Request refused", submitted.request.review + "\n\n" + submitted.refused);
  });
  click("reject", async () => {
    if (!current) return;
    await api("reject", { id: current.id, ticket: current.ticket });
    drawReview();
  });
  var approve = button("approve");
  approve.addEventListener("pointerdown", (e) => {
    e.preventDefault();
    pressed = e.isTrusted && e.isPrimary && e.button === 0 && armed ? current : void 0;
  });
  approve.addEventListener("pointercancel", () => {
    pressed = void 0;
  });
  approve.addEventListener("click", (e) => {
    const reviewed = pressed;
    pressed = void 0;
    if (!e.isTrusted || e.detail === 0 || !reviewed || reviewed !== current || !armed || busy) return;
    void action(async () => {
      drawReview();
      const signed = await api("approve", { id: reviewed.id, digest: reviewed.digest, ticket: reviewed.ticket });
      result(signed.historyId ? "Recorded transaction \xB7 " + signed.historyId : "Approved response", signed.response);
    });
  });
  document.addEventListener("visibilitychange", () => {
    drawReview();
    if (!document.hidden) void poll();
  });
  el("dismiss").onclick = () => result("", "");
  async function accounts() {
    const { accounts: addresses } = await api("accounts");
    const { profiles } = await api("profiles");
    const list = el("addresses");
    list.replaceChildren();
    if (!addresses.length) list.append(node("p", "This vault has no accounts."));
    for (const address of addresses) {
      const item = document.createElement("article");
      item.append(node("code", address));
      if (profiles[address]) {
        item.append(node("h2", "Stealth meta-address"), node("code", profiles[address]));
      } else {
        const create = node("button", "Create stealth profile");
        create.onclick = () => void action(async () => {
          await api("profiles", { address });
          await accounts();
          text("notice", "Back up the vault file before sharing the new meta-address.");
        });
        item.append(create);
      }
      list.append(item);
    }
  }
  click("new-account", async () => {
    await api("accounts", {});
    await accounts();
  });
  function entryRow(entry) {
    const row = document.createElement("details");
    row.className = "panel";
    row.append(node("summary", entry.summary + " \xB7 " + entry.signedAt), node("p", entry.hash), node("pre", entry.review), node("h2", "Signed response"), node("pre", entry.response));
    return row;
  }
  async function history(older = false) {
    const data = await api(older ? "history?before=" + before : "history");
    const entries = el("entries");
    if (!older) entries.replaceChildren();
    if (!older && !data.entries.length) entries.append(node("p", "No signed transactions."));
    for (const entry of data.entries) {
      entries.append(entryRow(entry));
      before = entry.id;
    }
    show("older", data.more);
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
    await api("listening", { enabled: !listening });
  });
  for (const [id, key] of [["gas", "maxGas"], ["fee", "maxFeePerGasGwei"]]) {
    form(id + "-form", async () => {
      const value = input(id).value;
      if (!/^[1-9][0-9]{0,19}$/.test(value)) throw new Error("Enter a positive whole number.");
      await api("settings", '{"key":' + JSON.stringify(key) + ',"value":' + value + "}");
      await settings();
      text("notice", "Signing limit saved.");
    });
  }
  for (const nav of document.querySelectorAll("[data-page]")) {
    nav.onclick = () => void action(async () => {
      selectPage(nav.dataset.page);
      if (page === "accounts") await accounts();
      if (page === "history") await history();
      if (page === "settings") await settings();
    });
  }
  var polling = false;
  async function poll() {
    if (busy || polling) return;
    polling = true;
    const epoch = revision;
    try {
      await refresh(epoch);
    } catch (e) {
      if (epoch === revision) {
        drawReview();
        error(String(e));
      }
    } finally {
      polling = false;
    }
  }
  for (const type of ["dragover", "drop"]) document.addEventListener(type, (e) => e.preventDefault());
  selectPage("queue");
  void poll();
  window.setInterval(() => {
    if (!document.hidden) void poll();
  }, 900);
})();
