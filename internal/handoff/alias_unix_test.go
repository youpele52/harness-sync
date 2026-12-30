//go:build !windows

package handoff

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTrustedTerminalResolvesDocumentedManagedAliases(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PATH", "")
	oldLookup := effectiveHomeLookup
	effectiveHomeLookup = func() (string, error) { return home, nil }
	t.Cleanup(func() { effectiveHomeLookup = oldLookup })

	cases := []struct {
		name, origin, binary string
	}{
		{"claude", filepath.Join(home, ".local", "share", "claude", "versions", "2.5.1"), filepath.Join(home, ".local", "share", "claude", "versions", "2.5.1")},
		{"pi", filepath.Join(home, ".pi", "agent", "bin", "pi"), filepath.Join(home, ".pi", "agent", "bin", "pi")},
		{"cursor-agent", filepath.Join(home, ".local", "share", "cursor-agent", "versions", "1.4.0", "cursor-agent"), filepath.Join(home, ".local", "share", "cursor-agent", "versions", "1.4.0", "cursor-agent")},
		{"devin", filepath.Join(home, ".local", "share", "devin", "cli", "_versions", "current", "bin", "devin"), filepath.Join(home, ".local", "share", "devin", "cli", "_versions", "8.0.2", "bin", "devin")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.MkdirAll(filepath.Dir(tc.binary), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(tc.binary, []byte("safe synthetic terminal fixture"), 0700); err != nil {
				t.Fatal(err)
			}
			alias := filepath.Join(home, ".local", "bin", tc.name)
			if err := os.MkdirAll(filepath.Dir(alias), 0755); err != nil {
				t.Fatal(err)
			}
			linkTarget := tc.origin
			if tc.name == "devin" {
				current := filepath.Join(home, ".local", "share", "devin", "cli", "_versions", "current")
				version := filepath.Join(home, ".local", "share", "devin", "cli", "_versions", "8.0.2")
				if err := os.Symlink(version, current); err != nil {
					t.Skipf("symlink creation unavailable: %v", err)
				}
			}
			if err := os.Symlink(linkTarget, alias); err != nil {
				t.Skipf("symlink creation unavailable: %v", err)
			}
			if !trustedDirectory(home) || inCurrentProject(home) {
				if _, err := trustedTerminal(tc.name); err == nil {
					t.Fatal("accepted fixture under untrusted ancestry")
				}
				return
			}
			got, err := trustedTerminal(tc.name)
			if err != nil {
				t.Fatalf("trustedTerminal(%q): %v", tc.name, err)
			}
			if got != tc.binary {
				t.Fatalf("trustedTerminal(%q) = %q, want canonical %q", tc.name, got, tc.binary)
			}
			if !trustedPath(got) {
				t.Fatal("resolved target did not retain its digest pin")
			}
			if err := os.WriteFile(got, []byte("changed"), 0700); err != nil {
				t.Fatal(err)
			}
			if trustedPath(got) {
				t.Fatal("managed launcher replacement retained approval")
			}
		})
	}
}

func TestTrustedTerminalRejectsUnknownAndUntrustedManagedAliases(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PATH", "")
	oldLookup := effectiveHomeLookup
	effectiveHomeLookup = func() (string, error) { return home, nil }
	t.Cleanup(func() { effectiveHomeLookup = oldLookup })
	if _, err := trustedTerminal("arbitrary"); err == nil {
		t.Fatal("unknown name accepted")
	}
	alias := filepath.Join(home, ".local", "bin", "claude")
	outside := filepath.Join(t.TempDir(), "attacker-target")
	if err := os.WriteFile(outside, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(alias), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, alias); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if _, err := trustedTerminal("claude"); err == nil {
		t.Fatal("alias to arbitrary target accepted")
	}
}

func TestTrustedTerminalRejectsWritableManagedAncestor(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PATH", "")
	oldLookup := effectiveHomeLookup
	effectiveHomeLookup = func() (string, error) { return home, nil }
	t.Cleanup(func() { effectiveHomeLookup = oldLookup })
	binary := filepath.Join(home, ".pi", "agent", "bin", "pi")
	if err := os.MkdirAll(filepath.Dir(binary), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, []byte("synthetic"), 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(home, ".local", "bin", "pi")
	if err := os.MkdirAll(filepath.Dir(alias), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(binary, alias); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if err := os.Chmod(filepath.Join(home, ".pi", "agent"), 0777); err != nil {
		t.Skipf("cannot set fixture permissions: %v", err)
	}
	if _, err := trustedTerminal("pi"); err == nil {
		t.Fatal("world-writable managed ancestor accepted")
	}
}

func TestTrustedTerminalAcceptsRegularOmpLauncher(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PATH", "")
	oldLookup := effectiveHomeLookup
	effectiveHomeLookup = func() (string, error) { return home, nil }
	t.Cleanup(func() { effectiveHomeLookup = oldLookup })
	launcher := filepath.Join(home, ".local", "bin", "omp")
	if err := os.MkdirAll(filepath.Dir(launcher), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(launcher, []byte("safe synthetic terminal fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	got, err := trustedTerminal("omp")
	if !trustedDirectory(home) || inCurrentProject(home) {
		if err == nil {
			t.Fatal("accepted fixture under untrusted ancestry")
		}
		return
	}
	if err != nil || got != launcher {
		t.Fatalf("trustedTerminal(omp) = %q, %v", got, err)
	}
	// Package managers install links, which stay with manual paste.
	elsewhere := filepath.Join(home, "managed-omp")
	if err := os.Rename(launcher, elsewhere); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, launcher); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if got, err := trustedTerminal("omp"); err == nil {
		t.Fatalf("accepted unknown alias to %q", got)
	}
}
