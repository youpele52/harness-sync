// Package skillcopy provides bounded, no-follow tree hashing and copy staging.
package skillcopy

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"harness-sync/internal/securefs"
)

const (
	maxEntries = 32768
	maxBytes   = 256 << 20
	maxDepth   = 64
)

type treeWalker struct {
	source  Source
	renamed bool
	hash    hash.Hash
	entries int
	bytes   int64
	visit   func(string, fs.FileMode, bool, io.Reader, int64) error
}

// Digest hashes every real directory and regular file below root. Entry order
// and file contents determine the digest; permissions and timestamps do not.
// Symlinks, reparse points, special files, and trees beyond the fixed bounds
// are rejected. The result is a lowercase SHA-256 hex string.
func Digest(rootPath string) (string, error) { return Source{Path: rootPath}.Digest() }

func FileHashes(rootPath string) (map[string]string, string, error) {
	return Source{Path: rootPath}.FileHashes()
}

func (s Source) FileHashes() (map[string]string, string, error) {
	files := map[string]string{}
	digest, err := digestTree(s, func(name string, _ fs.FileMode, dir bool, r io.Reader, size int64) error {
		if dir {
			return nil
		}
		h := sha256.New()
		if _, err := io.CopyN(h, r, size); err != nil {
			return err
		}
		files[name] = fmt.Sprintf("%x", h.Sum(nil))
		return nil
	})
	return files, digest, err
}
func digestTree(source Source, visit func(string, fs.FileMode, bool, io.Reader, int64) error) (string, error) {
	root, err := openDirectoryRoot(source.Path)
	if err != nil {
		return "", err
	}
	defer root.Close()
	initial, err := root.Stat(".")
	if err != nil {
		return "", err
	}
	state := &treeWalker{source: source, hash: sha256.New(), visit: visit}
	if err := state.walk(root, ".", 0); err != nil {
		return "", err
	}
	if err := source.check(state); err != nil {
		return "", err
	}
	current, err := os.Lstat(root.Name())
	if err != nil || !current.IsDir() || !os.SameFile(initial, current) {
		return "", fmt.Errorf("tree root changed while inspecting")
	}
	return fmt.Sprintf("%x", state.hash.Sum(nil)), nil
}

func openDirectoryRoot(name string) (*os.Root, error) {
	if name == "" || !filepath.IsAbs(name) || filepath.Clean(name) != name {
		return nil, fmt.Errorf("tree root must be clean and absolute")
	}
	return securefs.OpenRoot(name)
}

func (w *treeWalker) walk(root *os.Root, name string, depth int) error {
	if depth > maxDepth {
		return fmt.Errorf("tree exceeds maximum depth")
	}
	entry, err := openEntry(root, name, true)
	if err != nil {
		return fmt.Errorf("inspect directory %q: %w", name, err)
	}
	defer entry.close()
	info, err := entry.file.Stat()
	if err != nil || !info.IsDir() {
		return fmt.Errorf("tree entry %q is not a real directory", name)
	}
	if err := w.addEntry('d', name, 0); err != nil {
		return err
	}
	if w.visit != nil {
		if err := w.visit(name, info.Mode(), true, nil, 0); err != nil {
			return err
		}
	}
	children, err := entry.file.ReadDir(maxEntries - w.entries + 1)
	if len(children) > maxEntries-w.entries {
		return fmt.Errorf("tree exceeds %d entries", maxEntries)
	}
	if err != nil && err != io.EOF {
		return err
	}
	sort.Slice(children, func(i, j int) bool { return children[i].Name() < children[j].Name() })
	for _, child := range children {
		childName := path.Join(name, child.Name())
		w.entries++
		if w.entries > maxEntries {
			return fmt.Errorf("tree exceeds %d entries", maxEntries)
		}
		info, err := root.Lstat(childName)
		if err != nil {
			return fmt.Errorf("inspect %q: %w", childName, err)
		}
		switch {
		case info.IsDir():
			if err := w.walk(root, childName, depth+1); err != nil {
				return err
			}
		case info.Mode().IsRegular():
			if err := w.file(root, childName); err != nil {
				return err
			}
		default:
			return fmt.Errorf("tree entry %q is a symlink or special file", childName)
		}
	}
	if err := entry.finish(); err != nil {
		return fmt.Errorf("directory %q changed while inspecting: %w", name, err)
	}
	return nil
}

func (w *treeWalker) file(root *os.Root, name string) error {
	entry, err := openEntry(root, name, false)
	if err != nil {
		return fmt.Errorf("inspect file %q: %w", name, err)
	}
	defer entry.close()
	file := entry.file
	before, err := file.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Size() < 0 {
		return fmt.Errorf("tree entry %q is not a regular file", name)
	}
	var content io.Reader = file
	size := before.Size()
	if size > maxBytes-w.bytes {
		return fmt.Errorf("tree exceeds %d bytes", maxBytes)
	}
	changed, err := w.rewrite(name, file, size)
	if err != nil {
		return err
	}
	if changed != nil {
		content, size = bytes.NewReader(changed), int64(len(changed))
		if size > maxBytes-w.bytes {
			return fmt.Errorf("tree exceeds %d bytes", maxBytes)
		}
	}
	if err := w.addEntry('f', name, uint64(size)); err != nil {
		return err
	}
	if w.visit != nil {
		// Hash the same bytes we stage, not a second read of a mutable file.
		reader := io.TeeReader(io.LimitReader(content, size), w.hash)
		if err := w.visit(name, before.Mode(), false, reader, size); err != nil {
			return err
		}
	} else if _, err := io.CopyN(w.hash, content, size); err != nil {
		return fmt.Errorf("read %q: %w", name, err)
	}
	var extra [1]byte
	if n, err := file.Read(extra[:]); n != 0 || err != io.EOF {
		return fmt.Errorf("file %q changed size while inspecting", name)
	}
	after, err := file.Stat()
	if err != nil || !stableInfo(before, after) {
		return fmt.Errorf("file %q changed while inspecting", name)
	}
	if err := entry.finish(); err != nil {
		return fmt.Errorf("file %q changed while inspecting: %w", name, err)
	}
	w.bytes += size
	return nil
}

func (w *treeWalker) addEntry(kind byte, name string, size uint64) error {
	if strings.Contains(name, `\`) {
		return fmt.Errorf("tree entry %q uses a non-portable path separator", name)
	}
	if w.entries == 0 && name != "." {
		return fmt.Errorf("invalid tree root entry")
	}
	w.hash.Write([]byte{kind})
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(name)))
	w.hash.Write(length[:])
	w.hash.Write([]byte(name))
	if kind == 'f' {
		binary.BigEndian.PutUint64(length[:], size)
		w.hash.Write(length[:])
	}
	return nil
}

func stableInfo(a, b fs.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && a.Mode().Type() == b.Mode().Type()
}

type walkEntry struct {
	file   *os.File
	finish func() error
	close  func() error
}

func openEntry(root *os.Root, name string, directory bool) (*walkEntry, error) {
	if name == "." {
		if !directory {
			return nil, fmt.Errorf("root file is invalid")
		}
		before, err := root.Stat(".")
		if err != nil || !before.IsDir() {
			return nil, fmt.Errorf("root is not a real directory")
		}
		file, err := root.Open(".")
		if err != nil {
			return nil, err
		}
		opened, err := file.Stat()
		if err != nil || !os.SameFile(before, opened) {
			file.Close()
			return nil, fmt.Errorf("root changed while opening")
		}
		finish := func() error {
			current, statErr := file.Stat()
			named, namedErr := os.Lstat(root.Name())
			if statErr != nil || namedErr != nil || !os.SameFile(opened, current) || !os.SameFile(opened, named) {
				return fmt.Errorf("root identity changed")
			}
			return nil
		}
		return &walkEntry{file: file, finish: finish, close: file.Close}, nil
	}
	entry, err := securefs.OpenSnapshotEntry(root, name, directory)
	if err != nil {
		return nil, err
	}
	return &walkEntry{file: entry.File(), finish: entry.Finish, close: entry.Close}, nil
}
