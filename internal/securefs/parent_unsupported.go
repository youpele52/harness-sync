//go:build !darwin && !linux && !windows

// Package securefs fails closed until native primitives are implemented.
package securefs

import (
	"fmt"
	"os"
)

type PinnedParent struct{}

func RootIdentity(_ *os.Root) (string, error) {
	return "", fmt.Errorf("native root identity is not implemented on this platform")
}

func (*PinnedParent) ReadPrivateRegular(int64) ([]byte, error) {
	return nil, fmt.Errorf("native state-file ownership validation is not implemented on this platform")
}

func (*PinnedParent) ReadRegular(int64) ([]byte, error) {
	return nil, fmt.Errorf("native no-follow file reading is not implemented on this platform")
}

func (*PinnedParent) Observe() (Observation, error) {
	return Observation{}, fmt.Errorf("native no-follow inspection is not implemented on this platform")
}

func (*PinnedParent) ObserveBounded(int64) (Observation, error) {
	return Observation{}, fmt.Errorf("native no-follow inspection is not implemented on this platform")
}

func OpenParentNoFollow(_ *os.Root, _ string) (*PinnedParent, error) {
	return nil, fmt.Errorf("native no-follow parent traversal is not implemented on this platform")
}

func (*PinnedParent) Revalidate() error {
	return fmt.Errorf("native no-follow parent traversal is not implemented on this platform")
}
func (*PinnedParent) Close() error {
	return fmt.Errorf("native no-follow parent traversal is not implemented on this platform")
}
