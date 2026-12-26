//go:build linux
// +build linux

package uv

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"time"

	"github.com/muesli/cancelreader"
	"golang.org/x/sys/unix"
)

// NewCancelReader creates a new [cancelreader.CancelReader] that provides a
// cancelable reader interface that can be used to cancel reads.
//
// It waits for a file the way Go waits for a socket, with the goroutine parked.
// [cancelreader.NewReader] waits in a system call of its own, which keeps the
// runtime's monitor awake after every read.
func NewCancelReader(r io.Reader) (cancelreader.CancelReader, error) {
	if file, ok := r.(cancelreader.File); ok {
		if r, err := newParkedReader(file); err == nil {
			return r, nil
		}
	}
	return cancelreader.NewReader(r) //nolint:wrapcheck
}

// parkedReader is a [cancelreader.CancelReader] of a file that epoll can watch.
type parkedReader struct {
	file cancelreader.File

	// epoll watches file alone, and the runtime epoll: file may be in blocking
	// mode, which it shares with every process that has the terminal open.
	epoll *os.File
	conn  syscall.RawConn
}

func newParkedReader(file cancelreader.File) (*parkedReader, error) {
	fd, err := unix.EpollCreate1(unix.EPOLL_CLOEXEC)
	if err != nil {
		return nil, fmt.Errorf("create epoll: %w", err)
	}

	err = unix.EpollCtl(fd, unix.EPOLL_CTL_ADD, int(file.Fd()), &unix.EpollEvent{Events: unix.EPOLLIN})
	if err == nil {
		err = unix.SetNonblock(fd, true) // [os.NewFile] hands only such files to the runtime
	}
	if err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("watch %s: %w", file.Name(), err)
	}

	r := &parkedReader{file: file, epoll: os.NewFile(uintptr(fd), "epoll")}
	r.conn, err = r.epoll.SyscallConn()
	if err == nil {
		err = r.epoll.SetReadDeadline(time.Time{}) // fails for a file the runtime does not watch
	}
	if err != nil {
		_ = r.epoll.Close()
		return nil, fmt.Errorf("wait for %s: %w", file.Name(), err)
	}
	return r, nil
}

// Read implements [io.Reader].
func (r *parkedReader) Read(p []byte) (int, error) {
	var events [1]unix.EpollEvent
	var waitErr error
	err := r.conn.Read(func(fd uintptr) bool {
		n, err := unix.EpollWait(int(fd), events[:], 0)
		for errors.Is(err, unix.EINTR) {
			n, err = unix.EpollWait(int(fd), events[:], 0)
		}
		waitErr = err
		return n > 0 || err != nil
	})
	switch {
	case errors.Is(err, os.ErrDeadlineExceeded):
		return 0, cancelreader.ErrCanceled
	case err != nil:
		return 0, fmt.Errorf("wait for %s: %w", r.file.Name(), err)
	case waitErr != nil:
		return 0, fmt.Errorf("wait for %s: %w", r.file.Name(), waitErr)
	}
	return r.file.Read(p) //nolint:wrapcheck
}

// Cancel implements [cancelreader.CancelReader].
func (r *parkedReader) Cancel() bool {
	return r.epoll.SetReadDeadline(time.Unix(1, 0)) == nil
}

// Close implements [io.Closer]. The file stays open.
func (r *parkedReader) Close() error {
	return r.epoll.Close() //nolint:wrapcheck
}
