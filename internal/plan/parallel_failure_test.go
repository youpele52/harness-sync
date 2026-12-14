package plan

import (
	"errors"
	"testing"
)

func TestNoOpSchedulesNothing(t *testing.T) {
	called := false
	result, err := runIndependent(nil, 3, func() { called = true })
	if err != nil || len(result) != 0 || called {
		t.Fatalf("no-op result %+v, callback %v, error %v", result, called, err)
	}
}

func TestConcurrentFailureStopsNewWorkAndSettlesInFlight(t *testing.T) {
	started := make(chan int, 2)
	fail := make(chan struct{})
	release := make(chan struct{})
	failureObserved := make(chan struct{})
	failure := errors.New("fixture failure")
	tasks := []func() error{
		func() error { started <- 0; <-fail; return failure },
		func() error { started <- 1; <-release; return nil },
		func() error { return nil },
	}
	done := make(chan []Outcome, 1)
	go func() {
		result, _ := runIndependent(tasks, 2, func() { close(failureObserved) })
		done <- result
	}()
	<-started
	<-started
	close(fail)
	<-failureObserved
	close(release)
	result := <-done
	if !result[0].Started || !errors.Is(result[0].Err, failure) || !result[1].Started || result[1].Err != nil || result[2].Started {
		t.Fatalf("outcomes: %+v", result)
	}
}
