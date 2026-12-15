export interface BackupStatus { folder: string; file: string; saved: string; automatic: boolean; outdated: boolean; error?: string }
export interface Status { backup?: BackupStatus; minPasswordLength: number; vault: string; unlocked: boolean; accounts: number; pending: number; listening: boolean; extensionId?: string; missing: boolean; lastContact?: string; sharing: boolean; browserOff: boolean; setupError?: string; sharedAccounts?: string[]; confirmedAccounts?: string[]; accountsToAdd?: string[]; balances?: Record<string, AccountBalance> }
export interface Request { ticket: number; browser: boolean; id: string; kind: string; review: string; digest: string; viewing?: ReviewDetail[]; transfer?: Transfer; accounts?: string[] }
export interface Transfer { amount: string; from: string; to: string; fee: string; total: string; contract: boolean; operation?: ReviewDetail[]; money: ReviewDetail[]; technical: ReviewDetail[]; warnings?: string[] }
export interface ReviewDetail { label: string; value: string; hint?: string }
export interface ReceiveCode { address: string; rows: string[] }
export interface Requests { requests: Request[] }
export interface Submitted { request: Request; refused?: string }
export interface Signed { response: string; historyId?: number }
export interface HoldingToken { asset: string; symbol?: string; decimals?: number; ready?: string }
export interface HoldingAmount { asset: string; units: string }
export interface PrivateHolding { balanceAt?: number; address: string; block: number; balances: HoldingAmount[] }
export interface AccountHoldings { tokens: HoldingToken[]; privateAddresses?: PrivateHolding[]; scanBlock?: number; portfolioAt?: number; partial?: boolean }
export interface AccountBalance { holdings?: AccountHoldings; ethWei: string; usdcUnits: string; seen: string }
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
