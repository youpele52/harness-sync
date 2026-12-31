package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Let hs create the state directory and preference with the current user's ACL.
func savedSourceDir(t *testing.T, root, name string) string {
	t.Helper()
	dir := filepath.Join(root, "state")
	a := answers{t: t}
	a.run(0, "source", "set", name, "--state-dir", dir, "--json")
	return dir
}

func TestSourceShowAndPreviewNeverFallback(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	stateDir := savedSourceDir(t, root, "codex")
	opencode := filepath.Join(root, "source")
	for _, dir := range []string{"skills", "agents"} {
		if err := os.MkdirAll(filepath.Join(opencode, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(opencode, "opencode.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, root)
	var out, stderr bytes.Buffer
	if code := Run([]string{"source", "show", "--state-dir", stateDir, "--json"}, &out, &stderr); code != 0 || !strings.Contains(out.String(), `"source": "codex"`) {
		t.Fatalf("source show exit %d: %s %s", code, &out, &stderr)
	}
	out.Reset()
	stderr.Reset()
	args := []string{"--dry-run", "--state-dir", stateDir, "--source-root", opencode, "--report"}
	if code := Run(args, &out, &stderr); code != 0 || !strings.Contains(out.String(), `"scope": "codex-source-inventory"`) {
		t.Fatalf("preview exit %d: %s %s", code, &out, &stderr)
	}
	out.Reset()
	stderr.Reset()
	if code := Run([]string{"--dry-run", "--state-dir", stateDir, "--source-root", filepath.Join(root, "missing"), "--report"}, &out, &stderr); code != 3 {
		t.Fatalf("missing selected source exit %d: %s", code, &out)
	}
	out.Reset()
	stderr.Reset()
	if code := Run(append(args, "--source", "opencode"), &out, &stderr); code != 0 {
		t.Fatalf("override exit %d: %s %s", code, &out, &stderr)
	}
	if after := snapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("fixture changed: %v", after)
	}
}

func TestSourceShowDoesNotCreateState(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	var out, stderr bytes.Buffer
	if code := Run([]string{"source", "show", "--state-dir", dir}, &out, &stderr); code != 0 || out.String() != "Default source: Not configured\n" {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("state was created: %v", err)
	}
}
