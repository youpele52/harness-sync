package state

import (
	"path/filepath"
	"testing"
)

func TestSourcePreferenceDefaultAndOverride(t *testing.T) {
	preference, err := ParsePreference(nil, true)
	if err != nil || preference.Source != "opencode" {
		t.Fatalf("default %+v: %v", preference, err)
	}
	preference, err = ParsePreference([]byte(`{"version":1,"source":"codex"}`), false)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := ResolveSource(preference, "pi")
	if err != nil || selected != "pi" || preference.Source != "codex" {
		t.Fatalf("override %s preference %+v: %v", selected, preference, err)
	}
	selected, err = ResolveSource(preference, "")
	if err != nil || selected != "codex" {
		t.Fatalf("configured %s: %v", selected, err)
	}
}

func TestSourcePreferenceResetIsIndependentOfOwnership(t *testing.T) {
	manifest := Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "unchanged", LastTransaction: "fixture-transaction", LastAppliedSource: "codex", LastAppliedRoots: []SourceRoot{{Path: filepath.Join(t.TempDir(), "source"), Identity: "fixture-source"}}, Entries: []OwnedEntry{}}
	preference, err := NewPreference("opencode")
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodePreference(preference)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := ParsePreference(data, false)
	if err != nil || decoded.Source != "opencode" || manifest.LastAppliedSource != "codex" || manifest.Generation != "unchanged" {
		t.Fatalf("preference %+v manifest %+v error %v", decoded, manifest, err)
	}
	if _, err := NewPreference("invalid"); err == nil {
		t.Fatal("unknown source accepted")
	}
}

func TestSourcePreferenceDoesNotFallBackOnInvalidInput(t *testing.T) {
	for _, data := range []string{"", `{}`, `{"version":1,"source":"missing"}`, `{"version":1,"source":"pi","source":"codex"}`, `{"version":1,"source":"pi","unexpected":true}`} {
		if _, err := ParsePreference([]byte(data), false); err == nil {
			t.Fatalf("accepted %q", data)
		}
	}
	if _, err := ParsePreference([]byte(`{}`), true); err == nil {
		t.Fatal("absent data accepted")
	}
	if _, err := ResolveSource(Preference{Version: 1, Source: "codex"}, "unsupported"); err == nil {
		t.Fatal("unknown override accepted")
	}
}
