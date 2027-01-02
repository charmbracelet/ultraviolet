package uv

import (
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/term"
)

func makeRaw(inTty, outTty term.File) (inTtyState, outTtyState *term.State, err error) {
	// The input and the output are the same terminal, so one is enough.
	err = ErrNotTerminal
	for _, f := range []term.File{inTty, outTty} {
		if f == nil {
			continue
		}
		inTtyState, err = term.MakeRaw(f.Fd())
		if err == nil {
			return inTtyState, nil, nil
		}
	}
	return nil, nil, err //nolint:wrapcheck
}

func getWinsize(inTty, outTty term.File) (ws Winsize, err error) {
	w, h, err := getSize(inTty, outTty)
	if err != nil {
		return Winsize{}, err
	}
	return Winsize{
		Row: uint16(h), //nolint:gosec
		Col: uint16(w), //nolint:gosec

		Xpixel: envUint16("XPIXELS"),
		Ypixel: envUint16("YPIXELS"),
	}, nil
}

func getSize(inTty, outTty term.File) (w, h int, err error) {
	err = ErrNotTerminal
	for _, f := range []term.File{inTty, outTty} {
		if f == nil {
			continue
		}
		w, h, err = term.GetSize(f.Fd())
		if err == nil {
			return w, h, nil
		}
	}
	return 0, 0, err //nolint:wrapcheck
}

// envUint16 returns the number in an environment variable, or 0. It reads the
// file in /env because [os.Getenv] does not see changes by other processes,
// such as the terminal emulator.
func envUint16(name string) uint16 {
	b, err := os.ReadFile("/env/" + name)
	if err != nil {
		return 0
	}
	n, err := strconv.ParseUint(strings.Trim(string(b), " \n\x00"), 10, 16)
	if err != nil {
		return 0
	}
	return uint16(n)
}

func optimizeMovements(*term.State) (useTabs, useBspace bool) {
	return false, false
}
