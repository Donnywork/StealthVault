import { assertSecureRpcConfigurationUrl } from "../network/rpcClient";
import { assertStealthDeployments } from "./deployment";
import { lookupRecipient, lookupRegistration } from "./registry";
import { editDesktopScan, validBlock } from "./repository";
import { createStealthClient, stealthReadFailure } from "./rpc";
import { ScanCooldownError, withScanCooldown } from "./scanPacing";
import { scanAction } from "./scanActions";
import { sendAction } from "./sendActions";
import { openStealthSession, walletStateView, type StealthSession } from "./session";
import { vaultAction } from "./vaultActions";

async function configure(s: StealthSession, m: Record<string, unknown>) {
  if (typeof m.enabled !== "boolean")
    throw new Error("Choose whether to enable the Stealth network");
  if (m.startBlock != null && !validBlock(m.startBlock)) throw new Error("Invalid start block");
  const enabled = m.enabled;
  const rpcUrl = enabled ? assertSecureRpcConfigurationUrl(m.rpcUrl).href : s.state.rpcUrl;
  const start = m.startBlock;
  const networkId = crypto.randomUUID();
  // A submitted Enable action authorizes its explicit validation calls. A concurrent
  // settings change revokes the probe before it can install an obsolete configuration.
  if (enabled) {
    const proposed = { enabled, rpcUrl };
    const client = createStealthClient(
      proposed,
      async () => {
        await s.current();
        return proposed;
      },
      s.auth.assertCurrent,
    );
    await assertStealthDeployments(client);
  }
  await s.update((next) => {
    if (enabled && typeof start === "number") {
      const scan = editDesktopScan(next, s.address);
      if (start !== scan.startBlock || scan.scanMode !== "history") {
        Object.assign(scan, { scanMode: "history", startBlock: start, checkpoint: null, cursor: null, pendingScan: null });
      }
    }
    if (next.rpcUrl !== rpcUrl) delete next.scanCooldown;
    next.enabled = enabled;
    next.rpcUrl = rpcUrl;
    next.networkId = networkId;
    next.vaultDrafts = next.vaultDrafts.filter((d) => d.uncertainHash);
  });
  return walletStateView(await openStealthSession(s.account.id));
}

export async function handleStealthWallet(message: Record<string, unknown>) {
  const session = await openStealthSession(message.accountId);
  switch (message.action) {
    case "state":
      return walletStateView(session);
    case "configure":
      return configure(session, message).catch(describeReadFailure);
    case "homeBalances": {
      if (session.account.type !== "localVault" || session.account.stealthParentId)
        throw new Error("Select the owning StealthVault account.");
      const { homeSepoliaBalances } = await import("../localVault/desktopBalances");
      const amounts = await homeSepoliaBalances(session.client(), session.address).catch(describeReadFailure);
      await session.current();
      return amounts;
    }
    case "registration":
      if (session.account.type !== "localVault" || session.account.stealthParentId)
        throw new Error("Select the owning StealthVault account");
      return lookupRegistration(session.client(), session.address).catch(describeReadFailure);
    case "pauseWalletScan":
    case "resumeWalletScan":
    case "cancelWalletScanPairing":
    case "prepareWalletScan":
    case "enableWalletScan":
    case "disableWalletScan":
      return (await import("./viewingPair")).viewingPair(session, message.action, message.code).catch(describeReadFailure);
    case "lookup":
      if (typeof message.recipient !== "string") throw new Error("Enter a recipient");
      return { metaAddress: await lookupRecipient(session.client(), message.recipient.trim()) };
    case "addressHistory":
      return (await import("./addressHistory")).addressHistory(session,message);
    case "enableAddressForDapps":
      return (await import("./dappAddress")).enableAddressForDapps(session,message.stealthAddress);
    case "prepareDappMessage":
    case "submitDappMessage":
      return (await import("./dappMessage")).dappMessage(session,message);
    case "register":
    case "quoteSwap":
    case "swap":
    case "approve":
    case "withdraw":
    case "submitVault":
    case "checkReceipt":
    case "archiveVault":
    case "cancelVault":
      return vaultAction(session, message).catch(describeReadFailure);
    case "scanInWallet":
      return (await import("./browserScan")).scanWithViewingKey(session, message.restart === true).catch(error => {
        if (error instanceof ScanCooldownError) return { retryAt: error.until };
        return describeReadFailure(error);
      });
    case "scan":
    case "finishScan":
    case "rescan":
    case "refresh":
      return withScanCooldown(session, () => scanAction(session, message)).catch(describeReadFailure);
    case "sendFunds":
      return sendAction(session, message).catch(describeReadFailure);
    case "prepareSend":
    case "reviseSend":
    case "confirmSend":
    case "resumeSend":
    case "pollSend":
    case "recoverSend":
    case "archiveSend":
    case "cancelSend":
    case "dismissSend":
      return sendAction(session, message);
    default:
      throw new Error("Unknown Stealth wallet action");
  }
}

function describeReadFailure(error: unknown): never {
  const failure = stealthReadFailure(error);
  if (failure) throw new Error(failure.message);
  throw error;
}
