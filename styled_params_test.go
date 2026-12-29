package uv

import (
	"strings"
	"testing"
)

// A sequence can have more parameters than the parser keeps.
func TestStyledStringManyParameters(t *testing.T) {
	screen := NewScreenBuffer(1, 1)
	NewStyledString("\x1b["+strings.Repeat("1;", 40)+"ma").Draw(screen, screen.Bounds())
	if got := screen.CellAt(0, 0).Content; got != "a" {
		t.Fatalf("got %q, want %q", got, "a")
	}
}
