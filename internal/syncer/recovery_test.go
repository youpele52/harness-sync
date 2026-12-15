package syncer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunWritesRecoveryReceiptAndListsEligibleUndo(t *testing.T) {
	o := optionsFixture(t)
	r := Run(o)
	if r.Exit != 0 || r.Status != "synced" {
		t.Fatalf("sync failed: %+v", r)
	}
	o.Input.Rendered[0].Agents[0].Content = "updated"
	second := Run(o)
	if second.Exit != 0 {
		t.Fatalf("second sync failed: %+v", second)
	}
	r = second
	runs, err := ListRecovery(o.Input.State)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("got %d recovery runs", len(runs))
	}
	run := runs[0]
	if run.Receipt.ID != filepath.Base(r.Backup) || run.Receipt.Version != receiptVersion || len(run.Receipt.Ops) != 1 || len(run.Receipt.Before) != 1 {
		t.Fatalf("incomplete run receipt: %+v", run.Receipt)
	}
	if run.Eligibility != "eligible" || len(run.Events) < 3 {
		t.Fatalf("missing eligibility or receipt events: %+v", run)
	}
	preview, err := PreviewRollback(o.Input.State, run.Receipt.ID)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Eligibility != "eligible" {
		t.Fatalf("unexpected rollback preview: %+v", preview)
	}
	if _, err = os.Stat(filepath.Join(r.Backup, "item-000000")); err != nil {
		t.Fatalf("preimage was not preserved: %v", err)
	}
}

func TestPendingRecoveryFailsClosedOnUntrustedBackupPointer(t *testing.T) {
	o := optionsFixture(t)
	if err := os.MkdirAll(o.Input.State, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(o.Input.State, "sync-pending.json"), []byte(`{"ID":"../outside","Backup":"/outside"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := PendingRecovery(o.Input.State); err == nil {
		t.Fatal("accepted untrusted pending pointer")
	}
}
