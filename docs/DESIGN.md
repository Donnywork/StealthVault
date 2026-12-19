# StealthVault — Architecture and Design

For the current desktop and wallet behaviour, start with [§17](#17-target-architecture-desktop-gui-cli-and-native-messaging).
The [envelope](../vault/docs/ENVELOPE.md) and [file format](../vault/docs/VAULT_FORMAT.md)
specify the interfaces. Historical paths, protocol names and snapshots below
explain compatibility with the original signer.

> Sections 1–16 are based on the LocalVault code imported into `vault/` from
> `Donnywork/localvault` at **`7859bb2`** (2026-12-02), version `0.0.5-sa1`;
> paths in them are relative to `vault/`. Commits since `a780866`:
>
> | Commit | Change |
> | --- | --- |
> | `8c9dc4e` | `internal/snapshot`: authenticated header + payload codec for vault and key files |
> | `b427bf3` | One portable vault file; adds `internal/vaultlock` and `history clear`; removes `archive`/`backup`/`bundle` |
> | `248a4ca` | Docs: normative `docs/VAULT_FORMAT.md`; README and acceptance docs |
> | `706b199` | TUI saves an **empty vault** once a new password is confirmed; Setup state removed |
> | `82c5fbc` | Tests for empty-vault save retries and snapshot validation |
>
> **Changed since import (2026-12-03):** binary `svault` and `SVAULT_FILE`
> (a leftover `LOCALVAULT_FILE` is an error); `tty.ReadScanPaste` removed (scan
> pastes now echo); a non-empty scan against a vault without stealth profiles
> is an error; an unmatched batch gets an explanation.
>
> `vault/docs/VAULT_FORMAT.md` and `vault/docs/ENVELOPE.md` are normative and win over
> byte layouts repeated here. §16 lists suggestions; §17 is the agreed target
> architecture, under which LocalVault is renamed **StealthVault** (this repository,
> `Donnywork/StealthVault`).

---

## 1. Purpose and scope

StealthVault is an **offline** Ethereum signing vault in Go. Spending keys and signing stay in the vault. A registered account can separately grant the extension viewing access for payment discovery (§17.2).

- **StealthVault Wallet** (based on WalletChan) builds an *unsigned* transaction and
  sends it as a JSON **envelope** over native messaging or by copy and paste.
- **StealthVault** decodes the transaction bytes itself, shows a review derived
  only from those bytes, enforces a fixed policy plus the user's fee limits,
  and signs only after local approval. Terminal signing requires a fresh code.
- The browser wallet verifies the signed response and broadcasts it.

> The browser reads the chain. The vault approves and signs payments.

| Area | Supported today |
| --- | --- |
| Network | Ethereum **Sepolia only** (chain ID 11155111) |
| Tx type | EIP-1559 (`0x02`) only; legacy, 2930, 4844 and 7702 refused |
| Ordinary accounts | ETH transfer; ERC-6538 `registerKeys` for the account's own meta-address; outgoing stealth payments (ETH or token, 2–3 step plans) |
| Stealth addresses (ERC-5564 scheme 1) | Spend ETH; ERC-20 `transfer` (USDC known, others flagged UNKNOWN); Uniswap V2 ETH↔USDC swaps and exact USDC approval; `personal_sign` (EIP-191) |
| Scanning | Offline batch review, or opt-in seven-day scans in Chrome with the registered account’s viewing key |
| Transport | Copy-paste, file or pipe (M0–M2). Native messaging (M3) reserved |
| Platforms | macOS and Linux (unix syscalls, `/dev/tty`, `flock`). No Windows |

---

## 2. Trust model and invariants

```mermaid
flowchart LR
  subgraph U["Untrusted"]
    WC["StealthVault Wallet · browser · RPC · dapp"]
    IN["clipboard · pipes · files · argv"]
  end
  subgraph T["Trusted: StealthVault"]
    P["envelope parser"] --> S["signer: decode + policy"] --> R["review"]
    TTY["terminal (/dev/tty): password + approval"]
    V[("encrypted vault file<br/>keys · profiles · history")]
    R --> TTY --> V
  end
  WC -->|"v1 JSON envelope"| P
  IN -->|"v1 JSON envelope"| P
```

Invariants enforced in code:

1. **What is shown is what is signed.** `signer.decodeUnsigned` re-derives the
   London signing hash from the decoded fields and requires it to equal
   `keccak256(params.tx)`. The review (`signer.Review.Format`) contains only
   values the vault decoded.
2. **Envelope claims are expectations.** `chainId` and `from` are checked
   against the transaction bytes and the keystore; stealth ownership is
   re-derived from the profile and ephemeral key.
3. **Approval only from the terminal.** Passwords and approval codes come from
   `/dev/tty`, never argv, env or stdin. Each approval needs a fresh random
   4-character code; pending input is flushed before every prompt.
4. **No internet access.** The source check covers production Go files for
   every supported OS. Only the local AF_UNIX relay may dial or listen.
   The GUI uses HTTP handler types to serve embedded assets in-process.
   The terminal binary also excludes network client dependencies. The
   native webview and release checks are described in §17.4.
5. **Record before release.** Request, exact response bytes, time and
   effective policy are durably saved *before* the response is printed or
   written, so a failed delivery is recoverable from history.
6. **Fail closed.** Unknown fields, duplicate keys, unknown methods,
   non-canonical encodings, unsupported calldata and over-limit fees are
   refused.

While browser listening is enabled, other processes running as the same user
can submit requests just as they can supply clipboard input. The vault treats
those bytes as untrusted. Signing always requires local approval. Account lookup returns only addresses the user has allowed for the active browser wallet.

Out of scope: a compromised OS or terminal; chain state (nonce, balances,
recipient code — WalletChan rechecks before broadcast); the unrestricted
authority of an EOA key.

---

## 3. Terminal signing by copy and paste

```mermaid
sequenceDiagram
  autonumber
  participant W as StealthVault Wallet
  participant U as User
  participant L as StealthVault (CLI or TUI sign)
  participant V as Vault file
  W->>W: build unsigned 0x02 tx, wrap in v1 envelope
  W-->>U: copy envelope
  U->>L: paste, file or stdin (≤ 32 KiB)
  L->>L: envelope.ParseSigningInput (strict syntax)
  U->>L: password on /dev/tty
  L->>V: unlock (flock, scrypt, unwrap, decrypt, re-verify history)
  L->>L: core.Prepare: signer.Prepare (decode + policy + review),<br/>CheckProfile, sender must be a vault account
  Note over L: print review; Pending.Ready: stop on REFUSED,<br/>swap deadline, vault writable
  U->>L: ConfirmCode (fresh 4-character code)
  L->>L: Pending.Approve(id, digest of the printed review)
  L->>L: Pending.Sign: derive key, signer.Sign, self-verify
  L->>V: Pending.Record: Vault.Append, durable save
  L-->>U: print, copy (pasteboard or OSC 52) or write file
  U->>W: paste signed response
  W->>W: VerifyResponse, re-check chain and nonce, broadcast
```

---

## 4. Repository layout and package graph

~11.0k lines of Go: 6.7k production (incl. 175-line `lvtool`), 4.3k tests
(100 test functions), plus a 1,052-line Python PTY suite (13 tests). Largest
files: `main.go` (583), `envelope.go` (502), `vaultlock/lock.go` (444),
`keystore/keystore.go` (437).

```
localvault/
  main.go              CLI dispatch, exit codes, signals, sign/inspect/new/accounts/export/import/verify
  help.go              command table, flag helpers, version
  approval.go          terminal review and typed-code approval over internal/core (CLI + TUI)
  limits.go            config command: explain/show/change limits
  history_clear.go     history clear (CLI + TUI), age parsing, confirmation
  stealth_commands.go  stealth init/show (CLI + TUI)
  command_hint.go      shell-quoted rerun hints, cwd display
  tui.go               session: menu, unlock/lock, sign, show/copy/save
  tui_accounts.go      account selection, verify, import, export
  tui_history.go       paged history browser and detail view
  tui_message.go       TUI delivery of a signed personal message
  tui_stealth_scan.go  stealthScan matching and result delivery
  cmd/lvtool/          dev helper: build envelopes, verify responses (not shipped)
  internal/
    core/       UI-free session: unlock/lock, prepare, approve (review digest), sign, record
    gui/        embedded desktop window and in-process JSON API over core
    envelope/   v1 wire format: strict parse/encode
    signer/     tx decoding, policy, review, operation decoders, Sign, VerifyResponse
    stealth/    ERC-5564 scheme-1 profile, match, key derivation
    keystore/   vault model: accounts, profiles, settings, history; seal/open; export/import
    snapshot/   file header, scrypt wrap of master key, HKDF payload AEAD
    vaultlock/  flock exclusive access, setup name reservation, atomic durable publish, output files
    filecheck/  path resolution, pre-prompt destination checks
    config/     validation of maxGas and maxFeePerGasGwei
    history/    Entry type; reconstructs and re-verifies historical reviews
    tty/        /dev/tty prompts, raw-mode paste, drain/flush, password, clipboard
  tests/tui_pty.py     end-to-end PTY tests
  docs/                ENVELOPE.md, VAULT_FORMAT.md (normative)
```

Untracked in the local checkout: an empty `internal/bundle/` and stale
18.9 MB `localvault`/`lvtool` binaries from Dec 1.

Imports:

```mermaid
flowchart TD
  main --> core & envelope & signer & keystore & history & config & tty & vaultlock
  core --> envelope & signer & keystore & history & vaultlock
  keystore --> snapshot & vaultlock & history & config & signer & stealth & envelope
  history --> signer & envelope & config
  config --> signer
  signer --> envelope
  vaultlock --> filecheck & snapshot
  classDef leaf fill:none,stroke-dasharray:4 3
  class tty,stealth,snapshot,envelope,filecheck leaf
```

Dashed nodes import only the standard library, `x/sys` or geth crypto.
`signer` does no I/O and holds no keys; `envelope` checks syntax only;
`keystore` is the only package that sees the master key. `core` holds the
signing session every front end shares: `Prepare` builds the review text,
`Approve(id, digest)` accepts only the SHA-256 of that exact text, and `Sign`
refuses a request that was not approved this way; `Record` appends to
history before any front end may release the response.

---

## 5. Command-line interface

| Command | Behaviour |
| --- | --- |
| `tui` | Persistent session: unlock once, then sign, browse history, manage accounts |
| `new` | Generate a secp256k1 key and add it (creates the vault on first use); prints the address |
| `accounts` | List addresses (needs the password; addresses are encrypted) |
| `stealth init\|show ADDRESS` | Create or show the account's meta-address (`st:eth:0x…`) |
| `config [set KEY VALUE]` | Show limits, or change one after a confirmation code |
| `inspect [FILE\|-]` | Review without signing; built-in default limits unless `-vault` is given |
| `sign [-o FILE] [FILE\|-]` | Review, approve, sign, record, then write to stdout or a new file |
| `verify FILE` | Unlock read-only; decrypt every key, recheck every history record |
| `history clear (-all \| -older-than Nd)` | Preview counts across accounts, confirm with a code |
| `export [-format localvault\|v3] ADDRESS FILE` | Single-key export under its own password |
| `import FILE` | Import one ordinary account from a LocalVault or Web3 v3/v1 key file |
| `version`, `help [COMMAND]` | |

**Vault path:** `-vault FILE` (before positional arguments), else
`$SVAULT_FILE`, else `<UserConfigDir>/StealthVault/personal.lvault` (`~/Library/Application
Support` on macOS, `$XDG_CONFIG_HOME` or `~/.config` on Linux, `%APPDATA%` on Windows). The
legacy `LOCALVAULT_KEYSTORE` variable or an old directory vault gives a
migration error pointing to v3 export/import.

**Exit codes:** `0` OK · `1` error (incl. wrong password) · `2` usage · `3`
rejected or refused (`errRejected`, `signer.ErrUnsupported`,
`signer.ErrInvalid`) · `130` interrupted.

**Signals** (`SIGINT`, `SIGTERM`, `SIGHUP`, `SIGQUIT`, plus `SIGTSTP` in the
TUI) restore the terminal and exit 130; after an approval the message says to
check history before re-signing. In CLI `sign`, the signal handler and output
writer race through one atomic `claimOutcome` CAS.

---

## 6. TUI session

`vaultSession` holds the TTY, `Store`, unlocked `*Vault` and the last signed
response (bytes, history ID) for show/copy/save retries.

```mermaid
stateDiagram-v2
  [*] --> Locked
  Locked --> Unlocked: unlock with password
  Locked --> Unlocked: file missing, new password twice, SaveIfNew writes an empty vault
  Unlocked --> Locked: lock, ErrUncertain or ErrChanged
  state Unlocked {
    [*] --> NoAccounts: vault has no accounts
    [*] --> Ready: vault has accounts
    NoAccounts --> Ready: new or import
  }
  Locked --> [*]: quit
  Unlocked --> [*]: quit
```

| State | Commands |
| --- | --- |
| Locked | `unlock`, `verify`, `quit` |
| Unlocked, no accounts | `new`, `import`, `verify`, `lock`, `quit` |
| Ready | `sign`, `history`, `accounts`, `stealth` (init/show/scan), `new`, `import`, `export`, `verify`, `config`, `lock`, `quit`; after a signature also `show`, `copy`, `save`, `dismiss` |

- Locked menu shows `Creating new vault: "<path>"` if the file is missing,
  else `Active vault: "<path>"`.
- A zero-account vault is a valid saved file (§10.4).
- Single-owner, synchronous menu; a review and its approval belong to one
  sign operation.
- JSON pasted at the menu prompt (`{` prefix or over-long line) is refused
  with a hint.
- Any new `sign` attempt, `lock` or `quit` clears the cached response.
- `ErrUncertain` (durability unknown) or `ErrChanged` (file replaced
  externally) forces a lock.
- Clipboard: local macOS writes the native pasteboard (cgo) and reads it back
  to confirm. SSH, tmux, screen, Linux or no cgo: OSC 52, reported as
  "requested".

---

## 7. Envelope protocol (v1)

`internal/envelope`, specified in `docs/ENVELOPE.md`; the only contract with
WalletChan.

- Input ≤ **32 768 bytes** (size-capped reader); decoded `tx` ≤ 8 KiB.
- UTF-8, valid JSON, no trailing data, **no duplicate keys at any depth**
  (custom token walker), no unknown keys (case-sensitive), no `null` for
  required members, `v` literally `1`.
- `id`: `^[A-Za-z0-9_-]{1,64}$`. Integers: digits only.
- Hex: `0x`, even length, per-field max bytes. Addresses lowercase, uppercase
  or valid EIP-55.

| Method | Params | Result |
| --- | --- | --- |
| `signTransaction` | `chainId`, `from`, `tx` (unsigned 0x02), optional `stealth{account, ephemeralPubKey}`, `payment[2\|3]`, `recipientPublicKey` | `{signedTx, hash}` |
| `personal_sign` | `chainId`=Sepolia, `from`, **required** `stealth{…}`, `message` (1–4096 UTF-8 bytes, hex) | `{signature}` (65 bytes, v = 27/28) |
| `stealthScan` | `chainId`=Sepolia, `announcements[≤150]{stealthAddress, ephemeralPubKey, viewTag}` | `{matches:[{account, stealthAddress}]}` |
| `walletAccounts` | `accounts` (ordinary addresses saved by the browser) | Optional `shared` addresses and public `profiles` for enrolled, granted addresses |
| `walletBalances` | Sepolia chain ID, one shared account, ETH wei, pinned USDC base units and optional wallet holdings | `{}` |
| `ping`, `getAccounts` | none (M3, native messaging only; parser lands in P7) | `{ready: true}`, `{accounts: [EIP-55…]}` |

- Error responses (`{code, message}`) parse but the CLI never emits them; a
  rejection produces no output. Over native messaging the app and relay use
  the codes in ENVELOPE.md: `unavailable`, `locked`, `rejected`, `refused`,
  `invalid`, `busy`, `internal`.
- Vectors in `fixtures/envelope/`, checked by `internal/envelope/fixtures_test.go`.
- `ParseSigningInput` sniffs `method` leniently, then uses that method's
  strict decoder. `ParseScanRequest` is separate, so scan input never reaches
  signing.
- `signer.VerifyResponse` (and `lvtool verify`) defines WalletChan's checks:
  matching `id`; canonical 0x02 `signedTx`; unsigned part byte-identical to
  `tx`; recovered low-S sender equals `from`; `hash = keccak256(signedTx)`.

---

## 8. Signer: decode, policy, review

### 8.1 Decode (`tx.go`)
- First byte `0x02`; RLP-decode into a local `unsignedDynamicFeeTx` (geth RLP
  rejects non-canonical encodings and trailing bytes).
- Chain ID a positive uint64; fee and value fields ≤ 256 bits, non-negative.
- Rebuild `types.DynamicFeeTx`; require `LondonSigner.Hash(tx) ==
  keccak256(raw)`; `tx.chainId == params.chainId`.

### 8.2 Base policy (`checkPolicy`, collects refusals)
- Chain in `allowedChains` (Sepolia); `to` present; empty access list.
- `21000 ≤ gas ≤ maxGas`; `0 < maxFeePerGas ≤ maxFeePerGasGwei·10⁹`;
  `tip ≤ maxFee`; `nonce ≠ 2⁶⁴−1`.

`Prepare` returns a `Prepared` with `Review.Refusals` filled so the user sees
why; `Sign` re-checks `Refused()`.

### 8.3 Operation decoders

| Path | Trigger | Checks |
| --- | --- | --- |
| ETH transfer | no `stealth`, no `payment`, empty data | Base policy. Warns on self-send, zero address, zero value, gas > 25 200 |
| Registration (`registerKeys`) | `to` = ERC-6538 registry `0x6538…6538` | Zero value; calldata exactly `RegisterCall(meta)`; `CheckProfile` re-derives `meta` from the sender's profile; gas ≤ 553 308 |
| Outgoing stealth payment | `params.payment` (2 or 3 txs) | Every step decoded and policy-checked; nonces strictly increase; `params.tx` equals one step; step 0 funds a one-time address (value > 0), data only with a `recipientPublicKey` deriving it; 3-step: zero-value ERC-20 `transfer(recipient, amount>0)`; last step: zero-value call to announcer `0x5564…5564` with 324-byte calldata **rebuilt canonically** and compared byte-for-byte; fees summed |
| Stealth-address spend | `params.stealth` | Owner derivation verified (`CheckProfile` → `VerifyStealthSender`); ETH or canonical 68-byte `transfer` with zero value; USDC (`0x1c7D…7238`) in 6 decimals, other tokens **UNKNOWN TOKEN** in review and prompt; gas ≤ 245 520; warns when paying one of the vault's own accounts (`OwnedDestination`) |
| Swap / approval (stealth only) | Uniswap V2 Router02 `0xeE56…CfE3`, or USDC `approve` | Exact `approve(router, amount)`, 0 < amount < 2²⁵⁶−1; `swapExactETHForTokens` / `swapExactTokensForETH`, canonical ABI, path ETH(WETH)↔USDC, beneficiary = sender, positive min output, positive int64 deadline re-checked before approval **and** after key derivation |
| Other calldata | | Refused |

Gas ceilings (`gas_policy.go`) were measured with `eth_simulateV1` on a
finalized Sepolia snapshot and apply on top of `maxGas`.

### 8.4 Review (`review.go`)
The single display model: network, from, to, amount (ETH and wei), nonce,
gas, max fee, tip, max network fee (`gas × maxFeePerGas`), max total cost,
signing hash, limits in force, optional `Payment`/`Swap`/`Token`/`Owner`/
`MetaAddress`. `Format()` renders it, `Summary()` is the history label,
`ApprovalAction()` is the prompt text (names unknown tokens).

### 8.5 Sign (`sign.go`)
Refuses on refusals or an unverified profile; checks `key → address == From`;
signs with `LondonSigner`; **self-verifies** with `verifySigned`, the routine
WalletChan's checks follow.

### 8.6 Personal messages (`internal/core`)
Stealth addresses only. Shown line by line via `strconv.QuoteToASCII`.
Digest `keccak("\x19Ethereum Signed Message:\n" ‖ len ‖ msg)`; signature
self-recovered before release; cached for the session, not stored in history.

---

## 9. Stealth profiles (ERC-5564 scheme 1, `internal/stealth`)

- Profile: distinct secp256k1 scalars **spending** `s` and **viewing** `v`
  (64 bytes, spending first). Meta-address `compress(S) ‖ compress(V)`
  (66 bytes), shown as `st:eth:0x…`.
- Shared secret `h = keccak256(compress(v · R))`, non-zero and `< n`.
- **Match:** view tag `h[0]`; on a tag match compare `addr(h·G + S)` with the
  announced address (uses only `v` and public `S`).
- **Spend key:** `k = (h + s) mod n`; `addr(k)` must equal the requested
  sender.
- At most one profile per account; meta-addresses unique in the vault. Test
  vectors from the public SDK (`internal/stealth/testdata/sdk_vectors.json`).
- Registration, private payments and transfers from private addresses confirm on the first canonical Sepolia block containing the transaction. The wallet checks the signed transaction hash, receipt outcome and block hash. Ordered private payments verify their expected transfer and announcement events before advancing. Receive reads the current registry entry. The separate viewing-key grant requires the finalized registry entry. Registration and private-address spending reserve their actual Sepolia sender independently. While a signed request is pending, its address and nonce keep their recovery record. An already-funded one-time address with a different sender can still make a separately verified transfer. Receive tracks the owner’s registration, and each private address shows its own pending request.
- The extension’s default Sepolia scan reads the live chain tip and walks toward older blocks, down to the first timestamp within the preceding 7 days or the last completed finalized checkpoint plus one, whichever is newer. Only finalized announcements are matched, either locally in the opted-in extension or through vault review. The next scan rechecks the unfinalized tail. A paused scan retains its range and log position. Full history and an explicit starting block are available under **Search older payments**.
- Current scan requests select one profile by receiving account. Legacy requests
  without an owner can match across profiles. A native GUI response includes
  only accounts shared at approval. Scanning leaves the vault unchanged.
- A non-empty batch in a vault with no stealth profiles is refused with a
  hint to open the vault holding the recipient's profile. A batch with no
  matches explains how to compare the pasted `stealthAddress` with the
  payment's one-time address.

---

## 10. Vault storage

### 10.1 One portable file
One `*.lvault` file (mode 0600, ≤ 128 MiB) holds accounts, profiles,
settings and full history. Every save atomically replaces the whole file, so
a plain copy is a consistent backup.

### 10.2 Key hierarchy

```mermaid
flowchart LR
  PW["password"] -->|"scrypt N=2^18, r=8, p=1, 32-byte salt"| KEK["KEK (32 B)"]
  KEK -->|"AES-256-GCM, nonce_w, AAD = header[0:54]"| M["master key<br/>32 B random, fixed for the vault's lifetime"]
  M -->|"HKDF-SHA256, info localvault/snapshot/v1"| PK["payload key"]
  PK -->|"AES-256-GCM, fresh nonce_s per save,<br/>AAD = full 134-byte header"| PL["payload"]
  M -->|"AES-256-GCM, random 96-bit nonce per seal"| SEALS["inner seals"]
  SEALS --- A["account address<br/>AAD localvault/account/v3<br/>or localvault/account/with-profile/v3"]
  SEALS --- K["private scalar<br/>AAD localvault/key/v1/ ‖ address"]
  SEALS --- SP["stealth profile<br/>AAD localvault/profile/v3/ ‖ address"]
```

- Readers accept scrypt N only as a power of two from 2 to 2¹⁸
  (`snapshot.supportedN`), r = 8, p = 1, so a file cannot demand more than
  256 MiB.
- The header is checked against the file size before any derivation or
  allocation.
- "Has a profile" is bound into the account seal's AAD, so deleting a profile
  seal fails authentication instead of silently resetting.
- Private scalars stay sealed in memory until `Key()`/`profileAt()` opens one
  for one operation, then are wiped (best effort).

### 10.3 Header (134 bytes, big-endian)

| Offset | Size | Field |
| ---: | ---: | --- |
| 0 | 8 | `LVVAULT\0` (vault) / `LVKEYEX\0` (single-key export) |
| 8 | 2 | version = 1 |
| 10 | 12 | scrypt N, r, p |
| 22 | 32 | salt |
| 54 | 12 | wrap nonce |
| 66 | 48 | wrapped master + tag |
| 114 | 8 | payload ciphertext length (incl. tag) = file size − 134 |
| 122 | 12 | snapshot nonce |

### 10.4 Payload (plaintext)

```
u64 maxGas | u64 maxFeePerGasGwei | u64 historyHighWater | u32 nKeys | u32 nRecords
nKeys    × [u32 len | JSON {account:{nonce,ciphertext}, key:{…}, profile?:{…}}]
nRecords × [u32 len | JSON history.Entry]   (ascending ID, ID ≤ highWater)
EOF (no trailing bytes)
```

- `nKeys = 0` only with `highWater = 0` and no records: an empty vault is the
  32-byte prefix. Readers before `706b199` reject it until an account exists.
- Frames: `DisallowUnknownFields`, UTF-8 validation, one value per frame.
- Encoding marshals one bounded item at a time and checks capacity first, so
  an oversized vault fails with `ErrCapacity` ("clear history and retry").

### 10.5 Unlock
`Store.Acquire` → `vaultlock.Acquire` (flock) → `openSnapshot` (header check
before the password prompt) → password → `Unwrap` → `ReadPayload` (SHA-256
tee records the snapshot digest) → `decodeFile`. **Every history record is
re-verified**: envelope parse, `RecordedReview` under recorded limits and
ceiling, `VerifyResponse` with ECDSA recovery. `unlockAccounts` then opens
each address seal, rejects duplicates and caches each profile's meta-address.

### 10.6 Mutation
Each mutation (`Import`, `InitStealth`, `SetLimit`, `Append`, `Clear`) builds
a shallow copy `next` (copy-on-append via `slices.Clip`/`Clone`), seals it and
calls `vaultlock.Save(data, digestAtUnlock)`; only on success does
`v.file = next`. TUI `unlock` of a missing file saves the empty vault at once
(`SaveIfNew`); CLI `new`/`import` create the vault with its first account.

### 10.7 History
- `history.Entry`: `id`, `SignedAt` (UTC), exact `Request`, `Limits`, exact
  `Response` bytes, optional `kind="stealth"`, `owner`, `ownedDestination`,
  `specialGasCeiling`.
- `Append` assigns `highWater+1`, re-verifies (incl. stealth owner) and saves.
  IDs are never reused.
- `Page(before)`: 10 entries newest first (+1 to detect more), re-verifying
  profile facts per entry.
- `Clear(ids)` keeps `highWater`; records exactly at the cutoff survive. The
  confirmation shows the absolute path, cutoff in local time with its UTC offset and counts
  across accounts.
- `Verify` decrypts every key and re-verifies each record's owner, sender
  presence and registration meta.

### 10.8 Single-key exchange (`key_exchange.go`)
- **LocalVault format:** same header with `LVKEYEX\0`, HKDF info
  `localvault/single-key/v1`, payload address (20) ‖ scalar (32); exactly
  202 bytes; import checks the address.
- **Web3 v3** export, **v3/v1** import via geth `accounts/keystore`. Public
  fields (IV, MAC length, ciphertext, KDF params) are checked before
  decryption; declared address must match; import ≤ 1 MiB.
- Exports never include profiles or history; copy the vault for those.

---

## 11. Locking and durable publication (`internal/vaultlock`)

Goals: one owner per vault; atomic, durable saves; external replacement
detected, never overwritten.

**Acquire (existing file):** open `O_NOFOLLOW|O_NONBLOCK` (regular file, not a
symlink), then `flock(LOCK_EX|LOCK_NB)` on the file itself (follows the inode,
works on read-only media). Held lock → `Vault is in use`. The path must still
name the same inode with `nlink == 1`; up to 4 retries if replaced in between.

**Acquire (new file):** `flock` the parent directory, confirm the name is
absent, then exclusively `flock` a **name reservation**
`/tmp/.localvault-name-v1-<sha256(dev/ino/casefold+NFD(name))>` (empty, 0444;
literal `/tmp` so every process agrees; case/normalisation variants share
it). The directory lock is released; the reservation is held until the first
save.

**Save:**
1. `Writable()` (directory `W_OK|X_OK`, file `W_OK`, sticky-dir ownership)
   runs before approval via `CheckSave`, so nothing unrecordable is approved.
2. Stage `.lvsave-<random>.tmp` (0600) via `openat` on a directory fd; write;
   `fsync`.
3. `flock` the staged inode before it becomes visible.
4. Re-hash the on-disk file against the unlock digest; mismatch →
   `ErrChanged` (catches same-inode restores).
5. Verify the path still names the held inode.
6. `renameat` over the old file, or exclusive rename for the first save
   (`renameat2(RENAME_NOREPLACE)` Linux, `renamex_np(RENAME_EXCL)` macOS).
7. `fsync` the directory; failure → `ErrUncertain`: session closed, user told
   to check history for the request ID and hash before re-signing.

**Output files** (responses, exports): `CheckOutput` before prompting;
`WriteOutput` takes a shared directory flock, checks no pending reservation
claims the name, stages, `fsync`s, exclusively renames (never overwrites),
then `fsync`s the directory.

---

## 12. Terminal I/O safety (`internal/tty`)

- All interaction uses `/dev/tty`, so `pbpaste | svault sign | pbcopy`
  still prompts.
- **Flush before every prompt** (`TIOCFLUSH`/`TCFLSH`): typed-ahead or pasted
  text cannot answer a later prompt.
- `ReadLine`: canonical, ≤ 512 bytes (below the OS line limit, so truncated
  answers are never acted on).
- `ReadPassword`: canonical, echo off, signals on, 8 KiB buffer cleared after.
- `ReadPaste`: **raw mode** (avoids macOS's 1024-byte canonical limit);
  printable ASCII, Backspace, Ctrl-C/Ctrl-D abort. After Enter it **drains
  until 500 ms of quiet**; any non-whitespace tail (`envelope⏎yes⏎…`) rejects
  the paste.
- Scan requests use `ReadPaste` too and are echoed like signing requests
  (the non-echoing `ReadScanPaste` was removed on 2026-12-03).
- `ReadPath`: printable Unicode, Ctrl-U/Ctrl-W; `parsePath` handles shell
  escapes, single quotes, Go-quoted receipts and `~/`.
- `ConfirmCode`: 4 characters from `ACDEFHJKMNPRTUVWXY3479`,
  case-insensitive; over-long answers reject.
- `Close` (also used by signal handlers) wakes a blocked prompt via a
  self-pipe, drains, flushes and restores termios. Input uses `select` (macOS
  has no `poll` on `/dev/tty`); FDs checked against `FD_SETSIZE`.
- Untrusted strings in errors go through `printable()` or `%q`.

---

## 13. Configuration (fee limits)

Stored in every vault from creation:

| Key | Default | Validation |
| --- | --- | --- |
| `maxGas` | 300 000 | ≥ 21 000 |
| `maxFeePerGasGwei` | 50 | ≥ 1, whole gwei |

A new vault caps fees at 0.015 ETH per transaction with these defaults. Existing vaults retain their stored limits, including a previous 100,000 gas limit. `config` shows current vs
recommended values, worst-case fee and warnings (below 25 200 breaks normal
transfers; above recommended widens exposure). Changes need a confirmation
code and apply from the next request. Envelopes cannot change limits. History
stores the limits in force at signing.

---

## 14. Build, dependencies, tests

**Build:** `make build [OUT_DIR=…]` → `scripts/build.sh` → `go build -o DIR/
. ./cmd/lvtool`. Plain build: cgo on, debug info kept, `version` a source
constant.

Sizes on darwin/arm64, go1.27.3, at `248a4ca`:

| Build | Size | Notes |
| --- | ---: | --- |
| `go build .` (cgo) | 9.4 MB | links ApplicationServices, CoreFoundation, libSystem, libresolv |
| `-trimpath -ldflags="-s -w"` (cgo) | 6.3 MB | |
| `CGO_ENABLED=0 -trimpath -ldflags="-s -w"` | 6.2 MB | no native pasteboard confirmation |
| same, linux/amd64 | 6.5 MB | fully static |

**Direct dependencies:** go-ethereum v1.17.10 (`core/types`, `crypto`, `rlp`,
`accounts/keystore`, `common`), `x/crypto` (scrypt), `x/sys`, `x/term`,
`x/text` (case folding, NFD), `google/uuid` (v3 export ID). The binary's
closure is 235 packages, 71 non-standard; 23 of those are unused KZG/BLS code
(gnark-crypto, go-eth-kzg, bitset) pulled in by `core/types`, which `signer`
and geth `accounts/keystore` import. `accounts/keystore` also adds `event`,
`fsnotify`, `golang-set`. secp256k1 is libsecp256k1 (cgo) or decred (pure
Go) depending on `CGO_ENABLED`.

**Tests:**
- 100 Go test functions: envelope strictness, signer policy/payment/swap/
  stealth, keystore integrity and format vectors, vaultlock fault injection
  (`BeforeRename`, `SyncDir` hooks), tty paste/drain, CLI workflows,
  no-network test.
- `tests/tui_pty.py` (1,052 lines, 13 tests): real PTYs for terminal
  restoration, paste hostility, sessions, empty-vault creation.
- `make check`: gofmt, ruff format, `go vet`, `go mod tidy -diff`, ruff lint,
  `go test -race`, PTY tests. CI: ubuntu-latest and macos-latest, pinned
  action SHAs.
- Fixtures: `internal/keystore/testdata/snapshot-v1.hex` (568-byte vector,
  password `format vector`, N = 16); `recorded-ceilings.hex` (historical
  reviews use the recorded policy).

---

## 15. Known constraints

- Sepolia only; announcer, registry, USDC and Uniswap router addresses
  hard-coded.
- No password-change command (would only need a re-wrap).
- Every save rewrites and `fsync`s the whole file; every unlock re-verifies
  every record (one ECDSA recovery each, plus a stealth derivation per stealth
  record when paging or verifying).
- History is unbounded up to the 128 MiB cap; at the cap, saves fail until
  history is cleared.
- `inspect` without `-vault` uses built-in limits even if `SVAULT_FILE` is
  set.
- A signed transaction is saved to the encrypted history before delivery.
  Personal-message signatures are available only in the current session.
  A backup cannot restore a personal-message signature.
- The approval code is anti-paste, not a secret (≈ 2.3×10⁵ combinations;
  slight modulo bias, 256 mod 22).
- Passwords are Go strings and cannot be reliably wiped; key wiping is best
  effort.
- Linux first save needs `renameat2(RENAME_NOREPLACE)`; some network
  filesystems return `EINVAL`.

---

## 16. Suggestions

Ordered by value for effort; none adds a layer.

### 16.1 Release binary
1. **Release target for the `nogui` build:** `CGO_ENABLED=0 go build
   -trimpath -buildvcs=true -ldflags "-s -w -X main.version=$(git describe
   --always --dirty)"`. 6.2 MB vs 9.4 MB, static, cross-compiles to
   darwin/linux × amd64/arm64. Without cgo, macOS copy uses OSC 52. Make
   `version` a `var`. GUI builds need cgo on macOS/Linux and are built
   natively per OS (§17).
2. **Checksums and reproducibility:** pin the toolchain (`go 1.27.3` plus a
   `toolchain` line); a CI job builds twice and compares bytes; publish
   SHA-256 sums.
3. **Remove local clutter:** stale binaries and empty `internal/bundle/`.

### 16.2 Dependencies
4. **Drop `core/types` and geth `accounts/keystore`.** Removes 23 KZG/BLS
   packages plus `event`, `fsnotify`, `golang-set` (~⅓ of third-party code).
   Replacements: the EIP-1559 hash `keccak256(0x02 ‖ rlp([chainId, nonce, tip,
   maxFee, gas, to, value, data, []]))` (~30 lines with existing `rlp` and
   `crypto`); Web3 v3 export/import (scrypt/pbkdf2, AES-128-CTR, keccak MAC,
   ~100 lines; drops `google/uuid`). Keep geth as a test-only oracle in
   `_test.go`. Measure size before and after (`go tool nm -size`).
5. **Dependency allowlist:** a test compares `go list -deps` with a
   checked-in list, so any new package is a reviewed diff. Add `govulncheck
   ./...` to `make check`.

### 16.3 Architecture and performance
6. **Benchmarks:** `BenchmarkUnlock` (1k, 10k records) and `BenchmarkSave`.
   Document the results; if slow, prefer a soft history cap with a "clear history" hint over
   incremental storage.
7. **`/tmp` name reservation:** the name is predictable and the file has no
   owner check, so another local user can pre-create it and block first-time
   setup at that path (fails closed; local DoS only). Check owner is the
   current uid or root, or document it in §15.
8. **Approval-code modulo bias:** redraw when `b >= 242` (3 lines).
9. **`password` command:** re-wrap 48 bytes and save.

### 16.4 Maintainability and audit
10. **Move this file to `docs/DESIGN.md`**, linking to `VAULT_FORMAT.md` and
    `ENVELOPE.md` instead of repeating tables (repeated tables have already
    drifted once).
11. ~~One acceptance checklist~~ Done differently: the dated M0–SA1
    acceptance checklists were removed (2026-12-03); user walkthroughs live
    on the website (`site/content/docs/`).
12. **Audit map (½ page):** the files that decide whether a signature is safe
    (`signer/tx.go`, `signer/review.go`, `signer/sign.go`, `stealth/`,
    `approval.go`) and their reading order; state that TUI, path and lock
    code cannot cause a wrong signature.
13. **Keep existing packages.** The graph is acyclic with no needless
    interfaces. §17 adds only the packages listed in §17.6.

---

## 17. Target architecture: desktop GUI, CLI and native messaging

**Status:** The signing core, local browser relay, extension client and desktop window are implemented. Release enforcement and packaging are tracked in `docs/ROADMAP.md`.

| Decision | Choice |
| --- | --- |
| Network | **StealthVault (desktop) never connects to the internet**, in any build or mode |
| Browser link | Native messaging → keyless relay → local AF_UNIX socket ("option B") |
| Browser | Chrome only |
| GUI | Wails **v3.1.0**, HTML/TypeScript, in-process JSON API |
| GUI approval | Local pointer gesture in the app; transactions allow 15 seconds to cancel |
| CLI/TUI approval | Unchanged (typed code, flush, drain) |
| Distribution | One file per OS runs GUI, TUI, CLI and `native-host` |
| Platforms | Windows, macOS, Linux |
| Names | Desktop app **StealthVault**, binary `svault`; extension **StealthVault Wallet** (based on WalletChan); repo folder `vault/`. Internal identifiers stay unchanged (see below) |

**Names and compatibility.** The CLI uses `svault`, the vault file override
is `SVAULT_FILE` and the native host is `com.donnywork.stealthvault`.
Resolving the implicit default moves `LocalVault/personal.lvault` to
`StealthVault/personal.lvault` under the OS user config directory. The app checks
the public header, locks the source, reserves the destination and renames the
encrypted file without replacing anything. If both files exist, the user must
select one explicitly. Explicit paths bypass migration. Other files stay in place.
On unlock, the desktop looks for backup preferences under the previous path
only when the current default has none and the old vault is absent. Preference
filenames use the vault's master key. The existing snapshot checks still apply.

Existing files and accounts depend on stable identifiers including the file magic `LVVAULT\0`/`LVKEYEX\0`, HKDF info and AAD labels
(`localvault/...`), the `.lvault` extension, the `/tmp/.localvault-name-v1-`
reservation prefix, and the extension's `type: "localVault"` account records.
Go package and TS module names also stay until a refactor has another reason
to touch them.

The offline app is **StealthVault** and the browser extension is **StealthVault Wallet**. Both use the same green shield-and-lock artwork. Chrome’s toolbar, onboarding, approvals and dapp wallet pickers use the wallet name and mark. EIP-6963 announces `io.github.donnywork.stealthvault` so a dapp can offer both the upstream wallet and this fork. Downloadable Chrome packages use `StealthVault-Wallet-Chrome-Extension-<extension version>.zip`.

In both wallet themes, tooltips show their labels without an arrow on hover and keyboard focus. In Activity, explorer labels open above the button to keep the transaction status and time readable.

### 17.1 Browser link options

| Option | Shape | Verdict |
| --- | --- | --- |
| A. Host is the vault | Chrome spawns `svault native-host`, which unlocks and signs itself | Rejected: fights the app for the vault lock, unlocks per browser session, nothing for an on/off switch to control |
| **B. Relay + local IPC** | Chrome spawns `svault native-host`, a keyless relay that forwards frames to the running app over a user-only Unix socket | **Chosen** |
| C. Localhost TCP/HTTP | App listens on a port | Rejected: reachable by any local process and, via DNS rebinding/CSRF, by web pages; violates the network requirement |

Native messaging is not a port: Chrome starts the host from a per-user
manifest, only for extension IDs in `allowed_origins`
(`chrome-extension://<wallet extension ID>/`), and talks over stdin/stdout with
4-byte length-prefixed JSON (host → extension ≤ 1 MB).

### 17.2 Runtime

```mermaid
flowchart LR
  RPC["Ethereum RPC<br/>(internet)"]
  subgraph CH["Chrome"]
    WC["StealthVault Wallet"]
  end
  NH["svault native-host<br/>relay: no keys, never opens the vault"]
  subgraph APP["svault process that owns the unlocked vault"]
    IPC["internal/ipc<br/>listener = on/off switch"]
    GUI["GUI: Wails webview<br/>HTML/TypeScript"]
    TUI["TUI / CLI<br/>(power users)"]
    CORE["internal/core<br/>unlock · prepare · approve · sign · record"]
    LIB["signer · envelope · keystore · snapshot · stealth<br/>(unchanged)"]
  end
  VAULT[("vault file<br/>encrypted keys + tx history")]
  USER(("User"))

  WC <-->|"HTTPS"| RPC
  WC <-->|"native messaging<br/>stdin/stdout, length-prefixed JSON"| NH
  NH <-->|"AF_UNIX socket, 0600<br/>exists only while listening is ON"| IPC
  IPC --> CORE
  GUI -->|"in-process JSON API /api/*<br/>(no socket)"| CORE
  TUI --> CORE
  CORE --> LIB --> VAULT
  USER -->|"click Approve"| GUI
  USER -->|"typed code"| TUI
```

```mermaid
sequenceDiagram
  autonumber
  participant W as StealthVault Wallet
  participant H as native-host relay
  participant A as StealthVault app
  actor U as User
  participant V as Vault file
  W->>H: connectNative, signTransaction envelope
  alt desktop explicitly switched off
    H-->>W: browser_off
  else app unavailable
    H-->>W: unavailable
  else listening ON
    H->>A: forward frame over AF_UNIX
    A->>A: strict parse, Prepare, review (queued, one at a time)
    A->>U: show review, notify without stealing focus
    alt user approves
      U->>A: review and click Send or Approve
      A->>U: transaction countdown with Cancel focused
      A->>A: match request ID + review digest, sign, self-verify
      A->>V: Append + durable save (record before release)
      A->>H: signed response
      H->>W: signed response
      W->>W: VerifyResponse, re-check nonce, broadcast via RPC
    else user rejects
      U->>A: click Reject
      A->>H: error response: rejected
      H->>W: error response: rejected
    end
  end
```

- Each mode is its own process from the same file. The vault `flock` allows
  one owner, and the owner is the process that listens.
- **Browser wallet** starts On when a desktop vault is unlocked on this computer for the first time. The desktop registers the current executable with Chrome and opens the local socket. An explicit Off survives lock and restart. While the running desktop holds the Off marker, the relay replies `browser_off`. Once the app exits, the relay replies `unavailable`. Neither path launches the desktop.
- The extension submits; only the user approves. Requests are queued and
  reviewed one at a time. Record before release is unchanged.
- AF_UNIX works on all three OSes (Windows 10 1803+) through Go's `net`; no
  named-pipe library.
- Browser payment discovery is a separate opt-in for each registered, enrolled account. Chrome shows the checkbox under **Registered** and checks the finalized Sepolia registry against the desktop’s public receiving profile. The user compares the pairing code in both windows and approves once locally. The desktop encrypts only the viewing scalar to the extension worker’s temporary RSA recipient. Account sharing, registration and check-ins cannot release this key. The extension stores it encrypted with the wallet vault key and binds the ciphertext to the account and profile. The account and stealth spending keys stay in the vault.
- A one-minute Chrome alarm checks opted-in accounts while the master wallet session is unlocked and Sepolia is enabled. Each account has its own seven-day scan cursor and finalized checkpoint. Matching verifies the full derived address. The extension keeps an unfinished pairing in worker memory for up to five minutes. Receive and Scan can reopen its public code or cancel the pending desktop request. Pausing preserves progress and stops scheduled and foreground checks. The UI shows the last successful check separately from a failed attempt. A changed registration stops the scan. Turning the option off, even with Sepolia disabled, removes the extension’s stored key and cursor. Addresses already discovered stay in activity. Desktop lock or Browser wallet Off stops future pairing requests. A previously approved extension can continue scanning independently. The desktop’s Find private payments page shows the most recent reported block and directs the user to the extension for Check now. Its secondary action accepts a pasted scan request. The extension only offers terminal request/response fields when its local Settings → Security → StealthVault terminal mode preference is on. The default is off.
- Same-user programs can submit requests while the socket is open. Chrome restricts the native host to its registered wallet extension, but the local socket does not authenticate the sender as Chrome.
- The desktop asks once on this computer which accounts the browser wallet may see. Allow saves exactly the ticked accounts. A later `getAccounts` returns those ordinary public addresses while unlocked and On. New accounts start private. The user can change the same grants from Browser wallet or an account card. Not now declines the request. Chrome offers an explicit retry and remembers the decline for that browser session.
- Preferences live in the user's configuration directory, separately from the vault file. Vault-keyed tags bind grants to the vault, registered extension ID and address. Re-pairing with another ID clears prior grants. The terminal retains its explicit listener and per-session consent.
- **GUI click rules:** Approve is never the default or focused button (Enter
  and Space cannot approve). A trusted primary pointer can start a transaction
  countdown one second after the review is painted. During its 15 foreground
  seconds, Cancel is focused and Enter or Escape refuses the request. A
  second deliberate pointer click can send early. Other consent requests
  use one deliberate pointer click. Page changes and lock disarm the review;
  new requests notify and raise the window without stealing focus; incoming
  requests are rate-limited.
- **Approve binds to what was shown:** `POST /api/approve` carries the request
  ID and the rendered review's digest; core signs only if both match the
  pending `Prepared`.

P7 implements the relay in both desktop builds. An unlocked TUI enables
the listener with `listen on`. A ping returns immediately. The TUI shows a
notification at the main menu, and `requests` reviews the oldest waiting
request. The queue holds 32. Account sharing remembers the user's decision
until lock. Scans require confirmation before releasing public matches.
Signing uses the same local review and approval code as a pasted request.
Closing the browser port cancels its pending reviews. Lock, quit and
`listen off` close the listener and discard waiting requests.

P8 connects the wallet tab or side panel directly to `com.donnywork.stealthvault`
when the user chooses desktop review. The normal GitHub release ZIP declares native messaging at installation. Source and legacy builds request the optional permission on first use. Add Account checks readiness, requests consent to share
ordinary addresses and lets the user choose one. Signing and scan screens fill
the response field for the existing verify, send or apply action. The client
matches replies by ID, fails pending requests on disconnect and never replays
a request automatically. Closing the review closes its port. Copy and paste
remains available, including recovery of a previously signed transaction.

A Chrome service-worker alarm checks readiness every 30 seconds after a
StealthVault account has been added and native messaging permission granted.
Each check sends `ping` and optionally reports the wallet’s saved ordinary StealthVault addresses with `walletAccounts` on the same short-lived port. The account card’s **Browser sharing: On/Off** button reflects its saved grant immediately. When a balance is missing, a wallet account list received in the last minute can tell the user to add the account or wait for its balance. Without a recent list, a shared account asks the user to open StealthVault Wallet. A ping alone cannot establish enrollment. The heartbeat continues with
wallet tabs closed and retries when the vault starts listening again. Removing
the last StealthVault account or revoking permission stops the check. The
desktop shows **Browser wallet: On** after contact and **Open Chrome** after
a minute without a request or heartbeat.

On Unix the socket lives in an owner-only directory under
`$XDG_RUNTIME_DIR`, or `/tmp/svault-<uid>` when it is unset. On Windows
the directory under Local AppData has a protected current-user DACL inherited
by the socket. A kernel lock serializes listeners across vaults and allows
the next listener to reclaim the socket after an abrupt exit. Chrome's host
manifest can point directly to the binary. Its origin argument selects the
same relay as `svault native-host`.

### 17.3 Patterns adopted from magpie (github.com/yetone/magpie)

magpie is one Go executable with shared logic packages and thin GUI (Wails),
CLI and TUI front ends, chosen by arguments, with build tags to drop the GUI.

| magpie practice | StealthVault use |
| --- | --- |
| `main.go` only calls `cli.Main(version)`; version set by `-ldflags -X` | Same; dispatch moves to `internal/cli` |
| `gui_on.go` (`!nogui`) / `gui_off.go` (`nogui`) | Same; `nogui` is the static, cross-compiled, auditor-friendly build |
| Per-OS files (`signals_unix.go`/`_windows.go`, …) | Same for `tty` and `vaultlock` |
| Windows exe linked `-H windowsgui`; `AttachConsole(ATTACH_PARENT_PROCESS)` with arguments | Same |
| Embedded `.com` console launcher beside the exe; terminals resolve `name` to `.com` first | Same; build the launcher with `-buildvcs=false` for stable bytes |
| One function per operation outside the GUI (`settingsapi.Apply`) plus parity tests | `internal/core`; CLI/TUI/GUI parity tests |
| Plain JSON API on an `http.Handler` served in-process by Wails; no binding generator | Same (§17.4) |
| GUI logs to a file when started without a terminal | Same, never logging envelopes, keys or passwords |
| Single GUI instance | Same; CLI `sign` refuses while the app holds the vault (flock) |
| `docs/subsystems/*.md` with source links, updated in the same PR | Matches §16 item 10 |

Not adopted: `magpie web` (serves the handler on TCP), its dependency set
(lipgloss, gRPC, sigstore, …), silent self-update (updates stay manual and
checksum-verified).

P2 routes an argument-free launch through the build-tagged files in
`internal/cli`. The desktop build opens the local Wails window. The `nogui` build prints CLI
usage and exits with status 2. Explicit commands share the same dispatcher.
From `vault/`, `make release` builds the native desktop and cgo-free terminal
binaries. `make release-nogui GOOS=linux GOARCH=amd64`, for example,
cross-compiles the latter. Both use the version stamp and flags in §16.1.

### 17.4 GUI

**Shell:** Wails on the system webview — WebView2 on Windows (no cgo,
cross-compiles), WKWebView on macOS and WebKitGTK 4.1 on Linux (cgo, built
natively).

**Pinned `github.com/wailsapp/wails/v3 v3.1.0`** (latest stable, 2026-11-01;
v3.0.0 GA 2026-10-26; checked on proxy.golang.org 2026-12-03).
- Exact version only, never `-nightly`/`-beta`; upgrades are their own PRs
  and re-run the network check below.
- Needs Go ≥ 1.26 (we use 1.27.3).
- Native macOS builds target macOS 13.0 for both cgo compilation and the final external link, matching the Go 1.27 minimum.
- No `wails3` CLI (no bindings, no packaging); the Makefile uses `go build`.
  Wails' `go.mod` lists CLI tooling, but only imported packages link; record
  the GUI build's `go list -deps` in the allowlist (§16 item 5).

**JSON API:** a plain `http.Handler` over `internal/core`, given only to
Wails' asset server, so `fetch("/api/…")` is answered in-process with no
socket. Testable with `httptest`; no generated code; Wails code limited to
window setup. Never bound to a listener: no `web` mode, no dev server in
release builds; a test asserts `internal/gui` never calls `net.Listen`,
`http.ListenAndServe` or `http.Server`.

| Endpoint | Purpose |
| --- | --- |
| `GET /api/status` | Minimum password length for creation, vault path and existence, locked or unlocked, account and pending counts, listener state, explicit Off, setup errors, last relay contact, shared and confirmed addresses, timestamped wallet balances and backup status while unlocked |
| `POST /api/unlock`, `POST /api/lock` | New vaults require a password of at least 8 Unicode code points and a matching `confirm`. Existing vaults use their original password. Lock drops pending requests |
| `GET`/`POST /api/accounts` | List accounts; create one |
| `GET`/`POST /api/profiles` | List public stealth meta-addresses or create a profile for an existing account |
| `POST /api/backup/folder`, `/api/backup/save`, `/api/backup/automatic` | Choose a destination through the native folder picker, save an encrypted copy or set automatic updates. A failed folder change keeps the previous destination. |
| `POST /api/appearance` | Save auto, light or dark on this computer, independently of the selected vault |
| `POST /api/receive` | Return an owned public address and a locally encoded QR matrix for the same address |
| `POST /api/sharing` | Change the grant for one account on this computer |
| `POST /api/sharing/reset` | Ask again on the next browser account request |
| `POST /api/listening` | Save the browser wallet switch and start, repair or stop the local relay |
| `GET`/`POST /api/requests` | List or submit requests. The queue holds up to 32. A full queue returns 429 before preparation. |
| `POST /api/approve` | `{id, digest}`; only the first pending request; transactions are recorded before the response is returned |
| `POST /api/reject` | Drop a pending request |
| `GET /api/history?before=N` | One page of Transaction history |
| `GET`/`POST /api/settings` | Show limits or change one. Saving a different limit discards queued transactions for resubmission and preserves personal messages in order. |

A submission refused during the readiness check returns 200 with its review
and a `refused` reason and leaves the queue unchanged. A storage error that
requires locking the vault returns 500, locks the session and clears the queue.

Error bodies are `{"error": "…"}` with 400 (bad input, wrong password), 409
(locked, not pending, not first), 415 (POST without JSON), 422 (rejected,
unsupported, digest mismatch or a swap that expired while queued), 429
(queue full) or 500.

**No-internet enforcement.** Any Wails build links `net/http`, so the
link-based test holds only for `nogui`:

| Layer | Enforcement |
| --- | --- |
| Our Go code | `TestOfflineSource` parses production files across OS/build tags, restricts direct third-party imports, permits handler-only HTTP symbols under `internal/gui` and literal Unix socket calls under `internal/ipc`. `TestNoNetworkingPackages` checks the terminal dependency graph. The full transitive dependency audit remains in §16. |
| Webview | The window loads a script-free shell whose CSP permits framing only its own embedded assets. The wallet frame allows local scripts and form events, with popups and top navigation disabled. Its CSP permits same-origin scripts, styles and API calls. Both documents reject form actions. The asset handler validates the Wails host and request origin. Release builds use the production tag and the pinned engine defaults that disable SmartScreen and fraudulent-site lookups. WebView2 disables proxy use and maps DNS lookups to failure. |
| Release check | The native CI target samples the vault and newly launched webview helpers for TCP/UDP sockets, including loopback and UDP listeners. Repeat on each release artifact through a browser-wallet signature, History, Settings and lock. Record the build, OS and result using the [offline release check](../vault/docs/OFFLINE_RELEASE.md). |

Outside our control: OS updates of the webview engine (WebView2 Evergreen,
macOS/Linux system updates).

**Page integrity = approval integrity.** Any script in the webview could call
`/api/approve`. An API token would not help: there are no outside callers,
and injected script could read it. Required:
- CSP `default-src 'self'; script-src 'self'; connect-src 'self'; object-src
  'none'; base-uri 'none'` or stricter. The outer document forbids ancestors;
  the wallet document permits its own origin as an ancestor. No inline script
  or `eval`.
- Untrusted text (envelope `id`, addresses, amounts, `personal_sign`
  messages, errors) rendered with `textContent`, never `innerHTML`; the
  review uses only core-decoded fields.
- No navigation, no remote content, DevTools off in release.
- State changes are `POST application/json` only.
- Approve carries the review digest (§17.2).

**Front end (TypeScript):**

| Job | Tool | Needs Node |
| --- | --- | --- |
| Bundle | esbuild via `go run github.com/evanw/esbuild/cmd/esbuild@<pinned>` | No |
| Type-check | `tsc --noEmit` (`typescript` package) | Yes, until the Go-native `tsgo` (TypeScript 7) can replace it |

- `package.json` lists only `typescript` (and `preact` if used; both have no
  dependencies); npm suffices, pnpm optional.
- Plain TypeScript and hand-written CSS, or Preact (~4 KB). No CSS framework
  or large component library.
- API types mirrored in one `api.ts`, generated from Go structs or checked by
  a Go test.
- The built bundle is committed and embedded (`//go:embed`), so `go build`
  needs only Go; CI rebuilds and fails on any difference.

The desktop follows the [desktop UX reference](ux/REQUIREMENTS.md). The
amber test-money strip and Lock control stay visible. Opening an existing
file goes to Home. Creating a file through the window also creates the first
account. Home shows ordinary accounts and their public private-payment
addresses. Receive draws the QR matrix on a local canvas and copies the
complete address. The pinned Go encoder is used only by the desktop API.

A waiting banner leaves the current screen and keyboard focus in place.
Review opens the oldest request. Plain ETH transfers show decoded amount,
sender, recipient, maximum fee, total and any warnings, with full grouped addresses immediately visible, including for named accounts and contracts. **Show all details** includes fee arithmetic and the signing hash. The account-sharing request shows account ticks and keeps its technical details closed. Contract transactions show their decoded operation fields before approval. Messages and scans retain their full review. Browser approvals show a confirmation and the next step in Chrome. The manual route offers Copy reply. The request ID, rendered review digest and queue ticket bind a
gesture and its countdown to the displayed request. A withdrawn or replaced
request cannot inherit that gesture. Transactions are recorded before release.
History shows locally approved transactions and their recoverable replies.
Chrome reports delivery in the browser wallet.

Settings controls the fee limits and opens the connection panel. The panel
reports the last local relay contact and controls listening and account
consent. Lock closes the socket, drops pending requests and removes account,
QR and review data from the window. Appearance follows the computer by
default. An explicit light or dark choice applies immediately and persists
under the user configuration directory at `StealthVault/appearance`. The
window reads it before first paint, including when locked. Receiving codes
use black modules and a white quiet zone in either theme. Enabling Browser
connection registers the current executable as Chrome's per-user native host
for one wallet extension ID. If setup fails, the status button opens the local setup instructions.
The GitHub Chrome ZIP sets a stable manifest key. Its desktop companion derives the single allowed origin from the same public key. On first unlock with Browser wallet On, registration works in either install order and from any extraction folder. Existing valid registrations take precedence. Each desktop release publishes one Chrome ZIP, with the same numeric version in its filename and manifest. Older folder-derived identities retain separate Chrome storage. Switching deliberately to the normal release from **Set up again → Connect release wallet** resets account grants. A source build knows the unpacked wallet ID for the same checkout. Users can
enter a different ID shown by Chrome. Re-enabling preserves that choice and
repairs the executable path after a move. Switching off or locking closes the
listener. The saved preference and sharing selection survive both operations. Home displays browser-reported balances for shared, enrolled ordinary Sepolia accounts. The account address, Copy, Receive and the two status buttons share a wrapping row. Each Sepolia account shows **$0.00 · Testnet** beneath its name. The reported token quantities appear separately. **More** lists assets with a positive reported amount at the main address or a private address, followed by known one-time private addresses. An all-zero report gets an empty state. Ordinary ETH and USDC amounts use the current wallet RPC report. Other tracked Sepolia tokens use the wallet’s dated portfolio, and private balances use its saved scan. Assets are identified by contract, with raw units for unknown precision. Totals count each reported one-time address once per account. Unknown balances stay unknown. Amounts are advisory and clear on lock, Off or withdrawal of the grant. A heartbeat returns the public private-receiving address for each eligible account with a profile. Registration on Sepolia requires a separate, locally approved transaction.

Settings lists the backup folder name and save day, or the reason a backup needs attention. Its Backup row and the Home reminder open the same detail page. File details reveals the full path. Settings → Backup lets the user choose a folder on this computer, including a mounted drive or an OS-synced folder. Choosing it immediately copies the committed encrypted vault. Automatic updates start enabled, and Back up now also works in manual mode. The destination, last successful save and source/backup digests are local preferences bound to the source vault file. Atomic replacement checks the last backup’s digest. Changes made elsewhere to the destination stop replacement. Desktop saves record the new source digest even with manual backups or a disconnected drive. Reopening then retains the destination and last successful save. Opening a source changed outside the desktop session starts a separate copy to preserve the prior backup. The desktop makes no network connection.

Backup status compares the saved copy’s SHA-256 digest with the last successful backup. It warns if the file is missing, unreadable, oversized or changed. The first check after unlock reads at most 128 MiB. Status polls reuse a digest for up to one minute while file identity, size, modification time and the available change timestamp match. This bounds the delay on filesystems with coarse timestamps. Writes always check the destination independently.

The wider UX proposal includes locked queuing, delivery reports and real-money support. Those flows
require additional vault, installer or protocol work.

The frontend uses TypeScript 5.9.3 and esbuild 0.28.0. Run `make gui-bundle`
from `vault/` after editing TypeScript. `make gui-check` type-checks and
compares the embedded bundle with Git. The window serves exactly one document,
its script and stylesheet, and the local API. The native window test runs the
embedded UI against a disposable vault using each platform's webview.

### 17.5 Packaging

Release Please assigns the desktop and Chrome packages one semantic version.
Merging its release PR tags the release commit, creates a draft GitHub release,
and builds all candidates from that commit. The maintainer verifies and uploads
the release assets before publication. [Release workflow](../README.md#releases)

No arguments (or double-click) opens the GUI; `svault tui`, `svault
sign …` run in the terminal; Chrome runs `svault native-host`.

- **macOS** ships a ZIP containing `StealthVault.app` for macOS 13+. The Tools menu can install a symlink to the bundle executable at `~/.local/bin/svault`. Production builds sign with Developer ID, notarize and staple the app before archiving.
- **Windows** ships a ZIP containing `svault.exe`. A signed build timestamps and verifies its console launcher before embedding it and signs the GUI executable before packaging. Extracting to a user-writable folder lets the first invocation create `svault.com` beside it.
- **Linux** ships a Debian package installing `/usr/bin/svault`, its desktop entry and icon. The package declares the runtime library versions for its GTK 3 and WebKitGTK 4.1 build. A separate reproducible terminal binary runs without the webview. The Debian package is the P12 Linux distribution format.
- **Chrome registration** uses the same per-user manifest installer from `svault browser install [EXTENSION_ID]` and the desktop Browser wallet page. The official package defaults to the GitHub release wallet ID. Custom distributions can explicitly pin their companion’s ID. The CLI takes the listener's exclusive reservation while updating the manifest. The desktop clears account-sharing grants when the wallet ID changes. Windows points the default value of `HKCU\Software\Google\Chrome\NativeMessagingHosts\com.donnywork.stealthvault` to the manifest. macOS and Linux install the file in Chrome’s per-user NativeMessagingHosts directory.
- **Verification** begins with an OS-native candidate and SHA-256 checksums in CI. Production signing and publication use the [packaging guide](../vault/docs/PACKAGING.md). Apple and Windows publisher certificates are outstanding for the first public signed release.

### 17.6 Package layout

```
main.go                 version var + cli.Main(version)
internal/cli/           dispatch, gui_on.go / gui_off.go, console_windows.go
internal/core/          UI-free session: unlock, prepare, approve(review), sign, record
                        (done: P1; approval.go keeps only the terminal prompts)
internal/tui/           today's tui*.go, on core
internal/gui/           Wails shell + JSON API over core (!nogui)
internal/gui/web/       TypeScript sources, api.ts, committed esbuild bundle (go:embed)
internal/nmhost/        native-messaging framing + relay; never imports keystore
internal/ipc/           AF_UNIX listener/dialer; only package importing net
internal/tty/           tty_unix.go, tty_windows.go (CONIN$/CONOUT$, console modes)
internal/vaultlock/     lock_unix.go, lock_windows.go (LockFileEx; CreateFile with
                        FILE_SHARE_DELETE for rename-over; MoveFileEx WRITE_THROUGH)
signer, envelope, keystore, snapshot, stealth, history, config, filecheck   unchanged
```

P3 adds the Windows terminal backend. It opens `CONIN$` and `CONOUT$` on the
attached console, so redirected standard streams can carry envelopes while
the review, password and approval stay on the console. Each prompt flushes
type-ahead before displaying its text. Windows key events feed the shared
line editor with echo disabled for passwords. Paste and path input use the
same 500 ms quiet drain as Unix. Closing the terminal signals a Windows
event to wake a blocked read, drains input and restores both console modes.
The Windows job runs the full Go suite on NTFS, builds both release
variants and exercises the packaged console launcher in a private console.
The desktop release embeds a console executable built for the same CPU.
On first launch it stages the companion beside itself and publishes the
complete file under the same basename with a `.com` extension. The launcher
starts that specific sibling `.exe`, passes through standard streams and
arguments, waits for it, and returns its exit code. With arguments the
desktop process attaches to the parent console for terminal prompts. The
standalone `nogui` executable uses the console subsystem directly.

P4 ports vault storage to Windows. Each owner takes a non-blocking exclusive
`LockFileEx` lock at 1 TiB, beyond the end-of-file probe for the largest
valid snapshot (128 MiB). Readers can copy the encrypted snapshot while
the vault is open. A reader must allow delete sharing for a concurrent
save to succeed. A reader that denies it can finish and close before a
retry. Vault handles include
`FILE_SHARE_DELETE`. Acquisition rejects leaf reparse points and files with
multiple hard links. New files and directories grant access to the current
user through a protected DACL.

During setup, a named Windows kernel mutex reserves the filename. The name
includes a hash of the parent volume and file ID and the folded filename, so
case variants and parent aliases share a reservation across processes.
Output publication reserves its destination the same way. Closing the last
handle releases the name, including after a process exits before its first
save. The Unix reservation in §11 still coordinates users through `/tmp`.

The first save and each output use an exclusive, same-directory
`MoveFileEx` with `MOVEFILE_WRITE_THROUGH`. For a subsequent save, the
vault verifies the original file ID and content digest, then uses
`FileRenameInformationEx` with replace and POSIX flags on a write-through
handle. These flags allow replacement while a reader holds the old snapshot
open. The staged snapshot already holds its own lock. A final flush failure
after publication returns `ErrUncertain` so the caller can reopen and inspect
history. A filesystem that refuses the replacement leaves the old vault locked.

### 17.7 Order of work

1. Extract `internal/core` from `approval.go`/`tui.go`; PTY tests stay green.
2. `cli.Main`, `version` var, `nogui`/GUI build tags, release targets.
3. Port `tty` and `vaultlock` to Windows; add a Windows CI runner.
4. `ipc` + `nmhost` relay + on/off switch, with the TUI as first consumer;
   specify the M3 envelope additions in `docs/ENVELOPE.md`.
5. JSON API over `core` (tested with `httptest`), then the Wails shell and
   TypeScript UI.
6. Packaging, signing, Chrome self-registration.


### First connection and scan limits

A fresh Chrome profile can enroll a desktop account from the welcome screen using its public address. The wallet opens on Ethereum Sepolia. If Chrome grants native messaging before making its API available to the running extension, the wallet offers a one-time restart. The restart remembers only which screen to reopen. Signing, address sharing and viewing-key consent still require their usual actions.

The seven-day cutoff uses the timestamp of the latest block. Log queries begin at the finalized head, where a match can first be accepted. When an endpoint reports an explicit range limit, the scanner uses that size immediately and saves it with the cursor. A quota error stops the request. RPC URLs remain masked whenever Network settings opens.

Home Send and the account-address explorer use Sepolia for a desktop account, including one enrolled before this change.

### One local approval for a private payment

The browser’s **Review payment in StealthVault** action submits the exact unsigned transactions for one Sepolia payment. While approval is pending, the wallet gives the desktop instructions the full footer width, with cancellation and draft editing below. The desktop independently decodes the payer, one-time recipient, amount, asset, recipient ETH funding and combined maximum network fee. It accepts plain ETH and the pinned Sepolia USDC contract, with consecutive nonces and the matching final announcement. A local decision binds all displayed terms and exact signing hashes. The resulting signatures enter encrypted History in one save before the native reply is released.

The desktop shows warnings alongside the payment summary. **Show all details** includes each step’s decoded operation, gas and fee calculations, and signing hash. A change to either safety limit cancels queued payments and individual transactions. The signer checks the reviewed limits again before using a key. The terminal declines grouped requests immediately so the wallet can offer separate approvals.

The wallet verifies every returned signature before broadcasting the first transaction. It rechecks the exact remaining bytes at each step and waits for a successful included receipt, including the expected token or announcement event. A failure, changed nonce, changed fee or changed destination stops progression. The user can inspect the saved hashes and resume through the existing step-specific review. Signed steps live in memory during automatic delivery. Closing the page interrupts delivery. A payment has two or three on-chain transactions and can partially complete. A party holding the signed bytes can independently broadcast them. The desktop has no network connection and makes no assertion about inclusion.

The installed desktop application and Chrome extension use the same shield icon on their entry points. The wallet also displays it on unlock, passkey setup and completed onboarding. User-facing signing and terminal prompts call the extension StealthVault Wallet.

A restrictive RPC endpoint can require thousands of ten-block reads for a seven-day search. Browser and desktop-assisted discovery share a paced log schedule for these narrow ranges. When a provider returns a quota error, the wallet saves one cooldown for discovery across all accounts using that network configuration. It honors a longer provider Retry-After interval, backs off on repeated limits and resumes from the last saved cursor. Signing and payment submission use their normal RPC paths.

For a desktop account with the Sepolia network enabled, the wallet reads the public ETH balance and pinned test USDC balance at the same block through the user’s configured endpoint. Home uses those quantities in the public asset rows and adds each discovered private address once to the displayed Sepolia totals. The public rows can still be shown when the portfolio index has no testnet coverage. A failed public read leaves private-only amounts explicitly labeled. Test ETH and test USDC have a displayed fiat value of zero.

### Recover a desktop submission and verify delivery

Registration, transfers from private addresses, swap approvals and swaps keep a durable sender and nonce. The user can archive a missing transaction after its sender’s finalized nonce has advanced and both hash lookups return no result. The wallet keeps the nonce claim and hash in Activity with an unknown outcome and clears only the corresponding recovery request. A concurrent receipt that settles first takes precedence.

For a token withdrawal the wallet also checks the canonical receipt for a matching Transfer event from the reviewed token, sender, recipient and exact amount. A successful call without that event is marked unverified and never displayed as a confirmed debit.

### Recover a private payment after nonce replacement

For a replaced transaction, the wallet requires a finalized Sepolia transaction count above the saved nonce and both the transaction and receipt lookups must report the original hash missing.

If a mined payment lacks its expected transfer or announcement event, the wallet stops before the next step. A separate archive action verifies the original hash, sender and destination against a successful receipt in a canonical finalized block. It records the missing event and the block number and hash. Activity retains the earlier steps and shows the unresolved outcome for StealthVault, private-key and seed senders. Neither archive action signs, retries or records a successful payment.

The wallet blocks account removal while a private payment or signed vault request is pending. Linked stealth addresses must be removed before their parent. If an earlier version removed a payer, re-add the same address and choose **Reconnect payment** in private Send. This reconnects the journal after checking the original account ID is gone and the active sender, payment and latest recorded hash still match. Resuming remains a separate user action.

### Reconcile interrupted private payments

An included revert stops a payment. Only an explicit retry can request a new nonce, after checking the original hash, sender, destination and canonical finalized receipt again. The next nonce must exceed the original one. A different finalized fee updates the review and stops the retry. If the original succeeded, the wallet verifies the expected events, clears the superseded failure and its fee, and saves the original transaction as confirmed. It stops there, including when a desktop reply is already open. Any subsequent step requires a fresh resume.

**Stop after a revert** and **Check an earlier receipt** lead to **Verify all steps and archive**. The worker binds confirmation to the sender, payment and latest submitted hash. It checks every submitted step, including later transactions that might still be live. Each needs a canonical finalized receipt or proof of replacement. A missing original with a consumed finalized nonce stays unknown. A missing expected event stays unverified. An all-successful payment must be resumed. A changed journal or inconclusive check leaves the pending payment intact. Activity uses the observed outcome of each submitted step and preserves the original hashes, fees and attempts. No archive creates a payment proof.

### Isolate desktop scan progress by owner

Desktop scans keep a separate cursor, pending request and finalized checkpoint for each Sepolia owner. A legacy global checkpoint cannot confirm coverage for any one owner. The first scan after upgrading checks the last seven days again, preserving matches. Restart an older history search from its desired block.

The intermediate #37 build saved unscoped batches under an owner. Chrome validates the old request, discards its ID and resumes from its start cursor. A batch naming a different owner remains invalid. A desktop check-in binds progress to a fingerprint of the public receiving profile. On a new or previously unknown profile the wallet repeats the search, retaining matches and any explicit history start. First pairing also preserves the lower bound of an interrupted seven-day search. For terminal-only exchanges, select **Start a new 7-day scan** or search older history after switching profiles.

### Limit desktop discovery to the selected account

The wallet sends the selected receiving account with each scan request and accepts matches for that account alone. The desktop displays the owner and scans only its profile. Native GUI consent checks the current sharing grant. Upgrade both components together because older desktops reject the new field.

### Report private balance freshness independently

A repeated announcement refreshes the address’s balances without duplicating the event. An opted-in browser scanner checks at most one address per idle scan, choosing the oldest balance at least five minutes old. A successful read records a separate timestamp. Chrome and compatible desktops display it independently of the announcement block and wallet check-in.

### Verify release provenance and historical Chrome upgrades

The release wallet takes its version from the desktop release manifest or an explicit build version. CI checks the source revision, rebuilds the ZIP and compares hashes on the same runner. Chromium loads the checksum-pinned 0.1.0 and 0.1.1 assets in disposable profiles. Of these two releases, only 0.1.1 has the stable Chrome ID for an in-place update.

`make extension-ci` runs the same package and pairing checks locally. The 0.1.1 test waits for the welcome screen before creating the disposable wallet. If the old worker reports a blocked privacy database reset, the test retries only the initial setup request once with the same ID. Both attempts share a ten-second deadline. Credential creation, account setup, upgrade and unlock run once. Other errors and persistent blocks fail the check.

### Publish Sepolia prereleases

The release PR merge authorizes the matching testnet release. Release Please creates a tagged draft. The Release workflow waits for the desktop matrix and Chrome job, then consumes only artifacts from that run. The release commit, manifest version, tag and prerelease target must agree. The publisher verifies the platform checksums, wallet identity and source notice, and uploads five packages and one combined checksum list. It verifies the complete set of remote digests before publishing. A retry preserves identical uploads and stops on unexpected or conflicting files.

A separate job proposes the website update using the published date and verified hashes. The maintainer merges that PR. Production releases remain drafts for signing and explicit approval.
