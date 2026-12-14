package state

import (
	"os"
	"testing"
)

func TestAtomicJournalWriterRemainsGated(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	writer, err := OpenAtomicJournalWriter(root, nil)
	if err == nil || writer != nil {
		t.Fatal("production journal writer unexpectedly enabled")
	}
	if err := (&AtomicJournalWriter{}).Persist(Journal{}); err == nil {
		t.Fatal("zero-value writer unexpectedly enabled")
	}
}
