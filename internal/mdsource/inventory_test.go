package mdsource

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestInventoryKeepsDefinitionBytesWithoutReportingContent(t *testing.T) {
	root := t.TempDir()
	skill := filepath.Join(root, "skills", "example")
	if err := os.MkdirAll(skill, 0700); err != nil {
		t.Fatal(err)
	}
	content := []byte("---\r\nname: example\r\ndescription: Example\r\n---\r\nBody\r\n")
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), content, 0600); err != nil {
		t.Fatal(err)
	}
	inventory, err := Inspect(root, Options{})
	if err != nil || len(inventory.SkillDocuments) != 1 || !bytes.Equal(inventory.SkillDocuments[0].Content, content) {
		t.Fatalf("inventory %+v: %v", inventory, err)
	}
	report, err := json.Marshal(inventory)
	if err != nil || bytes.Contains(report, []byte("Body")) || bytes.Contains(report, []byte("content")) {
		t.Fatalf("unexpected report %s: %v", report, err)
	}
	if inventory.PromotionEligible {
		t.Fatal("partial inventory authorized promotion")
	}
}
