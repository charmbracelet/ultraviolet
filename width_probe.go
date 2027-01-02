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

// probeKeyTimeout is how long F3 may be one of the answers. After that it is a
// key again, as a terminal may never answer.
const probeKeyTimeout = 2 * time.Second

// WidthProbe finds out how a terminal measures text, by printing two clusters
// and asking where the cursor ended up. Write [WidthProbe.Query], and pass
// every event that follows to [WidthProbe.Handle].
//
// Terminals answer in order, so the answers are told from the program's own by
// being the first. Don't write the query while a request for the cursor
// position or the primary device attributes is waiting for its answer.
type WidthProbe struct {
	waiting bool
	first   time.Time // when the first event came in after the query
	reports []Position
	extra   bool // there were more reports than we asked for
}

// Query returns the sequence to write, and starts over if the probe was used
// before. It's best sent before anything is drawn:
//   - It prints at the cursor, erases the rest of the row, and puts the cursor
//     back.
//   - It replaces the position saved with [ansi.SaveCursor].
//   - It leaves autowrap on.
//
// The primary device attributes request at the end is answered even by terminals
// that don't report the cursor position, so there is always an end to wait for.
func (p *WidthProbe) Query() string {
	*p = WidthProbe{waiting: true}
	var b strings.Builder
	b.WriteString(ansi.SaveCursor + ansi.ResetModeAutoWrap + ansi.RequestCursorPositionReport)
	for _, s := range []string{probeRoom, probeKeycap, probeConjunct} {
		b.WriteString(s + ansi.RequestCursorPositionReport + ansi.RestoreCursor + ansi.EraseLineRight)
	}
	b.WriteString(ansi.SetModeAutoWrap + ansi.RequestPrimaryDeviceAttributes)
	return b.String()
}

// Handle takes in an event. It reports whether the event was an answer to the
// probe, which the program didn't ask for and shouldn't see. However late the
// answers are, they are still taken.
func (p *WidthProbe) Handle(ev Event) bool {
	if !p.waiting {
		return false
	}
	// Count from here instead of from the query, as the program may have been
	// too busy to take in the answers.
	if p.first.IsZero() {
		p.first = time.Now()
	}
	switch ev := ev.(type) {
	case CursorPositionEvent:
		return p.report(Position(ev))
	case KeyPressEvent:
		// On the first row, the answer looks like F3, and is sent as both.
		return ev.Code == KeyF3 && len(p.reports) < probeReports && time.Since(p.first) < probeKeyTimeout
	case MultiEvent:
		for _, e := range ev {
			if pos, ok := e.(CursorPositionEvent); ok {
				return p.report(Position(pos))
			}
		}
	case PrimaryDeviceAttributesEvent:
		p.waiting = false
		return true
	}
	return false
}

// report takes in a cursor position, and reports whether it's one of ours.
func (p *WidthProbe) report(pos Position) bool {
	if len(p.reports) == probeReports {
		p.extra = true // then we can't tell which were ours
		return false
	}
	if len(p.reports) > 0 && pos.Y != p.reports[0].Y {
		return false // the probe stays on its row
	}
	p.reports = append(p.reports, pos)
	return true
}

// Done reports whether the terminal answered.
func (p *WidthProbe) Done() bool { return !p.waiting && !p.first.IsZero() }

// Widths returns the method closest to how the terminal measures text. It
// reports false if the terminal didn't say, or does it in a way we don't know.
func (p *WidthProbe) Widths() (ansi.Method, bool) {
	if !p.Done() || p.extra || len(p.reports) != probeReports {
		return 0, false
	}
	moved := func(i int) int { return p.reports[i].X - p.reports[0].X }
	if moved(1) != len(probeRoom) {
		return 0, false
	}
	switch keycap, conjunct := moved(2), moved(3); { //nolint:mnd
	case conjunct == 4 && (keycap == 1 || keycap == 2):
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
