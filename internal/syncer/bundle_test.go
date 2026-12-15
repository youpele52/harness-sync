package syncer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBundlePathsReadsAbsoluteRegisteredPaths(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	path := filepath.Join(root, "harness-sync")
	data, err := json.Marshal(BundleRegistry{Version: 1, Entries: []BundleRegistration{{Path: path, Root: root, Identity: "tree-id", RootIdentity: "root-id", Digest: "digest", Version: "v", Bundle: "bundle", Consumers: []string{"opencode"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "skill-registrations.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := BundlePaths(dir)
	if err != nil || len(got) != 1 || !got[path] {
		t.Fatalf("BundlePaths = (%v, %v)", got, err)
	}
}

func TestBundlePathsFailsClosedOnMalformedPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "skill-registrations.json"), []byte(`{"version":1,"entries":[{"path":"relative","root":"relative","root_identity":"","identity":"","digest":"","version":"","bundle_digest":"","consumers":[]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := BundlePaths(dir); err == nil {
		t.Fatal("expected invalid registration to fail")
	}
}

func TestBundleAbsentRegistryInExistingState(t *testing.T) {
	dir := t.TempDir()
	registry, err := ReadBundleRegistry(dir)
	if err != nil || registry.Version != 1 || len(registry.Entries) != 0 {
		t.Fatalf("expected an empty registry, got %+v: %v", registry, err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "skill-registrations.json")); !os.IsNotExist(err) {
		t.Fatalf("registry read changed state: %v", err)
	}
}
