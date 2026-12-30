package native

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestrictedNativeInventoriesReportGaps(t *testing.T) {
	for _, tc := range []struct{ harness, filename, content, want, warning string }{
		{"grok", "review.md", "---\ndescription: Review\n---\nBody\n", "review", "Grok native recognition"},
		{"antigravity", "review.md", "---\nname: reviewer\ndescription: Review\n---\nBody\n", "reviewer", "other folders"},
		{"copilot", "review.agent.md", "---\ndescription: Review\n---\nBody\n", "review", "nested"},
		{"devin-local", "review.md", "---\nname: review\ndescription: Review\n---\nBody\n", "review", "Desktop"},
		{"omp", "review.md", "---\nname: review\ndescription: Review\n---\nBody\n", "review", "not verified"},
	} {
		t.Run(tc.harness, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, "agents"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "agents", tc.filename), []byte(tc.content), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := Inspect(tc.harness, root)
			if err != nil || len(got.Agents) != 1 || got.Agents[0] != tc.want || got.PromotionEligible || !strings.Contains(strings.Join(got.Warnings, " "), tc.warning) {
				t.Fatalf("inventory %+v: %v", got, err)
			}
		})
	}
}

func TestGeminiRemoteAgentIsNotImportedAsLocal(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "agents"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "agents", "remote.md"), []byte("---\nname: remote\ndescription: Remote agent\nkind: remote\n---\nBody\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := Inspect("antigravity", root)
	if err != nil || len(got.Agents) != 0 || len(got.Issues) != 1 || !strings.Contains(got.Issues[0].Reason, "nonlocal") {
		t.Fatalf("inventory %+v: %v", got, err)
	}
}

func TestGeminiMissingRequiredNameIsReported(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "agents"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "agents", "review.md"), []byte("---\ndescription: Review\n---\nBody\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := Inspect("antigravity", root)
	if err != nil || len(got.Agents) != 0 || len(got.Issues) != 1 {
		t.Fatalf("inventory %+v: %v", got, err)
	}
}

func TestAntigravityAgentFolders(t *testing.T) {
	root := t.TempDir()
	agent := func(name string) string { return "---\nname: " + name + "\ndescription: Text\n---\nBody\n" }
	for path, text := range map[string]string{
		"alone.md": agent("alone"), "folder/agent.md": agent("folder"), "folder/notes.md": "notes",
		"both.md": agent("both"), "both/agent.md": agent("both"), "empty/notes.md": "notes",
	} {
		path = filepath.Join(root, "agents", filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Inspect("antigravity", root)
	if err != nil || strings.Join(got.Agents, " ") != "alone folder" {
		t.Fatalf("%+v %v", got, err)
	}
	reasons := map[string]string{}
	for _, issue := range got.Issues {
		reasons[issue.Path] = issue.Reason
	}
	if len(reasons) != 3 || !strings.Contains(reasons["agents/both.md"], "keep one") || !strings.Contains(reasons["agents/both"], "keep one") || !strings.Contains(reasons["agents/empty"], "no agent.md") {
		t.Fatal(reasons)
	}
	if err := os.Symlink(filepath.Join(root, "agents", "alone.md"), filepath.Join(root, "agents", "empty", "agent.md")); err != nil {
		t.Skip(err)
	}
	if got, err := Inspect("antigravity", root); err != nil || len(got.Agents) != 2 || len(got.Issues) != 3 {
		t.Fatalf("%+v %v", got, err)
	}
}
