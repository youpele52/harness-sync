//go:build darwin || linux

package plan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOutputScopesRejectOverlappingAliases(t *testing.T) {
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "real"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(base, "alias")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, scopes := range [][]TargetOutputScope{
		{{Root: filepath.Join(base, "real"), Artifact: "skill"}, {Root: filepath.Join(base, "alias"), Artifact: "agent", Suffix: ".md"}},
		{{Root: filepath.Join(base, "real"), Artifact: "skill"}, {Root: filepath.Join(base, "real", "nested"), Artifact: "agent", Suffix: ".md"}},
	} {
		if err := validateOutputScopes([]*os.Root{root}, scopes); err == nil {
			t.Fatalf("accepted scopes %+v", scopes)
		}
	}
}
