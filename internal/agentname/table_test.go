package agentname

import (
	"maps"
	"regexp"
	"slices"
	"testing"
)

func TestOfflineReservationsKeepLiteralAndSkippedSiblings(t *testing.T) {
	var table Table
	for target, name := range map[string]string{"droid": "worker", "kiro": "plan"} {
		names := []string{name, name + "-custom"}
		hints := Hints{Occupied: []string{name + "-custom-2"}}
		got := table.Assign(target, Agent, names, hints)
		if len(got) != 1 || got[name] != name+"-custom-3" {
			t.Fatalf("%s: %v", target, got)
		}
		if old, ok := table.Source(target, Agent, got[name]); !ok || old != name {
			t.Fatalf("cannot recover %s from %v", name, got)
		}
		if renamed := table.Assign(target, Skill, names, hints); len(renamed) != 0 {
			t.Fatalf("agent name changed skill: %v", renamed)
		}
	}
}

func TestEveryNameCanClash(t *testing.T) {
	valid := regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`) // like mdsource.ValidName
	if targets, checked := slices.Sorted(maps.Keys(builtin)), slices.Sorted(maps.Keys(Checked)); !slices.Equal(targets, checked) {
		t.Fatalf("names for %v, but checked %v", targets, checked)
	}
	for target, kinds := range builtin {
		if !Table(nil).Has(target) || Checked[target] == "" {
			t.Errorf("%s has no names or no source for them", target)
		}
		for kind, names := range kinds {
			for name, reason := range names {
				if !valid.MatchString(name) {
					t.Errorf("%s %s %q is not a name that hs can sync", target, kind, name)
				}
				if want := map[Kind]string{Agent: NativeAgent, Skill: NativeSkill}[kind]; reason != want && reason != ReservedName {
					t.Errorf("%s %s %s: %s", target, kind, name, reason)
				}
			}
		}
	}
}
