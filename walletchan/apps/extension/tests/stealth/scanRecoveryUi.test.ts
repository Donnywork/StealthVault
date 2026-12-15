import assert from "node:assert/strict";
import test from "node:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Hex } from "viem";
import { decodeStealthState, editDesktopScan } from "../../src/chrome/stealth/repository";
import { walletStateView, type StealthSession } from "../../src/chrome/stealth/session";
import { Network } from "../../src/components/Stealth/Network";
import { Registration } from "../../src/components/Stealth/Registration";
import { Scan } from "../../src/components/Stealth/Scan";
import { completedScanMessage } from "../../src/components/Stealth/model";
import { SEPOLIA_ETHERSCAN_URL } from "../../src/constants/externalUrls";
import type { Wallet, WalletState } from "../../src/components/Stealth/useStealthWallet";
import { ThemeProvider } from "../../src/theme";

test("scan feedback distinguishes an empty finalized range from a start still awaiting finality", () => {
  const start = 12_254_200, head = 12_254_211, announcement = 12_254_216;
  const scanned = completedScanMessage(head, start, false);
  assert(scanned.includes(start.toLocaleString()) && scanned.includes(head.toLocaleString()));
  assert.match(scanned, /No stealth announcements to copy/);
  const waiting = completedScanMessage(head, announcement, false);
  assert(waiting.includes(head.toLocaleString()) && waiting.includes(announcement.toLocaleString()));
  assert.match(waiting, /next block to scan/);
  assert.doesNotMatch(waiting, /Scanned finalized|No stealth announcements/);
  assert.match(completedScanMessage(announcement, start, true), /StealthVault response applied/);
});

test("reopening scan restores the saved request and resumes a consumed batch from its cursor", () => {
  const storage = decodeStealthState(undefined);
  const state = editDesktopScan(storage, "0x1111111111111111111111111111111111111111");
  const cursor = { nextBlock: 6000001, endBlock: 6001000, afterLogIndex: -1, endHash: ("0x" + "ab".repeat(32)) as Hex };
  const request = { id: "batch", envelope: "saved-scan-envelope", throughBlock: 6000100 };
  state.pendingScan = { ...request, rows: [], startCursor: cursor, nextCursor: cursor, endBlock: cursor.endBlock, endHash: cursor.endHash };
  const address = "0x1111111111111111111111111111111111111111";
  const view = (type: "localVault" | "privateKey") => walletStateView({
    account: { type, id: "test" }, address, state: storage, auth: { binding: "test" },
  } as StealthSession);
  const render = () => renderToStaticMarkup(createElement(ThemeProvider, {
    fixedThemeId: "midnight",
    children: createElement(Scan, { state: view("localVault"), wallet: { busy: false } as Wallet }),
  }));
  assert.deepEqual(view("localVault").pendingScan, request);
  assert.equal(view("privateKey").pendingScan, null);
  const pending = render();
  assert.doesNotMatch(pending, /Use the terminal|saved-scan-envelope|Copy scan request/);
  assert(pending.includes("Apply matches"));
  assert(!pending.includes("Scan now"));

  state.pendingScan = null;
  state.cursor = cursor;
  state.scanMode = "history";
  const interrupted = render();
  assert(interrupted.includes("Continue scan"));
  assert(interrupted.includes(cursor.nextBlock.toLocaleString()) && interrupted.includes(cursor.endBlock.toLocaleString()));
  assert(!interrupted.includes("Apply matches"));
  assert.equal(view("privateKey").hasMoreScanBlocks, false);
  delete state.scanMode;
  assert(!render().includes("Continue scan"));
  state.cursor = { ...cursor, recent: { floorBlock: 6000000, latestBlock: 6001010, rangeSize: 64 } };
  assert(render().includes("Scanning newest first"));
  state.cursor = null;
  const initial = render();
  assert(initial.includes("Scan now") && initial.includes("past 7 days"));
  const [normal, advanced] = initial.split("<details");
  assert(!/First scan block|Start at a specific block|Search full history/.test(normal));
  assert(advanced.includes("Search older payments") && advanced.includes("Search full history"));
  assert(advanced.includes("block where the Sepolia announcement contract was deployed"));
  assert(advanced.includes('placeholder="Enter a Sepolia block number"'));
  assert.match(advanced, /<input\b[^>]*\bvalue=""/);
  const explorerLink = advanced.match(/<a\b[^>]*>View latest blocks on Sepolia Etherscan/);
  assert(explorerLink);
  assert(explorerLink[0].includes(`href="${SEPOLIA_ETHERSCAN_URL}/blocks"`));
  assert(explorerLink[0].includes('target="_blank"'));
  state.checkpoint = 12_254_211;
  assert(render().includes(`Last scan reached finalized Sepolia block ${state.checkpoint.toLocaleString()}`));
  const config = renderToStaticMarkup(createElement(ThemeProvider, { fixedThemeId: "midnight",
    children: createElement(Network, {state: view("localVault"), wallet: {busy: false} as Wallet}) }));
  assert(config.includes("Sepolia RPC URL") && !config.includes("First scan block"));
  assert.match(config, /<input\b[^>]*type="password"/);
  assert.match(config, /aria-label="Show RPC URL"/);
});

test("scan and registration keep viewing access manageable offline and report real check status", () => {
  const state: WalletState = {
    enabled: false, checkpoint: null, rpcUrl: "", startBlock: null, matches: [], pendingSends: [], withdrawals: [],
    walletScan: { meta: "registered", checkpoint: null },
  };
  const wallet = { busy: true } as Wallet;
  const render = (children: ReturnType<typeof createElement>) =>
    renderToStaticMarkup(createElement(ThemeProvider, { fixedThemeId: "midnight", children }));
  const scan = () => render(createElement(Scan, { wallet, state }));
  const offline = scan();
  assert.match(offline, /Browser scanning is paused/);
  assert.match(offline, /<button(?![^>]*disabled)[^>]*>Turn off browser scanning/);
  assert.doesNotMatch(offline, /Scan now|Check now|addresses found/);
  const receive = render(createElement(Registration, { owner: "0x1", wallet, state, submitting: false, recovery: null, onPrepared() {} }));
  assert.match(receive, /Let this wallet scan for private payments/);
  state.enabled = true;
  assert.match(scan(), /Waiting for the first seven-day scan/);
  assert.match(scan(), /<button(?![^>]*disabled)[^>]*>Pause scan/);
  state.walletScan!.issue = "check";
  assert.match(scan(), /The last check failed/);
  state.walletScan!.checkedAt = 100;
  assert.match(scan(), /Last successful check/);
  state.walletScan!.issue = "registration";
  assert.match(scan(), /Registration changed/);
  state.walletScan = undefined;
  state.pairing = { code: "1234 ABCD 5678", waitingForDesktop: true, expires: Date.now() + 60_000 };
  assert.match(scan(), /1234 ABCD 5678/);
  assert.match(scan(), /Cancel setup/);
});

test("terminal mode defaults off, persists for reopened views and updates other open views", async () => {
  const { observeTerminalMode, saveTerminalMode } = await import("../../src/components/Stealth/terminalMode");
  const storage: Record<string, unknown> = {};
  const listeners = new Set<(changes: Record<string, chrome.storage.StorageChange>, area: string) => void>();
  const previous = Object.getOwnPropertyDescriptor(globalThis, "chrome");
  Object.defineProperty(globalThis, "chrome", { configurable: true, value: { storage: {
    local: {
      get: async () => ({ ...storage }),
      set: async (changes: Record<string, unknown>) => {
        Object.assign(storage, changes);
        for (const [key, newValue] of Object.entries(changes))
          listeners.forEach(listener => listener({ [key]: { newValue } }, "local"));
      },
    },
    onChanged: {
      addListener: (callback: Parameters<typeof listeners.add>[0]) => listeners.add(callback),
      removeListener: (callback: Parameters<typeof listeners.delete>[0]) => listeners.delete(callback),
    },
  } } });
  try {
    const first: boolean[] = [], other: boolean[] = [];
    const closeFirst = observeTerminalMode(value => first.push(value));
    await Promise.resolve();
    assert.deepEqual(first, [false]);
    await saveTerminalMode(true);
    const closeOther = observeTerminalMode(value => other.push(value));
    await Promise.resolve();
    assert.deepEqual(other, [true]);
    await saveTerminalMode(false);
    assert.deepEqual(first, [false, true, false]);
    assert.deepEqual(other, [true, false]);
    closeFirst?.();
    closeOther?.();
    assert.equal(listeners.size, 0);
  } finally {
    if (previous) Object.defineProperty(globalThis, "chrome", previous);
    else Reflect.deleteProperty(globalThis, "chrome");
  }
});

test("Security and Settings search open the terminal preference page", async () => {
  const { filterLeaves, renderLeafRow, LEAF_ENTRIES } = await import("../../src/components/Settings/settingsRegistry");
  const { SettingsRowListProvider } = await import("../../src/components/Settings/SettingsRow");
  const { TerminalModeSetting } = await import("../../src/components/Settings/TerminalModeSetting");
  const entry = LEAF_ENTRIES.find(e => e.id === "terminalMode")!;
  assert.equal(entry.group, "security");
  for (const query of ["terminal", "CLI", "TUI"]) assert(filterLeaves(query).includes(entry));
  let opened = "";
  const row = renderLeafRow(entry.id, {
    isDarkTheme: true, chainStripBg: "", chainStripFg: "", passwordType: "master",
    isAgentPasswordEnabled: false, isPasskeyUnlockEnabled: false,
    onNavigate: id => { opened = id; }, onAction() {},
  })!;
  const render = (children: ReturnType<typeof createElement>) => renderToStaticMarkup(
    createElement(ThemeProvider, { fixedThemeId: "midnight", children }),
  );
  const list = render(createElement(SettingsRowListProvider, { children: row }));
  assert.match(list, /<button\b/);
  assert.match(list, /StealthVault terminal mode/);
  assert.doesNotMatch(list, /<input\b[^>]*type="checkbox"/);
  row.props.onOpen();
  assert.equal(opened, "terminalMode");
  const page = render(createElement(TerminalModeSetting, { onBack() {} }));
  assert.match(page, /aria-label="Back to Security"/);
  assert.match(page, /<label[^>]*for="terminal-mode"[^>]*>Show terminal controls/);
  assert.match(page, /<input[^>]*type="checkbox"/);
});
