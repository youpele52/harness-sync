package opencode

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAbsentCanonicalDirectoriesRemainAbsent(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "opencode.json"), []byte(`{"agents":{"review":{"description":"Review","system":"Inspect."}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	inventory, portability, err := Inspect(root, func(string) bool { return false })
	if err != nil || len(inventory.Skills) != 0 || len(inventory.Agents) != 1 || inventory.Agents[0] != "review" || len(portability.Shared) != 0 {
		t.Fatalf("inventory %+v portability %+v: %v", inventory, portability, err)
	}
	for _, name := range []string{"skills", "agents"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("directory %s was created: %v", name, err)
		}
	}
}
