package cli

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPreviewReportAndNoWrites(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(home, "pi"))
	t.Setenv("CODEX_HOME", filepath.Join(home, "codex"))
	root := filepath.Join(home, "config", "opencode")
	for _, dir := range []string{"skills/example", "agents"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range map[string]string{"opencode.json": "{}", "skills/example/SKILL.md": "---\ndescription: Example\n---\nBody\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, home)
	var out, stderr bytes.Buffer
	if code := Run([]string{"--dry-run", "--report"}, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var explicit bytes.Buffer
	if code := Run([]string{"--dry-run", "--source-root", root, "--report"}, &explicit, &stderr); code != 0 || explicit.String() != out.String() {
		t.Fatalf("explicit exit %d: %s", code, &explicit)
	}
	want := `{
  "format_version": 1,
  "scope": "source-inventory",
  "mode": "dry-run",
  "root": "ROOT",
  "source": "opencode",
  "source_warnings": [
    "canonical plural skill and Markdown agent directories and limited V1- or V2-shaped inline agents are inspected; other configured, compatible and project discovery surfaces are not inspected and source promotion is unverified"
  ],
  "canonical": {
    "skills": [
      "example"
    ],
    "agents": [],
    "skill_count": 1,
    "agent_count": 0
  },
  "portability": {
    "shared": [
      "example"
    ],
    "excluded": [],
    "warnings": []
  },
  "errors": [],
  "exit_code": 0
}
`
	if got := strings.Replace(out.String(), strings.ReplaceAll(root, `\`, `\\`), "ROOT", 1); got != want {
		t.Fatalf("report:\n%s", got)
	}
	if after := snapshot(t, home); !reflect.DeepEqual(before, after) {
		t.Fatalf("fixture changed: before %v, after %v", before, after)
	}
}

func TestPreviewFailsClosed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
	root := filepath.Join(home, "missing")
	for _, tc := range []struct {
		args []string
		code int
	}{
		{nil, 2}, {[]string{"--help"}, 0}, {[]string{"--dry-run", "--bootstrap"}, 2},
		{[]string{"--dry-run", "--source-root", root, "--report"}, 3},
	} {
		var out, stderr bytes.Buffer
		if code := Run(tc.args, &out, &stderr); code != tc.code {
			t.Fatalf("Run(%v) = %d, want %d: %s %s", tc.args, code, tc.code, &out, &stderr)
		}
		if tc.code == 3 && !strings.Contains(out.String(), `"exit_code": 3`) {
			t.Fatalf("missing report error: %s", &out)
		}
	}
	if _, err := os.Lstat(root); !os.IsNotExist(err) {
		t.Fatalf("missing root was touched: %v", err)
	}
}

func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	result := map[string]string{}
	err := fs.WalkDir(os.DirFS(root), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			result[path] = "directory"
			return nil
		}
		data, err := fs.ReadFile(os.DirFS(root), path)
		result[path] = "file:" + string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}
