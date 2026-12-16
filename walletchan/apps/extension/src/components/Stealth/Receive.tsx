import { Button, Text, VStack } from "@chakra-ui/react";
import { useState, type ReactNode } from "react";
import { Registration } from "./Registration";
import { ArchiveVault } from "./ArchiveVault";
import { receiptMessage, type CheckedReceipt } from "./receiptStatus";
import { CopyValue } from "./CopyValue";
import { EnvelopeExchange } from "./EnvelopeExchange";
import { displayAmount, USDC, type Asset } from "./model";
import { Explorer } from "./Explorer";
import { pendingVaultRequests, type Wallet, type WalletState } from "./useStealthWallet";

export function ReceiptStatus({
  hash,
  result,
  check,
  busy,
  checking,
  children,
}: {
  hash: string;
  result?: CheckedReceipt;
  check: (hash: string) => void;
  busy: boolean;
  checking: boolean;
  children?: ReactNode;
}) {
  return (
    <VStack align="stretch" spacing={2}>
      <Text role="status">{receiptMessage(result)}</Text>
      <Explorer path={`/tx/${hash}`}>Sepolia transaction</Explorer>
      <CopyValue value={hash} label="transaction hash" />
      {(!result || result.status === "pending") && (
        <Button
          variant="outline"
          isDisabled={busy}
          isLoading={checking}
          loadingText="Checking receipt"
          onClick={() => check(hash)}
        >
          Check receipt
        </Button>
      )}
      {children && (!result || (result.status === "pending" && result.receipt === "missing")) && (
        <details>
          <summary>Recover a dropped transaction</summary>
          {children}
        </details>
      )}
    </VStack>
  );
}

export function Receive({
  wallet,
  state,
  owner,
  showSetup = true,
  requestId,
}: {
  wallet: Wallet;
  state: WalletState;
  owner: string;
  ownAddresses?: string[];
  showSetup?: boolean;
  requestId?: string;
}) {
  const [submitted, setSubmitted] = useState<CheckedReceipt | null>(null);
  const [checkingHash, setCheckingHash] = useState<string | null>(null);
  const [submittingRegistration, setSubmittingRegistration] = useState(false);

  const current = pendingVaultRequests(state).find((draft) =>
    showSetup ? draft.kind === "register" : draft.id === requestId,
  );
  const registration = state.withdrawals.find((row) => row.kind === "register");
  const processing = showSetup && (submittingRegistration || registration?.status === "pending");
  const checked = submitted && submitted.hash === current?.uncertainHash ? submitted : undefined;
  const checkReceipt = (hash: string) =>
    void wallet.run(async () => {
      setCheckingHash(hash);
      try {
        setSubmitted(await wallet.call<CheckedReceipt>("checkReceipt", { hash }));
      } finally {
        setCheckingHash(null);
      }
    });
  const exchange = current && (
    <>
    {current.uncertainHash && (
      <ArchiveVault hash={current.uncertainHash} wallet={wallet} onArchived={setSubmitted} />
    )}
    <EnvelopeExchange
      key={current.id + (current.uncertainHash ?? "")}
      envelope={current.envelope}
      allowDesktop={!current.uncertainHash}
      busy={wallet.busy}
      instruction={
        current.uncertainHash
          ? "Use the signed response for this hash from StealthVault history to resend the same transaction."
          : "In StealthVault, choose sign. Compare the decoded action, recipient, amount and fee before approving."
      }
      submitLabel={current.uncertainHash ? "Retry same signed transaction" : "Verify and broadcast"}
      submit={async (response) => {
        const registering = showSetup && current.kind === "register";
        try {
          await wallet.run(async () => {
            if (registering) setSubmittingRegistration(true);
            try {
              setSubmitted(await wallet.call<CheckedReceipt>("submitVault", { id: current.id, response }));
            } catch (error) {
              if (!registering || current.uncertainHash) throw error;
              // The initial broadcast may have reached Sepolia even if its response was lost.
              const saved = await wallet.call<WalletState>("state").catch(() => null);
              if (!pendingVaultRequests(saved).some((draft) => draft.id === current.id && draft.uncertainHash)) throw error;
            }
          });
        } finally {
          if (registering) setSubmittingRegistration(false);
        }
      }}
    />
    </>
  );
  return (
    <VStack align="stretch" spacing={4}>
      {!showSetup && !current && !submitted && (
        <Text color="fg.secondary">No pending approval for this account.</Text>
      )}
      {showSetup && registration?.status === "unknown" && !current && (
        <Text role="status">Previous registration archived. Its outcome is unknown. Check Activity for the hash.</Text>
      )}
      {showSetup && (
        <Registration
          key={JSON.stringify([
            owner,
            state.enabled,
            state.rpcUrl,
            current?.id,
            registration?.hash,
            registration?.status,
          ])}
          owner={owner}
          wallet={wallet}
          state={state}
          submitting={submittingRegistration}
          submission={registration}
          draft={current}
          recovery={current?.uncertainHash && exchange}
          onPrepared={() => setSubmitted(null)}
        />
      )}
      {current && !(processing && current.uncertainHash) && (
        <VStack align="stretch" spacing={4} display={processing ? "none" : undefined}>
          {current.intent && (
            <VStack align="stretch" spacing={1} bg="surface.raised" borderRadius="lg" p={3}>
              <Text fontWeight="600">
                {
                  {
                    register: "Register meta-address",
                    withdraw: "Send",
                    approve: "Approve USDC",
                    swap: "Swap",
                  }[current.intent.kind]
                }
              </Text>
              <Text fontSize="sm">From</Text>
              <CopyValue label="sender" value={current.from ?? owner} />
              {current.intent.kind === "withdraw" && (
                <>
                  <Text fontSize="sm">To</Text>
                  <CopyValue label="recipient" value={current.intent.recipient} />
                  <Text>{displayAmount(current.intent.amount, current.intent.asset as Asset)}</Text>
                </>
              )}
              {(current.intent.kind === "swap" || current.intent.kind === "approve") && (
                <Text>
                  {displayAmount(current.intent.amount, current.intent.sell === "eth" ? "eth" : USDC)}
                </Text>
              )}
              {current.intent.kind === "swap" && (
                <Text>
                  Minimum received ·{" "}
                  {displayAmount(current.intent.minimum, current.intent.sell === "eth" ? USDC : "eth")}
                </Text>
              )}
              {current.maxFeeWei && (
                <Text fontSize="sm" color="fg.secondary">
                  Maximum network fee · {displayAmount(current.maxFeeWei, "eth")}
                </Text>
              )}
            </VStack>
          )}
          {current.ownDestination && (
            <Text role="alert" color="status.warning.fg">
              This transfer publicly links another wallet account to this payment.
            </Text>
          )}
          {current.uncertainHash ? (
            <ReceiptStatus
              hash={current.uncertainHash}
              result={checked}
              check={checkReceipt}
              busy={wallet.busy}
              checking={checkingHash === current.uncertainHash}
            >
              {exchange}
            </ReceiptStatus>
          ) : (
            exchange
          )}
          {!current.uncertainHash && (
            <Button
              variant="link"
              isDisabled={wallet.busy}
              onClick={() =>
                void wallet.run(async () => {
                  await wallet.call("cancelVault", { id: current.id });
                })
              }
            >
              Discard vault request
            </Button>
          )}
        </VStack>
      )}
      {submitted && !(showSetup && registration?.hash === submitted.hash) && submitted.hash !== current?.uncertainHash && (
        <ReceiptStatus
          hash={submitted.hash}
          result={submitted}
          check={checkReceipt}
          busy={wallet.busy}
          checking={checkingHash === submitted.hash}
        />
      )}
    </VStack>
  );
}
