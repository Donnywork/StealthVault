package tty

import "golang.org/x/sys/unix"

// flushInput discards unread terminal input (tcflush(fd, TCIFLUSH)).
func flushInput(fd int) error {
	return unix.IoctlSetInt(fd, unix.TCFLSH, unix.TCIFLUSH)
}

// setReadTimeout makes read(2) on a raw terminal return 0 bytes after
// deciseconds of silence (VMIN=0, VTIME=deciseconds).
func setReadTimeout(fd int, deciseconds uint8) error {
	t, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return err
	}
	t.Cc[unix.VMIN] = 0
	t.Cc[unix.VTIME] = deciseconds
	return unix.IoctlSetTermios(fd, unix.TCSETS, t)
}
