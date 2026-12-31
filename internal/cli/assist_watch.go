package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"harness-sync/internal/syncer"
)

type watchIncident struct{ err error }

func (e watchIncident) Error() string { return e.err.Error() }
func (e watchIncident) Unwrap() error { return e.err }

func watchAdvice(f syncFlags, r syncer.Report, cause error) *assistance {
	if r.Exit == 0 {
		return nil
	}
	a := incident("watch", "", r, cause)
	if f.dry || f.status {
		a.Effects = "read_only"
	} else {
		a.save(f.state, f.assistRoots()...)
	}
	return a
}

func watchReport(out io.Writer, f syncFlags, r syncer.Report) error {
	a := watchAdvice(f, r, nil)
	if f.machine {
		return json.NewEncoder(out).Encode(struct {
			Command string `json:"command"`
			syncer.Report
			Assistance *assistance `json:"assistance,omitempty"`
		}{"watch", r, a})
	}
	if err := printSummary(out, r, f); err != nil {
		return err
	}
	a.offer(out, nil, f.state, "", showsRecovery(r))
	return nil
}

func watchFailure(out io.Writer, f syncFlags, s syncer.WatchStatus, cause error) error {
	a := watchAdvice(f, syncer.Report{Source: s.Source, Targets: s.Targets, Exit: s.Exit}, cause)
	if f.machine {
		return json.NewEncoder(out).Encode(struct {
			syncer.WatchStatus
			Assistance *assistance `json:"assistance,omitempty"`
		}{s, a})
	}
	o := newOutput(out)
	if o.rich {
		o.heading("Watch", s.Status, failure)
		o.watchScope(s)
		o.styled(failure, "Error: %s", s.Error)
	} else {
		o.line("Watch %s: %s", s.Status, s.Error)
	}
	if s.Status == "paused" {
		o.line("Waiting for the next source edit.")
	}
	if err := o.flush(out); err != nil {
		return err
	}
	a.offer(out, nil, f.state, "", false)
	return nil
}

func blockedWatch(status string) error {
	return watchIncident{fmt.Errorf("%s; review before restarting", status)}
}
