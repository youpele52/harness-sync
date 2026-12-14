//go:build !windows

package prompt

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

func readEscapePrefix(input io.Reader) (byte, error) {
	if file, ok := input.(*os.File); ok {
		ready := []unix.PollFd{{Fd: int32(file.Fd()), Events: unix.POLLIN}}
		count, err := unix.Poll(ready, 100)
		if err != nil {
			return 0, err
		}
		if count == 0 {
			return keyCancel, nil
		}
	}
	var one [1]byte
	_, err := io.ReadFull(input, one[:])
	return one[0], err
}
