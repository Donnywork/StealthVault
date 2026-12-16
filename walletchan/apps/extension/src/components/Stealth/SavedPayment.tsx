import { supportsDesktopAccess } from "@/chrome/localVault/nativeClient";
import { Alert, AlertIcon, Button, Checkbox, Text, VStack } from "@chakra-ui/react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { reviewDesktopPayment, publishDesktopPayment } from "@/chrome/stealth/desktopPayment";
import { DesktopVaultAction } from "./DesktopVaultAction";
import { useTerminalMode } from "./terminalMode";
import { useSavedPayment } from "./useSavedPayment";
import { EnvelopeExchange } from "./EnvelopeExchange";
import { PaymentReview } from "./PaymentReview";
import { assetLabel } from "./model";
import { SendFees, type ReviewFees } from "./SendFees";
import { paymentStepLabel, type SendPreview } from "./sendModel";
import type { Wallet } from "./useStealthWallet";

interface SavedPaymentProps {
  item: SendPreview;
  wallet: Wallet;
  editable: boolean;
  offline?: boolean;
  sender: ReactNode;
  navigation?: ReactNode;
  onRevised(id: string): void;
  onNetwork(): void;
  onExit(): void;
}

export function SavedPayment({
  item,
  wallet,
  editable,
  offline,
  sender,
  navigation,
  onRevised,
  onNetwork,
  onExit,
}: SavedPaymentProps) {
  const { busy } = wallet;
  const terminalMode = useTerminalMode();
  const [separateApprovals,setSeparateApprovals] = useState(false);
  const delivery = useRef<AbortController | null>(null);
  const [publishing, setPublishing] = useState(false);
  useEffect(() => () => delivery.current?.abort(), [item.id]);
  const grouped = offline && !separateApprovals && !terminalMode && !item.transferData && ["ETH", "USDC"].includes(assetLabel(item.asset))
    && supportsDesktopAccess();
  const [choice, setChoice] = useState<{
    id: string; hash: string; reason: "replaced" | "unverified" | "interrupted";
  }>();
  const last = item.steps.filter(step => step.hash).at(-1);
  const archive = item.status === "pending" && choice?.id === item.id && last?.hash === choice.hash
    ? choice : undefined;
  const [editingFee, setEditingFee] = useState(false);
  const { request, next, reverted, submitting, watching, submit, dismiss, discard } = useSavedPayment(
    item,
    wallet,
    editable,
    onExit,
    !!archive,
  );
  const review = item.status === "review";
  const confirmed = item.status === "confirmed";
  const desktopReview = grouped && review && !request && !publishing;
  const editAction = review && (
    <Button variant={desktopReview ? "ghost" : "secondary"} isDisabled={busy} onClick={() => void discard()}>
      {editable ? "Back to edit" : "Discard draft"}
    </Button>
  );
  const revise = (atomic: boolean, fees?: ReviewFees) =>
    void wallet.run(async () => {
      const updated = await wallet.call<SendPreview>("reviseSend", { id: item.id, atomic, fees });
      onRevised(updated.id);
    });
  const status =
    next?.status === "reverted"
      ? `${paymentStepLabel(next.label)} reverted on Sepolia.`
      : submitting && next?.status === "ready"
        ? `Submitting · ${paymentStepLabel(next.label)}`
        : next?.status === "pending"
          ? `Awaiting Sepolia receipt · ${paymentStepLabel(next.label)}`
          : "";
  return (
    <PaymentReview
      item={item}
      sender={sender}
      navigation={navigation}
      feePicker={
        review && !submitting ? (
          <SendFees
            item={item}
            busy={busy}
            open={editingFee}
            setOpen={setEditingFee}
            apply={(fees) => revise(item.atomic, fees)}
          />
        ) : undefined
      }
      deliveryOption={
        review &&
        !submitting && !offline &&
        assetLabel(item.asset) !== "raw units" && (
          <VStack align="stretch" spacing={1}>
            <Checkbox
              isChecked={item.atomic}
              isDisabled={busy}
              onChange={(e) => revise(e.target.checked)}
              aria-describedby="one-transaction-help"
            >
              Send in one transaction
            </Checkbox>
            <Text id="one-transaction-help" fontSize="xs" color="fg.secondary">
              Send the funds and post the notice together. If either fails, the recipient receives no
              funds. You may still pay a network fee. Your sending account must already be set up to
              batch transactions on Sepolia.
            </Text>
          </VStack>
        )
      }
      onNetwork={onNetwork}
      onBack={review && editable && !submitting ? () => void discard() : onExit}
      isBackDisabled={busy && (confirmed || (review && !submitting))}
      actionNotice={
        review && item.insufficientBalance && !wallet.error ? (
          <Alert status="warning" fontSize="sm">
            <AlertIcon />
            Insufficient ETH for the payment and maximum fee.
            <Button
              size="xs"
              variant="link"
              ml={2}
              isDisabled={busy}
              onClick={() => revise(item.atomic)}
            >
              Check balance
            </Button>
          </Alert>
        ) : (
          wallet.error && (
            <Alert role="alert" status="error" fontSize="sm">
              <AlertIcon />
              {wallet.error}
            </Alert>
          )
        )
      }
      progress={
        archive ? (
          <VStack spacing={2} align="stretch">
            <Text fontSize="sm">
              Some transfers may have succeeded. Check each hash before paying again.
              Archiving keeps the results in Activity. It cannot undo transfers or cancel signed transactions.
            </Text>
            <Button variant="secondary" isDisabled={busy} onClick={() => void wallet.run(async () => {
              await wallet.call("archiveSend", archive);
              onExit();
            })}>
              {archive.reason === "replaced" ? "Verify nonce and archive"
                : archive.reason === "unverified" ? "Verify finalized receipt and archive" : "Verify all steps and archive"}
            </Button>
            <Button variant="ghost" isDisabled={busy} onClick={() => setChoice(undefined)}>Keep checking</Button>
          </VStack>
        ) : request || status || item.status === "pending" ? (
          <VStack spacing={1} align="stretch">
            {request && next && request.index === item.steps.indexOf(next) ? (
              <EnvelopeExchange
                key={request.envelope}
                envelope={request.envelope}
                busy={busy}
                instruction={`Step ${request.index + 1} of ${item.steps.length} · ${paymentStepLabel(next.label)}. In StealthVault, choose sign, review the payment, and paste the signed response here.`}
                submitLabel="Submit signed transaction"
                submit={(response) => void submit(response)}
              />
            ) : status && <Text role="status" fontSize="sm" fontWeight="600">{status}</Text>}
            {watching && (
              <Text fontSize="xs" color="fg.secondary">
                Checking the receipt automatically while this screen is open.
              </Text>
            )}
            {!publishing && !submitting && item.status === "pending" && last?.hash && (
              <>
                {reverted && <Text fontSize="sm">Retry is available once Sepolia finalizes the revert.</Text>}
                {!request && !watching && !reverted && (
                  <Text fontSize="xs" color="fg.secondary">
                    Resume payment checks the saved hash and continues the remaining steps.
                  </Text>
                )}
                {next?.status === "pending" && (
                  <>
                    <Button variant="link" isDisabled={busy}
                      onClick={() => setChoice({ id: item.id, hash: last.hash!, reason: "replaced" })}>
                      Was this transaction replaced?
                    </Button>
                    {(item.atomic || item.steps.indexOf(next) > 0) && (
                      <Button variant="link" isDisabled={busy}
                        onClick={() => setChoice({ id: item.id, hash: last.hash!, reason: "unverified" })}>
                        Missing transfer or announcement event?
                      </Button>
                    )}
                  </>
                )}
                {(reverted || item.steps.some(step => step.status === "confirmed")) && (
                  <Button variant="link" isDisabled={busy}
                    onClick={() => setChoice({ id: item.id, hash: last.hash!, reason: "interrupted" })}>
                    {reverted ? "Stop after a revert" : "Check an earlier receipt"}
                  </Button>
                )}
              </>
            )}
          </VStack>
        ) : undefined
      }
      confirmAction={
        archive ? null : publishing ? <Text role="status">Payment approved. Sending each step and checking its receipt…</Text>
        : desktopReview ? (
          <VStack align="stretch" spacing={2}>
            <DesktopVaultAction
              label="Review payment in StealthVault"
              waitingInstruction="Review the amount, recipient and maximum fee there. After you approve, return here to follow the payment."
              disabled={busy || editingFee || item.insufficientBalance}
              onUnsupported={() => setSeparateApprovals(true)}
              request={client => reviewDesktopPayment(item.id, wallet.call, client)}
              onResult={approved => {
                const controller = new AbortController();
                delivery.current = controller;
                setPublishing(true);
                void wallet.run(() => publishDesktopPayment(approved, wallet.call, controller.signal)).finally(() => {
                  if (!controller.signal.aborted) setPublishing(false);
                });
              }}
            />
            {editAction}
          </VStack>
        )
        : confirmed ? (
          <Button variant="brand" isDisabled={busy} onClick={() => void dismiss()}>
            Done
          </Button>
        ) : (
          <Button
            variant={request ? "secondary" : "brand"}
            isDisabled={busy || editingFee || (review && item.insufficientBalance)}
            isLoading={submitting}
            loadingText="In progress"
            onClick={() => void submit()}
          >
            {request ? "Refresh signing request" : offline && review ? "Get StealthVault request" : review ? "Confirm payment" : reverted ? "Retry reverted step" : "Resume payment"}
          </Button>
        )
      }
      rejectAction={!desktopReview && !publishing && editAction}
    />
  );
}
