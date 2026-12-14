//go:build darwin || linux

package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadPreferenceRejectsWritableForeignState(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "preference.json")
	if err := os.WriteFile(file, []byte(`{"version":1,"source":"opencode"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0660); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPreference(dir); err == nil {
		t.Fatal("group-writable preference accepted")
	}
}
