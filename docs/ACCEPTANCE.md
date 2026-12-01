# M0 acceptance guide

The developer accepted the standalone CLI milestone on 2026-11-26. Use this
checklist for a fresh CLI regression run. The
[M2 guide](ACCEPTANCE_M2.md) covers the current terminal session and WalletChan.
The M0 acceptance criterion is:

> With networking disabled, a fresh testnet key can sign an explicitly
> approved, supported request envelope through the CLI. The resulting
> transaction can be independently decoded and verified. Rejecting a request
> returns no signature.

It also covers the terminal safeguards, policy rejections and backup and
recovery. Plan on about 20 minutes. Tick each box as you go. If any
**Expect** line doesn't match what you see, stop and record it in
[Results](#results).

> Use only the throwaway key this guide creates. Never use a real key or
> seed here.

## 0. Setup

All work happens in a scratch folder with its own keystore, so your default
keystore (`~/Library/Application Support/LocalVault/keystore`) is never
touched.

```sh
cd path/to/localvault        # your checkout of this repository
LV_SRC=$PWD
make build OUT_DIR="$HOME/lv-acceptance"
cd ~/lv-acceptance
export LOCALVAULT_KEYSTORE=~/lv-acceptance/keystore
nonet() { sandbox-exec -p '(version 1)(allow default)(deny network*)' "$@"; }
```

`nonet` runs a command with all network access denied by macOS. If you open
a new terminal tab, run the `LV_SRC`, `export` and `nonet` lines again.

- [ ] **0.1 Network really is blocked.**
  `nonet curl -sS -m 5 https://example.com -o /dev/null; echo "exit=$?"`
  **Expect:** `Could not resolve host` and a non-zero exit. Then run
  `curl -sS -m 5 https://example.com -o /dev/null; echo "exit=$?"`, which
  **should** print `exit=0`. This proves `nonet` is what blocks the network.

- [ ] **0.2 Unit tests pass.**
  `(cd "$LV_SRC" && go test -count=1 ./...)`
  **Expect:** all packages report `ok` or `[no test files]`.

## 1. Create a fresh vault and key (offline)

- [ ] **1.1** `nonet ./localvault new`
  This is the first run, so it creates the vault. Enter a vault password of
  at least 8 characters, twice. Keep it; you need it below.
  **Expect:** `Creating a new vault in …/keystore`, `Added a new key to
  …/keystore/vault.json`, then the address on its own line (`0x…`, mixed
  case).

- [ ] **1.2 Password rules.** Use a scratch folder so your vault is not
  touched: `nonet ./localvault new -keystore ./pw-test` and enter `short`.
  **Expect:** `vault password must be at least 8 characters`. Run it again
  with two different passwords.
  **Expect:** `passwords do not match`. Then `ls pw-test` fails (nothing
  was created).

- [ ] **1.3 Second key, same password.** `nonet ./localvault new`, then
  your vault password (asked once, not twice).
  **Expect:** a second address. Then run it once more with a wrong password.
  **Expect:** `wrong password`, and no third key.

- [ ] **1.4 Address listing.**
  `./localvault accounts`
  **Expect:** a vault password prompt, then the two addresses from 1.1 and
  1.3. Set the first one for later steps (this asks for the password again): `FROM=$(./localvault accounts | head -1); echo $FROM`

- [ ] **1.5 Permissions and encryption.**
  `stat -f '%Sp %N' keystore keystore/vault.json`
  **Expect:** `drwx------` on the folder and `-rw-------` on the file.
  Then run `cat keystore/vault.json`.
  **Expect:** `"format": "localvault-vault"`, `"name": "scrypt"`, a
  `masterKey`, and one entry per account with an encrypted `account` and
  `key`, but no plaintext address or private key.

## 2. Vault-copy import and key export compatibility

Use the [M2 backup and restore steps](ACCEPTANCE_M2.md#2-create-two-accounts-and-rehearse-recovery-before-funding) for full-vault recovery. This section checks key import and export compatibility.

- [ ] **2.1 Make a vault-copy test fixture.**
  `mkdir -p backup && cp keystore/vault.json backup/`

- [ ] **2.2 The backup decrypts.**
  `nonet ./localvault verify-backup backup/vault.json`, then your vault
  password.
  **Expect:** `OK: backup/vault.json decrypts to 2 key(s):` and both
  addresses.

- [ ] **2.3 Wrong password is refused.** Repeat 2.2 with a wrong password.
  **Expect:** `wrong password`, exit code 1 (check with `echo $?`).

- [ ] **2.4 Import keys into an empty vault.**
  `nonet ./localvault import -keystore ./restore-test backup/vault.json`.
  Enter the backup's (vault) password, then choose a password for the new
  vault, twice. Then run `./localvault accounts -keystore ./restore-test`.
  **Expect:** `Imported 0x…` twice, and `accounts` prints the same two
  addresses as 1.4.

- [ ] **2.5 No duplicates.** Run the same `import` again (backup password,
  then the restore-test vault password).
  **Expect:** `account 0x… is already in the vault`.

- [ ] **2.6 Export one key, AES-256 (default).**
  `nonet ./localvault export $FROM backup/one.json`. Enter your vault
  password, then a new export password, twice.
  **Expect:** `Exported 0x… to backup/one.json (localvault format)`. Then
  `nonet ./localvault verify-backup backup/one.json` with the export
  password shows exactly `$FROM`.

- [ ] **2.7 Export one key, standard keystore v3 (AES-128).**
  `nonet ./localvault export -format v3 $FROM backup/one-v3.json`, same
  prompts. Then `grep -o '"cipher":"[^"]*"' backup/one-v3.json`.
  **Expect:** `"cipher":"aes-128-ctr"`. If Foundry is installed,
  `cast wallet address --keystore backup/one-v3.json` (export password)
  prints `$FROM`.

- [ ] **2.8 Export never overwrites.** Repeat 2.7.
  **Expect:** an error that `backup/one-v3.json` already exists, before any password
  prompt. Clean up with `rm -rf restore-test`.

## 3. Build test requests

`lvtool` builds the unsigned request envelope offline for this CLI check.
For a request from the extension, use the [M1 walkthrough](ACCEPTANCE_M1.md).

```sh
TO=0x1111111111111111111111111111111111111111
./lvtool request -from $FROM -to $TO -value 0.01 -nonce 0 > req.json
cat req.json
```

- [ ] **3.1** **Expect:** one line, about 270 bytes, of the form
  `{"v":1,"id":"…","method":"signTransaction","params":{"chainId":11155111,"from":"<your address>","tx":"0x02f2…"}}`.

## 4. Inspect without signing

- [ ] **4.1** `nonet ./localvault inspect req.json`
  **Expect** the address of your key and a fresh request ID. The signing
  hash depends on the unsigned transaction fields and is fixed for this example:
  ```text
  Request id: 1724a98a6ec9052fabfcfb6503e4f976
  Transaction request (decoded by LocalVault from the request bytes)
    Network:                 Ethereum Sepolia (testnet), chain ID 11155111
    Type:                    EIP-1559 ETH transfer
    From:                    <your address>
    To:                      0x1111111111111111111111111111111111111111
    Amount:                  0.01 ETH  (10000000000000000 wei)
    Nonce:                   0
    Gas limit:               21000
    Max fee per gas:         30 gwei  (base fee + tip, at most)
    Max priority fee:        1.5 gwei  (tip, part of the max fee)
    Max network fee:         0.00063 ETH  (gas limit × max fee per gas)
    Max total cost:          0.01063 ETH  (amount + max network fee)
    The network fee charged is gas used × (base fee + tip), usually less than the maximum.
    Signing hash:            0x7516e2013f7b0b8f008094326f9a2af88390d3ae0ae56d1366dd9ac793b2f72b
    Your limits:             gas ≤ 100000, max fee per gas ≤ 50 gwei
  Inspection only. Nothing was signed.
  ```
- [ ] **4.2 Piped input works.** `cat req.json | nonet ./localvault inspect`
  **Expect:** the same review.

## 5. Reject: no signature

- [ ] **5.1** `nonet ./localvault sign req.json > reject.out; echo "exit=$?"`
  Check the review. At `To sign this transaction, type the code XXXX …`,
  just press Enter.
  **Expect:** `rejected by user`, `No signature was produced.` and `exit=3`.
  Then run `wc -c reject.out`, which **must** be `0`.

- [ ] **5.2 Only the shown code counts.** Repeat 5.1 and type `yes`.
  **Expect:** the same rejection and an empty file. Typing a different
  code also rejects. Run it once more and note that the code changes on
  every run.

- [ ] **5.3 Wrong password gives no signature.** Repeat 5.1, type the
  shown code, then enter a wrong password.
  **Expect:** `wrong password`, `exit=1`, and an empty output file.

## 6. Approve and sign (the main acceptance check)

- [ ] **6.1** `nonet ./localvault sign -o resp.json req.json`
  Check the review, type the shown code (case doesn't matter), then enter
  your password.
  **Expect:** `Signed. Transaction hash 0x…` and
  `Response envelope written to resp.json`.

- [ ] **6.2 Response shape.** `cat resp.json`
  **Expect:** one line,
  `{"v":1,"id":"<same id as req.json>","result":{"signedTx":"0x02f875…","hash":"0x…"}}`.
  It contains no private key or password.

- [ ] **6.3 Verify the signed transaction against the request.**
  `./lvtool verify req.json resp.json`
  **Expect:** `OK: response matches request, sender and hash`. The decoded
  `to`, `value 0.01 ETH`, `nonce 0`, `gas 21000`, `maxFee 30 gwei` and
  `maxPriority 1.5 gwei` must match section 4.

- [ ] **6.4 Signing is deterministic.** Sign the same `req.json` again with
  `-o resp2.json`, then run `diff resp.json resp2.json && echo same`.
  **Expect:** `same`. Signatures follow RFC 6979, so the same transaction
  gives the same signature.

## 7. Independent decoding (different implementation)

`lvtool` uses go-ethereum like the vault does. For a truly independent
check, decode the result with viem (TypeScript). Requires Node; it
downloads viem into a temporary folder.

```sh
mkdir -p /tmp/lv-viem && (cd /tmp/lv-viem && npm init -y >/dev/null && npm i --silent viem@2.21.0)
cat > /tmp/lv-viem/check.mjs <<'EOF'
import { readFileSync } from 'node:fs';
import { parseTransaction, recoverTransactionAddress, serializeTransaction, keccak256 } from 'viem';
const [req, resp] = process.argv.slice(2).map(f => JSON.parse(readFileSync(f, 'utf8')));
const tx = parseTransaction(resp.result.signedTx);
const { r, s, v, yParity, ...unsigned } = tx;
const from = await recoverTransactionAddress({ serializedTransaction: resp.result.signedTx });
console.log(tx);
console.log('sender == from        :', from === req.params.from);
console.log('unsigned == request tx:', serializeTransaction(unsigned) === req.params.tx);
console.log('keccak(signed) == hash:', keccak256(resp.result.signedTx) === resp.result.hash);
EOF
node /tmp/lv-viem/check.mjs req.json resp.json
```

- [ ] **7.1** **Expect:** three `true` lines, plus decoded fields matching
  section 4. viem shows `nonce: undefined` when the nonce is 0; that is a
  viem quirk, not a bug.

## 8. Policy and malformed-input rejections

Unless a step says otherwise, each command should end with
`No signature was produced.` and `exit=3`.

- [ ] **8.1 Wrong chain (mainnet).**
  `./lvtool request -from $FROM -to $TO -value 1 -chain 1 | nonet ./localvault inspect; echo "exit=$?"`
  **Expect:** `chain ID 1 is not allowed`.
- [ ] **8.2 Gas limits.** WalletChan's normal gas (25 200) is accepted:
  `./lvtool request -from $FROM -to $TO -value 1 -gas 25200 | nonet ./localvault inspect`
  **Expect:** the review, with `Gas limit: 25200` and
  `Your limits: gas ≤ 100000, max fee per gas ≤ 50 gwei`. Below 21000 and
  above your limit are refused. The review is still shown, with a `REFUSED:` line:
  `./lvtool request -from $FROM -to $TO -value 1 -gas 20000 | nonet ./localvault inspect; echo "exit=$?"`
  **Expect:** `gas limit 20000 is below the 21000`.
  `./lvtool request -from $FROM -to $TO -value 1 -gas 200000 | nonet ./localvault inspect; echo "exit=$?"`
  **Expect:** `gas limit 200000 is above your maxGas limit of 100000`.
- [ ] **8.3 Fee limits.**
  `./lvtool request -from $FROM -to $TO -value 1 -max-fee 1 -tip 2 | nonet ./localvault inspect; echo "exit=$?"`
  **Expect:** `maxPriorityFeePerGas exceeds maxFeePerGas`. Then:
  `./lvtool request -from $FROM -to $TO -value 1 -max-fee 2000 | nonet ./localvault inspect; echo "exit=$?"`
  **Expect:** `maxFeePerGas 2000 gwei is above your maxFeePerGasGwei limit of 50`.
- [ ] **8.3a Your own limits.** The config file lives inside the keystore
  folder, here `~/lv-acceptance/keystore/config.json`:
  `echo '{"maxGas": 200000, "maxFeePerGasGwei": 40}' > keystore/config.json && chmod 600 keystore/config.json`
  Repeat the 200000-gas command from 8.2.
  **Expect:** the review, with
  `Your limits: gas ≤ 200000, max fee per gas ≤ 40 gwei` and no `REFUSED:` line.
  Repeat the default request with `-max-fee 45`.
  **Expect:** `maxFeePerGas 45 gwei is above your maxFeePerGasGwei limit of 40`.
  Then `chmod 664 keystore/config.json` and run any `inspect`.
  **Expect:** `config.json is writable by other users` and `exit=1`. Finish
  with `rm keystore/config.json` to return to the defaults.
- [ ] **8.4 Unknown version.**
  `sed 's/"v":1/"v":2/' req.json | nonet ./localvault inspect; echo "exit=$?"`
  **Expect:** `unsupported envelope version`.
- [ ] **8.5 Unknown field.**
  `sed 's/"id"/"note":"hi","id"/' req.json | nonet ./localvault inspect; echo "exit=$?"`
  **Expect:** `unknown field "note"`.
- [ ] **8.6 Duplicate key.**
  `sed 's/"method"/"method":"signTransaction","method"/' req.json | nonet ./localvault inspect; echo "exit=$?"`
  **Expect:** `duplicate key "method"`.
- [ ] **8.7 Oversized input.**
  `head -c 40000 /dev/zero | tr '\0' x | nonet ./localvault inspect; echo "exit=$?"`
  **Expect:** `envelope exceeds 32768 bytes`.
- [ ] **8.8 Tampered transaction bytes.** Change the last byte of the tx:
  `sed 's/80c0"/80c1"/' req.json | nonet ./localvault inspect; echo "exit=$?"`
  **Expect:** `invalid request: cannot decode …` (or `not canonical`).
- [ ] **8.9 Account not in this vault.**
  `./lvtool request -from 0x2222222222222222222222222222222222222222 -to $TO -value 1 > other.json`
  Run `nonet ./localvault inspect other.json; echo "exit=$?"`. Expect the
  transfer review, `Inspection only. Nothing was signed.` and `exit=0`.
  Inspection reads the request without unlocking the encrypted account list.
  Run `nonet ./localvault sign other.json; echo "exit=$?"`. Review the request,
  enter its approval code and unlock the vault. Expect `account not found in
  vault`, `exit=3` and no signed response.
  In an unlocked `tui` session, choose `sign` and paste the same request.
  Expect `account not found in vault` before approval and a return to the menu.
- [ ] **8.10 A tampered response is caught by verification.**
  `sed 's/"id":"[^"]*"/"id":"forged"/' resp.json > bad.json && ./lvtool verify req.json bad.json; echo "exit=$?"`
  **Expect:** `REJECT: response id "forged" does not match …`, `exit=1`.

## 9. Terminal safeguards

- [ ] **9.1 Clipboard round trip.** Type or paste this whole command before pressing Enter: `pbcopy < req.json && pbpaste | nonet ./localvault sign -o clip-signed.json && pbcopy < clip-signed.json && pbpaste > clip.json && ./lvtool verify req.json clip.json`. Type the code and your password at the terminal prompts.
  **Expect:** `OK: …`.

- [ ] **9.2 Interactive paste longer than 1024 bytes.** Build a valid
  1.7 KB envelope by padding it with JSON whitespace and copy it:
  `python3 -c "import sys;s=open('req.json').read().strip();print(s.replace(',\"method\"',','+' '*1500+'\"method\"'),end='')" | pbcopy`
  Run `nonet ./localvault sign -o long.json`. At
  `Paste the request envelope and press Enter:`, press ⌘V, then Enter.
  **Expect:** the review appears about half a second after Enter (not a
  parse error). Press Enter at the code prompt to reject.

These attack tests build a hostile clipboard with a command, so nothing
sensitive is ever typed at the shell.

- [ ] **9.3 A paste carrying an answer is refused.** Put the envelope plus
  a `yes` line on the clipboard:
  `printf '%s\nyes\n' "$(cat req.json)" | pbcopy`
  Run `nonet ./localvault sign > typeahead.out; echo "exit=$?"` and press
  ⌘V once.
  **Expect:** no review and no code prompt, then
  `unexpected input after the envelope; paste only the envelope`,
  `exit=3`, and `wc -c typeahead.out` showing `0`.

- [ ] **9.4 A large paste cannot slip in an answer.** This is the chunked
  version of 9.3: about 200 KB of line-erase characters, then `yes`.
  `python3 -c "import sys;sys.stdout.write(open('req.json').read().strip()+'\n'+'\x15'*200000+'yes\n')" | pbcopy`
  Repeat the command from 9.3 and paste once.
  **Expect:** the same rejection, with no code or password prompt. The
  paste may take a few seconds to finish.

- [ ] **9.5 Pasted text never reaches the shell.** Put the envelope plus a
  shell command on the clipboard:
  `rm -f /tmp/lv-leaked; printf '%s\ntouch /tmp/lv-leaked\n' "$(cat req.json)" | pbcopy`
  Run `nonet ./localvault inspect` and paste once.
  **Expect:** the `unexpected input` rejection and a clean shell prompt
  (nothing pre-typed on it). Then `ls /tmp/lv-leaked` **must** fail with
  `No such file or directory`. Press ↑ once: the previous history entry
  must be your `nonet ./localvault inspect` command, not `touch …`.

- [ ] **9.5a A refused paste is discarded too.** Same as 9.5, but the
  envelope contains "smart quotes", so it is refused on the first line:
  `rm -f /tmp/lv-leaked; printf '%s\ntouch /tmp/lv-leaked\n' "$(sed 's/"v"/“v”/' req.json)" | pbcopy`
  Run `nonet ./localvault inspect; echo "exit=$?"` and paste once.
  **Expect:** `input contains control or non-ASCII characters`, `exit=3`,
  a clean shell prompt, and `ls /tmp/lv-leaked` failing as in 9.5.

- [ ] **9.6 Ctrl-C at the password prompt restores the terminal.** Run
  `nonet ./localvault sign req.json`, type the code, then press Ctrl-C at
  the password prompt.
  **Expect:** `Interrupted. No signed response was written to the output.` and the shell prompt
  returns. Type a few characters: they **must be visible** (echo restored).
  If they aren't, run `stty sane` and record a failure.

- [ ] **9.7 Ctrl-C during paste.** Run `nonet ./localvault sign; echo "exit=$?"`
  and press Ctrl-C at the paste prompt.
  **Expect:** `Interrupted. No signed response was written to the output.`, `exit=130`, and
  your typing is visible afterwards. Ctrl-D at the code or password prompt
  behaves the same way.

## 10. Optional: broadcast on Sepolia

This is not required for M0 (broadcasting is WalletChan's job from M1),
but it proves the signed bytes are valid on chain. Fund `$FROM` with a
little Sepolia ETH from a faucet. Look up its current nonce in a Sepolia
explorer (0 for a fresh address). Then build a request with that nonce and
fees above the current base fee.

RPC URLs from Infura, Alchemy and similar services contain an API key, so
don't type the URL at the shell. Copy it from the provider's page, then run
`pbpaste > rpc.url && chmod 600 rpc.url`. History records only
`$(cat rpc.url)`, never the key.

```sh
./lvtool request -from $FROM -to <an address of yours> -value 0.001 -nonce 0 -max-fee 20 -tip 1 > live.json
nonet ./localvault sign -o live-resp.json live.json   # code + password
./lvtool verify live.json live-resp.json
RAW=$(python3 -c "import json;print(json.load(open('live-resp.json'))['result']['signedTx'])")
curl -s -X POST -H 'content-type: application/json' \
  --data "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"eth_sendRawTransaction\",\"params\":[\"$RAW\"]}" \
  "$(cat rpc.url)"
```

- [ ] **10.1** **Expect:** the RPC returns the same hash as `live-resp.json`,
  and the explorer shows the transfer from `$FROM`. The broadcast runs
  outside `nonet`; the vault itself never touches the network.

## 11. Shell history check

- [ ] **11.1** `fc -l 1 | grep -c aa36a7`
  **Expect:** `0`. `aa36a7` is Sepolia's chain ID as it appears inside every
  request's `tx` hex, so `0` means no envelope ever reached your shell
  history. You also never typed your password or an approval code at the
  shell prompt; the vault reads them only through its own prompts.

## 12. Clean up

```sh
cd ~ && rm -rf ~/lv-acceptance /tmp/lv-viem /tmp/lv-leaked
unset LOCALVAULT_KEYSTORE
```

Only do this after recording results. The throwaway keys are gone once
`keystore/` and `backup/` are deleted.

## Results

Use a fresh copy of this table for each run.

| Section | Pass / Fail | Notes |
| --- | --- | --- |
| 0 Setup and tests | | |
| 1 Create vault and key | | |
| 2 Vault-copy import and key export | | |
| 3–4 Request and inspect | | |
| 5 Reject | | |
| 6 Approve and verify | | |
| 7 Independent decode | | |
| 8 Policy rejections and limits | | |
| 9 Terminal safeguards and paste attacks | | |
| 10 Broadcast (optional) | | |
| 11 Shell history | | |

Tested by: ______  Date: ______  Commit / build: ______

**M0 accepted** when sections 0–9 and 11 all pass. In particular, 5.1 and 5.3
leave empty output, 6.3 and 7.1 verify the signature, and 0.1 shows the
network blocked.
