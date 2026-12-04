package keystore

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func checkPrivateVault(t *testing.T, file string) {
	t.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	// SDDL can abbreviate well-known accounts (e.g. LA) on the local machine.
	want, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Dir(file), file} {
		sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		if got := sd.String(); got != want.String() {
			t.Errorf("%s: security descriptor %s, want %s", path, got, want.String())
		}
	}
}
