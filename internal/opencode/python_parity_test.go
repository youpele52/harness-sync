package opencode

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// These synthetic reference outputs were captured from Python baseline commit
// 182c44abd2e6d4bbe213dc58095d9f88bc0775b9 in isolated temporary roots. Only
// the source-inventory portion is compared: the reviewed Go plan intentionally
// differs from the legacy destination and ownership layout.
func TestInitialInventoryAgainstPythonBaseline(t *testing.T) {
	data, err := os.ReadFile("testdata/python-initial-dry-run.json")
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
		"opencode.json":           "{}\n",
		"skills/example/SKILL.md": "---\nname: example\ndescription: Example skill\n---\nFixture body.\n",
		"agents/example-agent.md": "---\ndescription: Example agent\nmode: subagent\n---\nFixture prompt.\n",
	})
	inventory, portability, err := Inspect(root, func(string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(inventory, baseline.Canonical) || !reflect.DeepEqual(portability, baseline.Portability) {
		t.Fatalf("inventory %+v portability %+v; baseline %+v", inventory, portability, baseline)
	}
}
