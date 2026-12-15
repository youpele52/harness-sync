package syncer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"harness-sync/internal/jsoncheck"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

type BundleRegistry struct {
	Version int                  `json:"version"`
	Entries []BundleRegistration `json:"entries"`
}

type BundleRegistration struct {
	Path         string   `json:"path"`
	Root         string   `json:"root"`
	RootIdentity string   `json:"root_identity"`
	Identity     string   `json:"identity"`
	Digest       string   `json:"digest"`
	Version      string   `json:"version"`
	Bundle       string   `json:"bundle_digest"`
	Consumers    []string `json:"consumers"`
}

func ReadBundleRegistry(dir string) (BundleRegistry, error) {
	result := BundleRegistry{Version: 1, Entries: []BundleRegistration{}}
	if err := directory(dir, false); err != nil {
		return result, err
	}
	root, err := securefs.OpenRoot(dir)
	if os.IsNotExist(err) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	defer root.Close()
	entry, err := securefs.OpenSnapshotEntry(root, "skill-registrations.json", false)
	if os.IsNotExist(err) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	defer entry.Close()
	info, err := entry.File().Stat()
	if err != nil || info.Size() > 1<<20 {
		return BundleRegistry{}, fmt.Errorf("invalid or oversized skill registration file")
	}
	data, err := io.ReadAll(io.LimitReader(entry.File(), (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		return BundleRegistry{}, fmt.Errorf("cannot read bounded skill registration file")
	}
	if err := entry.Finish(); err != nil {
		return BundleRegistry{}, fmt.Errorf("skill registration changed while reading: %w", err)
	}
	if err := jsoncheck.Validate(data); err != nil {
		return BundleRegistry{}, fmt.Errorf("invalid skill registration JSON: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil || result.Version != 1 || result.Entries == nil || len(result.Entries) > 4096 {
		return BundleRegistry{}, fmt.Errorf("invalid skill registration state")
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return BundleRegistry{}, fmt.Errorf("skill registration state has trailing data")
	}
	seen := map[string]bool{}
	for _, entry := range result.Entries {
		if entry.RootIdentity == "" || len(entry.Consumers) == 0 || filepath.Base(entry.Path) != "harness-sync" || !filepath.IsAbs(entry.Path) || filepath.Clean(entry.Path) != entry.Path || !filepath.IsAbs(entry.Root) || filepath.Clean(entry.Root) != entry.Root || filepath.Dir(entry.Path) != entry.Root || entry.Digest == "" || entry.Bundle == "" || entry.Identity == "" || seen[key(entry.Path)] {
			return BundleRegistry{}, fmt.Errorf("invalid or duplicate skill registration")
		}
		seen[key(entry.Path)] = true
	}
	return result, nil
}

func BundlePaths(dir string) (map[string]bool, error) {
	records, err := ReadBundleRegistry(dir)
	if err != nil {
		return nil, err
	}
	paths := map[string]bool{}
	for _, e := range records.Entries {
		paths[e.Path] = true
	}
	return paths, nil
}

func WithBundleLock(dir string, fn func() error) error {
	return withLock(dir, func(root *os.Root, lock *state.MutationLock) error {
		if watchActive(dir) {
			return fmt.Errorf("active watch registration blocks skill mutation")
		}
		return fn()
	})
}

func PrepareBundleRoot(path string, create bool) error { return directory(path, create) }

func MoveBundle(from, to string) error { return exclusive(from, to) }
