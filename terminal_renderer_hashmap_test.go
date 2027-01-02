package uv

import (
	"bytes"
	"fmt"
	"io"
	"math/rand/v2"
	"strings"
	"testing"
)

// After a frame in which only one row changed, updateHashmap must not
// rehash the rows nobody touched. resetTouched leaves a LineData on every
// row (with FirstCell/LastCell at -1), so "changed" has to mean the
// sentinel moved, not that the pointer exists. The sentinel below stands
// in for a stored hash: rehashing the row would overwrite it.
func TestUpdateHashmapSkipsUntouchedLines(t *testing.T) {
	var buf bytes.Buffer
	r := NewTerminalRenderer(&buf, []string{"TERM=xterm-256color"})
	r.SetFullscreen(true)
	r.SetScrollOptim(true)

	screen := NewScreenBuffer(10, 4)
	for y := 0; y < 4; y++ {
		NewStyledString("line").Draw(screen, Rect(0, y, 10, 1))
	}
	r.Render(screen.RenderBuffer)
	if err := r.Flush(); err != nil {
		t.Fatal(err)
	}

	const sentinel = uint64(0xDEADBEEF)
	r.newhash[2] = sentinel
	r.oldhash[2] = 0

	// Change only the first row, as a spinner tick or a status update does.
	NewStyledString("changed!").Draw(screen, Rect(0, 0, 10, 1))
	r.Render(screen.RenderBuffer)
	if err := r.Flush(); err != nil {
		t.Fatal(err)
	}

	if r.newhash[2] != sentinel {
		t.Errorf("untouched line 2 was rehashed: got %#x, want the stored %#x", r.newhash[2], sentinel)
	}
	if r.oldhash[2] != sentinel {
		t.Errorf("untouched line 2 is on screen as the buffer holds it, so its old hash should be its new one: got %#x, want %#x", r.oldhash[2], sentinel)
	}
}

// renderChangedRows draws only the rows that differ from the previous
// frame, the way an application that diffs its own frames feeds the
// renderer, so untouched rows stay untouched. StyledString.Draw clears its
// area first, which would touch every row it is given.
func renderChangedRows(t *testing.T, r *TerminalRenderer, screen ScreenBuffer, prev, rows []string) {
	t.Helper()
	for y, row := range rows {
		if row == prev[y] {
			continue
		}
		prev[y] = row
		NewStyledString(row).Draw(screen, Rect(0, y, screen.Width(), 1))
	}
	r.Render(screen.RenderBuffer)
	if err := r.Flush(); err != nil {
		t.Fatal(err)
	}
}

// Skipping untouched rows must not change what the optimizer decides. A
// reference renderer whose hashes are dropped before every frame rehashes
// every line, as the optimizer did before; both must write the same bytes
// on every frame. The fixed case is a row that changed one frame and sat
// still the next, while the row below takes the content it had before.
func TestScrollOptimizeMatchesFullRehash(t *testing.T) {
	type step struct {
		rows  []string
		erase bool
		optim bool
	}
	run := func(t *testing.T, w, h int, steps []step) {
		t.Helper()
		var got, want bytes.Buffer
		r := NewTerminalRenderer(&got, []string{"TERM=xterm-256color"})
		ref := NewTerminalRenderer(&want, []string{"TERM=xterm-256color"})
		screen, refScreen := NewScreenBuffer(w, h), NewScreenBuffer(w, h)
		prev, refPrev := make([]string, h), make([]string, h)
		for _, rr := range []*TerminalRenderer{r, ref} {
			rr.SetFullscreen(true)
			rr.SetScrollOptim(true)
		}
		for i, s := range steps {
			for _, rr := range []*TerminalRenderer{r, ref} {
				rr.SetScrollOptim(s.optim)
				if s.erase {
					rr.Erase()
				}
			}
			ref.oldhash, ref.newhash = nil, nil
			gotStart, wantStart := got.Len(), want.Len()
			renderChangedRows(t, r, screen, prev, s.rows)
			renderChangedRows(t, ref, refScreen, refPrev, s.rows)
			if g, wnt := got.String()[gotStart:], want.String()[wantStart:]; g != wnt {
				t.Fatalf("frame %d: wrote %q, a full rehash writes %q", i, g, wnt)
			}
		}
	}

	t.Run("row changed last frame", func(t *testing.T) {
		run(t, 12, 8, []step{
			{rows: strings.Split("A B C D E F G H", " "), optim: true},
			{rows: strings.Split("Z B C D E F G H", " "), optim: true},
			{rows: strings.Split("Z A B C D E F G", " "), optim: true},
		})
	})

	t.Run("seeded", func(t *testing.T) {
		words := []string{"alpha", "bravo", "charlie", "delta", "", "", "echo", "spin |", "spin /"}
		for seed := uint64(0); seed < 300; seed++ {
			rng := rand.New(rand.NewPCG(seed, 7))
			w, h := 24+rng.IntN(30), 6+rng.IntN(18)
			half := w / 2
			pad := func(s string, n int) string {
				if len(s) >= n {
					return s[:n]
				}
				return s + strings.Repeat(" ", n-len(s))
			}
			left, right := make([]string, h), make([]string, h)
			n := 0
			fresh := func() string {
				n++
				if rng.IntN(3) == 0 {
					return words[rng.IntN(len(words))]
				}
				return fmt.Sprintf("%s %d", words[rng.IntN(len(words))], n)
			}
			for y := range h {
				left[y], right[y] = fresh(), words[rng.IntN(len(words))]
			}
			twoPane := rng.IntN(2) == 0
			optim := true
			steps := make([]step, 40)
			for i := range steps {
				a := rng.IntN(h)
				b := a + rng.IntN(h-a)
				k := 1 + rng.IntN(3)
				switch rng.IntN(8) {
				case 0, 1: // region rolls up
					for y := a; y <= b; y++ {
						if y+k <= b {
							left[y] = left[y+k]
						} else {
							left[y] = fresh()
						}
					}
				case 2: // region rolls down
					for y := b; y >= a; y-- {
						if y-k >= a {
							left[y] = left[y-k]
						} else {
							left[y] = fresh()
						}
					}
				case 3, 4: // one row changes
					left[a] = fresh()
				case 5: // a row takes another row's content
					left[a] = left[b]
				case 6: // the static column changes
					right[a] = words[rng.IntN(len(words))]
				}
				erase := false
				switch rng.IntN(10) {
				case 0:
					erase = true
				case 1:
					optim = false
				case 2, 3:
					optim = true
				}
				rows := make([]string, h)
				for y := range h {
					if twoPane {
						rows[y] = pad(left[y], half) + "|" + pad(right[y], w-half-1)
					} else {
						rows[y] = pad(left[y], w)
					}
				}
				steps[i] = step{rows: rows, erase: erase, optim: optim}
			}
			t.Run(fmt.Sprint(seed), func(t *testing.T) { run(t, w, h, steps) })
		}
	})
}

// A 200x50 screen where each frame changes one row: the shape of a
// focused pane with a spinner ticking, or a status line updating. The
// scroll optimizer runs on every frame and should hash only the row
// that changed.
func BenchmarkRenderOneRowChanged(b *testing.B) {
	r := NewTerminalRenderer(io.Discard, []string{"TERM=xterm-256color"})
	r.SetFullscreen(true)
	r.SetScrollOptim(true)
	r.Resize(200, 50)

	screen := NewScreenBuffer(200, 50)
	for y := 0; y < 50; y++ {
		NewStyledString(fmt.Sprintf("row %02d", y)).Draw(screen, Rect(0, y, 200, 1))
	}
	r.Render(screen.RenderBuffer)
	if err := r.Flush(); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		y := i % 50
		NewStyledString(fmt.Sprintf("row %02d tick %d", y, i)).Draw(screen, Rect(0, y, 200, 1))
		r.Render(screen.RenderBuffer)
		if err := r.Flush(); err != nil {
			b.Fatal(err)
		}
	}
}

// A 200x50 screen whose contents roll down one line per frame inside a
// region, so the whole-row hashes can match shifted rows and the hard
// scroll path fires. Guards the byte savings the optimizer exists for.
func BenchmarkRenderScrollingRegion(b *testing.B) {
	r := NewTerminalRenderer(io.Discard, []string{"TERM=xterm-256color"})
	r.SetFullscreen(true)
	r.SetScrollOptim(true)
	r.Resize(200, 50)

	screen := NewScreenBuffer(200, 50)
	draw := func(top int) {
		for y := 0; y < 50; y++ {
			NewStyledString(fmt.Sprintf("line %04d", top+y)).Draw(screen, Rect(0, y, 200, 1))
		}
	}
	draw(0)
	r.Render(screen.RenderBuffer)
	if err := r.Flush(); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		draw(i + 1)
		r.Render(screen.RenderBuffer)
		if err := r.Flush(); err != nil {
			b.Fatal(err)
		}
	}
}
