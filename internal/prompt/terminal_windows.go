//go:build windows

package prompt

import (
	"os"

	"golang.org/x/sys/windows"
)

func plainTerminal(output *os.File) bool {
	if os.Getenv("TERM") == "dumb" {
		return true
	}
	var mode uint32
	if err := windows.GetConsoleMode(windows.Handle(output.Fd()), &mode); err != nil {
		return true
	}
	return mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING == 0
}
