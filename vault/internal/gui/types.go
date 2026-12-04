package gui

import "github.com/Donnywork/localvault/internal/nmhost"

// JSON bodies used by the desktop UI in web/api.ts.

// Error is the body of every non-200 response.
type Error struct {
	Error string `json:"error"`
}

type Status struct {
	Backup            *BackupStatus             `json:"backup,omitempty"`
	MinPasswordLength int                       `json:"minPasswordLength"`
	Vault             string                    `json:"vault"`
	Unlocked          bool                      `json:"unlocked"`
	Accounts          int                       `json:"accounts"`
	Pending           int                       `json:"pending"`
	Listening         bool                      `json:"listening"`
	ExtensionID       string                    `json:"extensionId,omitempty"`
	Missing           bool                      `json:"missing"`
	LastContact       string                    `json:"lastContact,omitempty"`
	Sharing           bool                      `json:"sharing"`
	BrowserOff        bool                      `json:"browserOff"`
	SetupError        string                    `json:"setupError,omitempty"`
	SharedAccounts    []string                  `json:"sharedAccounts,omitempty"`
	Balances          map[string]AccountBalance `json:"balances,omitempty"`
	AccountsToAdd     []string                  `json:"accountsToAdd,omitempty"`
	ConfirmedAccounts []string                  `json:"confirmedAccounts,omitempty"`
}

// Unlock opens the vault. Confirm is required only to create a new vault.
type Unlock struct {
	Password     string `json:"password"`
	Confirm      string `json:"confirm,omitempty"`
	FirstAccount bool   `json:"firstAccount,omitempty"`
}

type Accounts struct {
	Accounts []string `json:"accounts"`
}

type Profiles struct {
	Profiles map[string]string `json:"profiles"`
}

type NewAccount struct {
	Address string `json:"address"`
}

// Request is a pending request. Review is the exact text to show; Digest is
// its SHA-256 in hex and must be sent back with the approval.
type Request struct {
	Ticket   uint64         `json:"ticket"`
	Browser  bool           `json:"browser"`
	ID       string         `json:"id"`
	Kind     string         `json:"kind"` // transaction, message, accounts or scan
	Review   string         `json:"review"`
	Digest   string         `json:"digest"`
	Viewing  []ReviewDetail `json:"viewing,omitempty"`
	Transfer *Transfer      `json:"transfer,omitempty"`
	Accounts []string       `json:"accounts,omitempty"`
}

// Transfer contains amounts and details decoded by the signer from the exact request.
type Transfer struct {
	Amount    string         `json:"amount"`
	From      string         `json:"from"`
	To        string         `json:"to"`
	Fee       string         `json:"fee"`
	Total     string         `json:"total"`
	Contract  bool           `json:"contract"`
	Operation []ReviewDetail `json:"operation,omitempty"`
	Money     []ReviewDetail `json:"money"`
	Technical []ReviewDetail `json:"technical"`
	Warnings  []string       `json:"warnings,omitempty"`
}
type ReviewDetail struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Hint  string `json:"hint,omitempty"`
}

type ReceiveCode struct {
	Address string   `json:"address"`
	Rows    []string `json:"rows"`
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
	Ticket   uint64    `json:"ticket,omitempty"`
	ID       string    `json:"id"`
	Digest   string    `json:"digest"`
	Accounts *[]string `json:"accounts,omitempty"`
}

type Reject struct {
	Ticket uint64 `json:"ticket,omitempty"`
	ID     string `json:"id"`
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
	MaxGasText                  string `json:"maxGasText"`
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

type AccountBalance struct {
	Holdings *nmhost.AccountHoldings `json:"holdings,omitempty"`
	ETH      string                  `json:"ethWei"`
	USDC     string                  `json:"usdcUnits"`
	Seen     string                  `json:"seen"`
}
