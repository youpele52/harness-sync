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
