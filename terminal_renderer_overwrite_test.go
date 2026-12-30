package uv

import (
	"image/color"
	"io"
	"testing"

	"github.com/charmbracelet/colorprofile"
)

// overwriteRow returns a renderer and a one-row buffer of plain cells that
// match the renderer's pen, so a cursor move is free to overwrite them.
func overwriteRow(width int) (*TerminalRenderer, *RenderBuffer) {
	r := NewTerminalRenderer(io.Discard, []string{"TERM=xterm-256color"})
	r.SetFullscreen(true)
	r.Resize(width, 1)
	buf := NewRenderBuffer(width, 1)
	for x := range width {
		buf.SetCell(x, 0, &Cell{Content: "a", Width: 1})
	}
	return r, buf
}

func TestRelativeCursorMoveOverwritesOnlyWhenShorter(t *testing.T) {
	r, buf := overwriteRow(20)
	tests := []struct {
		name     string
		to       int
		wantSeq  string
		wantFrom int
	}{
		{name: "three cells beat a four-byte escape", to: 3, wantSeq: "aaa", wantFrom: 0},
		{name: "four cells do not", to: 4, wantSeq: "\x1b[5G", wantFrom: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seq, from := relativeCursorMove(r, buf, 0, 0, tt.to, 0, true, false, false)
			if seq != tt.wantSeq || from != tt.wantFrom {
				t.Errorf("move to column %d: got %q from %d, want %q from %d", tt.to, seq, from, tt.wantSeq, tt.wantFrom)
			}
		})
	}
}

func TestRelativeCursorMoveCostDoesNotGrowWithDistance(t *testing.T) {
	r, buf := overwriteRow(200)
	allocs := func(to int) float64 {
		return testing.AllocsPerRun(100, func() {
			relativeCursorMove(r, buf, 0, 0, to, 0, true, false, false)
		})
	}
	// Both moves format a three-digit column, and neither can be overwritten
	// in fewer bytes than its escape sequence, so they must cost the same.
	if near, far := allocs(110), allocs(190); far != near {
		t.Errorf("a move of 190 cells allocates %v times, a move of 110 cells %v times", far, near)
	}
}

// Scattered single-cell changes on uniformly styled rows: each change is
// reached by a cursor move across cells that match the pen.
func BenchmarkRenderScatteredChanges(b *testing.B) {
	const width, height = 200, 40
	style := Style{
		Fg: color.RGBA{R: 18, G: 52, B: 86, A: 255},
		Bg: color.RGBA{R: 200, G: 10, B: 30, A: 255},
	}
	columns := []int{3, 9, 14, 20, 26, 33, 150, 156, 163, 170, 177, 183, 190, 196}
	profiles := []colorprofile.Profile{
		colorprofile.TrueColor, colorprofile.ANSI256, colorprofile.ANSI, colorprofile.Ascii,
	}
	for _, profile := range profiles {
		b.Run(profile.String(), func(b *testing.B) {
			r := NewTerminalRenderer(io.Discard, []string{"TERM=xterm-256color"})
			r.SetColorProfile(profile)
			r.SetFullscreen(true)
			r.Resize(width, height)
			buf := NewRenderBuffer(width, height)
			for y := range height {
				for x := range width {
					buf.SetCell(x, y, &Cell{Content: "a", Width: 1, Style: style})
				}
			}
			r.Render(buf)
			_ = r.Flush()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				content := string(rune('b' + i%20))
				for y := range height {
					for _, x := range columns {
						buf.SetCell(x, y, &Cell{Content: content, Width: 1, Style: style})
					}
				}
				r.Render(buf)
				_ = r.Flush()
			}
		})
	}
}
