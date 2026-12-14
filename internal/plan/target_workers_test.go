package plan

import (
	"errors"
	"reflect"
	"runtime"
	"sync"
	"testing"
)

func TestTargetWorkersPreflightBeforeDispatch(t *testing.T) {
	started := false
	targets := []TargetTask{{Target: "alpha", Operations: []func() error{func() error { started = true; return nil }}}, {Target: "beta", Operations: []func() error{nil}}}
	if _, err := RunTargetWorkers(targets, 2); err == nil || started {
		t.Fatalf("nil operation was not blocked before dispatch: %v", err)
	}
	if _, err := RunTargetWorkers([]TargetTask{{Target: "alpha"}, {Target: "alpha"}}, 1); err == nil {
		t.Fatal("duplicate target accepted")
	}
	if _, err := RunTargetWorkers(nil, 0); err == nil {
		t.Fatal("invalid worker limit accepted")
	}
}

func TestTargetWorkersOverlapAndPreservePerTargetOrder(t *testing.T) {
	entered := make(chan string, 2)
	release := make(chan struct{})
	var mu sync.Mutex
	sequence := []string{}
	record := func(value string) { mu.Lock(); sequence = append(sequence, value); mu.Unlock() }
	targets := []TargetTask{
		{Target: "beta", Operations: []func() error{func() error { entered <- "beta"; <-release; record("beta-1"); return nil }}},
		{Target: "alpha", Operations: []func() error{func() error { entered <- "alpha"; <-release; record("alpha-1"); return nil }, func() error { record("alpha-2"); return nil }}},
		{Target: "empty"},
	}
	done := make(chan []TargetOutcome, 1)
	go func() { result, _ := RunTargetWorkers(targets, 2); done <- result }()
	<-entered
	<-entered
	close(release)
	result := <-done
	if len(result) != 3 || result[0].Target != "alpha" || result[0].Status != "complete" || result[1].Target != "beta" || result[1].Status != "complete" || result[2].Status != "no_op" {
		t.Fatalf("outcomes %+v", result)
	}
	alpha := []string{}
	for _, item := range sequence {
		if item == "alpha-1" || item == "alpha-2" {
			alpha = append(alpha, item)
		}
	}
	if !reflect.DeepEqual(alpha, []string{"alpha-1", "alpha-2"}) {
		t.Fatalf("target operation order %v", sequence)
	}
}

func TestTargetWorkersReportFailureAndNoLaterDispatch(t *testing.T) {
	failure := errors.New("fixture")
	targets := []TargetTask{
		{Target: "zeta", Operations: []func() error{func() error { return nil }}},
		{Target: "alpha", Operations: []func() error{func() error { return nil }, func() error { return failure }, func() error { t.Error("operation after failure"); return nil }}},
		{Target: "empty"},
	}
	result, err := RunTargetWorkers(targets, 1)
	if err != nil || len(result) != 3 || result[0].Status != "failed" || result[0].CompletedOperations != 1 || result[0].FailedOperation != 1 || !errors.Is(result[0].Err, failure) || result[1].Status != "no_op" || result[2].Status != "not_started" {
		t.Fatalf("outcomes %+v: %v", result, err)
	}
}

func TestTargetWorkersStopBetweenOperationsAfterOtherFailure(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	failureObserved := make(chan struct{})
	finished := make(chan []TargetOutcome, 1)
	targets := []TargetTask{
		{Target: "alpha", Operations: []func() error{func() error { close(entered); <-release; return nil }, func() error { t.Error("dependent operation started after failure"); return nil }}},
		{Target: "beta", Operations: []func() error{func() error { <-entered; return errors.New("fixture failure") }}},
	}
	go func() {
		outcomes, _ := runTargetWorkers(targets, 2, func() { close(failureObserved) })
		finished <- outcomes
	}()
	<-failureObserved
	select {
	case <-finished:
		t.Fatal("in-flight operation was not allowed to settle")
	default:
	}
	close(release)
	result := <-finished
	if len(result) != 2 || result[0].Status != "interrupted" || result[0].CompletedOperations != 1 || result[0].FailedOperation != -1 || result[1].Status != "failed" || result[1].FailedOperation != 0 {
		t.Fatalf("outcomes %+v", result)
	}
}

func TestTargetWorkersReportAbnormalExit(t *testing.T) {
	result, err := RunTargetWorkers([]TargetTask{{Target: "alpha", Operations: []func() error{func() error { runtime.Goexit(); return nil }}}, {Target: "beta", Operations: []func() error{func() error { return nil }}}}, 1)
	if err != nil || len(result) != 2 || result[0].Status != "failed" || result[0].FailedOperation != 0 || result[0].Err == nil || result[1].Status != "not_started" {
		t.Fatalf("outcomes %+v: %v", result, err)
	}
}

func TestTargetWorkersReportPanics(t *testing.T) {
	result, err := RunTargetWorkers([]TargetTask{{Target: "alpha", Operations: []func() error{func() error { panic("fixture") }}}}, 1)
	if err != nil || len(result) != 1 || result[0].Status != "failed" || result[0].FailedOperation != 0 || result[0].Err == nil {
		t.Fatalf("outcomes %+v: %v", result, err)
	}
}
