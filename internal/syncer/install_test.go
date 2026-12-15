package syncer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
)

func TestReleaseReceiptFailureRestoresPreviousBinary(t *testing.T) {
	dir := t.TempDir()
	private := filepath.Join(dir, ".hs-install")
	if err := securefs.MkdirPrivate(private); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "hs")
	receipt := filepath.Join(private, "receipt.json")
	if err := writeNew(path, []byte("previous")); err != nil {
		t.Fatal(err)
	}
	old, err := observeRelease(path)
	if err != nil {
		t.Fatal(err)
	}
	// A receipt appeared after preflight. It must not be overwritten.
	if err = writeNew(receipt, []byte("intervening receipt")); err != nil {
		t.Fatal(err)
	}
	data := []byte("new")
	if err = publishRelease(path, receipt, dir, "v0.2.0", digest(data), data, old, plan.ObservedOutput{}); err == nil {
		t.Fatal("ignored concurrent receipt")
	}
	restored, err := observeRelease(path)
	if err != nil || !sameEvidence(old, restored) {
		t.Fatal("lost old binary or identity", err, restored)
	}
	if got, err := os.ReadFile(receipt); err != nil || string(got) != "intervening receipt" {
		t.Fatal("lost intervening receipt", err)
	}
}

func TestReleaseReceiptRejectsWrongScopeAndDowngrade(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hs")
	receipt := filepath.Join(dir, "receipt.json")
	if err := writeNew(path, []byte("binary")); err != nil {
		t.Fatal(err)
	}
	old, err := observeRelease(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(installReceipt{"v0.10.0", path, old.Object.Identity, old.Object.ContentSHA256, dir})
	if err != nil {
		t.Fatal(err)
	}
	if err = writeNew(receipt, data); err != nil {
		t.Fatal(err)
	}
	prior, err := observe(receipt, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = checkInstalled(path, receipt, dir, "v0.11.0", old, prior); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ path, state, tag string }{{path, dir, "v0.9.9"}, {path + ".renamed", dir, "v1.0.0"}, {path, dir + ".other", "v1.0.0"}} {
		if err = checkInstalled(item.path, receipt, item.state, item.tag, old, prior); err == nil {
			t.Fatal("accepted unverified upgrade", item)
		}
	}
}
