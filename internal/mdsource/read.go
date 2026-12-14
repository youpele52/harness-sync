package mdsource

import (
	"os"

	"harness-sync/internal/securefs"
)

// ReadDefinition reads a bounded real file without following parent or leaf
// symlinks. It does not establish source-promotion eligibility.
func ReadDefinition(root *os.Root, name string) ([]byte, error) {
	parent, err := securefs.OpenParentNoFollow(root, name)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	return parent.ReadRegular(4194304)
}
