//go:build linux

package securefs

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// stableUnixIdentity is a filesystem identity precondition, not ownership
// provenance. Filesystems without birth-time evidence fail closed.
func stableUnixIdentity(parent int, name string, info unix.Stat_t) (string, error) {
	return stableLinuxIdentity(parent, name, unix.AT_SYMLINK_NOFOLLOW, info)
}

func stableLinuxIdentity(parent int, name string, flags int, info unix.Stat_t) (string, error) {
	var extended unix.Statx_t
	if err := unix.Statx(parent, name, flags, unix.STATX_INO|unix.STATX_BTIME|unix.STATX_TYPE, &extended); err != nil {
		return "", fmt.Errorf("extended identity unavailable: %w", err)
	}
	if extended.Mask&unix.STATX_BTIME == 0 || extended.Mask&unix.STATX_INO == 0 || extended.Mask&unix.STATX_TYPE == 0 || extended.Ino == 0 || (extended.Btime.Sec == 0 && extended.Btime.Nsec == 0) {
		return "", fmt.Errorf("filesystem birth identity unavailable")
	}
	if extended.Ino != info.Ino || extended.Dev_major != unix.Major(info.Dev) || extended.Dev_minor != unix.Minor(info.Dev) || uint32(extended.Mode)&unix.S_IFMT != info.Mode&unix.S_IFMT {
		return "", fmt.Errorf("extended identity changed while inspecting")
	}
	return fmt.Sprintf("linux:%d:%d:%d:%d:%d", extended.Dev_major, extended.Dev_minor, extended.Ino, extended.Btime.Sec, extended.Btime.Nsec), nil
}
