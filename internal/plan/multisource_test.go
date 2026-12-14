package plan

import (
	"path/filepath"
	"testing"
)

func TestMultipleReadRootsCannotOverlapDestination(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, ".codex")
	shared := filepath.Join(root, ".agents", "skills")
	if err := CheckOverlaps([]string{config, shared, shared}, []string{filepath.Join(root, ".claude", "skills")}); err != nil {
		t.Fatalf("shared sources rejected: %v", err)
	}
	if err := CheckOverlaps([]string{config, shared}, []string{filepath.Join(shared, "example")}); err == nil {
		t.Fatal("destination inside secondary source accepted")
	}
	if err := CheckOverlaps(nil, []string{shared}); err == nil {
		t.Fatal("missing source accepted")
	}
}
