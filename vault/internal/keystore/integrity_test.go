package keystore

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/history"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/Donnywork/localvault/internal/snapshot"
	"github.com/Donnywork/localvault/internal/vaultlock"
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
	for range n {
		if _, err := v.Append(entry); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInPlaceRestoreRequiresReopen(t *testing.T) {
	st, v := openTestVault(t)
	backup, err := os.ReadFile(st.File)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.SetLimit("maxGas", 150000); err != nil {
		t.Fatal(err)
	}
	v.Close()
	v, err = st.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	info, err := os.Stat(st.File)
	if err != nil || int64(len(backup)) != info.Size() {
		t.Fatalf("expected equal snapshot lengths: %v", err)
	}
	if err := os.WriteFile(st.File, backup, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(st.File, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := v.SetLimit("maxGas", 160000); !errors.Is(err, vaultlock.ErrChanged) {
		t.Fatalf("stale session attempted save: %v", err)
	}
	if got, err := os.ReadFile(st.File); err != nil || !bytes.Equal(got, backup) {
		t.Fatalf("changed restored snapshot: %v", err)
	}
	if len(v.master) != 0 {
		t.Fatal("stale session retained its key")
	}
	reopened, err := st.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if reopened.Limits().MaxGas != signer.DefaultLimits().MaxGas {
		t.Fatal("restored setting lost")
	}
	if err := reopened.SetLimit("maxGas", 160000); err != nil {
		t.Fatal(err)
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
		if _, err := vaultlock.WriteOutput(path, data); err != nil {
			t.Fatal(err)
		}
		key, err := readKey(path, pw)
		if decl == "" {
			if err != nil || key == nil {
				t.Fatal(err)
			}
			Wipe(key)
		} else if err == nil || key != nil {
			t.Fatal("accepted invalid declared address", decl)
		}
	}
}

func TestSaveFailureOutcomes(t *testing.T) {
	for _, action := range []string{"append", "clear"} {
		for _, stage := range []string{"before rename", "directory sync"} {
			t.Run(action+"/"+stage, func(t *testing.T) {
				s, v := openTestVault(t)
				record := testSigningRecord(t, v, v.Accounts()[0])
				appendRecords(t, v, record, 2)
				prior, err := os.ReadFile(s.File)
				if err != nil {
					t.Fatal(err)
				}
				fail := func() error { return errors.New("injected failure") }
				t.Cleanup(func() {
					vaultlock.BeforeRename = func() error { return nil }
					vaultlock.SyncDir = func(d *os.File) error { return d.Sync() }
				})
				if stage == "before rename" {
					vaultlock.BeforeRename = fail
				} else {
					vaultlock.SyncDir = func(*os.File) error { return fail() }
				}
				if action == "clear" {
					err = v.Clear(map[int64]bool{1: true})
				} else {
					var id int64
					id, err = v.Append(record)
					if id != 0 {
						t.Fatal("returned unpublished ID")
					}
				}
				if err == nil {
					t.Fatal("missing failure")
				}
				vaultlock.BeforeRename = func() error { return nil }
				vaultlock.SyncDir = func(d *os.File) error { return d.Sync() }
				expected := 2
				if stage == "before rename" {
					b, err := os.ReadFile(s.File)
					if err != nil || !bytes.Equal(prior, b) || v.HistoryCount() != 2 {
						t.Fatal("failed save changed state", err)
					}
				} else {
					if !errors.Is(err, vaultlock.ErrUncertain) {
						t.Fatal(err)
					}
					if err := v.SetLimit("maxGas", 44444); err == nil {
						t.Fatal("invalidated session saved")
					}
					if action == "clear" {
						expected = 1
					} else {
						expected = 3
					}
				}
				v.Close()
				v.Close()
				reopened, err := s.Open(pw)
				if err != nil {
					t.Fatal(err)
				}
				if err := reopened.SetLimit("maxGas", 44444); err != nil {
					t.Fatal(err)
				}
				reopened.Close()
				latest, err := s.Open(pw)
				if err != nil {
					t.Fatal(err)
				}
				defer latest.Close()
				if latest.HistoryCount() != expected || latest.Verify() != nil {
					t.Fatal("lost records after reopen")
				}
			})
		}
	}
}

func TestCapacityRetry(t *testing.T) {
	s, v := openTestVault(t)
	entry := testSigningRecord(t, v, v.Accounts()[0])
	appendRecords(t, v, entry, 1)
	oneRecord, err := os.Stat(s.File)
	if err != nil {
		t.Fatal(err)
	}
	appendRecords(t, v, entry, 1)
	before, err := os.ReadFile(s.File)
	if err != nil {
		t.Fatal(err)
	}
	s.sizeLimit = len(before)
	if _, err := v.Append(entry); !errors.Is(err, snapshot.ErrCapacity) {
		t.Fatal(err)
	}
	after, err := os.ReadFile(s.File)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatal("refused append changed file")
	}
	if err := v.Clear(v.Matching(nil)); err != nil {
		t.Fatal(err)
	}
	// IDs 1 and 3 occupy the same encoded width. Retry the same record
	// one byte below its exact snapshot size, then exactly at the limit.
	s.sizeLimit = int(oneRecord.Size()) - 1
	if _, err := v.Append(entry); !errors.Is(err, snapshot.ErrCapacity) {
		t.Fatalf("candidate one byte over the limit: %v", err)
	}
	s.sizeLimit++
	if err := v.CheckSave(); err != nil {
		t.Fatal("preflight refused a fitting record", err)
	}
	if id, err := v.Append(entry); err != nil || id != 3 {
		t.Fatal(id, err)
	}
	v.Close()
	v, err = s.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	page, err := v.Page(0)
	if err != nil || len(page) != 1 || page[0].ID != 3 || !bytes.Equal(page[0].Response, entry.Response) {
		t.Fatal("failed to recover retried signature", err)
	}
}

func TestRecordValidationBeyondFirstPage(t *testing.T) {
	st, v := openTestVault(t)
	record := testSigningRecord(t, v, v.Accounts()[0])
	appendRecords(t, v, record, history.PageSize+3)
	for _, tc := range []struct {
		name   string
		change func(*file)
	}{
		{"duplicate ID", func(f *file) { f.Records[1].ID = 1 }},
		{"unordered ID", func(f *file) { f.Records[1], f.Records[0] = f.Records[0], f.Records[1] }},
		{"zero ID", func(f *file) { f.Records[0].ID = 0 }},
		{"low high-water", func(f *file) { f.HighWater = 0 }},
		{"history without accounts", func(f *file) { f.Keys = nil }},
		{"positive high-water in empty vault", func(f *file) {
			f.Keys = nil
			f.Records = nil
			f.HighWater = 1
		}},
		{"wrong response", func(f *file) { f.Records[0].Response = []byte("{}") }},
		{"invalid limits", func(f *file) { f.Settings.MaxGas = 0 }},
		{"duplicate accounts", func(f *file) { f.Keys = append(f.Keys, f.Keys[0]) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := *v.file
			next.Keys = append([]entry(nil), next.Keys...)
			next.Records = append([]history.Entry(nil), next.Records...)
			tc.change(&next)
			plain, err := next.encode(snapshot.MaxSize)
			if err != nil {
				t.Fatal(err)
			}
			data, err := v.header.Seal(v.master, plain, snapshot.MaxSize)
			if err != nil {
				t.Fatal(err)
			}
			dest := testStore(t)
			dest.File = filepath.Join(t.TempDir(), "damaged")
			if _, err := vaultlock.WriteOutput(dest.File, data); err != nil {
				t.Fatal(err)
			}
			if other, err := dest.Open(pw); err == nil {
				other.Close()
				t.Fatal("accepted invalid authenticated payload")
			}
		})
	}
	v.file.HighWater = math.MaxInt64
	if _, err := v.Append(record); err == nil {
		t.Fatal("history ID wrapped")
	}
	// Read-only verification must preserve the copy and create no sibling files.
	copy := copyStore(t, st)
	b, err := os.ReadFile(copy.File)
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Dir(copy.File)
	if err := os.Chmod(copy.File, 0444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(parent, 0700)
	defer os.Chmod(copy.File, 0600)
	c, err := copy.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Verify(); err != nil {
		t.Fatal(err)
	}
	c.Close()
	after, err := os.ReadFile(copy.File)
	if err != nil || !bytes.Equal(b, after) {
		t.Fatal("verify altered copy")
	}
	items, err := os.ReadDir(parent)
	if err != nil || len(items) != 1 {
		t.Fatal("verify created siblings")
	}
}

func TestCopyAcrossVaultPublication(t *testing.T) {
	st, v := openTestVault(t)
	entry := testSigningRecord(t, v, v.Accounts()[0])
	// This reader permits replacement while its original snapshot is open.
	first, err := v.lock.Read()
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	before := readSnapshot(t, st.File)
	if _, err := v.Append(entry); err != nil {
		t.Fatal(err)
	}
	old, err := io.ReadAll(first)
	if err != nil || !bytes.Equal(old, before) {
		t.Fatal("old descriptor changed", err)
	}
	after := readSnapshot(t, st.File)
	for n, data := range [][]byte{old, after} {
		dest := &Store{File: filepath.Join(t.TempDir(), "renamed")}
		if _, err := vaultlock.WriteOutput(dest.File, data); err != nil {
			t.Fatal(err)
		}
		copy, err := dest.Open(pw)
		if err != nil {
			t.Fatal(err)
		}
		if err := copy.Verify(); err != nil {
			t.Fatal(err)
		}
		if copy.HistoryCount() != n {
			t.Fatal("partial publication visible")
		}
		copy.Close()
	}
}
func readSnapshot(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestVerifyEveryKeyAndHistoricOwner(t *testing.T) {
	st, v := openTestVault(t)
	addr, err := v.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	entry := testSigningRecord(t, v, addr)
	appendRecords(t, v, entry, history.PageSize+2)
	_, other := openTestVault(t)
	foreign := testSigningRecord(t, other, other.Accounts()[0])
	foreign.ID = 1
	for _, fault := range []string{"owner", "key"} {
		next := *v.file
		if fault == "owner" {
			next.Records = slices.Clone(next.Records)
			next.Records[0] = foreign
		} else {
			next.Keys = slices.Clone(next.Keys)
			next.Keys[0].Key, next.Keys[1].Key = next.Keys[1].Key, next.Keys[0].Key
		}
		plain, err := next.encode(snapshot.MaxSize)
		if err != nil {
			t.Fatal(err)
		}
		data, err := v.header.Seal(v.master, plain, snapshot.MaxSize)
		if err != nil {
			t.Fatal(err)
		}
		dest := copyStore(t, st)
		if err := os.WriteFile(dest.File, data, 0600); err != nil {
			t.Fatal(err)
		}
		copy, err := dest.Open(pw)
		if err != nil {
			t.Fatal("fixture must reach verification", err)
		}
		if err := copy.Verify(); err == nil {
			t.Fatal("accepted authenticated fault", fault)
		}
		copy.Close()
	}
}
