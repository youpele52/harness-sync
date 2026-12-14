//go:build windows

package prompt

import (
	"io"
	"os"

	"golang.org/x/sys/windows"
)

func readEscapePrefix(input io.Reader) (byte, error) {
	file, ok := input.(*os.File)
	if !ok {
		var one [1]byte
		_, err := io.ReadFull(input, one[:])
		return one[0], err
	}
	result, err := windows.WaitForSingleObject(windows.Handle(file.Fd()), 100)
	if err != nil {
		return 0, err
	}
	if result != windows.WAIT_OBJECT_0 {
		return keyCancel, nil
	}
	var one [1]byte
	_, err = io.ReadFull(file, one[:])
	return one[0], err
}
