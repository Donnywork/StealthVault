# Envelope fixtures

Request/response vectors shared by the Go tests in `vault/` and the
TypeScript tests in `walletchan/`. A change to the wire format updates these
files, `vault/docs/ENVELOPE.md`, and both test suites in one PR.

Each file holds one compact, single-line envelope. Names are
`<method>.request.json`, `<method>.response.json` and
`error-<code>.response.json` (one per error code in ENVELOPE.md).
`vault/internal/envelope/fixtures_test.go` checks them.

`walletBalances.request.json` is a display-only native report with exact ETH and USDC base-unit amounts. The native host and extension transport tests both consume it.

`walletBalances-holdings.request.json` adds a portfolio token and one private scan match. The wallet sender, native receiver and desktop holdings tests share this vector.

Never put real keys or mainnet data here.

`stealthScan-owner.request.json` binds discovery to a single receiving account.
