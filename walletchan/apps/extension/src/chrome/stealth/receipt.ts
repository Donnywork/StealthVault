import { BlockNotFoundError, type TransactionReceipt } from "viem";
import type { StealthClient } from "./rpc";

export type VaultReceipt =
  | { status: "confirmed" | "reverted" | "unverified" }
  | { status: "pending"; receipt: "missing" | "noncanonical" }
  | {
      status: "pending";
      receipt: "mined";
      execution: "success" | "reverted";
      blockNumber: string;
      finalizedBlock: string;
    };

export async function checkMinedReceipt(
  client: StealthClient,
  receipt: TransactionReceipt,
  settlement: "included" | "finalized",
): Promise<VaultReceipt> {
  if (
    typeof receipt.blockNumber !== "bigint" ||
    receipt.blockNumber < 0n ||
    !/^0x[0-9a-f]{64}$/i.test(receipt.blockHash)
  )
    throw new Error("The RPC returned an invalid receipt block");
  if (receipt.status !== "success" && receipt.status !== "reverted")
    throw new Error("The RPC returned a receipt with an unknown status");

  let canonical;
  if (settlement === "finalized") {
    const finalized = await client.getBlock({ blockTag: "finalized" });
    if (typeof finalized.number !== "bigint" || !finalized.hash)
      throw new Error("Missing finalized Sepolia block");
    if (receipt.blockNumber > finalized.number) {
      return {
        status: "pending", receipt: "mined", execution: receipt.status,
        blockNumber: receipt.blockNumber.toString(), finalizedBlock: finalized.number.toString(),
      };
    }
    if (receipt.blockNumber === finalized.number) canonical = finalized;
  }
  if (!canonical) {
    try {
      canonical = await client.getBlock({ blockNumber: receipt.blockNumber });
    } catch (error) {
      if (error instanceof BlockNotFoundError) return { status: "pending", receipt: "noncanonical" };
      throw error;
    }
  }
  if (
    canonical.number !== receipt.blockNumber ||
    canonical.hash?.toLowerCase() !== receipt.blockHash.toLowerCase()
  )
    return { status: "pending", receipt: "noncanonical" };
  return { status: receipt.status === "success" ? "confirmed" : "reverted" };
}
