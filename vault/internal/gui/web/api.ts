export interface Status { minPasswordLength: number; vault: string; unlocked: boolean; accounts: number; pending: number; listening: boolean; extensionId?: string; missing: boolean; lastContact?: string; sharing: boolean }
export interface Request { ticket: number; browser: boolean; id: string; kind: string; review: string; digest: string; transfer?: Transfer }
export interface Transfer { amount: string; from: string; to: string; fee: string; total: string; warnings?: string[] }
export interface ReceiveCode { address: string; rows: string[] }
export interface Requests { requests: Request[] }
export interface Submitted { request: Request; refused?: string }
export interface Signed { response: string; historyId?: number }
export interface Accounts { accounts: string[] }
export interface Profiles { profiles: Record<string, string> }
export interface HistoryEntry { id: number; signedAt: string; summary: string; nonce: number; from: string; to: string; hash: string; requestId: string; review: string; response: string }
export interface History { entries: HistoryEntry[]; more: boolean }
export interface Settings { maxGasText: string; maxGas: number; maxFeePerGasGwei: string; recommendedMaxGas: number; recommendedMaxFeePerGasGwei: string }

// Keep pasted envelopes byte-for-byte intact, including large JSON integers.
export async function api<T>(path: string, body?: object | string): Promise<T> {
  const init: RequestInit = { cache: "no-store", redirect: "error" }
  if (body !== undefined) {
    init.method = "POST"
    init.headers = { "Content-Type": "application/json" }
    init.body = typeof body === "string" ? body : JSON.stringify(body)
  }
  const res = await fetch("/api/" + path, init)
  const value = await res.json()
  if (!res.ok) throw new Error(value.error || "Vault request failed")
  return value
}
