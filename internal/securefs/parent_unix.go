//go:build darwin || linux

// Package securefs contains filesystem primitives that fail closed. They are
// not wired to sync until the complete platform and recovery gates are met.
package securefs

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

type parentLink struct {
	parent *os.File
	child  *os.File
	name   string
}

// PinnedParent holds a no-follow directory chain below an already trusted,
// pinned root. Callers must revalidate before and after mutations.
type PinnedParent struct {
	root        *os.Root
	rootInfo    os.FileInfo
	directories []*os.File
	links       []parentLink
	destination string
	leaf        string
}

// OpenParentNoFollow never follows an intermediate symlink and opens only
// existing directories. The caller is responsible for securely selecting the
// root itself, preconditions, locking, journaling and durable publication.
func OpenParentNoFollow(root *os.Root, relative string) (*PinnedParent, error) {
	if root == nil || !filepath.IsAbs(root.Name()) || !fs.ValidPath(relative) || relative == "." || strings.Contains(relative, `\`) {
		return nil, fmt.Errorf("invalid rooted destination")
	}
	rootInfo, err := root.Stat(".")
	if err != nil {
		return nil, err
	}
	anchor, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	opened, err := anchor.Stat()
	if err != nil || !os.SameFile(rootInfo, opened) {
		anchor.Close()
		return nil, fmt.Errorf("root changed while opening")
	}
	parent := &PinnedParent{root: root, rootInfo: rootInfo, directories: []*os.File{anchor}, destination: filepath.Join(root.Name(), filepath.FromSlash(relative)), leaf: path.Base(relative)}
	for name := range strings.SplitSeq(path.Dir(relative), "/") {
		if name == "." {
			continue
		}
		previous := parent.directories[len(parent.directories)-1]
		fd, err := unix.Openat(int(previous.Fd()), name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			parent.Close()
			return nil, fmt.Errorf("open parent %q without following links: %w", name, err)
		}
		child := os.NewFile(uintptr(fd), name)
		if child == nil {
			unix.Close(fd)
			parent.Close()
			return nil, fmt.Errorf("invalid parent descriptor")
		}
		parent.links = append(parent.links, parentLink{parent: previous, child: child, name: name})
		parent.directories = append(parent.directories, child)
	}
	if err := parent.Revalidate(); err != nil {
		parent.Close()
		return nil, err
	}
	return parent, nil
}

// Revalidate checks that every path component still names its pinned directory.
func (p *PinnedParent) Revalidate() error {
	if p == nil || len(p.directories) == 0 {
		return fmt.Errorf("parent is closed")
	}
	current, err := os.Lstat(p.root.Name())
	if err != nil || !current.IsDir() || !os.SameFile(p.rootInfo, current) {
		return fmt.Errorf("root path changed")
	}
	for _, link := range p.links {
		var pathStat, pinnedStat unix.Stat_t
		if err := unix.Fstatat(int(link.parent.Fd()), link.name, &pathStat, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return fmt.Errorf("parent changed: %w", err)
		}
		if err := unix.Fstat(int(link.child.Fd()), &pinnedStat); err != nil {
			return fmt.Errorf("pinned parent unavailable: %w", err)
		}
		if pathStat.Mode&unix.S_IFMT != unix.S_IFDIR || pathStat.Dev != pinnedStat.Dev || pathStat.Ino != pinnedStat.Ino {
			return fmt.Errorf("parent identity changed")
		}
	}
	return nil
}

func (p *PinnedParent) Close() error {
	if p == nil || len(p.directories) == 0 {
		return fmt.Errorf("parent is closed")
	}
	var first error
	for i := len(p.directories) - 1; i >= 0; i-- {
		if err := p.directories[i].Close(); err != nil && first == nil {
			first = err
		}
	}
	p.directories = nil
	return first
}
