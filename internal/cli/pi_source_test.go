package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPiSourceInventorySkipsUnverifiedAgents(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "pi")
	for _, dir := range []string{filepath.Join(source, "skills", "example"), filepath.Join(source, "agents")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		filepath.Join(source, "skills", "example", "SKILL.md"): "---\nname: example\ndescription: Example\n---\nBody\n",
		filepath.Join(source, "agents", "review.md"):           "---\nname: review\ndescription: Review\n---\nBody\n",
		filepath.Join(source, "settings.json"):                 `{"packages":["npm:pi-subagents@0.65.0"]}`,
	} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, root)
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source", "pi", "--state-dir", filepath.Join(root, "state"), "--source-root", source, "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var result preview
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Source != "pi" || result.PiSource == nil || result.PiSource.PromotionEligible || len(result.PiSource.Skills) != 1 || len(result.PiSource.Agents) != 0 || len(result.PiSource.Issues) != 1 || result.PiSource.Extension.Status != "unverified" {
		t.Fatalf("report: %+v", result)
	}
	if after := snapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("fixture changed: %v", after)
	}
}
