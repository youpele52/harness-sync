package state

import (
	"strings"
	"testing"
)

func TestMatchesOwnedRejectsForeignReplacement(t *testing.T) {
	record := OwnedEntry{Destination: "/fixture/link", Kind: "link", Identity: "old-id", Target: "/fixture/source"}
	if !MatchesOwned(&record, record) {
		t.Fatal("owned link mismatch")
	}
	foreign := record
	foreign.Identity = "foreign-id"
	if MatchesOwned(&record, foreign) {
		t.Fatal("same-target foreign link accepted")
	}
	if MatchesOwned(nil, record) {
		t.Fatal("unowned link adopted")
	}
	file := OwnedEntry{Destination: "/fixture/file", Kind: "file", Identity: "owned", ContentSHA256: strings.Repeat("a", 64)}
	foreign = file
	foreign.Identity = "other"
	if MatchesOwned(&file, foreign) {
		t.Fatal("same-content foreign file accepted")
	}
}

func TestMatchesOwnedDirectoryRequiresExactIdentity(t *testing.T) {
	record := OwnedEntry{Destination: "/fixture/view", Kind: "directory", Identity: "owned"}
	if !MatchesOwned(&record, record) {
		t.Fatal("owned directory did not match")
	}
	foreign := record
	foreign.Identity = "other"
	if MatchesOwned(&record, foreign) {
		t.Fatal("replacement directory accepted")
	}
	foreign = record
	foreign.ContentSHA256 = strings.Repeat("a", 64)
	if MatchesOwned(&record, foreign) {
		t.Fatal("directory content field accepted")
	}
}

func TestMatchesOwnedSettingsPreservesUnrelatedEdits(t *testing.T) {
	index := 1
	record := OwnedEntry{Destination: "/fixture/settings", Kind: "settings-entry", Identity: "owned", ContentSHA256: strings.Repeat("a", 64), EntryIndex: &index, EntryValue: "owned-path"}
	observed := record
	observed.ContentSHA256 = strings.Repeat("b", 64)
	if !MatchesOwned(&record, observed) {
		t.Fatal("unrelated edit invalidated matching owned slot")
	}
	observed.EntryValue = "changed"
	if MatchesOwned(&record, observed) {
		t.Fatal("changed owned slot accepted")
	}
}

func TestMatchesOwnedAcceptsOnlyANewDeviceNumber(t *testing.T) {
	hash := strings.Repeat("a", 64)
	for _, record := range []OwnedEntry{
		{Destination: "/fixture/link", Kind: "link", Target: "/fixture/source"},
		{Destination: "/fixture/file", Kind: "file", ContentSHA256: hash},
		{Destination: "/fixture/copy", Kind: "copy", ContentSHA256: hash},
		{Destination: "/fixture/view", Kind: "directory"},
	} {
		record.Identity = "darwin:1:2:3:4:5"
		for identity, want := range map[string]bool{"darwin:9:2:3:4:5": true, "darwin:9:8:3:4:5": false, "darwin:1:8:3:4:5": false} {
			observed := record
			observed.Identity = identity
			if MatchesOwned(&record, observed) != want {
				t.Errorf("%s %s: want %v", record.Kind, identity, want)
			}
		}
		moved := record
		moved.Identity, moved.Destination = "darwin:9:2:3:4:5", "/fixture/moved"
		if MatchesOwned(&record, moved) {
			t.Error("accepted a moved", record.Kind)
		}
	}
	link := OwnedEntry{Destination: "/fixture/link", Kind: "link", Identity: "linux:1:2:3:4:5", Target: "/fixture/source"}
	edited := link
	edited.Identity, edited.Target = "linux:8:9:3:4:5", "/fixture/other"
	if MatchesOwned(&link, edited) {
		t.Error("accepted another link target")
	}
}
