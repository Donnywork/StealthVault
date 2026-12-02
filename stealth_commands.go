package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/ethereum/go-ethereum/common"
)

func profileAction(v *keystore.Vault, action string, account common.Address) (string, error) {
	var meta []byte
	var err error
	switch action {
	case "init":
		meta, err = v.InitStealth(account)
	case "show":
		meta, err = v.StealthMetaAddress(account)
	default:
		return "", errors.New("choose init or show")
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("st:eth:0x%x", meta), nil
}

func cmdStealth(args []string) error {
	st, rest, err := commonFlags("stealth", args, nil)
	if err != nil {
		return err
	}
	if len(rest) != 2 || (rest[0] != "init" && rest[0] != "show") || !common.IsHexAddress(rest[1]) {
		return usageErr("stealth takes init or show and an account ADDRESS")
	}
	if err := st.CheckAvailable(false); err != nil {
		return err
	}
	t, closeTTY, err := openTTY()
	if err != nil {
		return err
	}
	defer closeTTY()
	pw, err := t.ReadPassword("Vault password: ")
	if err != nil {
		return err
	}
	v, err := st.Open(pw)
	if err != nil {
		return err
	}
	defer v.Close()
	meta, err := profileAction(v, rest[0], common.HexToAddress(rest[1]))
	if err != nil {
		return err
	}
	if rest[0] == "init" {
		if err := t.Printf("Profile created. Back up this vault before sharing the meta-address.\n"); err != nil {
			return err
		}
	}
	_, err = fmt.Println(meta)
	return err
}

func (s *vaultSession) stealthMenu() error {
	line, err := s.t.ReadLine("Stealth: init | show | scan (Enter to go back): ")
	if err != nil {
		return err
	}
	action := strings.TrimSpace(line)
	switch action {
	case "":
		return nil
	case "scan":
		return s.scanStealth()
	case "init", "show":
	default:
		return errors.New("choose init, show or scan")
	}
	addr, err := s.selectAccount("Stealth profile account number (Enter to go back): ")
	if err != nil || addr == nil {
		return err
	}
	meta, err := profileAction(s.vault, action, *addr)
	if err != nil {
		return err
	}
	if action == "init" {
		if err := s.t.Printf("Profile created. Back up this vault before sharing the meta-address.\n"); err != nil {
			return err
		}
	}
	if err := s.t.Printf("%s\n", meta); err != nil {
		return err
	}
	return s.copyPublic([]byte(meta), "Select and copy the public meta-address shown above.")
}
