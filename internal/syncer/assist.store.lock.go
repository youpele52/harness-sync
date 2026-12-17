package syncer

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"harness-sync/internal/state"
)

const assistLockWait = 5 * time.Second

func lockAssist(store *os.Root, create bool) (*state.MutationLock, error) {
	deadline := time.Now().Add(assistLockWait)
	wait := 5 * time.Millisecond
	for {
		lock, err := tryLockAssist(store, create)
		if err == nil || !retryAssistLock(err) || time.Now().Add(wait).After(deadline) {
			return lock, err
		}
		time.Sleep(wait)
		wait = min(wait*2, 100*time.Millisecond)
	}
}

func tryLockAssist(store *os.Root, create bool) (*state.MutationLock, error) {
	if !create {
		if _, err := store.Lstat("mutation.lock"); err != nil {
			return nil, fmt.Errorf("assistance store has no trusted lock: %w", err)
		}
	}
	lock, err := state.LockMutations(store)
	if err != nil {
		return nil, err
	}
	if err := lock.Revalidate(store); err != nil {
		_ = lock.Close()
		return nil, err
	}
	return lock, nil
}

func retryAssistLock(err error) bool {
	return errors.Is(err, os.ErrExist) || strings.Contains(err.Error(), "mutation lock unavailable")
}
