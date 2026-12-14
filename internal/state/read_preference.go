package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"harness-sync/internal/pathcheck"
	"harness-sync/internal/securefs"
)

// ReadPreference reads a per-user tool-state directory without creating it.
// A missing preference selects OpenCode; unsafe or invalid state is an error.
func ReadPreference(dir string) (Preference, error) {
	if !filepath.IsAbs(dir) {
		return Preference{}, fmt.Errorf("state directory must be absolute")
	}
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		if err := pathcheck.MissingAncestor(dir); err != nil {
			return Preference{}, err
		}
		return ParsePreference(nil, true)
	}
	if err != nil {
		return Preference{}, err
	}
	if !info.IsDir() {
		return Preference{}, fmt.Errorf("state directory must be a real directory")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Preference{}, err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil {
		return Preference{}, err
	}
	if !os.SameFile(info, opened) {
		return Preference{}, fmt.Errorf("state directory changed while opening")
	}
	if err := securefs.CheckStateRoot(root); err != nil {
		return Preference{}, err
	}
	parent, err := securefs.OpenParentNoFollow(root, "preference.json")
	if err != nil {
		return Preference{}, err
	}
	defer parent.Close()
	data, err := parent.ReadPrivateRegular(65536)
	if errors.Is(err, os.ErrNotExist) {
		return ParsePreference(nil, true)
	}
	if err != nil {
		return Preference{}, err
	}
	return ParsePreference(data, false)
}
