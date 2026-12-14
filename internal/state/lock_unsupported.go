//go:build !darwin && !linux && !windows

package state

import (
	"fmt"
	"os"
)

// MutationLock is unavailable until native lock and no-follow primitives are
// implemented and tested for this platform. It never enables an unsafe write.
type MutationLock struct{}

func LockMutations(_ *os.Root) (*MutationLock, error) {
	return nil, fmt.Errorf("native mutation lock is not implemented on this platform")
}

func (*MutationLock) Close() error {
	return fmt.Errorf("native mutation lock is not implemented on this platform")
}
