//go:build !windows

package prompt

import "os"

func plainTerminal(_ *os.File) bool {
	return os.Getenv("TERM") == "dumb"
}
