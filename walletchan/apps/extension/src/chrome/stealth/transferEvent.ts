import { encodeEventTopics, erc20Abi, numberToHex, type Address, type TransactionReceipt } from "viem";

export function hasExactTransfer(
  receipt: Pick<TransactionReceipt, "logs">, token: Address, from: Address, to: Address, amount: string,
) {
  const topics = encodeEventTopics({ abi: erc20Abi, eventName: "Transfer", args: { from, to } });
  const data = numberToHex(BigInt(amount), { size: 32 });
  return receipt.logs.some(log =>
    !log.removed &&
    log.address.toLowerCase() === token.toLowerCase() &&
    log.topics.length === topics.length &&
    topics.every((topic, index) => log.topics[index]?.toLowerCase() === topic) &&
    log.data.toLowerCase() === data,
  );
}
