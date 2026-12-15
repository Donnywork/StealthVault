# StealthVault envelope, version 1

The envelope connects StealthVault Wallet (account type `localVault`)
to the desktop vault. The wallet sends JSON through the clipboard or native messaging.
Reference implementation: [`internal/envelope`](../internal/envelope)
(syntax) and [`internal/signer`](../internal/signer) (transaction semantics
and response verification).

The Go CLI and StealthVault Wallet use v1 for copy-paste `signTransaction`. The unlocked TUI also accepts `stealthScan` in its Stealth menu. `ping`, `getAccounts` and
error responses over native messaging are specified in
[Native messaging (M3)](#native-messaging-m3). The Go native host forwards these methods to the listening desktop or TUI.
Test vectors are in
[`fixtures/envelope/`](../../fixtures/envelope). The envelope version is independent of the
[native vault format](../README.md#key-storage).

## Encoding

- UTF-8 JSON object, compact, on a single line, so it copies cleanly.
  Leading/trailing whitespace (such as the newline a paste adds) is ignored.
- At most **32 768 bytes** (`MaxSize`). See the reader-specific size checks below.
- Byte strings are `0x`-prefixed hex with an even number of digits.
  Producers emit lowercase; readers accept either case. `0X` is rejected.
- Integers are JSON numbers without sign, fraction or exponent.
- The Go reference decoder rejects envelopes with any of the following properties.
  - a `v` other than the number `1`
  - an unknown `method`;
  - an unknown key at any level. Keys are case-sensitive (`"ID"` is unknown,
    not an alias of `"id"`);
  - a duplicate key at any level;
  - a missing required member, or `null` in place of a value;
  - trailing data after the object, or invalid UTF-8.

## Common members

| Member | Type | Rule |
| --- | --- | --- |
| `v` | number | Must be `1`. |
| `id` | string | 1–64 characters of `[A-Za-z0-9_-]`. StealthVault Wallet uses a 32-character hex request ID. Injected dapp message IDs also bind the wallet session and pending site request. The response echoes the ID. |

## `signTransaction` request

```json
{"v":1,"id":"b131c05447ebbd5ae51f1f33b90f4281","method":"signTransaction","params":{"chainId":11155111,"from":"0xeD8d1d9b6995297bCEB0D42Ac782d4bF15E4103c","tx":"0x02f283aa36a7808459682f008506fc23ac00825208941111111111111111111111111111111111111111872386f26fc1000080c0"}}
```

| Member | Type | Rule |
| --- | --- | --- |
| `params.chainId` | number | Expected chain. Must equal the chain ID inside `tx`. The only supported chain is Sepolia (`11155111`). |
| `params.from` | string | Expected sender, `0x` + 40 hex digits. Accepts all-lowercase, all-uppercase or a valid EIP-55 checksum. `inspect` can review an unknown address. `sign` checks the sender against the account key or the derived stealth key. |
| `params.tx` | hex | The **unsigned** EIP-2718 typed transaction, exactly the bytes whose Keccak-256 hash is signed: `0x02 ‖ rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas, gasLimit, to, value, data, accessList])`. At most 8 KiB. |
| `params.stealth` | optional object | For a transaction signed by a stealth address, both members are required. `account` is the owning vault account. `ephemeralPubKey` is the 33-byte compressed secp256k1 point from the announcement, in 0x-prefixed hex. |
| `params.recipientPublicKey` | Required for an ETH payment carrying transaction data. The vault derives the funded address from this compressed secp256k1 public key and displays the exact bytes on both approvals. |
| `params.payment` | Optional array of unsigned EIP-1559 transactions in 0x-prefixed hex. An ETH payment contains the transfer and notice. A token payment contains ETH for gas, the ERC-20 transfer and the notice. The vault signs only the array member that exactly matches `params.tx`. |

`chainId` and `from` are expectations to cross-check, never trusted input.
The vault decodes the recipient, amount, chain, nonce and fees from `tx`.
An unsigned transaction carries no sender. The review shows `params.from`,
and the vault verifies the recovered signer before returning the response.

### Vault acceptance policy

The vault decodes `tx` strictly (canonical RLP, no trailing bytes, exactly
nine fields) and checks that the signing hash of the decoded fields equals
`keccak256(tx)`, so what it displays is exactly what it signs. It then
signs only if all of these hold, and otherwise fails closed:

- type `0x02` (EIP-1559). Legacy, `0x01`, `0x03` (blob) and `0x04` (7702) are
  rejected;
- chain ID allowed and equal to `params.chainId`;
- `to` present, `accessList` empty, and `data` empty for ordinary ETH transfers. The SA1 operations below have their own calldata checks.
- `21000 ≤ gasLimit ≤ maxGas`. The fee cap must be positive and at most
  `maxFeePerGasGwei × 10⁹` wei per gas.
  These are the user's limits from the selected encrypted vault file (creation defaults
  300 000 gas and 50 gwei for new vaults; see README "Gas and fee limits"). Nothing in
  the envelope can change them;
- `maxPriorityFeePerGas ≤ maxFeePerGas`;
- `nonce < 2^64 − 1` (EIP-2681), all integers ≤ 256 bits.

StealthVault Wallet supplies the reviewed gas limit and fees. For example, a 21 000
estimate with a 20 % buffer gives 25 200 gas. With the defaults, StealthVault Wallet's
200 000-gas fallback (used when estimation fails) is refused.

A zero value, the zero address or a self-transfer are allowed but shown as
warnings for ordinary ETH transfers.

### Sepolia stealth operations

For an outbound payment, the vault decodes every step, checks each transaction against the user's limits, and verifies increasing nonces. The announcement must call the pinned Sepolia announcer with scheme 1, zero ETH value, a compressed public key, and canonical metadata matching the funded address, asset and amount. The terminal displays the one-time destination, the current step, and maximum fees across the plan. StealthVault Wallet derives the destination from the recipient's meta-address. The vault verifies agreement between the transfer and the announcement. Each `signTransaction` step requires its own approval. See [native desktop private payment](#native-desktop-private-payment) for a combined review.

The unlocked vault independently derives the signing address from the owner and ephemeral key. Registration and transfers use the measured operation limits in `internal/signer/gas_policy.go`. Every transaction also has to pass the configured gas and fee limits.

- **Registration.** An account can call the Sepolia ERC-6538 registry at
  `0x6538E6bf4B0eBd30A8Ea093027Ac2422ce5d6538` with zero ETH. The vault
  derives the 66-byte meta-address from this account's profile, encodes
  `registerKeys(1, metaAddress)` and compares the entire calldata including
  offsets and padding. The review displays the public meta-address.
- **Send.** When `params.stealth` is present the vault derives the key
  from the indicated account's profile and ephemeral point, and checks its
  address against `from`. It accepts a plain ETH transfer or a zero-value
  `transfer(address,uint256)` with exactly 68 bytes and canonical ABI padding.
  For Sepolia USDC at `0x1c7D4B196Cb0C7B01d743Fbc6116a902379C7238` it
  displays the recipient and the amount in six decimals. For another contract
  it displays UNKNOWN TOKEN, the raw contract address and raw units and names
  the unknown contract in the approval prompt. The review warns about a transfer
  to any account in this vault. [Circle testnet contracts](https://developers.circle.com/stablecoins/usdc-contract-addresses.md)

- **Swap or token approval.** The Sepolia Uniswap V2 Router02 at `0xeE567Fe1712Faf6149d80dA1E6934E354124CfE3` accepts exact-input ETH/USDC or USDC/ETH swaps. The vault checks the canonical two-token ABI, ETH value, positive minimum output, expiry and beneficiary. The output goes to the signing address. A separate USDC approval names this router and an exact amount. The review displays the decoded terms and maximum network fee. [Uniswap V2 deployments](https://developers.uniswap.org/docs/protocols/v2/deployments)

### `personal_sign` request and response

The unlocked terminal's `sign` action and the `svault sign` command accept a v1 envelope with method `personal_sign`. Its params contain `chainId` 11155111, the signing address in `from`, the same `stealth` object as a transaction and `message` containing 1–4,096 UTF-8 bytes encoded as 0x-prefixed hex. StealthVault verifies ownership, shows the message with terminal controls escaped, and requires interactive confirmation. The signature uses the EIP-191 personal-message prefix and byte length. Its cryptographic scope is independent of chain ID.

The reply carries the original `v` and `id` and `result.signature` with 65 bytes and recovery ID 27 or 28. StealthVault Wallet recovers the expected signing address from the exact message bytes before returning the signature. Transaction history remains reserved for transactions. The unlocked terminal offers `copy`, `show` and `save` for the last message response.

### `stealthScan` request and response

In the unlocked TUI choose **stealth**, then **scan**. Paste one envelope.
Current wallets set `params.account` to the selected 20-byte receiving account.
The vault checks only that profile using the view tag and derived address.
A missing profile fails the request. Native GUI approval also requires the
account to be shared when the user approves the scan. The extension accepts only that owner in the
reply. Update the desktop and extension together. Older desktops reject the
new field. Legacy requests without an account check all profiles, with native
GUI responses restricted to shared accounts. The vault returns only public
account and stealth address pairs.
A vault with no stealth profiles refuses a non-empty batch and produces no
response; an empty batch still returns `{"matches":[]}`.
A scan leaves Transaction history and vault storage untouched.

```json
{"v":1,"id":"owner","method":"stealthScan","params":{"chainId":11155111,"account":"0x1111111111111111111111111111111111111111","announcements":[{"stealthAddress":"0x2222222222222222222222222222222222222222","ephemeralPubKey":"0x0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798","viewTag":2}]}}
```

`announcements` contains 0–150 entries and the envelope as a whole fits the
32,768-byte limit. The compressed point must be a valid 33-byte secp256k1
point, the address a 20-byte hex address, and the view tag a JSON integer
from 0 to 255. Empty results use an empty array.

```json
{"v":1,"id":"owner","result":{"matches":[]}}
```

Each match has exactly two string fields, `account` and `stealthAddress`.
Require a matching request ID, the selected account and a stealth address in
the requested batch before advancing that account’s scan checkpoint.

## Signing success response

```json
{"v":1,"id":"b131c05447ebbd5ae51f1f33b90f4281","result":{"signedTx":"0x02f875…","hash":"0x28c2dfba…"}}
```

| Member | Type | Rule |
| --- | --- | --- |
| `result.signedTx` | hex | The signed EIP-2718 transaction, ready for `eth_sendRawTransaction`. |
| `result.hash` | hex (32 bytes) | `keccak256(signedTx)`, the transaction hash. |

## Error response

```json
{"v":1,"id":"7f3c9a01","error":{"code":"rejected","message":"User rejected the request"}}
```

Exactly one of `result` and `error` is present. `code` and `message` are
strings. The CLI emits no response when the user rejects a request.
StealthVault Wallet treats an error response as a failed request. Over native
messaging the vault returns errors with the codes in
[Error codes](#error-codes).

## Native messaging (M3)

Chrome starts `svault native-host`, a keyless relay that forwards each
message to the running app over a local socket (DESIGN §17.2). The envelopes
are the same v1 JSON as copy-paste.

- **Framing.** Chrome prefixes each message with its length as a 4-byte
  unsigned integer in native byte order. The body is one envelope; the
  32 768-byte limit applies in both directions.
- **Matching.** Every request gets exactly one response with the same `id`.
  Responses may arrive in any order. The extension keeps `id`s unique among
  its outstanding requests.
- **Unreadable request.** If the `id` cannot be read, the receiver sends
  nothing and closes the connection; the extension fails every outstanding
  request.
- **Availability.** `ping` and `getAccounts` are answered only while the app
  is unlocked and listening. An open desktop with an explicit Off preference answers `browser_off` immediately. A closed app answers `unavailable`. The relay never starts the app.

### `ping`

```json
{"v":1,"id":"0d3a4f6c2b1e49a8b7c6d5e4f3a2b1c0","method":"ping"}
```

```json
{"v":1,"id":"0d3a4f6c2b1e49a8b7c6d5e4f3a2b1c0","result":{"ready":true}}
```

No `params`. Success means the app is unlocked and listening; otherwise the
relay can return `browser_off` for an explicit Off or `unavailable` when there is no listener.

### `walletAccounts`

After a successful check-in, Chrome sends the saved ordinary addresses in `params.accounts`. The desktop intersects those addresses with its account-sharing grants. The optional `result.shared` lists that intersection. Optional `result.profiles` maps its EIP-55 addresses to public `st:eth:0x…` receiving profiles (two compressed public keys). When at least one address is shared, updated desktops also send `result.holdings: true` to advertise support for detailed balance reports. An empty report clears enrollment and balances. An empty result is compatible with earlier desktops. This exchange requires no approval and creates no grants.

### `pairViewingKey`

Desktop native messaging only. The request has `v: 1`, an ID, and exactly two fields in `params`:

| Field | Encoding |
| --- | --- |
| `account` | Enrolled, shared ordinary Ethereum address with a local private receiving profile |
| `recipient` | Standard base64 of canonical DER SubjectPublicKeyInfo for a fresh RSA-2048 public key with exponent 65537 |

The desktop computes the pairing code from the first six bytes of SHA-256 of the DER, displayed as three groups of four uppercase hex digits. The user compares this with the code in their extension before approving. On approval, the desktop rechecks enrollment and returns `result.metaAddress` (canonical lowercase `st:eth:0x…`) and `result.ciphertext` (standard base64). RSA-OAEP with SHA-256 and MGF1-SHA-256 encrypts exactly the 32-byte viewing scalar. The UTF-8 OAEP label is `stealthvault/viewing/v1/<id>/<lowercase 0x account>/<canonical metaAddress>`. The recipient verifies the derived public viewing key against the finalized registered profile before storing it. The relay handles public fields and ciphertext. Rejection, cancellation and unsupported terminal sessions release no key.

### `walletBalances`

Chrome may report one enrolled, shared account at a time. The desktop accepts only Sepolia chain ID 11155111, a 20-byte account address and two unsigned decimal strings in canonical uint256 format (zero is `"0"`). `ethWei` uses 18 decimals and `usdcUnits` uses 6 decimals for Sepolia USDC at `0x1c7D4B196Cb0C7B01d743Fbc6116a902379C7238`. When the desktop advertises holdings support, the wallet may include `params.holdings`. Its required `tokens` array lists additional Sepolia ERC-20 contracts (`asset`) with optional `symbol`, `decimals` and `ready` base units. Optional `portfolioAt` is the portfolio snapshot time in Unix milliseconds. Optional `privateAddresses` contains unique matched addresses, their announcement block and scanned balances (`asset` is `eth` or a contract, `units` is a decimal uint256 string). An absent array means there is no private report. `scanBlock` identifies the last completed scan checkpoint when available. The desktop accepts private rows only for an account with a local receiving profile. When the desktop advertises `balanceTimes: true` in `walletAccounts`, each private address may also include `balanceAt`, the time of its last successful balance read in Unix milliseconds. Omit it for older desktops and unknown times. All values are display-only.

The existing 32 KiB envelope limit applies. `partial: true` identifies a report that could fit only part of the wallet’s holdings. A desktop without the capability receives the original ETH/USDC report. Success returns an empty result. A revoked or unenrolled address is refused. Older hosts and terminal sessions may reject these optional reports.

```json
{"v":1,"id":"balance-1","method":"walletBalances","params":{"chainId":11155111,"account":"0x1111111111111111111111111111111111111111","ethWei":"1234567890123456789","usdcUnits":"1000000"}}
```

The desktop timestamps receipt locally. These figures are for display and never enter transaction preparation or signing. Missing reports retain their original timestamp while the session is open. Off, lock, unenrollment or revoked sharing clears the corresponding in-memory amounts.

### `getAccounts`

```json
{"v":1,"id":"5c8e2a7f9b0d4e6a8c1f3b5d7e9a2c4f","method":"getAccounts"}
```

```json
{"v":1,"id":"5c8e2a7f9b0d4e6a8c1f3b5d7e9a2c4f","result":{"accounts":["0xeD8d1d9b6995297bCEB0D42Ac782d4bF15E4103c","0x7f7d3Bae345AE700dCdA65D1b1f98F43835a17c4"]}}
```

No `params`. The desktop remembers the selected addresses for this vault, computer and wallet extension. Only selected addresses are returned. A terminal session asks once per unlock before
revealing addresses; a refusal is `rejected`. `accounts` lists the vault's
ordinary accounts in vault order as EIP-55 addresses, and may be empty.
Stealth addresses are never listed.

### Error codes

| `code` | Sent by | Meaning |
| --- | --- | --- |
| `unavailable` | relay | No listener is available and no running desktop has reported an explicit Off |
| `locked` | app | Vault is locked |
| `browser_off` | relay | The running desktop has explicitly turned off the browser wallet |
| `rejected` | app | User rejected the request |
| `refused` | app | Policy or limits refuse the request, or a swap quote expired |
| `invalid` | app | Request is malformed or uses an unsupported method |
| `busy` | app | Too many pending requests |
| `internal` | app | Anything else, such as history that cannot be saved |

`code` is one of the values above; readers treat an unknown code as a failed
request. `message` is plain English text of at most 500 characters for the
user. It may echo request values, so the extension renders it as text, never
as HTML.

## Verifying a response (StealthVault Wallet side)

StealthVault Wallet must accept a response only if **all** of the following hold
(reference: `signer.VerifyResponse`, CLI: `lvtool verify`):

1. The pasted response has the v1 success shape and its `id` equals the stored request's `id`.
2. `signedTx` decodes as a canonical type-`0x02` transaction (re-encoding
   gives the same bytes).
3. The unsigned part of `signedTx` is **byte-identical** to the requested
   `tx`.
4. The sender recovered from the signature (low-S enforced) equals `from`.
5. `hash` equals `keccak256(signedTx)`.

Before broadcasting, StealthVault Wallet re-checks the RPC chain ID, the account's
pending nonce, local nonce reservations and authorization for the pending
request. The response must belong to a request prepared in the same master
session. `walletchan/apps/extension/tests/localVault/transactionExecution.test.ts`
covers clearing history during a broadcast.

The two JSON readers differ. Go caps raw input and rejects duplicate keys
and non-integer number spellings. StealthVault Wallet receives text from the paste
field, trims it, caps its UTF-8 size at 32 KiB and uses `JSON.parse`. It
checks the resulting fields and values. It cannot detect duplicate keys or
distinguish `1.0` from `1` after parsing. Every successful response still
has to pass the transaction and signature checks above.

### Native desktop private payment

`signPrivatePayment` takes the same fields as a `signTransaction` carrying `params.payment`. Its `tx` must equal the first entry. The payment must contain two consecutive Sepolia transactions for plain ETH, or three for pinned USDC. The desktop requires a complete matching ERC-5564 announcement and checks each step under the unlocked vault’s policy. Only the native desktop review accepts this method.

A successful response has `result.transactions` in the same order. Each element contains `signedTx` and `hash` as in an individual response. The wallet must verify the sender and all unsigned bytes before the first broadcast. Every signature is saved in the encrypted vault in the same commit. A rejection or save failure yields no signatures in the response. Existing CLI, TUI and individual signing envelopes remain supported.
