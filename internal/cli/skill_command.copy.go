package cli

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func copyEmbeddedSkill(source fs.FS, destination string) error {
	return fs.WalkDir(source, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if name == "." {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("skill bundle contains a link")
		}
		out := filepath.Join(destination, filepath.FromSlash(name))
		if entry.IsDir() {
			return os.Mkdir(out, 0700)
		}
		data, err := fs.ReadFile(source, name)
		if err != nil {
			return err
		}
		return os.WriteFile(out, data, 0600)
	})
}

func randomSuffix() string { var id [16]byte; rand.Read(id[:]); return hex.EncodeToString(id[:]) }
