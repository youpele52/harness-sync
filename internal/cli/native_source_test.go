package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRestrictedNativeSourceOverridesDoNotWrite(t *testing.T) {
	for _, harness := range []string{"grok", "antigravity", "copilot", "devin-local", "omp"} {
		t.Run(harness, func(t *testing.T) {
			root := t.TempDir()
			source := filepath.Join(root, "source")
			if err := os.MkdirAll(filepath.Join(source, "agents"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(source, "agents", "review.md"), []byte("---\nname: review\ndescription: Review\n---\nBody\n"), 0600); err != nil {
				t.Fatal(err)
			}
			before := snapshot(t, root)
			var out, stderr bytes.Buffer
			args := []string{"--dry-run", "--source", harness, "--source-root", source, "--state-dir", filepath.Join(root, "state"), "--report"}
			if code := Run(args, &out, &stderr); code != 0 {
				t.Fatalf("exit %d: %s %s", code, &out, &stderr)
			}
			var result preview
			if err := json.Unmarshal(out.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Source != harness || result.NativeSource == nil || result.NativeSource.PromotionEligible || len(result.NativeSource.Agents) != 1 || len(result.NativeSource.Warnings) < 2 {
				t.Fatalf("report: %+v", result)
			}
			out.Reset()
			stderr.Reset()
			if code := Run(append(args, "--render-target", "opencode"), &out, &stderr); code != 0 {
				t.Fatalf("render exit %d: %s %s", code, &out, &stderr)
			}
			var rendered preview
			if err := json.Unmarshal(out.Bytes(), &rendered); err != nil || len(rendered.RenderedAgents) != 1 || rendered.RenderTarget != "opencode" {
				t.Fatalf("rendered %+v: %v", rendered, err)
			}
			out.Reset()
			stderr.Reset()
			if code := Run(append(args, "--render-target", "codex"), &out, &stderr); code != 0 {
				t.Fatalf("Codex render exit %d: %s %s", code, &out, &stderr)
			}
			rendered = preview{}
			if err := json.Unmarshal(out.Bytes(), &rendered); err != nil || len(rendered.RenderedAgents) != 1 || rendered.RenderTarget != "codex" {
				t.Fatalf("Codex illustration %+v: %v", rendered, err)
			}
			if after := snapshot(t, root); !reflect.DeepEqual(before, after) {
				t.Fatalf("fixture changed: %v", after)
			}
		})
	}
}
