package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInstallAliasesIntoIsolatedBin(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	t.Setenv("GOBIN", bin)
	command := exec.Command("go", "install", "./cmd/harness-sync", "./cmd/hs")
	command.Dir = root
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("isolated install: %v: %s", err, output)
	}
	extension := ""
	if runtime.GOOS == "windows" {
		extension = ".exe"
	}
	for _, name := range []string{"harness-sync", "hs"} {
		if info, err := os.Stat(filepath.Join(bin, name+extension)); err != nil || !info.Mode().IsRegular() {
			t.Fatalf("installed %s: %v", name, err)
		}
	}
}

// Build isolated binaries to verify that both executable entry points use the
// same CLI. No harness configuration or live installation is modified.
func TestExecutableAliasesHaveEquivalentHelp(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	extension := ""
	if runtime.GOOS == "windows" {
		extension = ".exe"
	}
	dir := t.TempDir()
	bins := make([]string, 0, 2)
	for _, name := range []string{"harness-sync", "hs"} {
		binary := filepath.Join(dir, name+extension)
		command := exec.Command("go", "build", "-o", binary, "./cmd/"+name)
		command.Dir = root
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v: %s", name, err, output)
		}
		bins = append(bins, binary)
	}
	stateDir := filepath.Join(dir, "missing-state")
	for _, args := range [][]string{{"--help"}, {"--version"}, {"version", "--json"}, {"source", "show", "--json", "--state-dir", stateDir}} {
		var first []byte
		for i, binary := range bins {
			command := exec.Command(binary, args...)
			output, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("%s %v: %v: %s", binary, args, err, output)
			}
			if i == 0 {
				first = output
			} else if !bytes.Equal(first, output) {
				t.Fatalf("%v differs:\n%s\n%s", args, first, output)
			}
		}
	}
	if _, err := os.Lstat(stateDir); !os.IsNotExist(err) {
		t.Fatalf("alias invocation created state: %v", err)
	}
}
