package tty

import "golang.org/x/sys/unix"

// fread is FREAD from <sys/fcntl.h>; TIOCFLUSH with FREAD flushes input.
const fread = 0x0001

// flushInput discards unread terminal input (tcflush(fd, TCIFLUSH)).
func flushInput(fd int) error {
	return unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, fread)
}

// setReadTimeout makes read(2) on a raw terminal return 0 bytes after
// deciseconds of silence (VMIN=0, VTIME=deciseconds).
func setReadTimeout(fd int, deciseconds uint8) error {
	t, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		return err
	}
	t.Cc[unix.VMIN] = 0
	t.Cc[unix.VTIME] = deciseconds
	return unix.IoctlSetTermios(fd, unix.TIOCSETA, t)
}
