//go:build darwin || linux

package keystore

import "golang.org/x/sys/unix"

// Opening a FIFO must not block before InspectKey checks its file type.
const keyOpenFlags = unix.O_NONBLOCK
