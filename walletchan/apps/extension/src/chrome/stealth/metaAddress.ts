import { Point } from "@noble/secp256k1";
import type { Hex } from "viem";

export function parseMetaAddress(text: string): Hex {
  const match = /^st:[^:\s]+:0x((?:02|03)[0-9a-fA-F]{64})((?:02|03)[0-9a-fA-F]{64})$/.exec(text.trim());
  if (!match) throw new Error("Enter a stealth meta-address with two compressed public keys");
  const spending = match[1].toLowerCase();
  const viewing = match[2].toLowerCase();
  if (spending === viewing) throw new Error("Spending and viewing keys must differ");
  try {
    Point.fromHex(spending);
    Point.fromHex(viewing);
  } catch {
    throw new Error("Invalid stealth meta-address curve point");
  }
  return `0x${spending}${viewing}`;
}
