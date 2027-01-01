package uv

import (
	"sync/atomic"

	"github.com/charmbracelet/x/ansi"
)

var defaultWidth atomic.Uint32

func init() { SetDefaultWidthMethod(ansi.GraphemeWidth) }

// DefaultWidthMethod returns the method the process lays out text with when
// nothing more specific is known. It is [ansi.GraphemeWidth] unless changed
// with [SetDefaultWidthMethod].
func DefaultWidthMethod() ansi.Method {
	return ansi.Method(defaultWidth.Load()) //nolint:gosec // only set from a Method
}

// SetDefaultWidthMethod sets the process-wide default. It is meant for
// whatever owns the terminal, and should match how that terminal measures text.
func SetDefaultWidthMethod(m ansi.Method) { defaultWidth.Store(uint32(m)) }
