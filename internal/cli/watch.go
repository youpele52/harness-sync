package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"

	"harness-sync/internal/inspection"
	"harness-sync/internal/model"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

type watchScope struct {
	flags      syncFlags
	pref       state.Preference
	targets    []inspection.Target
	identities map[string]string
	skills     string
	warnings   []string // selection warnings for the first report
}

func watchCommand(args []string, out, stderr io.Writer) int {
	var f syncFlags
	f.workers = 4
	fs := flag.NewFlagSet("watch", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		printOptions(fs, "Usage: hs watch [--dry-run | --status] [options]\nApplies an initial sync and source edits until interrupted.")
	}
	f.scopeFlags(fs)
	fs.BoolVar(&f.machine, "json", false, "stream JSON events")
	fs.BoolVar(&f.status, "status", false, "read the applying watcher's last heartbeat")
	fs.BoolVar(&f.dry, "dry-run", false, "monitor without writing")
	fs.BoolVar(&f.copy, "copy-skills", false, "use copies for new skills")
	fs.BoolVar(&f.verbose, "verbose", false, "include every operation")
	if code, done := parseOptions(fs, args, out); done {
		return code
	}
	if f.status {
		invalid := false
		fs.Visit(func(opt *flag.Flag) {
			switch opt.Name {
			case "status", "json", "state-dir":
			default:
				invalid = true
			}
		})
		if invalid {
			fs.Usage()
			return 2
		}
	}
	dir, err := preferenceDir(f.state)
	if err == nil && f.status {
		status, e := syncer.ReadWatchStatus(dir)
		if e == nil {
			if f.machine {
				e = json.NewEncoder(out).Encode(status)
			} else {
				o := newOutput(out)
				style := info
				if status.Exit != 0 || status.Error != "" {
					style = failure
				}
				o.heading("Watch", status.Status, style)
				if status.Source != "" {
					o.watchScope(status)
					o.reportField("Last update", status.Updated.Format(time.RFC3339))
					if !status.LastSuccess.IsZero() {
						o.reportField("Last success", status.LastSuccess.Format(time.RFC3339))
					}
				}
				if status.Error != "" {
					o.styled(failure, "Error: %s", status.Error)
				}
				e = o.flush(out)
			}
			if e == nil {
				return status.Exit
			}
		}
		err = e
	} else if err == nil {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		err = runWatch(ctx, dir, f, out)
	}
	if err != nil {
		var reported watchIncident
		if !errors.As(err, &reported) {
			w := stderr
			if f.machine {
				w = out
			}
			_ = watchFailure(w, f, syncer.WatchStatus{Version: 1, Command: "watch", Status: "stopped", Error: err.Error(), Exit: 3, Source: f.source, Targets: f.targets}, err)
		}
		return 3
	}
	return 0
}

func (o *output) watchScope(s syncer.WatchStatus) {
	if s.Source != "" {
		o.reportField("Source", harnessName(s.Source))
	}
	if o.rich {
		if len(s.Targets) > 0 {
			o.row("Targets", harnessLabels(s.Targets))
		}
	} else {
		o.line("Targets: %s", strings.Join(s.Targets, ", "))
	}
}

func pinWatch(dir string, f syncFlags) (*watchScope, error) {
	pref, err := state.ReadPreference(dir)
	if err != nil {
		return nil, err
	}
	source, err := state.ResolveSource(pref, f.source)
	if err != nil {
		return nil, err
	}
	targets, warnings, err := f.selectTargets(source)
	if err != nil {
		return nil, err
	}
	if source != pref.Source && pref.Source != "" {
		for i, t := range targets {
			if t.Name == pref.Source {
				if len(f.targets)+len(f.named) > 0 {
					return nil, fmt.Errorf("saved default is protected")
				}
				targets = append(targets[:i], targets[i+1:]...)
				break
			}
		}
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("no destinations; specify --target")
	}
	f.source = source
	f.state = dir
	f.targetRoot = ""
	f.targets = nil
	f.named = rootOverrides{}
	for _, t := range targets {
		f.targets = append(f.targets, t.Name)
		f.named[t.Name] = t.Root
	}
	w := &watchScope{flags: f, pref: pref, targets: targets, identities: map[string]string{}, warnings: warnings}
	w.flags.guard = w.guard
	return w, nil
}

func (w *watchScope) guard(q inspection.Request) error {
	pref, err := state.ReadPreference(w.flags.state)
	if err != nil || pref != w.pref || !reflect.DeepEqual(q.Targets, w.targets) {
		return fmt.Errorf("watch scope changed; restart after review")
	}
	for _, issue := range q.Issues {
		return fmt.Errorf("invalid source %s: %s", issue.Path, issue.Reason)
	}
	if w.skills != "" && w.skills != q.Skills {
		return fmt.Errorf("skill root changed")
	}
	w.skills = q.Skills
	paths := []string{q.Roots[0]}
	for _, t := range q.Targets {
		paths = append(paths, t.Root)
		if t.Name == "codex" {
			skills, _, _, err := inspection.OutputPaths(t)
			if err != nil {
				return err
			}
			paths = append(paths, skills)
		}
	}
	paths = append(paths, q.Skills, filepath.Join(q.Roots[0], model.AgentDir(q.Source)))
	for _, path := range paths {
		root, err := securefs.OpenRoot(path)
		if errors.Is(err, os.ErrNotExist) && path != q.Roots[0] && w.identities[path] == "" {
			continue
		}
		if err != nil {
			return err
		}
		id, err := securefs.RootIdentity(root)
		root.Close()
		if err != nil {
			return err
		}
		if old := w.identities[path]; old != "" && old != id {
			return fmt.Errorf("watch root replaced: %s", path)
		}
		w.identities[path] = id
	}
	return nil
}

func runWatch(ctx context.Context, dir string, f syncFlags, out io.Writer) (result error) {
	if !f.machine {
		f.cleanup = &cleanupScope{}
	}
	w, err := pinWatch(dir, f)
	if err != nil {
		return err
	}
	first := w.flags
	first.dry = true
	first.projection = &syncer.Projection{}
	r, err := first.run()
	if err != nil {
		return err
	}
	if r.Exit != 0 {
		r.Warnings = append(w.warnings, r.Warnings...)
		_ = watchReport(out, f, r)
		return blockedWatch("initial preview blocked; inspect hs diff")
	}
	source := first.projection.Input.Roots[0]
	w.flags.root = source
	events, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer events.Close()
	if err = w.subscribe(events); err != nil {
		return err
	}
	status := syncer.WatchStatus{Version: 1, Command: "watch", Status: "watching", Source: w.flags.source, Targets: r.Targets}
	var lease *syncer.WatchLease
	if !f.dry {
		lease, err = syncer.AcquireWatch(dir)
		if err != nil {
			return err
		}
		defer func() { result = errors.Join(result, lease.Close()) }()
		if err = lease.Publish(status); err != nil {
			return err
		}
	}
	if !f.machine {
		o := newOutput(out)
		mode := "Apply"
		if f.dry {
			mode = "Preview only"
		}
		o.heading("Watch", mode, info)
		if o.rich {
			o.watchScope(status)
			o.line("Ctrl+C to stop")
		} else {
			o.line("%s → %s  (Ctrl+C to stop)", harnessName(status.Source), strings.Join(status.Targets, ", "))
		}
		if err = o.flush(out); err != nil {
			return err
		}
	}
	reconcile := func() error {
		if err := w.guard(first.projection.Input); err != nil {
			return err
		}
		if err := w.subscribe(events); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return nil
		}
		report, err := w.flags.run()
		if err != nil {
			if check := w.guard(first.projection.Input); check != nil {
				return check
			}
			status.Status = "paused"
			status.Error = err.Error()
			status.Exit = 3
			if lease != nil {
				if e := lease.Publish(status); e != nil {
					return e
				}
			}
			return watchFailure(out, f, status, err)
		}
		status.Status = "watching"
		status.Error = ""
		status.Exit = 0
		report.Warnings = append(w.warnings, report.Warnings...)
		w.warnings = nil
		if err = watchReport(out, f, report); err != nil {
			return err
		}
		if report.Exit != 0 {
			return blockedWatch(report.Status)
		}
		if err = w.guard(first.projection.Input); err != nil {
			return err
		}
		status.LastSuccess = time.Now().UTC()
		if lease != nil {
			return lease.Publish(status)
		}
		return nil
	}
	if err = reconcile(); err != nil {
		return err
	}
	heartbeat := time.NewTicker(30 * time.Second)
	defer heartbeat.Stop()
	var quiet, maxDelay *time.Timer
	var trigger, deadline <-chan time.Time
	defer func() {
		if quiet != nil {
			quiet.Stop()
			maxDelay.Stop()
		}
	}()
	for {
		ready := false
		select {
		case <-ctx.Done():
			return nil
		case <-heartbeat.C:
			if err = w.guard(first.projection.Input); err != nil {
				return err
			}
			if lease != nil {
				if err = lease.Publish(status); err != nil {
					return err
				}
			}
			continue
		case e, ok := <-events.Events:
			if !ok {
				return fmt.Errorf("event stream closed")
			}
			if !w.relevant(e.Name) {
				continue
			}
		case fault, ok := <-events.Errors:
			if !ok {
				return fmt.Errorf("watcher closed")
			}
			if !errors.Is(fault, fsnotify.ErrEventOverflow) {
				return fault
			}
		case <-trigger:
			ready = true
		case <-deadline:
			ready = true
		}
		if ready {
			quiet.Stop()
			maxDelay.Stop()
			trigger = nil
			deadline = nil
			if err = reconcile(); err != nil {
				return err
			}
			continue
		}
		if trigger == nil {
			quiet = time.NewTimer(500 * time.Millisecond)
			maxDelay = time.NewTimer(5 * time.Second)
			trigger = quiet.C
			deadline = maxDelay.C
		} else {
			quiet.Reset(500 * time.Millisecond)
		}
	}
}
