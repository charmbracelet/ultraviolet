package uv

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
	"time"

	"github.com/muesli/cancelreader"
)

// A waiting read is parked in the runtime's poller, not in a system call.
func TestCancelReaderParks(t *testing.T) {
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pr.Close() //nolint:errcheck
	defer pw.Close() //nolint:errcheck
	pr.Fd()          // in blocking mode, as a terminal is

	r, err := NewCancelReader(pr)
	if err != nil {
		t.Fatal(err)
	}

	type result struct {
		s   string
		err error
	}
	results := make(chan result)
	go func() {
		p := make([]byte, 4)
		for {
			n, err := r.Read(p)
			results <- result{string(p[:n]), err}
			if err != nil {
				return
			}
		}
	}()

	parked := regexp.MustCompile(`\[IO wait[^\]]*\]:\n(?:.+\n)*?.*parkedReader.*Read`)
	waits := func() {
		t.Helper()
		stacks := make([]byte, 1<<20)
		for range 200 {
			if parked.Match(stacks[:runtime.Stack(stacks, true)]) {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("a read is not parked:\n%s", stacks[:runtime.Stack(stacks, true)])
	}
	reads := func(want string, wantErr error) {
		t.Helper()
		select {
		case got := <-results:
			if got.s != want || !errors.Is(got.err, wantErr) {
				t.Fatalf("read %q, %v; want %q, %v", got.s, got.err, want, wantErr)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no read of %q", want)
		}
	}

	waits()
	if _, err := io.WriteString(pw, "abcdefghij"); err != nil { // more than one read takes
		t.Fatal(err)
	}
	reads("abcd", nil)
	reads("efgh", nil)
	reads("ij", nil)

	waits()
	if !r.Cancel() {
		t.Fatal("not canceled")
	}
	reads("", cancelreader.ErrCanceled)

	// What comes after a cancel is left for whoever reads next.
	if _, err := io.WriteString(pw, "rest"); err != nil {
		t.Fatal(err)
	}
	if n, err := r.Read(make([]byte, 4)); n != 0 || !errors.Is(err, cancelreader.ErrCanceled) {
		t.Fatalf("read %d bytes, %v after a cancel", n, err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}

	next, err := NewCancelReader(pr)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close() //nolint:errcheck
	p := make([]byte, 8)
	if n, err := next.Read(p); err != nil || string(p[:n]) != "rest" {
		t.Fatalf("the next reader got %q, %v", p[:n], err)
	}

	_ = pw.Close()
	if n, err := next.Read(p); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("read %d bytes, %v of a closed pipe", n, err)
	}
}

// A file epoll cannot watch goes to cancelreader.NewReader, which refuses it.
func TestCancelReaderFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(name, []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck

	r, err := NewCancelReader(f)
	if _, ok := r.(*parkedReader); ok || err == nil {
		t.Fatalf("got a %T, %v of a regular file", r, err)
	}
}
