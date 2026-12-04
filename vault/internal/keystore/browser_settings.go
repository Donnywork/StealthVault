package keystore

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// BrowserWalletTag identifies this vault or one approved address in local
// computer settings without storing a public address outside the locked vault.
func (v *Vault) BrowserWalletTag(value string) string {
	mac := hmac.New(sha256.New, v.master)
	mac.Write([]byte("stealthvault/browser-wallet/v1\x00"))
	mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}
