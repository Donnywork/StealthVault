package tty

import "golang.org/x/sys/unix"

// fread is FREAD from <sys/fcntl.h>; TIOCFLUSH with FREAD flushes input.
const fread = 0x0001

const getTermios = unix.TIOCGETA
const setTermios = unix.TIOCSETA

// flushInput discards unread terminal input (tcflush(fd, TCIFLUSH)).
func flushInput(fd int) error {
	return unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, fread)
}
