package securefs

import "strings"

// SameAfterRename reports whether two recorded identities belong to one object
// that may have been renamed in between. NTFS tunneling can give a renamed
// object the creation time that its new name had before. Its volume and file
// index stay the same. Other systems keep the whole identity.
func SameAfterRename(before, after string) bool {
	if before == after {
		return before != ""
	}
	a, b := strings.Split(before, ":"), strings.Split(after, ":")
	return len(a) == 6 && len(b) == 6 && a[0] == "windows" && strings.Join(a[:4], ":") == strings.Join(b[:4], ":")
}
