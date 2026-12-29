package uv

import (
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// BenchmarkLineRender renders a line of colored words with trailing blanks,
// as a terminal's scrolled-off line is rendered for its scrollback.
func BenchmarkLineRender(b *testing.B) {
	line := benchLine()

	b.ReportAllocs()
	for b.Loop() {
		_ = line.Render()
	}
}

// BenchmarkLinesRender renders a screen of such lines, as a terminal's screen
// is rendered whole.
func BenchmarkLinesRender(b *testing.B) {
	lines := make(Lines, 40)
	for y := range lines {
		lines[y] = benchLine()
	}

	b.ReportAllocs()
	for b.Loop() {
		_ = lines.Render()
	}
}

// benchLine returns 120 cells, 80 of them colored in four styles.
func benchLine() Line {
	line := make(Line, 120)
	for x := range line {
		line[x] = EmptyCell
	}

	styles := []Style{
		{Fg: ansi.BasicColor(3)},
		{Fg: ansi.BasicColor(3), Attrs: AttrBold},
		{Bg: ansi.IndexedColor(200)},
		{Fg: color.RGBA{R: 10, G: 20, B: 30, A: 0xff}},
	}
	for x := range 80 {
		line[x] = Cell{Content: string(rune('a' + x%26)), Width: 1, Style: styles[x/20]}
	}

	return line
}

func TestLineRenderSequences(t *testing.T) {
	link := Link{URL: "http://x"}
	l := Line{
		{Content: "a", Width: 1, Style: Style{Fg: ansi.Red}},
		{Content: "b", Width: 1, Style: Style{Fg: ansi.Red, Attrs: AttrBold}},
		EmptyCell,
		{Content: "日", Width: 2, Link: link},
		{},
		{Content: "c", Width: 1, Style: Style{Bg: ansi.IndexedColor(200)}, Link: link},
		{Content: "d", Width: 1},
		EmptyCell,
	}

	// As rendered before lines were appended to a byte slice.
	want := "\x1b[31ma\x1b[1mb\x1b[m \x1b]8;;http://x\a日\x1b[48;5;200mc\x1b[m\x1b]8;;\ad "
	if got := l.Render(); got != want {
		t.Errorf("Render() = %q, want %q", got, want)
	}
	if got := (Lines{l, l}).Render(); got != want+"\n"+want {
		t.Errorf("Lines.Render() = %q, want the line twice", got)
	}
}
