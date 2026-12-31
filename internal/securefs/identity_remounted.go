package securefs

import "strings"

// SameObject compares an identity saved earlier with one observed now. macOS
// and Linux can give a volume another device number after a restart or remount.
// The inode, creation time and, on macOS, generation must still match.
// Windows records the volume serial number, which does not change.
// A block-level clone of the volume, mounted at the same path, also matches.
// Outputs, skills and the hs binary are still checked by content or link
// target, but source roots are checked by identity only.
func SameObject(saved, now string) bool {
	if saved == now {
		return saved != ""
	}
	a, b := strings.Split(saved, ":"), strings.Split(now, ":")
	device := map[string]int{"darwin": 2, "linux": 3}[a[0]]
	return device > 0 && len(a) == 6 && len(b) == 6 && a[0] == b[0] && strings.Join(a[device:], ":") == strings.Join(b[device:], ":")
}
