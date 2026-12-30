package uv

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

func TestRendererKittyPlaceholderColors(t *testing.T) {
	mark := string([]rune{kitty.Placeholder, kitty.Diacritic(0), kitty.Diacritic(0)})
	// Adjacent IDs can map to the same palette entry. Use the same colors
	// on ordinary text to exercise transitions into and out of the image.
	first := Style{
		Fg:             ansi.RGBColor{R: 18, G: 52, B: 86},
		Bg:             ansi.RGBColor{R: 120, G: 154, B: 188},
		UnderlineColor: ansi.RGBColor{R: 17, G: 34, B: 51},
	}
	second := first
	second.Fg = ansi.RGBColor{R: 18, G: 52, B: 87}
	indexed := Style{Fg: ansi.IndexedColor(171)}
	cells := []Cell{
		{Content: "A", Width: 1, Style: first},
		{Content: mark, Width: 1, Style: first},
		{Content: mark, Width: 1, Style: second},
		{Content: "B", Width: 1, Style: second},
		{Content: string(kitty.Placeholder), Width: 1, Style: indexed},
		{Content: "C", Width: 1, Style: indexed},
	}
	for _, p := range []colorprofile.Profile{
		colorprofile.TrueColor, colorprofile.ANSI256, colorprofile.ANSI,
		colorprofile.ASCII, colorprofile.NoTTY,
	} {
		t.Run(p.String(), func(t *testing.T) {
			var out bytes.Buffer
			r := NewTerminalRenderer(&out, []string{"TERM=xterm-kitty"})
			r.SetColorProfile(p)
			r.Resize(len(cells)+1, 1)
			buf := NewRenderBuffer(len(cells)+1, 1)
			for x := range cells {
				buf.SetCell(x, 0, &cells[x])
			}
			r.Render(buf)
			if err := r.Flush(); err != nil {
				t.Fatal(err)
			}

			lines := NewStyledString(out.String()).Lines(ansi.WcWidth)
			if len(lines) != 1 || len(lines[0]) != len(cells) {
				t.Fatalf("expected a line of %d cells, got %q", len(cells), out.String())
			}
			line := lines[0]
			for x, c := range cells {
				want := ConvertStyle(c.Style, p)
				if p != colorprofile.NoTTY && (x == 1 || x == 2 || x == 4) {
					want.Fg = c.Style.Fg
					want.UnderlineColor = c.Style.UnderlineColor
				}
				if line[x].Content != c.Content || !line[x].Style.Equal(&want) {
					t.Errorf("cell %d: got %q with style %#v, want %q with style %#v", x, line[x].Content, line[x].Style, c.Content, want)
				}
			}
		})
	}
}

func TestRendererKittyPlaceholderRedraw(t *testing.T) {
	var out bytes.Buffer
	r := NewTerminalRenderer(&out, []string{"TERM=xterm-kitty"})
	r.SetColorProfile(colorprofile.Env([]string{"TERM=xterm-kitty", "COLORTERM=truecolor", "NO_COLOR=1"}))
	r.Resize(3, 1)
	buf := NewRenderBuffer(3, 1)
	mark := string([]rune{kitty.Placeholder, kitty.Diacritic(0), kitty.Diacritic(0)})
	for _, style := range []string{"\x1b[38;2;18;52;86m", "\x1b[38;2;18;52;87m"} {
		line := NewStyledString(style + mark + "\x1b[39mX").Lines(ansi.WcWidth)[0]
		buf.SetCell(0, 0, &line[0])
		buf.SetCell(1, 0, &line[1])
		r.Render(buf)
		if err := r.Flush(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), style+mark+ansi.ResetStyle) {
			t.Errorf("expected the image ID and a reset, got %q", out.String())
		}
		out.Reset()
	}
}

func TestRendererKittyCursorMove(t *testing.T) {
	r := NewTerminalRenderer(&bytes.Buffer{}, []string{"TERM=xterm-kitty"})
	r.SetColorProfile(colorprofile.ASCII)
	r.Resize(4, 1)
	shared := Style{Fg: ansi.RGBColor{R: 18, G: 52, B: 86}}
	r.SetPosition(1, 0)
	r.updatePen(&Cell{Content: string(kitty.Placeholder), Width: 1, Style: shared})
	buf := NewRenderBuffer(4, 1)
	buf.SetCell(1, 0, &Cell{Content: "X", Width: 1, Style: shared})

	// A short move can repaint text instead of advancing the cursor. It
	// must not draw ordinary text using the image ID as a color.
	if seq, _ := moveCursor(r, buf, 2, 0, true); strings.Contains(seq, "X") {
		t.Errorf("move overwrote text with the image pen: %q", seq)
	}
}
