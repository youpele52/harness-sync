package plan

import (
	"fmt"
	"io"
	"os"

	"harness-sync/internal/securefs"
)

// ObserveRecoveryDirectory verifies no-follow identity and observes emptiness.
// It is a point-in-time observation, not durable journal evidence or consent.
func ObserveRecoveryDirectory(root *os.Root, relative string) (securefs.Observation, error) {
	parent, err := securefs.OpenParentNoFollow(root, relative)
	if err != nil {
		return securefs.Observation{}, err
	}
	defer parent.Close()
	before, err := parent.Observe()
	if err != nil || before.Kind == "absent" {
		return before, err
	}
	if before.Kind != "directory" {
		return before, nil
	}
	entry, err := securefs.OpenSnapshotEntry(root, relative, true)
	if err != nil {
		return securefs.Observation{}, err
	}
	defer entry.Close()
	identity, err := entry.Identity()
	if err != nil || identity == "" || identity != before.Identity {
		return securefs.Observation{}, fmt.Errorf("directory changed while opening recovery observation")
	}
	children, err := entry.File().ReadDir(1)
	if err != nil && err != io.EOF {
		return securefs.Observation{}, err
	}
	empty := len(children) == 0 && err == io.EOF
	if err := entry.Finish(); err != nil {
		return securefs.Observation{}, err
	}
	after, err := parent.Observe()
	if err != nil || after.Kind != "directory" || after.Identity == "" || after.Identity != before.Identity {
		return securefs.Observation{}, fmt.Errorf("directory changed while observing recovery state")
	}
	after.DirectoryEmpty = &empty
	return after, nil
}
