import { erc20Abi, getAddress } from "viem";
import { getStoredResolvedChainById } from "@/lib/chains";
import { getLatestPortfolioHoldingsSnapshotForAddress } from "../portfolio/holdingsCache";
import { accountHoldings } from "./holdings";
import { PINNED_TOKEN } from "../stealth/deployment";
import { readStealthState } from "../stealth/repository";
import { createStealthClient, type StealthClient } from "../stealth/rpc";
import { captureLocalVaultSession } from "./authority";
import type { NativeVaultClient } from "./nativeClient";

async function balanceNetwork() {
  const { enabled, rpcUrl } = await readStealthState();
  if (enabled) return { enabled, rpcUrl };
  const chain = await getStoredResolvedChainById(11155111);
  return { enabled: !!chain && !chain.hidden, rpcUrl: chain?.rpcUrl || "" };
}

export async function reportDesktopBalances(port: NativeVaultClient, shared: string[], isCurrent: () => boolean, profiles?: Record<string, string>, balanceTimes = false) {
  const session = await captureLocalVaultSession();
  const check = () => {
    session.assertCurrent();
    if (!isCurrent()) throw new Error("Desktop connection changed");
  };
  const rpc = createStealthClient(await balanceNetwork(), balanceNetwork, check);
  const state = profiles && await readStealthState();
  await reportSepoliaBalances(rpc, shared, isCurrent, async (account, eth, usdc) => {
    const portfolio = state ? await getLatestPortfolioHoldingsSnapshotForAddress(account).catch(() => null) : null;
    const holdings = profiles && state ? accountHoldings(account, !!profiles[account.toLowerCase()], state, portfolio, balanceTimes) : undefined;
    check();
    await port.reportBalance(account, eth, usdc, holdings);
  });
}

type BalanceClient = Pick<StealthClient, "getChainId" | "getBlockNumber" | "getBalance" | "readContract">;

async function readSepoliaAccount(rpc: BalanceClient, account: string, blockNumber: bigint) {
  const address = getAddress(account);
  const [eth, usdc] = await Promise.all([
    rpc.getBalance({ address, blockNumber }),
    rpc.readContract({ address: PINNED_TOKEN.address, abi: erc20Abi, functionName: "balanceOf", args: [address], blockNumber }),
  ]);
  return { eth, usdc };
}

export async function homeSepoliaBalances(rpc: BalanceClient, account: string) {
  if (await rpc.getChainId() !== 11155111) throw new Error("Choose an Ethereum Sepolia endpoint.");
  const { eth, usdc } = await readSepoliaAccount(rpc, account, await rpc.getBlockNumber());
  return { eth: eth.toString(), usdc: usdc.toString() };
}

export async function reportSepoliaBalances(
  rpc: BalanceClient,
  shared: string[],
  isCurrent: () => boolean,
  report: (account: string, eth: bigint, usdc: bigint) => Promise<void>,
) {
  if (await rpc.getChainId() !== 11155111) return;
  const blockNumber = await rpc.getBlockNumber();
  for (let i = 0; i < shared.length && isCurrent(); i += 4) {
    await Promise.allSettled(shared.slice(i, i + 4).map(async account => {
      const address = getAddress(account);
      const { eth, usdc } = await readSepoliaAccount(rpc, address, blockNumber);
      if (isCurrent()) await report(address, eth, usdc);
    }));
  }
}
