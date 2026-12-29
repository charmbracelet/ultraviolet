package conformance_test

import (
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/ultraviolet/internal/conformance"
)

// paintMarker stands in for something an application drew over the text
// itself, an image say. No program draws it.
const paintMarker = "@"

// FuzzPaintedCoversChanges checks that a render owns up to every cell it
// changes on screen.
//
// An application that draws over the text itself relies on
// [uv.TerminalRenderer.Painted] to know what it has to draw again. A cell the
// render changes without saying so is a hole in what the application drew,
// and the hole stays until something else happens to redraw it.
//
// So before each render every cell of the frame is replaced with a marker,
// behind the renderer's back, and after it every cell the render says it left
// alone must still hold the marker. A cell it says it changed may hold
// anything, so the property only ever fails on a change that went unreported.
//
// It runs on x/vt alone, since only its API can set a cell without moving the
// cursor the renderer is tracking. Escape sequences would have to save and
// restore the cursor, and with it a pending wrap not every emulator restores.
func FuzzPaintedCoversChanges(f *testing.F) {
	addSeeds(f)

	f.Fuzz(func(t *testing.T, data []byte) {
		p := conformance.DecodeProgram(data)
		if len(p.Ops) == 0 {
			return
		}
		// x/vt cannot place a keycap coherently, see keycap.
		for _, op := range p.Ops {
			if strings.Contains(op.Text, keycap) {
				return
			}
		}

		r := newRunner(t, p, func(t *testing.T, w, h int, _ bool) oracle { return newVT(t, w, h) })
		defer r.close()
		em := r.term.(*vtOracle).em

		for i, op := range p.Ops {
			render := op.Kind == conformance.OpRender || op.Kind == conformance.OpRedraw
			if render {
				for y := range r.h {
					for x := range r.w {
						em.SetCell(x, r.frameTop()+y, &uv.Cell{Content: paintMarker, Width: 1})
					}
				}
			}
			r.step(t, op)
			if !render {
				continue
			}
			for y := range r.h {
				for x := range r.w {
					if r.rend.Painted(uv.Rect(x, y, 1, 1)) {
						continue
					}
					if got := r.term.CellAt(t, x, r.frameTop()+y); got != paintMarker {
						t.Fatalf("op %d changed cell (%d, %d) to %q without reporting it\nprogram:\n%s", i, x, y, got, p)
					}
				}
			}
		}
	})
}
