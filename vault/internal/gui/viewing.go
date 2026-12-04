package gui

import (
	"bytes"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/nmhost"
	"github.com/ethereum/go-ethereum/common"
)

type viewingRecipient struct {
	account common.Address
	key     *rsa.PublicKey
	meta    string
}

func (a *API) viewingRequest(h nmhost.Header) (*pending, error) {
	account := common.HexToAddress(h.ViewAccount)
	if !a.enrollment[account.Hex()] {
		return nil, fmt.Errorf("%w: share and add this account in your browser wallet first", core.ErrRejected)
	}
	meta, err := a.session.Vault.StealthMetaAddress(account)
	if err != nil {
		return nil, fmt.Errorf("%w: this account has no private receiving profile", core.ErrRejected)
	}
	der, err := base64.StdEncoding.DecodeString(h.ViewRecipient)
	if err != nil || len(der) != 294 {
		return nil, errBadInput
	}
	public, err := x509.ParsePKIXPublicKey(der)
	key, ok := public.(*rsa.PublicKey)
	if err != nil || !ok || key.N.BitLen() != 2048 || key.E != 65537 {
		return nil, errBadInput
	}
	canonical, err := x509.MarshalPKIXPublicKey(key)
	if err != nil || !bytes.Equal(canonical, der) {
		return nil, errBadInput
	}
	sum := sha256.Sum256(der)
	code := fmt.Sprintf("%X %X %X", sum[:2], sum[2:4], sum[4:6])
	metaText := fmt.Sprintf("st:eth:0x%x", meta)
	p := consentRequest(h.ID, "viewing", fmt.Sprintf("Allow private payment discovery for %s\nCompare %s with the code shown in your extension.\nRecipient %x\nProfile %s", account.Hex(), code, sum, metaText))
	p.viewing = &viewingRecipient{account, key, metaText}
	p.request.Viewing = []ReviewDetail{{Label: "Account", Value: account.Hex()}, {Label: "Match this code in your extension", Value: code, Hint: "Only allow if you started setup and both codes match."}}
	return p, nil
}

func (a *API) releaseViewing(p *pending) (Signed, error) {
	v := p.viewing
	if p.ctx == nil || !a.enrollment[v.account.Hex()] {
		return Signed{}, core.ErrRejected
	}
	label := []byte("stealthvault/viewing/v1/" + p.request.ID + "/" + strings.ToLower(v.account.Hex()) + "/" + v.meta)
	sealed, err := a.session.Vault.WrapStealthViewingKey(v.account, v.key, label)
	if err != nil {
		return Signed{}, err
	}
	return Signed{Response: string(nmhost.Result(p.request.ID, map[string]string{"ciphertext": base64.StdEncoding.EncodeToString(sealed), "metaAddress": v.meta}))}, nil
}
