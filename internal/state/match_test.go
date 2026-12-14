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
