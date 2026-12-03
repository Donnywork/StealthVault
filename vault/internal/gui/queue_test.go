package gui

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
)

// The snapshot fixture contains the owner and stealth profile for the first SDK vector.
const (
	fixturePassword  = "format vector"
	fixtureSender    = "0x7f7d3Bae345AE700dCdA65D1b1f98F43835a17c4"
	fixtureEphemeral = "0x02f9308a019258c31049344f85f89d5229b531c845836f99b08601f113bce036f9"
)

func fixtureClient(t *testing.T) (*client, common.Address) {
	t.Helper()
	c := newClient(t)
	src, err := os.ReadFile("../keystore/testdata/snapshot-v1.hex")
	if err != nil {
		t.Fatal(err)
	}
	data, err := hex.DecodeString(strings.TrimSpace(string(src)))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.api.session.Store.File, data, 0600); err != nil {
		t.Fatal(err)
	}
	c.call("POST", "/api/unlock", Unlock{Password: fixturePassword}, http.StatusOK, nil)
	return c, c.api.session.Vault.Accounts()[0]
}

func TestSubmitLocksSessionAfterVaultReplacement(t *testing.T) {
	c, from := fixtureClient(t)
	c.call("POST", "/api/requests", txRequest(t, "first", from, 21000), http.StatusOK, nil)
	path := c.api.session.Store.File
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".replacement", data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".replacement", path); err != nil {
		t.Fatal(err)
	}
	c.call("POST", "/api/requests", txRequest(t, "second", from, 21000), http.StatusInternalServerError, nil)
	var st Status
	c.call("GET", "/api/status", nil, http.StatusOK, &st)
	if st.Unlocked || st.Pending != 0 {
		t.Fatalf("after vault replacement: %+v", st)
	}
	c.call("GET", "/api/accounts", nil, http.StatusConflict, nil)
	c.call("POST", "/api/unlock", Unlock{Password: fixturePassword}, http.StatusOK, &st)
	if !st.Unlocked || st.Accounts != 1 || st.Pending != 0 {
		t.Fatalf("after reopening the replacement: %+v", st)
	}
}

func TestQueueCapacity(t *testing.T) {
	c, from := fixtureClient(t)
	for i := range maxPending {
		c.call("POST", "/api/requests", txRequest(t, fmt.Sprintf("tx-%d", i), from, 21000), http.StatusOK, nil)
	}
	next := txRequest(t, "next", from, 21000)
	c.call("POST", "/api/requests", next, http.StatusTooManyRequests, nil)
	var q Requests
	c.call("GET", "/api/requests", nil, http.StatusOK, &q)
	if len(q.Requests) != maxPending || q.Requests[0].ID != "tx-0" {
		t.Fatalf("queue after overflow: length %d", len(q.Requests))
	}
	c.call("POST", "/api/reject", Reject{ID: "tx-0"}, http.StatusOK, nil)
	c.call("POST", "/api/requests", next, http.StatusOK, nil)
}

func TestLimitChangeInvalidatesOnlyTransactionReviews(t *testing.T) {
	c, owner := fixtureClient(t)
	var tx Submitted
	for _, id := range []string{"first", "second"} {
		msg := map[string]any{"v": 1, "id": id, "method": envelope.MethodPersonalSign, "params": map[string]any{
			"chainId": signer.SepoliaChainID, "from": fixtureSender, "message": "0x616263",
			"stealth": envelope.StealthSender{Account: owner.Hex(), EphemeralPubKey: common.FromHex(fixtureEphemeral)},
		}}
		c.call("POST", "/api/requests", msg, http.StatusOK, nil)
		c.call("POST", "/api/requests", txRequest(t, id+"-tx", owner, 30000), http.StatusOK, &tx)
	}
	var settings Settings
	c.call("GET", "/api/settings", nil, http.StatusOK, &settings)
	c.call("POST", "/api/settings", SetLimit{Key: "maxGas", Value: settings.MaxGas}, http.StatusOK, nil)
	c.call("POST", "/api/settings", SetLimit{Key: "maxGas", Value: 1}, http.StatusBadRequest, nil)
	var st Status
	c.call("GET", "/api/status", nil, http.StatusOK, &st)
	if st.Pending != 4 {
		t.Fatalf("unchanged limits left %d requests", st.Pending)
	}
	c.call("POST", "/api/settings", SetLimit{Key: "maxGas", Value: 21000}, http.StatusOK, nil)
	var q Requests
	c.call("GET", "/api/requests", nil, http.StatusOK, &q)
	if len(q.Requests) != 2 || q.Requests[0].ID != "first" || q.Requests[1].ID != "second" {
		t.Fatalf("queue after changing the limit: %+v", q)
	}
	c.call("POST", "/api/approve", Approve{ID: tx.Request.ID, Digest: tx.Request.Digest}, http.StatusConflict, nil)
	var resubmitted Submitted
	c.call("POST", "/api/requests", txRequest(t, tx.Request.ID, owner, 30000), http.StatusOK, &resubmitted)
	if resubmitted.Refused == "" || resubmitted.Request.Digest == tx.Request.Digest {
		t.Fatal("resubmission did not reflect the new limit")
	}
}

func TestFeeChangeRequiresFreshDigest(t *testing.T) {
	c, owner := fixtureClient(t)
	req := txRequest(t, "transfer", owner, 21000)
	var before, after Submitted
	c.call("POST", "/api/requests", req, http.StatusOK, &before)
	c.call("POST", "/api/settings", SetLimit{Key: "maxFeePerGasGwei", Value: 1}, http.StatusOK, nil)
	c.call("POST", "/api/requests", req, http.StatusOK, &after)
	c.call("POST", "/api/approve", Approve{ID: before.Request.ID, Digest: before.Request.Digest}, http.StatusUnprocessableEntity, nil)
	c.call("POST", "/api/approve", Approve{ID: after.Request.ID, Digest: after.Request.Digest}, http.StatusOK, nil)
}

func TestQueuedSwapExpiresBeforeApproval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, owner := fixtureClient(t)
		raw, err := os.ReadFile("../signer/testdata/walletchan_swaps.json")
		if err != nil {
			t.Fatal(err)
		}
		var swaps struct {
			Sell struct {
				To   common.Address
				Data hexutil.Bytes
			}
		}
		if err := json.Unmarshal(raw, &swaps); err != nil {
			t.Fatal(err)
		}
		// Set the sell call's beneficiary and deadline to the fixture sender and fake clock.
		data := swaps.Sell.Data
		copy(data[4+3*32:4+4*32], common.LeftPadBytes(common.FromHex(fixtureSender), 32))
		big.NewInt(time.Now().Add(time.Minute).Unix()).FillBytes(data[4+4*32 : 4+5*32])
		unsigned, err := signer.EncodeUnsigned(types.NewTx(&types.DynamicFeeTx{
			ChainID: big.NewInt(signer.SepoliaChainID), Gas: 30000, GasTipCap: big.NewInt(1),
			GasFeeCap: big.NewInt(100), To: &swaps.Sell.To, Data: data,
		}))
		if err != nil {
			t.Fatal(err)
		}
		req := envelope.Request{V: 1, ID: "swap", Method: envelope.MethodSignTransaction, Params: &envelope.SignTransactionParams{
			ChainID: signer.SepoliaChainID, From: fixtureSender, Tx: unsigned,
			Stealth: &envelope.StealthSender{Account: owner.Hex(), EphemeralPubKey: common.FromHex(fixtureEphemeral)},
		}}
		var sub Submitted
		c.call("POST", "/api/requests", req, http.StatusOK, &sub)
		time.Sleep(time.Minute)
		reason := c.call("POST", "/api/approve", Approve{ID: req.ID, Digest: sub.Request.Digest}, http.StatusUnprocessableEntity, nil)
		if !strings.Contains(reason, "expired") {
			t.Fatalf("unexpected refusal: %s", reason)
		}
		var st Status
		c.call("GET", "/api/status", nil, http.StatusOK, &st)
		if !st.Unlocked || st.Pending != 0 || c.api.session.Vault.HistoryCount() != 0 {
			t.Fatal("expired swap changed the vault or remained pending")
		}
	})
}
