package uv

import (
	"image/color"
	"io"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func TestCursorPositionLen(t *testing.T) {
	for _, row := range []int{-1, 0, 1, 2, 9, 10, 99, 100, 999, 1000, 1000000} {
		for _, col := range []int{-1, 0, 1, 2, 9, 10, 99, 100, 999, 1000, 1000000} {
			if got, want := cursorPositionLen(col, row), len(ansi.CursorPosition(col, row)); got != want {
				t.Errorf("col=%d row=%d: length=%d, want %d", col, row, got, want)
			}
		}
	}
}

func referenceMoveCursor(s *TerminalRenderer, newbuf *RenderBuffer, x, y int, overwrite bool) (seq string, from int) {
	fx, fy := s.cur.X, s.cur.Y
	from = -1
	if !s.flags.Contains(tRelativeCursor) {
		width := -1
		if s.tabs != nil {
			width = s.tabs.Width()
		}
		if newbuf != nil && width == -1 {
			width = newbuf.Width()
		}
		seq = ansi.CursorPosition(x+1, y+1)
		if fx == -1 || fy == -1 || width == -1 || notLocal(width, fx, fy, x, y) {
			return seq, from
		}
	}
	trials := 0
	if s.caps.Contains(capHT) {
		trials |= 2
	}
	if s.caps.Contains(capBS) {
		trials |= 1
	}
	for i := 0; i <= trials; i++ {
		if i & ^trials != 0 {
			continue
		}
		useHardTabs, useBackspace := i&2 != 0, i&1 != 0
		nseq1, from1 := relativeCursorMove(s, newbuf, fx, fy, x, y, overwrite, useHardTabs, useBackspace)
		if (i == 0 && len(seq) == 0) || len(nseq1) < len(seq) {
			seq, from = nseq1, from1
		}
		nseq2, from2 := relativeCursorMove(s, newbuf, 0, fy, x, y, overwrite, useHardTabs, useBackspace)
		nseq2 = "\r" + nseq2
		if len(nseq2) < len(seq) {
			seq, from = nseq2, from2
		}
		if !s.flags.Contains(tRelativeCursor) {
			nseq3, from3 := relativeCursorMove(s, newbuf, 0, 0, x, y, overwrite, useHardTabs, useBackspace)
			nseq3 = ansi.CursorHomePosition + nseq3
			if len(nseq3) < len(seq) {
				seq, from = nseq3, from3
			}
		}
	}
	return seq, from
}

func TestMoveCursorEquivalence(t *testing.T) {
	buf := NewRenderBuffer(20, 4)
	for y := range 4 {
		for x := range 20 {
			cell := Cell{Content: "x", Width: 1}
			if x%3 == 0 {
				cell.Style.Fg = color.RGBA{R: 255, A: 255}
			}
			buf.SetCell(x, y, &cell)
		}
	}
	for _, caps := range []capabilities{noCaps, capHPA | capVPA, capCHA | capBS, capHPA | capVPA | capHT | capCBT | capBS} {
		for _, flags := range []tFlag{0, tFullscreen, tRelativeCursor, tMapNewline, tFullscreen | tMapNewline} {
			r := NewTerminalRenderer(io.Discard, nil)
			r.caps, r.flags, r.tabs = caps, flags, DefaultTabStops(20)
			for _, profile := range []colorprofile.Profile{colorprofile.TrueColor, colorprofile.Ascii} {
				r.SetColorProfile(profile)
				for _, fx := range []int{-1, 0, 1, 7, 8, 19} {
					for _, fy := range []int{-1, 0, 1, 3} {
						r.cur.X, r.cur.Y = fx, fy
						for tx := range 20 {
							for ty := range 4 {
								for _, overwrite := range []bool{false, true} {
									gotSeq, gotFrom := moveCursor(r, buf, tx, ty, overwrite)
									wantSeq, wantFrom := referenceMoveCursor(r, buf, tx, ty, overwrite)
									if gotSeq != wantSeq || gotFrom != wantFrom {
										t.Fatalf("caps=%v flags=%v profile=%v (%d,%d)->(%d,%d) overwrite=%v: got (%q,%d), want (%q,%d)",
											caps, flags, profile, fx, fy, tx, ty, overwrite, gotSeq, gotFrom, wantSeq, wantFrom)
									}
								}
							}
						}
					}
				}
			}
		}
	}

	// Relative moves skip formatting CUP and pruning dominated CR/home trials.
	r := NewTerminalRenderer(io.Discard, nil)
	r.caps, r.flags, r.tabs = noCaps, tFullscreen, DefaultTabStops(80)
	r.cur.X, r.cur.Y = 12, 10
	if allocs := testing.AllocsPerRun(100, func() {
		seq, _ := moveCursor(r, nil, 12, 10, false)
		if seq != "" {
			t.Fatalf("got %q, want empty", seq)
		}
	}); allocs != 0 {
		t.Fatalf("moveCursor allocated %g times for in-place move, want 0", allocs)
	}
	r.caps = capBS
	gotAllocs := testing.AllocsPerRun(100, func() {
		seq, _ := moveCursor(r, nil, 0, 10, false)
		if seq != "\r" {
			t.Fatalf("got %q, want CR", seq)
		}
	})
	refAllocs := testing.AllocsPerRun(100, func() {
		_, _ = referenceMoveCursor(r, nil, 0, 10, false)
	})
	if gotAllocs >= refAllocs {
		t.Fatalf("moveCursor allocs = %g, want fewer than reference %g", gotAllocs, refAllocs)
	}
}

var benchMoveCursorSink string

func BenchmarkMoveCursor(b *testing.B) {
	buf := NewRenderBuffer(80, 24)
	for y := range 24 {
		for x := range 80 {
			buf.SetCell(x, y, &Cell{Content: "x", Width: 1})
		}
	}

	cases := []struct {
		name           string
		fx, fy, tx, ty int
	}{
		{"CarriageReturn", 12, 10, 0, 10},
		{"Backspace", 12, 10, 11, 10},
		{"NextRowStart", 15, 10, 0, 11},
		{"ShortForward", 10, 10, 14, 10},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			r := NewTerminalRenderer(io.Discard, []string{"TERM=xterm-256color"})
			r.SetFullscreen(true)
			r.SetTabStops(8)
			r.Resize(80, 24)
			r.cur.X, r.cur.Y = tc.fx, tc.fy
			b.ReportAllocs()
			b.ResetTimer()
			var seq string
			for i := 0; i < b.N; i++ {
				seq, _ = moveCursor(r, buf, tc.tx, tc.ty, true)
			}
			benchMoveCursorSink = seq
		})
	}
}
