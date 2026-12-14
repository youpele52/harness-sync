package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestIllustrativeRenderIsReadOnly(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"skills", "agents"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"opencode.json": "{}", "agents/example.md": "---\ndescription: Example\nmodel: example\n---\nPrompt\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, root)
	var out, stderr bytes.Buffer
	if code := Run([]string{"--dry-run", "--state-dir", filepath.Join(root, "missing-state"), "--source-root", root, "--render-target", "codex", "--report"}, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var result preview
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Scope != "source-inventory-and-render" || result.RenderTarget != "codex" || len(result.RenderedAgents) != 1 || !strings.Contains(result.RenderedAgents[0].Content, "developer_instructions") {
		t.Fatalf("report: %+v", result)
	}
	if !strings.Contains(strings.Join(result.RenderedAgents[0].Warnings, " "), "model") {
		t.Fatalf("missing incompatibility warning: %+v", result.RenderedAgents[0])
	}
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Fatal("source changed")
	}
}
