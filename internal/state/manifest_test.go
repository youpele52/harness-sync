package state

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseManifestValidatesOriginalName(t *testing.T) {
	root := t.TempDir()
	for original, valid := range map[string]bool{"": true, "reviewer": true, "reviewer-custom": false, "../x": false, "Upper": false, "a b": false} {
		m := Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "g", LastTransaction: "t", LastAppliedSource: "omp", LastAppliedRoots: []SourceRoot{{Path: root, Identity: "id"}}, Entries: []OwnedEntry{}, Imports: []ImportRecord{{
			From: "claude-code", Root: root, Into: "omp", Name: "reviewer-custom", OriginalName: original,
			Output: OwnedEntry{Destination: filepath.Join(root, "agents", "reviewer-custom.md"), Kind: "file", Identity: "id", ContentSHA256: strings.Repeat("a", 64)},
		}}}
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "original_name") != (original != "") {
			t.Fatalf("unexpected field: %s", data)
		}
		if _, err := ParseManifest(data); (err == nil) != valid {
			t.Errorf("%q: %v", original, err)
		}
	}
}

func TestParseManifestValidatesOwnership(t *testing.T) {
	root := t.TempDir()
	link := OwnedEntry{Destination: filepath.Join(root, "skill"), Kind: "link", Identity: "fixture-id", Target: filepath.Join(root, "source")}
	file := OwnedEntry{Destination: filepath.Join(root, "agent.md"), Kind: "file", Identity: "fixture-file-id", ContentSHA256: strings.Repeat("a", 64)}
	index := 1
	settings := OwnedEntry{Destination: filepath.Join(root, "settings.json"), Kind: "settings-entry", Identity: "fixture-settings-id", ContentSHA256: strings.Repeat("b", 64), EntryIndex: &index, EntryValue: "fixture-path"}
	directory := OwnedEntry{Destination: filepath.Join(root, "filtered-view"), Kind: "directory", Identity: "fixture-directory-id"}
	valid := Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "generation-1", LastTransaction: "fixture-transaction", LastAppliedSource: "opencode", LastAppliedRoots: []SourceRoot{{Path: filepath.Join(root, "source"), Identity: "fixture-source"}}, Entries: []OwnedEntry{link, file, settings, directory}}
	encode := func(m Manifest) []byte {
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if _, err := ParseManifest(encode(valid)); err != nil {
		t.Fatal(err)
	}
	missingTransaction := valid
	missingTransaction.LastTransaction = ""
	if _, err := ParseManifest(encode(missingTransaction)); err == nil {
		t.Fatal("manifest without transaction identity accepted")
	}
	missingRoots := valid
	missingRoots.LastAppliedRoots = nil
	if _, err := ParseManifest(encode(missingRoots)); err == nil {
		t.Fatal("manifest without source identities accepted")
	}
	duplicateRoots := valid
	duplicateRoots.LastAppliedRoots = append(append([]SourceRoot{}, valid.LastAppliedRoots...), valid.LastAppliedRoots[0])
	if _, err := ParseManifest(encode(duplicateRoots)); err == nil {
		t.Fatal("duplicate source identities accepted")
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		caseAlias := link
		caseAlias.Destination = strings.ToUpper(link.Destination)
		candidate := valid
		candidate.Entries = []OwnedEntry{link, caseAlias}
		if _, err := ParseManifest(encode(candidate)); err == nil {
			t.Fatal("case alias accepted")
		}
	}
	for _, entries := range [][]OwnedEntry{
		{link, link},
		{{Destination: link.Destination, Kind: "link", Target: link.Target}},
		{{Destination: "relative", Kind: "link", Identity: "id", Target: link.Target}},
		{{Destination: link.Destination, Kind: "link", Identity: "id", Target: "relative"}},
		{{Destination: file.Destination, Kind: "file", Identity: "id", ContentSHA256: "abc"}},
		{{Destination: file.Destination, Kind: "unknown", Identity: "id"}},
		{{Destination: directory.Destination, Kind: "directory", Identity: "id", Target: link.Target}},
		{{Destination: directory.Destination, Kind: "directory", Identity: "id", ContentSHA256: strings.Repeat("a", 64)}},
		{{Destination: settings.Destination, Kind: "settings-entry", Identity: "id", ContentSHA256: strings.Repeat("b", 64), EntryValue: "fixture"}},
		{{Destination: link.Destination, Kind: "link", Identity: "id", Target: link.Target, EntryIndex: &index}},
	} {
		candidate := valid
		candidate.Entries = entries
		if _, err := ParseManifest(encode(candidate)); err == nil {
			t.Fatalf("accepted entries %+v", entries)
		}
	}
}

func TestParseManifestRejectsAmbiguousJSON(t *testing.T) {
	for _, input := range []string{
		`{"version":1,"version":2,"generation":"g","last_applied_source":"pi","entries":[]}`,
		`{"version":1,"generation":"g","last_applied_source":"pi","entries":[{"destination":"x","identity":"a","identity":"b"}]}`,
		`{"version":1,"generation":"g","last_applied_source":"pi","entries":[],"unknown":true}`,
		`{"version":1,"generation":"g","last_applied_source":"pi","entries":[]} {}`,
		`{"version":1,"generation":"g","last_applied_source":"pi","entries":null}`,
	} {
		if _, err := ParseManifest([]byte(input)); err == nil {
			t.Fatalf("accepted %s", input)
		}
	}
}
