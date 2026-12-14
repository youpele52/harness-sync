//go:build windows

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
	"unsafe"

	"golang.org/x/sys/windows"
)

type parentLink struct {
	parent *os.File
	child  *os.File
	name   string
}

// PinnedParent is a Windows no-follow traversal candidate. Native tests are
// required before it can be relied on by any mutation path.
type PinnedParent struct {
	root        *os.Root
	rootInfo    os.FileInfo
	directories []*os.File
	links       []parentLink
	destination string
	leaf        string
}

func OpenParentNoFollow(root *os.Root, relative string) (*PinnedParent, error) {
	if root == nil || !filepath.IsAbs(root.Name()) || !fs.ValidPath(relative) || relative == "." || strings.Contains(relative, `\`) {
		return nil, fmt.Errorf("invalid rooted destination")
	}
	if _, err := filepath.Localize(relative); err != nil {
		return nil, fmt.Errorf("invalid Windows destination: %w", err)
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
	identity, err := windowsFileInfo(anchor)
	if err != nil || !validWindowsIdentity(identity) {
		anchor.Close()
		return nil, fmt.Errorf("root identity unavailable")
	}
	parent := &PinnedParent{root: root, rootInfo: rootInfo, directories: []*os.File{anchor}, destination: filepath.Join(root.Name(), filepath.FromSlash(relative)), leaf: path.Base(relative)}
	for name := range strings.SplitSeq(path.Dir(relative), "/") {
		if name == "." {
			continue
		}
		previous := parent.directories[len(parent.directories)-1]
		child, err := openDirectoryAt(previous, name)
		if err != nil {
			parent.Close()
			return nil, fmt.Errorf("open parent %q without following reparse points: %w", name, err)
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

func openDirectoryAt(parent *os.File, name string) (*os.File, error) {
	unicodeName, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return nil, err
	}
	attributes := windows.OBJECT_ATTRIBUTES{Length: uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})), RootDirectory: windows.Handle(parent.Fd()), ObjectName: unicodeName, Attributes: windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE}
	var handle windows.Handle
	var status windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&handle, windows.FILE_GENERIC_READ, &attributes, &status, nil, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN, windows.FILE_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if err != nil {
		return nil, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		windows.CloseHandle(handle)
		return nil, err
	}
	if !validWindowsIdentity(info) || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		windows.CloseHandle(handle)
		return nil, fmt.Errorf("parent is a reparse point or not a directory")
	}
	file := os.NewFile(uintptr(handle), name)
	if file == nil {
		windows.CloseHandle(handle)
		return nil, fmt.Errorf("invalid parent handle")
	}
	return file, nil
}

func (p *PinnedParent) Revalidate() error {
	if p == nil || len(p.directories) == 0 {
		return fmt.Errorf("parent is closed")
	}
	current, err := os.Lstat(p.root.Name())
	if err != nil || !current.IsDir() || !os.SameFile(p.rootInfo, current) {
		return fmt.Errorf("root path changed")
	}
	for _, link := range p.links {
		reopened, err := openDirectoryAt(link.parent, link.name)
		if err != nil {
			return fmt.Errorf("parent changed: %w", err)
		}
		currentInfo, currentErr := windowsFileInfo(reopened)
		pinnedInfo, pinnedErr := windowsFileInfo(link.child)
		reopened.Close()
		if currentErr != nil || pinnedErr != nil || !sameWindowsObject(currentInfo, pinnedInfo) {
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
