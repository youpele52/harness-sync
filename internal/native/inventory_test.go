package native

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestrictedNativeInventoriesReportGaps(t *testing.T) {
	for _, tc := range []struct{ harness, filename, content, want, warning string }{
		{"cursor", "review.md", "---\ndescription: Review\n---\nBody\n", "review", "Cursor CLI"},
		{"gemini", "review.md", "---\nname: reviewer\ndescription: Review\n---\nBody\n", "reviewer", "enablement"},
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
	got, err := Inspect("gemini", root)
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
	got, err := Inspect("gemini", root)
	if err != nil || len(got.Agents) != 0 || len(got.Issues) != 1 {
		t.Fatalf("inventory %+v: %v", got, err)
	}
}
