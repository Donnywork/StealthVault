# LocalVault envelope, version 1

The envelope is the only contract between WalletChan (the `localVault`
account) and the LocalVault vault. The same JSON is moved by copy-paste
(M0–M2) and later carried unchanged as the Native Messaging message body
(M3). Reference implementation: [`internal/envelope`](../internal/envelope)
(syntax) and [`internal/signer`](../internal/signer) (transaction semantics
and response verification).

Status: **v1, implemented in M0**. Only `signTransaction` is implemented;
`ping` and `getAccounts` are reserved for M3 and currently rejected as
unknown methods.

## Encoding

- UTF-8 JSON object, compact, on a single line, so it copies cleanly.
  Leading/trailing whitespace (such as the newline a paste adds) is ignored.
- At most **32 768 bytes** (`MaxSize`). Readers cap input *before* parsing.
- Byte strings are `0x`-prefixed hex with an even number of digits.
  Producers emit lowercase; readers accept either case. `0X` is rejected.
- Integers are JSON numbers without sign, fraction or exponent.
- Strict decoding. A reader **rejects** an envelope with any of:
  - a `v` other than the number `1` (checked first, so future versions get a
    clear error);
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
| `id` | string | 1–64 characters of `[A-Za-z0-9_-]`. A fresh random value per request (WalletChan: 16 random bytes as hex, or a UUID). The response echoes it. The restricted charset also keeps terminal control characters out of the vault's display. |

## `signTransaction` request

```json
{"v":1,"id":"b131c05447ebbd5ae51f1f33b90f4281","method":"signTransaction","params":{"chainId":11155111,"from":"0xeD8d1d9b6995297bCEB0D42Ac782d4bF15E4103c","tx":"0x02f283aa36a7808459682f008506fc23ac00825208941111111111111111111111111111111111111111872386f26fc1000080c0"}}
```

| Member | Type | Rule |
| --- | --- | --- |
| `params.chainId` | number | Expected chain. Must equal the chain ID inside `tx` and be in the vault's allowed list (Sepolia `11155111` only in M0). |
| `params.from` | string | Expected sender: `0x` + 40 hex digits. All-lowercase, all-uppercase or a valid EIP-55 checksum; mixed case with a bad checksum is rejected. Must be an account in the vault's keystore. |
| `params.tx` | hex | The **unsigned** EIP-2718 typed transaction, exactly the bytes whose Keccak-256 hash is signed: `0x02 ‖ rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas, gasLimit, to, value, data, accessList])`. At most 8 KiB. |

`chainId` and `from` are expectations to cross-check, never trusted input.
The vault derives everything it displays from the `tx` bytes.

### Vault acceptance policy (M0)

The vault decodes `tx` strictly (canonical RLP, no trailing bytes, exactly
nine fields) and checks that the signing hash of the decoded fields equals
`keccak256(tx)`, so what it displays is exactly what it signs. It then
signs only if all of these hold, and otherwise fails closed:

- type `0x02` (EIP-1559). Legacy, `0x01`, `0x03` (blob) and `0x04` (7702) are
  rejected;
- chain ID allowed and equal to `params.chainId`;
- `to` present (no contract creation), `data` empty, `accessList` empty;
- `21000 ≤ gasLimit ≤ maxGas` and `0 < maxFeePerGas ≤ maxFeePerGasGwei`.
  These are the user's limits from `config.json` in the keystore folder (defaults
  100 000 gas and 1000 gwei; see README "Gas and fee limits"). Nothing in
  the envelope can change them;
- `maxPriorityFeePerGas ≤ maxFeePerGas`;
- `nonce < 2^64 − 1` (EIP-2681), all integers ≤ 256 bits.

WalletChan keeps choosing the gas limit and fees as usual: its estimate
plus 20 % buffer (25 200 gas for a plain transfer) and its Slow / Normal /
Fast / Custom fee tiers. The vault displays the resulting values and only
refuses requests above the user's limits. With the defaults, WalletChan's
200 000-gas fallback (used when estimation fails) is refused.

A zero value, the zero address or a self-transfer are allowed but shown as
warnings. ERC-20 transfers will be added once the vault can decode them
clearly.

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

Exactly one of `result` and `error` is present. Codes: `rejected`,
`invalidRequest`, `unsupported`, `unknownAccount`, `internal`. In the manual
copy-paste flow, a rejection simply produces no output; error responses are
used over Native Messaging (M3).

## Verifying a response (WalletChan side)

WalletChan must accept a response only if **all** of the following hold
(reference: `signer.VerifyResponse`, CLI: `lvtool verify`):

1. It parses strictly as above and `id` equals the request's `id`.
2. `signedTx` decodes as a canonical type-`0x02` transaction (re-encoding
   gives the same bytes).
3. The unsigned part of `signedTx` is **byte-identical** to the requested
   `tx`.
4. The sender recovered from the signature (low-S enforced) equals `from`.
5. `hash` equals `keccak256(signedTx)`.

Then, before broadcasting, WalletChan re-checks the current chain and the
account's nonce.

Implementation note for M1: viem's `parseTransaction` returns
`nonce: undefined` for nonce 0, so treat a missing nonce as `0` in the nonce
check. Comparing `serializeTransaction` of the parsed fields without
`r`/`s`/`v`/`yParity` against the request `tx` works for check 3 (verified
with viem 2.21).
