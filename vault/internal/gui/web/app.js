"use strict";
(() => {
  var __defProp = Object.defineProperty;
  var __defNormalProp = (obj, key, value) => key in obj ? __defProp(obj, key, { enumerable: true, configurable: true, writable: true, value }) : obj[key] = value;
  var __publicField = (obj, key, value) => __defNormalProp(obj, typeof key !== "symbol" ? key + "" : key, value);

  // backup-info.mjs
  function folderName(path) {
    if (/^[A-Za-z]:[\\/]$/.test(path)) return path;
    const segments = path.startsWith("/") ? path.split("/") : path.split(/[\\/]/);
    return segments.filter(Boolean).at(-1) || path;
  }
  function backupInfo(backup, now = /* @__PURE__ */ new Date()) {
    const place = folderName(backup?.folder || "");
    const date = backup?.saved ? new Date(backup.saved) : void 0;
    const day = date && (date.toDateString() === now.toDateString() ? "Today" : date.toLocaleDateString(void 0, { dateStyle: "medium" }));
    const time = date?.toLocaleTimeString(void 0, { timeStyle: "short" });
    const saved = day ? "Last saved " + (day === "Today" ? "today" : day) + " at " + time + "." : "";
    if (backup?.error || backup?.outdated) {
      const title = backup.error ? "Backup needs attention" : "Changes need a backup";
      const help = backup.error || "Back up now to save your latest changes.";
      return { place, summary: backup.error ? "Needs attention" : "Changes to save", title, description: [help, saved].filter(Boolean).join(" "), tone: "warn", glyph: "warn" };
    }
    if (date) return { place, summary: place + " \xB7 " + day, title: "Backup is up to date", description: saved, tone: "good", glyph: "ck" };
    return {
      place,
      summary: place ? "Not saved yet" : "Not set up",
      title: "Save an encrypted copy",
      description: place ? "Back up now to save a copy in your chosen folder." : "Choose a USB drive, a synced folder, or another folder. You\u2019ll need your vault password to open the copy.",
      tone: "neutral",
      glyph: "folder"
    };
  }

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

  // asset-rows.mjs
  var usdc = "0x1c7d4b196cb0c7b01d743fbc6116a902379c7238";
  function assetRows(report) {
    const rows = /* @__PURE__ */ new Map();
    const holdings = report.holdings;
    function add(asset, label, decimals, ready) {
      const key = asset.toLowerCase();
      const r = {
        asset: key,
        label,
        decimals,
        ready: ready === void 0 ? void 0 : BigInt(ready),
        privateAmount: holdings?.privateAddresses ? 0n : void 0,
        total: BigInt(ready ?? "0")
      };
      rows.set(key, r);
      return r;
    }
    add("eth", "ETH", 18, report.ethWei);
    add(usdc, "USDC", 6, report.usdcUnits);
    for (const t of holdings?.tokens ?? []) add(t.asset, t.symbol || "ERC-20", t.decimals, t.ready);
    for (const p of holdings?.privateAddresses ?? []) {
      for (const b of p.balances) {
        const row = rows.get(b.asset.toLowerCase()) ?? add(b.asset, "ERC-20");
        const units = BigInt(b.units);
        row.privateAmount = (row.privateAmount ?? 0n) + units;
        row.total += units;
      }
    }
    return [...rows.values()].filter((row) => row.total > 0n);
  }
  function formatHolding(units, row) {
    if (row.decimals === void 0) return units.toString() + " raw units";
    if (row.decimals === 0) return units.toString();
    const digits = units.toString().padStart(row.decimals + 1, "0");
    const fraction = digits.slice(-row.decimals).replace(/0+$/, "");
    return digits.slice(0, -row.decimals) + (fraction ? "." + fraction : "");
  }
  function missingBalanceHint(wallet2, address) {
    if (wallet2?.browserOff) return "Turn on Browser wallet to see balances here.";
    if (!wallet2?.listening) return "Open Browser wallet to set up the connection.";
    if (!wallet2.sharedAccounts?.includes(address)) return "Turn on Browser sharing for this account to see its balance.";
    if (wallet2.accountsToAdd?.includes(address)) return "Add this account in StealthVault Wallet to see its balance.";
    if (wallet2.confirmedAccounts?.includes(address)) return "Waiting for a Sepolia balance from StealthVault Wallet.";
    return "Open StealthVault Wallet to check this account.";
  }

  // holdings.ts
  function privateAmount(row, hasProfile, partial) {
    if (row.privateAmount === void 0) return hasProfile ? "Not reported" : "\u2014";
    if (partial && row.privateAmount === 0n) return "Not reported";
    const value = formatHolding(row.privateAmount, row);
    return partial ? "At least " + value : value;
  }
  function holdingsTable(rows, hasProfile, partial) {
    const table = node("table");
    table.append(node("caption", "Account holdings"));
    const head = table.createTHead().insertRow();
    for (const label of ["Token", "Ready to spend", "In private addresses"]) {
      const th = node("th", label);
      th.scope = "col";
      head.append(th);
    }
    const body = table.createTBody();
    for (const row of rows) {
      const tr = body.insertRow();
      const th = node("th", row.label);
      th.scope = "row";
      if (row.asset !== "eth" && row.asset !== usdc) {
        const contract = node("small", shortAddress(row.asset));
        contract.title = row.asset;
        th.append(contract);
      }
      tr.append(
        th,
        node("td", row.ready !== void 0 ? formatHolding(row.ready, row) : "Not reported"),
        node("td", privateAmount(row, hasProfile, partial))
      );
    }
    return table;
  }
  var rendered = /* @__PURE__ */ new WeakMap();
  function renderHoldings(root2, report, rows, hasProfile) {
    const h = report?.holdings;
    const key = JSON.stringify([report?.ethWei, report?.usdcUnits, h, hasProfile]);
    if (rendered.get(root2) === key) return;
    rendered.set(root2, key);
    const opened = new Set(Array.from(root2.querySelectorAll("details[open]"), (d) => d.dataset.address));
    const focus = root2.contains(document.activeElement) ? document.activeElement?.closest("details")?.dataset.address : void 0;
    root2.replaceChildren();
    if (!report) {
      root2.append(node("p", "Your browser wallet hasn\u2019t reported holdings for this account."));
      return;
    }
    if (rows.length) root2.append(holdingsTable(rows, hasProfile, h?.partial ?? false));
    else root2.append(node("p", "No positive balances reported."));
    if (h?.portfolioAt) root2.append(node("small", "Additional token balances from the wallet portfolio \xB7 " + new Date(h.portfolioAt).toLocaleString()));
    if (h?.partial) root2.append(node("p", "Showing part of a large wallet report. Open your browser wallet for the full list."));
    if (!hasProfile) return;
    root2.append(node("h3", "Private addresses"));
    if (h?.scanBlock !== void 0) root2.append(node("small", "Browser wallet scan through Sepolia block " + h.scanBlock.toLocaleString()));
    if (!h?.privateAddresses?.length) {
      root2.append(node("p", h?.partial ? "See the full private address list in your wallet." : h?.privateAddresses ? "No private addresses found in the reported scan." : "Your browser wallet hasn\u2019t reported a private payment scan for this account."));
      return;
    }
    const byAsset = new Map(rows.map((r) => [r.asset, r]));
    h.privateAddresses.forEach((p, i) => {
      const detail = node("details");
      detail.dataset.address = p.address;
      detail.open = opened.has(p.address);
      const summary = node("summary", "Private address " + (i + 1) + " \xB7 " + shortAddress(p.address));
      const amounts = p.balances.filter((b) => BigInt(b.units) > 0n).map((b) => {
        const row = byAsset.get(b.asset.toLowerCase());
        return formatHolding(BigInt(b.units), row) + " " + row.label;
      });
      detail.append(
        summary,
        node("code", "0x" + grouped(p.address).join(" ")),
        node("p", amounts.join(" \xB7 ") || "No balance at the last balance check."),
        node("small", "Payment announcement at block " + p.block.toLocaleString()),
        node("small", p.balanceAt ? "Balance checked " + new Date(p.balanceAt).toLocaleString() : "Balance check time unavailable")
      );
      root2.append(detail);
      if (focus === p.address) summary.focus({ preventScroll: true });
    });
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
  var backupReady = false;
  function setBackupReady(ready) {
    backupReady = ready;
  }
  async function receive(address, name, hasProfile, run, privateQR = false) {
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
    text("receive-title", backupReady ? "Receive \xB7 " + name : "Back up your vault");
    dialog.showModal();
    async function showAddresses() {
      text("receive-title", "Receive \xB7 " + name);
      if (privateQR || !hasProfile) {
        await load(privateQR);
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
    if (backupReady) {
      await showAddresses();
      return;
    }
    const save = control("Save backup\u2026", () => run(async () => {
      text("receive-notice", "");
      try {
        const b = await api("backup/folder", {});
        if (b.saved && !b.error && !b.outdated && dialog.open) await showAddresses();
      } catch (e) {
        if (dialog.open) text("receive-notice", e instanceof Error ? e.message : "Couldn\u2019t save the backup. Try another folder.");
      }
    }));
    save.className = "primary";
    const actions = node("div", "", "receive-actions");
    const skip = control("Continue without backup", () => run(showAddresses));
    actions.append(save, skip);
    content.replaceChildren(node("p", "Save an encrypted copy so you can recover this account if you lose this computer."), actions);
  }
  function accountName(index) {
    return index === 0 ? "My main account" : "Account " + (index + 1);
  }
  var shared = [];
  var wallet;
  function showBalances() {
    const cards = document.querySelectorAll("[data-balance-address]");
    const totals = /* @__PURE__ */ new Map();
    let known = 0;
    let partial = false;
    for (const card of cards) {
      const address = card.dataset.balanceAddress;
      const balance = wallet?.balances?.[address];
      const amount = card.querySelector("strong");
      const source = card.querySelector("small");
      const rows = balance ? assetRows(balance) : [];
      const details = card.closest("article").querySelector(".account-assets");
      renderHoldings(details, balance, rows, card.dataset.private === "on");
      if (!balance) {
        amount.textContent = "Balance unavailable";
        source.textContent = missingBalanceHint(wallet, address);
        continue;
      }
      known++;
      if (balance.holdings?.partial) partial = true;
      amount.textContent = rows.length ? rows.map((r) => formatHolding(r.total, r) + " " + r.label).join(" \xB7 ") : "No positive balances reported";
      const updated = new Date(balance.seen);
      source.textContent = rows.length + (rows.length === 1 ? " asset" : " assets") + (balance.holdings?.partial ? " in a partial report" : "") + " \xB7 Browser wallet \xB7 " + (Date.now() - updated.getTime() > 9e4 ? "Last check-in " : "Checked in ") + updated.toLocaleString();
      for (const r of rows) {
        const sum = totals.get(r.asset);
        if (!sum) totals.set(r.asset, { ...r });
        else {
          sum.total += r.total;
          if (sum.decimals !== r.decimals) sum.decimals = void 0;
        }
      }
    }
    text("total-assets", Array.from(totals.values(), (r) => formatHolding(r.total, r) + " " + r.label).join(" \xB7 ") || (known ? "No positive balances reported" : ""));
    text("balance-source", known ? "Sepolia \xB7 " + (partial ? "Partial balances for " : "Reported balances for ") + known + " of " + cards.length + " accounts." : "Sepolia balances appear when your browser wallet reports them.");
  }
  function showSharing(status) {
    wallet = status;
    shared = status?.sharedAccounts ?? [];
    showBalances();
    for (const box of document.querySelectorAll("#wallet-accounts input")) box.checked = shared.includes(box.value);
    for (const chip of document.querySelectorAll("[data-share-address]")) {
      const address = chip.dataset.shareAddress;
      const on = shared.includes(address);
      const state = on ? "on" : "off";
      if (chip.dataset.state === state) continue;
      chip.dataset.state = state;
      chip.className = on ? "chip on" : "chip";
      chip.textContent = on ? "Browser sharing: On" : "Browser sharing: Off";
      const panel = el(chip.getAttribute("aria-controls"));
      panel.querySelector("strong").textContent = on ? "You\u2019ve allowed your browser wallet to see this address." : "Share this account\u2019s address?";
      panel.querySelector("p").textContent = on ? "Stopping sharing removes this address from future requests. Your wallet can keep an address you already added." : "Your browser wallet can show the balance. You still approve every payment in StealthVault.";
      const action2 = panel.querySelector("button");
      action2.textContent = on ? "Stop sharing" : "Share with browser wallet";
      action2.className = on ? "" : "primary";
    }
  }
  function accountChoice(address, index, checked) {
    const label = node("label", "", "account-choice");
    const box = node("input");
    box.type = "checkbox";
    box.value = address;
    box.checked = checked;
    const identity = node("span");
    identity.append(node("strong", accountName(index)), node("small", shortAddress(address)));
    label.append(box, avatar(address), identity);
    return label;
  }
  async function loadAccounts(run, active = () => true) {
    const [{ accounts }, { profiles }] = await Promise.all([api("accounts"), api("profiles")]);
    if (!active()) return;
    const list = el("addresses");
    list.replaceChildren();
    el("wallet-accounts").replaceChildren();
    text("account-count", accounts.length === 0 ? "Nothing here yet" : accounts.length === 1 ? "1 account" : accounts.length + " accounts");
    if (!accounts.length) list.append(node("p", "Add an account to receive your first payment."));
    accounts.forEach((address, index) => {
      const name = accountName(index);
      const choice = accountChoice(address, index, shared.includes(address));
      const tick = choice.querySelector("input");
      const setShared = (value) => run(async () => {
        await api("sharing", { address, shared: value });
      });
      tick.onchange = () => {
        const value = tick.checked;
        tick.checked = shared.includes(address);
        setShared(value);
      };
      el("wallet-accounts").append(choice);
      const profile = profiles[address];
      const item = node("article", "", "account");
      item.dataset.address = address;
      const heading = node("div", "", "account-head");
      const identity = node("div");
      identity.append(node("h2", name), node("span", "$0.00 \xB7 Testnet", "account-value"));
      heading.append(avatar(address), identity);
      const line = node("div", "", "address-line");
      const tools = node("div", "", "address-tools");
      const copyAddress = control("", () => run(async () => {
        await copy(address);
        text("notice", "Address copied.");
      }), "cp");
      copyAddress.title = "Copy address";
      copyAddress.setAttribute("aria-label", "Copy address");
      const receiveAddress = control("", () => run(() => receive(address, name, !!profile, run)), "qr");
      receiveAddress.title = "Receive";
      receiveAddress.setAttribute("aria-label", "Receive");
      tools.append(copyAddress, receiveAddress);
      const addressGroup = node("div", "", "address-controls");
      addressGroup.append(node("code", shortAddress(address)), tools);
      const statuses = node("div", "", "account-statuses");
      const sharePanel = node("div", "", "account-panel");
      const privatePanel = node("div", "", "account-panel");
      sharePanel.id = "sharing-" + index;
      privatePanel.id = "private-" + index;
      const shareChip = control("", () => openPanel(sharePanel.hidden ? sharePanel : void 0));
      shareChip.dataset.shareAddress = address;
      shareChip.setAttribute("aria-controls", sharePanel.id);
      const privateChip = control(profile ? "\u2713 Private: On" : "Private: Off", () => openPanel(privatePanel.hidden ? privatePanel : void 0));
      privateChip.className = "chip" + (profile ? " on" : "");
      privateChip.setAttribute("aria-controls", privatePanel.id);
      function openPanel(panel) {
        sharePanel.hidden = panel !== sharePanel;
        privatePanel.hidden = panel !== privatePanel;
        shareChip.setAttribute("aria-expanded", String(!sharePanel.hidden));
        privateChip.setAttribute("aria-expanded", String(!privatePanel.hidden));
      }
      openPanel();
      statuses.append(shareChip, privateChip);
      line.append(addressGroup, statuses);
      sharePanel.append(node("strong"), node("p"), control("", () => run(async () => {
        const allow = !shared.includes(address);
        await api("sharing", { address, shared: allow });
        const returnFocus = sharePanel.contains(document.activeElement);
        openPanel();
        if (returnFocus) shareChip.focus();
        text("notice", allow ? name + " is shared with your browser wallet." : "Stopped sharing " + name + ".");
      })));
      privatePanel.append(
        node("strong", profile ? "Private receiving is on." : "Set up private receiving?"),
        node("p", profile ? "Show your private address to someone paying you from a supported wallet." : "Create a private address to receive payments from wallets that support private payments.")
      );
      if (profile) {
        privatePanel.append(control("Receive privately", () => run(() => receive(address, name, true, run, true))));
      } else {
        const create = control("Turn on private receiving", () => run(async () => {
          await api("profiles", { address });
          await loadAccounts(run);
          text("notice", "Private address created. Back up StealthVault\u2019s file before sharing it.");
        }));
        create.className = "primary";
        privatePanel.append(create);
      }
      const more = node("details");
      const summary = node("summary", "More");
      more.ontoggle = () => {
        summary.textContent = more.open ? "Less" : "More";
      };
      more.className = "account-more";
      more.append(summary, node("div", "", "account-assets"));
      const holdings = node("div", "", "holdings");
      holdings.dataset.balanceAddress = address;
      holdings.dataset.private = profile ? "on" : "off";
      holdings.append(node("strong"), node("small"));
      item.append(heading, holdings, line, sharePanel, privatePanel, more);
      list.append(item);
    });
    showSharing(wallet);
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
    payment: ["Review private payment", "Approve payment\u2026", "Don\u2019t send"],
    transaction: ["Review transaction", "Approve\u2026", "Don\u2019t approve"],
    message: ["Review the message to sign", "Sign message", "Don\u2019t sign"],
    accounts: ["Let your browser wallet see these accounts?", "Allow", "Not now"],
    viewing: ["Let this wallet find private payments?", "Allow viewing access", "Not now"],
    scan: ["Find private payments", "Check for payments", "Don\u2019t check"]
  };
  function sameRequest(a, b) {
    return !!b && a.ticket === b.ticket && a.id === b.id && a.digest === b.digest && a.review === b.review;
  }
  function detailGroup(title, fields) {
    const section = node("section", "", "review-details");
    const list = node("dl");
    for (const field of fields) {
      const value = node("dd", field.value);
      if (field.hint) value.append(node("small", field.hint));
      list.append(node("dt", field.label), value);
    }
    section.append(node("h2", title), list);
    return section;
  }
  var Review = class {
    constructor(accept, refuse2) {
      __publicField(this, "accept", accept);
      __publicField(this, "refuse", refuse2);
      __publicField(this, "current");
      __publicField(this, "armTimer", 0);
      __publicField(this, "frame", 0);
      __publicField(this, "clock");
      this.pointer("approve", (r) => r.kind === "transaction" || r.kind === "payment" ? this.count(r) : this.finish(r));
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
      for (const id of ["transfer", "review", "review-sections", "count-hint", "review-source", "review-accounts", "share-number"]) text(id, "");
      show("review-card", false);
      show("countdown", false);
    }
    open(r) {
      this.clear();
      this.current = r;
      const [title, yes, no] = labels[r.kind] || ["Review request", "Allow", "Don\u2019t allow"];
      const send = r.kind === "transaction" && r.transfer && !r.transfer.contract;
      text("kind", send ? "Send money" : title);
      text("approve", send ? "Send\u2026" : yes);
      text("reject", send ? "Don\u2019t send" : no);
      text("review-source", r.browser ? "From your browser wallet" : "Pasted request");
      const fullReview = r.kind === "payment" || !r.transfer && !r.viewing && r.kind !== "accounts";
      text("review", fullReview ? r.review : "");
      show("review", fullReview);
      const details = el("all-details");
      const sharing = r.kind === "accounts";
      show("share-review", sharing);
      show("share-more", sharing);
      show("all-details", !sharing && !r.viewing);
      show("review-source", !sharing);
      el("share-details").open = false;
      if (sharing) {
        for (const [index, address] of (r.accounts || []).entries()) el("review-accounts").append(accountChoice(address, index, true));
        text("share-number", "Request " + r.id + " \xB7 from StealthVault Wallet in Chrome");
      }
      details.open = !r.transfer && !sharing;
      if (r.viewing) {
        el("transfer").append(node("p", "The extension will store a viewing key for this account. It can recognize past and future private payments while StealthVault is closed. Spending still requires your approval here."), detailGroup("Confirm the wallet", r.viewing));
      }
      if (r.transfer) {
        const t = r.transfer;
        const root2 = el("transfer");
        root2.append(node("h2", t.amount, "amount"));
        const who = [];
        for (const [label, address] of [["From", t.from], [r.kind === "payment" ? "One-time recipient" : t.contract ? "Contract" : "To", t.to]]) {
          const line = node("div", "", "who");
          const identity = node("div");
          const account = Array.from(document.querySelectorAll(".account")).find((item) => item.dataset.address === address);
          const name = account?.querySelector("h2")?.textContent;
          if (name) identity.append(node("strong", name));
          const fullAddress = "0x" + grouped(address).join(" ");
          identity.append(node("code", fullAddress));
          who.push({ label, value: fullAddress, hint: name });
          line.append(node("span", label), avatar(address), identity);
          root2.append(line);
        }
        if (t.operation?.length) root2.append(detailGroup("What you\u2019re approving", t.operation));
        el("review-sections").append(detailGroup("Who", who), detailGroup("Money", t.money), detailGroup("Technical", t.technical));
        for (const [label, amount] of [["Fee, at most", t.fee], [r.kind === "payment" || t.contract ? "ETH total, at most" : "Total, at most", t.total]]) {
          const row = node("div", "", "money-row");
          row.append(node("span", label), node("strong", amount));
          root2.append(row);
        }
        for (const warning of t.warnings || []) root2.append(node("p", warning, "banner warn"));
        root2.append(node("p", r.kind === "payment" ? "\u2713 Every transaction was checked against this payment." : "\u2713 Checked against the transaction to be signed.", "checked"));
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
      const accounts = r.kind === "accounts" ? Array.from(document.querySelectorAll("#review-accounts input:checked"), (box) => box.value) : void 0;
      this.clear();
      this.accept(r, accounts);
    }
    count(r) {
      this.disarm();
      this.clock = new ForegroundCountdown();
      show("review-card", false);
      show("countdown", true);
      const send = r.kind === "transaction" && r.transfer && !r.transfer.contract;
      text("count-title", r.kind === "payment" ? "Send " + r.transfer.amount + " privately?" : send ? "Send " + r.transfer.amount + "?" : "Approve this transaction?");
      text("count-hint", (r.transfer ? "To " + r.transfer.to + ". " : "") + "Approves when the countdown reaches zero. Switching windows pauses the timer.");
      text("send-now", send ? "Send now" : "Approve now");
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
  var pages = ["home", "private-payments", "paste", "connection", "queue", "waiting-list", "result", "history", "settings", "backup"];
  var page = "home";
  var unlocked = false;
  var missing = false;
  var browserOff = false;
  var backupParent = "settings";
  var origin = "home";
  var originScroll = 0;
  var originFocus = null;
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
    const parent = next === "connection" ? origin : next;
    const tab = parent === "backup" ? "settings" : parent === "history" || parent === "settings" ? parent : "home";
    for (const nav of document.querySelectorAll("#tabs button")) {
      if (nav.dataset.page === tab) nav.setAttribute("aria-current", "page");
      else nav.removeAttribute("aria-current");
    }
    document.querySelector("main").scrollTop = 0;
  }
  function outcome(title, hint, value = "") {
    selectPage("result");
    text("result-label", title);
    text("result-hint", hint);
    text("response", value);
    show("reply", !!value);
    el("reply").open = false;
    show("copy-reply", !!value);
  }
  function wipe() {
    review.clear();
    closeReceive();
    for (const id of ["password", "confirm", "envelope", "fee", "gas"]) input(id).value = "";
    for (const id of ["location", "backup-file", "backup-place", "backup-summary", "backup-status", "backup-description", "total-assets", "balance-source", "addresses", "entries", "response", "result-label", "result-hint", "count-title", "notice", "account-count", "queue-status", "last-contact", "registered-wallet", "setup-reason", "scan-report"]) text(id, "");
    for (const detail of document.querySelectorAll("details")) detail.open = false;
    reveal(false);
    before = 0;
    el("wallet-accounts").replaceChildren();
    showSharing();
    input("wallet-id").value = "";
    show("setup-form", false);
    originFocus = null;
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
    browserOff = s.browserOff;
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
    text("lock-label", unlocked ? "Lock" : "Locked");
    const last = s.lastContact ? new Date(s.lastContact) : void 0;
    const recent = last && Date.now() - last.getTime() < 6e4;
    const setup = unlocked && !browserOff && !s.listening;
    const connection = !unlocked ? "Unlock to approve" : browserOff ? "Browser wallet: Off" : setup ? "Set up browser wallet" : recent ? "Browser wallet: On" : "Open Chrome";
    text("connection-label", connection);
    button("connection-light").className = "pill" + (setup || s.listening && !recent ? " wait" : s.listening ? " on" : "");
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
    const state = browserOff ? "Off" : "On";
    text("setting-connection", state);
    text("switch-label", "Browser wallet: " + state);
    text("switch-hint", browserOff ? "Your browser wallet can\u2019t send payments here. Turn on to use it." : "Chrome can send you payments to approve. You approve each one here.");
    button("listen").setAttribute("aria-checked", String(!browserOff));
    show("off-banner", browserOff);
    show("wallet-setup", setup);
    text("setup-reason", setup ? s.setupError || "Set up StealthVault Wallet in Chrome on this computer." : "");
    if (setup) show("setup-form", true);
    show("chrome-help", s.listening && !recent);
    show("registered-wallet", !!s.extensionId);
    text("registered-wallet", s.extensionId ? "Registered wallet ID: " + s.extensionId : "");
    text("last-contact", last ? "Last seen " + last.toLocaleString() : "No check-in yet.");
    showSharing(s);
    const reportedBlocks = Object.values(s.balances ?? {}).flatMap((balance) => balance.holdings?.scanBlock ?? []);
    text("scan-report", reportedBlocks.length ? "Latest scan block reported by your browser wallet: " + Math.max(...reportedBlocks).toLocaleString() + "." : "Your browser wallet hasn\u2019t reported a completed scan here yet.");
    const b = s.backup;
    const configured = !!b?.folder;
    setBackupReady(!!b?.saved && !b.outdated && !b.error);
    show("backup-warning", !b?.saved || !!b.outdated || !!b.error);
    text("backup-warning-text", b?.error ? "Your backup needs attention." : b?.outdated ? "Recent changes still need a backup." : "Save a backup before receiving money.");
    const info = backupInfo(b);
    text("backup-summary", info.summary);
    el("backup-summary").dataset.tone = info.tone;
    text("backup-status", info.title);
    text("backup-description", info.description);
    el("backup-state").dataset.tone = info.tone;
    el("backup-glyph").setAttribute("href", "#i-" + info.glyph);
    text("backup-place", info.place);
    const file = b?.file || "";
    if (el("backup-file").textContent !== file) text("backup-file", file);
    show("backup-config", configured);
    input("backup-auto").checked = !!b?.automatic;
    show("backup-folder", !configured);
    show("backup-save", configured);
    show("queue-status", s.pending >= 2);
    show("see-waiting", s.pending >= 2);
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
  async function openWaitingList() {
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
  }
  click("see-waiting", openWaitingList);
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
    if (submitted.refused) outcome("This request was stopped", submitted.refused);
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
      if (r.kind === "accounts") {
        outcome("No accounts shared", "You can share accounts later from Browser wallet.");
        return;
      }
      outcome("You said no", r.browser ? "Your browser wallet has been told. Nothing was signed." : "Nothing was signed.");
    });
  }
  function approve(r, accounts) {
    void action(async () => {
      outcome("Completing your request", "");
      try {
        const s = await api("approve", { id: r.id, digest: r.digest, ticket: r.ticket, accounts });
        if (r.kind === "accounts") {
          outcome(accounts?.length ? "Account sharing saved" : "No accounts shared", "You can change your selection in Browser wallet.");
          return;
        }
        if (r.kind === "viewing") {
          outcome("Viewing access approved", "Return to the extension to see scanning status.");
          return;
        }
        const hint = s.historyId ? "Signed and saved in History. " : "";
        outcome(r.kind === "payment" ? "Payment approved" : r.kind === "transaction" ? "Transaction signed" : "Approved", hint + (r.browser ? "Continue in your browser wallet." : "Copy the reply into your browser wallet."), r.browser ? "" : s.response);
      } catch (e) {
        outcome("This request was stopped", "Check History before trying again.");
        throw e;
      }
    });
  }
  click("copy-share-review", async () => {
    if (!review.current) return;
    await copy(review.current.review);
    text("notice", "Review copied.");
  });
  click("copy-review", async () => {
    if (!review.current) return;
    await copy(review.current.review);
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
    row.append(head, node("p", "From " + shortAddress(entry.from) + " to " + shortAddress(entry.to)), node("p", "Approved and saved on this computer. Check your browser wallet for delivery."), node("strong", "Transaction hash"), node("code", entry.hash), control("Copy signed reply", () => void action(async () => {
      await copy(entry.response);
      text("notice", "Reply copied.");
    })));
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
  async function chooseBackupFolder() {
    await api("backup/folder", {});
  }
  click("backup-folder", chooseBackupFolder);
  click("backup-change", chooseBackupFolder);
  click("backup-save", async () => {
    await api("backup/save", {});
    text("notice", "Encrypted backup is up to date.");
  });
  input("backup-auto").onchange = () => void action(async () => {
    await api("backup/automatic", { enabled: input("backup-auto").checked });
  });
  async function settings() {
    const s = await api("settings");
    input("gas").value = s.maxGasText;
    input("fee").value = s.maxFeePerGasGwei;
    const recommended = s.maxGasText === String(s.recommendedMaxGas) && s.maxFeePerGasGwei === s.recommendedMaxFeePerGasGwei;
    text("fee-summary", recommended ? "Recommended" : "Custom");
    text("gas-default", "Recommended " + s.recommendedMaxGas.toLocaleString());
    text("fee-default", "Recommended " + s.recommendedMaxFeePerGasGwei + " gwei");
  }
  async function changeListening(enabled, repair = false, releaseWallet = false) {
    const extensionId = repair && !releaseWallet ? input("wallet-id").value.trim() : "";
    updateStatus(await api("listening", { enabled, extensionId, repair, releaseWallet }));
    input("wallet-id").value = "";
    show("setup-form", false);
  }
  click("listen", () => changeListening(browserOff));
  click("turn-on", () => changeListening(true));
  click("setup-again", async () => {
    show("setup-form", true);
    button("connect-release-wallet").focus();
  });
  click("connect-release-wallet", () => changeListening(true, true, true));
  click("setup-wallet", () => changeListening(true, true));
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
    if (next === "connection" && page !== "connection") {
      origin = page;
      originScroll = document.querySelector("main").scrollTop;
      originFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    }
    if (next === "backup") {
      backupParent = page === "home" ? "home" : "settings";
      text("backup-parent", backupParent === "home" ? "Home" : "Settings");
    }
    selectPage(next);
    if (next === "backup") el("backup-title").focus();
    if (next === "connection") button("wallet-back").focus();
    if (next === "private-payments") el("private-title").focus();
    if (next === "paste") {
      show("scan-back", false);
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
  click("connection-light", async () => {
    if (unlocked) await navigate("connection");
    else input("password").focus();
  });
  async function backFromWallet() {
    if (origin === "queue") await openReview();
    else if (origin === "waiting-list") await openWaitingList();
    else selectPage(origin);
    document.querySelector("main").scrollTop = originScroll;
    originFocus?.focus({ preventScroll: true });
  }
  click("wallet-back", backFromWallet);
  async function backFromBackup() {
    await navigate(backupParent);
    if (backupParent === "settings") button("settings-backup").focus();
    else if (!el("backup-warning").hidden) button("home-backup").focus();
    else document.querySelector('#tabs [data-page="home"]').focus();
  }
  click("backup-back", backFromBackup);
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Escape") return;
    if (page === "connection") {
      e.preventDefault();
      void action(backFromWallet);
    }
    if (page === "backup") {
      e.preventDefault();
      void action(backFromBackup);
    }
  });
  click("find-private", () => navigate("private-payments"));
  click("paste-scan", async () => {
    await navigate("paste");
    show("scan-back", true);
    text("paste-title", "Paste a scan request");
    text("paste-help", "Paste the scan request you copied from your browser wallet to check its announcements in StealthVault.");
    el("envelope").focus();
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
