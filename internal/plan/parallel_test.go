package plan

import (
	"errors"
	"sync/atomic"
	"testing"
)

func TestIndependentTasksOverlap(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	tasks := []func() error{
		func() error { entered <- struct{}{}; <-release; return nil },
		func() error { entered <- struct{}{}; <-release; return nil },
	}
	done := make(chan []Outcome, 1)
	go func() { result, _ := RunIndependent(tasks, 2); done <- result }()
	<-entered
	<-entered
	close(release)
	result := <-done
	for _, outcome := range result {
		if !outcome.Started || outcome.Err != nil {
			t.Fatalf("outcomes: %+v", result)
		}
	}
}

func TestIndependentFailureStopsScheduling(t *testing.T) {
	failure := errors.New("fixture failure")
	var count atomic.Int32
	tasks := []func() error{func() error { count.Add(1); return failure }, func() error { count.Add(1); return nil }}
	result, err := RunIndependent(tasks, 1)
	if err != nil || count.Load() != 1 || !result[0].Started || !errors.Is(result[0].Err, failure) || result[1].Started {
		t.Fatalf("result %+v, count %d, error %v", result, count.Load(), err)
	}
	if _, err := RunIndependent(nil, 0); err == nil {
		t.Fatal("accepted zero workers")
	}
}

func TestIndependentWorkerBound(t *testing.T) {
	var active, maximum atomic.Int32
	tasks := make([]func() error, 100)
	for i := range tasks {
		tasks[i] = func() error {
			n := active.Add(1)
			for old := maximum.Load(); n > old && !maximum.CompareAndSwap(old, n); old = maximum.Load() {
			}
			active.Add(-1)
			return nil
		}
	}
	result, err := RunIndependent(tasks, 3)
	if err != nil || len(result) != len(tasks) || maximum.Load() > 3 {
		t.Fatalf("error %v, max %d", err, maximum.Load())
	}
	for _, outcome := range result {
		if !outcome.Started || outcome.Err != nil {
			t.Fatalf("outcomes: %+v", result)
		}
	}
}
