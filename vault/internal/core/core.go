// Package core is the signing session shared by every front end: the CLI and
// TUI today, the GUI and the browser link later. It holds no terminal or
// window code. A front end shows Review, asks the user, and passes the
// approved review's digest back; core signs only a request whose review
// matches, and records each signature before releasing it.
package core

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/history"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/Donnywork/localvault/internal/vaultlock"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
)

// ErrRejected marks outcomes that produced no signature on purpose.
var ErrRejected = errors.New("rejected")

// ErrNotApproved means Sign was called without an approval of the review
// that core produced for this request.
var ErrNotApproved = errors.New("approval does not match the review shown")

// ErrQuoteExpired means the swap deadline passed before signing.
var ErrQuoteExpired = errors.New("swap quote expired; get a new quote in StealthVault Wallet")

// Session owns at most one unlocked vault.
type Session struct {
	Store *keystore.Store
	Vault *keystore.Vault // nil while locked
}

// Unlock takes the vault lock and opens the vault with open, which asks for
// the password. A missing vault file is created and saved empty.
func (s *Session) Unlock(open func(*keystore.Locked) (*keystore.Vault, error)) error {
	if s.Vault != nil {
		return nil
	}
	l, err := s.Store.Acquire(true)
	if err != nil {
		return err
	}
	defer l.Close()
	v, err := open(l)
	if err != nil {
		return err
	}
	if err := v.SaveIfNew(); err != nil {
		v.Close()
		return err
	}
	s.Vault = v
	s.Store.File = v.Path()
	return nil
}

// Lock closes the unlocked vault, if any.
func (s *Session) Lock() {
	if s.Vault != nil {
		s.Vault.Close()
		s.Vault = nil
	}
}

// ForcesLock reports errors after which the session must lock: the vault
// file was replaced, or a save may or may not have reached the disk.
func ForcesLock(err error) bool {
	return errors.Is(err, vaultlock.ErrUncertain) || errors.Is(err, vaultlock.ErrChanged)
}

// Digest identifies a review text. Front ends return it with an approval.
func Digest(review string) [32]byte {
	return sha256.Sum256([]byte(review))
}

// approval binds the user's approval to one review text.
type approval struct {
	id, review string
	approved   bool
}

// ID is the request ID shown in the review.
func (a *approval) ID() string { return a.id }

// Review is the text to show the user, built only from decoded values.
func (a *approval) Review() string { return a.review }

// Digest is Digest(Review()).
func (a *approval) Digest() [32]byte { return Digest(a.review) }

// Approve records that the user approved the review with this ID and digest.
func (a *approval) Approve(id string, digest [32]byte) error {
	if id != a.id || digest != a.Digest() {
		return ErrNotApproved
	}
	a.approved = true
	return nil
}

// Pending is a decoded transaction request waiting for approval.
type Pending struct {
	approval
	Request  *envelope.Request
	Prepared *signer.Prepared
	vault    *keystore.Vault
}

// Prepare decodes req under the vault's limits and checks that the vault
// holds the signing key. A request that breaks the policy is still returned
// so its review can be shown; Ready reports the refusal.
func Prepare(v *keystore.Vault, req *envelope.Request) (*Pending, error) {
	p, err := signer.Prepare(req, v.Limits())
	if err != nil {
		return nil, err
	}
	if p.RequiresProfile() && p.Refused() == nil {
		if err := p.CheckProfile(VaultProfiles{v}); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrRejected, err)
		}
	}
	if p.Stealth == nil && !v.Has(p.From) {
		return nil, fmt.Errorf("%w: %w: %s", ErrRejected, keystore.ErrNotFound, p.From.Hex())
	}
	review := fmt.Sprintf("Request id: %s\n%s", p.ID, p.Review.Format())
	return &Pending{approval: approval{id: p.ID, review: review}, Request: req, Prepared: p, vault: v}, nil
}

// Ready reports why the request cannot be approved: a policy refusal, an
// expired quote, or a vault that could not record the signature. Show the
// review before calling it, so the user can see what was refused.
func (p *Pending) Ready() error {
	if err := p.Prepared.Refused(); err != nil {
		return err
	}
	if err := checkExpiry(p.Prepared); err != nil {
		return err
	}
	if err := p.vault.CheckSave(); err != nil {
		return fmt.Errorf("cannot save Transaction history: %w", err)
	}
	return nil
}

func checkExpiry(p *signer.Prepared) error {
	if s := p.Review.Swap; s != nil && s.Deadline != 0 && time.Now().Unix() >= s.Deadline {
		return ErrQuoteExpired
	}
	return nil
}

// Sign signs an approved request. Call Record before releasing the response.
func (p *Pending) Sign() (*envelope.Response, error) {
	if !p.approved {
		return nil, ErrNotApproved
	}
	if !p.Prepared.Review.Limits.Equal(p.vault.Limits()) {
		return nil, fmt.Errorf("%w: fee safety limits changed. Review the transaction again", ErrRejected)
	}
	var key *ecdsa.PrivateKey
	var err error
	if p.Prepared.Stealth != nil {
		key, err = p.vault.StealthKey(*p.Prepared.Review.Owner, p.Prepared.Stealth.EphemeralPubKey, p.Prepared.From)
	} else {
		key, err = p.vault.Key(p.Prepared.From)
	}
	if errors.Is(err, keystore.ErrNotFound) {
		return nil, fmt.Errorf("%w: %w", ErrRejected, err)
	}
	if err != nil {
		return nil, err
	}
	defer keystore.Wipe(key)
	if err := checkExpiry(p.Prepared); err != nil {
		return nil, err
	}
	return signer.Sign(p.Prepared, key)
}

// Record saves the signed response in Transaction history and returns the
// publishable bytes and the history ID. It returns no bytes unless the
// record was saved.
func (p *Pending) Record(resp *envelope.Response) ([]byte, int64, error) {
	entry, out, err := p.signedEntry(resp)
	if err != nil {
		return nil, 0, err
	}
	id, err := p.vault.Append(entry)
	if errors.Is(err, vaultlock.ErrUncertain) {
		return nil, 0, fmt.Errorf("signed request %s (transaction %s): %w. Reopen Transaction history before signing again", resp.ID, resp.Result.Hash, err)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("cannot save Transaction history: %w", err)
	}
	return out, id, nil
}

func (p *Pending) signedEntry(resp *envelope.Response) (history.Entry, []byte, error) {
	out, err := envelope.Encode(resp)
	if err != nil {
		return history.Entry{}, nil, err
	}
	in, err := envelope.Encode(p.Request)
	if err != nil {
		return history.Entry{}, nil, err
	}
	review := p.Prepared.Review
	entry := history.Entry{SignedAt: time.Now().UTC(), Request: in, Limits: review.Limits, Response: out, SpecialGasCeiling: review.SpecialGasCeiling}
	if review.Owner != nil {
		entry.Kind = "stealth"
		entry.Owner = review.Owner
		entry.OwnedDestination = review.OwnedDestination
	}
	return entry, out, nil
}

// VaultProfiles lets signer check stealth senders against the vault's profiles.
type VaultProfiles struct{ *keystore.Vault }

func (v VaultProfiles) VerifyStealthSender(owner common.Address, ephemeral []byte, expected common.Address) error {
	key, err := v.StealthKey(owner, ephemeral, expected)
	if err == nil {
		keystore.Wipe(key)
	}
	return err
}

// MessageKeys derives the stealth key that signs a personal message.
type MessageKeys interface {
	StealthKey(owner common.Address, ephemeral []byte, expected common.Address) (*ecdsa.PrivateKey, error)
}

// PendingMessage is an EIP-191 personal message waiting for approval.
type PendingMessage struct {
	approval
	Message *envelope.PersonalMessage
	keys    MessageKeys
}

// PrepareMessage checks that keys can sign m and builds its review.
func PrepareMessage(keys MessageKeys, m *envelope.PersonalMessage) (*PendingMessage, error) {
	key, err := keys.StealthKey(common.HexToAddress(m.Owner), m.Ephemeral, common.HexToAddress(m.From))
	if err != nil {
		return nil, err
	}
	keystore.Wipe(key)
	return &PendingMessage{approval: approval{id: m.ID, review: MessageReview(m)}, Message: m, keys: keys}, nil
}

// MessageReview renders m with every line quoted, so control characters in
// the message cannot reach the screen.
func MessageReview(m *envelope.PersonalMessage) string {
	lines := strings.Split(string(m.Text), "\n")
	for i, line := range lines {
		lines[i] = strconv.QuoteToASCII(line)
	}
	return fmt.Sprintf("\nPersonal message (EIP-191)\nFrom     %s\nOwner    %s\n\nMessage (%d bytes)\n  %s\n\nThis signature can be verified on any chain. Check the site and every line before approving.\n", m.From, m.Owner, len(m.Text), strings.Join(lines, "\n  "))
}

// Sign signs an approved message and returns the response envelope.
// Personal messages are not recorded in Transaction history.
func (p *PendingMessage) Sign() ([]byte, error) {
	if !p.approved {
		return nil, ErrNotApproved
	}
	m := p.Message
	from := common.HexToAddress(m.From)
	key, err := p.keys.StealthKey(common.HexToAddress(m.Owner), m.Ephemeral, from)
	if err != nil {
		return nil, err
	}
	defer keystore.Wipe(key)
	digest := crypto.Keccak256([]byte(fmt.Sprintf("\x19Ethereum Signed Message:\n%d", len(m.Text))), m.Text)
	sig, err := crypto.Sign(digest, key)
	if err != nil {
		return nil, err
	}
	pub, err := crypto.SigToPub(digest, sig)
	if err != nil || crypto.PubkeyToAddress(*pub) != from {
		return nil, errors.New("signature self-check failed")
	}
	sig[64] += 27
	return json.Marshal(map[string]any{"v": 1, "id": m.ID, "result": map[string]string{"signature": hexutil.Encode(sig)}})
}
