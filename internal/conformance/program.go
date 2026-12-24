// Package conformance drives the renderer against real terminal emulators and
// compares the resulting screen against ground truth.
//
// The renderer keeps a model of what the terminal is currently showing and
// writes only the difference between that model and the next frame. When the
// model drifts out of step with reality the output is still valid ANSI and
// still looks plausible; it just paints the wrong thing. Asserting on escape
// sequences cannot catch that, because there is no single correct sequence to
// compare against.
//
// So these tests compare against ground truth instead: run a sequence of
// frames incrementally on one terminal, paint the final frame from scratch on
// another, and require the two screens to match. Any disagreement is a bug in
// the incremental path.
//
// This lives in its own module because the reference emulator is a cgo package
// with a newer Go requirement, and neither cost belongs in the library that
// ships to users.
package conformance

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// The fuzzer needs to explore sequences of renderer operations, not just
// strings of text, because the bugs worth finding live in the interaction
// between frames. A single frame is nearly always painted correctly; it is the
// second frame, drawn as a diff against a model of the first, that goes wrong.
//
// So a fuzz input is decoded as a little program: a screen size, a set of
// renderer options, then a list of operations to run in order. Go's fuzzer
// mutates the raw bytes and coverage feedback steers it toward programs that
// reach new code in the renderer. That is the part a hand-written table of
// cases cannot do, since interesting programs are combinations nobody thinks
// to write down.

// Op is a single step in a fuzz program.
type Op struct {
	// Kind selects which operation to perform.
	Kind OpKind

	// Y is the row an OpDrawLine writes to, already reduced modulo the screen
	// height so it is always in range.
	Y int

	// Text is the content an OpDrawLine writes.
	Text string

	// N is a small integer argument, used by operations like OpMoveTo.
	N int

	// W and H are the new dimensions for an OpResize, already clamped to the
	// valid range.
	W, H int
}

// OpKind enumerates the renderer operations a fuzz program can perform.
type OpKind uint8

const (
	// OpDrawLine writes Text into row Y of the pending frame.
	OpDrawLine OpKind = iota

	// OpClear blanks the pending frame.
	OpClear

	// OpRender flushes the pending frame through the renderer's incremental
	// path. This is the operation under test; every other op exists to get
	// the renderer into an interesting state before one of these.
	OpRender

	// OpRedraw forces a full repaint, which should always resynchronise the
	// renderer's model with the terminal.
	OpRedraw

	// OpMoveTo repositions the cursor, which is a common source of drift
	// because it is where a wrong column model becomes a wrong write.
	OpMoveTo

	// OpResize changes the terminal and buffer dimensions to W by H. Resizing
	// is the biggest geometry change a terminal undergoes, and a renderer that
	// carries stale geometry across one will paint the wrong thing, so it is
	// worth fuzzing directly.
	OpResize

	// OpErase marks the screen to be repainted on the next render, without
	// performing that render. OpRedraw does both at once and so can never be
	// separated from what happens in between; an erase left pending across a
	// resize is a different thing entirely, and the one applications drawing
	// inline frames actually do when the frame changes shape.
	OpErase

	opKindCount
)

// opTable maps an input byte onto an operation. Its length is fixed and never
// changes, so adding a kind rewrites only the slots it is given: every corpus
// entry minted before it keeps decoding to the program it was minimised for.
// Choosing the kind by [OpKind] count instead made every saved entry mean
// something else the moment an op was added, silently, while still passing.
//
// TestCorpusDecodesStably pins what the saved entries decode to, so a change
// here fails loudly and the entries can be re-minted on purpose.
var opTable = [16]OpKind{
	OpDrawLine, OpClear, OpRender, OpRedraw,
	OpMoveTo, OpResize, OpErase, OpDrawLine,
	OpClear, OpRender, OpRedraw, OpMoveTo,
	OpResize, OpErase, OpDrawLine, OpRender,
}

// opByte is the input byte that decodes to kind. A hand-written seed goes
// through this rather than using the enum's numeric value, which stopped being
// the same thing when the decoder moved to a fixed slot table.
func opByte(kind OpKind) byte {
	for slot, k := range opTable {
		if k == kind {
			return byte(slot)
		}
	}
	panic("opTable does not name " + kind.String())
}

// Resize bounds. Screens stay small so failures stay readable, but the range
// is wide enough to shrink below and grow above the starting size, which is
// where stale-geometry bugs show up. Exported so the decoder's own tests can
// check that every OpResize lands inside them.
const (
	MinResizeW, MaxResizeW = 4, 32
	MinResizeH, MaxResizeH = 2, 8
)

// InlineRowsAbove is how many rows of someone else's output sit above an inline
// frame. They are the point, not scenery: an erase that reaches one row too far
// lands in them, and against a blank screen that mistake reads back as blanks
// and never shows.
const InlineRowsAbove = 2

// InlineSeedWidth is how many columns each of those rows uses. It has to fit the
// narrowest screen a program can ask for, or the text wraps, the rows above take
// more rows than they were given, and the frame no longer starts where
// InlineRowsAbove says it does.
const InlineSeedWidth = 2

// InlineTermHeight is the terminal height an inline program runs against. It
// leaves a row below the tallest frame: a frame reaching the last row scrolls on
// the next newline, and a scrolled screen sits at a different absolute row in
// every run, which a differential comparison would report as a bug.
const InlineTermHeight = InlineRowsAbove + MaxResizeH + 2

// String makes failures readable, since a raw OpKind number tells you nothing
// about what the renderer was asked to do.
func (k OpKind) String() string {
	switch k {
	case OpDrawLine:
		return "DrawLine"
	case OpClear:
		return "Clear"
	case OpRender:
		return "Render"
	case OpRedraw:
		return "Redraw"
	case OpMoveTo:
		return "MoveTo"
	case OpResize:
		return "Resize"
	case OpErase:
		return "Erase"
	default:
		return fmt.Sprintf("OpKind(%d)", uint8(k))
	}
}

// Program is a decoded fuzz input: a terminal size, renderer settings, and the
// operations to run.
type Program struct {
	// Width and Height are the terminal size, clamped to a small range. Small
	// screens are deliberate: they make wrapping and scrolling happen often,
	// and they keep failure output readable.
	Width, Height int

	// GraphemeWidth selects the renderer's width model, and is matched by the
	// emulator's own mode so both sides agree or disagree deliberately rather
	// than by accident.
	GraphemeWidth bool

	// ScrollOptim enables the hardware-scroll path, which is worth fuzzing
	// separately because it moves glyphs bodily and carries their painted
	// widths with them.
	ScrollOptim bool

	// Inline draws the frame inline instead of over the whole screen, the way
	// a prompt or a progress display does. It is a different renderer
	// entirely in the ways that matter here: the frame is shorter than the
	// terminal, so the model cannot assume it owns every row, and the cursor
	// moves relatively, so there is no absolute move to fall back on when the
	// model loses track of where it is. Bugs that need those conditions are
	// invisible to a fullscreen-only harness.
	Inline bool

	// Ops are the operations to run in order.
	Ops []Op
}

// String renders a program as reproducible Go-ish pseudocode. A fuzz failure is
// only useful if you can see what it did, and a hex dump of the input does not
// tell you that.
func (p Program) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "size=%dx%d graphemeWidth=%v scrollOptim=%v inline=%v\n",
		p.Width, p.Height, p.GraphemeWidth, p.ScrollOptim, p.Inline)
	for i, op := range p.Ops {
		switch op.Kind {
		case OpDrawLine:
			fmt.Fprintf(&b, "  %2d. DrawLine(y=%d, %q)\n", i, op.Y, op.Text)
		case OpMoveTo:
			fmt.Fprintf(&b, "  %2d. MoveTo(%d)\n", i, op.N)
		case OpResize:
			fmt.Fprintf(&b, "  %2d. Resize(%dx%d)\n", i, op.W, op.H)
		default:
			fmt.Fprintf(&b, "  %2d. %s\n", i, op.Kind)
		}
	}
	return b.String()
}

// corpusAlphabet is the set of clusters a fuzz program can draw. The fuzzer
// picks from this by index rather than consuming raw UTF-8, because letting it
// invent its own bytes wastes almost all its time on invalid encodings and
// widthless control characters. Choosing from a curated set means every
// generated line is made of clusters that actually stress the width model.
//
// The clusters are grouped by width behaviour. Everything from
// driftClusterOffset onward is a cluster where legacy wcwidth and grapheme
// width disagree, and those are the ones that provoke column drift. The
// clusters before that point exercise distinct code paths (combining marks,
// text presentation, a different wide script) without drifting, so the fuzzer
// explores them too.
var corpusAlphabet = []string{
	// Narrow ASCII.
	"a", "b", "c", "X", " ", ".", "|", "#",
	// Wide CJK.
	"世", "界",
	// Wide Hangul, a different script in the same width class.
	"가", "한",
	// Plain emoji, width 2, no modifiers.
	"\U0001fae0", // melting face
	// Combining marks: a base plus a zero-width combiner, width 1 total.
	"e\u0301", // é
	"n\u0303", // ñ
	// VS15 text presentation, forces narrow rendering, width 1.
	"\u2639\ufe0e", // frowning face, text style
	// ZWJ sequences where both width models agree at 2.
	"\U0001f469\u200d\U0001f4bb", // woman technologist
	"\U0001f426\u200d\U0001f525", // phoenix
	// Skin tone modifiers. Legacy wcwidth measures these at 4, two columns for
	// the base and two for the modifier, which is what ghostty's legacy mode
	// paints. They sit before driftClusterOffset only so the seeds stay pointed
	// at the sequences terminals disagree about; the fuzzer still reaches them,
	// and a four-column cluster is worth reaching.
	"\U0001f44d\U0001f3fd", // thumbs up, medium skin
	"\U0001f44b\U0001f3ff", // waving hand, dark skin

	// --- drift-prone clusters below: legacy wcwidth != grapheme width ---

	// VS16 emoji presentation: legacy says 1, grapheme says 2.
	"\u2639\ufe0f", // frowning face
	"\u2764\ufe0f", // heart
	"\u2708\ufe0f", // airplane
	// ZWJ with VS16: legacy says 1, grapheme says 2.
	"\u26d3\ufe0f\u200d\U0001f4a5", // broken chain
	// Regional indicators: legacy width varies wildly across terminals,
	// grapheme says 2. A single unpaired indicator is the most ambiguous case.
	"\U0001f1fa",           // single regional indicator U
	"\U0001f1fa\U0001f1f8", // flag US
	"\U0001f1ef\U0001f1f5", // flag JP
	// Keycap: legacy says 1, grapheme says 2.
	"1\ufe0f\u20e3", // keycap 1
}

// driftClusterOffset is where the drift-prone clusters begin in corpusAlphabet.
// Everything from here on is a VS16, ZWJ, regional-indicator, or keycap sequence
// where legacy wcwidth and grapheme width disagree.
const driftClusterOffset = 20

// driftIndices are the positions in corpusAlphabet whose clusters legacy
// wcwidth and grapheme width disagree about.
//
// Computed rather than written down, because the width tables underneath move
// with Unicode releases. A cluster that provokes drift today may not tomorrow,
// and a hardcoded list would keep pointing at it while quietly testing nothing.
// TestDriftPremise fails if the list ever comes out empty.
func driftIndices() []int {
	var idx []int
	for i := driftClusterOffset; i < len(corpusAlphabet); i++ {
		c := corpusAlphabet[i]
		if ansi.StringWidthWc(c) != ansi.StringWidth(c) {
			idx = append(idx, i)
		}
	}
	return idx
}

// DriftClusters are the clusters that legacy wcwidth and grapheme width
// disagree about, and so the ones that provoke column drift.
func DriftClusters() []string {
	var out []string
	for _, i := range driftIndices() {
		out = append(out, corpusAlphabet[i])
	}
	return out
}

// CorpusAlphabet returns the clusters a fuzz program can draw, for tests that
// need to reason about the corpus.
func CorpusAlphabet() []string {
	return append([]string(nil), corpusAlphabet...)
}

// Seeds is the starting corpus for the fuzz targets.
//
// Seeds matter more than they look. Coverage-guided fuzzing explores outward
// from what it is given, and random bytes mostly decode into programs that draw
// plain ASCII and never reach the width-handling code at all. These put the
// fuzzer inside the interesting region immediately: each one draws a
// drift-provoking cluster and renders more than once, so mutation starts from
// programs that already exercise the incremental path against awkward content.
func Seeds() [][]byte {
	// endOfLine is the alphabet index that terminates a drawn line.
	endOfLine := byte(len(corpusAlphabet))

	var seeds [][]byte
	for _, i := range driftIndices() {
		cluster := byte(i)

		// Cover both width models crossed with the scroll path and the frame
		// mode, since a bug can hide in any one of the combinations.
		for mode := byte(0); mode < 8; mode++ {
			seeds = append(seeds, []byte{
				14, 2, // 20x4
				mode,
				// Two adjacent clusters, then render: drift accumulates across
				// neighbours, so adjacency is the productive case.
				opByte(OpDrawLine), 0, cluster, cluster, endOfLine,
				opByte(OpRender),
				// A second frame, so the renderer has to diff rather than
				// paint, which is where the interesting bugs live.
				opByte(OpDrawLine), 1, cluster, 0, cluster, endOfLine,
				opByte(OpRender),
				// Shrink row 0, which leaves residue behind if the renderer's
				// column model is wrong.
				opByte(OpDrawLine), 0, 0, cluster, endOfLine,
				opByte(OpRender),
			})
		}
	}

	// Structural seeds, so the fuzzer does not have to discover Clear, Redraw
	// and MoveTo by chance. They still draw drifting clusters, so they explore
	// those operations somewhere worth being.
	if drift := driftIndices(); len(drift) > 0 {
		first := byte(drift[0])
		last := byte(drift[len(drift)-1])

		seeds = append(seeds,
			[]byte{
				14, 2, 0,
				opByte(OpDrawLine), 0, first, last, 8, endOfLine,
				opByte(OpRender),
				opByte(OpClear),
				opByte(OpRender),
				opByte(OpRedraw),
			},
			[]byte{
				10, 1, 1,
				opByte(OpDrawLine), 0, last, last, endOfLine,
				opByte(OpRender),
				opByte(OpMoveTo), 3,
				opByte(OpDrawLine), 0, 0, endOfLine,
				opByte(OpRender),
			},
		)

		// Resize seeds. Resizing is the biggest geometry change a terminal
		// undergoes, and the interesting failures come from carrying stale
		// geometry across one, so each seed draws, resizes, and draws again.
		// The dimensions are encoded relative to the resize bounds: a byte b
		// maps to minResize + b % (max-min+1).
		// The decoder maps a byte to a size within the resize bounds, so a seed
		// that wants a particular size has to encode it the same way. An inline
		// program may collapse to no rows, so its heights start from zero and
		// the same byte means a different height in each mode; pass the low
		// bound the target mode uses.
		resizeW := func(w int) byte { return byte((w - MinResizeW) % (MaxResizeW - MinResizeW + 1)) }
		resizeH := func(h, lo int) byte { return byte((h - lo) % (MaxResizeH - lo + 1)) }
		for mode := byte(0); mode < 8; mode++ {
			// An inline frame may collapse to nothing, so its heights decode
			// from a lower bound. Passing the fullscreen bound for all eight
			// modes silently shifted every inline resize in these seeds.
			lo := MinResizeH
			if mode&4 != 0 {
				lo = 0
			}
			seeds = append(seeds, []byte{
				14, 2, // 20x4
				mode,
				opByte(OpDrawLine), 0, first, first, last, last, endOfLine,
				opByte(OpRender),
				// Shrink, then draw a line that only fits the smaller screen.
				opByte(OpResize), resizeW(8), resizeH(3, lo),
				opByte(OpDrawLine), 0, first, 0, endOfLine,
				opByte(OpRender),
				// Grow back, which is where clipped content can leave residue.
				opByte(OpResize), resizeW(24), resizeH(6, lo),
				opByte(OpDrawLine), 0, last, last, last, endOfLine,
				opByte(OpRender),
			})
		}

		// An inline frame that changes shape. The erase is left pending across
		// the resize, which is what an application does when its view swaps for
		// a shorter one, and it is the case a single OpRedraw cannot express.
		// Where the erase starts from decides how much of the taller frame it
		// reaches, so a renderer that has lost track of the cursor leaves the
		// top of the old frame on screen.
		seeds = append(seeds, []byte{
			14, 5, // 20x7
			4, // inline
			opByte(OpDrawLine), 0, first, last, endOfLine,
			opByte(OpDrawLine), 4, first, endOfLine,
			opByte(OpRender),
			opByte(OpErase),
			opByte(OpResize), resizeW(20), resizeH(2, 0),
			opByte(OpDrawLine), 0, last, endOfLine,
			opByte(OpRender),
		})
	}

	// Plain seeds, so the fuzzer starts from the cell-level diff too. Every row
	// the seeds above draw holds a drift-prone cluster, and a row like that is
	// repainted whole rather than diffed. Each frame here reaches a different
	// way of changing cells: writing them, erasing them, moving them, and
	// writing them to move the cursor over them.
	index := func(cluster string) byte { return byte(slices.Index(corpusAlphabet, cluster)) }
	a, b, c, x, dot, space := index("a"), index("b"), index("c"), index("X"), index("."), index(" ")
	for mode := byte(0); mode < 8; mode++ {
		seed := []byte{
			14, 2, // 20x4
			mode,
			opByte(OpDrawLine), 0, a, b, c, a, b, c, a, b, c, a, endOfLine,
			opByte(OpDrawLine), 1,
		}
		seed = append(seed, slices.Repeat([]byte{a}, 16)...)
		seed = append(seed, endOfLine, opByte(OpRender))
		// Both ends of row 0 change and its middle doesn't, and the middle of
		// row 1 empties, far enough to erase rather than write.
		seed = append(seed, opByte(OpDrawLine), 0, c, b, c, a, b, c, a, b, c, c, endOfLine)
		seed = append(seed, opByte(OpDrawLine), 1, b)
		seed = append(seed, slices.Repeat([]byte{space}, 14)...)
		seed = append(seed, b, endOfLine, opByte(OpRender))
		// Row 0 loses a cell, so the rest of it moves.
		seed = append(seed, opByte(OpDrawLine), 0, b, c, a, b, c, a, b, c, c, endOfLine, opByte(OpRender))
		// Row 1 gains blanks on the left.
		seed = append(seed, opByte(OpDrawLine), 1)
		seed = append(seed, slices.Repeat([]byte{space}, 6)...)
		seed = append(seed, b, endOfLine, opByte(OpRender))
		// Row 0 ends at the cell that changed, and the cursor ends up on row 2.
		seed = append(seed, opByte(OpDrawLine), 0, b, c, x, endOfLine)
		seed = append(seed, opByte(OpDrawLine), 2, a, b, c, endOfLine, opByte(OpRender))
		// Going back up to row 0 is cheapest by writing the cell before the
		// change.
		seed = append(seed, opByte(OpDrawLine), 0, b, dot, x, endOfLine, opByte(OpRender))
		// Row 1 empties.
		seed = append(seed, opByte(OpDrawLine), 1, endOfLine, opByte(OpRender))

		// Every row moves up one, which may be scrolled rather than written.
		scroll := []byte{
			14, 2, // 20x4
			mode,
			opByte(OpDrawLine), 0, a, a, a, endOfLine,
			opByte(OpDrawLine), 1, b, b, b, endOfLine,
			opByte(OpDrawLine), 2, c, c, c, endOfLine,
			opByte(OpDrawLine), 3, x, x, x, endOfLine,
			opByte(OpRender),
			opByte(OpDrawLine), 0, b, b, b, endOfLine,
			opByte(OpDrawLine), 1, c, c, c, endOfLine,
			opByte(OpDrawLine), 2, x, x, x, endOfLine,
			opByte(OpDrawLine), 3, dot, dot, dot, endOfLine,
			opByte(OpRender),
		}
		seeds = append(seeds, seed, scroll)
	}

	return seeds
}

// decoder hands out small values from the fuzzer's byte string. Running off the
// end is normal and expected: the fuzzer supplies inputs of every length, so
// the decoder reports exhaustion rather than treating a short input as an
// error, and the caller simply stops building the program.
type decoder struct {
	buf []byte
	pos int
}

// next returns the next byte, or false once the input is exhausted.
func (d *decoder) next() (byte, bool) {
	if d.pos >= len(d.buf) {
		return 0, false
	}
	b := d.buf[d.pos]
	d.pos++
	return b, true
}

// intn returns a value in [0,n), or false if the input is exhausted. Taking one
// byte per value keeps the mapping from input bytes to program structure simple
// enough that the fuzzer's byte-level mutations translate into small, targeted
// program changes, which is what makes coverage feedback effective.
func (d *decoder) intn(n int) (int, bool) {
	b, ok := d.next()
	if !ok || n <= 0 {
		return 0, false
	}
	return int(b) % n, true
}

// intrange returns a value in [lo,hi], or false if the input is exhausted.
func (d *decoder) intrange(lo, hi int) (int, bool) {
	v, ok := d.intn(hi - lo + 1)
	if !ok {
		return 0, false
	}
	return lo + v, true
}

// DecodeProgram interprets fuzzer bytes as a program.
//
// Every byte string maps to some valid program, and the decoder never fails.
// That matters: if malformed inputs were rejected the fuzzer would spend its
// budget rediscovering the input format instead of exploring renderer
// behaviour.
func DecodeProgram(data []byte) Program {
	d := &decoder{buf: data}

	// Sizes stay small and odd-ish so wrapping and scrolling are common. A
	// wide cluster landing on the last column is one of the most productive
	// cases, and narrow screens hit it constantly.
	w, _ := d.intn(24)
	h, _ := d.intn(6)
	p := Program{Width: w + 6, Height: h + 2}

	if b, ok := d.next(); ok {
		// Independent bits, so the fuzzer can flip the width model, the scroll
		// path or the frame mode without disturbing the rest of the program.
		p.GraphemeWidth = b&1 != 0
		p.ScrollOptim = b&2 != 0
		p.Inline = b&4 != 0
	}

	// Bounded so a single input cannot run for an unreasonable time; the
	// fuzzer is far more effective with many short programs than a few long
	// ones.
	const maxOps = 24

	// The live dimensions, which an OpResize changes. DrawLine and MoveTo
	// bounds are computed from these so a line drawn after a resize is always
	// valid for the current screen, not the one the program started with.
	curW, curH := p.Width, p.Height

	for len(p.Ops) < maxOps {
		slot, ok := d.intn(len(opTable))
		if !ok {
			break
		}

		op := Op{Kind: opTable[slot]}
		switch op.Kind {
		case OpDrawLine:
			// A frame with no rows has nowhere to draw. Skip the op rather than
			// end the program: an inline frame may collapse to nothing and then
			// grow again, and truncating here made everything after a collapse
			// unreachable, including the redraw that proves it recovered.
			if curH <= 0 {
				continue
			}
			y, ok := d.intn(curH)
			if !ok {
				return p
			}
			op.Y = y

			// Build the line from whole clusters and stop before the right
			// margin, so content cannot wrap onto the next row. Wrapping is a
			// separate concern, and content spilling across rows would make
			// failures ambiguous about which row was actually wrong.
			var sb strings.Builder
			used := 0
			for {
				idx, ok := d.intn(len(corpusAlphabet) + 1)
				if !ok {
					return p
				}
				// The extra index terminates the line, letting the fuzzer
				// control length instead of always filling the row.
				if idx == len(corpusAlphabet) {
					break
				}
				g := corpusAlphabet[idx]
				gw := ansi.StringWidth(g)
				if used+gw > curW-1 {
					break
				}
				sb.WriteString(g)
				used += gw
			}
			op.Text = sb.String()

		case OpMoveTo:
			// Likewise, a frame with no columns has nowhere to move to.
			if curW <= 0 {
				continue
			}
			n, ok := d.intn(curW)
			if !ok {
				return p
			}
			op.N = n

		case OpResize:
			nw, ok := d.intrange(MinResizeW, MaxResizeW)
			if !ok {
				return p
			}
			// An inline frame is allowed to collapse to nothing. A view can
			// vanish while the application keeps drawing, and a frame with no
			// rows leaves the erase below it no row of its own to start from,
			// which is the case most likely to reach above the frame.
			minH := MinResizeH
			if p.Inline {
				minH = 0
			}
			nh, ok := d.intrange(minH, MaxResizeH)
			if !ok {
				return p
			}
			// An inline frame is never narrowed: the terminal rewraps the rows
			// it holds and carries the cursor somewhere a relative move cannot
			// find again, which is a property of the mode rather than a defect.
			// Widening is safe and worth fuzzing.
			if p.Inline {
				nw = max(nw, curW)
			}

			op.W, op.H = nw, nh
			curW, curH = nw, nh
		}

		p.Ops = append(p.Ops, op)
	}

	return p
}
