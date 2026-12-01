# M2 acceptance guide — LocalVault terminal session

**The developer accepted M2 on 2026-11-30.** Use this checklist to repeat the Sepolia walkthrough. In sections 4–6 you will approve a WalletChan **Send**, reject the next request, and approve a dapp transfer in the same unlocked session. A passing run produces two confirmed Sepolia transaction hashes. You will also restore the accounts into a separate vault and compare their addresses.

Use two terminal tabs and a fresh Chrome profile. **Vault** is the tab with the LocalVault `>` menu. **Shell** is the other tab, for commands, files and clipboard checks. At `>`, type one menu command and press Enter. Wait for each prompt before answering. Use only throwaway Sepolia accounts. Record public addresses and hashes in [Results](#results).

## 1. Build the versions you will test

- [ ] **1.1 Create an isolated run directory.** In **Shell**, start in the workspace directory containing both `localvault/` and `walletchan/`. For this checkout that is `~/Projects/FIN564/myproject`.

  ```sh
  cd ~/Projects/FIN564/myproject
  LV_SRC="$PWD/localvault"
  WC_SRC="$PWD/walletchan"
  RUN=$(mktemp -d "$HOME/lv-m2.XXXXXX")
  printf 'Run directory: %s\n' "$RUN"
  git -C "$LV_SRC" rev-parse --short HEAD
  git -C "$LV_SRC" status --short
  git -C "$WC_SRC" branch --show-current
  git -C "$WC_SRC" rev-parse --short HEAD
  git -C "$WC_SRC" status --short
  ```

  **Expect** a new directory and WalletChan branch `add-localvault`. If another branch is shown, use the checkout containing the LocalVault integration. For a clean WalletChan checkout, `git -C "$WC_SRC" switch add-localvault` selects it. Record both revisions and any local changes for the build you actually test.

- [ ] **1.2 Build LocalVault and run the local checks.** In **Shell**:

  ```sh
  cd "$LV_SRC"
  go version
  make build OUT_DIR="$RUN"
  make check
  "$RUN/localvault" version
  ```

  **Expect** Go 1.27.3 or newer, passing format, lint and Go race checks, `OK` at the end of the terminal test, and `localvault 0.0.2-m2`. The first run installs the pinned Python formatter. The terminal test uses its own temporary vault and exercises long pastes, concurrent settings approvals, and interruption during CLI response output. On macOS, run `go test -count=1 -v ./internal/tty -run TestNativePasteboardRoundTrip` in the local desktop session and check for a pass. It uses a private pasteboard. If the pasteboard is unavailable, record the skip and verify the first paste in step 4.4. Stop on a failing check and record its output.

- [ ] **1.3 Build and load WalletChan.** In **Shell**, use the checkout’s Node and pnpm versions. With nvm and Corepack installed:

  ```sh
  cd "$WC_SRC"
  nvm install
  nvm use
  corepack enable pnpm
  pnpm --version
  pnpm install --frozen-lockfile
  pnpm build:extension
  ```

  **Expect** pnpm `10.34.9` for this checkout and a successful build in `walletchan/apps/extension/build/`. In the test Chrome profile, open `chrome://extensions`, enable **Developer mode**, click **Load unpacked**, and choose that `build` directory. If already loaded from that directory, click its **Reload** icon. Open WalletChan and complete onboarding with a new test wallet. Its initial seed account is separate from the LocalVault account you will add.

- [ ] **1.4 Put both terminals in the run directory.** In **Shell**, run:

  ```sh
  cd "$RUN"
  printf 'cd "%s"\n' "$PWD"
  ```

  Copy the printed `cd` command into **Vault** and run it there. Keep **Shell** here for the rest of the checklist. TUI file prompts below use filenames relative to this directory.

- [ ] **1.5 Check nonce reservation during history clearing.** From **Shell**, run the WalletChan transaction execution suite with mocked RPC and storage:

  ```sh
  (cd "$WC_SRC/apps/extension" && node --import tsx --test tests/localVault/transactionExecution.test.ts)
  ```

  **Expect** the suite to pass. Tests clear transaction history during a broadcast and after an uncertain RPC response. Clearing all accounts or selected accounts preserves the pending LocalVault hash and undelivered result, removes settled entries, and blocks a second broadcast at the same nonce while the RPC's pending nonce stays unchanged. This check uses no live testnet transactions.

## 2. Create two accounts and rehearse recovery before funding

- [ ] **2.1 Start locked.** In **Vault**, run `./localvault tui -keystore "$PWD/store"`. Confirm `Active vault` ends in this run’s `store`. At `[Locked]`, type `accounts`. **Expect** `choose unlock first` and another locked prompt. Type `verify` and enter `missing.lvbackup` in the fresh run directory. **Expect** a missing-file error and an immediate return to `[Locked]`. No password should be requested.
- [ ] **2.2 Create the v2 vault.** Type `unlock`. At `New vault password` enter a new test password of at least eight characters. Enter it again at `Repeat vault password`. **Expect** no password echo and a prompt to save the first account with `new` or `import`. Locking or quitting before that discards the setup. Type `new` twice, waiting for the menu between commands. Record the first `New account` address as **A** (sender) and the second as **B** (recipient). Use the complete `0x…` addresses throughout.
- [ ] **2.3 Check account selection.** Type `accounts`. **Expect** `1` followed by A and `2` followed by B. Enter `1` at `Account number to copy`. Paste into a blank text field and compare with A. If the terminal ignores the clipboard request, select and copy the address from the terminal output. Record which method worked.
- [ ] **2.4 Create the encrypted backup.** In **Vault**, type `backup`. Check that `Current directory` points to the run directory. At `Backup path`, first try `missing-dir/backup-ab.lvbackup` where `missing-dir` does not exist. Expect a path error and an immediate return to the menu. Type `backup` again and try `store/history.sqlite`. Check that LocalVault reports a reserved name before asking for a password. Then type `backup`, enter `backup-ab.lvbackup`, and enter the vault password. **Expect** `Encrypted backup saved` with two accounts and zero signed transaction records. Type `lock`.
- [ ] **2.5 Rehearse recovery.** In **Vault**, type `restore`. If `Current directory` shows the run directory, enter `backup-ab.lvbackup` at `Backup file` and `restore` at `New vault directory`. If you are elsewhere, enter the full paths. Check the displayed restore destination before entering the backup password. **Expect** `Restored 2 account(s), 0 signed transaction record(s)`, a command to reopen this specific vault, its full path under `Active vault`, and a return to `[Locked]`. Relative paths still start in the terminal's working directory. Type `unlock`, enter the same password, and type `accounts`. Check that A and B match and press Enter at the account selection prompt. Use this restored vault for the rest of the walkthrough.

## 3. Add A to WalletChan and fund it

- [ ] **3.1 Add the public address.** Unlock WalletChan with its master credential and open **Accounts → Add account → LocalVault**. Paste **A**, name it `M2 A`, and click **Add account**. **Expect** `M2 A` is active, labelled **LocalVault**, and its full address matches A. Use the WalletChan master session for both transfers. The extension should only need A’s public address.
- [ ] **3.2 Fund A and B.** From a Sepolia faucet or a separate funded test account, send about `0.02` Sepolia ETH to **A** for the two transfers and their fees. Also send a small positive amount of test ETH to **B** so the first acceptance transfer fits the vault's default gas limit. Creating the key in LocalVault does not create B's account on Sepolia. Open `https://sepolia.etherscan.io/address/` followed by each address. **Expect** both incoming transfers are confirmed and both addresses have a positive ETH balance before you open WalletChan Send.
- [ ] **3.3 Keep the restored vault unlocked.** Confirm **Vault** is at the `[Unlocked]` menu from step 2.5. Keep the session open through sections 4–6. Each transfer still requires its own approval code.

## 4. Send 0.001 Sepolia ETH from WalletChan

- [ ] **4.1 Prepare the request.** In WalletChan, with `M2 A` selected, click **Send**. Select **Sepolia**, token **ETH**, recipient **B**, and amount `0.001`. Continue to the transaction review. Check the recipient and fee selection, then click **Confirm**. **Expect** box **1. Copy this request into LocalVault**, box **2. Paste the signed response**, and a disabled **Send signed transaction** button. Nothing has been broadcast.
- [ ] **4.2 Save the exact request.** On macOS, prepare `pbpaste > send-request.json` at the **Shell** prompt and leave it waiting for Enter. Then click **Copy LocalVault request** beside box 1 in WalletChan, return to **Shell**, and press Enter to run the prepared command. On Linux, open an empty `send-request.json` in a plain-text editor first, then copy box 1 and paste it into the file. Keep the request on the clipboard for the next step.
- [ ] **4.3 Review the bytes in the vault.** In **Vault**, type `sign`. Wait for `Paste the WalletChan request and press Enter`, paste box 1 and press Enter. Compare the terminal review with your intended transfer before typing the code:

  | Terminal field | Expected value |
  | --- | --- |
  | `Network`, `Type` | Ethereum Sepolia, chain ID `11155111`, EIP-1559 ETH transfer |
  | `From`, `To`, `Amount` | Full A, full B, `0.001 ETH` (`1000000000000000` wei) |
  | `Nonce`, `Gas limit` | Record the nonce and compare the limit with WalletChan. For B funded in step 3.2, a `21000` estimate normally gives `25200` gas with the buffer. |
  | `Max fee per gas`, `Max priority fee` | Compare both caps with the selected fees. The tip is included in the max fee per gas. |
  | `Max network fee`, `Max total cost` | Gas limit × max fee per gas, then that fee plus `0.001 ETH`. No `REFUSED:` line. |

  If a field differs from your intention, press Enter to reject and record the mismatch. The **Signing hash** in this review identifies the unsigned bytes. The transaction hash appears **after** approval.

- [ ] **4.4 Approve, paste and save.** Type the displayed four-character code and press Enter. **Expect** `Signed request`, `Transaction hash`, and a one-line response. A local macOS clipboard write reports `Copied to clipboard`. A terminal clipboard request reports `Clipboard copy requested`.

  Immediately paste into WalletChan box 2, before copying a hash or shell command. Compare it with the response printed in **Vault**, including `signedTx` and the transaction hash. Record the clipboard message and whether this first paste matched. Leave the matching response in box 2 for step 4.6. If the wrong text pastes, type `copy` in **Vault** and try again. You can also type `show` and manually copy the JSON.

  In **Vault**, check for `Last signed response (this session): show | copy | save | dismiss`. Press Enter at the empty `>` prompt and check for a fresh `>`. Type `sign` and press Enter at the empty paste prompt to go back. Type `show` and check that it still prints the same response. Record the transaction hash as **H1**. Type `save`. Check that `Current directory` shows your run directory. Enter `send-response.json` at the relative-or-absolute path prompt. **Expect** `Saved response to` followed by the full path to that file.
- [ ] **4.5 Verify the saved pair.** In **Shell**, run `./lvtool verify send-request.json send-response.json`. **Expect** `OK: response matches request, sender and hash`, H1, A, B, and `0.001 ETH`. If verification fails, stop before submitting.
- [ ] **4.6 Broadcast and confirm.** Check that WalletChan box 2 still contains the response for H1. To refill it from the verified file, use `pbcopy < send-response.json` in **Shell** on macOS and paste, or open the file and copy the complete JSON. Click **Send signed transaction** once. In **Activity**, open the transaction on Sepolia Etherscan. **Expect** a successful receipt with H1, A → B, and `0.001 ETH`. After confirmation, type `dismiss` in **Vault**. Check that `[Unlocked]` remains, the response menu disappears, and `show` reports `no signed response in this session`.

## 5. Reject a request in the same session

- [ ] **5.1 Request another transfer.** Repeat step 4.1 with `0.002 ETH` from A to B. Copy box 1. In the still-unlocked **Vault**, type `sign`, paste at the prompt, and press Enter. Check that the amount is now `0.002 ETH`.
- [ ] **5.2 Reject at approval.** At the code prompt, press **Enter with the field empty**. **Expect** `rejected by user`, a return to `[Unlocked]`, and no response actions. Type `show`. **Expect** `no signed response in this session`. The saved `send-response.json` still belongs to step 4.
- [ ] **5.3 Dismiss the browser request.** Leave box 2 empty and click **Reject** in WalletChan. Refresh A’s Activity and its Sepolia address page. **Expect** H1 is still A’s most recent outgoing transaction and no `0.002 ETH` transfer appears. In step 6.4, check that the rejected request did not consume a nonce. LocalVault stays unlocked.

## 6. Submit a dapp transfer and refuse the old response

- [ ] **6.1 Connect the test page.** Open the [MetaMask test dapp](https://metamask.github.io/test-dapp/) in the test Chrome profile. Choose **Use WalletChan** in the provider list, then **Connect**. Approve the connection for `M2 A`. In the page’s **Network Picker**, select **Sepolia** under test networks and approve the switch if prompted. **Expect** the page shows A and chain ID `0xaa36a7` (`11155111`). The network for this dapp tab can differ from the one used on WalletChan’s Send screen.
- [ ] **6.2 Create a plain transfer.** Find the dapp’s **Send form**. Set **Type** to `0x2`, verify **From** is A, and fill these fields. This form passes the quantity strings directly to `eth_sendTransaction`.

  | Field | Enter |
  | --- | --- |
  | To | Full address B |
  | Amount | `0x38d7ea4c68000` (0.001 ETH in wei) |
  | Max Fee | `0x6fc23ac00` (30 gwei in wei) |
  | Max Priority Fee | `0x59682f00` (1.5 gwei in wei) |
  | Data | `0x` (empty) |

  Click the form’s **Submit**. In WalletChan check the origin, A, B, Sepolia, amount and final selected fees. Click **Confirm**. **Expect** a new copy-paste request with its own `id` and an empty response box.

- [ ] **6.3 Deliberately submit the previous response.** In **Shell**, copy `send-response.json` from step 4 (`pbcopy < send-response.json` on macOS). Paste in box 2 **of the dapp request** and click **Send signed transaction**. **Expect** `This response belongs to a different request`. The current request stays open and nothing new is broadcast. Clear box 2. Leave this request open.
- [ ] **6.4 Sign the current request.** Prepare to save `dapp-request.json` as in 4.2, then copy the **current** box 1 and finish saving it. In **Vault**, type `sign`, paste at its prompt, and compare the fields as in 4.3. **Expect** A → B, `0.001 ETH`, and the next nonce after H1 if A has made no other outgoing transfers. Enter the code shown **for this review**. Record the new transaction hash as **H2**. Type `save` and enter `dapp-response.json`. In **Shell** run `./lvtool verify dapp-request.json dapp-response.json`. **Expect** `OK` and H2. No second vault unlock was needed.
- [ ] **6.5 Send and compare.** Use `copy` in **Vault** or copy `dapp-response.json`. Paste into the cleared box 2 and click **Send signed transaction**. **Expect** the dapp request completes. The test dapp’s **Send form** logs its returned hash in Chrome DevTools → **Console**. Compare it with H2 and the confirmed **Activity** / Sepolia Etherscan receipt. Check A → B and `0.001 ETH` again. Record both explorer links.

## 7. Check a fee refusal, lock release, and the updated backup

- [ ] **7.1 Check the current limits.** In **Vault**, type `config`. **Expect** current `maxGas` of `100000`, `maxFeePerGasGwei` of `50`, and a worst-case fee of `0.005 ETH` for the fresh store. At `Setting to change`, enter `maxGas`, then `30000`. Check the proposed maximum of `0.0015 ETH` and type the displayed code. **Expect** `Saved` and a return to the menu.
- [ ] **7.2 Trigger a refusal offline.** In **Shell**, replace the two quoted address placeholders with A and B. Run:

  ```sh
  ./lvtool request -from 'FULL_ADDRESS_A' -to 'FULL_ADDRESS_B' -value 0.001 -gas 40000 > over-limit.json
  cat over-limit.json
  ```

  Copy the single JSON line. In **Vault** type `sign`, paste it at the request prompt, and press Enter. **Expect** a full review showing `Gas limit: 40000`, a `REFUSED:` line mentioning `maxGas limit of 30000`, and no code prompt. Type `show` and check there is no signed response. Keep `maxGas` at `30000` so step 7.5 can verify that the archive restores the customized limit.

- [ ] **7.3 Demonstrate lock ownership.** With **Vault** still unlocked, run `./localvault accounts -keystore "$PWD/restore"` in **Shell**. **Expect** `vault is in use` before any password prompt. In **Vault**, type `lock`. In **Shell**, run `./localvault new -keystore "$PWD/restore"` and enter the original password. **Expect** success and a third address **C**. This changes the vault after the two-account backup.
- [ ] **7.4 Close an unlocked session at a password prompt.** In **Vault**, `unlock` with the original password. Type `export`, select account `1`, press Enter for the default format, and enter `cancelled-export.json`. At `Confirm vault password to export this key`, press **Ctrl-D**. **Expect** `Vault session closed` and a return to the shell. Immediately run `echo $?` in that tab. **Expect** `130`. Run `test ! -e cancelled-export.json && echo 'No export written'`. Typing should be visible again. Run `./localvault accounts -keystore "$PWD/restore"` and enter the original password to confirm the process released the lock.

- [ ] **7.5 Back up and restore the updated vault.** In **Vault**, reopen the session with `./localvault tui -keystore "$PWD/restore"`, then `unlock`. Type `backup` and enter the full path to `backup-abc.lvbackup` in the run directory. At the menu, type `restore`, choose `backup-abc.lvbackup`, and enter `history-restore` as the new vault directory. Use the original password at each prompt.

  **Expect** both commands to report three accounts and two signatures. Once the restored vault is selected, type `unlock`, enter the original password, and use `accounts` to verify A, B and C. Press Enter at the account selection prompt. Type `config` and check that `maxGas` is `30000` and the worst-case fee is `0.0015 ETH`. Press Enter to return to the menu. Then type `history`. **Expect** H2 and H1, newest first, both marked `Signed`. The rejected request has no entry. Try an unlisted entry number and check that the same page stays open. Enter H1’s entry number and compare its original fee caps and transaction hash. Type `save`, give the filename `history-h1.json`, then press Enter to return to the same history page. Press Enter again to return to the menu and type `quit`. In **Shell** run `cmp send-response.json history-h1.json && ./lvtool verify send-request.json history-h1.json`. **Expect** identical files and successful verification of H1.

## If a step stalls

| What you see | What to do |
| --- | --- |
| `choose sign first` | Wait for the menu, type `sign`, then paste only at the request prompt. |
| First transfer to B exceeds `maxGas` (for example `248869`) | Check B's Sepolia ETH balance and address. If B is still unfunded, complete step 3.2, dismiss the old request and start a new Send so WalletChan estimates again. Keep the default limits for this test. |
| Clipboard still holds the request after `copy` | Use the response file written by `save`. Some terminals ignore requests to update the system clipboard. |
| `verify` or `restore` reports that the backup file is missing | Check the path against `Current directory`, or enter the full path to the file saved by `backup`. Both commands return to the menu before asking for a password. |
| WalletChan popup closed or request expired | Open WalletChan from Chrome’s extensions menu. On its home screen, click the **Pending Request** banner and select the transfer if a list opens. Click **Confirm** to regenerate box 1, or **Edit → Confirm** if the expired box is still visible. Save the new request and response under a fresh pair of filenames and verify that pair before submitting. |
| Nonce changed or submission appears stuck | Look up the recorded hash in Activity and on Sepolia Etherscan before retrying. For a stale nonce, use **Edit → Confirm** and sign the fresh request. |
| Activity shows an uncertain submission after a restart | WalletChan polls the saved hash and keeps its nonce reserved across **Clear Transaction History**. If the hash stays unobserved and the nonce stays unchanged, record the hash and mark the live step blocked. |
| No test ETH or Sepolia RPC unavailable | Record the live step as **blocked**. You can still complete the local account, refusal and recovery checks. |

## Results

Use a fresh copy of this table for each regression run.

Tester / date: ______ · OS / terminal: ______ · Chrome version: ______

LocalVault revision and local changes: ______ · WalletChan revision and branch: ______

| Check | Pass / Fail / Blocked | Evidence |
| --- | --- | --- |
| 1. Build and offline tests | | Version and suite results |
| 1.5 History clearing and nonce reservation | | LocalVault transaction execution suite result |
| 2. Account creation and scratch restore | | A and B matched, clipboard method |
| 3. Browser account and funding | | Active account A, Sepolia balance |
| 4. WalletChan Send | | Clipboard message, first paste matched (yes/no), H1 explorer link, nonce, actual fee |
| 5. Rejection | | No response or new outgoing transfer |
| 6. Dapp and stale response | | Refusal text, H2 explorer link, nonce |
| 7. Refusal, lock, backup and interrupt | | Recovered A/B/C, fee limit, original H1 response, exit code |

**Accept M2** when the required checks pass, both receipts match the terminal hashes, and you could complete both transfers in the same unlocked session. Record any step where installation, copying, review or recovery was confusing. For a failure, note the step number, expected result and actual text. Keep the run directory until you have recorded the evidence and retained any test keys you still need.
