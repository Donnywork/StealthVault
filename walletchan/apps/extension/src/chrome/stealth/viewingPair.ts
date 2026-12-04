import { getAccountsByType } from "../accounts/repository";
import { createLocalVaultRequestId } from "../localVault/envelope";
import { NativeVaultClient, NATIVE_VAULT_HOST } from "../localVault/nativeClient";
import { getCachedVaultKey } from "../sessionCache";
import { lookupRegistration } from "./registry";
import type { StealthSession } from "./session";
import { sealViewingKey, viewingCode } from "./viewingKey";

interface Pairing {
  key: CryptoKey;
  recipient: string;
  code: string;
  meta: string;
  current: () => void;
  networkId: string;
  expires: number;
  timer?: ReturnType<typeof setTimeout>;
  address: string;
  port?: NativeVaultClient;
  cancelled?: boolean;
}
const pairings = new Map<string, Pairing>();

function clearPair(id: string, attempt = pairings.get(id)) {
  if (!attempt || pairings.get(id) !== attempt) return;
  pairings.delete(id);
  clearTimeout(attempt.timer);
  attempt.port?.close();
}

export function pendingViewingPair(s: StealthSession) {
  const attempt = pairings.get(s.account.id);
  if (!attempt) return;
  try {
    attempt.current();
    if (s.account.type === "localVault" && !s.account.stealthParentId && attempt.address === s.address &&
        attempt.networkId === s.state.networkId && attempt.expires > Date.now() && getCachedVaultKey())
      return { code: attempt.code, expires: attempt.expires, waitingForDesktop: !!attempt.port };
  } catch { /* Locking the wallet ends this pairing. */ }
  clearPair(s.account.id, attempt);
}

export async function viewingPair(s: StealthSession, action: unknown, code: unknown) {
  if (s.account.type !== "localVault" || s.account.stealthParentId) throw new Error("Select the owning StealthVault account.");
  const id = s.account.id;
  if (action === "cancelWalletScanPairing") {
    const attempt = pairings.get(id);
    if (attempt && attempt.code === code && pendingViewingPair(s)) {
      attempt.cancelled = true;
      clearPair(id, attempt);
    }
    return;
  }
  if (action === "pauseWalletScan" || action === "resumeWalletScan") {
    await s.update(state => {
      const scan = state.viewingScanners?.find(row => row.accountId === id && row.address === s.address);
      if (!scan) throw new Error("Browser scanning is turned off.");
      scan.paused = action === "pauseWalletScan";
    });
    return;
  }
  if (action === "disableWalletScan") {
    clearPair(id);
    await s.update(state => { state.viewingScanners = state.viewingScanners?.filter(row => row.accountId !== id); });
    return;
  }
  const vaultKey = getCachedVaultKey();
  if (!vaultKey) throw new Error("Unlock your browser wallet with its master credential first.");
  if (action === "prepareWalletScan") {
    const pending = pendingViewingPair(s);
    if (pending) return pending;
    const meta = await lookupRegistration(s.client(), s.address, "finalized");
    if (!meta) {
      const included = await lookupRegistration(s.client(), s.address);
      throw new Error(included
        ? "Your address is registered and ready to receive payments. Set up browser scanning once the registration block is finalized."
        : "Register this account’s private receiving address on Sepolia first.");
    }
    const keys = await crypto.subtle.generateKey({ name: "RSA-OAEP", modulusLength: 2048,
      publicExponent: new Uint8Array([1, 0, 1]), hash: "SHA-256" }, false, ["encrypt", "decrypt"]);
    const der = await crypto.subtle.exportKey("spki", keys.publicKey);
    const code = viewingCode(await crypto.subtle.digest("SHA-256", der));
    await s.current();
    const existing = pendingViewingPair(s);
    if (existing) return existing;
    const attempt: Pairing = { key: keys.privateKey, recipient: btoa(String.fromCharCode(...new Uint8Array(der))),
      address: s.address, code, meta, current: s.auth.assertCurrent, networkId: s.state.networkId, expires: Date.now() + 300_000 };
    pairings.set(id, attempt);
    attempt.timer = setTimeout(() => clearPair(id, attempt), 300_000);
    return { code, expires: attempt.expires, waitingForDesktop: false };
  }
  const attempt = pairings.get(id);
  if (!attempt || attempt.code !== code || !pendingViewingPair(s))
    throw new Error("Pairing expired. Start setup again.");
  const check = () => {
    s.auth.assertCurrent();
    attempt.current();
    if (pairings.get(id) !== attempt || getCachedVaultKey() !== vaultKey) throw new Error("Pairing ended. Start setup again.");
  };
  check();
  if (attempt.port) return;
  try {
    const port = new NativeVaultClient(chrome.runtime.connectNative(NATIVE_VAULT_HOST));
    attempt.port = port;
    await port.review(async client => {
      const accounts = await getAccountsByType("localVault");
      const { profiles } = await client.reportWalletAccounts(accounts.filter(a => !("stealthParentId" in a && a.stealthParentId)).map(a => a.address));
      if (profiles[s.address.toLowerCase()] !== attempt.meta) throw new Error("Share the registered account in the desktop Browser wallet settings first.");
      const requestId = createLocalVaultRequestId();
      check();
      const reply = JSON.parse(await client.exchange(JSON.stringify({ v: 1, id: requestId, method: "pairViewingKey",
        params: { account: s.address, recipient: attempt.recipient } }))).result;
      check();
      if (reply.metaAddress !== attempt.meta || typeof reply.ciphertext !== "string" || reply.ciphertext.length !== 344)
        throw new Error("The desktop returned an invalid pairing response.");
      if (await lookupRegistration(s.client(), s.address, "finalized") !== attempt.meta)
        throw new Error("Registration changed during setup. Start again.");
      check();
      const label = new TextEncoder().encode(`stealthvault/viewing/v1/${requestId}/${s.address.toLowerCase()}/${attempt.meta}`);
      const sealed = Uint8Array.from(atob(reply.ciphertext), ch => ch.charCodeAt(0));
      const secret = new Uint8Array(await crypto.subtle.decrypt({ name: "RSA-OAEP", label }, attempt.key, sealed));
      try {
        check();
        const record = await sealViewingKey(vaultKey, secret, id, s.address, attempt.meta);
        await s.current();
        await s.update(state => {
          check();
          state.viewingScanners = [...(state.viewingScanners ?? []).filter(r => r.accountId !== id), record];
        });
      } finally { secret.fill(0); }
    });
  } catch (error) {
    if (!attempt.cancelled) throw error;
  } finally {
    clearPair(id, attempt);
  }
}
