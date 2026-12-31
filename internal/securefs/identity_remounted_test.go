package securefs

import (
	"strings"
	"testing"
)

func TestSameObjectIgnoresOnlyTheDeviceNumber(t *testing.T) {
	for system, want := range map[string]string{"darwin": "1", "linux": "12", "windows": ""} {
		saved := system + ":1:2:3:4:5"
		for i, field := range []string{"1", "2", "3", "4", "5"} {
			parts := strings.Split(saved, ":")
			parts[i+1] = "9"
			now := strings.Join(parts, ":")
			if got := SameObject(saved, now); got != strings.Contains(want, field) {
				t.Errorf("%q and %q: got %v", saved, now, got)
			}
		}
	}
	for _, c := range []struct {
		saved, now string
		want       bool
	}{
		{"darwin:1:2:3:4:5", "darwin:1:2:3:4:5", true},
		{"linux:1:2:3:4:5", "linux:1:2:3:4:5", true},
		{"linux:1:2:3:4:5", "linux:8:9:3:4:5", true},
		{"windows:1:2:3:4:5", "windows:1:2:3:4:5", true},
		{"unknown", "unknown", true},
		{"darwin:1:2:3:4:5", "linux:1:2:3:4:5", false},
		{"darwin:1:2:3:4:5", "linux:9:2:3:4:5", false},
		{"linux:1:2:3:4:5", "darwin:9:2:3:4:5", false},
		{"", "", false},
		{"", "darwin:1:2:3:4:5", false},
		{"darwin:1:2:3:4:5", "", false},
		{"darwin:1:2:3:4:5", "darwin:9:2:3:4", false},
		{"darwin:1:2:3:4", "darwin:9:2:3:4:5", false},
		{"darwin:1:2:3", "darwin:9:2:3", false},
		{"darwin:1:2:3:4:5:6", "darwin:9:2:3:4:5:6", false},
		{"linux:1:2:3:4", "linux:8:9:3:4", false},
		{"linux:1:2:3:4:5:6", "linux:8:9:3:4:5:6", false},
		{"unknown:1:2:3:4:5", "unknown:9:2:3:4:5", false},
	} {
		if got := SameObject(c.saved, c.now); got != c.want {
			t.Errorf("%q and %q: got %v", c.saved, c.now, got)
		}
	}
}
