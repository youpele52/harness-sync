//go:build !darwin && !linux && !windows

package bootstrap

import (
	"errors"
	"os"
)

func checkPrivateDirectory(*os.Root) error {
	return errors.New("private backup directories are unsupported on this platform")
}
