package syncer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

func watchActive(stateDir string) bool {
	path := filepath.Join(stateDir, "watch-active.json")
	_, err := os.Lstat(path)
	return err == nil || !errors.Is(err, os.ErrNotExist)
}

func UndoLatest(stateDir, id string) error {
	return withRecoveryLock(stateDir, func(root *os.Root, lock *state.MutationLock) error {
		if watchActive(stateDir) {
			return fmt.Errorf("stop watch mode before rollback: %s", filepath.Join(stateDir, "watch-active.json"))
		}
		if _, err := root.Lstat("sync-pending.json"); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("pending recovery must be handled first")
		}
		runs, err := ListRecovery(stateDir)
		if err != nil {
			return err
		}
		if len(runs) == 0 || runs[0].Receipt.ID != id {
			return fmt.Errorf("rollback may target only the latest run; do not skip newer evidence")
		}
		run, err := readRecoveryRun(stateDir, id)
		if err != nil {
			return err
		}
		if run.Outcome != "committed" || run.Eligibility != "eligible" || run.Receipt.Type == "rollback" {
			return fmt.Errorf("latest receipt is not a verified undo point: %s", run.Reason)
		}
		if ok, err := manifestCommitted(root, id); err != nil || !ok {
			return fmt.Errorf("live manifest no longer matches the selected run")
		}
		if err := checkCommitted(root, run); err != nil {
			return err
		}
		return undoAndRecord(stateDir, root, lock, run)
	})
}

func RecoverPending(stateDir string, reviewed RecoveryRun) error {
	return withRecoveryLock(stateDir, func(root *os.Root, lock *state.MutationLock) error {
		if watchActive(stateDir) {
			return fmt.Errorf("stop watch mode before recovery: %s", filepath.Join(stateDir, "watch-active.json"))
		}
		run, err := PendingRecovery(stateDir)
		if err != nil {
			return err
		}
		if run == nil {
			return nil
		}
		if !reflect.DeepEqual(*run, reviewed) {
			return fmt.Errorf("pending recovery changed after preview; inspect again")
		}
		if err = run.guards.verify(); err != nil {
			return err
		}
		if manifestRestored(stateDir, *run) {
			return finishRestored(stateDir, run.Receipt.ID)
		}
		committed, commitErr := manifestCommitted(root, run.Receipt.ID)
		if commitErr != nil {
			return commitErr
		}
		if committed {
			if err = recordManifestPostimage(stateDir, run.Receipt.ID); err != nil {
				return err
			}
			if err = recordReceiptEvent(stateDir, run.Receipt.ID, ReceiptEvent{State: "outcome", Detail: "committed"}); err != nil {
				return err
			}
			if err = run.guards.verify(); err != nil {
				return err
			}
			return clearPendingForRun(stateDir, run)
		}
		if run.Outcome == "committed" {
			return fmt.Errorf("receipt says committed but live manifest generation differs")
		}
		return recoverPendingRun(stateDir, root, lock, *run)
	})
}

func withRecoveryLock(dir string, fn func(*os.Root, *state.MutationLock) error) error {
	if err := directory(filepath.Dir(dir), true); err != nil {
		return err
	}
	if err := securefs.MkdirPrivate(dir); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := directory(dir, false); err != nil {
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
	defer func() { _ = lock.Close() }()
	if err = lock.Revalidate(root); err != nil {
		return err
	}
	if j, err := state.ReadJournal(root); err != nil || j != nil {
		return fmt.Errorf("experimental journal present or unreadable; inspect before recovery")
	}
	return fn(root, lock)
}
