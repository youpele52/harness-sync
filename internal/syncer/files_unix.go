//go:build darwin || linux

package syncer

import "os"

func reparse(os.FileInfo) bool { return false }
func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// Unix identities are stable across a same-filesystem rename.
func pinStage(_ string, identity string, _ bool) (func() (string, error), func(), error) {
	return func() (string, error) { return identity, nil }, func() {}, nil
}
