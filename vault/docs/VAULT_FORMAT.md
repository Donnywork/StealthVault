# Portable vault format, version 1

All integers in the binary format are unsigned and big-endian. The file consists of a 134-byte header followed by one ciphertext. Its total length is at most 134,217,728 bytes inclusive.

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | ASCII `LVVAULT` followed by a zero byte |
| 8 | 2 | Version, currently 1 |
| 10 | 4 | scrypt N |
| 14 | 4 | scrypt r |
| 18 | 4 | scrypt p |
| 22 | 32 | Random salt |
| 54 | 12 | Random wrap nonce |
| 66 | 48 | Wrapped 32-byte master key with 16-byte GCM tag |
| 114 | 8 | Payload ciphertext length including its 16-byte GCM tag |
| 122 | 12 | Random snapshot nonce |

Creation uses scrypt with N = 262144, r = 8 and p = 1. Readers accept power-of-two N from 2 through 262144 with these same r and p. Check the file size and require the ciphertext length to equal the file size minus 134 before allocating or deriving keys.

The 32-byte scrypt result wraps a fresh random 32-byte master using AES-256-GCM. The wrap authenticates header bytes [0, 54) as AAD. Derive the payload key with HKDF-SHA256 over the master, an empty salt, the UTF-8 info string `localvault/snapshot/v1` and output length 32. Encrypt the full payload using AES-256-GCM, authenticating all 134 header bytes as AAD. Each save retains the wrapped master and generates a fresh snapshot nonce.

## Payload

The fixed prefix contains `maxGas`, `maxFeePerGasGwei` and the history high-water ID (8 bytes each), then the account and history record counts (4 bytes each). All five fields are required. New vaults materialize both current default limits. A vault with zero accounts has zero history records and a zero high-water ID. Its payload consists only of the fixed prefix.

Earlier version 1 readers can open the vault once the first account has been added.

Each account, followed by each record in ascending ID order, occupies one frame. A frame contains a 4-byte byte count followed by one UTF-8 JSON object of exactly that length, including optional JSON whitespace. The final frame ends at EOF. All seals use standard padded base64 for their 12-byte `nonce` and their `ciphertext` with appended tag.

An account frame has `account`, `key` and optional `profile` seals. Each uses the master as the AES-256-GCM key. The 20-byte address seal authenticates the literal ASCII string `localvault/account/v3` for ordinary accounts or `localvault/account/with-profile/v3` for profile owners. The private key seal holds the 32-byte secp256k1 scalar and authenticates `localvault/key/v1/` followed by the raw address. The profile seal holds spending and viewing scalars in that order and authenticates `localvault/profile/v3/` followed by the raw address.

A transaction frame contains `id`, UTC RFC3339 `SignedAt`, the complete v1 `Request` object, `Limits` with integer `MaxGas` and `MaxFeePerGas` in wei, and base64 `Response` containing the exact compact response envelope. A nonzero operation ceiling is recorded in `specialGasCeiling`. Stealth-sender transactions include `kind` equal to `stealth` and the `owner` address. A true destination warning is recorded as `ownedDestination`. Historical reviews use these recorded facts. IDs are positive, bounded by the high-water ID and at most 2⁶³ − 1. Deleting records preserves the high-water ID.

## Single-key exchange

The native export uses the same header with magic `LVKEYEX` followed by a zero byte and HKDF info `localvault/single-key/v1`. The payload is exactly the raw 20-byte address followed by the 32-byte private scalar. Its separate export password wraps a separately generated master. Import derives and compares the address. Web3 v3 retains its standard format.

## Format vector

The checked-in hex file decodes to 568 bytes with SHA-256 `e97a10ca6204a6b5c0665439637019332369c2f61cf1e6ef66a9e4eaba5e8510`. The test password is `format vector` and scrypt N is 16. The account scalar is 1, and its profile uses the public SDK fixture's spending and viewing scalars 1 and 2. The stored limits are 100000 gas and 41 gwei. Both the record count and high-water ID are zero. [Snapshot vector](../internal/keystore/testdata/snapshot-v1.hex) · [SDK vectors](../internal/stealth/testdata/sdk_vectors.json)

A second fixture contains a registration and an ETH withdrawal signed with this public profile. The producing build used measured ceilings of 71,999 and 63,001 gas, respectively. Both signatures and their original reviews can be checked under a different policy. [Historical policy fixture](../internal/keystore/testdata/recorded-ceilings.hex)
