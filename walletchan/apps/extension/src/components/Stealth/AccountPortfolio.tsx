import { Box, Button, HStack, Image, Text, VStack } from "@chakra-ui/react";
import { ChevronRightIcon } from "@chakra-ui/icons";
import { blo } from "blo";
import { formatTokenAmountFromBase } from "@/lib/tokenFormatUtils";
import PortfolioTabs, { type PortfolioTabsProps } from "@/components/PortfolioTabs";
import type { Account, LocalVaultAccount } from "@/chrome/types";
import { StealthDialog } from "./StealthDialog";
import { useStealthWallet } from "./useStealthWallet";
import { usePublicSepoliaBalances } from "./usePublicSepoliaBalances";
import { accountBalances } from "./accountBalances";
import { AddressActivity } from "./AddressActivity";
import { assetLabel, displayAmount } from "./model";

type HomeProps = PortfolioTabsProps & { openAddress: (child: string) => void };
export function AccountPortfolio({ owner, ...props }: HomeProps & { owner: Account | null }) {
  if (owner?.type === "localVault" && owner.stealthParentId) {
    const parent = props.accounts?.find((a) => a.id === owner.stealthParentId && a.type === "localVault");
    return parent ? (
      <StealthDialog
        key={owner.id}
        account={parent}
        ownAddresses={props.accounts?.map((a) => a.address) ?? []}
        initialAddress={owner.address}
        embedded
        onClose={() => {}}
      />
    ) : (
      <Text color="fg.secondary">Restore the owning StealthVault account to open this stealth address.</Text>
    );
  }
  return owner?.type === "localVault" ? (
    <LocalHome key={owner.id} owner={owner} {...props} />
  ) : (
    <PortfolioTabs
      {...props}
      activitySupplement={owner?.type === "privateKey" || owner?.type === "seedPhrase"
        ? (filter, visible, hidden) => (!filter || filter === 11155111)
          ? <SenderActivity key={owner.id} id={owner.id} visible={visible} hidden={hidden} />
          : null
        : undefined}
    />
  );
}
function SenderActivity({ id, visible, hidden }: { id: string; visible(value: boolean): void; hidden: boolean }) {
  const wallet = useStealthWallet(id);
  const state = wallet.state;
  if (!state?.archivedSends?.length && !state?.pendingSends.length) return null;
  return <AddressActivity wallet={wallet} state={{ ...state, withdrawals: [] }} hidden={hidden} visible={visible} />;
}

function LocalHome({ owner, openAddress, ...props }: HomeProps & { owner: LocalVaultAccount }) {
  const wallet = useStealthWallet(owner.id);
  const state = wallet.state;
  const balances = usePublicSepoliaBalances(wallet.call, state?.enabled ? state.rpcUrl : undefined, props.refreshTrigger);
  const funded = (state?.matches ?? []).filter((m) => m.balances.length);
  return (
    <PortfolioTabs
      {...props}
      accountTokens={balances.tokens}
      additionalBalance={(s) => ({ chainId: 11155111, usd: accountBalances(funded, s.tokens).usd })}
      balanceDetail={(s) =>
        (funded.length || balances.tokens || balances.failed) ? (
          <Box px={2} aria-label="Sepolia balances">
            {balances.failed && <Text fontSize="sm" color="fg.secondary">Couldn’t refresh this account’s Sepolia balance.</Text>}
            {accountBalances(funded, s.tokens, balances.tokens).combined.map((b) => (
              <Text key={b.asset} fontSize="sm" color="fg.secondary">
                {s.hideValue ? "••••" : formatTokenAmountFromBase(b.amount.toString(), b.decimals)}{" "}
                {b.symbol ?? (assetLabel(b.asset) === "raw units" ? b.asset : assetLabel(b.asset))} · {b.privateOnly ? "In private addresses" : "Sepolia"}
              </Text>
            ))}
          </Box>
        ) : null
      }
      addressAssets={(filter, hidden, search) => {
        const query = search.trim().toLowerCase();
        const rows = funded.filter((m) =>
          [m.stealthAddress, "stealth address", ...m.balances.map((b) => assetLabel(b.asset))].some((t) =>
            t.toLowerCase().includes(query),
          ),
        );
        if ((filter && filter !== 11155111) || !rows.length) return null;
        return (
          <VStack align="stretch" spacing={2} mt={4}>
            <Text fontWeight="600" fontSize="sm">
              Stealth addresses
            </Text>
            {rows.map((m) => (
              <Button
                key={m.stealthAddress}
                h="auto"
                minH={16}
                py={3}
                px={3}
                variant="outline"
                justifyContent="space-between"
                onClick={() => openAddress(m.stealthAddress)}
              >
                <HStack minW={0} textAlign="left">
                  <Image alt="" src={blo(m.stealthAddress as `0x${string}`)} boxSize={8} borderRadius="md" />
                  <Box>
                    <Text fontFamily="mono" fontSize="sm">
                      {m.stealthAddress.slice(0, 8)}…{m.stealthAddress.slice(-6)}
                    </Text>
                    <Text color="fg.secondary" fontWeight="normal" fontSize="xs">
                      Ethereum Sepolia
                    </Text>
                    <Text fontSize="xs" color="fg.secondary" whiteSpace="normal">
                      {m.balanceAt ? "Balance checked " + new Date(m.balanceAt).toLocaleString() : "Balance check time unavailable"}
                    </Text>
                  </Box>
                </HStack>
                <HStack>
                  <Box textAlign="right">
                    {m.balances.map((b) => (
                      <Text key={b.asset} fontSize="sm">
                        {hidden ? "••••" : displayAmount(b.amount, b.asset)}
                      </Text>
                    ))}
                  </Box>
                  <ChevronRightIcon />
                </HStack>
              </Button>
            ))}
          </VStack>
        );
      }}
      refreshAddresses={
        state?.enabled
          ? () =>
              wallet.run(async () => {
                balances.refresh();
                for (const m of state.matches)
                  await wallet.call("refresh", { stealthAddress: m.stealthAddress });
              })
          : undefined
      }
      activitySupplement={(filter, visible, hidden) =>
        state && (!filter || filter === 11155111) ? (
          <AddressActivity wallet={wallet} state={state} hidden={hidden} visible={visible} openAddress={openAddress} />
        ) : null
      }
    />
  );
}
