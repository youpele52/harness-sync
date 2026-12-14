package plan

import (
	"path/filepath"
	"testing"
)

func TestPiFilteredViewsAreIsolatedByTargetRoot(t *testing.T) {
	base := t.TempDir()
	state := filepath.Join(base, "state")
	first, second := filepath.Join(base, "pi-one"), filepath.Join(base, "pi-two")
	a, b := PiFilteredViewPath(state, first), PiFilteredViewPath(state, second)
	if a == b || a != PiFilteredViewPath(state, first) {
		t.Fatalf("filtered views not isolated or deterministic: %s %s", a, b)
	}
	if filepath.Dir(filepath.Dir(a)) != filepath.Join(state, "pi-filtered") || filepath.Dir(filepath.Dir(b)) != filepath.Join(state, "pi-filtered") {
		t.Fatalf("view paths escaped state: %s %s", a, b)
	}
}
