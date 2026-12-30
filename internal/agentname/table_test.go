package agentname

import (
	"maps"
	"regexp"
	"slices"
	"testing"
)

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
