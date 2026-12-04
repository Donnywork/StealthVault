import { Point, getPublicKey, getSharedSecret } from "@noble/secp256k1";
import { bytesToHex, getAddress, hexToBytes, keccak256, type Hex } from "viem";
import type { ScanRow } from "./scanState";
import { parseMetaAddress } from "./metaAddress";
import type { ViewingScanner } from "./repository";

const utf8 = new TextEncoder();
export function viewingCode(digest: ArrayBuffer) {
  return bytesToHex(new Uint8Array(digest, 0, 6)).slice(2).toUpperCase().match(/.{4}/g)!.join(" ");
}
export function verifyViewingKey(secret: Uint8Array, meta: string) {
  if (secret.length !== 32 || bytesToHex(getPublicKey(secret, true)).slice(2) !== parseMetaAddress(meta).slice(68))
    throw new Error("The viewing key does not match the registered account.");
}
function binding(accountId: string, address: string, meta: string) {
  return utf8.encode(JSON.stringify(["stealthvault/scan/v1", accountId, address.toLowerCase(), meta]));
}
export async function sealViewingKey(key: CryptoKey, secret: Uint8Array<ArrayBuffer>, accountId: string, address: string, meta: string): Promise<ViewingScanner> {
  verifyViewingKey(secret, meta);
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const encrypted = await crypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: binding(accountId, address, meta) }, key, secret);
  return { accountId, address, meta, iv: bytesToHex(iv).slice(2), ciphertext: bytesToHex(new Uint8Array(encrypted)).slice(2), cursor: null, checkpoint: null };
}
export async function openViewingKey(key: CryptoKey, record: ViewingScanner) {
  const bytes = (v: string) => new Uint8Array(hexToBytes(`0x${v}`));
  const secret = new Uint8Array(await crypto.subtle.decrypt({ name: "AES-GCM", iv: bytes(record.iv),
    additionalData: binding(record.accountId, record.address, record.meta) }, key, bytes(record.ciphertext)));
  try { verifyViewingKey(secret, record.meta); } catch (e) { secret.fill(0); throw e; }
  return secret;
}

// ERC-5564 scheme 1 hashes the compressed shared point. A tag alone never establishes ownership.
export function findViewedPayments(secret: Uint8Array, meta: string, rows: readonly Pick<ScanRow, "ephemeralPubKey" | "viewTag" | "stealthAddress">[]) {
  verifyViewingKey(secret, meta);
  const spending = Point.fromHex(parseMetaAddress(meta).slice(2, 68));
  return rows.filter(row => {
    const shared = getSharedSecret(secret, row.ephemeralPubKey.slice(2), true);
    try {
      const hash = keccak256(shared);
      if (Number.parseInt(hash.slice(2, 4), 16) !== row.viewTag) return false;
      const pub = spending.add(Point.fromHex(getPublicKey(hash.slice(2), true)));
      const address = `0x${keccak256(pub.toRawBytes(false).subarray(1)).slice(-40)}` as Hex;
      return getAddress(address) === getAddress(row.stealthAddress);
    } finally { shared.fill(0); }
  }).map(row => row.stealthAddress);
}
