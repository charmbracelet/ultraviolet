package uv

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestWidthProbe(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, reply string
		want        ansi.Method
		known       bool
	}{
		{"VTE", "\x1b[5;1R\x1b[5;6R\x1b[5;2R\x1b[5;5R\x1b[?62c", ansi.WcWidth, true},
		{"Terminal.app", "\x1b[5;1R\x1b[5;6R\x1b[5;3R\x1b[5;5R\x1b[?1;2c", ansi.WcWidth, true},
		{"kitty", "\x1b[5;1R\x1b[5;6R\x1b[5;3R\x1b[5;2R\x1b[?62c", ansi.GraphemeWidth, true},
		{"Ghostty", "\x1b[5;1R\x1b[5;6R\x1b[5;3R\x1b[5;3R\x1b[?62c", ansi.CappedWidth, true},
		{"WezTerm", "\x1b[5;1R\x1b[5;6R\x1b[5;2R\x1b[5;3R\x1b[?65c", ansi.CappedNoMarksWidth, true},
		{"tmux", "\x1b[5;1R\x1b[5;6R\x1b[5;3R\x1b[5;4R\x1b[?1;2c", ansi.NoMarksWidth, true},
		{"first row looks like F3", "\x1b[1;1R\x1b[1;6R\x1b[1;3R\x1b[1;4R\x1b[?1;2c", ansi.NoMarksWidth, true},
		{"text before the cursor", "\x1b[5;31R\x1b[5;36R\x1b[5;33R\x1b[5;34R\x1b[?1;2c", ansi.NoMarksWidth, true},
		{"no room before the margin", "\x1b[5;77R\x1b[5;80R\x1b[5;79R\x1b[5;80R\x1b[?1;2c", 0, false},
		{"no cursor reports", "\x1b[?1;2c", 0, false},
		{"unknown widths", "\x1b[5;1R\x1b[5;6R\x1b[5;9R\x1b[5;9R\x1b[?1;2c", 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var p WidthProbe
			_ = p.Query()
			var d EventDecoder
			var others []Event
			for buf := []byte("a" + tt.reply + "b\x1b[7;7R"); len(buf) > 0; {
				n, ev := d.Decode(buf)
				if !p.Handle(ev) {
					others = append(others, ev)
				}
				buf = buf[n:]
			}
			if got, known := p.Widths(); got != tt.want || known != tt.known {
				t.Errorf("Widths() = %d, %v, want %d, %v", got, known, tt.want, tt.known)
			}
			// Keys, and the program's own cursor query afterwards, still get through.
			if len(others) != 3 {
				t.Errorf("program got %v, want two keys and a cursor position", others)
			}
		})
	}
}

func TestWidthProbeCleansUp(t *testing.T) {
	t.Parallel()
	var p WidthProbe
	q := p.Query()
	for _, s := range []string{probeKeycap, probeConjunct} {
		if _, after, ok := strings.Cut(q, s); !ok || !strings.HasPrefix(after, "\x1b[6n\x1b8\x1b[K") {
			t.Errorf("%q is not measured and erased: %q", s, q)
		}
	}
}

// A terminal that never answers must not keep taking the program's events.
func TestWidthProbeExpires(t *testing.T) {
	t.Parallel()
	events := []Event{KeyPressEvent{Code: KeyF3}, CursorPositionEvent{X: 3}, PrimaryDeviceAttributesEvent{1}}
	for _, ev := range events {
		var p WidthProbe
		_ = p.Query()
		if !p.Handle(ev) {
			t.Errorf("%T got through while the answer can still come", ev)
		}
	}
	var p WidthProbe
	_ = p.Query()
	p.asked = p.asked.Add(-probeTimeout)
	for _, ev := range events {
		if p.Handle(ev) {
			t.Errorf("%T is still taken for an answer", ev)
		}
	}
	if _, known := p.Widths(); !p.Done() || known {
		t.Error("the probe should be done without an answer")
	}
}
