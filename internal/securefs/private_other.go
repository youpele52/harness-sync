//go:build !windows

package securefs

import "os"

func MkdirPrivate(path string) error { return os.Mkdir(path, 0700) }

func CreatePrivate(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
}
