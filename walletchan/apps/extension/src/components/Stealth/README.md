# Stealth payments

Transfer switches to its **Send privately** screen for StealthVault, private-key and seed senders. It uses the same SendForm layout, token picker and input controls as public Send. Recipient lookup runs as the user types. A pasted stealth
meta-address opens that mode directly. `useTransferStealth` holds the chosen recipient and the screen that replaces public Send; `StealthRecipientOptions` shows the registry offer and stealth link under the recipient. Transfer only calls these two. `RegistryOffer` asks the
trusted background for a registered Sepolia recipient after typing settles.
The wallet loads the stealth dialog with the home screen so opening Receive or a saved address does not fetch a versioned dialog chunk after an extension rebuild. The StealthVault account home provides Receive directly. Send offers a Sepolia switch for StealthVault. Each ordered step offers desktop review and waits for the previous receipt. The extension shows manual copy and paste only after the user enables Settings → Security → StealthVault terminal mode.

`useStealthWallet` sends account-scoped commands to the wallet-only router and
refreshes the account view when the saved payment changes. Changes to the network, scan checkpoints,
signatures, RPC requests and broadcasts belong to the background. The UI
receives public envelopes, balances, transaction hashes and RPC configuration.
Address screens provide local copying and user-opened Sepolia explorer links.

- `Network` shares the endpoint editor between Receive and Send. The URL is visible while editing, with a control to hide it. A failed endpoint check appears beside the field.
- `SepoliaSwitch` keeps the current network, payment network and switch action together. Native ETH uses the shared advanced data editor. The private payment review displays the exact public bytes.
- `PrivateSendAmount` shares the Send amount slider and MAX button. It reads the sender’s selected asset balance through the configured Sepolia RPC. ETH MAX reserves fees for both the transfer and its announcement.
- `SendAsset` limits the shared picker to Sepolia ETH, pinned USDC and custom contracts entered in raw units. `SendFees` renders the shared review-only Gas fee popover. Fee and delivery-mode edits replace the unsigned quote while keeping its one-time address.
- `PaymentReview` uses the shared confirmation screen, outcome card, transaction rows, fee disclosure and fixed action bar. `useSavedPayment` polls and resumes the selected payment. Done dismisses its confirmed receipt and returns to wallet home. Back to edit restores the current form. A reopened unsigned request offers Discard draft. Grouped desktop approvals use a full-width footer, with directions to the desktop above cancellation and draft editing.
- `AccountPortfolio` combines same-chain asset balances and lists funded child addresses below the main account’s holdings. Each child prices its own funded balances with matching Sepolia tokens from the owning account’s local portfolio snapshot. The address uses the home portfolio balance header, chart and USD formatting. Unpriced Sepolia holdings contribute $0.00 to the total and show $0.00 beside their token quantities. Its actions are Send, Swap and Sign. Selecting an asset opens its action sheet. The address card provides QR, copy and Sepolia Etherscan controls for that address. Each Activity row opens a full Transaction details page. Back restores the selected row. Confirmed transfers with known amounts show balance changes. Announcements link to the transaction logs and public registry. The parent Activity includes spent addresses and separate transaction proofs, when known.
- `SavedPayment` pauses receipt polling while the user reviews an archive. Activity uses the finalized observation for each archived hash, falling back to the legacy pending-step display for older journals.
- `ArchiveVault` asks for confirmation before verifying replacement from Receive or Activity. Unverified transfers and archived submissions keep their hash without a confirmed debit.
- `Registration` shows the reviewed meta-address during approval, submission and the wait for the first canonical receipt. `RegistrationCard` uses the payment outcome card and Details disclosure for registry and recovery actions. `useRegistrationReceipt` follows the saved hash on entry and while Receive is visible, reports delayed checks and cancels its timer on exit. A latest-block registry read supplies the Registered address and refreshes when the window regains focus. Reverted registrations prefill the form for retry. Registration stays on Receive while an independent one-time address can spend. Activity links to the exact request ID for each pending address operation.
- `Receive`, `Scan` and `EnvelopeExchange` handle registration, batch matching and signed responses on separate screens. Reopening Scan restores a saved scan request. If the next batch could not load after applying matches,
  **Continue scan** resumes from the saved position.
- `model` validates display units and scan block entry. The SDK pins and
  deployment addresses come from the background domain. `CopyValue` uses
  the wallet’s clipboard control.

The renderer input checks are covered by `tests/stealth/uiModel.test.ts`.
`pnpm exec tsx scripts/stealth-registration-qa.ts` from `apps/extension` exercises the packaged Receive flow in an isolated Chromium profile with a simulated Sepolia RPC. It verifies the displayed address and recovers a rate-limited check within the foreground retry window.
The paired extension and vault walkthrough is the website's stealth payments
guide (`site/content/docs/guides/stealth-payments.md` in the StealthVault
repository).

`WalletScanning.tsx` owns the per-account Registered checkbox, one-time pairing code, scanning status, Check now and removal. The extension worker retains all key material.

For a parent desktop account, Home reads ETH and pinned Sepolia USDC at one block from the enabled Stealth endpoint. These public balances replace indexed rows for the same assets and also work when the index has no Sepolia coverage. Positive rows respect hidden tokens. Combined quantities add each known private address once.
