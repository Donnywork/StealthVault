package gui

import (
	"fmt"
	"net/http"

	"github.com/ethereum/go-ethereum/common"
)

func (a *API) profiles(*http.Request) (any, error) {
	v, err := a.vault()
	if err != nil {
		return nil, err
	}
	out := Profiles{Profiles: make(map[string]string)}
	for _, address := range v.StealthAccounts() {
		meta, err := v.StealthMetaAddress(address)
		if err != nil {
			return nil, err
		}
		out.Profiles[address.Hex()] = fmt.Sprintf("st:eth:0x%x", meta)
	}
	return out, nil
}

func (a *API) newProfile(r *http.Request) (any, error) {
	v, err := a.vault()
	if err != nil {
		return nil, err
	}
	var in NewAccount
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !common.IsHexAddress(in.Address) {
		return nil, fmt.Errorf("%w: invalid account address", errBadInput)
	}
	if _, err := v.InitStealth(common.HexToAddress(in.Address)); err != nil {
		return nil, err
	}
	return a.profiles(r)
}
