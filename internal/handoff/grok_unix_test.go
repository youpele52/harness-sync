//go:build !windows

package handoff

import (
	"os"
	"path/filepath"
	"testing"
)

const grokHost = "agent-host-2.0.25-macos-aarch64"

// grokHome builds the links that Grok's own installer creates.
func grokHome(t *testing.T) (home, binary string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "")
	t.Setenv("GROK_HOME", "")
	oldLookup := effectiveHomeLookup
	effectiveHomeLookup = func() (string, error) { return home, nil }
	t.Cleanup(func() { effectiveHomeLookup = oldLookup })
	for _, dir := range []string{".local/bin", ".grok/bin", ".grok/downloads"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	binary = filepath.Join(home, ".grok", "downloads", grokHost)
	if err := os.WriteFile(binary, []byte("safe synthetic terminal fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	relink(t, filepath.Join(home, ".local/bin/grok"), filepath.Join(home, ".grok/bin/grok"))
	relink(t, filepath.Join(home, ".grok/bin/grok"), "agent-host")
	relink(t, filepath.Join(home, ".grok/bin/agent-host"), filepath.Join("..", "downloads", grokHost))
	return home, binary
}

func relink(t *testing.T, path, target string) {
	t.Helper()
	_ = os.Remove(path)
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
}

func TestGrokLauncherAcceptsItsOwnLinks(t *testing.T) {
	home, binary := grokHome(t)
	got, err := trustedTerminal("grok")
	if !trustedDirectory(home) || inCurrentProject(home) {
		if err == nil {
			t.Fatal("accepted fixture under untrusted ancestry")
		}
		return
	}
	if err != nil || got != binary {
		t.Fatalf("trustedTerminal(grok) = %q, %v; want %q", got, err, binary)
	}
	if err := os.WriteFile(binary, []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	if trustedPath(got) {
		t.Fatal("replaced file kept its approval")
	}
}

func TestGrokLauncherRefusesAnythingElse(t *testing.T) {
	cases := map[string]func(t *testing.T, home, binary string){
		"GROK_HOME set": func(t *testing.T, home, _ string) { t.Setenv("GROK_HOME", filepath.Join(home, ".grok")) },
		"first link goes straight to the file": func(t *testing.T, home, binary string) {
			relink(t, filepath.Join(home, ".local/bin/grok"), binary)
		},
		"plain file on PATH": func(t *testing.T, home, _ string) {
			path := filepath.Join(home, ".local/bin/grok")
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("other grok"), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", filepath.Dir(path))
		},
		"second link skips agent-host": func(t *testing.T, home, binary string) {
			relink(t, filepath.Join(home, ".grok/bin/grok"), binary)
		},
		"last link leaves downloads": func(t *testing.T, home, binary string) {
			other := filepath.Join(home, ".grok", "bin", grokHost)
			if err := os.Rename(binary, other); err != nil {
				t.Fatal(err)
			}
			relink(t, filepath.Join(home, ".grok/bin/agent-host"), other)
		},
		"folder inside downloads": func(t *testing.T, home, binary string) {
			dir := filepath.Join(home, ".grok/downloads/nested")
			if err := os.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(binary, filepath.Join(dir, grokHost)); err != nil {
				t.Fatal(err)
			}
			relink(t, filepath.Join(home, ".grok/bin/agent-host"), filepath.Join(dir, grokHost))
		},
		"another program name": renamedGrok("other-2.0.25-macos-aarch64"),
		"no version":           renamedGrok("agent-host-latest-macos-aarch64"),
		"no platform":          renamedGrok("agent-host-2.0.25"),
		"link in downloads": func(t *testing.T, home, binary string) {
			real := binary + "-real"
			if err := os.Rename(binary, real); err != nil {
				t.Fatal(err)
			}
			relink(t, binary, real)
		},
		"file others can change": func(t *testing.T, _, binary string) {
			if err := os.Chmod(binary, 0777); err != nil {
				t.Fatal(err)
			}
		},
		"folder others can change": func(t *testing.T, home, _ string) {
			if err := os.Chmod(filepath.Join(home, ".grok/bin"), 0777); err != nil {
				t.Fatal(err)
			}
		},
		"missing file": func(t *testing.T, _, binary string) {
			if err := os.Remove(binary); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			home, binary := grokHome(t)
			change(t, home, binary)
			if got, err := trustedTerminal("grok"); err == nil {
				t.Fatalf("accepted %q", got)
			}
		})
	}
	// These may start Grok or another product, so they are never tried.
	grokHome(t)
	for _, name := range []string{"agent", "cursor-agent", "agent-host"} {
		if _, err := trustedTerminal(name); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func renamedGrok(name string) func(*testing.T, string, string) {
	return func(t *testing.T, home, binary string) {
		if err := os.Rename(binary, filepath.Join(filepath.Dir(binary), name)); err != nil {
			t.Fatal(err)
		}
		relink(t, filepath.Join(home, ".grok/bin/agent-host"), filepath.Join("..", "downloads", name))
	}
}
