import { Button, Flex, FormControl, FormHelperText, FormLabel, Input, Text, VStack } from "@chakra-ui/react";
import { useEffect, useRef, useState } from "react";
import { InlineDisclosure } from "@/components/ui";
import { EnvelopeExchange } from "./EnvelopeExchange";
import { WalletScanningChoice, WalletScanStatus } from "./WalletScanning";
import { Explorer } from "./Explorer";
import { completedScanMessage, DEPLOY_BLOCK, parseBlock, type ScanResult } from "./model";
import type { Wallet, WalletState } from "./useStealthWallet";

type Props = { wallet: Wallet; state: WalletState };
export function Scan({ wallet, state }: Props) {
  if (state.pairing) return <WalletScanningChoice wallet={wallet} state={state} />;
  if (!state.walletScan) return <VaultScan wallet={wallet} state={state} />;
  return <VStack align="stretch" spacing={3}>
    <WalletScanStatus wallet={wallet} state={state} />
    {state.enabled && <InlineDisclosure label="Scan with StealthVault or search older payments">
      <VaultScan wallet={wallet} state={state} />
    </InlineDisclosure>}
  </VStack>;
}

function VaultScan({ wallet, state }: Props) {
  const batch = state.pendingScan;
  const [scanNotice, setScanNotice] = useState("");
  const [start, setStart] = useState("");
  const [scanning, setScanning] = useState(false);
  const [pauseRequested, setPauseRequested] = useState(false);
  const scanGeneration = useRef(0);
  useEffect(
    () => () => {
      ++scanGeneration.current;
    },
    [wallet.call, state.rpcUrl],
  );
  const runScan = (response?: string, rescan?: "all" | "block" | "recent") =>
    void wallet.run(async () => {
      const generation = scanGeneration.current;
      setScanNotice("");
      setScanning(true);
      setPauseRequested(false);
      try {
        const firstBlock = rescan === "block" ? parseBlock(start.trim())
          : rescan === "all" ? DEPLOY_BLOCK
          : state.scanProgress?.recent?.floorBlock ?? state.startBlock;
        let result = rescan
          ? await wallet.call<ScanResult>(
              "rescan",
              rescan === "recent" ? { recent: true } : rescan === "all" ? {} : { startBlock: firstBlock },
            )
          : batch && response !== undefined
            ? await wallet.call<ScanResult>("finishScan", { id: batch.id, response })
            : await wallet.call<ScanResult>("scan");
        while ("more" in result && scanGeneration.current === generation)
          result = await wallet.call<ScanResult>("scan");
        if ("done" in result && generation === scanGeneration.current)
          setScanNotice(completedScanMessage(result.throughBlock, result.fromBlock ?? firstBlock, response !== undefined));
      } finally {
        setScanning(false);
        setPauseRequested(false);
      }
    });
  return (
    <VStack align="stretch" spacing={3}>
      <Text fontSize="sm" color="fg.secondary" role="status">
        {batch
          ? "Check these announcements in StealthVault."
          : state.scanProgress?.recent
            ? `Scanning newest first from Sepolia block ${state.scanProgress.recent.latestBlock.toLocaleString()} back to ${state.scanProgress.recent.floorBlock.toLocaleString()}. Next block: ${state.scanProgress.nextBlock.toLocaleString()}.`
          : state.scanProgress
            ? `Next block ${state.scanProgress.nextBlock.toLocaleString()} of ${state.scanProgress.endBlock.toLocaleString()}. Continue to search the remaining history.`
            : scanNotice || (state.checkpoint !== null
              ? `Last scan reached finalized Sepolia block ${state.checkpoint.toLocaleString()}. Scan now checks for newer announcements.`
              : scanning ? "Reading the latest Sepolia block…" : state.startBlock !== null
                ? `The wallet will check finalized Sepolia blocks starting at ${state.startBlock.toLocaleString()}.`
                : "Scan from the latest Sepolia block back through the past 7 days. Payments appear after their blocks finalize.")}
      </Text>
      {batch ? (
        <EnvelopeExchange
          key={batch.id}
          envelope={batch.envelope}
          busy={wallet.busy}
          requestLabel="Scan request for StealthVault"
          copyLabel="Copy scan request"
          instruction="Copy this scan request. In the unlocked StealthVault terminal, enter stealth, then scan, and paste the copied JSON."
          submitLabel="Apply matches"
          submit={runScan}
        />
      ) : scanning ? (
        <Button
          variant="secondary"
          isDisabled={pauseRequested}
          onClick={() => {
            ++scanGeneration.current;
            setPauseRequested(true);
          }}
        >
          {pauseRequested ? "Pausing after this batch…" : "Pause scan"}
        </Button>
      ) : (
        <Button variant="brand" isDisabled={wallet.busy} onClick={() => runScan()}>
          {state.hasMoreScanBlocks ? "Continue scan" : "Scan now"}
        </Button>
      )}
      {state.checkpoint !== null && !batch && !scanning && (
        <Text fontSize="sm" color="fg.secondary">Switched receiving profiles in terminal mode? Start a new scan to include earlier payments.</Text>
      )}
      {(batch || state.scanProgress || state.startBlock !== null || state.checkpoint !== null) && !scanning && (
        <Button variant="secondary" isDisabled={wallet.busy} onClick={() => runScan(undefined, "recent")}>
          Start a new 7-day scan
        </Button>
      )}
      {(!batch || wallet.error) && (
        <InlineDisclosure label="Search older payments">
          <VStack align="stretch" spacing={3} pt={2}>
            <Text fontSize="sm">
              Search from the block where the Sepolia announcement contract was deployed. This
              includes payments announced before you registered.
            </Text>
            <Button
              variant="outline"
              isDisabled={wallet.busy}
              onClick={() => runScan(undefined, "all")}
            >
              Search full history
            </Button>
            <FormControl>
              <FormLabel>Start at a specific block (optional)</FormLabel>
              <FormHelperText fontSize="xs" color="fg.secondary" mb={2}>
                For a specific payment, enter the block from its announcement receipt or an earlier block.
              </FormHelperText>
              <Flex gap={2} wrap="wrap">
                <Input
                  inputMode="numeric"
                  placeholder="Enter a Sepolia block number"
                  flex="1 1 15rem"
                  minW={0}
                  value={start}
                  onChange={(e) => setStart(e.target.value)}
                />
                <Button
                  variant="outline"
                  flex="1 0 auto"
                  isDisabled={wallet.busy || !start.trim()}
                  onClick={() => runScan(undefined, "block")}
                >
                  Search from block
                </Button>
              </Flex>
            </FormControl>
            <Text><Explorer path="/blocks">View latest blocks on Sepolia Etherscan</Explorer></Text>
          </VStack>
        </InlineDisclosure>
      )}
    </VStack>
  );
}
