package uv

import (
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// The two clusters that tell the terminals apart: an emoji keycap, and a
// conjunct of three consonants with a vowel sign.
const (
	probeKeycap   = "1\ufe0f\u20e3"
	probeConjunct = "स्त्री"
)

// probeRoom is wider than any answer, so if the cursor can't move past it, the
// clusters may not have had room either.
const probeRoom = "     "

// probeReports is how many cursor positions the query asks for: where it
// starts, and then one for each text it prints.
const probeReports = 4

// probeTimeout is how long to wait for the answers. After that, they are taken
// for the program's own, and F3 for a key again.
const probeTimeout = 2 * time.Second

// WidthProbe finds out how a terminal measures text, by printing two clusters
// and asking where the cursor ended up. Write [WidthProbe.Query], and pass the
// events that follow to [WidthProbe.Handle].
//
// The zero value is ready for one query.
type WidthProbe struct {
	asked time.Time
	cols  []int
	done  bool
}

// Query returns the sequence to write. It prints at the cursor, erases that
// again, and puts the cursor back, so nothing should be on the rest of the row.
// The primary device attributes request at the end is answered even by terminals
// that don't report the cursor position, so there is always an end to wait for.
func (p *WidthProbe) Query() string {
	p.asked = time.Now()
	var b strings.Builder
	b.WriteString(ansi.SaveCursor + ansi.ResetModeAutoWrap + ansi.RequestCursorPositionReport)
	for _, s := range []string{probeRoom, probeKeycap, probeConjunct} {
		b.WriteString(s + ansi.RequestCursorPositionReport + ansi.RestoreCursor + ansi.EraseLineRight)
	}
	b.WriteString(ansi.SetModeAutoWrap + ansi.RequestPrimaryDeviceAttributes)
	return b.String()
}

// Handle takes in an event. It reports whether the event was an answer to the
// probe, which the program didn't ask for and shouldn't see.
func (p *WidthProbe) Handle(ev Event) bool {
	if p.Done() {
		return false
	}
	switch ev := ev.(type) {
	case CursorPositionEvent:
		if len(p.cols) < probeReports {
			p.cols = append(p.cols, ev.X)
			return true
		}
	case KeyPressEvent:
		// On the first row, the answer looks like F3, and is sent as both.
		return ev.Code == KeyF3 && len(p.cols) < probeReports
	case MultiEvent:
		for _, e := range ev {
			if pos, ok := e.(CursorPositionEvent); ok && len(p.cols) < probeReports {
				p.cols = append(p.cols, pos.X)
				return true
			}
		}
	case PrimaryDeviceAttributesEvent:
		p.done = true
		return true
	}
	return false
}

// Done reports whether the terminal answered, or had long enough to.
func (p *WidthProbe) Done() bool {
	return p.done || time.Since(p.asked) >= probeTimeout
}

// Widths returns how the terminal measures text. It reports false if the
// terminal didn't say, or does it in a way we don't know.
func (p *WidthProbe) Widths() (ansi.Method, bool) {
	if !p.done || len(p.cols) != probeReports || p.cols[1]-p.cols[0] != len(probeRoom) {
		return 0, false
	}
	switch keycap, conjunct := p.cols[2]-p.cols[0], p.cols[3]-p.cols[0]; {
	case conjunct == 4:
		return ansi.WcWidth, true
	case conjunct == 3 && keycap == 2:
		return ansi.NoMarksWidth, true
	case conjunct == 2 && keycap == 2:
		return ansi.CappedWidth, true
	case conjunct == 2 && keycap == 1:
		return ansi.CappedNoMarksWidth, true
	case conjunct == 1 && keycap == 2:
		return ansi.GraphemeWidth, true
	}
	return 0, false
}
