# Changes from upstream WalletChan

This directory is **StealthVault Wallet**, a modified version of
[WalletChan](https://github.com/walletchan/walletchan). This file is the
notice of modification required by GPL-3.0 §5(a) and the map of where our
changes touch upstream code.

- **Upstream base:** `walletchan/walletchan` master [`6bcbaa26`](https://github.com/walletchan/walletchan/commit/6bcbaa26290b89fd83d2c579752632ece5e8c6b5) (2026-12-05), synced on 2026-12-10.
- **Modified:** 2026-11-26 to 2026-12-03 by Dongping Guo; imported into
  `Donnywork/StealthVault` on 2026-12-03.

## What changed

| Date | Change |
| --- | --- |
| 2026-11-26 | LocalVault account type (`type: "localVault"`): copy-paste signing for Sepolia ETH transfers; Reject and Send given equal weight |
| 2026-11-27 | Documentation of the copy-paste flow |
| 2026-11-30 | Dapp transfers validated before LocalVault review; pending nonces reserved across clears and restarts; approval and nonce-recovery docs |
| 2026-12-01 | Sepolia stealth payments (ERC-5564/6538): send, discover and scan with LocalVault; private-send balance slider and fee-aware MAX; private calldata decoding; finalized block range for scans |
| 2026-12-03 | Stealth registration tracked until Sepolia finality: Receive keeps the meta-address visible, background alarm checks receipts, Registered/failed outcomes with retry |
| 2026-12-03 | Renamed to StealthVault Wallet in the manifest; our screens and messages say StealthVault instead of LocalVault and "the wallet" instead of WalletChan. Upstream screens and stored identifiers (`type: "localVault"`) are unchanged |
| 2026-12-03 | Desktop vault review and ordinary account discovery over optional Chrome native messaging (P8) |
| 2026-12-04 | Chrome checks desktop readiness in the background while an enrolled StealthVault account and native messaging permission are present. |
| 2026-12-04 | The workspace `package.json` explicitly skips the eight known dependency install scripts. pnpm still flags new packages that request script execution. |

If an existing checkout still lists the previously skipped scripts after updating, run `pnpm rebuild` once from `walletchan/` to refresh pnpm's cached list. Fresh installs pick up the setting automatically.

The Sepolia RPC URL field in `apps/extension/src/components/Stealth/Network.tsx` reserves space inside the input for its Show/Hide button.

## M2 wallet identity and downloads

The fork identifies itself as StealthVault Wallet in the toolbar, onboarding, settings,
approvals, notifications and dapp pickers. The mark comes from the desktop artwork.
Stored account types and internal record origins remain compatible. Upstream token,
service and copyright credits retain their names. The Chrome release ZIP identifies
itself as an extension and includes the matching fork source location.

Files under `apps/extension/` changed for this update:

- Extension root — `browse.html`, `explorer.html`, `index.html`, `manifest.firefox.json`, `onboarding.html`, `package.json`, `preview.html`, `privacy-prover-offscreen.html`
- `public/` — `manifest.json`, `popup-init.html`, `stealthvault-icon.png`
- `public/icons/` — `icon128.png`, `icon16.png`, `icon32.png`, `icon48.png`
- `scripts/` — `extension-negative-batch-qa-support.ts`, `extension-runtime-qa-support.ts`, `extension-signing-qa.ts`, `generate-icons.sh`, `package-license-files.mjs`
- `src/app/screens/` — `WaitingForOnboardingScreen.tsx`
- `src/chrome/` — `walletIcon.ts`
- `src/chrome/background/` — `chainSwitchNotification.ts`, `privacyRouter.ts`, `providerIngress.ts`, `resetRouter.ts`
- `src/chrome/background/reset/` — `execution.ts`
- `src/chrome/bankr/chat/` — `client.ts`
- `src/chrome/crossDappBatch/` — `approvalCleanupEntries.ts`, `feePayment.ts`
- `src/chrome/dapp/` — `connectionHandlers.ts`, `requestPolicy.ts`
- `src/chrome/ensBrowsing/` — `erc4804Resolver.ts`, `nameResolvers.ts`, `weiResolver.ts`
- `src/chrome/ensBrowsing/banner/` — `view.ts`
- `src/chrome/erc7715/` — `preflightEligibility.ts`, `preflightRpc.ts`
- `src/chrome/explorerTransaction/` — `injection.ts`
- `src/chrome/feePayment/` — `batchExecution.ts`, `capabilities.ts`, `chainState.ts`, `execution.ts`, `prepareUserOperation.ts`, `quotes.ts`
- `src/chrome/provider/` — `chainBoundary.ts`, `errors.ts`
- `src/chrome/provider/inpage/` — `announcement.ts`, `rpcBridge.ts`, `sameOriginFrame.ts`
- `src/chrome/requests/` — `pendingRequestLifecycle.ts`
- `src/chrome/safe/` — `executionStatus.ts`, `proposalLifecycle.ts`
- `src/chrome/signatureHistory/` — `export.ts`
- `src/chrome/transactions/` — `replacementPreparation.ts`
- `src/chrome/trezor/` — `connectAdapter.ts`
- `src/chrome/walletConnect/` — `client.ts`, `payUnavailable.ts`, `proposal.ts`, `rpcRequests.ts`
- `src/chrome/windowing/` — `providerRequestSurface.ts`
- `src/components/` — `AccountSettings.tsx`, `AddTokenScreen.tsx`, `AppHeaderBar.tsx`, `BrandWordmark.tsx`, `CrossDappBatchConfirmation.tsx`, `EditCustomTokenModal.tsx`, `EditDelegateModal.tsx`, `EditDelegateScreen.tsx`, `HomeDappDock.tsx`, `MoreActionsView.tsx`, `NativeCalldataDecodeModal.tsx`, `QRCodeModal.tsx`, `RevealPrivateKey.tsx`, `RevealSeedPhrase.tsx`, `SmartAccountSection.tsx`, `UnlockView.tsx`, `accountRemovalModel.ts`
- `src/components/Activity/` — `ActivityMedia.tsx`, `activityModel.ts`
- `src/components/AddressBook/` — `AddressBookScreen.tsx`
- `src/components/BatchConfirmation/` — `helpers.ts`
- `src/components/Chat/` — `MessageBubble.tsx`, `MessageList.tsx`
- `src/components/DappConnection/` — `reputationPresentation.ts`
- `src/components/Ledger/` — `LedgerDevicePanel.tsx`, `ledgerFlowAdapter.ts`
- `src/components/Portfolio/` — `performanceDebug.ts`
- `src/components/Portfolio/Holdings/` — `TokenHoldings.tsx`
- `src/components/RequestConfirmation/` — `RequestIdentity.tsx`
- `src/components/SafeAccount/` — `SafeRemoveDialog.tsx`
- `src/components/SafeApprovals/` — `SafeProposalActivityRow.tsx`, `SafeProposalAdvancedDetails.tsx`, `safeProposalActivityModel.ts`
- `src/components/SafeBunker/` — `BunkerSettingsScreen.tsx`
- `src/components/Settings/` — `AboutSettings.tsx`, `AddChain.tsx`, `AddChainConfirmationScreen.tsx`, `AgentPasswordViews.tsx`, `AutoLockSettings.tsx`, `BiometricUnlockSettings.tsx`, `ClearSigningSettings.tsx`, `EnsBrowsingSettings.tsx`, `ExplorerEnhancementsSettings.tsx`, `settingsRegistry.tsx`
- `src/components/Settings/PrivacyRecovery/` — `RecoveryBackupScreen.tsx`, `RecoveryImportScreen.tsx`, `RecoveryReplacementConfirm.tsx`
- `src/components/Shield/` — `PublicRecoveryStatusScreen.tsx`, `ShieldDashboard.tsx`
- `src/components/SignatureConfirmation/` — `signaturePresentation.ts`
- `src/components/SignatureHistory/` — `SignatureDetails.tsx`, `presentation.ts`
- `src/components/Swap/` — `SwapQuoteSection.tsx`, `usePreparedSwap.ts`
- `src/components/TransactionDetails/` — `DelegationReceipt.tsx`
- `src/components/Transfer/` — `CalldataSection.tsx`, `TransferNotices.tsx`
- `src/components/Transfer/hooks/` — `useSponsoredTransfer.ts`
- `src/components/Trezor/` — `trezorFlowAdapter.ts`
- `src/components/WatchAssetConfirmation/` — `WatchAssetConfirmationScreen.tsx`
- `src/components/shared/` — `AddressContactList.tsx`, `ThemeSwitcher.tsx`
- `src/constants/` — `externalUrls.ts`
- `src/lib/` — `dappOriginDisplay.ts`, `passkeyWebAuthn.ts`, `privacyShieldLifecycle.ts`, `walletOriginLabel.ts`
- `src/pages/` — `Dapp3Browser.tsx`, `EnsError.tsx`, `EnsInterstitial.tsx`, `EnsSetupKubo.tsx`
- `src/pages/onboarding/` — `OnboardingIntroSteps.tsx`, `OnboardingShell.tsx`, `useOnboardingController.ts`
- `src/preview/` — `ComponentLab.tsx`, `MobilePrimitivesPreview.tsx`, `chatFixtures.ts`, `completedTransactionCoreVariants.ts`, `completedTransactionEdgeVariants.ts`, `completedTransactionFixture.ts`, `fixtures.ts`, `previewAssets.ts`, `signatureHistoryFixtures.ts`
- `src/utils/` — `delegationResolution.ts`
- `tests/background/` — `chainSwitchNotification.test.ts`, `providerIngress.test.ts`, `resetRouter.test.ts`
- `tests/crossDappBatch/` — `approvalCleanup.test.ts`
- `tests/explorerTransaction/` — `injectionArchitecture.test.ts`
- `tests/feePayment/` — `capabilities.test.ts`
- `tests/localVault/` — `brand.test.ts`
- `tests/privacy/` — `deploymentProfile.test.ts`
- `tests/provider/` — `caps.test.ts`, `inpageRouting.test.ts`, `sameOriginFrame.test.ts`
- `tests/safe/` — `executionReceipt.test.ts`
- `tests/transactions/` — `replacementPreparation.test.ts`
- `tests/trezor/` — `architecture.test.ts`
- `tests/ui/` — `activityModel.test.ts`, `batchRequestPresentation.test.ts`, `dappOriginDisplay.test.ts`, `safeHomeActions.test.ts`, `shieldProgressModel.test.ts`
- `tests/walletConnect/` — `csp.test.ts`

## P8 file changes

Under `apps/extension/`, the manifest `public/manifest.json` declares the optional permission. Existing hooks are `src/components/AddAccount/LocalVaultAccountSection.tsx`, `src/components/TransactionConfirmation/LocalVaultSigning.tsx`, `src/components/Stealth/EnvelopeExchange.tsx` and `src/components/Stealth/Receive.tsx`. The native client, desktop action, account picker and transport tests are new files. Updated `_docs/IMPLEMENTATION.md` and `_docs/SECURITY.md` describe the wallet-page transport.

The background lifecycle hook in `apps/extension/src/chrome/background/composition/lifecycle.ts` registers the heartbeat from `src/chrome/localVault/heartbeat.ts`. After each successful check the wallet reports its saved ordinary StealthVault addresses for the desktop account indicator. The account picker remembers a declined request for the Chrome session. The desktop action distinguishes an explicit Off, an unavailable app and a five-minute timeout. The implementation reference documents when the heartbeat starts and stops.

P10 updates `TransactionConfirmation/LocalVaultSigning.tsx` and `Stealth/{DesktopVaultAction,EnvelopeExchange,Receive,Registration}.tsx` for browser-first review, gas refusal text and public receiving profile updates. Under `chrome/localVault/`, `heartbeat.ts` and `nativeClient.ts` carry account-scoped reports. New `desktopBalances.ts` reads enabled Sepolia balances and `desktopProfiles.ts` stores only the shared public profiles in Chrome session storage. The existing public-key validator in `chrome/stealth/sdk.ts` is shared through `chrome/stealth/metaAddress.ts`. The localVault transport/heartbeat tests and Stealth scan UI tests cover the fork changes.

Detailed desktop holdings use `chrome/localVault/{holdings,desktopBalances,heartbeat,nativeClient}.ts` and `tests/localVault/nativeClient.test.ts`. Older desktops keep the base ETH/USDC report.

Newest-first Sepolia scanning updates the fork’s `chrome/stealth/{announcementLogs,scanActions,scanState,handlers,repository,session}.ts` and adds `recentScan.ts`. UI changes are in `components/Stealth/{Scan.tsx,model.ts,useStealthWallet.ts}`. Regression checks are in `tests/stealth/{announcements,scanRecoveryUi}.test.ts`. The storage and implementation references document saved cursor compatibility and manual history searches.

Seven-day browser scanning adds `chrome/stealth/{viewingKey,viewingPair,browserScan,browserScanAlarm}.ts` and `components/Stealth/WalletScanning.tsx`. It updates the lifecycle hook, native client, holdings reporter, and the existing Stealth registration, scan, range, repository, session, handler and UI model files. Coverage includes the announcement, scan-recovery UI, viewing-key and wallet-router tests. The Stealth domain READMEs and the implementation, storage and security references describe the opt-in.

## Where upstream files are touched

126 upstream files are modified and 131 files are added (counts as of
2026-12-03). Modified files are where upstream syncs can conflict; keep edits
in them small.

| Area | Modified upstream files |
| --- | --- |
| `apps/extension/src/components/` (Transfer, TransactionConfirmation, AddAccount, Portfolio, …) | 47 |
| `apps/extension/src/chrome/` (accounts, provider, requests, history, background routing and lifecycle) | 35 |
| `apps/docs/`, `_docs/`, `README.md`, `AGENTS.md` | 15 |
| `apps/extension/tests/` | 14 |
| Other: `App.tsx`, `lib/` (chains, clear signing), `preview/types.ts`, `app/safeAccountType.ts`, Vite configs, `package.json`, `public/manifest.json` (name, title, description, homepage), `pnpm-lock.yaml`, `THIRD_PARTY_NOTICES.md`, `run-security-tests.mjs`, `domain-reputation/Dockerfile` | 15 |

New code lives mainly in `apps/extension/src/components/Stealth/` (42
files), `apps/extension/src/chrome/stealth/` (29),
`apps/extension/src/chrome/localVault/` (11) and
`apps/extension/tests/{localVault,stealth}/`.

The exact list is always available from git (run from the repository root):

```sh
# files changed relative to the latest upstream snapshot
git diff --name-status "$(git log -1 --format=%H --grep="^Squashed 'walletchan/'")" HEAD:walletchan
```

## Rules

- Update this file in any PR that modifies an upstream file under
  `walletchan/`.
- Rebranding to "StealthVault Wallet" (ROADMAP M2) touches only the
  manifest and icon assets.

Scan controls and recoverable pairing update `chrome/stealth/{browserScan,browserScanAlarm,handlers,repository,session,viewingPair}.ts` and `components/Stealth/{WalletScanning,Scan,StealthDialog,Registration,useStealthWallet}`. Terminal mode adds `components/Settings/TerminalModeSetting.tsx` and `components/Stealth/terminalMode.ts`, with its dedicated Security page routed through `components/Settings/{settingsRegistry.tsx,index.tsx,types.ts}`, `components/TransactionConfirmation/LocalVaultSigning.tsx` and `components/Stealth/EnvelopeExchange.tsx`. The signup copy in `components/AddAccount/LocalVaultAccountSection.tsx` now describes desktop approval.

Pending transaction recovery is scoped by the verified sender. Under `apps/extension/`, `src/chrome/stealth/{vaultActions,session}.ts` preserve separate drafts and `src/components/Stealth/{AddressSend,AddressSwap,Receive,Registration,StealthDialog,useStealthWallet}` route each recovery to its address. `tests/stealth/{reviewUi,vaultRecovery}.test.ts` cover concurrent registration and private-address spending. The worker and UI contracts are documented in `_docs/{IMPLEMENTATION,SECURITY}.md`.

R11 adds explicit recovery of replaced desktop submissions and ERC-20 withdrawal verification to the fork’s Stealth worker, Activity and Receive views. Updated upstream references are `_docs/IMPLEMENTATION.md`, `_docs/SECURITY.md` and `_docs/STORAGE.md`.

One-block registration and private-send settlement share `chrome/stealth/receipt.ts`. Hooks in `chrome/stealth/{vaultActions,vaultFlow,sendExecution,handlers,viewingPair}.ts` and `components/Stealth/Registration.tsx` check canonical inclusion, reload current registration, and distinguish browser scan setup.

### Fresh-profile release acceptance

Modified upstream onboarding files under `apps/extension/src/pages/` are `Onboarding.tsx` and `onboarding/{AccountTypeStep,WelcomeStep,onboardingSubmission,onboardingTypes,useOnboardingController}`. The new `DesktopSetupStep.tsx` reuses the public account picker. The native client, heartbeat, restart recovery, desktop action, account copy, RPC field and finalized log reader live in the StealthVault integration. Tests cover onboarding submission, native permission recovery, scan ranges and credential visibility. Updated upstream references are `_docs/{IMPLEMENTATION,SECURITY,STORAGE}.md` and `apps/extension/tests/onboarding/safeSubmission.test.ts`.

The normal Home Send action and address explorer use Sepolia for a desktop account. Updated upstream files are `src/App.tsx`, `src/components/{AccountSwitcher,AccountExplorerMenu}.tsx`, `src/components/Transfer/model/sendEntry.ts` and `tests/ui/sendEntry.test.ts`.

### Exact private payment approval

Integration files `src/chrome/stealth/desktopPayment.ts`, `src/chrome/localVault/nativeClient.ts` and `src/components/Stealth/{SavedPayment,DesktopVaultAction}.tsx` implement one native review and ordered publication for private ETH and pinned USDC. The new `tests/stealth/desktopPayment.test.ts` exercises both assets, substituted responses and interrupted delivery. The payment footer in `src/components/Stealth/{SavedPayment,DesktopVaultAction}.tsx` keeps the desktop instructions above the secondary controls. Render checks in `tests/stealth/reviewUi.test.ts` cover the ETH and USDC layouts.

The relevant upstream references are `_docs/IMPLEMENTATION.md` and `_docs/SECURITY.md`.

The release walkthrough also changed upstream `src/components/UnlockMascotSpotlight.tsx` and `src/pages/onboarding/OnboardingIntroSteps.tsx` to show the packaged shield on unlock, passkey setup and completed onboarding.
The added browser smoke script loads the production extension in an isolated Chromium profile and validates welcome, completed onboarding, lock artwork and Sepolia navigation. See the repository’s Sepolia release acceptance record for reproduction.

The release scan follow-up paces narrow log reads and shares a saved provider cooldown across manual and automatic discovery. Upstream `src/chrome/network/rpcClient.ts` preserves the HTTP Retry-After header on structured errors. The StealthVault scan screens and tests cover the retry deadline, account and cursor persistence and completion status. The changed upstream reference is `_docs/STORAGE.md`.

The Sepolia portfolio fix adds an account-specific token display override through upstream `src/components/PortfolioTabs.tsx`, `src/components/Portfolio/portfolioTabsProps.ts` and `src/components/Portfolio/Holdings/{TokenHoldings.tsx,types.ts}`. The new merge helper is display-only. Existing account types continue using their usual balance source. The StealthVault home and desktop report share the public ETH and test USDC RPC reader.

### Automatic pairing for GitHub release ZIPs

The extension package’s `zip` command produces a fixed-ID release and a folder-based legacy upgrade from the same build. The checked-in public key also identifies the wallet to the desktop. The release declares native access at installation. Source and legacy builds retain their existing manifest and first-use permission prompt. Updated hooks under `apps/extension/` are `package.json`, `src/chrome/localVault/{nativeClient,heartbeat}.ts` and `src/components/Stealth/{DesktopVaultAction,SavedPayment,WalletScanning}.tsx`. The packaging and Chromium pairing scripts live in `scripts/`. Regression coverage includes `tests/localVault/nativeClient.test.ts`. The permission model is documented in `_docs/SECURITY.md`.

The Chrome release packager writes the desktop release version into the manifest, source notice and single stable-ID ZIP. The development Chrome manifest defaults to 0.1.1. The upstream package version still identifies the WalletChan codebase and its bundled dependency notices.

### 2026-12-14 · Recover a private payment after nonce replacement

A user may archive a pending step only after Sepolia’s finalized transaction count exceeds its nonce and both transaction and receipt lookups report the original hash missing. Activity retains the earlier steps and shows the unresolved outcome. Archiving never retries, signs or treats a missing transaction as paid. Updated upstream files include `_docs/IMPLEMENTATION.md`, `_docs/SECURITY.md`, `_docs/STORAGE.md`.

### R10 · Recover interrupted private sends

The upstream hook in `apps/extension/src/chrome/background/composition/accountRoutes.ts` checks for pending private payments, signed requests and linked stealth addresses before account removal. Updated upstream references are `AGENTS.md`, `_docs/IMPLEMENTATION.md`, `_docs/SECURITY.md` and `_docs/STORAGE.md`. The fork’s Stealth worker and UI reconnect existing payments to a re-added sender, preserve finalized receipts with missing events as unverified and show archived steps in Activity for private-key and seed senders.

### 2026-12-14 · Isolate desktop scan progress by owner

Desktop scans keep a separate cursor, pending request and finalized checkpoint for each Sepolia owner. A legacy global checkpoint cannot confirm coverage for any one owner. The first scan after upgrading checks the last seven days again, preserving matches. Restart an older history search from its desired block. Updated upstream files include `_docs/STORAGE.md`, `_docs/IMPLEMENTATION.md`, `_docs/SECURITY.md`.

### 2026-12-14 · Migrate pending desktop scans and bind progress to the public profile

The update hook rewinds validated unscoped batches from #37. A desktop profile change restarts discovery for that owner. Upstream edits are in `apps/extension/src/chrome/background/composition/lifecycle.ts`, `apps/extension/src/chrome/background/lifecycle/installUpdate.ts`, `apps/extension/tests/background/lifecycle/contracts.test.ts`, `_docs/STORAGE.md`, `_docs/IMPLEMENTATION.md` and `_docs/SECURITY.md`.

### 2026-12-14 · Limit desktop discovery to the selected account

The wallet sends the selected receiving account with each scan request and accepts matches for that account alone. The desktop displays the owner and scans only its profile. Native GUI consent checks the current sharing grant. Upgrade both components together because older desktops reject the new field. Updated upstream files include `_docs/SECURITY.md`, `_docs/IMPLEMENTATION.md`, `_docs/STORAGE.md`.

### 2026-12-14 · Report private balance freshness independently

A repeated announcement refreshes the address’s balances without duplicating the event. An opted-in browser scanner checks at most one address per idle scan, choosing the oldest balance at least five minutes old. A successful read records a separate timestamp. Chrome and compatible desktops display it independently of the announcement block and wallet check-in. Updated upstream files include `_docs/STORAGE.md`, `_docs/SECURITY.md`, `_docs/IMPLEMENTATION.md`.

### 2026-12-14 · Extension lint

Under `apps/extension/`, `.eslintrc.cjs` enables Node globals for scripts and narrowly scopes compatibility exceptions for upstream parameters, the non-React provider installer and the control-byte decoder. Removed unused code in `scripts/bunker-removal-qa.ts`, `src/components/PortfolioTabs.tsx` and `src/components/ScreenTransition.tsx`. Updated `src/components/Settings/{TerminalModeSetting.tsx,settingsRegistry.tsx}` and Stealth activity and scan hooks to isolate exports and keep effect cleanup current. Test-only updates in `tests/build/compactBackground.test.ts`, `tests/gas/ethereumBroadcast.test.ts` and `tests/trezor/portAuthorization.test.ts` describe callback types and startup retry behavior.

### 2026-12-14 · Verify release provenance and historical Chrome upgrades

The release wallet takes its version from the desktop release manifest or an explicit build version. CI checks the source revision, rebuilds the ZIP and compares hashes on the same runner. Chromium loads the checksum-pinned 0.1.0 and 0.1.1 assets in disposable profiles. Only 0.1.1 has the stable Chrome ID for an in-place update. Updated upstream files include `apps/extension/scripts/stealthvault-release.py`, `apps/extension/scripts/stealthvault-pairing-smoke.mjs`, `apps/extension/vite.config.ts`, `_docs/DEVELOPMENT.md`. The main UI build wraps CommonJS modules consistently to keep chunk hashes stable.

### 2026-12-15 · Reconcile private payment attempts before retry or archive

Private Send checks finalized receipts before a retry and allows users to resolve an interrupted payment without losing later transaction hashes. Fork-owned changes live under `apps/extension/src/chrome/stealth/`, `apps/extension/src/components/Stealth/` and `apps/extension/tests/stealth/`. Updated upstream files are `_docs/IMPLEMENTATION.md`, `_docs/SECURITY.md`, `_docs/STORAGE.md` and `_docs/TX_CONFIRMATION.md`.

### 2026-12-17 · W4 · Remove diamond-shaped tooltip arrows

`apps/extension/src/theme/recipes/overlays.ts` hides Chakra’s arrow across both extension themes, including upstream tooltips that request `hasArrow`. `apps/extension/src/components/Activity/ActivityExplorerActions.tsx` and `apps/extension/src/components/Activity/UnshieldActivityItem.tsx` place explorer labels above the buttons. `apps/extension/scripts/activity-view-menu-qa.mjs` checks that the Send ETH label has no visible decorations and clears the confirmation status.

### 2026-12-18 · R16 · Verify extension upgrades before handoff

The fork uses the root workflow for branches, checks and releases. Updated upstream files are `AGENTS.md`, `_docs/DEVELOPMENT.md`, `_docs/EXTENSION_UI_ARCHITECTURE.md`, `_docs/PUBLISHING.md`, `_docs/STYLING.md` and `apps/extension/tests/onboarding/README.md`. The fork's `apps/extension/scripts/stealthvault-pairing-smoke.mjs` calls `stealthvault-legacy-onboarding.mjs` to handle a transient IndexedDB reset during disposable 0.1.1 setup. `apps/extension/tests/onboarding/legacyOnboarding.test.mjs` covers recovery and failure paths. The shipping wallet is unchanged.
