package uv

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/muesli/cancelreader"
)

// NewCancelReader creates a new [cancelreader.CancelReader] that provides a
// cancelable reader interface that can be used to cancel reads.
//
// Plan 9 has no select or poll. But a note to a process interrupts its system
// call, so this is how a blocked read of a file is canceled. Readers that are
// not a file cannot be canceled.
func NewCancelReader(r io.Reader) (cancelreader.CancelReader, error) {
	f, ok := r.(*os.File)
	if !ok {
		return cancelreader.NewReader(r) //nolint:wrapcheck
	}
	return &noteCancelReader{file: f}, nil
}

const (
	// cancelNote interrupts a read. The Go runtime ignores notes that it does
	// not know.
	cancelNote = "cancel read"

	// cancelRetry is the time between two notes. A note that arrives just
	// before the read call starts does not interrupt it, so one may not be
	// enough.
	cancelRetry = 5 * time.Millisecond

	// cancelTimeout is how long Cancel waits for the read to end.
	cancelTimeout = 500 * time.Millisecond
)

type noteCancelReader struct {
	file *os.File

	mu       sync.Mutex
	canceled bool
	pid      int           // process that runs the read, 0 if there is none
	done     chan struct{} // closed when the read has ended
}

// Read implements [io.Reader].
func (r *noteCancelReader) Read(p []byte) (int, error) {
	// The note must go to the process that does the system call.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	done := make(chan struct{})
	r.mu.Lock()
	if r.canceled {
		r.mu.Unlock()
		return 0, cancelreader.ErrCanceled
	}
	r.pid = os.Getpid()
	r.done = done
	r.mu.Unlock()

	defer func() {
		r.mu.Lock()
		r.pid = 0
		r.mu.Unlock()
		close(done)
	}()

	for {
		n, err := r.file.Read(p)
		if n > 0 || err == nil {
			return n, nil
		}

		r.mu.Lock()
		canceled := r.canceled
		r.mu.Unlock()
		if canceled {
			return 0, cancelreader.ErrCanceled
		}
		if errors.Is(err, syscall.EINTR) {
			continue // another note, such as an interrupt
		}
		return n, err //nolint:wrapcheck
	}
}

// Cancel implements [cancelreader.CancelReader].
func (r *noteCancelReader) Cancel() bool {
	r.mu.Lock()
	r.canceled = true
	done := r.done
	r.mu.Unlock()

	timeout := time.After(cancelTimeout)
	for r.postNote() {
		select {
		case <-done:
			return true
		case <-timeout:
			return false
		case <-time.After(cancelRetry):
		}
	}
	return true
}

// postNote interrupts the read. It returns false if there is no read.
func (r *noteCancelReader) postNote() bool {
	// The lock keeps the process in Read while we send the note.
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pid == 0 {
		return false
	}
	_ = os.WriteFile(fmt.Sprintf("/proc/%d/note", r.pid), []byte(cancelNote), 0)
	return true
}

// Close implements [io.Closer].
func (r *noteCancelReader) Close() error {
	return nil
}
