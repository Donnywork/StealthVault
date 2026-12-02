package main

import (
	"crypto/ecdsa"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Donnywork/localvault/internal/filecheck"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// selectAccount lists the unlocked vault's accounts and returns the chosen
// one, or nil if there is none or the user goes back.
func (s *vaultSession) selectAccount(prompt string) (*common.Address, error) {
	addrs := s.vault.Accounts()
	if len(addrs) == 0 {
		if err := s.t.Printf("No accounts yet. Choose new or import.\n"); err != nil {
			return nil, err
		}
		return nil, nil
	}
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

func (s *vaultSession) readBackupPath() (string, error) {
	if err := showCurrentDirectory(s.t); err != nil {
		return "", err
	}
	return readPath(s.t, "Trusted backup file (relative or absolute, Enter to go back): ")
}

func (s *vaultSession) verifyBackup() error {
	path, err := s.readBackupPath()
	if err != nil || path == "" {
		return err
	}
	source, err := keystore.InspectBackup(path)
	if err != nil {
		return err
	}
	pw, err := s.t.ReadPassword("Backup password: ")
	if err != nil {
		return err
	}
	if source.Archive {
		summary, err := keystore.ReadArchive(path, pw, "")
		if err != nil {
			return err
		}
		return s.t.Printf("Archive verified (%s).\n", summary)
	}
	keys, err := source.Keys(pw)
	if err != nil {
		return err
	}
	defer wipeAll(keys)
	return s.printAddresses(fmt.Sprintf("Backup verified: %d account(s).", len(keys)), keys)
}

func (s *vaultSession) importBackup() error {
	if err := filecheck.WritableDir(filepath.Clean(s.store.Dir), false); err != nil {
		return err
	}
	path, err := s.readBackupPath()
	if err != nil || path == "" {
		return err
	}
	source, err := openImportSource(path)
	if err != nil {
		return err
	}
	pw, err := s.t.ReadPassword("Backup password: ")
	if err != nil {
		return err
	}
	data, err := source.Decrypt(pw)
	if err != nil {
		return err
	}
	defer data.Close()
	if err := s.vault.ImportBackup(data); err != nil {
		return err
	}
	return s.printAddresses(fmt.Sprintf("Imported %d account(s). Use backup to save a fresh .lvbackup file.", len(data.Keys)), data.Keys)
}

func (s *vaultSession) printAddresses(heading string, keys []*ecdsa.PrivateKey) error {
	if err := s.t.Printf("%s\n", heading); err != nil {
		return err
	}
	for _, key := range keys {
		if err := s.t.Printf("%s\n", crypto.PubkeyToAddress(key.PublicKey).Hex()); err != nil {
			return err
		}
	}
	return nil
}

func (s *vaultSession) export() error {
	addr, err := s.selectAccount("Account number to export (Enter to go back): ")
	if err != nil || addr == nil {
		return err
	}
	if err := s.t.Printf("Single-key export saves the account key only. Use backup to include its stealth profile.\n"); err != nil {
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
	path, err = s.store.OutputPath(path)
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
	if _, err := s.store.WriteOutput(path, data); err != nil {
		return err
	}
	return s.t.Printf("Exported %s to %q (%s format).\nAnyone with this file and its password controls the key; store it safely.\n", addr.Hex(), path, format)
}
