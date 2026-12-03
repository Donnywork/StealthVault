package main

import (
	"errors"
	"flag"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/tty"
)

func parseAge(text string) (time.Duration, error) {
	digits, ok := strings.CutSuffix(text, "d")
	n, err := strconv.ParseUint(digits, 10, 64)
	if !ok || err != nil || n == 0 || n > math.MaxInt64/uint64(24*time.Hour) {
		return 0, usageErr("enter a positive whole number of days followed by d")
	}
	return time.Duration(n) * 24 * time.Hour, nil
}

func cmdHistory(args []string) error {
	if len(args) == 0 || args[0] != "clear" {
		fs := commandFlags("history")
		if err := parseFlags(fs, args); err != nil {
			return err
		}
		return usageErr("use history clear -all or -older-than Nd")
	}
	count := 0
	var age time.Duration
	st, rest, err := commonFlags("history", args[1:], func(fs *flag.FlagSet) {
		fs.BoolFunc("all", "remove all transaction records", func(value string) error {
			count++
			if value != "true" {
				return errors.New("-all must be true")
			}
			return nil
		})
		fs.Func("older-than", "remove transactions older than Nd", func(text string) error {
			count++
			var err error
			age, err = parseAge(text)
			return err
		})
	})
	if err != nil {
		return err
	}
	if count != 1 || len(rest) != 0 {
		return usageErr("choose exactly one of -all or -older-than Nd")
	}
	return withVault(st, false, func(t *tty.TTY, v *keystore.Vault) error {
		_, err := confirmClear(t, v, age, time.Now())
		return err
	})
}

func confirmClear(t approvalTerminal, v *keystore.Vault, age time.Duration, now time.Time) (map[int64]bool, error) {
	var cutoff *time.Time
	scope := "All transactions"
	if age != 0 {
		instant := now.UTC().Add(-age)
		cutoff = &instant
		scope = "Signed strictly before " + instant.Local().Format("2006-01-02 15:04:05.000000000 -07:00")
	}
	ids := v.Matching(cutoff)
	remaining := v.HistoryCount() - len(ids)
	err := t.Printf("Transaction history in %q\n%s across all accounts.\nTo remove: %d. Remaining: %d.\nRemoved responses will no longer be recoverable from this vault. Earlier vault copies and previously shared responses keep their own copies.\n", v.Path(), scope, len(ids), remaining)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	if err := v.CheckSave(); err != nil {
		return nil, err
	}
	ok, err := t.ConfirmCode("clear these transactions")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, t.Printf("Cancelled.\n")
	}
	if err := v.Clear(ids); err != nil {
		return nil, err
	}
	return ids, t.Printf("Removed %d transaction records. Remaining: %d.\n", len(ids), remaining)
}

func (s *vaultSession) clearHistory() error {
	prompt := "Clear Transaction history: 30d | 90d | 365d | custom | all (Enter to cancel): "
	custom := false
	for {
		choice, err := s.t.ReadLine(prompt)
		choice = strings.TrimSpace(choice)
		if err != nil || choice == "" {
			return err
		}
		if custom {
			choice += "d"
		} else {
			switch choice {
			case "all":
				return s.confirmCleanup(s.t, 0, time.Now())
			case "custom":
				custom = true
				prompt = "Number of days (Enter to cancel): "
				continue
			}
		}
		age, err := parseAge(choice)
		if err == nil {
			return s.confirmCleanup(s.t, age, time.Now())
		}
		message := "Enter a duration such as 30d, or choose all."
		if custom {
			message = "Enter a positive whole number of days."
		}
		if err := s.t.Printf("%s\n", message); err != nil {
			return err
		}
	}
}

func (s *vaultSession) confirmCleanup(t approvalTerminal, age time.Duration, now time.Time) error {
	removed, err := confirmClear(t, s.Vault, age, now)
	if removed[s.responseID] {
		s.dismiss()
	}
	return err
}
