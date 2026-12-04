package gui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"github.com/Donnywork/localvault/internal/chromereg"
)

// Stored separately on each computer. Grants are bound to the vault, the
// registered extension and an exact account. A new account inherits no grant.
type walletPreferences struct {
	Off     bool     `json:"off"`
	Wallet  string   `json:"wallet,omitempty"`
	Decided bool     `json:"decided,omitempty"`
	Grants  []string `json:"grants,omitempty"`
}

func (a *API) prefsPath() string {
	return filepath.Join(filepath.Dir(a.appearanceFile), "browser-wallet", a.session.Vault.BrowserWalletTag("vault")+".json")
}

func (a *API) loadWallet() {
	a.prefs = walletPreferences{}
	a.setupError = ""
	if a.appearanceFile == "" {
		a.setupError = "Cannot find your computer settings."
		return
	}
	data, err := os.ReadFile(a.prefsPath())
	if err == nil {
		var saved struct {
			walletPreferences
			SwitchOff *bool `json:"off"`
		}
		err = json.Unmarshal(data, &saved)
		if err == nil {
			if saved.SwitchOff == nil || (saved.Wallet != "" && !chromereg.ValidID(saved.Wallet)) {
				err = errors.New("invalid browser wallet settings")
			} else {
				a.prefs = saved.walletPreferences
				a.prefs.Off = *saved.SwitchOff
			}
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		a.prefs = walletPreferences{}
		a.setupError = "Could not read the saved browser wallet settings. Use Set up again."
		return
	}
	if a.prefs.Off {
		if err := a.markOff(); err != nil {
			a.setupError = err.Error()
		}
		return
	}
	a.clearOffMarker()
	if err := a.startBrowser(""); err != nil {
		a.setupError = err.Error()
	}
}

func (a *API) saveWallet(p walletPreferences) error {
	if a.appearanceFile == "" {
		return errors.New("cannot locate browser wallet settings")
	}
	path := a.prefsPath()
	if err := savePreferences(path, p); err != nil {
		return err
	}
	a.prefs = p
	for addr := range a.enrollment {
		if !slices.Contains(p.Grants, a.grantTag(addr)) {
			delete(a.enrollment, addr)
			delete(a.balances, addr)
		}
	}
	return nil
}

func (a *API) grantTag(address string) string {
	return a.session.Vault.BrowserWalletTag("share/" + a.prefs.Wallet + "/" + address)
}

func (a *API) sharedAccounts() []string {
	out := []string{}
	grants := make(map[string]bool, len(a.prefs.Grants))
	for _, g := range a.prefs.Grants {
		grants[g] = true
	}
	for _, address := range a.session.Vault.Accounts() {
		if grants[a.grantTag(address.Hex())] {
			out = append(out, address.Hex())
		}
	}
	return out
}

func (a *API) ordinaryAccounts() []string {
	out := []string{}
	for _, address := range a.session.Vault.Accounts() {
		out = append(out, address.Hex())
	}
	return out
}

func (a *API) shareSelection(selected, offered []string) error {
	if a.prefs.Wallet == "" {
		return errors.New("set up your browser wallet before sharing accounts")
	}
	p := a.prefs
	p.Decided = true
	p.Grants = nil
	offeredSet := make(map[string]bool, len(offered))
	for _, addr := range offered {
		offeredSet[addr] = true
	}
	for _, addr := range selected {
		if !offeredSet[addr] {
			return fmt.Errorf("%w: choose an account shown in this review", errBadInput)
		}
		delete(offeredSet, addr)
		p.Grants = append(p.Grants, a.grantTag(addr))
	}
	return a.saveWallet(p)
}

func (a *API) setAccountSharing(r *http.Request) (any, error) {
	if _, err := a.vault(); err != nil {
		return nil, err
	}
	var in struct {
		Address string `json:"address"`
		Shared  *bool  `json:"shared"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	offered := a.ordinaryAccounts()
	if in.Shared == nil || !slices.Contains(offered, in.Address) {
		return nil, fmt.Errorf("%w: choose an account in this vault", errBadInput)
	}
	selection := slices.DeleteFunc(a.sharedAccounts(), func(s string) bool { return s == in.Address })
	if *in.Shared {
		selection = append(selection, in.Address)
	}
	if err := a.shareSelection(selection, offered); err != nil {
		return nil, err
	}
	a.resolveAccountRequests(true)
	return a.status(r)
}

func savePreferences(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".prefs-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	return nil
}
