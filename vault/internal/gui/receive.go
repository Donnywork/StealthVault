package gui

import (
	"fmt"
	"net/http"

	"github.com/ethereum/go-ethereum/common"
	qrcode "github.com/skip2/go-qrcode"
)

// Generate the matrix from an address held in this open vault. The human-
// readable address and the QR payload always come from the same string.
func (a *API) receive(r *http.Request) (any, error) {
	v, err := a.vault()
	if err != nil {
		return nil, err
	}
	var in struct {
		Address string `json:"address"`
		Private bool   `json:"private"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	account := common.HexToAddress(in.Address)
	if !common.IsHexAddress(in.Address) || !v.Has(account) {
		return nil, fmt.Errorf("%w: choose an account in StealthVault", errBadInput)
	}
	out := ReceiveCode{Address: account.Hex()}
	if in.Private {
		meta, err := v.StealthMetaAddress(account)
		if err != nil {
			return nil, err
		}
		out.Address = fmt.Sprintf("st:eth:0x%x", meta)
	}
	code, err := qrcode.New(out.Address, qrcode.Medium)
	if err != nil {
		return nil, err
	}
	for _, modules := range code.Bitmap() {
		row := make([]byte, len(modules))
		for i, dark := range modules {
			row[i] = '0'
			if dark {
				row[i] = '1'
			}
		}
		out.Rows = append(out.Rows, string(row))
	}
	return out, nil
}
