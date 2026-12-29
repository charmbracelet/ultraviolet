//go:build windows
// +build windows

package uv

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	xwindows "github.com/charmbracelet/x/windows"
)

func keyRecord(down bool, vk uint16, char uint16) xwindows.InputRecord {
	r := xwindows.InputRecord{EventType: xwindows.KEY_EVENT}
	if down {
		binary.LittleEndian.PutUint32(r.Event[0:], 1)
	}
	binary.LittleEndian.PutUint16(r.Event[4:], 1)
	binary.LittleEndian.PutUint16(r.Event[6:], vk)
	binary.LittleEndian.PutUint16(r.Event[10:], char)
	return r
}

// In VT input mode, the characters that are not on the keyboard layout are in
// the release of the Alt key, and the other releases are ignored.
func TestSerializeWin32InputRecordsAltNumpad(t *testing.T) {
	const want = "a\u2013\u00b2\U0001f600b"
	var records []xwindows.InputRecord
	for _, r := range want {
		for _, c := range utf16.Encode([]rune{r}) {
			if r < 0x80 {
				vk := uint16(strings.ToUpper(string(r))[0])
				records = append(records, keyRecord(true, vk, c), keyRecord(false, vk, c))
			} else {
				records = append(records, keyRecord(false, xwindows.VK_MENU, c))
			}
		}
	}
	// releasing Alt without a character
	records = append(records, keyRecord(false, xwindows.VK_MENU, 0))

	d := NewTerminalReader(strings.NewReader(""), "")
	d.vtInput = true
	var all bytes.Buffer
	d.serializeWin32InputRecords(records, &all)
	if got := all.String(); got != want {
		t.Errorf("in one read: got %q, want %q", got, want)
	}

	// the halves of a surrogate pair may come in separate reads
	var single bytes.Buffer
	for _, r := range records {
		d.serializeWin32InputRecords([]xwindows.InputRecord{r}, &single)
	}
	if got := single.String(); got != want {
		t.Errorf("in single reads: got %q, want %q", got, want)
	}
}
