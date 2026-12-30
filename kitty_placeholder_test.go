package uv

import (
	"bytes"
	"fmt"
	"image/color"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

func TestRendererKittyPlaceholderColors(t *testing.T) {
	profiles := []colorprofile.Profile{
		colorprofile.TrueColor, colorprofile.ANSI256, colorprofile.ANSI,
		colorprofile.Env([]string{"TERM=xterm-kitty", "COLORTERM=truecolor", "NO_COLOR=1"}),
		colorprofile.NoTTY,
	}
	for _, profile := range profiles {
		t.Run(profile.String(), func(t *testing.T) {
			var out bytes.Buffer
			r := NewTerminalRenderer(&out, []string{"TERM=xterm-kitty"})
			r.SetColorProfile(profile)
			r.Resize(6, 1)
			buf := NewRenderBuffer(6, 1)
			placeholder := fmt.Sprintf("%c%c%c", kitty.Placeholder, kitty.Diacritic(0), kitty.Diacritic(0))
			secondPlaceholder := fmt.Sprintf("%c%c%c", kitty.Placeholder, kitty.Diacritic(0), kitty.Diacritic(1))
			style := Style{
				Fg:             color.RGBA{R: 18, G: 52, B: 86, A: 255},
				Bg:             color.RGBA{R: 86, G: 52, B: 18, A: 255},
				UnderlineColor: color.RGBA{R: 17, G: 34, B: 51, A: 255},
				Attrs:          AttrBold,
			}
			// Ordinary text and placeholders deliberately share source colors.
			// Their emitted colors must still differ under reduced profiles.
			text := style.String() + "A" + placeholder + secondPlaceholder + "B" + ansi.ResetStyle
			line := NewStyledString(text).Lines(ansi.WcWidth)[0]
			imageFg := color.RGBA{R: 18, G: 52, B: 87, A: 255}
			line[2].Style.Fg = imageFg
			for x := range line {
				buf.SetCell(x, 0, &line[x])
			}
			check := func(wantPlaceholders int) {
				t.Helper()
				r.Render(buf)
				if err := r.Flush(); err != nil {
					t.Fatal(err)
				}
				count := 0
				for _, emitted := range NewStyledString(out.String()).Lines(ansi.WcWidth) {
					for _, cell := range emitted {
						want := ConvertStyle(style, profile)
						if strings.HasPrefix(cell.Content, string(kitty.Placeholder)) {
							count++
							if profile != colorprofile.NoTTY {
								want.Fg = style.Fg
								if cell.Content == secondPlaceholder {
									want.Fg = imageFg
								}
								want.UnderlineColor = style.UnderlineColor
							}
						} else if cell.Content != "A" && cell.Content != "B" {
							continue
						}
						if !cell.Style.Equal(&want) {
							t.Errorf("cell %q style = %#v, want %#v; output %q", cell.Content, cell.Style, want, out.String())
						}
					}
				}
				if count != wantPlaceholders {
					t.Errorf("emitted %d placeholders, want %d; output %q", count, wantPlaceholders, out.String())
				}
				out.Reset()
			}
			check(2)
			// Change only the second image ID: the renderer must repaint it even
			// when both IDs map to the same reduced-profile color.
			imageFg = color.RGBA{R: 18, G: 52, B: 88, A: 255}
			changed := line[2]
			changed.Style.Fg = imageFg
			buf.SetCell(2, 0, &changed)
			check(1)
			r.Erase()
			check(2)
			buf.SetCell(2, 0, &line[3])
			check(0)
		})
	}
}

func TestRendererKittyPlaceholderPassThrough(t *testing.T) {
	placeholder := string(kitty.Placeholder)
	for _, tc := range []struct {
		name    string
		content string
		wantID  bool
	}{
		{"bare", placeholder, true},
		{"APC prefix", "\x1b_Ga=q,i=1;\x1b\\" + placeholder, true},
		{"DCS prefix", "\x1bPdata\x1b\\" + placeholder, true},
		{"multiple prefixes", "\x1b_Ga=q,i=1;\x1b\\\x1b^data\x1b\\" + placeholder, true},
		{"SOS prefix", "\x1bXdata\x1b\\" + placeholder, true},
		{"C1 APC prefix", "\x9fdata\x1b\\" + placeholder, false},
		{"C1 inside APC", "\x1b_x\u009b2J\x1b\\" + placeholder, false},
		{"ordinary text with APC prefix", "\x1b_Ga=q,i=1;\x1b\\X", false},
		{"placeholder inside APC only", "\x1b_test" + placeholder + "\x1b\\X", false},
		{"unterminated APC", "\x1b_test" + placeholder, false},
		{"empty", "", false},
		{"ordinary text", "X", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isKittyPlaceholder(tc.content); got != tc.wantID {
				t.Fatalf("isKittyPlaceholder(%q) = %v, want %v", tc.content, got, tc.wantID)
			}
			if allocs := testing.AllocsPerRun(100, func() { isKittyPlaceholder(tc.content) }); allocs != 0 {
				t.Errorf("placeholder detection allocated %g times, want zero", allocs)
			}
			var out bytes.Buffer
			r := NewTerminalRenderer(&out, nil)
			r.SetColorProfile(colorprofile.Ascii)
			cell := Cell{Content: tc.content, Width: 1, Style: Style{Fg: color.RGBA{R: 18, G: 52, B: 86, A: 255}}}
			r.updatePen(&cell)
			if err := r.Flush(); err != nil {
				t.Fatal(err)
			}
			want := ""
			if tc.wantID {
				want = "\x1b[38;2;18;52;86m"
			}
			if out.String() != want {
				t.Errorf("output = %q, want %q", out.String(), want)
			}
		})
	}
}

func TestRendererKittyPlaceholderOverwriteDoesNotLeakColor(t *testing.T) {
	var out bytes.Buffer
	r := NewTerminalRenderer(&out, []string{"TERM=xterm-kitty"})
	r.SetFullscreen(true)
	r.SetTabStops(8)
	r.SetColorProfile(colorprofile.Ascii)
	r.Resize(12, 1)

	fg1 := color.RGBA{R: 18, G: 52, B: 86, A: 255}
	fg2 := color.RGBA{R: 18, G: 52, B: 87, A: 255}
	placeholder := string(kitty.Placeholder)

	buf := NewRenderBuffer(12, 1)
	buf.SetCell(0, 0, &Cell{Content: placeholder, Width: 1, Style: Style{Fg: fg1}})
	for x := 1; x <= 8; x++ {
		buf.SetCell(x, 0, &Cell{Content: "A", Width: 1, Style: Style{Fg: fg2}})
	}
	buf.SetCell(9, 0, &Cell{Content: "B", Width: 1, Style: Style{Fg: fg2}})
	r.Render(buf)
	if err := r.Flush(); err != nil {
		t.Fatal(err)
	}
	out.Reset()

	// Repaint x=0 with fg2 and x=9 with 'C'. Moving from x=1 to x=9 tabs to x=8
	// while the fg2 protocol pen is still active, and must not overwrite x=8 ('A').
	buf.SetCell(0, 0, &Cell{Content: placeholder, Width: 1, Style: Style{Fg: fg2}})
	buf.SetCell(9, 0, &Cell{Content: "C", Width: 1, Style: Style{Fg: fg2}})
	r.Render(buf)
	if err := r.Flush(); err != nil {
		t.Fatal(err)
	}

	if strings.Contains(out.String(), "A") {
		t.Fatalf("overwrite re-emitted text cell under active placeholder pen: %q", out.String())
	}
}
