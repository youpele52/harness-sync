package syncer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

type WatchStatus struct {
	Version     int       `json:"format_version"`
	Command     string    `json:"command"`
	Status      string    `json:"status"`
	Source      string    `json:"source,omitempty"`
	Targets     []string  `json:"targets,omitempty"`
	Updated     time.Time `json:"updated"`
	LastSuccess time.Time `json:"last_success"`
	Error       string    `json:"error,omitempty"`
	Session     string    `json:"session,omitempty"`
	Exit        int       `json:"exit_code"`
}

type WatchLease struct {
	root    *os.Root
	lock    *state.MutationLock
	path    string
	session string
	prior   plan.ObservedOutput
}

func AcquireWatch(dir string) (*WatchLease, error) {
	var lease *WatchLease
	err := withLock(dir, func(_ *os.Root, _ *state.MutationLock) error {
		sub := filepath.Join(dir, "watch")
		if err := securefs.MkdirPrivate(sub); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		root, err := securefs.OpenRoot(sub)
		if err != nil {
			return err
		}
		if err := securefs.CheckStateRoot(root); err != nil {
			root.Close()
			return err
		}
		lock, err := state.LockMutations(root)
		if err != nil {
			root.Close()
			return fmt.Errorf("watch lease unavailable: %w", err)
		}
		path := filepath.Join(dir, "watch-active.json")
		prior, err := observe(path, false)
		if prior.Exists && err == nil {
			_, err = ReadWatchStatus(dir)
		}
		if err != nil {
			lock.Close()
			root.Close()
			return fmt.Errorf("existing watch record; check hs watch --status before restarting")
		}
		lease = &WatchLease{root: root, lock: lock, path: path, session: token(), prior: prior}
		return nil
	})
	return lease, err
}

func (l *WatchLease) Publish(status WatchStatus) error {
	if err := l.lock.Revalidate(l.root); err != nil {
		return err
	}
	status.Session = l.session
	status.Updated = time.Now().UTC()
	data, err := json.Marshal(status)
	if err != nil {
		return err
	}
	// The heartbeat is disposable, not a transaction. Never accumulate one backup per tick.
	stage := filepath.Join(l.root.Name(), ".hs-"+token())
	if err = writeNew(stage, data); err != nil {
		return err
	}
	current, err := observe(l.path, false)
	if err != nil || current != l.prior {
		return fmt.Errorf("watch lease changed")
	}
	if l.prior.Exists {
		err = os.Rename(stage, l.path)
	} else {
		err = exclusive(stage, l.path)
	}
	if err != nil {
		return err
	}
	next, err := observe(l.path, false)
	if err != nil || next.Object.ContentSHA256 != digest(data) {
		return fmt.Errorf("watch status changed")
	}
	l.prior = next
	return nil
}

func (l *WatchLease) Close() error {
	defer l.root.Close()
	defer l.lock.Close()
	if err := l.lock.Revalidate(l.root); err != nil {
		return err
	}
	got, err := observe(l.path, false)
	if err != nil || got != l.prior {
		return fmt.Errorf("watch status changed; preserve it for inspection")
	}
	if got.Exists {
		return os.Remove(l.path)
	}
	return nil
}

func ReadWatchStatus(dir string) (WatchStatus, error) {
	result := WatchStatus{Version: 1, Command: "watch", Status: "stopped"}
	path := filepath.Join(dir, "watch-active.json")
	item, err := observe(path, false)
	if err != nil || !item.Exists {
		return result, err
	}
	data, err := readFile(path)
	if err != nil || digest(data) != item.Object.ContentSHA256 || json.Unmarshal(data, &result) != nil || result.Version != 1 || result.Session == "" {
		return result, fmt.Errorf("invalid watch state")
	}
	if time.Since(result.Updated) > 90*time.Second {
		result.Status = "unresponsive"
		result.Exit = 3
	}
	return result, nil
}
