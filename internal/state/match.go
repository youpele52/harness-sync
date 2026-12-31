package state

import "harness-sync/internal/securefs"

// MatchesOwned compares a validated record with an independently observed
// no-follow identity and content. It cannot establish how the observation was
// collected and must not replace under-lock revalidation. Settings ownership
// is confined to the exact slot and value: unrelated edits may change the file
// hash, which still must be separately bound to the reviewed plan.
func MatchesOwned(record *OwnedEntry, observed OwnedEntry) bool {
	if record == nil || record.Destination == "" || record.Destination != observed.Destination || record.Kind != observed.Kind || record.Identity == "" || !securefs.SameObject(record.Identity, observed.Identity) {
		return false
	}
	switch record.Kind {
	case "link":
		return record.Target != "" && record.Target == observed.Target
	case "file", "copy":
		return validHash(record.ContentSHA256) && record.ContentSHA256 == observed.ContentSHA256
	case "directory":
		return record.Target == "" && record.ContentSHA256 == "" && record.EntryIndex == nil && record.EntryValue == "" && observed.Target == "" && observed.ContentSHA256 == "" && observed.EntryIndex == nil && observed.EntryValue == ""
	case "settings-entry":
		return record.EntryIndex != nil && observed.EntryIndex != nil && *record.EntryIndex >= 0 && *record.EntryIndex == *observed.EntryIndex && record.EntryValue != "" && record.EntryValue == observed.EntryValue && validHash(observed.ContentSHA256)
	default:
		return false
	}
}
