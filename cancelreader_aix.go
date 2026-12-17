//go:build aix
// +build aix

package uv

import (
	"errors"
	"io"

	"github.com/muesli/cancelreader"
)

// NewCancelReader creates a new [cancelreader.CancelReader] that provides a
// cancelable reader interface that can be used to cancel reads.
//
// The cancelreader package cannot cancel a read on AIX, so this uses the select
// API for files. Readers that are not a file cannot be canceled.
func NewCancelReader(r io.Reader) (cancelreader.CancelReader, error) {
	if _, ok := r.(File); !ok {
		return cancelreader.NewReader(r) //nolint:wrapcheck
	}

	pr, err := newSelectPollReader(r)
	if err != nil {
		return nil, err
	}
	return &selectCancelReader{pollReader: pr}, nil
}

// selectCancelReader is a [cancelreader.CancelReader] that waits for input
// with a [pollReader] before it reads.
type selectCancelReader struct {
	pollReader
}

// Read implements [io.Reader].
func (r *selectCancelReader) Read(p []byte) (int, error) {
	if _, err := r.Poll(-1); err != nil {
		if errors.Is(err, ErrCanceled) {
			return 0, cancelreader.ErrCanceled
		}
		return 0, err
	}
	return r.pollReader.Read(p) //nolint:wrapcheck
}
