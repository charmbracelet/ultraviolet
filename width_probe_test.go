package uv

import (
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
		{"emoji wider than any we know", "\x1b[5;1R\x1b[5;6R\x1b[5;10R\x1b[5;5R\x1b[?1;2c", 0, false},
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

func TestWidthProbeQuery(t *testing.T) {
	t.Parallel()
	var p WidthProbe
	want := "\x1b7\x1b[?7l\x1b[6n" +
		"     \x1b[6n\x1b8\x1b[K" +
		"1\ufe0f\u20e3\x1b[6n\x1b8\x1b[K" +
		"स्त्री\x1b[6n\x1b8\x1b[K" +
		"\x1b[?7h\x1b[c"
	if got := p.Query(); got != want {
		t.Errorf("Query() = %q, want %q", got, want)
	}
}

// feed passes the decoded input to the probe, and returns what it left alone.
func feed(p *WidthProbe, input string) (others []Event) {
	var d EventDecoder
	for buf := []byte(input); len(buf) > 0; {
		n, ev := d.Decode(buf)
		if !p.Handle(ev) {
			others = append(others, ev)
		}
		buf = buf[n:]
	}
	return others
}

const kittyReply = "\x1b[1;1R\x1b[1;6R\x1b[1;3R\x1b[1;2R\x1b[?62c"

// Cursor positions the probe didn't ask for must not lead to a wrong answer.
func TestWidthProbeStrayReports(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, reply string
		known       bool
	}{
		{"on another row", "\x1b[1;1R\x1b[1;6R\x1b[9;2R\x1b[1;3R\x1b[1;2R\x1b[?62c", true},
		{"on the same row", "\x1b[5;1R\x1b[5;6R\x1b[5;2R\x1b[5;3R\x1b[5;2R\x1b[?62c", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var p WidthProbe
			_ = p.Query()
			if others := feed(&p, tt.reply); len(others) != 1 {
				t.Errorf("program got %v, want one cursor position", others)
			}
			if got, known := p.Widths(); known != tt.known || known && got != ansi.GraphemeWidth {
				t.Errorf("Widths() = %d, %v, want known %v", got, known, tt.known)
			}
		})
	}
}

func TestWidthProbeReuse(t *testing.T) {
	t.Parallel()
	var p WidthProbe
	if others := feed(&p, kittyReply); len(others) == 0 || p.Done() {
		t.Error("a probe that wasn't sent took the program's events")
	}
	_ = p.Query()
	feed(&p, "\x1b[5;1R\x1b[5;6R") // never finished
	for _, tt := range []struct {
		reply string
		want  ansi.Method
	}{
		{"\x1b[5;1R\x1b[5;6R\x1b[5;3R\x1b[5;4R\x1b[?1;2c", ansi.NoMarksWidth},
		{kittyReply, ansi.GraphemeWidth},
	} {
		_ = p.Query()
		if p.Done() {
			t.Error("done before the terminal answered")
		}
		if others := feed(&p, tt.reply); len(others) > 0 {
			t.Errorf("program got %v", others)
		}
		if got, known := p.Widths(); !known || got != tt.want {
			t.Errorf("Widths() = %d, %v, want %d", got, known, tt.want)
		}
	}
}

// Late answers still count, but F3 has to work if they never come.
func TestWidthProbeLate(t *testing.T) {
	t.Parallel()
	f3 := KeyPressEvent{Code: KeyF3}
	var p WidthProbe
	_ = p.Query()
	if !p.Handle(f3) {
		t.Error("F3 got through while it can be the answer")
	}
	p.first = p.first.Add(-probeKeyTimeout)
	if p.Handle(f3) {
		t.Error("F3 is still taken for an answer")
	}
	if others := feed(&p, "\x1b[5;1R\x1b[5;6R\x1b[5;3R\x1b[5;2R\x1b[?62c"); len(others) > 0 {
		t.Errorf("program got late answers: %v", others)
	}
	if got, known := p.Widths(); !known || got != ansi.GraphemeWidth {
		t.Errorf("Widths() = %d, %v, want %d", got, known, ansi.GraphemeWidth)
	}
}
