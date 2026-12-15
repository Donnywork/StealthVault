import { allowDesktopAccess } from "@/chrome/localVault/nativeClient";
import { Button, Checkbox, Text, VStack } from "@chakra-ui/react";
import { useEffect, useRef, useState } from "react";
import type { Wallet, WalletState } from "./useStealthWallet";

type Props = { wallet: Wallet; state: WalletState };

export function WalletScanningChoice({ wallet, state }: Props) {
  const scan = state.walletScan;
  const pair = state.pairing;
  const open = (code: string) => wallet.call<void>("enableWalletScan", { code });
  if (pair) return (
    <VStack align="stretch" spacing={2}>
      <Text role="status">Match <strong>{pair.code}</strong> in StealthVault and choose <strong>Allow viewing access</strong>.</Text>
      <Text fontSize="sm">This code expires at {new Date(pair.expires).toLocaleTimeString()}.</Text>
      {!pair.waitingForDesktop && !wallet.busy && <Button onClick={() => void wallet.run(() => open(pair.code))}>Open desktop request</Button>}
      <Button variant="outline" onClick={() => void wallet.run(() => wallet.call("cancelWalletScanPairing", { code: pair.code }), true)}>Cancel setup</Button>
    </VStack>
  );
  return (
    <VStack align="stretch" spacing={1}>
      <Checkbox isChecked={!!scan} isDisabled={!scan && (wallet.busy || !state.enabled)} onChange={e => {
        if (!e.target.checked) {
          void wallet.run(() => wallet.call("disableWalletScan"), true);
          return;
        }
        void wallet.run(async () => {
          if (!await allowDesktopAccess())
            throw new Error("Allow the desktop connection to set up private payment scanning.");
          const pending = await wallet.call<{ code: string }>("prepareWalletScan");
          await wallet.refresh();
          await open(pending.code);
        });
      }}>Let this wallet scan for private payments</Checkbox>
      <Text fontSize="sm" color="fg.secondary">{scan
        ? scan.issue === "registration" ? "Registration changed. Turn scanning off and set it up for the current address."
          : !state.enabled || scan.paused ? "Scanning is paused. Uncheck to remove the saved viewing key."
          : scan.issue ? "The last check failed. Open Scan to try again, or uncheck to remove the saved viewing key."
          : "Viewing access is saved for this account. Uncheck to remove the saved viewing key."
        : "Set up once in StealthVault. This wallet can then recognize the account’s private payments. Spending still requires StealthVault."}</Text>
    </VStack>
  );
}

export function WalletScanStatus({ wallet, state }: Props) {
  const scan = state.walletScan!;
  const generation = useRef(0);
  const [checking, setChecking] = useState(false);
  useEffect(() => () => { ++generation.current; }, [wallet.call, state.rpcUrl]);
  const check = () => void wallet.run(async () => {
    const run = ++generation.current;
    setChecking(true);
    try {
      if (scan.paused) await wallet.call("resumeWalletScan");
      while (generation.current === run) {
        const result = await wallet.call<{ more?: boolean }>("scanInWallet");
        if (!result.more) break;
      }
    } catch (error) {
      if (generation.current === run) throw error;
    } finally { setChecking(false); }
  });
  const stop = (action: "pauseWalletScan" | "disableWalletScan") => {
    ++generation.current;
    void wallet.run(() => wallet.call(action), true);
  };
  const retryAt = scan.retryAt ?? 0;
  const { refresh } = wallet;
  const cooling = retryAt > Date.now();
  useEffect(() => {
    if (!cooling) return;
    const timer = setTimeout(() => void refresh().catch(() => {}), Math.min(retryAt - Date.now() + 1, 2_147_483_647));
    return () => clearTimeout(timer);
  }, [cooling, retryAt, refresh]);
  const paused = !state.enabled || scan.paused;
  const changed = scan.issue === "registration";
  return (
    <VStack align="stretch" spacing={3}>
      <Text fontWeight="semibold">{paused ? "Browser scanning is paused" : cooling ? "Waiting for your Sepolia provider" : scan.issue ? "Browser scanning needs attention" : "Browser scanning is on"}</Text>
      <VStack align="stretch" spacing={1} role="status" fontSize="sm" color="fg.secondary">
        {!state.enabled ? <Text>Enable Sepolia in Network to resume checks.</Text>
          : changed ? <Text>Registration changed. Turn scanning off and set it up again in Receive.</Text>
          : scan.paused ? <Text>Resume to continue from the saved block.</Text>
          : cooling ? <Text>Your progress is saved. Automatic checks can resume after {new Date(retryAt).toLocaleTimeString()} while your wallet is unlocked.</Text>
          : scan.issue ? <Text>The last check failed. Check your Sepolia network settings and try again.</Text>
          : !scan.checkedAt && <Text>{checking ? "Reading the latest Sepolia block…" : "Waiting for the first seven-day scan."}</Text>}
        {scan.recent && <Text>Seven-day range: blocks {scan.recent.latestBlock.toLocaleString()} to {scan.recent.floorBlock.toLocaleString()}.</Text>}
        {scan.nextBlock !== undefined && <Text>Next block: {scan.nextBlock.toLocaleString()}.</Text>}
        {scan.checkpoint != null && scan.nextBlock === undefined && <Text>Caught up through block {scan.checkpoint.toLocaleString()}.</Text>}
        {scan.checkedAt !== undefined && <Text>Last successful check: {new Date(scan.checkedAt).toLocaleString()}. {state.matches.length} private {state.matches.length === 1 ? "address found" : "addresses found"} so far.</Text>}
      </VStack>
      {state.enabled && !changed && !checking && <Button variant="brand" isDisabled={wallet.busy || cooling} onClick={check}>{scan.paused ? "Resume scan" : "Check now"}</Button>}
      {state.enabled && !scan.paused && !changed && <Button variant="secondary" onClick={() => stop("pauseWalletScan")}>Pause scan</Button>}
      <Button variant="outline" onClick={() => stop("disableWalletScan")}>Turn off browser scanning</Button>
      <Text fontSize="xs" color="fg.secondary">Turning off removes the saved viewing key. Payments already found stay in Activity.</Text>
    </VStack>
  );
}
