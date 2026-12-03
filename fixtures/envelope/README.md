# Envelope fixtures

Request/response vectors shared by the Go tests in `vault/` and the
TypeScript tests in `walletchan/`. A change to the wire format updates these
files, `vault/docs/ENVELOPE.md`, and both test suites in one PR.

Each file holds one compact, single-line envelope. Names are
`<method>.request.json`, `<method>.response.json` and
`error-<code>.response.json` (one per error code in ENVELOPE.md).
`vault/internal/envelope/fixtures_test.go` checks them.

Never put real keys or mainnet data here.
