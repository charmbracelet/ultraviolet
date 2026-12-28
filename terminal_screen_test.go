package uv

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// The cursor position set before a frame must be written by that frame's
// Flush, not by the next one.
func TestTerminalScreenCursorMoveSameFrame(t *testing.T) {
	var out bytes.Buffer
	s := NewTerminalScreen(&out, Environ{"TERM=xterm-256color"})
	s.Resize(20, 3)
	s.EnterAltScreen()
	s.ShowCursor()

	for _, x := range []int{4, 5, 6} {
		out.Reset()
		s.SetCell(0, 0, &Cell{Content: "a", Width: 1})
		s.SetCursorPosition(x, 0)
		s.Render()
		if err := s.Flush(); err != nil {
			t.Fatal(err)
		}
		want := ansi.CursorPosition(x+1, 1)
		if !strings.Contains(out.String(), want) {
			t.Errorf("x=%d: output %q does not contain %q", x, out.String(), want)
		}
	}
}

// Reset followed by Flush (what Terminal.Stop does) must leave the cursor at
// the bottom of the screen, not move it back to the application's cursor.
func TestTerminalScreenResetLeavesCursorAtBottom(t *testing.T) {
	var out bytes.Buffer
	s := NewTerminalScreen(&out, Environ{"TERM=xterm-256color"})
	s.Resize(20, 3)
	s.EnterAltScreen()
	s.ShowCursor()
	s.SetCursorPosition(6, 0)
	s.Render()
	_ = s.Flush()

	out.Reset()
	s.Reset()
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	bottom := ansi.CursorPosition(1, 3)
	if !strings.Contains(got, bottom) {
		t.Errorf("output %q does not move to bottom %q", got, bottom)
	}
	if i := strings.LastIndex(got, bottom); strings.Contains(got[i+len(bottom):], ansi.CursorPosition(7, 1)) {
		t.Errorf("output %q moves the cursor back after Reset", got)
	}
}

