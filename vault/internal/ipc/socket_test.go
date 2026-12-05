package ipc

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Donnywork/localvault/internal/envelope"
)

func TestFrames(t *testing.T) {
	for _, n := range []int{1, envelope.MaxSize} {
		body := bytes.Repeat([]byte{'x'}, n)
		var b bytes.Buffer
		if err := WriteFrame(&b, body); err != nil {
			t.Fatal(err)
		}
		if int(binary.NativeEndian.Uint32(b.Bytes())) != n {
			t.Fatal("wrong length")
		}
		got, err := ReadFrame(&b)
		if err != nil || !bytes.Equal(got, body) {
			t.Fatal("round trip", err)
		}
	}
	for _, v := range []uint32{0, envelope.MaxSize + 1, ^uint32(0)} {
		if _, err := ReadFrame(bytes.NewReader(binary.NativeEndian.AppendUint32(nil, v))); err == nil {
			t.Fatalf("accepted size %d", v)
		}
	}
	for _, b := range [][]byte{{1}, binary.NativeEndian.AppendUint32(nil, 2), append(binary.NativeEndian.AppendUint32(nil, 2), 'x')} {
		if _, err := ReadFrame(bytes.NewReader(b)); err != io.ErrUnexpectedEOF {
			t.Fatal("truncated frame", err)
		}
	}
}

func testDir(t *testing.T) string {
	t.Helper()
	// AF_UNIX path lengths are much shorter than normal filesystem paths.
	dir, err := os.MkdirTemp("", "sv-ipc-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	return filepath.Join(dir, "ipc")
}

func TestListenerLifecycle(t *testing.T) {
	dir := testDir(t)
	echo := func(_ context.Context, b []byte) []byte { return b }
	request := []byte("hello")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	checkOff := func() {
		t.Helper()
		if _, err := exchangeIn(ctx, dir, request); !errors.Is(err, ErrUnavailable) {
			t.Fatal(err)
		}
	}
	checkOff()
	reservation, err := reserveOwner(dir)
	if err != nil {
		t.Fatal(err)
	}
	if server, err := listenIn(dir, echo); err == nil {
		server.Close()
		t.Fatal("listener started while CLI registration was in progress")
	}
	reservation.Close()
	s, err := listenIn(dir, echo)
	if err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		got, err := exchangeIn(ctx, dir, request)
		if err != nil || !bytes.Equal(got, request) {
			t.Fatalf("exchange %q, %v", got, err)
		}
	}
	func() {
		defer s.Close()
		if reservation, err := reserveOwner(dir); err == nil {
			reservation.Close()
			t.Fatal("CLI registration was allowed during a listening session")
		}
		if other, err := listenIn(dir, echo); err == nil {
			other.Close()
			t.Fatal("second listener replaced owner")
		}
		check()
		info, err := os.Lstat(filepath.Join(dir, "link"))
		if err != nil || info.Mode()&os.ModeSocket == 0 {
			t.Fatalf("socket stat %v, %v", info, err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
			t.Fatal(info.Mode())
		}
	}()
	checkOff()
	path := filepath.Join(dir, "link")
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("socket left after close", err)
	}
	stale, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	stale.SetUnlinkOnClose(false)
	stale.Close()
	s, err = listenIn(dir, echo)
	if err != nil {
		t.Fatal("recover stale socket", err)
	}
	check()
	s.Close()
	if err := os.WriteFile(path, request, 0600); err != nil {
		t.Fatal(err)
	}
	if s, err := listenIn(dir, echo); err == nil {
		s.Close()
		t.Fatal("overwrote non-socket")
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, request) {
		t.Fatal("lost existing file", err)
	}
}

func TestRefuseUnprotectedDirectory(t *testing.T) {
	dir := testDir(t)
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if s, err := listenIn(dir, nil); err == nil {
		s.Close()
		t.Fatal("bound socket in an unprotected directory")
	}
	if _, err := exchangeIn(t.Context(), dir, []byte("test")); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestPeerDisconnectCancelsPending(t *testing.T) {
	dir := testDir(t)
	entered, left := make(chan struct{}), make(chan struct{})
	s, err := listenIn(dir, func(ctx context.Context, _ []byte) []byte {
		close(entered)
		<-ctx.Done()
		close(left)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := exchangeIn(ctx, dir, []byte("pending")); done <- err }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("request never arrived")
	}
	cancel()
	select {
	case <-left:
	case <-time.After(5 * time.Second):
		t.Fatal("disconnect missed")
	}
	if err := <-done; err == nil {
		t.Fatal("returned success after disconnect")
	}
}
