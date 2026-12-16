import type { Hex } from "viem";
import { withStorageLock } from "../storage/lock";
import { assertSecureRpcConfigurationUrl } from "../network/rpcClient";
import { ANNOUNCER_START_BLOCK } from "./deployment";
import {
  assertFundedMatch,
  assertPendingScan,
  assertScanCursor,
  type FundedMatch,
  type PendingScan,
  type ScanCursor,
} from "./announcements";
import { assertPreparedStealthVaultRequest, type PreparedStealthVaultRequest } from "./vaultFlow";
import { assertSend, type PreparedSend } from "./send";
import { assertStealthSubmissions, type Submission } from "./submissions";
export type { Submission } from "./submissions";

import { assertPaymentProofs, type PaymentProof } from "./paymentProof";

export interface VaultDraft {
  accountId: string;
  session: string;
  networkId: string;
  request: PreparedStealthVaultRequest;
  ownDestination: boolean;
  uncertainHash?: Hex;
}

export type StepOutcome = "confirmed" | "reverted" | "unknown" | "unverified";
export type ArchivedSend = PreparedSend & {
  // One final observation per submitted step, in the original journal order.
  outcomes?: StepOutcome[];
  unverified?: { event: "transfer" | "announcement"; blockNumber: string; blockHash: Hex };
};

export interface ViewingScanner {
  accountId: string;
  address: string;
  meta: string;
  ciphertext: string;
  iv: string;
  cursor: ScanCursor | null;
  checkpoint: number | null;
  checkedAt?: number;
  paused?: boolean;
  issue?: "registration" | "check";
}

// The original unscoped fields remain readable for older installations.
// They cannot establish which accounts were present in the desktop vault.
export interface StealthState {
  desktopScans?: Record<string, DesktopScan>;
  scanCooldown?: { retries: number; until: number };
  viewingScanners?: ViewingScanner[];
  enabled: boolean;
  rpcUrl: string;
  networkId: string;
  scanMode?: "history";
  startBlock: number | null;
  checkpoint: number | null;
  cursor: ScanCursor | null;
  pendingScan: PendingScan | null;
  matches: FundedMatch[];
  vaultDrafts: VaultDraft[];
  pendingSends: PreparedSend[];
  archivedSends?: ArchivedSend[];
  submissions: Submission[];
  paymentProofs?: PaymentProof[];
}

type DesktopScan = Pick<StealthState, "scanMode" | "startBlock" | "checkpoint" | "cursor" | "pendingScan"> & {
  profileId?: Hex;
};

export function desktopScan(state: Pick<StealthState, "desktopScans">, address: string): DesktopScan {
  return state.desktopScans?.[address.toLowerCase()] ??
    { startBlock: null, checkpoint: null, cursor: null, pendingScan: null };
}

export function editDesktopScan(state: StealthState, address: string): DesktopScan {
  const progress = desktopScan(state, address);
  (state.desktopScans ??= {})[address.toLowerCase()] = progress;
  return progress;
}

function newState(): StealthState {
  return {
    enabled: false,
    rpcUrl: "",
    networkId: "",
    startBlock: null,
    checkpoint: null,
    cursor: null,
    pendingScan: null,
    matches: [],
    vaultDrafts: [],
    pendingSends: [],
    submissions: [],
  };
}

export function validBlock(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= ANNOUNCER_START_BLOCK;
}

export function decodeStealthState(raw: unknown): StealthState {
  if (raw === undefined) return newState();
  const state = raw as StealthState;
  const invalid = () => {
    throw new Error("Invalid saved Stealth state");
  };
  if (
    !state ||
    typeof state !== "object" ||
    typeof state.enabled !== "boolean" ||
    typeof state.rpcUrl !== "string" ||
    typeof state.networkId !== "string" ||
    (state.enabled && (!state.rpcUrl || !state.networkId)) ||
    (state.scanMode !== undefined && state.scanMode !== "history") ||
    (state.startBlock !== null && !validBlock(state.startBlock)) ||
    (state.checkpoint !== null && !validBlock(state.checkpoint)) ||
    ![state.matches, state.vaultDrafts, state.pendingSends, state.submissions].every(Array.isArray)
  )
    invalid();
  if (state.scanCooldown !== undefined) {
    const cooldown = state.scanCooldown;
    if (!cooldown || !Number.isInteger(cooldown.retries) || cooldown.retries < 1 || cooldown.retries > 5 ||
        !Number.isSafeInteger(cooldown.until) || cooldown.until < 0 || cooldown.until > 8.64e15) invalid();
  }
  if (state.rpcUrl) assertSecureRpcConfigurationUrl(state.rpcUrl);
  if (state.cursor !== null) assertScanCursor(state.cursor);
  if (state.pendingScan !== null) assertPendingScan(state.pendingScan);
  // An unfinished automatic search from the 30-day release has a different floor.
  const recent = state.pendingScan?.startCursor.recent ?? state.cursor?.recent;
  if (recent && recent.days === undefined) {
    state.pendingScan = null;
    state.cursor = null;
  }
  if (state.desktopScans !== undefined) {
    if (!state.desktopScans || typeof state.desktopScans !== "object" || Array.isArray(state.desktopScans)) invalid();
    for (const [owner, scan] of Object.entries(state.desktopScans)) {
      if (!/^0x[0-9a-f]{40}$/.test(owner) || !scan ||
          (scan.scanMode !== undefined && scan.scanMode !== "history") ||
          (scan.startBlock !== null && !validBlock(scan.startBlock)) ||
          (scan.checkpoint !== null && !validBlock(scan.checkpoint))) invalid();
      if (scan.profileId !== undefined && (typeof scan.profileId !== "string" || !/^0x[0-9a-f]{64}$/.test(scan.profileId))) invalid();
      if (scan.cursor !== null) assertScanCursor(scan.cursor);
      if (scan.pendingScan !== null) {
        assertPendingScan(scan.pendingScan);
        if (scan.pendingScan.owner === undefined) {
          // The intermediate per-owner build still asked the vault to scan all
          // owners. Repeat the exact range with a new ID and an owner-bound request.
          scan.cursor = scan.pendingScan.startCursor;
          scan.pendingScan = null;
        } else if (scan.pendingScan.owner.toLowerCase() !== owner) invalid();
      }
    }
  }
  if (state.viewingScanners !== undefined) {
    if (!Array.isArray(state.viewingScanners)) throw new Error("Invalid browser scanners");
    const ids = new Set<string>();
    for (const scan of state.viewingScanners) {
      if (!scan || typeof scan.accountId !== "string" || !scan.accountId || ids.has(scan.accountId) ||
          !/^0x[0-9a-fA-F]{40}$/.test(scan.address) || !/^st:eth:0x(?:0[23][a-f0-9]{64}){2}$/.test(scan.meta) ||
          !/^[0-9a-f]{96}$/.test(scan.ciphertext) || !/^[0-9a-f]{24}$/.test(scan.iv) ||
          (scan.paused !== undefined && typeof scan.paused !== "boolean") ||
          (scan.issue !== undefined && scan.issue !== "registration" && scan.issue !== "check") ||
          (scan.checkedAt !== undefined && (!Number.isSafeInteger(scan.checkedAt) || scan.checkedAt < 0)) ||
          (scan.checkpoint !== null && !validBlock(scan.checkpoint))) throw new Error("Invalid saved browser scanner");
      ids.add(scan.accountId);
      if (scan.cursor !== null) assertScanCursor(scan.cursor);
    }
  }
  state.matches.forEach(assertFundedMatch);
  state.pendingSends.forEach(assertSend);
  if (state.archivedSends !== undefined) {
    if (!Array.isArray(state.archivedSends)) invalid();
    for (const row of state.archivedSends) {
      assertSend(row);
      const evidence = row.unverified;
      if (evidence !== undefined && (!evidence ||
          (evidence.event !== "transfer" && evidence.event !== "announcement") ||
          typeof evidence.blockNumber !== "string" || !/^(0|[1-9][0-9]{0,19})$/.test(evidence.blockNumber) ||
          typeof evidence.blockHash !== "string" || !/^0x[0-9a-f]{64}$/i.test(evidence.blockHash))) invalid();
      if (row.status !== "pending") invalid();
      if (row.outcomes === undefined) {
        if (!row.steps.some(step => step.status === "pending")) invalid();
      } else if (!Array.isArray(row.outcomes) ||
          row.outcomes.length !== row.steps.filter(step => step.hash).length ||
          row.outcomes.some(status => !["confirmed", "reverted", "unknown", "unverified"].includes(status)) ||
          !row.outcomes.some(status => status !== "confirmed")) invalid();
    }
  }
  for (const draft of state.vaultDrafts) {
    if (
      !draft ||
      !draft.accountId ||
      typeof draft.session !== "string" ||
      typeof draft.networkId !== "string" ||
      typeof draft.ownDestination !== "boolean" ||
      (draft.uncertainHash !== undefined && !/^0x[0-9a-f]{64}$/i.test(draft.uncertainHash))
    )
      invalid();
    assertPreparedStealthVaultRequest(draft.request);
  }
  assertStealthSubmissions(state.submissions);
  if (state.paymentProofs !== undefined) assertPaymentProofs(state.paymentProofs);
  return state;
}

// Keep the public profile fingerprint beside scan progress. Importing the
// same ordinary key in another vault can produce a new receiving profile.
export async function bindDesktopProfiles(profiles: Record<string, Hex>) {
  await withStorageLock("local:stealthV1", async () => {
    const raw = (await chrome.storage.local.get("stealthV1")).stealthV1;
    if (!raw?.enabled && !raw?.desktopScans) return;
    if (Object.entries(profiles).every(([owner, id]) => raw.desktopScans?.[owner]?.profileId === id)) return;
    const state = decodeStealthState(raw);
    let changed = false;
    for (const [owner, id] of Object.entries(profiles)) {
      const scan = editDesktopScan(state, owner);
      if (scan.profileId === id) continue;
      // The first pairing also invalidates unverified coverage. If a recent
      // batch was interrupted, include its original window even after a long
      // upgrade delay. History searches already have an explicit start.
      if (!scan.profileId && scan.cursor?.recent) {
        scan.scanMode = "history";
        scan.startBlock = scan.cursor.recent.floorBlock;
      }
      scan.profileId = id;
      scan.cursor = null;
      scan.pendingScan = null;
      scan.checkpoint = null;
      changed = true;
    }
    if (changed) await chrome.storage.local.set({ stealthV1: state });
  });
}

// Run on update even while locked. The same decoder repairs records read
// before onInstalled fires. Never publish a partially validated state.
export async function migrateDesktopScans() {
  await withStorageLock("local:stealthV1", async () => {
    const raw = (await chrome.storage.local.get("stealthV1")).stealthV1;
    if (!raw?.desktopScans) return;
    const before = JSON.stringify(raw.desktopScans);
    const state = decodeStealthState(raw);
    if (JSON.stringify(state.desktopScans) !== before) await chrome.storage.local.set({ stealthV1: state });
  });
}

export async function readStealthState() {
  return decodeStealthState((await chrome.storage.local.get("stealthV1")).stealthV1);
}

/** Mutators do no network work while the storage lock is held. A thrown check commits nothing. */
export function updateStealthState<T>(
  assertCurrent: () => void,
  mutate: (state: StealthState) => T,
) {
  return withStorageLock("local:stealthV1", async () => {
    const state = await readStealthState();
    assertCurrent();
    const result = mutate(state);
    decodeStealthState(state);
    assertCurrent();
    await chrome.storage.local.set({ stealthV1: state });
    return result;
  });
}
