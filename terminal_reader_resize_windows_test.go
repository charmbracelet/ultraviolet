//go:build windows
// +build windows

package uv

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"syscall"
	"testing"

	"github.com/charmbracelet/x/ansi"
	xwindows "github.com/charmbracelet/x/windows"
	"golang.org/x/sys/windows"
)

// A resize record has the size of the screen buffer. With scrollback, that is
// taller than the window, and the window size is the one to report.
func TestSerializeWin32InputRecordsResizeWithScrollback(t *testing.T) {
	const childEnv = "UV_TEST_RESIZE_WITH_SCROLLBACK"
	if os.Getenv(childEnv) == "" {
		// Run the test again in a console of its own, because the test runner
		// may not have one.
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), childEnv+"=1")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}

	conout, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer conout.Close()

	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Handle(conout.Fd()), &info); err != nil {
		t.Fatal(err)
	}
	width := int(info.Window.Right - info.Window.Left + 1)
	height := int(info.Window.Bottom - info.Window.Top + 1)

	record := xwindows.InputRecord{EventType: xwindows.WINDOW_BUFFER_SIZE_EVENT}
	binary.LittleEndian.PutUint16(record.Event[0:], uint16(width))
	binary.LittleEndian.PutUint16(record.Event[2:], uint16(height+1000))

	// The second record changes only the scrollback, which is no resize.
	taller := record
	binary.LittleEndian.PutUint16(taller.Event[2:], uint16(height+2000))

	var buf bytes.Buffer
	NewTerminalReader(nil, "dumb").serializeWin32InputRecords([]xwindows.InputRecord{record, taller}, &buf)
	if got, want := buf.String(), ansi.WindowOp(8, height, width); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
