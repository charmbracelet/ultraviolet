package uv

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestSendInputBatchKeepsUnreadBytes(t *testing.T) {
	readc := make(chan []byte, 1)
	var buf bytes.Buffer
	buf.WriteString("first")
	if !sendInputBatch(t.Context(), readc, buf.Bytes()) {
		t.Fatal("failed to send input batch")
	}
	data := <-readc
	buf.Reset()
	buf.WriteString("other")
	if got := string(data); got != "first" {
		t.Fatalf("received %q, want %q", got, "first")
	}
}

// TestInputLoopDoesNotReuseTheReadBuffer is the regression test for #176. the
// input loop handed the event loop a slice of its own read buffer, and its
// next read could overwrite those bytes before the event loop had copied them,
// so one input sequence arrived as the bytes of the next.
//
// two different replies go in back to back, the way a terminal answers two
// queries, and every round must produce them in order.
func TestInputLoopDoesNotReuseTheReadBuffer(t *testing.T) {
	const (
		rounds = 2000
		decrpm = "\x1b[?1016;2$y"      // a mode report, eleven bytes
		kitty  = "\x1b_Gi=31;OK\x1b\\" // a kitty graphics reply; its first eleven bytes differ
	)

	con := newPipeConsole()
	tm := NewTerminal(con, nil)
	if err := tm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer stopAfterInputEnds(t, tm, con)

	for i := range rounds {
		con.send(decrpm)
		con.send(kitty)
		got := nextReplies(tm, 2)
		if len(got) != 2 || !isModeReport(got[0]) || !isKittyReply(got[1]) {
			t.Fatalf("round %d: replies arrived as %s, want [uv.ModeReportEvent uv.KittyGraphicsEvent]",
				i, typesOf(got))
		}
	}
}

// A reply that arrives in two pieces, with a pause longer than the event
// timeout between them, comes out of the input loop whole.
func TestInputLoopWaitsForTheRestOfAReply(t *testing.T) {
	con := newPipeConsole()
	tm := NewTerminal(con, nil)
	if err := tm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer stopAfterInputEnds(t, tm, con)

	con.send("\x1b[?20")
	time.Sleep(2 * DefaultEventTimeout)
	con.send("26;1$y")
	if got := nextReplies(tm, 1); len(got) != 1 || !isModeReport(got[0]) {
		t.Errorf("reply arrived as %s, want [uv.ModeReportEvent]", typesOf(got))
	}
}

// The same goes for a reply of any other kind.
func TestInputLoopWaitsForTheRestOfAnyReply(t *testing.T) {
	con := newPipeConsole()
	tm := NewTerminal(con, nil)
	if err := tm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer stopAfterInputEnds(t, tm, con)

	for _, seq := range []string{
		"\x1b[12;40R", "\x1b]11;rgb:1a1a/1b1b/2c2c\x1b\\", "\x1bP>|XTerm(388)\x1b\\", "\x1b_Gi=31;OK\x1b\\",
	} {
		_, want := new(EventDecoder).Decode([]byte(seq))
		for _, cut := range []int{3, len(seq) - 1} {
			con.send(seq[:cut])
			time.Sleep(3 * DefaultEventTimeout)
			con.send(seq[cut:])
			if got := nextReplies(tm, 1); !reflect.DeepEqual(got, []Event{want}) {
				t.Fatalf("%q split after byte %d: got %#v, want %#v", seq, cut, got, want)
			}
		}
	}
}

// A key that can't be part of a reply is not held back by an unfinished one.
func TestInputLoopKeyInterruptsUnfinishedReply(t *testing.T) {
	con := newPipeConsole()
	tm := NewTerminal(con, nil)
	if err := tm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer stopAfterInputEnds(t, tm, con)

	con.send("\x1b]11;rgb:")
	time.Sleep(3 * DefaultEventTimeout)
	con.send("\x03")
	want := []Event{UnknownEvent("\x1b]11;rgb:"), KeyPressEvent{Code: 'c', Mod: ModCtrl}}
	if got := nextReplies(tm, 2); !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

// nextReplies collects up to n events other than the window size Start
// reports on its own, and returns early with what it has if they stop
// coming. a reply the corruption swallowed shows up as a short result, not a
// hang.
func nextReplies(tm *Terminal, n int) []Event {
	deadline := time.After(time.Second)
	var got []Event
	for len(got) < n {
		select {
		case ev := <-tm.Events():
			if _, ok := ev.(WindowSizeEvent); ok {
				continue
			}
			got = append(got, ev)
		case <-deadline:
			return got
		}
	}
	return got
}

func isModeReport(ev Event) bool {
	_, ok := ev.(ModeReportEvent)
	return ok
}

func isKittyReply(ev Event) bool {
	_, ok := ev.(KittyGraphicsEvent)
	return ok
}

func typesOf(evs []Event) string {
	names := make([]string, len(evs))
	for i, ev := range evs {
		names[i] = fmt.Sprintf("%T", ev)
	}
	return fmt.Sprint(names)
}
