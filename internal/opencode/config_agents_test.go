package opencode

import (
	"strings"
	"testing"
)

func TestInspectV2ShapedInlineAgentAsUnverifiedCandidate(t *testing.T) {
	root := fixture(t, map[string]string{"opencode.jsonc": "{\n // V2-shaped candidate only\n \"agents\": {\"review\": {\"description\": \"Review\", \"mode\": \"subagent\", \"system\": \"Review carefully.\", \"model\": \"custom\"},},\n}\n"})
	inventory, _, rendered, err := InspectRendered(root, func(string) bool { return false }, "cursor")
	if err != nil || len(inventory.Agents) != 1 || inventory.Agents[0] != "review" || len(rendered) != 1 || !strings.Contains(rendered[0].Content, "Review carefully.") || !strings.Contains(rendered[0].Content, "opencode.jsonc%23agents.review") {
		t.Fatalf("inventory %+v rendered %+v: %v", inventory, rendered, err)
	}
	warnings := strings.Join(rendered[0].Warnings, " ")
	if !strings.Contains(warnings, "V2-shaped candidate") || !strings.Contains(warnings, `source field "model"`) {
		t.Fatalf("warnings %q", warnings)
	}
}

func TestInspectV1ShapedInlineAgentsAsUnverifiedCandidates(t *testing.T) {
	config := `{"agent":{"review":{"description":"Review","prompt":"Inspect V1.","name":"ignored"}},"mode":{"primary":{"description":"Primary","prompt":"Primary prompt."}}}`
	root := fixture(t, map[string]string{"opencode.json": config})
	inventory, _, rendered, err := InspectRendered(root, func(string) bool { return false }, "cursor")
	if err != nil || len(inventory.Agents) != 2 || len(rendered) != 2 {
		t.Fatalf("inventory %+v rendered %+v: %v", inventory, rendered, err)
	}
	for _, agent := range rendered {
		if !strings.Contains(strings.Join(agent.Warnings, " "), "V1-shaped candidate") {
			t.Fatalf("warnings %+v", agent)
		}
		if agent.Name == "review" && !strings.Contains(strings.Join(agent.Warnings, " "), "name is ignored") {
			t.Fatalf("name warning %+v", agent)
		}
	}
}

func TestDisabledInlineAgentsAreReportedWithoutImport(t *testing.T) {
	for _, config := range []string{
		`{"agent":{"review":{"disable":true,"prompt":"{env:SECRET}"}}}`,
		`{"agents":{"review":{"disabled":true,"system":"{file:private}"}}}`,
	} {
		root := fixture(t, map[string]string{"opencode.json": config})
		inventory, _, rendered, err := InspectRendered(root, func(string) bool { return false }, "cursor")
		if err != nil || len(inventory.Agents) != 0 || len(rendered) != 0 || len(inventory.Skipped) != 1 || !strings.Contains(inventory.Skipped[0].Reason, "disabled") {
			t.Fatalf("inventory %+v rendered %+v: %v", inventory, rendered, err)
		}
	}
}

func TestInlineAgentsReportUnrepresentablePrompts(t *testing.T) {
	for _, config := range []string{
		`{"agents":{"review":{"description":"Review","system":"{file:secret.txt}"}}}`,
		`{"agents":{"review":{"description":"Review","system":"{env:SECRET}"}}}`,
		`{"agents":{"review":{"description":"Review"}}}`,
		`{"agents":{"review":{"system":"Body"}}}`,
	} {
		root := fixture(t, map[string]string{"opencode.json": config})
		inventory, _, rendered, err := InspectRendered(root, func(string) bool { return false }, "cursor")
		if err != nil || len(inventory.Skipped) != 1 || len(inventory.Agents) != 0 || len(rendered) != 0 {
			t.Fatalf("unsupported profile inventory %+v rendered %+v: %v", inventory, rendered, err)
		}
	}
}

func TestInlineAgentsRejectAmbiguity(t *testing.T) {
	for _, config := range []string{
		`{"agent":{"review":{"description":"Review","prompt":"Body","disable":"yes"}}}`,
		`{"agents":{"review":{"description":"Review","system":"Body","disabled":"yes"}}}`,
		`{"agent":{"old":{"description":"Old","prompt":"Body"}},"agents":{"new":{"description":"New","system":"Body"}}}`,
		`{"agents":{"review":{"description":"Review","system":"<!-- harness-sync:managed version=2 target=cursor source=agents%2Freview.md -->"}}}`,
		`{"agents":{"review":{"description":"Review","system":"Body","metadata":{"origin":"<!-- harness-sync:managed version=2 target=cursor source=agents%2Freview.md -->"}}}}`,
		`{"agents":{"review":{"description":"Review","system":"Body","name":"other"}}}`,
		`{"agents":{"review":{"description":"Review","system":"Body","name":["review"]}}}`,
		`{"agents":{"review":{"description":"Review","system":"Body","mode":{}}}}`,
		`{"agents":{"review":{"description":"Review","system":"Body","mode":"unknown"}}}`,
	} {
		root := fixture(t, map[string]string{"opencode.json": config})
		if _, _, err := Inspect(root, func(string) bool { return false }); err == nil {
			t.Fatalf("accepted %s", config)
		}
	}
	root := fixture(t, map[string]string{"opencode.json": `{"agents":{"review":{"description":"Review","system":"Body"}}}`, "agents/review.md": "---\ndescription: Review\n---\nBody\n"})
	if _, _, err := Inspect(root, func(string) bool { return false }); err == nil || !strings.Contains(err.Error(), "duplicates") {
		t.Fatalf("duplicate: %v", err)
	}
}
