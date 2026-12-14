package plan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPiFilteredViewMissingStateIsReadOnly(t *testing.T) {
	base := t.TempDir()
	statePath, piRoot, source := filepath.Join(base, "missing-state"), filepath.Join(base, "pi"), filepath.Join(base, "source", "skills")
	if err := os.MkdirAll(filepath.Join(source, "portable"), 0700); err != nil {
		t.Fatal(err)
	}
	view, err := inspectPiFilteredView(statePath, piRoot, nil, nil, source, []string{"portable"}, []string{"browser"}, false, false)
	if err != nil || view.Intents.Blocked || len(view.Directories) != 3 || len(view.Intents.Operations) != 1 || view.Intents.Operations[0].Destination != filepath.Join(PiFilteredViewPath(statePath, piRoot), "portable") {
		t.Fatalf("preview %+v: %v", view, err)
	}
	if _, err := os.Lstat(statePath); !os.IsNotExist(err) {
		t.Fatalf("state created: %v", err)
	}
}

func TestPiFilteredViewBlocksForeignExistingDirectories(t *testing.T) {
	base := t.TempDir()
	statePath, piRoot, source := filepath.Join(base, "state"), filepath.Join(base, "pi"), filepath.Join(base, "source", "skills")
	if err := os.MkdirAll(PiFilteredViewPath(statePath, piRoot), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "portable"), 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(statePath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	view, err := inspectPiFilteredView(statePath, piRoot, root, nil, source, []string{"portable"}, []string{"browser"}, true, false)
	if err != nil || !view.Intents.Blocked || len(view.Intents.Conflicts) == 0 {
		t.Fatalf("foreign view %+v: %v", view, err)
	}
}
