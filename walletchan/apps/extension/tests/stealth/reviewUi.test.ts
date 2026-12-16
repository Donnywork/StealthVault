import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { PaymentReview } from "../../src/components/Stealth/PaymentReview";
import { DesktopReviewPending } from "../../src/components/Stealth/DesktopVaultAction";
import { USDC } from "../../src/components/Stealth/model";
import { SavedPayment } from "../../src/components/Stealth/SavedPayment";
import { useSavedPayment } from "../../src/components/Stealth/useSavedPayment";
import type { PortfolioToken } from "../../src/chrome/portfolio/api";
import { SepoliaSwitch } from "../../src/components/Stealth/SepoliaSwitch";
import { decodeAttachedData } from "../../src/lib/decoder/attachedData";
import { encodeFunctionData, erc20Abi, stringToHex } from "viem";
import { PrivateSendScreen } from "../../src/components/Stealth/Send";
import type { SendPreview } from "../../src/components/Stealth/sendModel";
import { ThemeProvider } from "../../src/theme";
import { ReceiptStatus, Receive } from "../../src/components/Stealth/Receive";
import type { Wallet, WalletState } from "../../src/components/Stealth/useStealthWallet";

const account = "0x1111111111111111111111111111111111111111";
const previous = "0x" + "ab".repeat(32);
const latest = "0x" + "cd".repeat(32);
function render(child: ReturnType<typeof createElement>) {
  return renderToStaticMarkup(
    createElement(ThemeProvider, { fixedThemeId: "midnight", children: child }),
  );
}
test("the private receipt's exit goes through Transfer to wallet home and selects Holdings", async () => {
  const [send, stealth, transfer, app] = await Promise.all(
    [
      "components/Stealth/Send.tsx",
      "components/Stealth/useTransferStealth.tsx",
      "components/Transfer/TokenTransfer.tsx",
      "App.tsx",
    ].map((path) => readFile(new URL("../../src/" + path, import.meta.url), "utf8")),
  );
  assert.match(send, /<SavedPayment\b[^]*?onExit=\{onExit\}/u);
  assert.match(
    stealth,
    /<PrivateSend\b[^]*?onBack=\{\(\) => setStealthRecipient\(null\)\}[^]*?onExit=\{onExit\}/u,
  );
  assert.match(transfer, /useTransferStealth\(\{[^]*?onExit: onBack,[^]*?\}\)/u);
  const back = app.match(/<TokenTransfer\b[^]*?onBack=\{\(\) => \{([^}]+)\}/u)?.[1] ?? "";
  assert.match(back, /setTransferToken\(null\)/u);
  assert.match(back, /setView\("main"\)/u);
  assert.match(back, /requestPortfolioTab\("assets"\)|setHoldingsTabTrigger\(\(current\) => Math\.max\(current \+ 1, activityTabTrigger \+ 1\)\)/u);
});

test("Done returns home only after receipt dismissal, and editing a current draft stays in Send", async () => {
  const calls: string[] = [];
  let reject = true;
  const wallet = {
    run: (work: () => Promise<void>) => work(),
    call: async (action: string, { id }: { id: string }) => {
      calls.push(action + " " + id);
      if (reject) throw Error("Could not save");
    },
  } as Wallet;
  const item = { id: "receipt-7", status: "confirmed", steps: [] } as unknown as SendPreview;
  let actions!: ReturnType<typeof useSavedPayment>;
  function Probe({ editable }: { editable: boolean }) {
    actions = useSavedPayment(item, wallet, editable, () => calls.push("home"));
    return null;
  }
  render(createElement(Probe, { editable: true }));
  await assert.rejects(actions.dismiss(), /Could not save/);
  assert.deepEqual(calls, ["dismissSend receipt-7"]);
  reject = false;
  await actions.dismiss();
  assert.deepEqual(calls.splice(0), ["dismissSend receipt-7", "dismissSend receipt-7", "home"]);

  item.status = "review";
  await actions.discard();
  assert.deepEqual(calls.splice(0), ["cancelSend receipt-7"]);
  render(createElement(Probe, { editable: false }));
  await actions.discard();
  assert.deepEqual(calls, ["cancelSend receipt-7", "home"]);
});

test("review puts the exact amount and one-time address before technical details, with actions in the footer", () => {
  const item: SendPreview = {
    id: "draft",
    accountId: "sender",
    asset: "eth",
    amount: "100000000000000000",
    topUpWei: "0",
    atomic: false,
    stealthAddress: account,
    maximumFees: "36652067395008",
    maxFeePerGas: "125440016",
    maxPriorityFeePerGas: "125440000",
    status: "review",
    steps: [
      { label: "Send ETH", status: "ready", gas: "248870" },
      { label: "Publish ERC-5564 announcement", status: "ready", gas: "43318" },
    ],
  };
  const props = {
    item,
    wallet: { busy: false } as Wallet,
    editable: true,
    sender: "Sender",
    onExit() {},
    onRevised() {},
    onNetwork() {},
  };
  const html = render(createElement(SavedPayment, props));
  assert.equal((html.match(/Review private payment/g) ?? []).length, 1);
  assert(html.includes("0.1 ETH") && html.includes(account));
  const details = html.slice(html.indexOf("<details"), html.indexOf("</details>"));
  assert(
    details.includes("248870 gas") &&
      details.includes("Priority cap") &&
      details.includes("Network settings"),
  );
  assert(details.includes("Send in one transaction") && details.includes("recipient receives no funds"));
  assert(
    html.slice(0, html.indexOf("<details")).includes("your recipient’s vault scans to find the payment"),
  );
  const combined = render(createElement(SavedPayment, { ...props, item: { ...item, atomic: true } }));
  assert(combined.includes("the funds stay with you") && combined.includes("One transaction"));
  assert(!details.includes("Maximum network fee"));
  const footer = html.slice(html.indexOf("</details>"));
  for (const label of ["Gas fee", "Up to 0.000036652067395008 ETH", "Back to edit", "Confirm payment"])
    assert(footer.includes(label));
  assert(!html.includes("Public registry"));
  const offline = render(createElement(SavedPayment, { ...props, offline: true }));
  assert(offline.includes("Get StealthVault request"));
  assert(!offline.includes("Refresh gas estimate"));
  const withData = render(createElement(SavedPayment, { ...props, item: { ...item, transferData: "0xcafe" } }));
  assert(withData.includes("ETH transaction data") && withData.includes("0xcafe"));
  assert(!offline.includes("Send in one transaction"));
  const reopened = render(createElement(SavedPayment, { ...props, editable: false }));
  assert(reopened.includes("Discard draft") && !reopened.includes("Back to edit"));
});
test("desktop payment guidance has the full footer width above its secondary controls", (t) => {
  const savedChrome = Object.getOwnPropertyDescriptor(globalThis, "chrome");
  const savedWindow = Object.getOwnPropertyDescriptor(globalThis, "window");
  t.after(() => {
    if (savedChrome) Object.defineProperty(globalThis, "chrome", savedChrome);
    else Reflect.deleteProperty(globalThis, "chrome");
    if (savedWindow) Object.defineProperty(globalThis, "window", savedWindow);
    else Reflect.deleteProperty(globalThis, "window");
  });
  Object.defineProperty(globalThis, "chrome", { configurable: true, value: {
    runtime: { getManifest: () => ({ permissions: ["nativeMessaging"] }) },
  } });
  Object.defineProperty(globalThis, "window", { configurable: true, value: {} });

  for (const asset of ["eth", USDC]) {
    const item: SendPreview = {
      id: "draft", accountId: "sender", asset, amount: "1000", topUpWei: "0",
      atomic: false, stealthAddress: account, maximumFees: "50000",
      maxFeePerGas: "2", maxPriorityFeePerGas: "1", status: "review", steps: [],
    };
    const html = render(createElement(SavedPayment, {
      item, wallet: { busy: false } as Wallet, editable: true, offline: true,
      sender: "Sender", onExit() {}, onRevised() {}, onNetwork() {},
    }));
    const footer = html.slice(html.lastIndexOf("</details>"));
    assert.match(footer, /grid-template-columns:minmax\(0,\s*1fr\)/);
    assert.doesNotMatch(footer, /repeat\(auto-fit/);
    assert.match(footer, /Review payment in StealthVault<\/button>.*Back to edit<\/button>/s);
  }

  const pending = render(createElement(DesktopReviewPending, {
    instruction: "Review the amount in the desktop app.", onCancel() {},
  }));
  assert.match(pending, /role="status"[^>]*>.*Open the StealthVault desktop app.*Review the amount in the desktop app\.<\/p><\/div>.*Cancel desktop request<\/button>/s);
});

test("private Send keeps fee and delivery controls out of the empty and incomplete composer", () => {
  const wallet = { busy: false, state: { enabled: true, pendingSends: [] } } as Wallet;
  for (const [initialRecipient, initialAmount] of [
    ["", ""],
    ["0x123", "1"],
    [account, "0.1"],
  ]) {
    const html = render(
      createElement(PrivateSendScreen, {
        account: { id: "sender", address: account },
        initialRecipient,
        initialAmount,
        initialToken: { contractAddress: "native", chainId: 11155111 } as PortfolioToken,
        wallet,
        onBack() {},
        onExit() {},
      }),
    );
    assert(html.includes("Advanced transaction data"));
    assert(html.includes('aria-label="Percentage of balance to send"'));
    assert(html.includes(">MAX</button>"));
    if (initialAmount) assert(html.includes(`value="${initialAmount}"`));
    assert(html.includes("Stealth recipient") && html.includes("Review private payment"));
    assert(!/Gas fee|Network fee|Slow|Send atomically|Send in one transaction/u.test(html));
    assert.match(html, /<button[^>]*disabled[^>]*>Review private payment<\/button>/u);
    const settings = html.slice(html.indexOf("</summary>"), html.indexOf("</details>"));
    assert.match(settings, /padding-top:var\(--chakra-space-3\)/u);
    assert.match(settings, /min-height:44px/u);
    assert.match(settings, /<button\b[^>]*>Network settings/u);
  }
});

test("reopened progress identifies the missing announcement and keeps the final receipt visible", () => {
  const item: SendPreview = {
    id: "saved",
    accountId: "sender",
    asset: "eth",
    amount: "10000000000000000",
    topUpWei: "0",
    atomic: false,
    stealthAddress: account,
    maximumFees: "50000",
    maxFeePerGas: "2",
    maxPriorityFeePerGas: "1",
    status: "pending",
    steps: [
      { label: "Send ETH", gas: "21000", status: "confirmed", hash: previous, blockNumber: "123" },
      { label: "Publish ERC-5564 announcement", gas: "50000", status: "pending", hash: latest },
    ],
  };
  const wallet = { busy: false } as Wallet;
  const reviewProps = {
    item,
    wallet,
    sender: "Sender account",
    editable: false,
    onExit() {},
    onRevised() {},
    onNetwork() {},
  };
  const pending = render(createElement(SavedPayment, reviewProps));
  for (const value of [
    "Resume payment",
    "Awaiting Sepolia receipt · Post payment notice",
    previous,
    latest,
  ])
    assert(pending.includes(value));
  assert(!pending.includes("Payment confirmed"));
  item.status = "confirmed";
  Object.assign(item.steps[1], { status: "confirmed", blockNumber: "124" });
  const confirmed = render(createElement(SavedPayment, reviewProps));
  for (const value of ["Payment confirmed", "in block 124", previous, latest, "Done"])
    assert(confirmed.includes(value));
  assert(!confirmed.includes("Resume payment"));
});
test("review preserves cumulative spend and previous reverted hashes", () => {
  const html = render(
    createElement(PaymentReview, {
      confirmAction: createElement("button", {}, "Resume payment"),
      item: {
        id: "test",
        accountId: "sender",
        asset: "eth",
        amount: "1500000000000000",
        topUpWei: "0",
        atomic: false,
        stealthAddress: account,
        maximumFees: "9000000000000000",
        retryFeesPaid: "6000000000000000",
        maxFeePerGas: "1000000000",
        maxPriorityFeePerGas: "100000000",
        status: "pending",
        steps: [
          {
            label: "Send ETH",
            status: "reverted",
            gas: "21000",
            hash: latest,
            attempts: [
              { hash: previous, fee: "3000000000000000" },
              { hash: latest, fee: "3000000000000000" },
            ],
          },
        ],
      },
    }),
  );
  for (const label of ["0.0015 ETH", "0.009 ETH", "0.006 ETH", "0.003 ETH", previous, latest])
    assert(html.includes(label));
});
test("reopening Receive keeps the prepared meta-address visible through approval and processing", () => {
  const metaAddress = "st:eth:0x" + "02" + "11".repeat(32) + "03" + "22".repeat(32);
  const state: WalletState = {
    enabled: true,
    rpcUrl: "",
    startBlock: 5486597,
    checkpoint: null,
    matches: [],
    pendingSends: [],
    pendingVault: { kind: "register", id: "request", envelope: "original request", uncertainHash: latest,
      intent: { kind: "register", account, metaAddress } },
    withdrawals: [{ kind: "register", account, from: account, hash: latest, status: "pending" }],
  };
  const html = render(
    createElement(Receive, {
      state,
      owner: account,
      ownAddresses: [account],
      wallet: { busy: false } as Wallet,
    }),
  );
  assert(html.includes(latest) && html.includes(metaAddress) && html.includes("Copy meta-address"));
  assert(html.includes("Processing") && html.includes("chakra-spinner"));
  assert.doesNotMatch(html, /Unregistered|Prepare registration|Check receipt|Verify and broadcast/);
  assert(html.includes("Details") && html.includes("View transaction"));
  assert(!html.includes("Retry same signed transaction"));
  assert(!html.includes("Discard vault request"));
  state.withdrawals = [];
  delete state.pendingVault!.uncertainHash;
  const prepared = render(createElement(Receive, { state, owner: account, wallet: { busy: false } as Wallet }));
  assert(prepared.includes("Ready to sign") && prepared.includes(metaAddress));
  assert(!prepared.includes("Prepare registration"));
});

test("Receive and a one-time address each show just their own pending transaction", () => {
  const child = "0x2222222222222222222222222222222222222222";
  const state = {
    enabled: true, rpcUrl: "", checkpoint: null, startBlock: null, matches: [], pendingSends: [],
    withdrawals: [{ kind: "register", account, from: account, status: "pending", hash: previous }],
    pendingVaults: [
      { id: "withdrawal", from: child, kind: "withdraw", envelope: "withdrawal", uncertainHash: latest },
      { id: "registration", from: account, kind: "register", envelope: "registration", uncertainHash: previous },
    ],
  } as WalletState;
  const props = { wallet: { busy: false } as Wallet, state, owner: account };
  const receive = render(createElement(Receive, props));
  assert(receive.includes(previous) && !receive.includes(latest));
  const withdrawal = render(createElement(Receive, { ...props, showSetup: false, requestId: "withdrawal" }));
  assert(withdrawal.includes(latest) && !withdrawal.includes(previous));
  assert.match(withdrawal, /Was this transaction replaced/);
  const other = render(createElement(Receive, { ...props, showSetup: false, requestId: "settled" }));
  assert(other.includes("No pending approval") && !other.includes(latest) && !other.includes(previous));
});

test("a mined receipt shows execution and both block heights while the user waits for finality", () => {
  for (const execution of ["success", "reverted"] as const) {
    const html = render(
      createElement(ReceiptStatus, {
        hash: latest,
        busy: false,
        checking: false,
        check: () => {},
        children: "Retry same signed transaction",
        result: {
          hash: latest,
          status: "pending",
          receipt: "mined",
          execution,
          blockNumber: "120",
          finalizedBlock: "117",
        },
      }),
    );
    assert(html.includes(execution === "success" ? "Succeeded in block 120" : "Reverted in block 120"));
    assert(html.includes("finalized through block 117"));
    assert(html.includes("Check receipt"));
    assert(!html.includes("Retry same signed transaction"));
  }
});


test("off-network private Send keeps both networks and the switch action together", () => {
  const html = render(createElement(SepoliaSwitch, {
    address: account, chainId: 1, chainName: "Ethereum", onSwitch() {}, onBack() {},
  }));
  assert(html.includes("Current network") && html.includes(">Ethereum<"));
  assert(html.includes("Payment network") && html.includes(">Ethereum Sepolia<"));
  assert.match(html, /<button[^>]*>Switch to Sepolia<\/button>/);
});

test("private Send enables Decode for valid bytes before a recipient is entered", () => {
  const wallet = { busy: false, state: { enabled: true, pendingSends: [] } } as Wallet;
  for (const [input, disabled] of [["0x", true], ["0xf", true], ["0xcafe", false]] as const) {
    const html = render(createElement(PrivateSendScreen, {
      account: { id: "sender", address: account }, initialToken: null, initialAmount: "",
      initialRecipient: "", initialData: input, wallet, onBack() {}, onExit() {},
    }));
    const button = html.match(/<button\b[^>]*>(?:(?!<\/button>)[\s\S])*?Decode<\/button>/u)?.[0];
    assert(button);
    assert.equal(/\sdisabled(?:=|\s|>)/.test(button), disabled);
  }
});

test("attached ETH data recognizes local signatures and text, preserving unknown bytes for Raw", () => {
  const transfer = encodeFunctionData({ abi: erc20Abi, functionName: "transfer", args: [account, 75n] });
  const result = decodeAttachedData(transfer);
  assert.equal(result?.signature, "transfer(address,uint256)");
  assert.deepEqual(result.args.map(arg => arg.value), [account, "75"]);
  assert.equal(decodeAttachedData(stringToHex("Hello 🌙"))?.args[0].value, "Hello 🌙");
  assert.equal(decodeAttachedData("0xcafe"), null);
  assert.equal(decodeAttachedData(`${transfer}ff`), null);
});

test("re-added payers reconnect explicitly and all private senders can inspect archived steps", async () => {
  const { activityRecords } = await import("../../src/components/Stealth/activityModel");
  const item: SendPreview = {
    id: "interrupted", accountId: "old", asset: "eth", amount: "1", topUpWei: "0", atomic: false,
    stealthAddress: account, maximumFees: "100000", maxFeePerGas: "1", maxPriorityFeePerGas: "0",
    status: "pending", steps: [
      { label: "Send ETH", status: "confirmed", gas: "21000", hash: previous },
      { label: "Publish ERC-5564 announcement", status: "pending", gas: "79000", hash: latest },
    ],
  };
  const wallet = { busy: false, state: { enabled: true, matches: [], withdrawals: [], pendingSends: [], recoverableSend: item } } as Wallet;
  for (const type of ["privateKey", "seedPhrase", "localVault"] as const) {
    const html = render(createElement(PrivateSendScreen, {
      account: { type, id: "sender", address: account }, initialToken: null, initialAmount: "",
      initialRecipient: "", wallet, onBack() {}, onExit() {},
    }));
    assert.match(html, /Reconnect payment/);
    assert(html.includes(latest));
    assert.doesNotMatch(html, /Resume payment|Confirm payment/);
  }
  const state = wallet.state!;
  delete state.recoverableSend;
  state.pendingSends = [item];
  const review = render(createElement(SavedPayment, {
    wallet, item, editable: false, sender: null, onExit() {}, onRevised() {}, onNetwork() {},
  }));
  assert.match(review, /Missing transfer or announcement event/);
  assert.match(review, /Was this transaction replaced/);
  assert.match(review, /Check an earlier receipt/);
  state.pendingSends = [];
  state.archivedSends = [{ ...item, unverified: { event: "announcement", blockNumber: "154", blockHash: "0xaa" } }];
  const rows = activityRecords(state, []);
  assert.deepEqual(rows.map(row => [row.hash, row.status]), [[previous, "confirmed"], [latest, "unknown"]]);
  assert.match(rows[1].title, /announcement unverified in block 154/);
  assert.equal(rows[1].payment, undefined);
  delete state.archivedSends[0].unverified;
  assert.match(activityRecords(state, [])[1].title, /outcome unknown/);
  state.archivedSends[0].outcomes = ["unknown", "confirmed"];
  assert.deepEqual(activityRecords(state, []).map(row => [row.hash, row.status]),
    [[previous, "unknown"], [latest, "confirmed"]]);

  const failed: SendPreview = { ...item, steps: [item.steps[0], { ...item.steps[1], status: "reverted" }] };
  const show = (payment: SendPreview) => render(createElement(SavedPayment, {
    wallet, item: payment, editable: false, sender: null, onExit() {}, onRevised() {}, onNetwork() {},
  }));
  const retry = show(failed);
  assert.match(retry, /Stop after a revert/);
  assert.match(retry, /Retry reverted step/);
  assert.match(retry, /finalizes the revert/);
  assert.doesNotMatch(retry, /Was this transaction replaced/);
  const interrupted = show({ ...item, steps: [item.steps[0], { ...item.steps[1], hash: undefined, status: "ready" }] });
  assert.match(interrupted, /Check an earlier receipt/);
  assert.doesNotMatch(interrupted, /Retry reverted step/);
  state.archivedSends = [{ ...failed, outcomes: ["confirmed", "reverted"] }];
  const stopped = activityRecords(state, []);
  assert.equal(stopped[1].status, "reverted");
  assert.equal(stopped[1].payment, undefined);
  assert.match(stopped[1].title, /Archived · reverted/);
});
