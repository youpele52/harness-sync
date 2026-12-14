package syncer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsPublicationTracksReusedNameWithoutAcceptingReplacement(t *testing.T) {
	dir := t.TempDir()
	stage := filepath.Join(dir, "stage")
	dest := filepath.Join(dir, "agent.md")
	for _, path := range []string{dest, stage} {
		if err := writeNew(path, []byte("same bytes")); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Rename(dest, dest+".old"); err != nil {
		t.Fatal(err)
	}
	before, err := observe(stage, false)
	if err != nil {
		t.Fatal(err)
	}
	current, release, err := pinStage(stage, before.Object.Identity, false)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err = exclusive(stage, dest); err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		actual, err := observe(dest, false)
		if err != nil {
			t.Fatal(err)
		}
		id, err := current()
		if err != nil {
			t.Fatal(err)
		}
		if (actual.Object.Identity == id) != want {
			t.Fatalf("unexpected identity match: got %q and %q", actual.Object.Identity, id)
		}
	}
	check(true)
	if err = os.Rename(dest, dest+".moved"); err != nil {
		t.Fatal(err)
	}
	if err = writeNew(dest, []byte("same bytes")); err != nil {
		t.Fatal(err)
	}
	check(false)
}
