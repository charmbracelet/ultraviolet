package uv

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

// renderRows renders rows the way Bubble Tea does each frame: Clear (which
// touches every line), Draw, Render, Flush. It returns the bytes written.
func renderRows(t *testing.T, r *TerminalRenderer, out *bytes.Buffer, buf *ScreenBuffer, rows []string) int {
	t.Helper()
	before := out.Len()
	buf.Clear()
	NewStyledString(strings.Join(rows, "\n")).Draw(buf, buf.Bounds())
	r.Render(buf.RenderBuffer)
	if err := r.Flush(); err != nil {
		t.Fatal(err)
	}
	return out.Len() - before
}

func wideRows(glyph string, n int) []string {
	var rows []string
	for i := 0; i < 30; i++ {
		rows = append(rows, fmt.Sprintf("row %02d static text %s", i, glyph))
	}
	return append(rows, fmt.Sprintf("counter %d", n))
}

// Reported in https://github.com/charmbracelet/ultraviolet/issues/210, from
// which this test is adapted.
func TestUnchangedWideRowsAreNotRepainted(t *testing.T) {
	bytesPerFrame := func(glyph string) int {
		var out bytes.Buffer
		r := NewTerminalRenderer(&out, []string{"TERM=xterm-256color"})
		r.SetFullscreen(true)
		r.Resize(80, 31)
		buf := NewScreenBuffer(80, 31)

		renderRows(t, r, &out, &buf, wideRows(glyph, 0))
		const frames = 10
		var total int
		for n := 1; n <= frames; n++ {
			total += renderRows(t, r, &out, &buf, wideRows(glyph, n))
		}
		return total / frames
	}

	ascii := bytesPerFrame("")
	for _, g := range []string{"日本語", "👍"} {
		got := bytesPerFrame(g)
		t.Logf("%q: %d bytes/frame (ascii: %d)", g, got, ascii)
		if got > ascii+100 {
			t.Errorf("%q on every row: %d bytes per frame against %d for ASCII; unchanged rows are repainted", g, got, ascii)
		}
	}
}

func TestChangedWideRowIsRepainted(t *testing.T) {
	var out bytes.Buffer
	r := NewTerminalRenderer(&out, []string{"TERM=xterm-256color"})
	r.SetFullscreen(true)
	r.Resize(80, 31)
	buf := NewScreenBuffer(80, 31)

	rows := wideRows("日本語", 0)
	renderRows(t, r, &out, &buf, rows)

	rows[5] = "row 05 changed text 日本"
	before := out.Len()
	renderRows(t, r, &out, &buf, rows)
	if written := out.String()[before:]; !strings.Contains(written, "changed text 日本") {
		t.Errorf("changed wide row was not repainted, wrote %q", written)
	}
}

func TestTouchedKittyRow(t *testing.T) {
	const width = 80
	r := NewTerminalRenderer(io.Discard, nil)
	r.SetFullscreen(true)
	r.Resize(width, 1)
	buf := NewRenderBuffer(width, 1)
	for x := range width {
		buf.SetCell(x, 0, &Cell{Content: string(kitty.Placeholder) + string(kitty.Diacritic(0)) + string(kitty.Diacritic(x)), Width: 1, Style: Style{Fg: ansi.IndexedColor(1)}})
	}
	render := func() {
		t.Helper()
		buf.TouchLine(0, 0, width)
		r.Render(buf)
		if err := r.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	render()
	render()
	if r.Painted(buf.Bounds()) {
		t.Fatal("unchanged grid was painted")
	}
	last := buf.CellAt(width-1, 0)
	last.Style.Fg = ansi.IndexedColor(2)
	render()
	if !r.Painted(Rect(width-1, 0, 1, 1)) || !r.curbuf.CellAt(width-1, 0).Equal(last) {
		t.Fatal("lost image ID change at end of row")
	}
	r.Erase()
	render()
	if !r.Painted(buf.Bounds()) {
		t.Fatal("grid was not restored after erase")
	}
}

func TestKittyDiacritics(t *testing.T) {
	want := map[rune]bool{kitty.Diacritic(0): true}
	for i := 1; kitty.Diacritic(i) != kitty.Diacritic(0); i++ {
		want[kitty.Diacritic(i)] = true
	}
	for r := rune(-1); r <= utf8.MaxRune; r++ {
		if isKittyDiacritic(r) != want[r] {
			t.Fatalf("incorrect diacritic membership for %U", r)
		}
	}
}

func TestKittyDriftFastPath(t *testing.T) {
	check := func(content string) {
		t.Helper()
		for _, m := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
			for _, width := range []int{0, 1, 2} {
				cell := Cell{Content: content, Width: width}
				want := width != 0 && (width > 1 || m.StringWidth(content) != ansi.StringWidth(content))
				if got := lineHasDrift(m, Line{cell}); got != want {
					t.Fatalf("content=%q method=%v width=%d: drift=%v, want %v", content, m, width, got, want)
				}
			}
		}
	}
	for i := 0; i == 0 || kitty.Diacritic(i) != kitty.Diacritic(0); i++ {
		r := kitty.Diacritic(i)
		for n := 0; n <= 3; n++ {
			content := string(kitty.Placeholder)
			for range n {
				content += string(r)
			}
			check(content)
		}
	}
	for _, suffix := range []string{"x", "\ufe0f", "\u200d👩", "\xff", "\u0305\u0305\u0305\u0305"} {
		content := string(kitty.Placeholder) + suffix
		if standardKittyPlaceholder(content) {
			t.Fatalf("unexpected fast path for %q", content)
		}
		check(content)
	}
}

func FuzzStandardKittyPlaceholder(f *testing.F) {
	glyph := string(kitty.Placeholder)
	marks := string(kitty.Diacritic(0))
	for _, s := range []string{
		"", "A", glyph, glyph + strings.Repeat(marks, 3), glyph + strings.Repeat(marks, 4),
		glyph + "\xff", glyph + "\u200d👩", glyph + string(kitty.Diacritic(255)),
	} {
		f.Add(s)
	}
	alphabet := map[rune]bool{kitty.Diacritic(0): true}
	for i := 1; kitty.Diacritic(i) != kitty.Diacritic(0); i++ {
		alphabet[kitty.Diacritic(i)] = true
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 4096 {
			return
		}
		for _, content := range []string{s, glyph + s} {
			suffix, ok := strings.CutPrefix(content, glyph)
			runes := []rune(suffix)
			want := ok && len(runes) <= 3
			for _, r := range runes {
				want = want && alphabet[r]
			}
			if got := standardKittyPlaceholder(content); got != want {
				t.Fatalf("standard placeholder %q = %v, want %v", content, got, want)
			}
			if want && ansi.WcWidth.StringWidth(content) != ansi.StringWidth(content) {
				t.Fatalf("width disagreement on fast path for %q", content)
			}
		}
	})
}

func TestTransformLineLeadingBlanks(t *testing.T) {
	const width = 20
	var out bytes.Buffer
	r := NewTerminalRenderer(&out, []string{"TERM=xterm-256color"})
	r.SetFullscreen(true)
	r.Resize(width, 2)
	buf := NewRenderBuffer(width, 2)
	// Keep row 1 non-blank so row 0 is handled by transformLine rather than clearBottom.
	for x := range width - 1 {
		buf.SetCell(x, 1, &Cell{Content: "x", Width: 1})
	}

	var screen [2][width]byte
	for y := range screen {
		for x := range screen[y] {
			screen[y][x] = ' '
		}
	}
	curX, curY := 0, 0
	replay := func(output string) {
		p := ansi.GetParser()
		defer ansi.PutParser(p)
		for len(output) > 0 {
			seq, w, n, _ := ansi.DecodeSequence(output, 0, p)
			if n == 0 {
				t.Fatal("decoder made no progress")
			}
			output = output[n:]
			switch {
			case w == 1:
				screen[curY][curX] = seq[0]
				curX++
			case seq == "\r":
				curX = 0
			case seq == "\n":
				curY++
			case seq == "\b":
				curX--
			case seq == ansi.ReverseIndex:
				curY--
			case seq == ansi.EraseEntireScreen:
				for y := range screen {
					for x := range screen[y] {
						screen[y][x] = ' '
					}
				}
			case seq == ansi.EraseLineRight:
				for i := curX; i < width; i++ {
					screen[curY][i] = ' '
				}
			case seq == ansi.EraseLineLeft:
				for i := 0; i <= curX; i++ {
					screen[curY][i] = ' '
				}
			case ansi.HasCsiPrefix(seq):
				a, _ := p.Param(0, 1)
				switch seq[len(seq)-1] {
				case 'm':
				case 'H':
					b, _ := p.Param(1, 1)
					curY, curX = a-1, b-1
				case 'G', '`':
					curX = a - 1
				case 'd':
					curY = a - 1
				case 'A':
					curY -= a
				case 'B':
					curY += a
				case 'C':
					curX += a
				case 'D':
					curX -= a
				case 'P':
					copy(screen[curY][curX:], screen[curY][curX+a:])
					for i := width - a; i < width; i++ {
						screen[curY][i] = ' '
					}
				case '@':
					copy(screen[curY][curX+a:], screen[curY][curX:])
					for i := curX; i < min(curX+a, width); i++ {
						screen[curY][i] = ' '
					}
				default:
					t.Fatalf("unexpected CSI %q", seq)
				}
			default:
				t.Fatalf("unexpected sequence %q", seq)
			}
		}
	}

	step := func(row string) string {
		t.Helper()
		if len(row) != width {
			t.Fatalf("row %q length = %d, want %d", row, len(row), width)
		}
		for x := range width {
			buf.SetCell(x, 0, &Cell{Content: row[x : x+1], Width: 1})
		}
		r.Render(buf)
		if err := r.Flush(); err != nil {
			t.Fatal(err)
		}
		emitted := out.String()
		out.Reset()
		replay(emitted)
		if got := string(screen[0][:]); got != row {
			t.Fatalf("screen = %q, want %q (emitted %q)", got, row, emitted)
		}
		return emitted
	}

	step("  abcdefghij        ")
	// Leading blanks grow by 8 (> len(EraseLineLeft)): uses EL1.
	if emitted := step("          ij        "); !strings.Contains(emitted, ansi.EraseLineLeft) {
		t.Fatalf("expected EraseLineLeft when leading blank run grew, got %q", emitted)
	}
	// Leading blanks shrink back: restores text without stray erasure.
	step("  abcdefghij        ")
	// Indented row with a late edit: must not emit EraseLineLeft over prefix text.
	if emitted := step("  abcdefghik        "); strings.Contains(emitted, ansi.EraseLineLeft) {
		t.Fatalf("unexpected EraseLineLeft on late edit of indented row: %q", emitted)
	}
	// Entire row 0 becomes blank while row 1 stays non-blank: uses EL0 in transformLine.
	if emitted := step("                    "); !strings.Contains(emitted, ansi.EraseLineRight) {
		t.Fatalf("expected EraseLineRight when clearing whole row, got %q", emitted)
	}
}

func BenchmarkRenderDriftScans(b *testing.B) {
	// Box-drawing, ellipsis, bullet, and accented glyphs are all single-column
	// multi-byte UTF-8, so lineHasDrift segments every cell unless unchanged
	// rows short-circuit first.
	b.Run("UnchangedUnicode", func(b *testing.B) {
		r := NewTerminalRenderer(io.Discard, []string{"TERM=xterm-256color"})
		r.SetFullscreen(true)
		r.Resize(80, 24)
		frames := [2]*RenderBuffer{NewRenderBuffer(80, 24), NewRenderBuffer(80, 24)}
		border := "│ " + strings.Repeat("─•…café ", 9) + "   │"
		for f, frame := range frames {
			scr := ScreenBuffer{RenderBuffer: frame}
			var rows []string
			for range 23 {
				rows = append(rows, border)
			}
			rows = append(rows, fmt.Sprintf("│ counter %d", f))
			NewStyledString(strings.Join(rows, "\n")).Draw(&scr, scr.Bounds())
		}
		r.Render(frames[0])
		_ = r.Flush()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			frame := frames[(i+1)%2]
			for y := range 24 {
				frame.TouchLine(0, y, 80)
			}
			r.Render(frame)
			_ = r.Flush()
		}
	})

	b.Run("GraphemeUnicodeChanged", func(b *testing.B) {
		r := NewTerminalRenderer(io.Discard, []string{"TERM=xterm-256color"})
		r.SetFullscreen(true)
		r.SetGraphemeWidth(true)
		r.Resize(80, 24)
		frames := [2]*RenderBuffer{NewRenderBuffer(80, 24), NewRenderBuffer(80, 24)}
		for f, frame := range frames {
			glyph := "│"
			if f == 1 {
				glyph = "┃"
			}
			for y := range 24 {
				for x := range 80 {
					c := Cell{Content: "─", Width: 1}
					if x == 0 || x == 79 {
						c.Content = glyph
					} else if x%4 == 0 {
						c.Content = "é"
					}
					frame.SetCell(x, y, &c)
				}
			}
		}
		r.Render(frames[0])
		_ = r.Flush()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			frame := frames[(i+1)%2]
			for y := range 24 {
				frame.TouchLine(0, y, 80)
			}
			r.Render(frame)
			_ = r.Flush()
		}
	})

	b.Run("KittyStable", func(b *testing.B) {
		r := NewTerminalRenderer(io.Discard, []string{"TERM=xterm-kitty"})
		r.SetFullscreen(true)
		r.Resize(80, 24)
		frame := NewRenderBuffer(80, 24)
		for y := range 24 {
			for x := range 80 {
				c := Cell{
					Content: string(kitty.Placeholder) + string(kitty.Diacritic(y)) + string(kitty.Diacritic(x)),
					Width:   1,
					Style:   Style{Fg: ansi.IndexedColor(1)},
				}
				frame.SetCell(x, y, &c)
			}
		}
		r.Render(frame)
		_ = r.Flush()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			for y := range 24 {
				frame.TouchLine(0, y, 80)
			}
			r.Render(frame)
			_ = r.Flush()
		}
	})

	b.Run("KittyAnimated", func(b *testing.B) {
		r := NewTerminalRenderer(io.Discard, []string{"TERM=xterm-kitty"})
		r.SetFullscreen(true)
		r.Resize(80, 24)
		frames := [2]*RenderBuffer{NewRenderBuffer(80, 24), NewRenderBuffer(80, 24)}
		for f, frame := range frames {
			for y := range 24 {
				for x := range 80 {
					c := Cell{
						Content: string(kitty.Placeholder) + string(kitty.Diacritic(y)) + string(kitty.Diacritic(x)),
						Width:   1,
						Style:   Style{Fg: ansi.IndexedColor(uint8(1 + f))},
					}
					frame.SetCell(x, y, &c)
				}
			}
		}
		r.Render(frames[0])
		_ = r.Flush()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			frame := frames[(i+1)%2]
			for y := range 24 {
				frame.TouchLine(0, y, 80)
			}
			r.Render(frame)
			_ = r.Flush()
		}
	})
}
