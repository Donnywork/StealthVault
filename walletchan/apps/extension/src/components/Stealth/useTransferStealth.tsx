import { lazy, Suspense, useState, type ReactNode } from "react";
import type { PortfolioToken } from "@/chrome/portfolio/api";
import type { Account } from "@/chrome/types";
import type { TransferAccountType } from "@/components/Transfer/types";
import { SepoliaSwitch } from "./SepoliaSwitch";

const PrivateSend = lazy(() => import("./Send").then((m) => ({ default: m.Send })));

const SEPOLIA_CHAIN_ID = 11155111;

// Stealth payments started from the public Send screen. Once a recipient is
// chosen, `screen` replaces the Send form: StealthVault on another network first
// sees the Sepolia switch, then the private Send screen.
export function useTransferStealth({
  accounts,
  accountType,
  fromAddress,
  chainId,
  chainName,
  token,
  amount,
  isNativeToken,
  hexData,
  onExit,
}: {
  accounts: Account[];
  accountType: TransferAccountType;
  fromAddress: string;
  chainId: number;
  chainName: string;
  token: PortfolioToken | null;
  amount: string;
  isNativeToken: boolean;
  hexData: string;
  onExit: () => void;
}) {
  const [stealthRecipient, setStealthRecipient] = useState<string | null>(null);
  const [privateSepolia, setPrivateSepolia] = useState(false);
  const account = accounts.find(
    (a) =>
      a.type === accountType &&
      a.address.toLowerCase() === fromAddress.toLowerCase() &&
      (a.type === "localVault" || a.type === "privateKey" || a.type === "seedPhrase"),
  );
  const open = (recipient: string) => {
    setPrivateSepolia(false);
    setStealthRecipient(recipient);
  };

  let screen: ReactNode = null;
  if (account && stealthRecipient !== null) {
    if (account.type === "localVault" && chainId !== SEPOLIA_CHAIN_ID && !privateSepolia) {
      screen = (
        <SepoliaSwitch
          address={fromAddress}
          chainId={chainId}
          chainName={chainName}
          onBack={() => setStealthRecipient(null)}
          onSwitch={() => setPrivateSepolia(true)}
        />
      );
    } else {
      const carryAsset = chainId === SEPOLIA_CHAIN_ID ||
        (token?.contractAddress === "native" && token.symbol === "ETH");
      screen = (
        <Suspense fallback={null}>
          <PrivateSend
            key={account.id}
            account={account}
            initialRecipient={stealthRecipient}
            initialToken={carryAsset ? token : null}
            initialAmount={amount}
            initialData={carryAsset && isNativeToken ? hexData : ""}
            onBack={() => setStealthRecipient(null)}
            onExit={onExit}
          />
        </Suspense>
      );
    }
  }

  return { account, open, screen };
}
