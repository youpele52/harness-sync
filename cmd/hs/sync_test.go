package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Install outside PATH, run the actual no-argument executable, and constrain
// every writable configuration location to the temporary home.
func TestInstalledSync(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOBIN", bin)
	install := exec.Command("go", "install", "-mod=readonly", ".")
	if output, err := install.CombinedOutput(); err != nil {
		t.Fatalf("install: %v: %s", err, output)
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	exe := filepath.Join(bin, "hs"+suffix)
	write := func(name, value string) {
		t.Helper()
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("bin/claude"+suffix, "launcher for discovery only")
	write(".config/opencode/opencode.json", "{}")
	write(".config/opencode/agents/review.md", "---\ndescription: Review\nmode: subagent\n---\nPrompt\n")
	write(".config/opencode/skills/example/SKILL.md", "---\nname: example\ndescription: Example\n---\nBody\n")
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(exe, args...)
		cmd.Dir = home
		cmd.Env = []string{"HOME=" + home, "USERPROFILE=" + home, "PATH=" + bin, "PATHEXT=.EXE", "XDG_CONFIG_HOME=" + filepath.Join(home, ".config"), "APPDATA=" + filepath.Join(home, "AppData"), "LOCALAPPDATA=" + filepath.Join(home, "Local"), "SystemRoot=" + os.Getenv("SystemRoot")}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v: %s", args, err, out)
		}
		return string(out)
	}
	target := filepath.Join(home, ".claude")
	run("source", "set", "opencode")
	run("--dry-run")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("preview wrote target")
	}
	if output := run(); !strings.Contains(output, "Sync   Complete") {
		t.Fatal(output)
	}
	for _, rel := range []string{"agents/review.md", "skills/example/SKILL.md"} {
		if _, err := os.Stat(filepath.Join(target, rel)); err != nil {
			t.Fatal(err)
		}
	}
	if output := run(); !strings.Contains(output, "Sync   Up to date") {
		t.Fatal(output)
	}
	var status struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal([]byte(run("--status", "--json")), &status); err != nil || status.Status != "clean" {
		t.Fatal(status, err)
	}
}
