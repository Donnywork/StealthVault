package vaultlock

import "golang.org/x/sys/unix"

func renameNew(dirfd int, from, to string) error {
	return unix.RenameatxNp(dirfd, from, dirfd, to, unix.RENAME_EXCL)
}
