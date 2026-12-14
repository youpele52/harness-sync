//go:build darwin || linux

package securefs

import (
	"crypto/sha256"
	"fmt"
	"io"
	"math"
	"os"

	"golang.org/x/sys/unix"
)

// Observe reads the final component without following it. The caller must bind
// this observation to a reviewed plan and revalidate under the mutation lock.
func (p *PinnedParent) Observe() (Observation, error) {
	return p.observeBounded(nil, 0)
}

// ObserveBounded limits bytes hashed for a regular file; links and directories
// remain no-follow observations. A non-positive limit is rejected.
func (p *PinnedParent) ObserveBounded(limit int64) (Observation, error) {
	if limit <= 0 || limit == math.MaxInt64 {
		return Observation{}, fmt.Errorf("invalid observation limit")
	}
	return p.observeBounded(nil, limit)
}

func (p *PinnedParent) observe(afterOpen func()) (Observation, error) {
	return p.observeBounded(afterOpen, 0)
}

func (p *PinnedParent) observeBounded(afterOpen func(), limit int64) (Observation, error) {
	if err := p.Revalidate(); err != nil {
		return Observation{}, err
	}
	parent := p.directories[len(p.directories)-1]
	var before unix.Stat_t
	if err := unix.Fstatat(int(parent.Fd()), p.leaf, &before, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if err == unix.ENOENT {
			if err := p.Revalidate(); err != nil {
				return Observation{}, err
			}
			return Observation{Kind: "absent"}, nil
		}
		return Observation{}, err
	}
	identity, err := stableUnixIdentity(int(parent.Fd()), p.leaf, before)
	if err != nil {
		return Observation{}, err
	}
	result := Observation{Kind: "other", Device: uint64(before.Dev), Inode: uint64(before.Ino), HardLinkCount: uint64(before.Nlink), Identity: identity}
	switch before.Mode & unix.S_IFMT {
	case unix.S_IFDIR:
		result.Kind = "directory"
	case unix.S_IFLNK:
		result.Kind = "link"
		target, err := readLinkAt(int(parent.Fd()), p.leaf)
		if err != nil {
			return Observation{}, err
		}
		result.LinkTarget = target
	case unix.S_IFREG:
		result.Kind = "file"
		fd, err := unix.Openat(int(parent.Fd()), p.leaf, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
		if err != nil {
			return Observation{}, err
		}
		file := os.NewFile(uintptr(fd), p.leaf)
		if file == nil {
			unix.Close(fd)
			return Observation{}, fmt.Errorf("invalid file descriptor")
		}
		defer file.Close()
		var opened unix.Stat_t
		if err := unix.Fstat(fd, &opened); err != nil || !sameUnixObject(before, opened) {
			return Observation{}, fmt.Errorf("file changed while opening")
		}
		beforeInfo, err := file.Stat()
		if err != nil {
			return Observation{}, err
		}
		if afterOpen != nil {
			afterOpen()
		}
		hash := sha256.New()
		var reader io.Reader = file
		if limit > 0 {
			reader = io.LimitReader(file, limit+1)
		}
		count, err := io.Copy(hash, reader)
		if err != nil {
			return Observation{}, err
		}
		if limit > 0 && count > limit {
			return Observation{}, fmt.Errorf("observed file exceeds inspection limit")
		}
		afterInfo, err := file.Stat()
		if err != nil || beforeInfo.Size() != afterInfo.Size() || beforeInfo.Mode() != afterInfo.Mode() || !beforeInfo.ModTime().Equal(afterInfo.ModTime()) {
			return Observation{}, fmt.Errorf("file changed while reading")
		}
		result.ContentSHA256 = fmt.Sprintf("%x", hash.Sum(nil))
	}
	var after unix.Stat_t
	if err := unix.Fstatat(int(parent.Fd()), p.leaf, &after, unix.AT_SYMLINK_NOFOLLOW); err != nil || !sameUnixObject(before, after) {
		return Observation{}, fmt.Errorf("destination changed while inspecting")
	}
	afterIdentity, err := stableUnixIdentity(int(parent.Fd()), p.leaf, after)
	if err != nil || afterIdentity != identity {
		return Observation{}, fmt.Errorf("destination identity changed while inspecting")
	}
	if err := p.Revalidate(); err != nil {
		return Observation{}, err
	}
	return result, nil
}

func sameUnixObject(a, b unix.Stat_t) bool {
	return a.Dev == b.Dev && a.Ino == b.Ino && a.Mode == b.Mode && a.Nlink == b.Nlink && a.Size == b.Size && a.Mtim == b.Mtim && a.Ctim == b.Ctim
}

func readLinkAt(parent int, name string) (string, error) {
	for size := 256; size <= 65536; size *= 2 {
		buffer := make([]byte, size)
		n, err := unix.Readlinkat(parent, name, buffer)
		if err != nil {
			return "", err
		}
		if n < len(buffer) {
			return string(buffer[:n]), nil
		}
	}
	return "", fmt.Errorf("link target exceeds inspection limit")
}
