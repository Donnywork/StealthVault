# M1 acceptance guide

The developer confirmed M1 acceptance on 2026-11-27 for the WalletChan
`localVault` copy-paste account. Use this checklist to repeat the single-command
CLI flow on the `add-localvault` branch. Use the [M2 guide](ACCEPTANCE_M2.md)
for the current terminal session. The M1 acceptance criterion is:

> WalletChan can send a supported Sepolia transfer signed by LocalVault with
> no private key imported into the browser. The user reviews and approves the
> transaction outside the extension, moves envelopes by copy and paste, and
> WalletChan verifies and broadcasts the result.

It also checks that everything LocalVault doesn't support yet is refused
cleanly. Plan on about 45 minutes, most of it waiting for Sepolia blocks.
Tick each box as you go. If any **Expect** line doesn't match what you see,
stop and record it in [Results](#results).

> Use only throwaway testnet keys created here. Never use a real key or
> seed, and use a separate Chrome profile for the test.

## What M1 supports

| Request | Behaviour for a LocalVault account |
| --- | --- |
| Send screen: ETH on Sepolia | Copy-paste signing |
| Dapp `eth_sendTransaction`: plain ETH transfer on Sepolia | Copy-paste signing |
| Any other chain, token/NFT transfers, contract calls | Blocked before anything is copied |
| `personal_sign` (Sign-In with Ethereum), typed data | Reject-only prompt |
| Batches, swaps, Safe, speed-up/cancel, sponsored/fee-token, 7702/7715, Privacy Pools | Not offered or rejected |

## 0. Setup

### 0.1 LocalVault and two throwaway keys

```sh
cd path/to/localvault                    # your checkout of this repository
make build OUT_DIR="$HOME/lv-m1"
cd ~/lv-m1
export LOCALVAULT_KEYSTORE=~/lv-m1/keystore
nonet() { sandbox-exec -p '(version 1)(allow default)(deny network*)' "$@"; }
nonet ./localvault new        # key A: the LocalVault account (choose a password)
nonet ./localvault new        # key B: a recipient for test transfers
./localvault accounts
```

If you open a new terminal tab, run the `cd`, `export` and `nonet` lines
again.

- [ ] **0.1** **Expect:** two addresses. Call the first one **A** and the
  second **B**.

### 0.2 Fund A and B with Sepolia ETH

Get about 0.05 Sepolia ETH for **A** from a Sepolia faucet. Fund **B** with a
small positive amount so WalletChan's gas estimate fits the default vault limit.

- [ ] **0.2** **Expect:** both balances show on Sepolia Etherscan.

### 0.3 Build WalletChan

Use the Node version selected by the WalletChan checkout and its `packageManager`
version of pnpm. If using Corepack, enable the pnpm shim before building:

```sh
corepack enable pnpm
cd path/to/walletchan                    # the add-localvault branch
pnpm install --frozen-lockfile
pnpm build:extension
```

- [ ] **0.3** **Expect:** the build ends without errors and creates
  `apps/extension/build/`.

### 0.4 Load the extension

In a fresh Chrome profile, open `chrome://extensions`, turn on
**Developer mode**, click **Load unpacked**, and pick
`walletchan/apps/extension/build/`. Complete onboarding with a new wallet
(it creates a seed account; that's fine).

- [ ] **0.4** **Expect:** WalletChan opens and shows its home screen.

### 0.5 Automated checks (optional, about 2 minutes)

```sh
cd path/to/walletchan/apps/extension
pnpm exec tsc --noEmit -p tsconfig.json
pnpm exec tsx --test tests/localVault/*.test.ts tests/accounts/*.test.ts tests/safe/accountTypePolicy.test.ts tests/ui/moduleSizeBudget.test.ts
```

- [ ] **0.5** **Expect:** no type errors; all listed tests pass.

## 1. Add the LocalVault account

Open **Accounts → Add account**.

- [ ] **1.1 The option exists.** **Expect:** a **LocalVault** tile next to
  View-only, Ledger and the others.
- [ ] **1.2 Bad input is refused.** Choose LocalVault and type `hello`.
  **Expect:** **Add account** stays disabled. Type a 0x address with one
  digit missing. **Expect:** still disabled. Paste **A** exactly as
  LocalVault printed it, then change the case of one letter (for example
  `a` → `A`). **Expect:** still disabled (the checksum catches the typo).
- [ ] **1.3 Add it.** Paste address **A**, name it `LocalVault A`, click
  **Add account**. If asked, enter your WalletChan password.
  **Expect:** "Account added", and `LocalVault A` becomes the active account
  with its Sepolia balance from 0.2.
- [ ] **1.4 No duplicates.** Try to add **A** again as LocalVault.
  **Expect:** "An account with this address already exists".
- [ ] **1.5 Label.** Open the account picker / account settings.
  **Expect:** the account is labelled **LocalVault**.

## 2. Send ETH on Sepolia (the main acceptance check)

- [ ] **2.1 Send screen.** With `LocalVault A` active, click **Send**,
  choose network **Sepolia** and token **ETH**, recipient **B**, amount
  `0.001`. **Expect:** a notice that you sign in LocalVault by copy and paste
  and that only Sepolia ETH transfers are supported. Continue.
- [ ] **2.2 Review screen.** **Expect:** the normal transaction review with
  recipient B, 0.001 ETH, the gas fee picker (Slow / Normal / Fast /
  Custom), and the text "Sign this in LocalVault…". Pick a fee tier.
- [ ] **2.3 Create the request.** Click **Confirm**.
  **Expect:** a read-only box "1. Copy this request into LocalVault"
  containing one line starting with `{"v":1,"id":"…","method":"signTransaction"`,
  an empty "2. Paste the signed response" box, and a disabled **Send signed
  transaction** button. The fee picker can no longer be changed.
- [ ] **2.4 Sign in LocalVault.** Prepare the first command below in the shell and leave it waiting for Enter. Click the copy icon next to the request, return to the shell and press Enter. Then run the second command. You don't need to specify an account on the command
  line. WalletChan puts the sender address (**A**) in `params.from`, and
  LocalVault looks up that address in the keystore from step 0.1. If the
  address is missing, signing stops with `account not found in vault`.

  ```sh
  pbpaste > req.json
  nonet ./localvault sign -o resp.json req.json
  ```

  **Review again in the terminal.** Before asking for approval, `sign`
  displays “Transaction to sign” with the transfer details it decoded.
  Compare the full **From** and **To** addresses with **A** and **B**. Check
  the network (Sepolia, chain ID 11155111), amount (0.001 ETH), nonce,
  gas limit, and fee caps against your WalletChan review. **Max total cost**
  is the amount plus the maximum network fee.

  If anything differs, press Enter at the code prompt to reject. If everything
  matches, type the displayed code, then enter the LocalVault password from
  step 0.1. **Expect:** LocalVault signs with A's key and writes `resp.json`.
  For each later signing run, choose a fresh `-o` filename and copy that file.
  The CLI refuses to overwrite a previous response.
- [ ] **2.5 Check the response independently (optional).**
  `./lvtool verify req.json resp.json` **Expect:** `OK` and the same fields.
- [ ] **2.6 Paste and send.** `pbcopy < resp.json`, paste into box 2, click
  **Send signed transaction**. **Expect:** the "sent" screen (or the popup
  closes), and Activity shows the transfer as pending, then confirmed.
- [ ] **2.7 On chain.** Open the transaction from Activity on Sepolia
  Etherscan. **Expect:** from **A**, to **B**, value 0.001 ETH, and the same
  nonce and fees LocalVault displayed. The hash equals `result.hash` in
  `resp.json`.

## 3. Bad responses are refused (nothing is broadcast)

Each step starts a new Send of 0.001 ETH from A to B and clicks
**Confirm** to create a fresh request. After each step, check that Activity
shows **no** new transaction.

- [ ] **3.1 Rejected in the vault.** Prepare `pbpaste > req.json && nonet ./localvault sign req.json` in the shell. Copy the request and press Enter to run the command. Press Enter again
  at the confirmation prompt. **Expect:** LocalVault prints nothing to paste.
  In WalletChan, **Send signed transaction** stays disabled; click
  **Reject**. **Expect:** the request disappears.
- [ ] **3.2 Garbage.** Paste `hello` and click **Send signed transaction**.
  **Expect:** "Response is not valid JSON…", the request stays open.
- [ ] **3.3 Response for a different request.** Sign the current request
  into `resp-old.json`. In WalletChan click **Edit**, then **Confirm** again
  (this creates a new request id). Paste `resp-old.json`.
  **Expect:** "This response belongs to a different request".
- [ ] **3.4 Tampered signature.** Sign the current request into
  `resp-tamper.json`, open it in a text editor, change one hex digit near the end
  of `signedTx`, save, paste it. **Expect:** an error such as "Signed
  transaction does not match…", "Signature…" or "…signed by a different
  address", and nothing is sent.
- [ ] **3.5 Closed popup.** Create a request, close the WalletChan popup,
  reopen it and open the pending request. **Expect:** you are back at the
  review screen; **Confirm** creates a new request (a response for the old
  one is refused as in 3.3). Reject it when done.

## 4. Unsupported requests are blocked

- [ ] **4.1 Wrong network.** Start a Send of ETH on another network (for
  example Base). On the review screen **Expect:** "LocalVault accounts can
  only send on Sepolia for now." and **Confirm** disabled. Reject.
- [ ] **4.2 Token transfer.** If A holds any Sepolia ERC-20 token, start a
  Send of that token. **Expect:** "…only send plain ETH transfers…" and
  **Confirm** disabled. (Skip if A has no tokens.)
- [ ] **4.3 Swap.** Open **Swap**. **Expect:** swapping is not available for
  this account.

## 5. Dapp requests

Use the MetaMask test dapp at `https://metamask.github.io/test-dapp/` with
WalletChan as the injected wallet, on Sepolia, connected as `LocalVault A`.

- [ ] **5.1 Message signing is reject-only.** Click **Personal Sign**.
  **Expect:** WalletChan shows "LocalVault accounts can only send Sepolia ETH
  transfers. Message signing is not supported yet." with only a **Reject**
  button. Reject; the dapp shows a user-rejected error.
- [ ] **5.2 Typed data is reject-only.** Click **Sign Typed Data V4**.
  **Expect:** the same reject-only prompt.
- [ ] **5.3 Dapp ETH transfer works.** Create a plain ETH transfer using the
  test dapp's **Send form** and the fields in [M2 step 6.2](ACCEPTANCE_M2.md#6-submit-a-dapp-transfer-and-refuse-the-old-response).
  Use **LocalVault A** as the connected account. Complete the copy-paste review
  using the CLI from section 2. **Expect:** the dapp receives the transaction
  hash and it confirms on Sepolia.
- [ ] **5.4 Batches are refused.** If the dapp offers `wallet_sendCalls`
  (EIP-5792), try it. **Expect:** "Active account does not support batch
  transactions". (Skip if the dapp has no such button.)

## 6. No secret in the extension

- [ ] **6.1 Storage holds only the address.** On `chrome://extensions`,
  click **service worker** under WalletChan to open DevTools, and run in the
  Console:

  ```js
  chrome.storage.local.get("accounts").then(({ accounts }) =>
    console.log(accounts.filter((a) => a.type === "localVault")))
  ```

  **Expect:** one object with exactly `id`, `type: "localVault"`,
  `address` (A, lowercase), `displayName` and `createdAt`. No key or
  keystore fields.
- [ ] **6.2 Nothing for A in the key vault.**

  ```js
  const { accounts } = await chrome.storage.local.get("accounts");
  const id = accounts.find((a) => a.type === "localVault").id;
  const { pkVault } = await chrome.storage.local.get("pkVault");
  console.log(pkVault?.entries?.some((e) => e.id === id) ?? false)
  ```

  **Expect:** `false`.
- [ ] **6.3 Prepared requests are public and short-lived.** Create a
  request (Send → Confirm), then run
  `chrome.storage.session.get(null).then((s) => console.log(Object.entries(s).filter(([k]) => k.startsWith("localVaultRequest:"))))`.
  **Expect:** a `localVaultRequest:<txId>` entry for this pending request with
  public transaction fields (`unsignedTx`, `from`, `nonce`, …) and a master
  session binding in the current build. Earlier rejected reviews
  can leave public entries for the rest of the browser session. Reject the request.
- [ ] **6.4 WalletChan never asked for the key.** **Expect:** at no point in
  sections 1–5 did WalletChan ask for a private key or seed phrase for A.

## 7. Clean up

```sh
cd ~ && rm -rf ~/lv-m1
unset LOCALVAULT_KEYSTORE
```

Remove the test Chrome profile. Only do this after recording results.

## Results

The milestone sign-off is recorded above. The table and build fields below
are for a new run.

| Section | Pass / Fail | Notes |
| --- | --- | --- |
| 0 Setup | | |
| 1 Add account | | |
| 2 Send ETH on Sepolia | | |
| 3 Bad responses refused | | |
| 4 Unsupported requests blocked | | |
| 5 Dapp requests | | |
| 6 No secret in the extension | | |

Tested by: ______  Date: ______  WalletChan commit: ______  LocalVault commit: ______

**M1 accepted** when sections 1–6 pass. In particular, 2.7 shows the
transfer on Sepolia from A, section 3 broadcasts nothing, and 6.1–6.2 show
no secret in the extension.
