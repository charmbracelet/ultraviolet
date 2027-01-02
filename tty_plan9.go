package uv

import (
	"context"
	"os"
	"os/signal"
	"sync"
)

func openTTY() (inTty, outTty *os.File, err error) {
	inTty, err = os.OpenFile("/dev/cons", os.O_RDONLY, 0)
	if err != nil {
		return nil, nil, err //nolint:wrapcheck
	}
	outTty, err = os.OpenFile("/dev/cons", os.O_WRONLY, 0)
	if err != nil {
		_ = inTty.Close()
		return nil, nil, err //nolint:wrapcheck
	}
	return inTty, outTty, nil
}

// Plan 9 has no job control.
func suspend() error {
	return ErrPlatformNotSupported
}

var (
	winchMu sync.Mutex
	winchCs map[chan os.Signal]struct{}
)

// notifyWinch registers c for window size changes. [signal.Stop] does not
// unregister it: c then only gets a value if it has room for one.
func notifyWinch(c chan os.Signal, sigs ...os.Signal) {
	// Without sigs, Notify would relay all the notes.
	if len(sigs) > 0 {
		signal.Notify(c, sigs...)
	}

	winchMu.Lock()
	defer winchMu.Unlock()
	if winchCs == nil {
		winchCs = make(map[chan os.Signal]struct{})
		go pollWinch(os.Stdout, nil, func() bool {
			winchMu.Lock()
			defer winchMu.Unlock()
			for c := range winchCs {
				select {
				case c <- winchNote:
				default:
				}
			}
			return true
		})
	}
	winchCs[c] = struct{}{}
}

func notifyWinchContext(ctx context.Context, sigs ...os.Signal) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	stop := cancel
	if len(sigs) > 0 {
		var stopSigs context.CancelFunc
		ctx, stopSigs = signal.NotifyContext(ctx, sigs...)
		stop = func() {
			stopSigs()
			cancel()
		}
	}

	go pollWinch(os.Stdout, ctx.Done(), func() bool {
		cancel()
		return false
	})
	return ctx, stop
}
