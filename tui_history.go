package main

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Donnywork/localvault/internal/history"
	"github.com/Donnywork/localvault/internal/signer"
)

func (s *vaultSession) history() error {
	store, err := s.vault.History(false)
	if err != nil {
		return err
	}
	if store == nil {
		return s.t.Printf("No signing history yet.\n")
	}
	defer store.Close()
	var before int64
pages:
	for {
		entries, err := store.Page(before)
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			return s.t.Printf("No signing history yet.\n")
		}
		more := len(entries) > history.PageSize
		if more {
			entries = entries[:history.PageSize]
		}
		for _, e := range entries {
			r := e.Review
			if err := s.t.Printf("#%d  Signed  %s  %s ETH  nonce %d\n  From %s  To %s\n  Transaction hash: %s\n", e.ID, e.SignedAt.Local().Format(time.RFC3339), signer.FormatUnits(r.Value, 18), r.Nonce, r.From.Hex(), r.To.Hex(), e.Hash); err != nil {
				return err
			}
		}
		prompt := "Entry number (Enter to go back): "
		if more {
			prompt = "Entry number or next (Enter to go back): "
		}
		choice, err := s.t.ReadLine(prompt)
		choice = strings.TrimSpace(choice)
		if err != nil || choice == "" {
			return err
		}
		if more && choice == "next" {
			before = entries[len(entries)-1].ID
			continue
		}
		id, err := strconv.ParseInt(choice, 10, 64)
		if err == nil {
			for _, e := range entries {
				if e.ID == id {
					if err := s.historyDetail(e); err != nil {
						return err
					}
					continue pages
				}
			}
		}
		if err := s.reportActionError(errors.New("choose an entry number from this page")); err != nil {
			return err
		}
	}
}

func (s *vaultSession) historyDetail(e history.Entry) error {
	if err := s.t.Printf("Signed request %s\nTransaction hash: %s\n%s", e.RequestID, e.Hash, e.Review.Format()); err != nil {
		return err
	}
	for {
		action, err := s.t.ReadLine("Stored response: show | copy | save (Enter to go back): ")
		action = strings.TrimSpace(action)
		if err != nil || action == "" {
			return err
		}
		if err := s.reportActionError(s.writeResponse(action, e.Response)); err != nil {
			return err
		}
	}
}
