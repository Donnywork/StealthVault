# StealthVault

StealthVault is the offline Go signer for Sepolia ETH transfers and SA1 stealth profiles. Stealth gas ceilings (`internal/signer/gas_policy.go`) are measured on Sepolia: from `walletchan/`, run `node --env-file=.env.local apps/extension/scripts/sa1-spike.mjs simulate > gas.json`, then `node apps/extension/scripts/sa1-gas-policy.mjs gas.json --write`. Build both
tools with `make build` or `make build OUT_DIR=path`. Run `make fmt` to format and `make check`
to run the same checks as CI from this directory.
`go run ./cmd/lvtool` provides the request and verification helper's usage.

- Within `internal/cli`, `help.go` lists CLI commands and their entry points in `cli.go`, `history_clear.go`, `tui.go` and `limits.go`. `internal/envelope` parses wire data,
  `internal/signer` checks policy and signs, and `internal/tty` handles review
  and approval. `internal/core` owns the unlock, prepare, approve, sign and record
  sequence for every front end; `approval.go` adds the terminal review and
  typed-code prompt for `sign` and the `tui*.go` menu. `limits.go` explains and changes the gas and fee limits. `internal/keystore`, `internal/snapshot` and `internal/vaultlock` own vault storage. `internal/config` validates both stored limits.
- Derive the review from the bytes being signed. Keep each approval in the
  vault and RPC access in WalletChan. The dependency test checks this boundary.
- When changing the wire format, check WalletChan's `chrome/localVault`
  implementation against the [envelope specification](docs/ENVELOPE.md).
- `make test` includes the Python PTY suite for terminal input and signing-session behavior.
- Keep CLI, TUI and later transports on the same signing core. The
  [README](README.md) describes the current interface and file formats.
