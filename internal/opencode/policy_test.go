package opencode

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/mdsource"
)

func jsonLayer(t *testing.T, text string) permissionLayer {
	t.Helper()
	layer := permissionLayer{data: []byte(text)}
	if err := json.Unmarshal(layer.data, &layer.fields); err != nil {
		t.Fatal(err)
	}
	return layer
}

func TestWebFetchLimitsReachEveryTarget(t *testing.T) {
	target := &mdsource.PolicyTarget{Name: "Test"}
	const files = "read grep glob bash edit write"
	for _, text := range []string{
		`{"permission":{"webfetch":"deny"}}`,
		`{"permission":{"webfetch":"ask"}}`,
		`{"permission":{"webfetch":{"https://example.com/*":"allow"}}}`,
		`{"permission":{"webfetch":{"*":"allow","https://example.com/*":"deny"}}}`,
		`{"permissions":[{"action":"webfetch","resource":"*","effect":"deny"}]}`,
		`{"permissions":[{"action":"webfetch","resource":"*","effect":"ask"}]}`,
		`{"permissions":[{"action":"webfetch","resource":"https://example.com/*","effect":"allow"}]}`,
		`{"tools":{"webfetch":false}}`,
	} {
		for _, level := range []string{"agent", "config"} {
			t.Run(fmt.Sprint(level, " ", text), func(t *testing.T) {
				own, base := jsonLayer(t, text), jsonLayer(t, "{}")
				if level == "config" {
					own, base = base, own
				}
				p := agentPolicy(target, base, own, nil)
				if !p.FetchDenied || !p.Restricted || strings.Join(p.Tools, " ") != files || p.NoMCP {
					t.Fatalf("%+v", p)
				}
				warnings := strings.Join(p.Warnings, "\n")
				if !strings.Contains(warnings, "the source limits web fetching") || strings.Contains(warnings, "omp") {
					t.Fatal(warnings)
				}
				omp := agentPolicy(mdsource.PolicyTargetFor("omp"), base, own, nil)
				if !omp.FetchDenied || !omp.Restricted || strings.Join(omp.Tools, " ") != files || strings.Contains(strings.Join(omp.Warnings, "\n"), "limits web fetching") {
					t.Fatalf("omp: %+v", omp)
				}
			})
		}
	}
	// An agent's own grant wins over the config's denial.
	p := agentPolicy(target, jsonLayer(t, `{"permission":{"webfetch":"deny"}}`), jsonLayer(t, `{"permission":{"webfetch":"allow"}}`), nil)
	if p.FetchDenied {
		t.Fatalf("%+v", p)
	}
}

func TestReadStandsInForOtherToolsOnlyInOmp(t *testing.T) {
	for tool, name := range map[string]string{"webfetch": "webfetch", "list": "list"} {
		own := jsonLayer(t, `{"permission":{"`+tool+`":"allow"}}`)
		p := agentPolicy(&mdsource.PolicyTarget{Name: "Test"}, permissionLayer{}, own, nil)
		if !slices.Contains(p.Warnings, mdsource.AccessReduced+"Test cannot match `"+name+"`, so it was left out") {
			t.Errorf("%s: %+v", tool, p)
		}
		if p = agentPolicy(mdsource.PolicyTargetFor("omp"), permissionLayer{}, own, nil); len(p.Warnings) != 0 {
			t.Errorf("omp %s: %+v", tool, p)
		}
	}
}
