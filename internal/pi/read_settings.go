package pi

import (
	"errors"
	"fmt"
	"os"

	"harness-sync/internal/pathcheck"
	"harness-sync/internal/securefs"
)

// ReadSettings reads only a real user settings file without creating anything.
// It does not validate ownership and must not authorize a subsequent write.
func ReadSettings(configRoot string) ([]byte, bool, error) {
	return ReadUserSettings(configRoot, "settings.json")
}

// ReadUserSettings reads a single named settings layer without interpreting it.
func ReadUserSettings(configRoot, file string) ([]byte, bool, error) {
	info, err := os.Lstat(configRoot)
	if os.IsNotExist(err) {
		if err := pathcheck.MissingAncestor(configRoot); err != nil {
			return nil, false, err
		}
		return nil, false, nil
	}
	if err != nil || !info.IsDir() {
		return nil, false, fmt.Errorf("user config root is unreadable or not a real directory")
	}
	root, err := os.OpenRoot(configRoot)
	if err != nil {
		return nil, false, fmt.Errorf("user config root could not be opened")
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return nil, false, fmt.Errorf("user config root changed")
	}
	parent, err := securefs.OpenParentNoFollow(root, file)
	if err != nil {
		return nil, false, fmt.Errorf("settings parent could not be inspected: %w", err)
	}
	defer parent.Close()
	data, err := parent.ReadRegular(1048576)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("settings is unreadable or not a real file: %w", err)
	}
	return data, true, nil
}
