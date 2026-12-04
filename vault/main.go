// Command svault is StealthVault: a standalone, offline Ethereum signing vault.
//
// It keeps keys in an encrypted local keystore, decodes signing request
// envelopes produced by WalletChan, shows an independent review, and signs
// only after explicit local approval in the terminal or desktop window.
package main

import "github.com/Donnywork/localvault/internal/cli"

var version = "0.0.5-sa1"

func main() {
	cli.Main(version)
}
