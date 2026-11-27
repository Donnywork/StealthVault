# LocalVault

LocalVault is the offline Go signer for plain Sepolia ETH transfers. Build the
CLI with `go build -o localvault .` and run `go test ./...` from this directory.
`go run ./cmd/lvtool` provides the request and verification helper's usage.

- `main.go` owns CLI commands. `internal/envelope` parses wire data,
  `internal/signer` checks policy and signs, and `internal/tty` handles review
  and approval. `internal/keystore` and `internal/config` own local storage.
- Derive the review from the bytes being signed. Keep each approval in the
  vault and RPC access in WalletChan. The dependency test checks this boundary.
- When changing the wire format, check WalletChan's `chrome/localVault`
  implementation against the [envelope specification](docs/ENVELOPE.md).
- The [README](README.md) identifies the accepted milestones, current interface
  and next step. Keep CLI, TUI and any later transports on the same signing core.
