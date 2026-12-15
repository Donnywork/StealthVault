import type { AccountHoldings } from "./holdings";
import { getAddress, isAddress } from "viem";
import { createLocalVaultRequestId, LOCAL_VAULT_MAX_ENVELOPE_BYTES } from "./envelope";

import { parseMetaAddress } from "../stealth/metaAddress";

export const NATIVE_VAULT_HOST = "com.donnywork.stealthvault";
// The release wallet declares desktop access at install time. Source and legacy
// builds keep Chrome's optional permission and its user-gesture requirement.
export function bundledDesktopAccess(): boolean {
  return globalThis.chrome?.runtime?.getManifest?.().permissions?.includes("nativeMessaging") === true;
}

export function supportsDesktopAccess(): boolean {
  return bundledDesktopAccess() || globalThis.chrome?.runtime?.getManifest?.().optional_permissions?.includes("nativeMessaging") === true;
}

export function allowDesktopAccess(): boolean | Promise<boolean> {
  return bundledDesktopAccess() || chrome.permissions.request({ permissions: ["nativeMessaging"] });
}

const methods = new Set(["signPrivatePayment", "pairViewingKey", "walletBalances", "walletAccounts", "ping", "getAccounts", "signTransaction", "personal_sign", "stealthScan"]);
const validId = /^[A-Za-z0-9_-]{1,64}$/;
export class DesktopVaultError extends Error {
  constructor(readonly code: string, message: string) { super(message); }
}

type Pending = { resolve(text: string): void; reject(error: Error): void };
type NativePort = Pick<chrome.runtime.Port, "postMessage" | "onMessage" | "onDisconnect" | "disconnect">;

function record(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function checkSize(text: string) {
  if (new TextEncoder().encode(text).length > LOCAL_VAULT_MAX_ENVELOPE_BYTES)
    throw new Error("StealthVault envelope exceeds 32 KiB.");
}

// Chrome serializes and frames messages. A review owns its port so cancelling
// a review is independent of a background readiness check.
export class NativeVaultClient {
  private readonly pending = new Map<string, Pending>();
  private closed = false;

  constructor(private readonly port: NativePort) {
    port.onMessage.addListener((message: unknown) => this.receive(message));
    port.onDisconnect.addListener(() => {
      const reason = chrome.runtime.lastError?.message;
      if (reason?.includes("Specified native messaging host not found") || reason?.includes("Access to the specified native messaging host is forbidden")) {
        this.close(new DesktopVaultError("setup", "Open StealthVault and choose Browser wallet → Set up again. Check the wallet extension ID in Chrome."));
        return;
      }
      this.close(reason
        ? `StealthVault disconnected: ${reason}. Check the browser host registration and vault history before retrying.`
        : "StealthVault disconnected. Check vault history before retrying.");
    });
  }

  async exchange(text: string): Promise<string> {
    checkSize(text);
    const request: unknown = JSON.parse(text);
    if (!record(request) || request.v !== 1 || typeof request.id !== "string" ||
        !validId.test(request.id) || typeof request.method !== "string" || !methods.has(request.method))
      throw new Error("Invalid StealthVault request.");
    const { id } = request;
    if (this.closed) throw new Error("StealthVault connection is closed.");
    if (this.pending.has(id)) throw new Error("This StealthVault request is already pending.");
    if (this.pending.size >= 32) throw new Error("Too many pending StealthVault requests.");

    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      try {
        this.port.postMessage(request);
      } catch {
        this.close("Could not deliver the request. Check vault history before retrying.");
      }
    });
  }

  private receive(message: unknown) {
    if (this.closed) return;
    try {
      const text = JSON.stringify(message);
      if (!record(message) || message.v !== 1 || typeof message.id !== "string" ||
          Object.keys(message).length !== 3 || ("result" in message) === ("error" in message))
        throw new Error("Invalid StealthVault response envelope.");
      checkSize(text);
      const pending = this.pending.get(message.id);
      if (!pending) throw new Error("StealthVault returned an unexpected request ID.");
      if ("error" in message) {
        const error = message.error;
        if (!record(error) || Object.keys(error).length !== 2 ||
            typeof error.code !== "string" || typeof error.message !== "string")
          throw new Error("Malformed StealthVault error.");
        this.pending.delete(message.id);
        pending.reject(new DesktopVaultError(error.code, `${error.code.slice(0, 64)}: ${error.message.slice(0, 500)}`));
      } else {
        if (!record(message.result)) throw new Error("Malformed StealthVault result.");
        this.pending.delete(message.id);
        pending.resolve(text);
      }
    } catch (error) {
      this.close(error instanceof Error ? error.message : "Invalid StealthVault response.");
    }
  }

  async ping(): Promise<void> {
    const request = { v: 1, id: createLocalVaultRequestId(), method: "ping" };
    const ping = JSON.parse(await this.exchange(JSON.stringify(request))).result;
    if (Object.keys(ping).length !== 1 || ping.ready !== true)
      throw new Error("StealthVault returned an invalid readiness response.");
  }

  async reportWalletAccounts(accounts: string[]) {
    const reply = await this.exchange(JSON.stringify({ v: 1, id: createLocalVaultRequestId(), method: "walletAccounts", params: { accounts } }));
    const result = JSON.parse(reply).result;
    const shared: string[] = result.shared ?? [];
    const enrolled = new Set(accounts.map(a => a.toLowerCase()));
    if (!Array.isArray(shared) || !shared.every(a => typeof a === "string" && isAddress(a) && enrolled.has(a.toLowerCase())))
      throw new Error("Invalid shared account in desktop reply.");
    const profiles: Record<string, string> = {};
    if (result.profiles !== undefined) {
      if (!record(result.profiles)) throw new Error("Invalid public profiles.");
      const allowed = new Set(shared.map(a => a.toLowerCase()));
      for (const [address, meta] of Object.entries(result.profiles)) {
        if (!allowed.has(address.toLowerCase()) || typeof meta !== "string" || !meta.startsWith("st:eth:"))
          throw new Error("Unexpected public profile.");
        profiles[address.toLowerCase()] = "st:eth:" + parseMetaAddress(meta);
      }
    }
    return { shared, profiles, ...(result.balanceTimes === true ? { balanceTimes: true } : {}), ...(result.holdings === true ? { holdings: true } : {}) };
  }

  async reportBalance(account: string, eth: bigint, usdc: bigint, holdings?: AccountHoldings) {
    await this.exchange(JSON.stringify({ v: 1, id: createLocalVaultRequestId(), method: "walletBalances",
      params: { chainId: 11155111, account, ethWei: eth.toString(), usdcUnits: usdc.toString(), holdings } }));
  }

  async review<T>(request: (client: NativeVaultClient) => Promise<T>): Promise<T> {
    const timer = setTimeout(() => this.close(new DesktopVaultError("timeout", "StealthVault didn’t answer")), 5 * 60 * 1000);
    try {
      return await request(this);
    } finally {
      clearTimeout(timer);
    }
  }

  async accounts(): Promise<string[]> {
    await this.ping();
    const request = { v: 1, id: createLocalVaultRequestId(), method: "getAccounts" };
    const result = JSON.parse(await this.exchange(JSON.stringify(request))).result;
    if (Object.keys(result).length !== 1 || !Array.isArray(result.accounts) ||
        !result.accounts.every((address: unknown) =>
          typeof address === "string" && isAddress(address) && getAddress(address) === address) ||
        new Set(result.accounts).size !== result.accounts.length)
      throw new Error("StealthVault returned an invalid account list.");
    return result.accounts;
  }

  close(reason: string | Error = "StealthVault review closed.") {
    if (this.closed) return;
    this.closed = true;
    const error = typeof reason === "string" ? new Error(reason) : reason;
    for (const pending of this.pending.values()) pending.reject(error);
    this.pending.clear();
    this.port.disconnect();
  }
}

// Call directly from a user gesture so Chrome can show the optional permission prompt.
export async function connectNativeVault(signal: AbortSignal): Promise<NativeVaultClient> {
  if (!await allowDesktopAccess())
    throw new Error("Allow native messaging to connect to StealthVault.");
  signal.throwIfAborted();
  if (typeof chrome.runtime.connectNative !== "function")
    throw new DesktopVaultError("restart_required", "Chrome granted permission. Restart the wallet once to finish connecting to the desktop app.");
  return new NativeVaultClient(chrome.runtime.connectNative(NATIVE_VAULT_HOST));
}
