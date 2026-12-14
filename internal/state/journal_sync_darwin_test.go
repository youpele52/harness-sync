//go:build darwin

package state

import (
	"os"
	"testing"
)

func TestDarwinJournalSync(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "journal")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString("journal evidence"); err != nil {
		t.Fatal(err)
	}
	if err := syncJournalFile(file); err != nil {
		t.Fatalf("full-sync journal: %v", err)
	}
}
