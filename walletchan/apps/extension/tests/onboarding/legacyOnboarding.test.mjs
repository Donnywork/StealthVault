import assert from "node:assert/strict";
import test from "node:test";
import { beginLegacyOnboarding } from "../../scripts/stealthvault-legacy-onboarding.mjs";

const blocked = { success: false, error: "Privacy operation reset blocked" };

function legacyPage(replies) {
  const events = [];
  const requests = [];
  return {
    events, requests,
    getByRole(role, { name }) {
      assert.equal(role, "button");
      assert.equal(name, "Connect StealthVault desktop");
      return { waitFor: async () => events.push("ready") };
    },
    async evaluate(_, message) {
      assert.equal(message.type, "beginOnboardingInitialization");
      events.push("begin");
      requests.push(message.initializationId);
      assert.ok(replies.length, "unexpected extra attempt");
      return replies.shift() ?? { success: true, initializationId: message.initializationId };
    },
  };
}

test("ready 0.1.1 starts once", async () => {
  const page = legacyPage([null]);
  assert.equal(await beginLegacyOnboarding(page), page.requests[0]);
  assert.deepEqual(page.events, ["ready", "begin"]);
});

test("a blocked 0.1.1 reset reuses the session once", async () => {
  const page = legacyPage([blocked, null]);
  const id = await beginLegacyOnboarding(page);
  assert.deepEqual(page.events, ["ready", "begin", "begin"]);
  assert.deepEqual(page.requests, [id, id]);
});

test("a second blocked reset fails the upgrade check", async () => {
  const page = legacyPage([blocked, blocked]);
  await assert.rejects(beginLegacyOnboarding(page), /Privacy operation reset blocked/);
  assert.equal(page.requests.length, 2);
});

test("an unresolved queued reset fails within the shared deadline", async t => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const first = new Promise(resolve => setTimeout(() => resolve(blocked), 6_000));
  const page = legacyPage([first, new Promise(() => {})]);
  const result = beginLegacyOnboarding(page);
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(page.requests.length, 1);
  t.mock.timers.tick(6_000);
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(page.requests.length, 2);
  t.mock.timers.tick(4_000);
  await assert.rejects(result, /Timed out starting 0.1.1 onboarding/);
});

test("other failures and mismatched sessions never retry", async () => {
  for (const reply of [
    { success: false, error: "Wallet is already configured" },
    { success: true, initializationId: "another session" },
  ]) {
    const page = legacyPage([reply]);
    await assert.rejects(beginLegacyOnboarding(page), /already configured|onboarding session/);
    assert.deepEqual(page.events, ["ready", "begin"]);
  }
});
