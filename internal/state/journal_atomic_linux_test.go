//go:build linux

package state

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"golang.org/x/sys/unix"
)

func TestAtomicInitialJournalLinuxFixture(t *testing.T) {
	base := t.TempDir()
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	lock, err := LockMutations(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	journal := fixtureInitialJournal(base)
	if err := createAtomicInitialJournalLinux(root, lock, journal); err != nil {
		if errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EPERM) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) {
			t.Skipf("unnamed descriptor publication unavailable: %v", err)
		}
		t.Fatal(err)
	}
	actual, err := ReadJournal(root)
	if err != nil || actual == nil || !reflect.DeepEqual(*actual, journal) {
		t.Fatalf("journal %+v: %v", actual, err)
	}
	if err := createAtomicInitialJournalLinux(root, lock, journal); !errors.Is(err, unix.EEXIST) {
		t.Fatalf("existing journal did not conflict: %v", err)
	}
}

func TestAtomicInitialJournalLinuxProcFallbackFixture(t *testing.T) {
	base := t.TempDir()
	directory, err := os.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	fd, err := unix.Openat(int(directory.Fd()), ".", unix.O_TMPFILE|unix.O_RDWR|unix.O_CLOEXEC, 0600)
	if err != nil {
		if errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) {
			t.Skipf("unnamed staging unavailable: %v", err)
		}
		t.Fatal(err)
	}
	file := os.NewFile(uintptr(fd), "anonymous")
	defer file.Close()
	if _, err := file.Write([]byte("fixture")); err != nil {
		t.Fatal(err)
	}
	if err := linkAnonymousJournalViaProcLinux(fd, int(directory.Fd()), "pending.json"); err != nil {
		if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.EPERM) || errors.Is(err, unix.EOPNOTSUPP) {
			t.Skipf("proc descriptor linking unavailable: %v", err)
		}
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(base, "pending.json")); err != nil || string(data) != "fixture" {
		t.Fatalf("linked fixture %q: %v", data, err)
	}
	if err := linkAnonymousJournalViaProcLinux(fd, int(directory.Fd()), "pending.json"); !errors.Is(err, unix.EEXIST) {
		t.Fatalf("existing destination was not protected: %v", err)
	}
}

func TestAtomicInitialJournalLinuxPreservesForeignFixture(t *testing.T) {
	base := t.TempDir()
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	lock, err := LockMutations(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	path := filepath.Join(base, "pending.json")
	if err := os.WriteFile(path, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := createAtomicInitialJournalLinux(root, lock, fixtureInitialJournal(base)); err == nil {
		t.Fatal("foreign journal overwritten")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "foreign" {
		t.Fatalf("foreign journal changed: %v", err)
	}
}
