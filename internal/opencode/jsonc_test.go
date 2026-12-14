package opencode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectAcceptsUnambiguousJSONCComments(t *testing.T) {
	root := fixture(t, map[string]string{"opencode.jsonc": "{\n // source note\n \"endpoint\": \"https://example.invalid/a/*literal*/\",\n \"list\": [\"comma,] literal\",],\n /* block\n comment */ \"agent\": {}, // trailing\n}\n"})
	inventory, _, err := Inspect(root, func(string) bool { return false })
	if err != nil || len(inventory.Agents) != 0 {
		t.Fatalf("inventory %+v: %v", inventory, err)
	}
}

func TestInspectRejectsAmbiguousOrUnsupportedJSONC(t *testing.T) {
	for _, input := range []string{
		"{ /* unterminated",
		"{\"agent\": {}, // duplicate\n \"agent\": {}}",
		"{,}",
		"{\"agent\": {},,}",
		"{\"agent\": [,]}",
		"{\"agent\": {\"old\": {\"description\": \"Old\", \"prompt\": \"body\"}}, \"agents\": {\"new\": {\"description\": \"New\", \"system\": \"body\"}}}",
	} {
		root := fixture(t, map[string]string{"opencode.jsonc": input})
		if _, _, err := Inspect(root, func(string) bool { return false }); err == nil {
			t.Fatalf("accepted JSONC %q", input)
		}
	}
	root := fixture(t, map[string]string{"opencode.json": `{}`, "opencode.jsonc": `{}`})
	if _, _, err := Inspect(root, func(string) bool { return false }); err == nil || !strings.Contains(err.Error(), "precedence is unverified") {
		t.Fatalf("ambiguous config: %v", err)
	}
}

func TestInspectRejectsSymlinkedJSONCConfig(t *testing.T) {
	root := fixture(t, nil)
	other := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(other, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(root, "opencode.jsonc")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, _, err := Inspect(root, func(string) bool { return false }); err == nil {
		t.Fatal("symlinked config accepted")
	}
}
