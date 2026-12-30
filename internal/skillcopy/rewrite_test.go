package skillcopy

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func skillTree(t *testing.T, definition string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "plan")
	for name, text := range map[string]string{"SKILL.md": definition, "docs/SKILL.md": "---\nname: plan\n---\n", "run.sh": "#!/bin/sh\n", "empty": ""} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(filepath.Join(root, "run.sh"), 0755); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestRenamedCopyChangesOnlyTheTopLevelName(t *testing.T) {
	root := skillTree(t, "---\r\nname: \"plan\" # mine\r\ndescription: x\r\n---\r\nBody\r\n")
	source := Source{Path: root, Name: "plan-custom"}
	want, err := source.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := Digest(root); err != nil || plain == want {
		t.Fatal("rename did not change the digest", err)
	}
	dest := filepath.Join(t.TempDir(), "plan-custom")
	staged, err := source.Stage(dest)
	if err != nil || staged != want {
		t.Fatal(staged, want, err)
	}
	if actual, err := Digest(dest); err != nil || actual != want {
		t.Fatal(actual, want, err)
	}
	planned, hash, err := source.FileHashes()
	if err != nil || hash != want {
		t.Fatal(hash, err)
	}
	written, _, err := FileHashes(dest)
	if err != nil || !maps.Equal(planned, written) {
		t.Fatal(planned, written, err)
	}
	original, _, err := FileHashes(root)
	if err != nil {
		t.Fatal(err)
	}
	var changed []string
	for name, value := range written {
		if original[name] != value {
			changed = append(changed, name)
		}
	}
	if !slices.Equal(changed, []string{"SKILL.md"}) || len(written) != len(original) {
		t.Fatal(changed)
	}
	data, err := os.ReadFile(filepath.Join(dest, "SKILL.md"))
	if err != nil || string(data) != "---\r\nname: \"plan-custom\" # mine\r\ndescription: x\r\n---\r\nBody\r\n" {
		t.Fatalf("%q %v", data, err)
	}
	if info, err := os.Stat(filepath.Join(dest, "run.sh")); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0711 {
		t.Fatal(info.Mode(), err)
	}
}

func TestRenamedCopyRefusesUnsafeSources(t *testing.T) {
	check := func(name, root, want string) {
		t.Helper()
		dest := filepath.Join(t.TempDir(), "copy")
		source := Source{Path: root, Name: "plan-custom"}
		_, digestErr := source.Digest()
		_, stageErr := source.Stage(dest)
		for _, err := range []error{digestErr, stageErr} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
	unusual := skillTree(t, "---\nname: &n plan\ndescription: x\n---\n")
	check("unusual YAML", unusual, filepath.Join(unusual, "SKILL.md"))
	missing := skillTree(t, "")
	if err := os.Remove(filepath.Join(missing, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	check("missing definition", missing, filepath.Join(missing, "SKILL.md"))
	large := skillTree(t, "---\nname: plan\n---\n"+strings.Repeat("x", maxDefinition))
	check("large definition", large, "exceeds")
	if runtime.GOOS != "windows" {
		linked := skillTree(t, "---\nname: plan\n---\n")
		if err := os.Symlink("run.sh", filepath.Join(linked, "other.sh")); err != nil {
			t.Fatal(err)
		}
		check("inner symlink", linked, `"other.sh" is a symlink`)
	}
}
