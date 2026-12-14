//go:build !darwin && !linux && !windows

package securefs

import (
	"fmt"
	"os"
)

type SnapshotEntry struct{}

func OpenSnapshotEntry(*os.Root, string, bool) (*SnapshotEntry, error) {
	return nil, fmt.Errorf("no-follow source snapshots are unsupported on this platform")
}

func (*SnapshotEntry) File() *os.File { return nil }
func (*SnapshotEntry) Identity() (string, error) {
	return "", fmt.Errorf("no-follow source snapshots are unsupported on this platform")
}
func (*SnapshotEntry) Finish() error {
	return fmt.Errorf("no-follow source snapshots are unsupported on this platform")
}
func (*SnapshotEntry) Close() error {
	return fmt.Errorf("no-follow source snapshots are unsupported on this platform")
}
