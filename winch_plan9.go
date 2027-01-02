package uv

import (
	"os"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"
)

// Plan 9 has no SIGWINCH. A terminal emulator such as vt(1) only updates the
// size in /env, so we poll it.
const winchPollInterval = 250 * time.Millisecond

// winchNote is the signal value that stands for a window size change.
const winchNote = syscall.Note("window size changed")

// pollWinch calls notify after each change of the terminal size, until done is
// closed or notify returns false.
func pollWinch(f term.File, done <-chan struct{}, notify func() bool) {
	t := time.NewTicker(winchPollInterval)
	defer t.Stop()

	w, h, _ := term.GetSize(f.Fd())
	for {
		select {
		case <-done:
			return
		case <-t.C:
		}

		nw, nh, err := term.GetSize(f.Fd())
		if err != nil || (nw == w && nh == h) {
			continue
		}
		w, h = nw, nh
		if !notify() {
			return
		}
	}
}

func (n *SizeNotifier) start() error {
	n.m.Lock()
	defer n.m.Unlock()
	if n.f == nil || !term.IsTerminal(n.f.Fd()) {
		return ErrNotTerminal
	}
	if n.done != nil {
		return nil
	}

	done := make(chan struct{})
	n.done = done
	go pollWinch(n.f, done, func() bool {
		select {
		case n.sig <- os.Signal(winchNote):
			return true
		case <-done:
			return false
		}
	})
	return nil
}

func (n *SizeNotifier) stop() error {
	n.m.Lock()
	defer n.m.Unlock()
	if n.done != nil {
		close(n.done)
		n.done = nil
	}
	return nil
}

func (n *SizeNotifier) getWindowSize() (cells Size, pixels Size, err error) {
	n.m.Lock()
	defer n.m.Unlock()

	ws, err := getWinsize(n.f, nil)
	if err != nil {
		return Size{}, Size{}, err
	}
	cells = Size{Width: int(ws.Col), Height: int(ws.Row)}
	pixels = Size{Width: int(ws.Xpixel), Height: int(ws.Ypixel)}
	return cells, pixels, nil
}
