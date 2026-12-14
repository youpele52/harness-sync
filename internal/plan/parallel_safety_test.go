package plan

import (
	"runtime"
	"strings"
	"testing"
)

func TestRunIndependentRejectsNilBeforeStartingAnyTask(t *testing.T) {
	started := false
	outcomes, err := RunIndependent([]func() error{func() error { started = true; return nil }, nil}, 1)
	if err == nil || started || outcomes != nil {
		t.Fatalf("outcomes %+v, started %v, err %v", outcomes, started, err)
	}
}

func TestPanicStopsDispatchWhileInflightWorkerSettles(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	failure := make(chan struct{})
	finished := make(chan []Outcome, 1)
	tasks := []func() error{
		func() error { close(entered); <-release; return nil },
		func() error { <-entered; panic("fixture") },
		func() error { return nil },
	}
	go func() { outcomes, _ := runIndependent(tasks, 2, func() { close(failure) }); finished <- outcomes }()
	<-failure
	select {
	case <-finished:
		t.Fatal("in-flight worker did not settle")
	default:
	}
	close(release)
	outcomes := <-finished
	if len(outcomes) != 3 || !outcomes[0].Started || outcomes[0].Err != nil || !outcomes[1].Started || outcomes[1].Err == nil || outcomes[2].Started {
		t.Fatalf("outcomes %+v", outcomes)
	}
}

func TestRunIndependentTreatsWorkerExitAsFailure(t *testing.T) {
	outcomes, err := RunIndependent([]func() error{func() error { runtime.Goexit(); return nil }, func() error { return nil }}, 1)
	if err != nil || len(outcomes) != 2 || !outcomes[0].Started || outcomes[0].Err == nil || !strings.Contains(outcomes[0].Err.Error(), "exited without returning") || outcomes[1].Started {
		t.Fatalf("outcomes %+v, err %v", outcomes, err)
	}
}

func TestRunIndependentTreatsNilPanicAsFailure(t *testing.T) {
	t.Setenv("GODEBUG", "panicnil=1")
	outcomes, err := RunIndependent([]func() error{func() error { panic(nil) }, func() error { return nil }}, 1)
	if err != nil || len(outcomes) != 2 || outcomes[0].Err == nil || outcomes[1].Started {
		t.Fatalf("outcomes %+v, err %v", outcomes, err)
	}
}

func TestRunIndependentTreatsPanicAsFailure(t *testing.T) {
	outcomes, err := RunIndependent([]func() error{func() error { panic("fixture") }, func() error { t.Error("task started after failure"); return nil }}, 1)
	if err != nil || len(outcomes) != 2 || !outcomes[0].Started || outcomes[0].Err == nil || !strings.Contains(outcomes[0].Err.Error(), "worker panicked") || outcomes[1].Started {
		t.Fatalf("outcomes %+v, err %v", outcomes, err)
	}
}
