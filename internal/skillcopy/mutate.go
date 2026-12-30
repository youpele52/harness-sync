package skillcopy

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"harness-sync/internal/securefs"
)

// Stage copies source into a newly created directory at absentDest. The target
// must not already exist. The returned digest is identical to Digest(source)
// for the verified source and staged trees. Files are created privately; Unix
// executable bits are retained while other permission bits are ignored.
func Stage(source, absentDest string) (string, error) {
	return Source{Path: source}.Stage(absentDest)
}

func (s Source) Stage(absentDest string) (string, error) { return s.StageNoting(absentDest, nil) }

// StageNoting reports the new directory to note, so that a caller can find it
// again when staging fails later on.
func (s Source) StageNoting(absentDest string, note func(os.FileInfo)) (string, error) {
	sourceRoot, err := openDirectoryRoot(s.Path)
	if err != nil {
		return "", err
	}
	defer sourceRoot.Close()
	if absentDest == "" || !filepath.IsAbs(absentDest) || filepath.Clean(absentDest) != absentDest || filepath.Base(absentDest) == "." {
		return "", fmt.Errorf("stage destination must be clean and absolute")
	}
	if pathsOverlap(sourceRoot.Name(), absentDest) {
		return "", fmt.Errorf("source and stage destination overlap")
	}
	parentPath, leaf := filepath.Dir(absentDest), filepath.Base(absentDest)
	parent, err := securefs.OpenRoot(parentPath)
	if err != nil {
		return "", fmt.Errorf("open stage parent: %w", err)
	}
	defer parent.Close()
	if err := parent.Mkdir(leaf, 0700); err != nil {
		return "", fmt.Errorf("create exclusive stage directory: %w", err)
	}
	destinationRoot, err := parent.OpenRoot(leaf)
	if err != nil {
		return "", fmt.Errorf("open stage directory %q: %w", absentDest, err)
	}
	defer destinationRoot.Close()
	created, err := destinationRoot.Stat(".")
	if err != nil {
		return "", err
	}
	if note != nil {
		note(created)
	}
	state := &treeWalker{source: s, hash: sha256.New(), visit: func(name string, mode fs.FileMode, directory bool, reader io.Reader, size int64) error {
		if name == "." {
			return nil
		}
		rel := filepath.FromSlash(name)
		if directory {
			if err := destinationRoot.Mkdir(rel, 0700); err != nil {
				return fmt.Errorf("create staged directory %q: %w", name, err)
			}
			return nil
		}
		file, err := destinationRoot.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return fmt.Errorf("create staged file %q: %w", name, err)
		}
		n, copyErr := io.Copy(file, reader)
		if copyErr == nil && n != size {
			copyErr = fmt.Errorf("copied %d bytes; expected %d", n, size)
		}
		if copyErr == nil {
			copyErr = file.Sync()
		}
		if copyErr == nil {
			copyErr = file.Chmod(0600 | mode.Perm()&0111)
		}
		closeErr := file.Close()
		if copyErr != nil {
			return fmt.Errorf("copy staged file %q: %w", name, copyErr)
		}
		if closeErr != nil {
			return closeErr
		}
		return nil
	}}
	if err := state.walk(sourceRoot, ".", 0); err != nil {
		return "", fmt.Errorf("stage copy at %s is incomplete: %w", absentDest, err)
	}
	if err := s.check(state); err != nil {
		return "", err
	}
	current, err := os.Lstat(absentDest)
	if err != nil || !current.IsDir() || !os.SameFile(created, current) {
		return "", fmt.Errorf("stage directory changed while copying")
	}
	digest := fmt.Sprintf("%x", state.hash.Sum(nil))
	stagedDigest, err := Digest(absentDest)
	if err != nil {
		return "", err
	}
	if stagedDigest != digest {
		return "", fmt.Errorf("staged tree verification failed")
	}
	sourceDigest, err := s.Digest()
	if err != nil {
		return "", err
	}
	if sourceDigest != digest {
		return "", fmt.Errorf("source tree changed while staging")
	}
	return digest, nil
}

// Remove deletes path only when its current real-tree digest equals expected.
// It never follows links or uses RemoveAll; directories are removed only after
// their known children have been removed and the directory is empty.
func Remove(path, expectedDigest string) error {
	if len(expectedDigest) != 64 || strings.ToLower(expectedDigest) != expectedDigest {
		return fmt.Errorf("expected digest must be lowercase SHA-256 hex")
	}
	if _, err := hex.DecodeString(expectedDigest); err != nil {
		return fmt.Errorf("expected digest must be lowercase SHA-256 hex")
	}
	actual, err := Digest(path)
	if err != nil {
		return err
	}
	if actual != expectedDigest {
		return fmt.Errorf("tree digest mismatch; refusing removal")
	}
	parentPath, leaf := filepath.Dir(path), filepath.Base(path)
	parent, err := securefs.OpenRoot(parentPath)
	if err != nil {
		return err
	}
	defer parent.Close()
	before, err := os.Lstat(path)
	if err != nil || !before.IsDir() {
		return fmt.Errorf("removal target is not a real directory")
	}
	root, err := parent.OpenRoot(leaf)
	if err != nil {
		return err
	}
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(before, opened) {
		root.Close()
		return fmt.Errorf("removal target changed while opening")
	}
	if err := removeContents(root, "."); err != nil {
		root.Close()
		return err
	}
	if err := root.Close(); err != nil {
		return err
	}
	current, err := os.Lstat(path)
	if err != nil || !current.IsDir() || !os.SameFile(opened, current) {
		return fmt.Errorf("removal target changed before deletion")
	}
	if err := parent.Remove(leaf); err != nil {
		return fmt.Errorf("remove empty verified directory: %w", err)
	}
	return nil
}

func removeContents(root *os.Root, name string) error {
	var entries []os.DirEntry
	if name == "." {
		dir, err := root.Open(".")
		if err != nil {
			return err
		}
		entries, err = dir.ReadDir(-1)
		dir.Close()
		if err != nil {
			return err
		}
	} else {
		dir, err := securefs.OpenSnapshotEntry(root, name, true)
		if err != nil {
			return err
		}
		entries, err = dir.File().ReadDir(-1)
		if err == nil {
			err = dir.Finish()
		}
		dir.Close()
		if err != nil {
			return err
		}
	}
	for _, entry := range entries {
		rel := filepath.ToSlash(filepath.Join(filepath.FromSlash(name), entry.Name()))
		info, err := root.Lstat(rel)
		if err != nil {
			return err
		}
		if info.IsDir() {
			if err := removeContents(root, rel); err != nil {
				return err
			}
		} else if info.Mode().IsRegular() {
			pinned, err := securefs.OpenSnapshotEntry(root, rel, false)
			if err != nil {
				return err
			}
			if err := pinned.Finish(); err != nil {
				pinned.Close()
				return err
			}
			if err := pinned.Close(); err != nil {
				return err
			}
			if err := root.Remove(filepath.FromSlash(rel)); err != nil {
				return err
			}
		} else {
			return fmt.Errorf("refusing to remove symlink or special entry %q", rel)
		}
	}
	if name != "." {
		return root.Remove(filepath.FromSlash(name))
	}
	return nil
}

func pathsOverlap(source, destination string) bool {
	rel, err := filepath.Rel(source, destination)
	return err == nil && (rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
