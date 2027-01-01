package uv

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestDefaultWidthMethod(t *testing.T) {
	if got := DefaultWidthMethod(); got != ansi.GraphemeWidth {
		t.Errorf("default = %d, want GraphemeWidth", got)
	}
	defer SetDefaultWidthMethod(ansi.GraphemeWidth)
	for _, m := range []ansi.Method{ansi.WcWidth, ansi.NoMarksWidth} {
		SetDefaultWidthMethod(m)
		if got := DefaultWidthMethod(); got != m {
			t.Errorf("default = %d, want %d", got, m)
		}
	}
}

// Text has to take the cells in the buffer that the method says it does.
func TestStyledStringWidthMethods(t *testing.T) {
	t.Parallel()
	for _, m := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth, ansi.CappedWidth, ansi.CappedNoMarksWidth, ansi.NoMarksWidth} {
		for _, text := range []string{"स्त्री", "👨‍👩‍👧‍👦", "❤️", "1️⃣", "कि"} {
			scr := NewScreenBuffer(20, 1)
			scr.Method = m
			NewStyledString(text+"|").Draw(scr, scr.Bounds())
			x := m.StringWidth(text)
			if c := scr.CellAt(x, 0); c == nil || c.Content != "|" {
				t.Errorf("method %d: nothing after %q at column %d: %q", m, text, x, strings.TrimSpace(scr.Render()))
			}
		}
	}
}
