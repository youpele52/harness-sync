package syncer

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/model"
)

// Grok reads other harnesses' agents, so skipping one is not full protection.
func TestSkippedAgentThatGrokCanStillLoad(t *testing.T) {
	o := optionsFixture(t)
	home := filepath.Join(t.TempDir(), "home")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	o.DryRun = true
	o.Input.Agents = []string{"lead", "review"}
	o.Input.Targets[0].Name, o.Input.Targets[0].Root = "grok", filepath.Join(home, "custom")
	o.Input.Rendered[0] = model.RenderedTarget{Target: "grok", Agents: []model.RenderedAgent{{Name: "lead", Content: "x"}}, Skipped: []string{"review"}}
	var want []string
	for _, dir := range []string{".claude", ".cursor", ".grok", ".agents"} {
		for _, name := range []string{"lead.md", "review.md"} {
			path := filepath.Join(home, dir, "agents", name)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
				t.Fatal(err)
			}
			// Grok lists no agents from the Cursor folder.
			if name == "review.md" && dir != ".agents" && dir != ".cursor" {
				want = append(want, "Grok can still load review from "+path+".")
			}
		}
	}
	loads := func() (found []string) {
		r := Run(o)
		if r.Exit != 0 {
			t.Fatalf("%+v", r)
		}
		for _, warning := range r.Warnings {
			if len(warning) > 8 && warning[:8] == "Grok can" {
				found = append(found, warning)
			}
		}
		return found
	}
	if got := loads(); !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	// Its own folder needs no warning.
	o.Input.Targets[0].Root = filepath.Join(home, ".grok")
	if got := loads(); !slices.Equal(got, want[:1]) {
		t.Fatalf("%q", got)
	}
}

func TestSkippedAgentThatAntigravityCanStillLoad(t *testing.T) {
	o := optionsFixture(t)
	home := filepath.Join(t.TempDir(), "home")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	o.DryRun = true
	o.Input.Agents = []string{"lead", "review"}
	o.Input.Targets[0].Name, o.Input.Targets[0].Root = "antigravity", filepath.Join(home, ".gemini", "config")
	o.Input.Rendered[0] = model.RenderedTarget{Target: "antigravity", Agents: []model.RenderedAgent{{Name: "lead", Content: "x"}}, Skipped: []string{"review"}}
	for _, dir := range []string{".gemini", ".agents"} {
		path := filepath.Join(home, dir, "agents", "review.md")
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := Run(o)
	loads := slices.DeleteFunc(slices.Clone(r.Warnings), func(text string) bool { return !strings.Contains(text, "can still load") })
	nested := filepath.Join(home, ".gemini", "antigravity-cli", "agents", "review", "agent.md")
	if err := os.MkdirAll(filepath.Dir(nested), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nested, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := Run(o); !slices.Contains(r.Warnings, "Antigravity can still load review from "+nested+".") {
		t.Fatalf("%q", r.Warnings)
	}
	if r.Exit != 0 || len(loads) != 1 || loads[0] != "Antigravity can still load review from "+filepath.Join(home, ".gemini", "agents", "review.md")+"." {
		t.Fatalf("%q %+v", loads, r)
	}
}
