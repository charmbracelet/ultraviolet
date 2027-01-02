package uv

import (
	"sync/atomic"

	"github.com/charmbracelet/x/ansi"
)

var defaultWidth atomic.Uint32

func init() { SetDefaultWidthMethod(ansi.GraphemeWidth) }

// DefaultWidthMethod returns the method the process lays out text with, which
// Lip Gloss follows. It is [ansi.GraphemeWidth] unless changed with
// [SetDefaultWidthMethod]. Screens and buffers have their own method, and don't
// use it.
//
// Experimental: this may change or go away in any release.
func DefaultWidthMethod() ansi.Method {
	return ansi.Method(defaultWidth.Load()) //nolint:gosec // only set from a Method
}

// SetDefaultWidthMethod sets the process-wide default. It is meant for whatever
// owns the process's terminal, and should match how that measures text. A
// process that draws on several terminals can't use it for all of them.
//
// Experimental: this may change or go away in any release.
func SetDefaultWidthMethod(m ansi.Method) { defaultWidth.Store(uint32(m)) }
