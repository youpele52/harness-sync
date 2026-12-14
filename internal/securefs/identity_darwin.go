//go:build darwin

package securefs

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// stableUnixIdentity is only a filesystem identity precondition, not proof of
// tool ownership. Callers must validate manifest and journal provenance.
func stableUnixIdentity(_ int, _ string, info unix.Stat_t) (string, error) {
	if info.Ino == 0 || (info.Btim.Sec == 0 && info.Btim.Nsec == 0) {
		return "", fmt.Errorf("filesystem birth identity unavailable")
	}
	return fmt.Sprintf("darwin:%d:%d:%d:%d:%d", info.Dev, info.Ino, info.Btim.Sec, info.Btim.Nsec, info.Gen), nil
}
