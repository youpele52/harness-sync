package plan

import (
	"errors"
	"fmt"
	"sort"
	"sync/atomic"
)

// TargetTask groups dependent operations for one independently preflighted
// target. The sync coordinator remains responsible for authorization.
type TargetTask struct {
	Target     string
	Operations []func() error
}

// FailedOperation is zero-based, or -1 when no operation failed. Completed
// counts returned operations only; it is not durable completion evidence.
type TargetOutcome struct {
	Target              string
	Status              string
	CompletedOperations int
	FailedOperation     int
	Err                 error
}

// RunTargetWorkers executes each target serially in a bounded pool. A target
// failure stops new dispatch and subsequent operations after it is observed;
// already-running operations settle. Stable results include interrupted, no-op
// and undispatched targets. Callers must
// perform complete preflight, locking, journaling and authorization first.
func RunTargetWorkers(targets []TargetTask, workers int) ([]TargetOutcome, error) {
	return runTargetWorkers(targets, workers, nil)
}

var errTargetInterrupted = errors.New("target stopped after another target failed")

func runTargetWorkers(targets []TargetTask, workers int, failureObserved func()) ([]TargetOutcome, error) {
	if workers < 1 {
		return nil, fmt.Errorf("workers must be positive")
	}
	ordered := append([]TargetTask{}, targets...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Target < ordered[j].Target })
	for i, target := range ordered {
		if !portableName.MatchString(target.Target) {
			return nil, fmt.Errorf("invalid target name %q", target.Target)
		}
		if i > 0 && ordered[i-1].Target == target.Target {
			return nil, fmt.Errorf("duplicate target %q", target.Target)
		}
		for j, operation := range target.Operations {
			if operation == nil {
				return nil, fmt.Errorf("target %s operation %d is nil", target.Target, j)
			}
		}
	}
	results := make([]TargetOutcome, len(ordered))
	indices := make([]int, 0, len(ordered))
	tasks := make([]func() error, 0, len(ordered))
	var failed atomic.Bool
	for i, target := range ordered {
		results[i] = TargetOutcome{Target: target.Target, Status: "not_started", FailedOperation: -1}
		if len(target.Operations) == 0 {
			results[i].Status = "no_op"
			continue
		}
		indices = append(indices, i)
		index, operations := i, append([]func() error{}, target.Operations...)
		tasks = append(tasks, func() (err error) {
			completed := false
			defer func() {
				if !completed {
					failed.Store(true)
				}
			}()
			for n, operation := range operations {
				if failed.Load() {
					results[index].FailedOperation = -1
					completed = true
					return errTargetInterrupted
				}
				results[index].FailedOperation = n
				if err := operation(); err != nil {
					failed.Store(true)
					completed = true
					return err
				}
				results[index].CompletedOperations = n + 1
			}
			results[index].FailedOperation = -1
			completed = true
			return nil
		})
	}
	outcomes, err := runIndependent(tasks, workers, failureObserved)
	if err != nil {
		return nil, err
	}
	for n, outcome := range outcomes {
		result := &results[indices[n]]
		if !outcome.Started {
			continue
		}
		result.Err = outcome.Err
		if errors.Is(outcome.Err, errTargetInterrupted) {
			result.Status = "interrupted"
		} else if outcome.Err != nil {
			result.Status = "failed"
		} else {
			result.Status = "complete"
		}
	}
	return results, nil
}
