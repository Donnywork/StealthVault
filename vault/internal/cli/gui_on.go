//go:build !nogui && !server

package cli

import (
	"fmt"
	"os"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/gui"
	"github.com/Donnywork/localvault/internal/keystore"
)

func launchDefault() int {
	store, _, err := commonFlags("svault", nil, nil)
	if err == nil {
		err = gui.Run(store, func(v *keystore.Vault, r *envelope.ScanRequest) ([]envelope.Match, error) {
			return matchScanRequest(v, r)
		})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "svault:", err)
		return exitError
	}
	return exitOK
}
