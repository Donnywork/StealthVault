package cli

import (
	"errors"
	"fmt"

	"github.com/Donnywork/localvault/internal/chromereg"
	"github.com/Donnywork/localvault/internal/ipc"
)

func cmdBrowser(args []string) error {
	fs := commandFlags("browser")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.Arg(0) != "install" || fs.NArg() > 2 {
		return usageErr("expected browser install [EXTENSION_ID]")
	}
	id := fs.Arg(1)
	if fs.NArg() == 2 && !chromereg.ValidID(id) {
		return usageErr(chromereg.ErrExtensionID.Error())
	}
	owner, err := ipc.ReserveRegistration()
	if err != nil {
		return err
	}
	defer owner.Close()
	id, err = chromereg.Register(id)
	if errors.Is(err, chromereg.ErrExtensionID) {
		return usageErr("run svault browser install EXTENSION_ID with the wallet ID from chrome://extensions")
	}
	if err != nil {
		return err
	}
	fmt.Println("Registered StealthVault with Chrome for wallet", id)
	return nil
}
