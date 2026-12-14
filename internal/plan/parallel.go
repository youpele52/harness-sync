package plan

import (
	"fmt"
	"sync"
)

// Outcome preserves the input order, including tasks not started after failure.
type Outcome struct {
	Started bool
	Err     error
}

// RunIndependent runs at most workers independent tasks concurrently. Once a
// failure is observed under the scheduler mutex, no new task is started; tasks
// already running settle before results are returned. Nil tasks are rejected
// before dispatch; panics and worker exits are recorded as failures. This
// scheduler does not provide preflight, persistence, locking or recovery;
// all are required before it can be used for filesystem mutations.
func RunIndependent(tasks []func() error, workers int) ([]Outcome, error) {
	return runIndependent(tasks, workers, nil)
}

func runIndependent(tasks []func() error, workers int, failureObserved func()) ([]Outcome, error) {
	if workers < 1 {
		return nil, fmt.Errorf("workers must be positive")
	}
	for i, task := range tasks {
		if task == nil {
			return nil, fmt.Errorf("task %d is nil", i)
		}
	}
	outcomes := make([]Outcome, len(tasks))
	if len(tasks) == 0 {
		return outcomes, nil
	}
	if workers > len(tasks) {
		workers = len(tasks)
	}
	var mu sync.Mutex
	var group sync.WaitGroup
	next := 0
	failed := false
	for i := 0; i < workers; i++ {
		group.Go(func() {
			active := -1
			defer func() {
				if active < 0 {
					return
				}
				mu.Lock()
				outcomes[active].Err = fmt.Errorf("worker exited without returning")
				if !failed {
					failed = true
					if failureObserved != nil {
						failureObserved()
					}
				}
				mu.Unlock()
			}()
			for {
				mu.Lock()
				if failed || next == len(tasks) {
					mu.Unlock()
					return
				}
				index := next
				next++
				outcomes[index].Started = true
				active = index
				mu.Unlock()
				err := runTask(tasks[index])
				mu.Lock()
				outcomes[index].Err = err
				active = -1
				if err != nil && !failed {
					failed = true
					if failureObserved != nil {
						failureObserved()
					}
				}
				mu.Unlock()
			}
		})
	}
	group.Wait()
	return outcomes, nil
}

func runTask(task func() error) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = fmt.Errorf("worker panicked: %v", recover())
		}
	}()
	err = task()
	completed = true
	return err
}
