package uv

import (
	"sync/atomic"

	"github.com/charmbracelet/x/ansi"
)

// defaultWidth holds the method plus one, so zero means it was never set.
var defaultWidth atomic.Uint32

// DefaultWidthMethod returns the method the process lays out text with when
// nothing more specific is known. It is [ansi.GraphemeWidth] unless changed
// with [SetDefaultWidthMethod].
func DefaultWidthMethod() ansi.Method {
	if m := defaultWidth.Load(); m > 0 {
		return ansi.Method(m - 1) //nolint:gosec
	}
	return ansi.GraphemeWidth
}

// SetDefaultWidthMethod sets the process-wide default. It is meant for
// whatever owns the terminal, and should match how that terminal measures text.
func SetDefaultWidthMethod(m ansi.Method) { defaultWidth.Store(uint32(m) + 1) }
