//go:build darwin || linux

package securefs

import (
	"fmt"
	"io"
	"math"
	"os"

	"golang.org/x/sys/unix"
)

// ReadRegular reads a real file relative to a pinned, no-follow parent. A
// positive limit bounds bytes read; zero means no explicit size limit. This
// observation does not authorize writes or prove durable ownership.
func (p *PinnedParent) ReadRegular(limit int64) ([]byte, error) {
	return p.readRegular(limit, false)
}

// ReadPrivateRegular also requires a current-user-owned, non-group/other-
// writable file. It does not validate ACLs or establish provenance by itself.
func (p *PinnedParent) ReadPrivateRegular(limit int64) ([]byte, error) {
	return p.readRegular(limit, true)
}

func (p *PinnedParent) readRegular(limit int64, private bool) ([]byte, error) {
	if limit < 0 || limit == math.MaxInt64 {
		return nil, fmt.Errorf("invalid read limit")
	}
	if err := p.Revalidate(); err != nil {
		return nil, err
	}
	parent := p.directories[len(p.directories)-1]
	var before unix.Stat_t
	if err := unix.Fstatat(int(parent.Fd()), p.leaf, &before, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if err == unix.ENOENT {
			if checkErr := p.Revalidate(); checkErr != nil {
				return nil, checkErr
			}
		}
		return nil, err
	}
	if before.Mode&unix.S_IFMT != unix.S_IFREG {
		return nil, fmt.Errorf("definition must be a real regular file")
	}
	fd, err := unix.Openat(int(parent.Fd()), p.leaf, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), p.leaf)
	if file == nil {
		unix.Close(fd)
		return nil, fmt.Errorf("invalid file descriptor")
	}
	defer file.Close()
	var opened unix.Stat_t
	if err := unix.Fstat(fd, &opened); err != nil || !sameUnixObject(before, opened) {
		return nil, fmt.Errorf("file changed while opening")
	}
	if private && (opened.Uid != uint32(os.Geteuid()) || opened.Mode&0022 != 0) {
		return nil, fmt.Errorf("state file must be owned by the effective user and not group/other writable")
	}
	var reader io.Reader = file
	if limit > 0 {
		reader = io.LimitReader(file, limit+1)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	if limit > 0 && int64(len(data)) > limit {
		return nil, fmt.Errorf("definition exceeds inspection limit")
	}
	var after unix.Stat_t
	if err := unix.Fstat(fd, &after); err != nil || !sameUnixObject(opened, after) {
		return nil, fmt.Errorf("file changed while reading")
	}
	if err := unix.Fstatat(int(parent.Fd()), p.leaf, &after, unix.AT_SYMLINK_NOFOLLOW); err != nil || !sameUnixObject(opened, after) {
		return nil, fmt.Errorf("definition changed while inspecting")
	}
	if err := p.Revalidate(); err != nil {
		return nil, err
	}
	return data, nil
}
