package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/vaultlock"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// selectAccount lists the unlocked vault's accounts and returns the chosen
// one, or nil if there is none or the user goes back.
func (s *vaultSession) selectAccount(prompt string) (*common.Address, error) {
	addrs := s.vault.Accounts()
	for i, addr := range addrs {
		if err := s.t.Printf("%d  %s\n", i+1, addr.Hex()); err != nil {
			return nil, err
		}
	}
	line, err := s.t.ReadLine(prompt)
	line = strings.TrimSpace(line)
	if err != nil || line == "" {
		return nil, err
	}
	i, err := strconv.Atoi(line)
	if err != nil || i < 1 || i > len(addrs) {
		return nil, fmt.Errorf("choose an account number from 1 to %d", len(addrs))
	}
	return &addrs[i-1], nil
}

func (s *vaultSession) accounts() error {
	addr, err := s.selectAccount("Account number to copy (Enter to go back): ")
	if err != nil || addr == nil {
		return err
	}
	return s.copyPublic([]byte(addr.Hex()), "You can also select and copy the address above.")
}

func (s *vaultSession) verifyVault() error {
	if err := showCurrentDirectory(s.t); err != nil {
		return err
	}
	path, err := readPath(s.t, "Vault file to verify (Enter to go back): ")
	if err != nil || path == "" {
		return err
	}
	path, err = vaultlock.Resolve(path)
	if err != nil {
		return err
	}
	if s.vault != nil && s.vault.Matches(path) {
		pw, err := s.t.ReadPassword("Vault password: ")
		if err != nil {
			return err
		}
		if err := s.vault.VerifySaved(pw); err != nil {
			return err
		}
		return s.t.Printf("Verified %q.\n", path)
	}
	st := keystore.Store{File: path}
	l, err := st.Acquire(false)
	if err != nil {
		return err
	}
	defer l.Close()
	v, err := promptUnlock(s.t, l)
	if err != nil {
		return err
	}
	defer v.Close()
	if err := v.Verify(); err != nil {
		return err
	}
	return s.t.Printf("Verified %q.\n", v.Path())
}

func (s *vaultSession) importKey() error {
	if err := showCurrentDirectory(s.t); err != nil {
		return err
	}
	path, err := readPath(s.t, "Single-key export file (Enter to go back): ")
	if err != nil || path == "" {
		return err
	}
	source, err := keystore.InspectKey(path)
	if err != nil {
		return err
	}
	pw, err := s.t.ReadPassword("Key export password: ")
	if err != nil {
		return err
	}
	key, err := source.Decrypt(pw)
	if err != nil {
		return err
	}
	defer keystore.Wipe(key)
	if err := s.vault.Import(key); err != nil {
		return err
	}
	return s.t.Printf("Imported %s. Copy the full vault file %q to back up this account.\n", crypto.PubkeyToAddress(key.PublicKey).Hex(), s.vault.Path())
}

func (s *vaultSession) export() error {
	addr, err := s.selectAccount("Account number to export (Enter to go back): ")
	if err != nil || addr == nil {
		return err
	}
	if err := s.t.Printf("Single-key export saves the account key only. Copy the full vault file to include its stealth profile.\n"); err != nil {
		return err
	}
	format, err := s.t.ReadLine("Export format [localvault] or v3: ")
	if err != nil {
		return err
	}
	format = strings.TrimSpace(format)
	if format == "" {
		format = keystore.FormatLocalVault
	}
	if format != keystore.FormatLocalVault && format != keystore.FormatV3 {
		return errors.New("choose localvault or v3")
	}
	if err := showCurrentDirectory(s.t); err != nil {
		return err
	}
	path, err := readPath(s.t, "New encrypted export file (relative or absolute, Enter to go back): ")
	if err != nil || path == "" {
		return err
	}
	path, err = vaultlock.CheckOutput(path)
	if err != nil {
		return err
	}
	pw, err := s.t.ReadPassword("Confirm vault password to export this key: ")
	if err != nil {
		return err
	}
	if err := s.vault.CheckPassword(pw); err != nil {
		return err
	}
	exportPW, err := newPassword(s.t, "export password")
	if err != nil {
		return err
	}
	data, err := s.vault.Export(*addr, format, exportPW)
	if err != nil {
		return err
	}
	if _, err := vaultlock.WriteOutput(path, data); err != nil {
		return err
	}
	return s.t.Printf("Exported %s to %q (%s format).\nAnyone with this file and its password controls the key; store it safely.\n", addr.Hex(), path, format)
}
