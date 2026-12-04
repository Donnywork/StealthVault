// Package ipc is the vault's only socket transport. Both sides use AF_UNIX
// and exchange the same bounded frames as Chrome native messaging.
package ipc

import (
	"encoding/binary"
	"errors"
	"io"

	"github.com/Donnywork/localvault/internal/envelope"
)

func ReadFrame(r io.Reader) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	size := binary.NativeEndian.Uint32(header[:])
	if size == 0 || size > envelope.MaxSize {
		return nil, errors.New("invalid native message length")
	}
	body := make([]byte, size)
	_, err := io.ReadFull(r, body)
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return body, err
}

func WriteFrame(w io.Writer, body []byte) error {
	if len(body) == 0 || len(body) > envelope.MaxSize {
		return errors.New("invalid native message length")
	}
	frame := make([]byte, 4+len(body))
	binary.NativeEndian.PutUint32(frame, uint32(len(body)))
	copy(frame[4:], body)
	n, err := w.Write(frame)
	if err == nil && n != len(frame) {
		return io.ErrShortWrite
	}
	return err
}
