package inspection

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/portability"
)

func TestOfflineSnapshotUnion(t *testing.T) {
	root := t.TempDir()
	q := Request{
		Source:      "opencode",
		Skills:      filepath.Join(root, "skills"),
		Targets:     []Target{{Name: "droid", Root: filepath.Join(root, "droid")}, {Name: "kiro", Root: filepath.Join(root, "kiro")}},
		Portability: portability.Portability{Shared: []string{"both", "hidden", "long", "unsafe"}},
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "droid/settings.json"), `{"disabledSkills":["hidden"]}`)
	for _, name := range q.Portability.Shared {
		desc, body := "Description", "Body"
		switch name {
		case "long":
			desc = strings.Repeat("a", 1025)
		case "unsafe":
			body = "!`never-run`"
		}
		write(filepath.Join(q.Skills, name, "SKILL.md"), "---\nname: "+name+"\ndescription: "+desc+"\n---\n"+body+"\n")
	}
	if err := q.PlanRoutes(); err != nil {
		t.Fatal(err)
	}
	if got := q.SnapshotNames(); !slices.Equal(got, []string{"both", "hidden", "long"}) {
		t.Fatalf("offline snapshot: %v", got)
	}
	q.Targets = append(q.Targets, Target{Name: "omp", Root: filepath.Join(root, "omp")})
	if got := q.SnapshotNames(); !slices.Equal(got, q.Portability.Shared) {
		t.Fatalf("mixed snapshot: %v", got)
	}
}
