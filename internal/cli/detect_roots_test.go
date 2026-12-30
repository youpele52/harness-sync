package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCandidateRootsKeepCodexSkillsSeparate(t *testing.T) {
	home := t.TempDir()
	custom := filepath.Join(home, "custom-codex")
	skills, agents, note := candidateRoots("codex", custom, home)
	if skills != filepath.Join(home, ".agents", "skills") || agents != filepath.Join(custom, "agents") || !strings.Contains(note, "not been verified") {
		t.Fatalf("%s %s %s", skills, agents, note)
	}
}

func TestCandidateRootsReportConditionalAgents(t *testing.T) {
	home := t.TempDir()
	for _, tc := range []struct{ harness, expected string }{
		{"pi", "verified compatible extension"}, {"grok", "other harnesses' folders"}, {"devin-local", "legacy Windsurf is excluded"}, {"antigravity", "can take priority"}, {"muse", "agents are not synced yet"}, {"omp", "omp settings"},
	} {
		skills, agents, note := candidateRoots(tc.harness, filepath.Join(home, tc.harness), home)
		if skills == "" || agents == "" || !strings.Contains(note, tc.expected) {
			t.Fatalf("%s: %q %q %q", tc.harness, skills, agents, note)
		}
	}
}
