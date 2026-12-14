package plan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSkillLinkIntentsForNonDefaultSource(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, ".agents", "skills")
	target := filepath.Join(root, ".config", "opencode", "skills")
	if err := os.MkdirAll(filepath.Join(source, "example"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(source, "example", "SKILL.md")
	if err := os.WriteFile(file, []byte("independent source"), 0600); err != nil {
		t.Fatal(err)
	}
	intents, err := SkillLinkIntents(source, target, []string{"example"})
	if err != nil || len(intents) != 1 || intents[0].Destination != filepath.Join(target, "example") || intents[0].Value != filepath.Join(source, "example") {
		t.Fatalf("intents %+v: %v", intents, err)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "independent source" {
		t.Fatal("source changed")
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("target was created: %v", err)
	}
}

func TestSkillLinkIntentsRejectUnsafeNamesAndOverlap(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	for _, names := range [][]string{{"../escape"}, {"UPPER"}, {"duplicate", "duplicate"}} {
		if _, err := SkillLinkIntents(source, filepath.Join(root, "target"), names); err == nil {
			t.Fatalf("accepted %v", names)
		}
	}
	if _, err := SkillLinkIntents(source, filepath.Join(source, "nested"), []string{"example"}); err == nil {
		t.Fatal("source overlap accepted")
	}
}
