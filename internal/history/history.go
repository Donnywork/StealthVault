// Package history stores a vault's offline signing records. SQLite sees only
// row numbers and authenticated ciphertext, including in its rollback journal.
package history

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/filecheck"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/ethereum/go-ethereum/common"
	_ "github.com/ncruces/go-sqlite3/driver"
	"golang.org/x/sys/unix"
)

const FileName = filecheck.HistoryFile
const PageSize = 10
const owner = "LocalVault signing history v1"
const schema = `CREATE TABLE signed (id INTEGER PRIMARY KEY, payload BLOB NOT NULL) STRICT`

type Entry struct {
	ID                int64 `json:"-"`
	SignedAt          time.Time
	Request           json.RawMessage
	Limits            signer.Limits
	Response          json.RawMessage // exact JSON delivered to WalletChan
	Kind              string          `json:"kind,omitempty"`
	Owner             *common.Address `json:"owner,omitempty"`
	OwnedDestination  bool            `json:"ownedDestination,omitempty"`
	SpecialGasCeiling uint64          `json:"specialGasCeiling,omitempty"`
	Review            signer.Review   `json:"-"`
	Hash              string          `json:"-"`
	RequestID         string          `json:"-"`
}

// Reconstruct the displayed fields from the transaction and the limits that
// were in force at signing, then verify the response as WalletChan would.
func (e *Entry) decode() error {
	resp, err := envelope.ParseResponse(e.Response)
	if err != nil {
		return err
	}
	req, err := envelope.ParseRequest(e.Request)
	if err != nil {
		return err
	}
	if e.Limits.MaxFeePerGas == nil {
		return errors.New("incomplete history record")
	}
	r, err := signer.RecordedReview(req, e.Limits, e.SpecialGasCeiling, e.OwnedDestination)
	if err != nil {
		return err
	}
	if r.Owner != nil {
		if e.Kind != "stealth" || e.Owner == nil || *e.Owner != *r.Owner {
			return errors.New("inconsistent stealth owner in signing history")
		}
	} else if e.Kind != "" || e.Owner != nil {
		return errors.New("unexpected stealth owner in signing history")
	}
	if _, err := signer.VerifyResponse(req, resp); err != nil {
		return err
	}
	e.Review, e.Hash, e.RequestID = r, resp.Result.Hash.String(), req.ID
	return nil
}

type Store struct {
	db   *sql.DB
	aead cipher.AEAD
	head Head
	save func(Head) error
}

// Head identifies the last committed record. The vault authenticates this
// independently of SQLite so a missing database or deleted suffix is detectable.
type Head struct {
	Count  int64
	Digest [sha256.Size]byte
}

type Binding struct {
	Expected *Head // nil for v2 vaults written before checkpoints existed
	Owns     func(common.Address) bool
	Save     func(Head) error
}

var (
	errNoSchema              = errors.New("uninitialized signing history database")
	ErrCommitUnconfirmed     = errors.New("could not confirm the signing history commit")
	ErrCheckpointUnconfirmed = errors.New("signature recorded, but vault checkpoint not confirmed")
)

// CheckFile checks the public sidecar before a backup or a signing approval.
// Its contents and checkpoint can only be authenticated with the unlocked vault.
func CheckFile(dir string, expected *Head) (bool, error) {
	path := filepath.Join(dir, FileName)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if expected != nil && expected.Count != 0 {
			return false, errors.New("signing history is missing; restore the matching history.sqlite")
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return false, fmt.Errorf("%s must be a regular file with owner-only permissions", path)
	}
	if err := unix.Faccessat(unix.AT_FDCWD, path, unix.R_OK|unix.W_OK, unix.AT_EACCESS); err != nil {
		return false, fmt.Errorf("cannot access %q: %w", path, err)
	}
	return true, nil
}

// Open is called under the vault lock. Browsing an unused vault returns nil
// without creating a database. A failed first write can leave an empty file.
func Open(dir string, key []byte, create bool, binding Binding) (*Store, error) {
	path := filepath.Join(dir, FileName)
	exists, err := CheckFile(dir, binding.Expected)
	if err != nil {
		return nil, err
	}
	if !exists {
		if !create {
			return nil, nil
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			return nil, err
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	db, err := openDatabase(path)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, aead: aead}
	emptyOK := binding.Expected == nil || binding.Expected.Count == 0
	if err := s.checkOwner(create && emptyOK); err != nil {
		db.Close()
		if !create && emptyOK && errors.Is(err, errNoSchema) {
			return nil, nil // first initialization was interrupted before schema commit
		}
		return nil, err
	}
	if err := s.checkHead(binding); err != nil {
		db.Close()
		return nil, err
	}
	if create {
		s.save = binding.Save
	}
	return s, nil
}

func openDatabase(path string) (*sql.DB, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// Even browsing may need SQLite to roll back a hot journal after a crash.
	// mode=rw never creates a missing file. Creation is handled exclusively above.
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=rw&_pragma=busy_timeout(2000)&_pragma=trusted_schema(OFF)&_pragma=synchronous(EXTRA)"}
	db, err := sql.Open("sqlite3", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// CheckPublic validates the schema before a locked CLI asks for approval.
// An absent or uninitialized database is valid before the first signature.
func CheckPublic(dir string) error {
	exists, err := CheckFile(dir, nil)
	if err != nil || !exists {
		return err
	}
	db, err := openDatabase(filepath.Join(dir, FileName))
	if err != nil {
		return err
	}
	_, err = readOwnerRecord(db)
	if errors.Is(err, errNoSchema) {
		err = nil
	}
	return errors.Join(err, db.Close())
}

func (s *Store) Close() error { return s.db.Close() }

// Snapshot materializes committed pages, including any in a WAL, into a
// standalone SQLite file in the caller's private temporary directory.
func (s *Store) Snapshot(dest string) error {
	_, err := s.db.Exec(`VACUUM main INTO ?`, dest)
	return err
}

// Read the public schema and encrypted owner record together in the unlocked
// transaction or directly from the existing database during CLI preflight.
func readOwnerRecord(db interface{ QueryRow(string, ...any) *sql.Row }) ([]byte, error) {
	var objects int
	var definition string
	if err := db.QueryRow(`SELECT count(*), coalesce(min(sql),'') FROM sqlite_schema`).Scan(&objects, &definition); err != nil {
		return nil, err
	}
	if objects == 0 {
		return nil, errNoSchema
	}
	if objects != 1 || definition != schema {
		return nil, errors.New("unrecognized history database schema")
	}
	var blob []byte
	// The encrypted marker includes the 12-byte GCM nonce and 16-byte tag.
	err := db.QueryRow(`SELECT payload FROM signed WHERE id=0 AND length(payload)=?`, len(owner)+12+16).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("missing or damaged signing history owner record")
	}
	return blob, err
}

// Row zero authenticates the vault even before appending to an existing DB.
// Create schema and owner together, so an interrupted setup is retryable.
func (s *Store) checkOwner(create bool) error {
	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: !create})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	blob, err := readOwnerRecord(tx)
	if create && errors.Is(err, errNoSchema) {
		if _, err := tx.Exec(schema); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO signed VALUES (0, ?)`, s.seal(0, []byte(owner))); err != nil {
			return err
		}
	} else {
		if err != nil {
			return err
		}
		plain, err := s.unseal(0, blob)
		if err != nil || !bytes.Equal(plain, []byte(owner)) {
			return errors.New("history belongs to another vault or is damaged")
		}
	}
	return tx.Commit()
}

func (s *Store) seal(id int64, data []byte) []byte {
	return s.aead.Seal(nil, nil, data, binary.BigEndian.AppendUint64(nil, uint64(id)))
}

func (s *Store) unseal(id int64, blob []byte) ([]byte, error) {
	return s.aead.Open(nil, nil, blob, binary.BigEndian.AppendUint64(nil, uint64(id)))
}

func (s *Store) headAt(id int64) (Head, error) {
	if id == 0 {
		return Head{}, nil
	}
	var blob []byte
	err := s.db.QueryRow(`SELECT substr(payload,1,?) FROM signed WHERE id=?`, 3*envelope.MaxSize, id).Scan(&blob)
	return Head{Count: id, Digest: sha256.Sum256(blob)}, err
}

func (s *Store) checkHead(b Binding) error {
	var count, first, last int64
	if err := s.db.QueryRow(`SELECT (SELECT count(*) FROM signed), (SELECT min(id) FROM signed), (SELECT max(id) FROM signed)`).Scan(&count, &first, &last); err != nil {
		return err
	}
	if first != 0 || count-1 != last {
		return errors.New("signing history is missing records or has invalid row numbers")
	}
	var err error
	s.head, err = s.headAt(last)
	if err != nil {
		return err
	}
	if b.Expected != nil {
		if last < b.Expected.Count || last-b.Expected.Count > 1 {
			return errors.New("signing history length does not match the vault checkpoint")
		}
		prefix, err := s.headAt(b.Expected.Count)
		if err != nil || prefix != *b.Expected {
			return errors.New("signing history does not match the vault checkpoint")
		}
		if last == prefix.Count {
			return nil
		}
	}
	// Upgrade pre-checkpoint history only after authenticating its contents.
	// A tracked DB can be exactly one row ahead after a committed SQLite write
	// interrupted before the vault rename. Verify it before advancing the head.
	if _, err := s.Verify(b.Owns); err != nil {
		return err
	}
	return b.Save(s.head)
}

func (s *Store) Verify(owns func(common.Address) bool) (int, error) {
	var n int
	var before int64
	for {
		page, err := s.Page(before)
		if err != nil {
			return 0, err
		}
		for _, e := range page {
			owner := e.Review.From
			if e.Owner != nil {
				owner = *e.Owner
			}
			if !owns(owner) {
				return 0, fmt.Errorf("history entry %d has a sender missing from this vault", e.ID)
			}
		}
		n += len(page)
		if len(page) <= PageSize {
			return n, nil
		}
		before = page[len(page)-1].ID
	}
}

func (s *Store) Append(entry Entry) error {
	if s.save == nil {
		return errors.New("signing history must be reopened for append")
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	if err := tx.QueryRow(`SELECT max(id)+1 FROM signed`).Scan(&id); err != nil {
		return err
	}
	if id-1 != s.head.Count {
		return errors.New("signing history changed since it was opened")
	}
	blob := s.seal(id, data)
	if _, err := tx.Exec(`INSERT INTO signed(id,payload) VALUES (?,?)`, id, blob); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		s.save = nil // an uncertain outcome must be reconciled on reopen
		return fmt.Errorf("%w: %w", ErrCommitUnconfirmed, err)
	}
	s.head = Head{Count: id, Digest: sha256.Sum256(blob)}
	if err := s.save(s.head); err != nil {
		s.save = nil
		return fmt.Errorf("%w: %w", ErrCheckpointUnconfirmed, err)
	}
	return nil
}

// Page returns newest first. An exclusive cursor of zero starts at the newest.
func (s *Store) Page(before int64) ([]Entry, error) {
	query := `SELECT id, substr(payload,1,?) FROM signed WHERE id>0`
	args := []any{3 * envelope.MaxSize}
	if before != 0 {
		query += ` AND id<?`
		args = append(args, before)
	}
	rows, err := s.db.Query(query+` ORDER BY id DESC LIMIT ?`, append(args, PageSize+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []Entry
	for rows.Next() {
		var e Entry
		var blob []byte
		if err := rows.Scan(&e.ID, &blob); err != nil {
			return nil, err
		}
		data, err := s.unseal(e.ID, blob)
		if err != nil {
			return nil, fmt.Errorf("cannot authenticate history entry %d", e.ID)
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		if err := e.decode(); err != nil {
			return nil, fmt.Errorf("history entry %d: %w", e.ID, err)
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}
