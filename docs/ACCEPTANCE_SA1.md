# SA1 walkthrough · one stealth payment on Sepolia

You’ll register a recipient, look up their registered meta-address, send **0.01 test ETH** and send **0.001 test ETH** from the receiving address. For a new run, use a fresh vault. If you already started, continue with your existing vault and WalletChan account. You need one terminal, Chrome, your Sepolia RPC URL, a funded WalletChan seed or private-key account and a separate test address for the outgoing transfer.

## 1. Build SA1

In the terminal, start in the directory containing `walletchan` and `localvault`. The first two Node commands remeasure gas using your existing `walletchan/.env.local` and install the limits before either app is built.

```sh
cd ~/Projects/FIN564/myproject
ROOT="$PWD"
RUN=$(mktemp -d "$HOME/lv-sa1.XXXXXX")
printf 'Your SA1 folder: %s\n' "$RUN"
cd "$ROOT/walletchan"
pnpm install --frozen-lockfile &&
  node --env-file=.env.local apps/extension/scripts/sa1-spike.mjs simulate > "$RUN/gas.json" &&
  node apps/extension/scripts/sa1-gas-policy.mjs "$RUN/gas.json" --write &&
  make -C "$ROOT/localvault" build OUT_DIR="$RUN" &&
  pnpm build:extension &&
  "$RUN/localvault" version
```

Continue when the last line says `localvault 0.0.5-sa1`. An older SA1 binary can report `unknown field "params.payment"` for a private send. Run `"$RUN/localvault" help verify` and confirm it takes a vault file. Launch the rebuilt binary with `-vault FILE`. If the RPC reports an error, use the [gas setup troubleshooting](SA1_RELEASE_CHECKS.md#gas-setup-troubleshooting).

In a test Chrome profile, open `chrome://extensions`, enable **Developer mode**, click **Load unpacked** and select `walletchan/apps/extension/build`. If already loaded, click **Reload**. Open WalletChan and unlock or finish onboarding.

## 2. Create the recipient and back it up

Launch the vault from the same terminal.

```sh
cd "$RUN"
./localvault tui -vault "$RUN/recipient.lvault"
```

At the vault’s `>` prompt, enter one command at a time. SA1 creates `recipient.lvault` on the first account save.

1. Type `unlock`. Choose a new vault password and repeat it.
2. Type `new`. Save the printed **account address** (`0x…`). You’ll add it to WalletChan.
3. Type `stealth`, then `init`, then `1` to select the account. Save the full **meta-address** (`st:eth:0x…`) for registration in step 3.
4. Leave the source unlocked. In a second terminal in the run directory, run `cp recipient.lvault recipient-copy.lvault` and `./localvault verify recipient-copy.lvault`. Enter the original password. Open `./localvault tui -vault recipient-copy.lvault`, unlock, then use `stealth → show → 1` to compare the meta-address. Use this renamed copy for registration, scanning and withdrawal below.

## 3. Register the recipient in WalletChan

The recipient signs once to publish the link between their ordinary account address and their stealth meta-address on Sepolia. Step 4 checks that a sender can look it up. If you already started registration, continue at the first unfinished item below.

1. Open **Accounts → Add account → LocalVault**, paste the ordinary **account address** (`0x…`) from step 2 and name it **SA1 recipient**. Fund that address with enough Sepolia ETH for the registration fee.
2. Open **Receive → Network** on that account’s home screen. Enter your Sepolia RPC URL and click **Enable Stealth network**.
3. Open **Receive**. If it shows **Registered**, click the displayed meta-address to copy it and compare it with step 2 before continuing to step 4. If it shows **Unregistered**, paste the meta-address from step 2 into **LocalVault meta-address** and click **Prepare registration**. Once WalletChan shows **Request for LocalVault**, click **Copy request**.
4. In the vault terminal, type `sign` and paste that request. Check the recipient’s account, their full meta-address, zero ETH value and the maximum fee. Enter the approval code. If you already signed, use the existing response. Type `copy` for the last response in that session, or open `history`, select the registration entry, check its request ID and choose `copy`.
5. Paste the signed response into **Response from LocalVault** and click **Verify and broadcast**. If WalletChan already shows the registration hash, click **Check receipt**. **Succeeded in block** means the registration was mined. When Sepolia finalizes that block, click **Check receipt** again. Once confirmed, save the hash and go to step 4.

## 4. Send 0.01 test ETH

1. Use the back arrow in **Stealth payments** to return to the wallet home screen. In **Public** mode, click the current account name and select a funded **LocalVault**, **seed phrase** or **private-key** sender.
2. On the home screen, click **Send** beside **Swap**. On the **Send** screen, paste the recipient’s meta-address or choose **Send stealth payment** for LocalVault (**Stealth payments on Sepolia** for an extension signer). If prompted, choose **Switch to Sepolia**.
3. On **Send privately**, check that the network is **Sepolia**. Select **ETH** in the token picker. In **Stealth recipient**, paste the recipient’s ordinary **account address** (`0x…`) and wait for WalletChan to check it. Compare the displayed meta-address with the full `st:eth:0x…` value from step 2.
4. Enter **0.01** in **Amount (ETH)** and click **Review private payment**. The review shows the gas fee and two steps. WalletChan sends the ETH, then posts the notice the recipient’s vault uses to find it. Save the **one-time address** for comparison. For LocalVault, choose **Get LocalVault request**, copy the request, and choose **sign** in the unlocked terminal. Compare the one-time address, amount and maximum fees, approve the displayed step, then paste the response into WalletChan and choose **Submit signed transaction**. Repeat for **Post payment notice**. With an extension signer, choose **Confirm payment**.
5. Watch **Send ETH**, then **Post payment notice**. Each row shows its hash when WalletChan submits that transaction. **Payment confirmed** means both succeeded. Save both transaction hashes, then click **Done** to return to wallet home. If you closed the screen earlier, reopen it from the same sender. Use **Resume payment** on the saved payment if it is pending.

## 5. Find and spend the payment

1. Open the recipient account’s home and choose **Receive → Scan → Scan now**. Continue or pause the scan as needed. Each log request covers at most ten blocks.
2. Choose **Copy scan request**. In the unlocked LocalVault terminal, enter `stealth`, then `scan`, paste the request and press Enter. Check each matching address and its owner. LocalVault prints one JSON response for the batch and copies it to the clipboard. Type `copy` to copy it again, or press Enter to go back.
3. Paste the response into **Scan → Response from LocalVault** and choose **Apply matches**. Back on the account home, check the combined Sepolia balance and the funded address under **Assets → Stealth addresses**.
4. Open that address and verify its QR, copy and Sepolia Etherscan controls use the same address. Select **Activity**, then select a payment to open **Transaction details**. Follow **View log** and **Public registry**. A separately identified transfer has its own link. Check the block and log index under **Advanced details**. Use Back to return to the selected Activity row.
5. Choose **Send** on the address home. Select ETH, enter **0.001** and a test destination, then **Review send**. Compare the sender and maximum fee. Copy the request, choose `sign` in the terminal and approve the decoded transaction. Paste the response into WalletChan and choose **Verify and broadcast**.
6. Check the receipt in **Activity**. Verify the Sepolia transaction’s sender, destination and amount. Once finalized, confirm the updated address balance on the main account home.

After approving the withdrawal, use `save` to save its response as `withdrawal.json`. Keep the corresponding WalletChan request as `withdrawal-request.json`. From the run directory copy `recipient-copy.lvault` to `after-withdrawal.lvault`. Verify it with `./localvault verify after-withdrawal.lvault`, then unlock `./localvault tui -vault after-withdrawal.lvault`. In **Transaction history**, select the withdrawal and save its response as `recovered.json`. Compare `cmp withdrawal.json recovered.json` and run `./lvtool verify withdrawal-request.json recovered.json`. Check the recovered one-time sender and hash.

To test **Swap**, request an ETH/USDC quote from the address home. Compare the input, minimum output, beneficiary, fee and expiry in the terminal. A USDC sale may require signing the exact router allowance before obtaining a fresh quote. A usable quote requires Sepolia pool liquidity.

To test **Sign**, review a personal message, approve it in the vault and verify the response. For an injected dapp, choose **Use this address with dapps**, select the address for the site and initiate a Sepolia `personal_sign` request. Complete the exchange in WalletChan’s confirmation screen. Verify the returned signature against that address and the original bytes.

## Optional · keep an existing M2 account

Only use this if you want the **same ordinary account address**. In your old M2 vault, choose `export`, select the account, enter `v3` for the format, and save the file with an export password. This is Ethereum’s standard encrypted **single-key file**. SA1 can decrypt it and store the same private key in its new vault, so the public address stays the same.

In step 2, after `unlock`, choose `import` in place of `new`. Enter the file’s full path and its export password. Check the printed address against the old one, then continue with `stealth → init`. Keep the M2 vault or its backup for old history and settings. The new stealth profile is recovered from the full vault copy you make **after** `init`.
