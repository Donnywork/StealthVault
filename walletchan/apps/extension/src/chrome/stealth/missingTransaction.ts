import { TransactionNotFoundError, TransactionReceiptNotFoundError, type Address, type Hex } from "viem";
import type { StealthClient } from "./rpc";

// Call only after verifying the Sepolia deployment. A missing hash by itself
// doesn't prove that the original signature can no longer be used.
export async function assertMissingTransaction(
  client: StealthClient, address: Address, hash: Hex, nonce: number,
) {
  const count = await client.getTransactionCount({ address, blockTag: "finalized" });
  if (!Number.isSafeInteger(count) || count <= nonce)
    throw Error("Wait until a finalized transaction has used this nonce.");
  const transaction = await client.getTransaction({ hash }).catch(error => {
    if (!(error instanceof TransactionNotFoundError)) throw error;
    return null;
  });
  const receipt = await client.getTransactionReceipt({ hash }).catch(error => {
    if (!(error instanceof TransactionReceiptNotFoundError)) throw error;
    return null;
  });
  if (transaction !== null || receipt !== null)
    throw Error("The original transaction is still available. Check its receipt.");
}
