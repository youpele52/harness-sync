package state

import (
	"errors"
	"os"

	"harness-sync/internal/securefs"
)

// ReadManifest returns nil only when the manifest itself is absent. It reads
// without following links or creating state; callers must establish trust in
// the root and compare every record to current objects under lock.
func ReadManifest(root *os.Root) (*Manifest, error) {
	if err := securefs.CheckStateRoot(root); err != nil {
		return nil, err
	}
	parent, err := securefs.OpenParentNoFollow(root, "manifest.json")
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	data, err := parent.ReadPrivateRegular(8388608)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	manifest, err := ParseManifest(data)
	if err != nil {
		return nil, err
	}
	return &manifest, nil
}
