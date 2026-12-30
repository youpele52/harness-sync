package securefs

import "testing"

func TestSameAfterRenameAllowsOnlyAWindowsCreationTime(t *testing.T) {
	const id = "windows:1:2:3:4:5"
	for _, c := range []struct {
		before, after string
		want          bool
	}{
		{id, id, true},
		{id, "windows:1:2:3:9:9", true},
		{id, "windows:8:2:3:4:5", false},
		{id, "windows:1:8:3:4:5", false},
		{id, "windows:1:2:8:4:5", false},
		{id, "windows:1:2:3:4", false},
		{id, "", false},
		{"", "", false},
		{"darwin:1:2:3:4:5", "darwin:1:2:3:4:5", true},
		{"darwin:1:2:3:4:5", "darwin:1:2:3:4:9", false},
		{"linux:1:2:3:4:5", "linux:1:2:3:9:5", false},
	} {
		if got := SameAfterRename(c.before, c.after); got != c.want {
			t.Errorf("%q and %q: got %v", c.before, c.after, got)
		}
	}
}
