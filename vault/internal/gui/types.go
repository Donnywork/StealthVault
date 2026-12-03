package gui

// JSON bodies of the API. The TypeScript mirror (api.ts) arrives with the UI
// in ROADMAP P10.

// Error is the body of every non-200 response.
type Error struct {
	Error string `json:"error"`
}

type Status struct {
	Vault    string `json:"vault"`
	Unlocked bool   `json:"unlocked"`
	Accounts int    `json:"accounts"`
	Pending  int    `json:"pending"`
}

// Unlock opens the vault. Confirm is required only to create a new vault.
type Unlock struct {
	Password string `json:"password"`
	Confirm  string `json:"confirm,omitempty"`
}

type Accounts struct {
	Accounts []string `json:"accounts"`
}

type NewAccount struct {
	Address string `json:"address"`
}

// Request is a pending request. Review is the exact text to show; Digest is
// its SHA-256 in hex and must be sent back with the approval.
type Request struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // "transaction" or "message"
	Review string `json:"review"`
	Digest string `json:"digest"`
}

type Requests struct {
	Requests []Request `json:"requests"`
}

// Submitted answers POST /api/requests. A refused request is shown with the
// reason and is not queued.
type Submitted struct {
	Request Request `json:"request"`
	Refused string  `json:"refused,omitempty"`
}

type Approve struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
}

type Reject struct {
	ID string `json:"id"`
}

// Signed carries the response envelope; HistoryID is zero for messages.
type Signed struct {
	Response  string `json:"response"`
	HistoryID int64  `json:"historyId,omitempty"`
}

type History struct {
	Entries []HistoryEntry `json:"entries"`
	More    bool           `json:"more"`
}

type HistoryEntry struct {
	ID        int64  `json:"id"`
	SignedAt  string `json:"signedAt"`
	Summary   string `json:"summary"`
	Nonce     uint64 `json:"nonce"`
	From      string `json:"from"`
	To        string `json:"to"`
	Hash      string `json:"hash"`
	RequestID string `json:"requestId"`
	Review    string `json:"review"`
	Response  string `json:"response"`
}

type Settings struct {
	MaxGas                      uint64 `json:"maxGas"`
	MaxFeePerGasGwei            string `json:"maxFeePerGasGwei"`
	RecommendedMaxGas           uint64 `json:"recommendedMaxGas"`
	RecommendedMaxFeePerGasGwei string `json:"recommendedMaxFeePerGasGwei"`
}

// SetLimit changes maxGas or maxFeePerGasGwei.
type SetLimit struct {
	Key   string `json:"key"`
	Value uint64 `json:"value"`
}
