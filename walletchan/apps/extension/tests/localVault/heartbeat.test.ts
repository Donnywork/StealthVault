import assert from "node:assert/strict";
import test from "node:test";
import { registerVaultHeartbeat } from "../../src/chrome/localVault/heartbeat";

function event<T extends unknown[]>() {
  const listeners: ((...args: T) => void)[] = [];
  return {
    addListener(listener: (...args: T) => void) { listeners.push(listener); },
    emit(...args: T) { for (const listener of listeners) listener(...args); },
  };
}

const settle = () => new Promise<void>(resolve => setImmediate(resolve));

test("a paired Chrome worker checks readiness without a wallet page and recovers after a missed reply", async t => {
  const tick = event<[{ name: string }]>();
  const change = event<[object, string]>();
  const added = event<[{ permissions: string[] }]>();
  const removed = event<[{ permissions: string[] }]>();
  const startup = event<[]>();
  const name = "stealthvault-desktop-heartbeat";
  const permission = { permissions: ["nativeMessaging"] };
  const methods: string[] = [];
  const reports: string[][] = [];
  const address = "0x1111111111111111111111111111111111111111";
  let saved: { type: string; address: string }[] = [];
  let allowed = false;
  let alarm: string | undefined;
  let fail = false;
  let hold = false;
  let closed = 0;

  function connectNative(target: string) {
    assert.equal(target, "com.donnywork.stealthvault");
    const onMessage = event<[object]>();
    return {
      onMessage,
      onDisconnect: event<[]>(),
      disconnect() { closed++; },
      postMessage(request: { v: number; id: string; method: string; params?: { accounts: string[] } }) {
        assert.equal(request.v, 1);
        if (request.method === "walletAccounts") {
          assert.deepEqual(Object.keys(request).sort(), ["id", "method", "params", "v"]);
          reports.push(request.params!.accounts);
          queueMicrotask(() => onMessage.emit({ v: 1, id: request.id, result: {} }));
          return;
        }
        assert.deepEqual(Object.keys(request).sort(), ["id", "method", "v"]);
        methods.push(request.method);
        if (hold) return;
        const reply = fail ? { error: { code: "unavailable", message: "Vault locked" } }
          : { result: { ready: true } };
        queueMicrotask(() => onMessage.emit({ v: 1, id: request.id, ...reply }));
      },
    };
  }

  const chrome = {
    runtime: { getManifest: () => ({ optional_permissions: permission.permissions }), onStartup: startup, connectNative },
    permissions: { contains: async () => allowed, onAdded: added, onRemoved: removed },
    storage: { session: { get: async () => ({}), remove: async () => {}, set: async () => {} }, local: { get: async () => ({ accounts: saved }) }, onChanged: change },
    alarms: {
      onAlarm: tick,
      get: async () => alarm && { name: alarm },
      create: async (key: string, timing: object) => {
        assert.deepEqual(timing, { periodInMinutes: 0.5 });
        alarm = key;
      },
      clear: async () => { alarm = undefined; },
    },
  };
  Object.assign(globalThis, { chrome });
  t.after(() => Reflect.deleteProperty(globalThis, "chrome"));
  const pulse = async (alarmName = name) => {
    tick.emit({ name: alarmName });
    await settle();
  };
  const save = async (...types: string[]) => {
    saved = types.map(type => ({ type, address }));
    change.emit({ accounts: {} }, "local");
    await settle();
  };

  registerVaultHeartbeat();
  await settle();
  assert.equal(alarm, undefined);
  await save("privateKey", "localVault");
  assert.equal(alarm, undefined);
  allowed = true;
  added.emit(permission);
  await settle();
  assert.equal(alarm, name);
  assert.deepEqual(methods, ["ping"]);
  assert.equal(closed, 1);
  assert.deepEqual(reports, [[address]]);

  await pulse("another-alarm");
  assert.equal(methods.length, 1);
  fail = true;
  await pulse();
  fail = false;
  await pulse();
  startup.emit();
  await settle();
  assert.deepEqual(methods, Array(4).fill("ping"));
  assert.equal(closed, 4);

  t.mock.timers.enable({ apis: ["setTimeout"] });
  hold = true;
  await pulse();
  await pulse();
  assert.equal(methods.length, 5, "a stuck check must not open another port");
  t.mock.timers.tick(5000);
  await settle();
  assert.equal(closed, 5, "timeout releases the port");
  await pulse();
  allowed = false;
  removed.emit(permission);
  await settle();
  assert.equal(alarm, undefined);
  assert.equal(closed, 6, "revoking permission releases the active port");
  await pulse();
  assert.equal(methods.length, 6);
  hold = false;
  allowed = true;
  added.emit(permission);
  await settle();
  await save("privateKey");
  assert.equal(alarm, undefined);
  await pulse();
  assert.deepEqual(methods, Array(8).fill("ping"));
  assert.deepEqual(reports.at(-1), []);
});

test("only complete same-block Sepolia reads reach a currently connected desktop", async () => {
  const { reportSepoliaBalances, homeSepoliaBalances } = await import("../../src/chrome/localVault/desktopBalances");
  const { createStealthClient } = await import("../../src/chrome/stealth/rpc");
  const network = { enabled: true, rpcUrl: "https://rpc.example" };
  const a = "0x1111111111111111111111111111111111111111";
  const b = "0x2222222222222222222222222222222222222222";
  const reported: [string, bigint, bigint][] = [];
  let chain = "0xaa36a7", connected = true, revokeOnRead = false;
  const rpc = createStealthClient(network, async () => network, () => {}, async (_url, method, params) => {
    switch (method) {
      case "eth_chainId": return chain;
      case "eth_blockNumber": return "0x1234";
      case "eth_getBalance":
        assert.equal(params[1], "0x1234");
        return "0x10000000000000001";
      case "eth_call":
        assert.equal(params[1], "0x1234");
        if (JSON.stringify(params[0]).includes(b.slice(2))) throw new Error("unavailable");
        if (revokeOnRead) connected = false;
        return "0x" + "0".repeat(64);
      default: throw new Error("unexpected RPC call: " + method);
    }
  });
  const run = () => reportSepoliaBalances(rpc, [a, b], () => connected, async (...result) => { reported.push(result); });
  await run();
  assert.deepEqual(reported, [[a, 0x10000000000000001n, 0n]]);
  assert.deepEqual(await homeSepoliaBalances(rpc, a), { eth: String(0x10000000000000001n), usdc: "0" });
  await assert.rejects(homeSepoliaBalances(rpc, b));
  reported.length = 0;
  chain = "0x1";
  await assert.rejects(homeSepoliaBalances(rpc, a), /Sepolia/);
  await run();
  assert.deepEqual(reported, []);
  chain = "0xaa36a7";
  revokeOnRead = true;
  await run();
  assert.deepEqual(reported, []);
});
