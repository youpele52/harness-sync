package native

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/mdsource"
)

func profileRoot(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestDroidPersonalProfiles(t *testing.T) {
	root := profileRoot(t, map[string]string{
		"agents/ignored.md":                     "---\nname: ignored\n---\nWrong collection",
		"droids/worker.md":                      "---\nname: worker\n---\nUser-defined",
		"droids/check.md":                       "---\nname: check\ntools: []\nmcpServers: []\ndescription: " + strings.Repeat("界", 501) + "\n---\nCheck it",
		"droids/scrutiny-feature-reviewer.md":   "---\nname: scrutiny-feature-reviewer\n---\nModified",
		"droids/user-testing-flow-validator.md": "---\nname: user-testing-flow-validator\n---\nUnknown",
		"droids/wrong.md":                       "---\nname: other\n---\nNo",
		"droids/under_score.md":                 "---\nname: under_score\n---\nNo",
		"droids/blank.md":                       "---\nname: blank\n---\n  \n",
		"droids/tools.md":                       "---\nname: tools\ntools: all\n---\nNo",
	})
	got, err := InspectFiltered("droid", root, func(_, rel string, _ fs.DirEntry, _ []byte) bool {
		if strings.Contains(rel, "scrutiny-feature-reviewer") || strings.Contains(rel, "user-testing-flow-validator") {
			t.Fatal("Mission helper passed to ownership filter")
		}
		return false
	})
	if err != nil || !slices.Equal(got.Agents, []string{"check", "worker"}) || len(got.Issues) != 6 {
		t.Fatalf("agents %v issues %v: %v", got.Agents, got.Issues, err)
	}
	if got.AgentDocuments[1].Metadata["description"] != "worker" || !strings.Contains(strings.Join(got.Warnings, " "), "check.md") {
		t.Fatal("missing fallback or long-description warning")
	}
	for _, key := range []string{"tools", "mcpServers"} {
		if list, ok := got.AgentDocuments[0].Metadata[key].([]any); !ok || len(list) != 0 {
			t.Fatalf("lost explicit empty %s", key)
		}
	}
}

func TestKiroSourceCollisions(t *testing.T) {
	root := profileRoot(t, map[string]string{
		"agents/keep.json":   `{"name":"keep","prompt":"One\nTwo \ud835\udc00","tools":[],"includePowers":false}`,
		"agents/other.md":    "---\nname: other\n---\nBody",
		"agents/both.md":     "---\nname: both\n---\nBody",
		"agents/both.json":   `{"name":"both","prompt":"Body"}`,
		"agents/first.md":    "---\nname: first\n---\nBody",
		"agents/second.json": `{"name":"first","prompt":"Conflict"}`,
		"agents/broken.md":   "---\nname: broken\n---\nBody",
		"agents/broken.json": `{`,
	})
	got, err := Inspect("kiro", root)
	if err != nil || !slices.Equal(got.Agents, []string{"keep", "other"}) || len(got.Issues) != 6 {
		t.Fatalf("agents %v issues %v: %v", got.Agents, got.Issues, err)
	}
	for _, issue := range got.Issues {
		if len(issue.Names) == 0 || issue.Path == "agents/second.json" && !slices.Contains(issue.Names, "first") {
			t.Fatalf("unreserved collision: %+v", issue)
		}
	}
	doc := got.AgentDocuments[0]
	if doc.Body != "One\nTwo \U0001d400" || doc.Path != "agents/keep.json" || doc.Metadata["includePowers"] != false || doc.Metadata["tools"] == nil || doc.Metadata["prompt"] != nil {
		t.Fatal("JSON body and native metadata were not separated correctly")
	}
}

func TestKiroUnsafeProfilesAreLocalIssues(t *testing.T) {
	const marker = "<!-- harness-sync:managed version=2 target=kiro source=agents/user.md -->"
	files := map[string]string{
		"agents/bad.json":       `{"name":"bad","prompt":"\ud800"}`,
		"agents/utf.json":       "{\"name\":\"utf\",\"prompt\":\"\xff\"}",
		"agents/duplicate.json": `{"name":"duplicate","prompt":"Body","permissions":{"rules":[],"\u0072ules":[]}}`,
		"agents/trailing.json":  `{"name":"trailing","prompt":"Body"} {}`,
		"agents/linked.json":    `{"name":"linked","prompt":"  FILE://private-token"}`,
		"agents/legacy.json":    `{"name":"legacy","prompt":"Body","allowedTools":[],"tools":[]}`,
		"agents/two.md":         "---\nname: two\nprompt: private-token\n---\nBody",
		"agents/alias.json":     `{"name":"alias","Name":"another","prompt":"Body"}`,
		"agents/bool.json":      `{"name":"bool","includeMcpJson":"false","prompt":"Body"}`,
		"agents/empty.json":     `{"name":"empty","prompt":"\n  "}`,
		"agents/null.json":      `{"name":"null","prompt":"Body","tools":null}`,
		"agents/context.md":     "---\nname: context\nresources: ['file://private-token']\n---\nBody",
		"agents/mcp.json":       `{"name":"mcp","prompt":"Body","mcpServers":{"server":{"command":"private-token"}}}`,
		"agents/marker.json":    `{"name":"marker","prompt":"Body\n\u003c!-- harness-sync:managed version=2 target=kiro source=agents/user.md -->"}`,
		"agents/managed.md":     "---\nname: managed\n---\n" + marker + "\nBody",
	}
	got, err := Inspect("kiro", profileRoot(t, files))
	if err != nil || len(got.Agents) != 0 || len(got.Issues) != len(files) {
		t.Fatalf("accepted %v; issues %v: %v", got.Agents, got.Issues, err)
	}
	encoded, err := json.Marshal(got)
	if err != nil || strings.Contains(string(encoded), "private-token") {
		t.Fatal("unsafe profile diagnostics")
	}
	if name, err := mdsource.KiroAgentName("managed.md", []byte(files["agents/managed.md"])); err != nil || name != "managed" {
		t.Fatalf("target identity %q: %v", name, err)
	}
	if _, err := mdsource.KiroAgentName("different.json", []byte(files["agents/marker.json"])); err == nil {
		t.Fatal("accepted ambiguous target identity")
	}
}

func TestOfflineSkillIdentity(t *testing.T) {
	root := profileRoot(t, map[string]string{
		"skills/valid/SKILL.md":   "---\nname: valid\ndescription: Valid\n---\nBody",
		"skills/missing/SKILL.md": "---\ndescription: Missing name\n---\nBody",
		"skills/a-b/SKILL.md":     "---\nname: a-b\ndescription: Portable\n---\nBody",
		"skills/a_b/SKILL.md":     "---\nname: a_b\ndescription: Unsafe\n---\nBody",
		"skills/long/SKILL.md":    "---\nname: long\ndescription: " + strings.Repeat("x", 1025) + "\n---\nBody",
	})
	for harness, want := range map[string]string{"kiro": "valid", "droid": "long valid"} {
		got, err := Inspect(harness, root)
		if err != nil || strings.Join(got.Skills, " ") != want || len(got.SkillDocuments) != len(got.Skills) {
			t.Fatalf("%s skills %v issues %v: %v", harness, got.Skills, got.Issues, err)
		}
	}
}

func TestKiroLinkedTwinBlocksProfile(t *testing.T) {
	root := profileRoot(t, map[string]string{
		"agents/user.md": "---\nname: user\n---\nBody",
		"outside":        `{"name":"user","prompt":"secret"}`,
	})
	if err := os.Symlink(filepath.Join(root, "outside"), filepath.Join(root, "agents", "user.json")); err != nil {
		t.Skip(err)
	}
	got, err := Inspect("kiro", root)
	if err != nil || len(got.Agents) != 0 || len(got.Issues) != 2 {
		t.Fatalf("agents %v issues %v: %v", got.Agents, got.Issues, err)
	}
}
