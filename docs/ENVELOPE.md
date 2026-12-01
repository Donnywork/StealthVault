# LocalVault envelope, version 1

The envelope is the only contract between WalletChan (the `localVault`
account) and the LocalVault vault. The same JSON is moved by copy-paste
(M0–M2) and later carried unchanged as the Native Messaging message body
(M3). Reference implementation: [`internal/envelope`](../internal/envelope)
(syntax) and [`internal/signer`](../internal/signer) (transaction semantics
and response verification).

The Go CLI and WalletChan's `add-localvault` branch use v1 for copy-paste
`signTransaction`. The Go parser rejects `ping` and `getAccounts`, which
are reserved for M3. The envelope version is independent of the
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
| `id` | string | 1–64 characters of `[A-Za-z0-9_-]`. WalletChan generates 16 random bytes and encodes them as lowercase hex for each request. The response echoes the ID. |

## `signTransaction` request

```json
{"v":1,"id":"b131c05447ebbd5ae51f1f33b90f4281","method":"signTransaction","params":{"chainId":11155111,"from":"0xeD8d1d9b6995297bCEB0D42Ac782d4bF15E4103c","tx":"0x02f283aa36a7808459682f008506fc23ac00825208941111111111111111111111111111111111111111872386f26fc1000080c0"}}
```

| Member | Type | Rule |
| --- | --- | --- |
| `params.chainId` | number | Expected chain. Must equal the chain ID inside `tx`. The only supported chain is Sepolia (`11155111`). |
| `params.from` | string | Expected sender, `0x` + 40 hex digits. Accepts all-lowercase, all-uppercase or a valid EIP-55 checksum. `inspect` can review an unknown address. `sign` requires a matching account in the vault. |
| `params.tx` | hex | The **unsigned** EIP-2718 typed transaction, exactly the bytes whose Keccak-256 hash is signed: `0x02 ‖ rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas, gasLimit, to, value, data, accessList])`. At most 8 KiB. |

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
- `to` present (no contract creation), `data` empty, `accessList` empty;
- `21000 ≤ gasLimit ≤ maxGas`. The fee cap must be positive and at most
  `maxFeePerGasGwei × 10⁹` wei per gas.
  These are the user's limits from `config.json` in the keystore folder (defaults
  100 000 gas and 50 gwei; see README "Gas and fee limits"). Nothing in
  the envelope can change them;
- `maxPriorityFeePerGas ≤ maxFeePerGas`;
- `nonce < 2^64 − 1` (EIP-2681), all integers ≤ 256 bits.

WalletChan supplies the reviewed gas limit and fees. For example, a 21 000
estimate with a 20 % buffer gives 25 200 gas. With the defaults, WalletChan's
200 000-gas fallback (used when estimation fails) is refused.

A zero value, the zero address or a self-transfer are allowed but shown as
warnings. ERC-20 transfers carry calldata and are refused.

## Success response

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
WalletChan treats an error response as a failed request. Returning errors
over Native Messaging is planned for M3.

## Verifying a response (WalletChan side)

WalletChan must accept a response only if **all** of the following hold
(reference: `signer.VerifyResponse`, CLI: `lvtool verify`):

1. The pasted response has the v1 success shape and its `id` equals the stored request's `id`.
2. `signedTx` decodes as a canonical type-`0x02` transaction (re-encoding
   gives the same bytes).
3. The unsigned part of `signedTx` is **byte-identical** to the requested
   `tx`.
4. The sender recovered from the signature (low-S enforced) equals `from`.
5. `hash` equals `keccak256(signedTx)`.

Before broadcasting, WalletChan re-checks the RPC chain ID, the account's
pending nonce, local nonce reservations and authorization for the pending
request. The response must belong to a request prepared in the same master
session. See the [M2 history-clearing regression](ACCEPTANCE_M2.md#1-build-the-versions-you-will-test).

The two JSON readers differ. Go caps raw input and rejects duplicate keys
and non-integer number spellings. WalletChan receives text from the paste
field, trims it, caps its UTF-8 size at 32 KiB and uses `JSON.parse`. It
checks the resulting fields and values. It cannot detect duplicate keys or
distinguish `1.0` from `1` after parsing. Every successful response still
has to pass the transaction and signature checks above.
