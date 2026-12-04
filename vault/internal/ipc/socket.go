package ipc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var ErrBrowserOff = errors.New("The browser wallet is off in StealthVault")

var ErrUnavailable = errors.New("StealthVault is not accepting requests")

type Handler func(context.Context, []byte) []byte

type Server struct {
	listener *net.UnixListener
	owner    *os.File
	cancel   context.CancelFunc
	workers  sync.WaitGroup
}

// Listen reserves the shared endpoint across vaults and processes. A kernel
// lock lets the next owner safely remove a socket left behind by a crash.
func Listen(handle Handler) (*Server, error) {
	dir, err := runtimeDir()
	if err != nil {
		return nil, err
	}
	return listenIn(dir, handle)
}

// An open lock records an explicit Off without listening on any socket.
// The kernel drops it if the desktop quits or crashes.
func MarkBrowserOff() (*os.File, error) {
	dir, err := runtimeDir()
	if err != nil {
		return nil, err
	}
	if err := ensureDirectory(dir); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "browser-off"), os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err := lockOffMarker(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
func unavailableIn(dir string) error {
	f, err := os.OpenFile(filepath.Join(dir, "browser-off"), os.O_RDWR, 0)
	if err == nil {
		defer f.Close()
		if isLockBusy(lockOwner(f)) {
			return ErrBrowserOff
		}
	}
	return ErrUnavailable
}
func ensureDirectory(dir string) error {
	if err := makeDirectory(dir); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return checkDirectory(dir)
}

// ReserveRegistration holds the same exclusive lock as a browser listener.
// A CLI re-pair cannot switch Chrome origins while an unlocked session is
// still serving accounts shared with the previous wallet.
func ReserveRegistration() (*os.File, error) {
	dir, err := runtimeDir()
	if err != nil {
		return nil, err
	}
	return reserveOwner(dir)
}

func reserveOwner(dir string) (*os.File, error) {
	if err := ensureDirectory(dir); err != nil {
		return nil, err
	}
	owner, err := os.OpenFile(filepath.Join(dir, "owner"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := lockOwner(owner); err != nil {
		owner.Close()
		return nil, fmt.Errorf("cannot claim browser listener (lock the vault or turn off browser listening first): %w", err)
	}
	return owner, nil
}

func listenIn(dir string, handle Handler) (*Server, error) {
	owner, err := reserveOwner(dir)
	if err != nil {
		return nil, err
	}
	listener, err := bind(dir)
	if err != nil {
		owner.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{listener: listener, owner: owner, cancel: cancel}
	s.workers.Go(func() { s.serve(ctx, handle) })
	return s, nil
}

func bind(dir string) (*net.UnixListener, error) {
	path := filepath.Join(dir, "link")
	info, err := os.Lstat(path)
	switch {
	case err == nil && info.Mode()&os.ModeSocket == 0:
		return nil, errors.New("unexpected file at local socket path")
	case err == nil:
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := protectSocket(path); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

func (s *Server) Close() {
	s.cancel()
	s.listener.Close()
	s.workers.Wait()
	s.owner.Close()
}

func (s *Server) serve(ctx context.Context, handle Handler) {
	// Bound idle or partial connections as well as pending approvals.
	slots := make(chan struct{}, 64)
	for {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		c, err := s.listener.AcceptUnix()
		if err != nil {
			return
		}
		s.workers.Go(func() {
			defer func() { <-slots }()
			defer c.Close()
			serveOne(ctx, c, handle)
		})
	}
}

func serveOne(parent context.Context, c *net.UnixConn, handle Handler) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	stop := context.AfterFunc(parent, func() { c.SetReadDeadline(time.Now()) })
	defer stop()
	request, err := ReadFrame(c)
	if err != nil {
		return
	}
	c.SetReadDeadline(time.Time{})
	// Each relay opens one connection per request. Disconnects cancel a
	// queued review, including when Chrome terminates its native host.
	go func() {
		var extra [1]byte
		c.Read(extra[:])
		cancel()
	}()
	response := handle(ctx, request)
	if len(response) > 0 {
		c.SetWriteDeadline(time.Now().Add(2 * time.Second))
		WriteFrame(c, response)
	}
}

func Exchange(ctx context.Context, body []byte) ([]byte, error) {
	dir, err := runtimeDir()
	if err != nil {
		return nil, ErrUnavailable
	}
	return exchangeIn(ctx, dir, body)
}

func exchangeIn(ctx context.Context, dir string, body []byte) ([]byte, error) {
	if err := checkDirectory(dir); err != nil {
		return nil, ErrUnavailable
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	c, err := dialer.DialContext(ctx, "unix", filepath.Join(dir, "link"))
	if err != nil {
		return nil, unavailableIn(dir)
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if err := WriteFrame(c, body); err != nil {
		return nil, err
	}
	return ReadFrame(c)
}
