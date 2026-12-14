package opencode

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestPortabilityAgainstPythonBaseline(t *testing.T) {
	data, err := os.ReadFile("testdata/python-portability.json")
	if err != nil {
		t.Fatal(err)
	}
	var baseline struct {
		Canonical   Inventory   `json:"canonical"`
		Portability Portability `json:"portability"`
	}
	if err := json.Unmarshal(data, &baseline); err != nil {
		t.Fatal(err)
	}
	root := fixture(t, map[string]string{
		"opencode.json":                "{}\n",
		"agents/example-agent.md":      "---\ndescription: Example agent\nmode: subagent\n---\nFixture prompt.\n",
		"skills/example/SKILL.md":      "---\nname: example\ndescription: Example skill\n---\nFixture body.\n",
		"skills/browser/SKILL.md":      "---\ndescription: Browser only\n---\nUse browser_click.\n",
		"skills/prerequisite/SKILL.md": "---\ndescription: Needs missing binary\nmetadata:\n  requires:\n    bins: [\"harness-sync-fixture-missing-binary\"]\n---\nBody.\n",
	})
	inventory, portability, err := Inspect(root, func(string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(inventory, baseline.Canonical) || !reflect.DeepEqual(portability, baseline.Portability) {
		t.Fatalf("inventory %+v portability %+v; baseline %+v", inventory, portability, baseline)
	}
}
