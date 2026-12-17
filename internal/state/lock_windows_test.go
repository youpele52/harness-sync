package state

import (
	"errors"
	"os"
	"testing"
)

func TestMutationLockExclusiveCreateReportsExistence(t *testing.T) {
	dir, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	first, err := openLockAt(dir, "mutation.lock", true)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := openLockAt(dir, "mutation.lock", true)
	if second != nil {
		second.Close()
		t.Fatal("exclusive create reopened an existing lock")
	}
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected retryable create collision, got %v", err)
	}
}
