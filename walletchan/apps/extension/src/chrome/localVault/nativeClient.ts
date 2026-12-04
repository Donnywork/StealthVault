import { getAddress, isAddress } from "viem";
import { createLocalVaultRequestId, LOCAL_VAULT_MAX_ENVELOPE_BYTES } from "./envelope";

const HOST = "com.donnywork.stealthvault";
const methods = new Set(["ping", "getAccounts", "signTransaction", "personal_sign", "stealthScan"]);
const validId = /^[A-Za-z0-9_-]{1,64}$/;
type Pending = { resolve(text: string): void; reject(error: Error): void };
type NativePort = Pick<chrome.runtime.Port, "postMessage" | "onMessage" | "onDisconnect" | "disconnect">;

function record(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function checkSize(text: string) {
  if (new TextEncoder().encode(text).length > LOCAL_VAULT_MAX_ENVELOPE_BYTES)
    throw new Error("StealthVault envelope exceeds 32 KiB.");
}

// One port per open review. Chrome serializes and frames the objects. Only the
// wallet page opens the port, and leaving the review closes it at both ends.
export class NativeVaultClient {
  private readonly pending = new Map<string, Pending>();
  private closed = false;

  constructor(private readonly port: NativePort) {
    port.onMessage.addListener((message: unknown) => this.receive(message));
    port.onDisconnect.addListener(() => {
      const reason = chrome.runtime.lastError?.message;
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
        const hint = error.code === "unavailable" ? " Unlock the vault and enter “listen on”." : "";
        pending.reject(new Error(`${error.code.slice(0, 64)}: ${error.message.slice(0, 500)}${hint}`));
      } else {
        if (!record(message.result)) throw new Error("Malformed StealthVault result.");
        this.pending.delete(message.id);
        pending.resolve(text);
      }
    } catch (error) {
      this.close(error instanceof Error ? error.message : "Invalid StealthVault response.");
    }
  }

  async accounts(): Promise<string[]> {
    const request = (method: string) =>
      this.exchange(JSON.stringify({ v: 1, id: createLocalVaultRequestId(), method }));
    const ping = JSON.parse(await request("ping")).result;
    if (Object.keys(ping).length !== 1 || ping.ready !== true)
      throw new Error("StealthVault returned an invalid readiness response.");
    const result = JSON.parse(await request("getAccounts")).result;
    if (Object.keys(result).length !== 1 || !Array.isArray(result.accounts) ||
        !result.accounts.every((address: unknown) =>
          typeof address === "string" && isAddress(address) && getAddress(address) === address) ||
        new Set(result.accounts).size !== result.accounts.length)
      throw new Error("StealthVault returned an invalid account list.");
    return result.accounts;
  }

  close(reason = "StealthVault review closed.") {
    if (this.closed) return;
    this.closed = true;
    for (const pending of this.pending.values()) pending.reject(new Error(reason));
    this.pending.clear();
    this.port.disconnect();
  }
}

// Call directly from a user gesture so Chrome can show the optional permission prompt.
export async function connectNativeVault(signal: AbortSignal): Promise<NativeVaultClient> {
  if (!await chrome.permissions.request({ permissions: ["nativeMessaging"] }))
    throw new Error("Allow native messaging to connect to StealthVault.");
  signal.throwIfAborted();
  return new NativeVaultClient(chrome.runtime.connectNative(HOST));
}
