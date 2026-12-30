// Package state validates ownership records without claiming filesystem objects.
package state

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Manifest ownership is keyed by destination, independently of the source.
// Identity is an opaque platform-specific object identifier, not a path or a
// content hash. A validated record is not evidence that the object still
// matches: callers must compare live no-follow observations under lock.
type Manifest struct {
	Imports           []ImportRecord `json:"imports,omitempty"`
	ManagedBy         string         `json:"managed_by"`
	Version           int            `json:"version"`
	Generation        string         `json:"generation"`
	LastTransaction   string         `json:"last_transaction"`
	LastAppliedSource string         `json:"last_applied_source"`
	LastAppliedRoots  []SourceRoot   `json:"last_applied_roots"`
	Entries           []OwnedEntry   `json:"entries"`
}

// ImportRecord binds a returned editable definition to its original harness.
type ImportRecord struct {
	From string `json:"from"`
	Root string `json:"root"`
	Into string `json:"into"`
	Name string `json:"name"`
	// OriginalName is the name in From when Into required a different one.
	OriginalName string     `json:"original_name,omitempty"`
	Output       OwnedEntry `json:"output"`
}

// SourceRoot records a previously applied source identity. It is not itself
// proof that inputs are independently authored or safe to promote.
type SourceRoot struct {
	Path     string `json:"path"`
	Identity string `json:"identity"`
}

// For settings-entry, the saved hash records the installed settings bytes;
// unrelated subsequent edits do not by themselves prove entry ownership drift.
// A planner must inspect the current slot and bind its current file hash to
// the reviewed plan before any settings update.
type OwnedEntry struct {
	Destination   string `json:"destination"`
	Kind          string `json:"kind"`
	Identity      string `json:"identity"`
	Target        string `json:"target,omitempty"`
	ContentSHA256 string `json:"content_sha256,omitempty"`
	EntryIndex    *int   `json:"entry_index,omitempty"`
	EntryValue    string `json:"entry_value,omitempty"`
}

// ParseManifest fails closed on ambiguous, malformed, unsupported, duplicate,
// or unidentifiable records. It does not import legacy path/target-only data.
func ParseManifest(data []byte) (Manifest, error) {
	if err := uniqueJSON(data); err != nil {
		return Manifest{}, fmt.Errorf("invalid ownership manifest: %w", err)
	}
	var manifest Manifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("invalid ownership manifest: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return Manifest{}, fmt.Errorf("manifest contains trailing data")
	}
	if manifest.ManagedBy != "harness-sync" || manifest.Version != 1 || manifest.Generation == "" || manifest.Generation == "absent" || manifest.LastTransaction == "" || !knownSource(manifest.LastAppliedSource) {
		return Manifest{}, fmt.Errorf("invalid manifest header")
	}
	if len(manifest.LastAppliedRoots) == 0 {
		return Manifest{}, fmt.Errorf("manifest must record last-applied source roots")
	}
	roots := map[string]bool{}
	for _, root := range manifest.LastAppliedRoots {
		if !filepath.IsAbs(root.Path) || filepath.Clean(root.Path) != root.Path || root.Identity == "" {
			return Manifest{}, fmt.Errorf("invalid last-applied source root")
		}
		key := root.Path
		if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
			key = strings.ToLower(key)
		}
		if roots[key] {
			return Manifest{}, fmt.Errorf("duplicate last-applied source root")
		}
		roots[key] = true
	}
	if manifest.Entries == nil {
		return Manifest{}, fmt.Errorf("manifest entries must be an array")
	}
	seen := map[string]bool{}
	entries := append([]OwnedEntry{}, manifest.Entries...)
	for _, record := range manifest.Imports {
		if !knownSource(record.From) || !knownSource(record.Into) || record.From == record.Into || record.Name == "" || !filepath.IsAbs(record.Root) || filepath.Clean(record.Root) != record.Root || record.Output.Kind != "copy" && record.Output.Kind != "file" {
			return Manifest{}, fmt.Errorf("invalid import receipt")
		}
		if record.OriginalName != "" && (!portableName.MatchString(record.OriginalName) || record.OriginalName == record.Name) {
			return Manifest{}, fmt.Errorf("invalid original name in import receipt")
		}
		entries = append(entries, record.Output)
	}
	for _, entry := range entries {
		if !filepath.IsAbs(entry.Destination) || filepath.Clean(entry.Destination) != entry.Destination || entry.Identity == "" {
			return Manifest{}, fmt.Errorf("invalid owned destination or identity")
		}
		key := entry.Destination
		if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
			key = strings.ToLower(key)
		}
		if seen[key] {
			return Manifest{}, fmt.Errorf("duplicate owned destination: %s", entry.Destination)
		}
		seen[key] = true
		switch entry.Kind {
		case "link":
			if !filepath.IsAbs(entry.Target) || filepath.Clean(entry.Target) != entry.Target || entry.ContentSHA256 != "" || entry.EntryIndex != nil || entry.EntryValue != "" {
				return Manifest{}, fmt.Errorf("invalid owned link: %s", entry.Destination)
			}
		case "file", "copy":
			if entry.Target != "" || !validHash(entry.ContentSHA256) || entry.EntryIndex != nil || entry.EntryValue != "" {
				return Manifest{}, fmt.Errorf("invalid owned content: %s", entry.Destination)
			}
		case "directory":
			if entry.Target != "" || entry.ContentSHA256 != "" || entry.EntryIndex != nil || entry.EntryValue != "" {
				return Manifest{}, fmt.Errorf("invalid owned directory: %s", entry.Destination)
			}
		case "settings-entry":
			if entry.Target != "" || !validHash(entry.ContentSHA256) || entry.EntryIndex == nil || *entry.EntryIndex < 0 || entry.EntryValue == "" {
				return Manifest{}, fmt.Errorf("invalid owned settings entry: %s", entry.Destination)
			}
		default:
			return Manifest{}, fmt.Errorf("unsupported ownership kind %q", entry.Kind)
		}
	}
	return manifest, nil
}

var portableName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func validHash(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func knownSource(source string) bool {
	switch source {
	case "opencode", "claude-code", "codex", "pi", "cursor", "gemini", "copilot", "devin-local", "omp":
		return true
	default:
		return false
	}
}
