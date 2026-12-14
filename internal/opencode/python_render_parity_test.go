package opencode

import (
	"encoding/json"
	"os"
	"testing"
)

func TestRenderingsMatchCapturedPythonSnapshot(t *testing.T) {
	data, err := os.ReadFile("testdata/python-applied-snapshot.json")
	if err != nil {
		t.Fatal(err)
	}
	var snapshot map[string]struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal(data, &snapshot); err != nil {
		t.Fatal(err)
	}
	root := fixture(t, map[string]string{
		"opencode.json":           "{}\n",
		"skills/example/SKILL.md": "---\nname: example\ndescription: Example skill\n---\nFixture body.\n",
		"agents/example-agent.md": "---\ndescription: Example agent\nmode: subagent\n---\nFixture prompt.\n",
	})
	for _, target := range []string{"claude", "codex", "pi"} {
		extension := ".md"
		if target == "codex" {
			extension = ".toml"
		}
		path := "<FIXTURE>/source/.harness-sync/generated/" + target + "/agents/example-agent" + extension
		_, _, agents, err := InspectRendered(root, func(string) bool { return false }, target)
		if err != nil || len(agents) != 1 {
			t.Fatalf("%s: %+v %v", target, agents, err)
		}
		if want := snapshot[path].Content; want == "" || agents[0].Content != want {
			t.Fatalf("%s rendered content differs from reference snapshot\ngot %q\nwant %q", target, agents[0].Content, want)
		}
	}
}
