package keystore

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Donnywork/localvault/internal/bundle"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/history"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func testSigningRecord(t *testing.T, v *Vault, from common.Address) history.Entry {
	t.Helper()
	raw, err := signer.EncodeUnsigned(types.NewTx(&types.DynamicFeeTx{ChainID: big.NewInt(signer.SepoliaChainID), Gas: 21000, To: &from, GasFeeCap: big.NewInt(100), GasTipCap: big.NewInt(1)}))
	if err != nil {
		t.Fatal(err)
	}
	req := &envelope.Request{V: 1, ID: "test", Method: envelope.MethodSignTransaction, Params: &envelope.SignTransactionParams{ChainID: signer.SepoliaChainID, From: from.Hex(), Tx: raw}}
	lim := signer.DefaultLimits()
	p, err := signer.Prepare(req, lim)
	if err != nil {
		t.Fatal(err)
	}
	k, err := v.Key(from)
	if err != nil {
		t.Fatal(err)
	}
	defer Wipe(k)
	resp, err := signer.Sign(p, k)
	if err != nil {
		t.Fatal(err)
	}
	in, err := envelope.Encode(req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := envelope.Encode(resp)
	if err != nil {
		t.Fatal(err)
	}
	return history.Entry{SignedAt: time.Now().UTC(), Request: in, Response: out, Limits: lim}
}

func openTestVault(t *testing.T) (*Store, *Vault) {
	t.Helper()
	st, _ := newVault(t, 1)
	v, err := st.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(v.Close)
	return st, v
}

func appendRecords(t *testing.T, v *Vault, entry history.Entry, n int) {
	t.Helper()
	h, err := v.History(true)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	for range n {
		if err := h.Append(entry); err != nil {
			t.Fatal(err)
		}
	}
}

func TestArchiveChecksSourcePermissionsAndPreservesUserSymlinks(t *testing.T) {
	st, v := openTestVault(t)
	config := filepath.Join(st.Dir, "config.json")
	if err := os.WriteFile(config, []byte(`{"maxGas":200000}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(config, 0620); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "backup")
	if _, err := v.Backup(archive, pw); err == nil || !strings.Contains(err.Error(), "writable by other users") {
		t.Fatal(err)
	}
	if _, err := os.Stat(archive); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(st.Path(), config); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Backup(archive, pw); err == nil {
		t.Fatal("accepted an internal symlink")
	}
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Backup(archive, pw); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{archive: true, st.Path(): false} {
		link := filepath.Join(t.TempDir(), "trusted-link")
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
		if got, err := IsArchive(link); err != nil || got != want {
			t.Fatal(got, err)
		}
		if want {
			if _, err := ReadArchive(link, pw, ""); err != nil {
				t.Fatal(err)
			}
		} else {
			keys, err := ReadBackup(link, pw)
			if err != nil || len(keys) != 1 {
				t.Fatal(err)
			}
			Wipe(keys[0])
		}
	}
}

func TestV3DeclaredAddress(t *testing.T) {
	_, v := openTestVault(t)
	addr := v.Accounts()[0]
	data, err := v.Export(addr, FormatV3, pw)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	for _, decl := range []string{`"0000000000000000000000000000000000000000"`, `"broken"`, `null`, ""} {
		if decl == "" {
			delete(fields, "address")
		} else {
			fields["address"] = json.RawMessage(decl)
		}
		data, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "v3.json")
		if err := WriteNewFile(path, data); err != nil {
			t.Fatal(err)
		}
		keys, err := ReadBackup(path, pw)
		if decl == "" {
			if err != nil || len(keys) != 1 {
				t.Fatal(err)
			}
			Wipe(keys[0])
		} else if err == nil || keys != nil {
			t.Fatal("accepted invalid declared address", decl)
		}
	}
}

func TestMissingHistoryAndDeletedRows(t *testing.T) {
	for _, loss := range []string{"file", "middle", "last"} {
		t.Run(loss, func(t *testing.T) {
			st, v := openTestVault(t)
			appendRecords(t, v, testSigningRecord(t, v, v.Accounts()[0]), 3)
			path := filepath.Join(st.Dir, history.FileName)
			if loss == "file" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				for _, check := range []func(*Vault) error{st.CheckSigningStorage, st.CheckBackupFiles} {
					if err := check(v); err == nil || !strings.Contains(err.Error(), "history is missing") {
						t.Fatalf("missing history before prompt: %v", err)
					}
				}
			} else {
				db, err := sql.Open("sqlite3", path)
				if err != nil {
					t.Fatal(err)
				}
				id := 2
				if loss == "last" {
					id = 3
				}
				_, err = db.Exec(`DELETE FROM signed WHERE id=?`, id)
				if err = errors.Join(err, db.Close()); err != nil {
					t.Fatal(err)
				}
			}
			for _, create := range []bool{false, true} {
				if h, err := v.History(create); err == nil {
					if h != nil {
						h.Close()
					}
					t.Fatal("accepted incomplete history")
				}
			}
			if _, err := v.Backup(filepath.Join(t.TempDir(), "snapshot"), pw); err == nil {
				t.Fatal("backed up incomplete history")
			}
		})
	}
}

func TestRestoreRejectsMissingSigningKey(t *testing.T) {
	st, v := openTestVault(t)
	old, err := os.ReadFile(st.Path())
	if err != nil {
		t.Fatal(err)
	}
	a, err := v.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	appendRecords(t, v, testSigningRecord(t, v, a), 1)
	db, err := os.ReadFile(filepath.Join(st.Dir, history.FileName))
	if err != nil {
		t.Fatal(err)
	}
	archive, err := bundle.Encode(map[string][]byte{fileName: old, history.FileName: db}, pw)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "archive")
	if err := WriteNewFile(path, archive); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "restored")
	for _, dst := range []string{"", dest} {
		if _, err := ReadArchive(path, pw, dst); err == nil || !strings.Contains(err.Error(), "sender missing") {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestStagedArchiveChecksOlderSendersWithMatchingCheckpoint(t *testing.T) {
	st, v := openTestVault(t)
	oldKeys := v.file.Keys
	a, err := v.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	appendRecords(t, v, testSigningRecord(t, v, a), 1)
	appendRecords(t, v, testSigningRecord(t, v, v.Accounts()[0]), history.PageSize+1)
	// The historical records and their checkpoint agree, but the restored
	// key inventory lacks the sender on the oldest page.
	staged := Store{Dir: t.TempDir()}
	mixed := *v.file
	mixed.Keys = oldKeys
	if err := staged.save(&mixed, os.Rename); err != nil {
		t.Fatal(err)
	}
	db, err := os.ReadFile(filepath.Join(st.Dir, history.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteNewFile(filepath.Join(staged.Dir, history.FileName), db); err != nil {
		t.Fatal(err)
	}
	if _, err := inspectArchiveDir(staged.Dir, pw); err == nil || !strings.Contains(err.Error(), "history entry 1 has a sender missing") {
		t.Fatal(err)
	}
}

func TestInterruptedHistoryCheckpoint(t *testing.T) {
	st, v := openTestVault(t)
	e := testSigningRecord(t, v, v.Accounts()[0])
	h, err := v.History(true)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a storage error after SQLite commit but before vault rename.
	unblock := blockVaultReplacement(t, st)
	if err := h.Append(e); !errors.Is(err, history.ErrCheckpointUnconfirmed) {
		t.Fatalf("lost recorded-signature recovery status: %v", err)
	}
	if err := h.Append(e); err == nil {
		t.Fatal("continued appending past unconfirmed checkpoint")
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	v.Close()
	unblock()
	v, err = st.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	h, err = v.History(false)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	page, err := h.Page(0)
	if err != nil || len(page) != 1 || !bytes.Equal(page[0].Response, e.Response) {
		t.Fatal(page, err)
	}
	if head, err := v.historyHead(); err != nil || head.Count != 1 {
		t.Fatal(head, err)
	}
	if _, err := v.Backup(filepath.Join(t.TempDir(), "recovered"), pw); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyV2CheckpointAdoption(t *testing.T) {
	for _, withHistory := range []bool{false, true} {
		st, v := openTestVault(t)
		e := testSigningRecord(t, v, v.Accounts()[0])
		if withHistory {
			appendRecords(t, v, e, 2)
		}
		// The old v2 format wrapped the same master under its original AAD
		// and had no checkpoint. Its database schema and row encryption survive.
		legacy := *v.file
		wrap, err := legacy.KDF.derive(pw)
		if err != nil {
			t.Fatal(err)
		}
		legacy.MasterKey, err = seal(wrap, v.master, []byte(masterKeyAAD))
		clear(wrap)
		if err != nil {
			t.Fatal(err)
		}
		legacy.HistoryCheckpoint = nil
		if err := st.save(&legacy, os.Rename); err != nil {
			t.Fatal(err)
		}
		v.Close()
		v, err = st.Open(pw)
		if err != nil {
			t.Fatal(err)
		}
		if v.file.HistoryCheckpoint != nil {
			t.Fatal("unlock unexpectedly rewrote the old vault")
		}
		appendRecords(t, v, e, 1)
		h, err := v.historyHead()
		if err != nil || h == nil || (withHistory && h.Count != 3) || (!withHistory && h.Count != 1) {
			t.Fatal(h, err)
		}
		v.Close()
		v, err = st.Open(pw)
		if err != nil {
			t.Fatal(err)
		}
		// The upgraded master wrapper cannot be opened by discarding its checkpoint.
		stripped := *v.file
		stripped.HistoryCheckpoint = nil
		if _, err := stripped.unlock(pw); err == nil {
			t.Fatal("missing checkpoint accepted as legacy v2")
		}
		v.Close()
	}
}

func TestRecoverHotHistoryJournal(t *testing.T) {
	if len(os.Args) == 5 && os.Args[2] == "--" && os.Args[3] == "hot-journal-test" {
		// Spill uncommitted pages to this test's SQLite file, then terminate
		// without rollback, as would happen during a process crash.
		db, err := sql.Open("sqlite3", os.Args[4])
		if err != nil {
			t.Fatal(err)
		}
		db.SetMaxOpenConns(1)
		for _, pragma := range []string{"PRAGMA journal_mode=DELETE", "PRAGMA cache_size=4", "PRAGMA cache_spill=ON", "PRAGMA synchronous=FULL"} {
			if _, err := db.Exec(pragma); err != nil {
				t.Fatal(err)
			}
		}
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		for range 64 {
			if _, err := tx.Exec(`INSERT INTO signed(payload) VALUES (zeroblob(8192))`); err != nil {
				t.Fatal(err)
			}
		}
		os.Exit(42)
	}
	for _, action := range []string{"browse", "backup"} {
		t.Run(action, func(t *testing.T) {
			st, v := openTestVault(t)
			appendRecords(t, v, testSigningRecord(t, v, v.Accounts()[0]), 1)
			path := filepath.Join(st.Dir, history.FileName)
			cmd := exec.Command(os.Args[0], "-test.run=^TestRecoverHotHistoryJournal$", "--", "hot-journal-test", path)
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 42 {
				t.Fatalf("crash fixture: %v, %s", err, out)
			}
			journal, err := os.ReadFile(path + "-journal")
			if err != nil || len(journal) < 512 || !bytes.Equal(journal[:8], []byte{0xd9, 0xd5, 0x05, 0xf9, 0x20, 0xa1, 0x63, 0xd7}) {
				t.Fatal("expected a hot rollback journal", err)
			}
			if action == "browse" {
				h, err := v.History(false)
				if err != nil {
					t.Fatal(err)
				}
				defer h.Close()
				if n, err := h.Verify(v.Has); err != nil || n != 1 {
					t.Fatal(n, err)
				}
			} else {
				s, err := v.Backup(filepath.Join(t.TempDir(), "after-crash"), pw)
				if err != nil || s.Signatures != 1 {
					t.Fatal(s, err)
				}
			}
			if _, err := os.Stat(path + "-journal"); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("rollback journal was not recovered", err)
			}
		})
	}
}

func TestKeySaveReportsPostRenameSyncFailure(t *testing.T) {
	st, v := openTestVault(t)
	original := v.Accounts()[0]
	failure := errors.New("injected directory sync failure")
	st.syncAfterRename = func(dir string) error {
		if dir != st.Dir || len(savedAccounts(t, st)) != 2 {
			t.Fatal("directory sync did not follow rename")
		}
		return failure
	}
	added, err := v.NewKey()
	var published *publishedError
	if !errors.As(err, &published) || !errors.Is(err, failure) || !v.Has(added) {
		t.Fatal(added, err)
	}
	st.syncAfterRename = nil
	if _, err := v.NewKey(); err != nil {
		t.Fatal(err)
	}
	if accounts := savedAccounts(t, st); len(accounts) != 3 || accounts[0] != original || accounts[1] != added {
		t.Fatal("subsequent save lost a published key", accounts)
	}
}

func TestUninitializedHistoryAfterInterruptedFirstOpen(t *testing.T) {
	st, v := openTestVault(t)
	if err := WriteNewFile(filepath.Join(st.Dir, history.FileName), nil); err != nil {
		t.Fatal(err)
	}
	h, err := v.History(false)
	if h != nil || err != nil {
		t.Fatal(h, err)
	}
	appendRecords(t, v, testSigningRecord(t, v, v.Accounts()[0]), 1)
}

func TestSigningPreflightChecksExistingHistory(t *testing.T) {
	st, v := openTestVault(t)
	path := filepath.Join(st.Dir, history.FileName)
	for _, data := range [][]byte{nil, []byte("damaged database")} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		for _, session := range []*Vault{nil, v} {
			err := st.CheckSigningStorage(session)
			if (err == nil) != (len(data) == 0) {
				t.Fatalf("preflight of %q, unlocked=%t: %v", data, session != nil, err)
			}
		}
	}
	other, foreign := openTestVault(t)
	appendRecords(t, foreign, testSigningRecord(t, foreign, foreign.Accounts()[0]), 1)
	data, err := os.ReadFile(filepath.Join(other.Dir, history.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := st.CheckSigningStorage(nil); err != nil {
		t.Fatal("expected valid public schema:", err)
	}
	if err := st.CheckSigningStorage(v); err == nil {
		t.Fatal("unlocked preflight accepted history from another vault")
	}
}
