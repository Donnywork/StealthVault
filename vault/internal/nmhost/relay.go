package nmhost

import (
	"context"
	"errors"
	"io"
	"sync"

	"github.com/Donnywork/localvault/internal/ipc"
)

// Run serves one Chrome port. Keep reading while the terminal reviews a
// request so a ping can complete and closing the port cancels pending work.
func Run(in io.ReadCloser, out io.Writer) error {
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	slots := make(chan struct{}, 32)
	var output sync.Mutex
	var writeErr error
	reply := func(body []byte) {
		output.Lock()
		defer output.Unlock()
		if ctx.Err() == nil {
			writeErr = ipc.WriteFrame(out, body)
			if writeErr != nil {
				cancel()
				in.Close()
			}
		}
	}
	var err error
	for {
		var body []byte
		body, err = ipc.ReadFrame(in)
		if err != nil {
			if err == io.EOF {
				err = nil
			}
			break
		}
		header, parseErr := Inspect(body)
		if header.ID == "" {
			err = parseErr
			break
		}
		select {
		case slots <- struct{}{}:
			workers.Go(func() {
				defer func() { <-slots }()
				resp, e := ipc.Exchange(ctx, body)
				switch {
				case errors.Is(e, ipc.ErrBrowserOff):
					resp = Error(header.ID, "browser_off", e.Error())
				case errors.Is(e, ipc.ErrUnavailable):
					resp = Error(header.ID, "unavailable", e.Error())
				case e != nil:
					resp = Error(header.ID, "internal", "Delivery interrupted. Check Transaction history before retrying")
				}
				reply(resp)
			})
		default:
			reply(Error(header.ID, "busy", "Too many pending requests"))
		}
	}
	cancel()
	workers.Wait()
	return errors.Join(err, writeErr)
}
