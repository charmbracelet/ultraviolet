package uv

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestC1ControlCharactersAreDropped(t *testing.T) {
	for name, tt := range map[string]struct{ in, want string }{
		"clear":                 {"a\u009b2Jb", "a2Jb"},
		"title":                 {"a\u009d0;t\u009cb", "a0;tb"},
		"first":                 {"\u009b2Jb", "2Jb"},
		"last":                  {"ab\u009b", "ab"},
		"after a style":         {"a\x1b[31m\u009b2J", "a\x1b[31m2J\x1b[m"},
		"after a wide one":      {"日\u009b2J", "日2J"},
		"before a mark":         {"a\u009b\u0301b", "a\u0301b"},
		"before a cut-off rune": {"a\u009d\xc2", "a\xc2"},
		"first, cut-off rune":   {"\u009b\xe4\xb8", "\xe4\xb8"},
		"in an APC string":      {"\x1b_x\u009b2J\x1b\\a", "a"},
		"after a cut-off rune":  {"a\xf0\u009b", "a\xf0"},
		"reset after one":       {"a\xf0\x1bc", "a\xf0"},
		"in a URL":              {"\x1b]8;;http://x/\u009b2J\x07a\x1b]8;;\x07", "a"},
		"in link parameters":    {"\x1b]8;id=\u0083;http://x\x07a\x1b]8;;\x07", "a"},
		"text":                  {"é\u00a0ÿ", "é\u00a0ÿ"},
	} {
		for method, m := range map[string]ansi.Method{"grapheme": ansi.GraphemeWidth, "wc": ansi.WcWidth} {
			t.Run(name+"/"+method, func(t *testing.T) {
				screen := NewScreenBuffer(12, 1)
				screen.Method = m
				NewStyledString(tt.in).Draw(screen, screen.Bounds())
				if got := strings.TrimRight(screen.Render(), " "); got != tt.want {
					t.Errorf("drawn: got %q, want %q", got, tt.want)
				}
				if got := NewStyledString(tt.in).Lines(m)[0].Render(); strings.TrimRight(got, " ") != tt.want {
					t.Errorf("as a line: got %q, want %q", got, tt.want)
				}
			})
		}
	}

	// All 32, wherever they are in the text.
	for r := rune(0x80); r < 0xa0; r++ {
		screen := NewScreenBuffer(12, 1)
		NewStyledString(string(r)+"a"+string(r)+"b"+string(r)).Draw(screen, screen.Bounds())
		if got := screen.Render(); strings.ContainsRune(got, r) {
			t.Errorf("%U is left in %q", r, got)
		}
	}
}

func TestC1ControlCharactersNeverReachTheOutput(t *testing.T) {
	parts := []string{
		"a", " ", "世", "e\u0301", "\u0301", "\u200d", "\ufe0f", "😀", "\xc2", "\xe4\xb8", "\n",
		"\x1b[31m", "\x1b[m", "\x1b_", "\x1bP", "\x1bX", "\x1b^", "\x1b\\", "\x1b]8;;http://x/", "\x1b]8;id=", ";", "\x07", "2J",
		"\u009b", "\u009d", "\u009c", "\u0090", "\u0098", "\u009e", "\u009f", "\u0085",
		"\xf0", "\x1bc", "\x1b[2J", "\x1b]2;x\x07",
	}
	rng := rand.New(rand.NewPCG(3, 4))
	for range 40000 {
		var b strings.Builder
		for range 1 + rng.IntN(10) {
			b.WriteString(parts[rng.IntN(len(parts))])
		}
		for _, m := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
			text := NewStyledString(b.String())
			screen := NewScreenBuffer(1+rng.IntN(12), 2)
			screen.Method = m
			text.Draw(screen, screen.Bounds())
			outputs := []string{screen.Render()}
			for _, line := range text.Lines(m) {
				outputs = append(outputs, line.Render())
			}
			for _, out := range outputs {
				// The commands of the parts, which the renderer never writes.
				if hasC1(out) || strings.Contains(out, "\x1bc") || strings.Contains(out, "\x1b[2J") || strings.Contains(out, "\x1b]2;") {
					t.Fatalf("method %d: %q draws as %q", m, b.String(), out)
				}
			}
		}
	}
}

func TestStringsWithAnEightBitStartAreDropped(t *testing.T) {
	// The cut-off rune before the APC string would make U+009F with its start.
	for _, in := range []string{"\x9fx\x1b\\a", "\xc2\x1b[m\x9fx\x1b\\a"} {
		for _, m := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
			screen := NewScreenBuffer(12, 1)
			screen.Method = m
			NewStyledString(in).Draw(screen, screen.Bounds())
			if got := screen.Render(); strings.Contains(got, "\x9f") {
				t.Errorf("method %d: %q draws as %q", m, in, got)
			}
		}
	}
}
