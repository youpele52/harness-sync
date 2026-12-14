package pathcheck

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRejectLegacyDevinRootsAndAliases(t *testing.T) {
	base := t.TempDir()
	legacy := filepath.Join(base, ".codeium", "windsurf")
	if err := os.MkdirAll(legacy, 0700); err != nil {
		t.Fatal(err)
	}
	if err := RejectLegacyDevinRoot(legacy); err == nil {
		t.Fatal("legacy path accepted")
	}
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(legacy, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := RejectLegacyDevinRoot(filepath.Join(alias, "uncreated")); err == nil {
		t.Fatal("legacy parent alias accepted")
	}
	if err := RejectLegacyDevinRoot(filepath.Join(base, "devin")); err != nil {
		t.Fatalf("nonlegacy candidate rejected: %v", err)
	}
}
