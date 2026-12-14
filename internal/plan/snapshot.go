package plan

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"harness-sync/internal/securefs"
)

// SnapshotSource hashes a source tree including supporting files and empty
// directories. It rejects symlinks and special files rather than importing
// managed links. This is an observation, not an atomic filesystem snapshot;
// callers must recompute and compare under lock before any mutation.
func SnapshotSource(rootPath string) ([]Entry, error) {
	entries, _, err := snapshotSource(rootPath, false)
	return entries, err
}

// SnapshotSourceWithIdentity captures the root identity and tree through one
// pinned root. It still must be recomputed under lock before any mutation.
func SnapshotSourceWithIdentity(rootPath string) ([]Entry, string, error) {
	return snapshotSource(rootPath, true)
}

func snapshotSource(rootPath string, withIdentity bool) ([]Entry, string, error) {
	if rootPath == "" {
		return nil, "", fmt.Errorf("source root is required")
	}
	rootPath, err := filepath.Abs(rootPath)
	if err != nil {
		return nil, "", err
	}
	initial, err := os.Lstat(rootPath)
	if err != nil {
		return nil, "", err
	}
	if !initial.IsDir() {
		return nil, "", fmt.Errorf("source must be a real directory: %s", rootPath)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, "", err
	}
	defer root.Close()
	current, err := root.Stat(".")
	if err != nil {
		return nil, "", err
	}
	if !os.SameFile(initial, current) {
		return nil, "", fmt.Errorf("source root changed while opening")
	}
	identity := ""
	if withIdentity {
		identity, err = securefs.RootIdentity(root)
		if err != nil {
			return nil, "", err
		}
	}
	entries := []Entry{}
	if err := snapshotDirectory(root, ".", &entries, nil); err != nil {
		return nil, "", err
	}
	if withIdentity {
		after, err := securefs.RootIdentity(root)
		if err != nil {
			return nil, "", fmt.Errorf("cannot revalidate source root identity: %w", err)
		}
		if after != identity {
			return nil, "", fmt.Errorf("source root identity changed while inspecting")
		}
	}
	return entries, identity, nil
}

func snapshotDirectory(root *os.Root, name string, result *[]Entry, budget *snapshotBudget) error {
	file, info, finish, closeEntry, err := openSnapshotEntry(root, name, true)
	if err != nil {
		return err
	}
	defer closeEntry()
	if !info.IsDir() {
		return fmt.Errorf("source path is not a directory: %s", name)
	}
	*result = append(*result, Entry{Path: name, Value: fmt.Sprintf("directory:%#o", info.Mode().Perm())})
	limit := -1
	if budget != nil {
		if budget.remaining < 1 || strings.Count(name, "/") > maxSkillDepth {
			return fmt.Errorf("skill snapshot entry or depth limit exceeded")
		}
		budget.remaining--
		limit = budget.remaining + 1
	}
	var children []os.DirEntry
	for {
		batch, readErr := file.ReadDir(limit)
		children = append(children, batch...)
		if budget != nil && len(children) > budget.remaining {
			return fmt.Errorf("skill snapshot entry limit exceeded")
		}
		if readErr != nil && readErr != io.EOF {
			return readErr
		}
		if budget == nil || readErr == io.EOF {
			break
		}
		if len(batch) == 0 {
			return io.ErrNoProgress
		}
		limit -= len(batch)
	}
	sort.Slice(children, func(i, j int) bool { return children[i].Name() < children[j].Name() })
	for _, child := range children {
		if budget != nil && (!utf8.ValidString(child.Name()) || strings.Contains(child.Name(), `\`)) {
			return fmt.Errorf("unsupported skill asset name")
		}
		childPath := path.Join(name, child.Name())
		info, err := root.Lstat(childPath)
		if err != nil {
			return err
		}
		switch {
		case info.IsDir():
			if err := snapshotDirectory(root, childPath, result, budget); err != nil {
				return err
			}
		case info.Mode().IsRegular():
			if err := snapshotFile(root, childPath, result, budget); err != nil {
				return err
			}
		default:
			return fmt.Errorf("source path must not be a symlink or special file: %s", childPath)
		}
	}
	return finish()
}

func openSnapshotEntry(root *os.Root, name string, directory bool) (*os.File, fs.FileInfo, func() error, func() error, error) {
	if name != "." {
		entry, err := securefs.OpenSnapshotEntry(root, name, directory)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		info, err := entry.File().Stat()
		if err != nil {
			entry.Close()
			return nil, nil, nil, nil, err
		}
		return entry.File(), info, entry.Finish, entry.Close, nil
	}
	if !directory {
		return nil, nil, nil, nil, fmt.Errorf("source root must be a directory")
	}
	before, err := root.Stat(".")
	if err != nil {
		return nil, nil, nil, nil, err
	}
	file, err := root.Open(".")
	if err != nil {
		return nil, nil, nil, nil, err
	}
	opened, err := file.Stat()
	if err != nil || !opened.IsDir() || !os.SameFile(before, opened) {
		file.Close()
		return nil, nil, nil, nil, fmt.Errorf("source root changed while opening")
	}
	finish := func() error {
		handle, err := file.Stat()
		if err != nil || !sameSnapshotInfo(opened, handle) {
			return fmt.Errorf("source root changed while inspecting")
		}
		current, err := os.Lstat(root.Name())
		if err != nil || !current.IsDir() || !sameSnapshotInfo(opened, current) {
			return fmt.Errorf("source root path changed while inspecting")
		}
		return nil
	}
	return file, opened, finish, file.Close, nil
}

func sameSnapshotInfo(before, after fs.FileInfo) bool {
	return os.SameFile(before, after) && before.Mode() == after.Mode() && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())
}

func snapshotFile(root *os.Root, name string, result *[]Entry, budget *snapshotBudget) error {
	file, before, finish, closeEntry, err := openSnapshotEntry(root, name, false)
	if err != nil {
		return err
	}
	defer closeEntry()
	if !before.Mode().IsRegular() {
		return fmt.Errorf("source path is not a regular file: %s", name)
	}
	hash := sha256.New()
	var reader io.Reader = file
	if budget != nil {
		if budget.remaining < 1 || before.Size() > budget.bytes || strings.Count(name, "/") > maxSkillDepth {
			return fmt.Errorf("skill snapshot entry, byte or depth limit exceeded")
		}
		budget.remaining--
		reader = io.LimitReader(file, budget.bytes+1)
	}
	n, err := io.Copy(hash, reader)
	if err != nil {
		return err
	}
	if budget != nil {
		if n != before.Size() || n > budget.bytes {
			return fmt.Errorf("skill asset changed size or exceeded budget")
		}
		budget.bytes -= n
	}
	after, err := file.Stat()
	if err != nil {
		return err
	}
	if !sameSnapshotInfo(before, after) {
		return fmt.Errorf("source changed while reading: %s", name)
	}
	if err := finish(); err != nil {
		return err
	}
	*result = append(*result, Entry{Path: name, Value: fmt.Sprintf("file:%#o:%x", before.Mode().Perm(), hash.Sum(nil))})
	return nil
}
