# SA1 release checks

For a first personal test, use the [five-step walkthrough](ACCEPTANCE_SA1.md). This checklist covers the rest of SA1 release acceptance. Shell examples use `ROOT` and `RUN` from step 1 of the walkthrough. After exiting the vault TUI, the same terminal returns to the shell.

## Gas setup troubleshooting

Run these commands from `"$ROOT/walletchan"`.

| Symptom | How to continue |
| --- | --- |
| `eth_getLogs` returns HTTP 400 during `simulate` | The runner narrows the block range and can check direct transfers in recent blocks. To bypass holder discovery, append a public Sepolia USDC holder address to `simulate` as shown below. The holder needs at least 4 raw units (0.000004 USDC). This is a read-only measurement. |
| The endpoint lacks `eth_simulateV1` | Use a Sepolia endpoint with simulation support, or use the five confirmed receipts described below. |
| LocalVault says the SA1 operation is disabled pending measured gas ceilings | Install a validated gas report using `--write`, rebuild both apps, reload the extension and open the newly built LocalVault binary. |
| The requested gas exceeds the vault’s personal `maxGas` | Compare the gas limit in the review with the measured operation ceiling. To accept that amount in the disposable vault, type `config`, choose `maxGas`, enter the reviewed gas limit and confirm. Copy the pending request and review it again with `sign`. |
| WalletChan says its estimate exceeds the measured operation ceiling | Record both figures and revisit the measurement. The personal vault settings cannot raise the measured ceiling. |
| A scan completes before the announcement is finalized | After finalization, click **Scan now** again. To include payments from before the saved starting point, choose **Search older payments → Search full history**. |

To use a known holder, replace the quoted placeholder with its public address.

```sh
cd "$ROOT/walletchan"
node --env-file=.env.local apps/extension/scripts/sa1-spike.mjs simulate 'PUBLIC_HOLDER_ADDRESS' > "$RUN/gas.json"
```

For receipt evidence, create `$RUN/hashes.json` with five distinct public Sepolia transaction hashes. The runner checks canonical receipts, the first registration and the recipients’ prior USDC balances.

```json
{
  "registration": "<first registerKeys transaction>",
  "tokenFresh": "<direct Sepolia USDC transfer to a zero-balance recipient>",
  "tokenExisting": "<direct Sepolia USDC transfer to a positive-balance recipient>",
  "eth": "<plain ETH transfer to an externally owned account>",
  "announce": "<scheme-1 USDC announcement>"
}
```

```sh
node --env-file=.env.local apps/extension/scripts/sa1-spike.mjs receipts "$RUN/hashes.json" > "$RUN/gas.json"
```

After either fallback succeeds, resume step 1 at the policy installation command (`sa1-gas-policy.mjs … --write`) and continue through the builds. Re-running `simulate` would overwrite the fallback report.

## SA1.0 — Measure the chain

Save the five gas measurements, the finalized block number and hash, and the gas limits from the generated report. Keep the RPC URL private. Use the same finalized snapshot to count scheme-1 announcements from deployment block 5,486,597.

```sh
cd "$ROOT/walletchan"
SA1_BLOCK=$(node -p 'require(process.argv[1]).snapshot.number' "$RUN/gas.json") &&
  SA1_BLOCK="$SA1_BLOCK" node --env-file=.env.local apps/extension/scripts/sa1-spike.mjs volume > "$RUN/volume.json" &&
  cat "$RUN/volume.json"
```

Record the total announcements, daily rate, estimated paste count and whether that workload is acceptable. A provider that cannot serve the full historical range leaves this measurement open.

## Automated checks

```sh
(cd "$ROOT/localvault" && make check)
(cd "$ROOT/walletchan" && pnpm typecheck:extension && pnpm typecheck:extension:ui && pnpm --filter @walletchan/extension test:sa1 && pnpm build:extension)
```

## Additional Sepolia cases

Use disposable accounts. Record the revisions, tester, date, observed outcome and public receipt hashes for each case. Save passwords, key files, signed responses and endpoint credentials privately.

| Case | What to verify |
| --- | --- |
| Registration and lookup by ordinary address | Use the registration receipt and matching sender lookup from [steps 3 and 4 of the walkthrough](ACCEPTANCE_SA1.md#3-register-the-recipient-in-walletchan). One completed registration covers this check. |
| Profile and copy | Create profiles on two accounts and compare their meta-addresses. Copy the unlocked file under a fresh .lvault name. Run `localvault verify FILE`, open the copy with `-vault FILE` and compare both profiles. Round-trip each single-key format through a fresh vault and check that it contains only the ordinary account. |
| Refused signing | Reject a registration or withdrawal at the approval prompt. Check that history has no new row. From LocalVault, run `go test -v ./internal/signer` for wrong registry, calldata, chain, sender, key and gas cases. |
| Ordered token send | Send 0.01 Sepolia USDC. The ETH top-up, USDC transfer of 10,000 raw units and announcement must succeed in order and identify the same one-time address. Try invalid custom fee caps before approval. Test both private-key and seed senders. |
| Resume and retry | Interrupt an ordered send after its funding receipt. Reopen the saved payment and resume. Compare hashes to check each confirmed step ran once. A known revert needs an explicit retry. A consumed nonce with an unknown hash needs investigation. For an uncertain vault withdrawal, check the recorded hash first. A dropped transaction can retry the exact signed bytes saved in vault history. |
| Atomic and unknown-token sends | A sender without compatible EIP-7702 delegation sees a refusal. With an already delegated disposable sender, verify the pinned-token batch in a single receipt. For an unknown ERC-20, use ordered mode and check the contract and raw units. |
| Scan and privacy | Close and reopen a pending batch. The request ID should match. Change the ID in a copy of its response and verify rejection. Apply the original and complete the finalized range. Rescanning should yield no duplicate funded rows. Check that empty balances create no funded row, idle views do not poll, and ordinary Activity, exports and portfolio requests omit one-time addresses. |
| Token send | Send 0.005 of the 0.01 USDC payment. Check the LocalVault owner in the review, then the one-time sender, external beneficiary and exactly 5,000 raw units in the receipt. WalletChan warns when sending back to the owning account or another known wallet account. For an unpinned token, check the unknown-token warning, contract and raw units. |
| Recovery after payment | Use a renamed .lvault copy with its original password. Scan the known announcement, compare the matched address and owner, and withdraw from that one-time address. Save the request and delivered response. Copy the vault again, verify it, then save the withdrawal from Transaction history as a new file. Use `cmp` on the two response files and `lvtool verify REQUEST_FILE RESPONSE_FILE` to compare the sender and hash. |

## Issue 2 single-file vault verification

The 2026-12-02 run used the LocalVault worktree based on `a780866`, Go 1.27.3 and disposable offline accounts. The release gate is a successful `make check` on both macOS and Linux.

| Environment and check | Observed result |
| --- | --- |
| macOS 26.7.3, arm64, case-insensitive APFS | Go race tests passed across all 12 packages. Formatting, Ruff, vet and module-tidy checks passed. Both binaries built with `make build OUT_DIR=...`. The built commands passed help, standalone inspection, whole-vault import rejection and cleanup argument checks. Passing an explicitly empty `-vault` to `new`, `sign` or `inspect` returned a usage error even with `LOCALVAULT_FILE` set. |
| macOS terminal suite | The four cases that can run without a controlling terminal passed. The sandbox denied `open /dev/tty` in the interactive cases on both the baseline and the Issue 2 worktree. A complete run with terminal access remains open. |
| Linux arm64, case-sensitive tmpfs in an offline VM | Cross-compiled Go test binaries ran in all 12 packages. A second UID encountered contention on a readable copy, then acquired the lock after release. The guest omitted the Go dependency-list test because it lacked the Go command. The permissions test for a non-root output parent skipped under guest root. Both tests ran on macOS. The Linux race build and the full Python terminal suite still require a Linux runner with the build toolchain and Python standard library. |
| Copy, sign and recover in a Linux terminal | The rebuilt signer locked before the first password prompt, released the reservation after SIGTERM and restored terminal flags. A closed output pipe left the signed response recoverable. Redirected stdout, file output, clipboard payload and a history save from a renamed copy matched byte for byte. Standalone inspection used defaults while explicit inspection displayed the stored 41 gwei. |
| Stealth withdrawal walkthrough in a Linux terminal | A renamed copy scanned the published SDK announcement. After clearing its previous transactions, it signed a withdrawal from the matched one-time address. A second copy passed positional `verify`. Its recovered history response matched the delivered withdrawal file byte for byte. `lvtool verify` confirmed the sender and hash. A personal-message response survived history cleanup in the unlocked session and passed Show, Copy and Save. |
| Storage and historical policy | Generated fixtures reached the inclusive 134,217,728-byte limit, rejected the next byte, preserved a refused append and recovered the retried signature. Tests covered readers held across replacement, publication failure on each side of rename, all-history verification in a read-only parent, historical gas ceilings from another build, expired swaps and cleanup across a DST boundary. During directory sync, another opener could acquire a sibling file and received immediate contention for the published vault. A failed clear preserved the prior cached response, and an uncertain-publication error locked the TUI and wiped its cache. Both the history view and positional verification rejected signed records whose registration or one-time sender differed from the stored profile. |

The desktop clipboard and Finder walkthrough, WalletChan UI and live Sepolia receipts remain open. The Linux terminal exercise used the OSC 52 clipboard payload and disposable files. [Go workflow tests](../workflow_test.go) · [Storage tests](../internal/keystore/integrity_test.go) · [Terminal suite](../tests/tui_pty.py)

## Previous SA1 release verification

Earlier checks ran on 2026-12-01 with WalletChan based on `94240156` and LocalVault based on `df245f1`, with a later storage and wire check on `67a9467`. Live Sepolia evidence remains open.

| Check | Observed result |
| --- | --- |
| WalletChan targeted and UI architecture tests | 121 passed, including provider log limits, policy installation and rollback, wallet and signer gas limits, canonical receipt finality, cross-route nonce conflicts and interrupted submissions. The simulation command also completed all five operations and the capped replay against a test provider that returned HTTP 400 for its first 16-block query. |
| Release build | Extension and UI typechecks passed. The Chrome build passed the existing size limits. The worker measured 3,940,663 bytes against a 4,194,304-byte limit. A packaged-worker smoke test using simulated Chrome APIs rejected a dapp sender and reached the locked wallet handler from a wallet page. |
| LocalVault | Built `localvault 0.0.3-sa1` and `lvtool`. Go race tests, formatting, vet, module-tidy and lint checks passed. The frozen ScopeLift vectors reproduced in both projects. |
| M2 → SA1 storage | Rechecked against M2 `df245f1` and the SA1 working tree on LocalVault `67a9467`. Using actual M2-generated files, the SA1 keystore rejected the native vault, native one-key export and full archive. The failed restore left the destination absent. The Web3 export imported with the same public address and no profile. A profile created afterward survived an SA1 archive restore. |
| Ordinary ETH wire compatibility | Generated a signed Sepolia ETH fixture with each version’s signing code. The other version’s CLI inspected its request and its `lvtool verify` confirmed the response, recovered sender and hash in both directions. All transactions stayed offline. |
| WalletChan ↔ LocalVault, offline | A fresh native profile survived backup and restore and matched two new randomized SDK payments. WalletChan verified real LocalVault signatures for registration, a USDC withdrawal and an ETH withdrawal. A second restore recovered the signing history. The run used simulated RPC responses and fixture gas limits in isolated copies of both projects. |
| Desktop checks | This environment denied access to `/dev/tty` for the Python interactive tests. A headless Chromium launch exited before the extension page opened. Terminal and Chrome walkthroughs are pending. |
| Full extension security suite | The run was interrupted after sandbox socket errors and a Ledger layout assertion. That assertion expects a different read-only condition than the one already on the base revision. The SA1 router manifest and audience tests passed in the final targeted run. |
| Live Sepolia | The restricted shell stopped at `eth_chainId` with DNS `ENOTFOUND`. The tester’s terminal reached the provider and received HTTP 400 at `eth_getLogs`. The updated runner has been verified with simulated provider responses. Live gas, volume, receipts and personal acceptance remain open. |
