// Package syncer implements one-way synchronization for trusted local roots.
package syncer

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/state"
)

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func token() string             { var id [16]byte; rand.Read(id[:]); return hex.EncodeToString(id[:]) }

// Do not accept a symlink, junction or non-directory as a target parent.
// macOS system aliases are resolved once at the filesystem boundary.
func directory(path string, create bool) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("expected clean absolute directory: %q", path)
	}
	parent := filepath.Dir(path)
	if parent == path {
		return nil
	}
	if runtime.GOOS == "darwin" && (path == "/tmp" || path == "/var" || path == "/etc") {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil && resolved == "/private"+path {
			return nil
		}
	}
	if err := directory(parent, create); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if !create {
			return nil
		}
		if err = os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		info, err = os.Lstat(path)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || reparse(info) {
		return fmt.Errorf("unsafe directory %s", path)
	}
	return nil
}

func observe(path string, copyTree bool) (plan.ObservedOutput, error) {
	return observeLimit(path, copyTree, 8<<20)
}

func observeLimit(path string, copyTree bool, limit int64) (plan.ObservedOutput, error) {
	var result plan.ObservedOutput
	dir := filepath.Dir(path)
	if err := directory(dir, false); err != nil {
		return result, err
	}
	root, err := securefs.OpenRoot(dir)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	defer root.Close()
	parent, err := securefs.OpenParentNoFollow(root, filepath.Base(path))
	if err != nil {
		return result, err
	}
	defer parent.Close()
	item, err := parent.ObserveBounded(limit)
	if err != nil || item.Kind == "absent" {
		return result, err
	}
	entry := state.OwnedEntry{Destination: path, Kind: item.Kind, Identity: item.Identity, Target: item.LinkTarget, ContentSHA256: item.ContentSHA256}
	if copyTree && item.Kind == "directory" {
		entry.Kind = "copy"
		entry.ContentSHA256, err = skillcopy.Digest(path)
		if err != nil {
			return result, err
		}
	}
	if item.Kind == "file" && item.HardLinkCount != 1 {
		return result, fmt.Errorf("not a single-link file: %s", path)
	}
	return plan.ObservedOutput{Exists: true, Object: entry}, nil
}

func readFile(path string) ([]byte, error) {
	root, err := securefs.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	p, err := securefs.OpenParentNoFollow(root, filepath.Base(path))
	if err != nil {
		return nil, err
	}
	defer p.Close()
	return p.ReadRegular(8 << 20)
}

// checkpoint marks each place where a killed process leaves a different state.
// Only tests replace it.
var checkpoint = func() {}

// flush waits until the data is on the disk. Only tests replace it.
var flush = (*os.File).Sync

// exclusive moves an object to a name that must not exist yet.
func exclusive(from, to string) error {
	checkpoint()
	err := moveExclusive(from, to)
	checkpoint()
	return err
}

func writeNew(path string, data []byte) error {
	checkpoint()
	f, err := securefs.CreatePrivate(path)
	if err != nil {
		return err
	}
	checkpoint()
	if _, err = f.Write(data); err == nil {
		err = flush(f)
	}
	checkpoint()
	return errors.Join(err, f.Close())
}

// Publish only new files or an exact prior state file. Stage beside the leaf.
func writeState(path string, data []byte, prior plan.ObservedOutput) error {
	if len(data) > 8<<20 {
		return fmt.Errorf("state exceeds read limit")
	}
	stage := filepath.Join(filepath.Dir(path), ".hs-"+token())
	if err := writeNew(stage, data); err != nil {
		return err
	}
	now, err := observe(path, false)
	if err != nil {
		return err
	}
	if now != prior || now.Exists && now.Object.Kind != "file" {
		return fmt.Errorf("state changed: %s", path)
	}
	if now.Exists {
		err = os.Rename(stage, path)
		checkpoint()
	} else {
		err = exclusive(stage, path)
	}
	if err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

var ErrInterruptedSync = errors.New("interrupted sync")

func checkPending(root *os.Root) error {
	j, err := state.ReadJournal(root)
	if err != nil {
		return err
	}
	if j != nil {
		return fmt.Errorf("experimental journal present; inspect it before syncing")
	}
	if _, err := root.Lstat("sync-pending.json"); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: inspect %s and its backup before retrying", ErrInterruptedSync, filepath.Join(root.Name(), "sync-pending.json"))
	}
	return nil
}

func withLock(dir string, fn func(*os.Root, *state.MutationLock) error) (err error) {
	if err = directory(filepath.Dir(dir), true); err != nil {
		return err
	}
	if err = securefs.MkdirPrivate(dir); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err = directory(dir, false); err != nil {
		return err
	}
	root, err := securefs.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err = securefs.CheckStateRoot(root); err != nil {
		return err
	}
	lock, err := state.LockMutations(root)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lock.Close()) }()
	if err = lock.Revalidate(root); err != nil {
		return err
	}
	if err = checkPending(root); err != nil {
		return err
	}
	return fn(root, lock)
}

func SetSource(dir string, pref state.Preference) error {
	return setPreference(dir, pref, nil)
}

// SetSourceIfCurrent prevents an open prompt from replacing a concurrent choice.
func SetSourceIfCurrent(dir string, pref, expected state.Preference) error {
	return setPreference(dir, pref, &expected)
}

func setPreference(dir string, pref state.Preference, expected *state.Preference) error {
	data, err := state.EncodePreference(pref)
	if err != nil {
		return err
	}
	return withLock(dir, func(root *os.Root, lock *state.MutationLock) error {
		path := filepath.Join(dir, "preference.json")
		before, err := observe(path, false)
		if err != nil {
			return err
		}
		latest, err := state.ReadPreference(dir)
		if err != nil {
			return err
		}
		if expected != nil && latest != *expected {
			return fmt.Errorf("another session changed the default; retry")
		}
		if before.Object.ContentSHA256 == digest(data) {
			return nil
		}
		return writeState(path, data, before)
	})
}

func key(path string) string {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(path)
	}
	return path
}

// ResetSource removes only the validated preference, never sync ownership.
func ResetSource(dir string) error {
	pref, err := state.ReadPreference(dir)
	if err != nil || pref.Source == "" {
		return err
	}
	return withLock(dir, func(root *os.Root, lock *state.MutationLock) error {
		current, err := state.ReadPreference(dir)
		if err != nil {
			return err
		}
		if current != pref {
			return fmt.Errorf("preference changed; retry reset")
		}
		if err := lock.Revalidate(root); err != nil {
			return err
		}
		if err := root.Remove("preference.json"); err != nil {
			return err
		}
		return syncDir(dir)
	})
}
