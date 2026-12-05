# Changes from upstream WalletChan

This directory is **StealthVault Wallet**, a modified version of
[WalletChan](https://github.com/walletchan/walletchan). This file is the
notice of modification required by GPL-3.0 §5(a) and the map of where our
changes touch upstream code.

- **Upstream base:** `walletchan/walletchan` master `77787744` (2026-11-30).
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

One-block registration and private-send settlement share `chrome/stealth/receipt.ts`. Hooks in `chrome/stealth/{vaultActions,vaultFlow,sendExecution,handlers,viewingPair}.ts` and `components/Stealth/Registration.tsx` check canonical inclusion, reload current registration, and distinguish browser scan setup.
