package cli

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestMultiTargetRejectsSelectedSource(t *testing.T) {
	root := t.TempDir()
	args := []string{"--dry-run", "--source", "claude-code", "--source-root", filepath.Join(root, "missing"), "--state-dir", filepath.Join(root, "state"), "--inspect-target", "claude-code", "--inspect-target", "pi", "--target-root-for", "claude-code=" + filepath.Join(root, "target"), "--target-root-for", "pi=" + filepath.Join(root, "pi"), "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 3 || !bytes.Contains(out.Bytes(), []byte("source cannot target itself")) {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
}

func TestMultiTargetSelectionRequiresNamedRoots(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	cases := [][]string{
		{"--dry-run", "--inspect-target", "claude-code", "--inspect-target", "cursor", "--target-root", root},
		{"--dry-run", "--inspect-target", "claude-code", "--inspect-target", "cursor", "--target-root-for", "claude-code=" + root},
		{"--dry-run", "--inspect-target", "unknown", "--inspect-target", "cursor", "--target-root-for", "cursor=" + root},
		{"--dry-run", "--inspect-target", "cursor", "--inspect-target", "cursor", "--target-root", root},
	}
	for _, args := range cases {
		var out, stderr bytes.Buffer
		if code := Run(args, &out, &stderr); code != 2 {
			t.Fatalf("args %v exit %d: %s %s", args, code, &out, &stderr)
		}
	}
}
