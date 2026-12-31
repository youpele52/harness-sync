package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"harness-sync/internal/agentname"
	"harness-sync/internal/handoff"
	"harness-sync/internal/inspection"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/plan"
	"harness-sync/internal/prompt"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

type diagnosticFlags struct {
	syncFlags
	strict, deep, full, exitCode bool
	skill, agent                 string
	claudeHash, ompHash          string
}

type finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Harness  string `json:"harness,omitempty"`
	Item     string `json:"item,omitempty"`
	Path     string `json:"path,omitempty"`
	Message  string `json:"message"`
	Remedy   string `json:"remedy,omitempty"`
}
type diagnostic struct {
	Assistance *assistance   `json:"assistance,omitempty"`
	Handoff    *assistHealth `json:"handoff,omitempty"`
	syncer.Report
	Command   string       `json:"command"`
	Issues    []finding    `json:"issues"`
	Harnesses []healthRow  `json:"harnesses,omitempty"`
	Details   []fileChange `json:"details,omitempty"`
	Skills    int          `json:"skills"`
	Agents    int          `json:"agents"`
	Unchanged []string     `json:"unchanged,omitempty"`
}

func diagnosticCommand(name string, args []string, out, stderr io.Writer, ui prompt.UI) int {
	var help bool
	var f diagnosticFlags
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printOptions(fs, "Usage: hs "+name+" [options]\nRead-only. No sync is applied.") }
	f.scopeFlags(fs)
	fs.BoolVar(&f.machine, "json", false, "emit JSON")
	fs.BoolVar(&f.verbose, "verbose", false, "show all findings")
	if name != "validate" {
		fs.BoolVar(&f.copy, "copy-skills", false, "plan verified copies instead of new links")
		fs.BoolVar(&f.prepare, "prepare-pi-agents", false, "include Pi agent definitions")
		fs.BoolVar(&f.switchSource, "switch-source", false, "preview a switch of the managed source")
	}
	switch name {
	case "validate":
		fs.BoolVar(&f.strict, "strict", false, "fail on portability warnings")
	case "doctor":
		fs.BoolVar(&help, "assist", false, "review help for this health check without saving a report")
		fs.StringVar(&f.claudeHash, "claude-sha256", "", "allow local claude agents listing only for this trusted executable digest (requires --deep)")
		fs.StringVar(&f.ompHash, "omp-sha256", "", "list files in an isolated omp profile, only with this trusted executable digest (requires --deep)")
		fs.BoolVar(&f.deep, "deep", false, "include available native recognition checks and manual steps")
	case "diff":
		fs.BoolVar(&f.full, "full", false, "include private text changes and asset hashes")
		fs.BoolVar(&f.prune, "prune", false, "preview removal of verified stale items; without --target, also files left for retired harnesses")
		fs.BoolVar(&f.migrate, "migrate-python", false, "preview Python conversion")
		fs.BoolVar(&f.exitCode, "exit-code", false, "exit 3 when differences exist")
		fs.StringVar(&f.skill, "skill", "", "show only this skill")
		fs.StringVar(&f.agent, "agent", "", "show only this agent")
	}
	if code, done := parseOptions(fs, args, out); done {
		return code
	}
	if (f.claudeHash+f.ompHash != "" && !f.deep) || f.agent != "" && f.skill != "" {
		fs.Usage()
		return 2
	}
	f.dry = true
	f.workers = 4
	f.projection = &syncer.Projection{}
	if !f.machine {
		f.cleanup = &cleanupScope{}
	}
	d := diagnostic{Command: name, Issues: []finding{}, Report: syncer.Report{Mode: name, Version: 1, Status: "ok"}}
	if name == "doctor" {
		dir, e := preferenceDir(f.state)
		if e == nil {
			_, h, e := assistPreference(dir, "")
			if e == nil {
				c := assistCapability(h)
				d.Handoff = newAssistHealth(h, c)
			}
		}
	}
	if err := d.inspect(f); err != nil {
		d.problem("inspection", err.Error(), "Check your source, selected paths and state.")
		d.Status = "error"
	}
	if d.Exit != 0 && d.Status == "ok" {
		d.Status = "failed"
	}
	if help || d.Exit != 0 && d.Status != "drift" && d.Status != "planned" && d.Status != "stale" || len(d.Conflicts) > 0 {
		code := ""
		if name == "doctor" && len(d.Conflicts) == 0 {
			code = "health"
			for _, issue := range d.Issues {
				if issue.Code == "pending" {
					code = "recovery_required"
				}
			}
		}
		if name == "validate" {
			code = "invalid"
		}
		d.Assistance = incident(name, code, d.Report, nil)
	}
	var err error
	if f.machine {
		err = json.NewEncoder(out).Encode(d)
	} else {
		err = d.print(out, f)
	}
	if err != nil {
		if f.machine {
			stderr = plainLog{stderr}
		}
		message(stderr, failure, err)
		return 3
	}
	if !f.machine {
		if !help {
			ui = nil
		}
		d.Assistance.offer(out, ui, f.state, "", d.showsRecovery())
	}
	return d.Exit
}

func (d *diagnostic) problem(code, message, remedy string) {
	d.Issues = append(d.Issues, finding{Code: code, Severity: "error", Message: message, Remedy: remedy})
	d.Exit = 3
}

func (d *diagnostic) inspect(f diagnosticFlags) error {
	dir, err := preferenceDir(f.state)
	if err != nil {
		return err
	}
	if d.Command == "doctor" {
		d.health(dir, f)
	}
	pref, err := state.ReadPreference(dir)
	if err != nil {
		return err
	}
	d.Source, err = state.ResolveSource(pref, f.source)
	if err != nil {
		return err
	}
	var q inspection.Request
	if d.Command == "validate" {
		var targets []inspection.Target
		if len(f.targets) > 0 || len(f.named) > 0 || f.targetRoot != "" || f.skillRoot != "" {
			targets, _, err = f.selectTargets(d.Source)
			if err != nil {
				return err
			}
		}
		q, _, err = syncInventory(&preview{}, d.Source, inventoryOptions{Root: f.root, StateRoot: dir, Targets: targets, PreparePi: true})
		if err != nil {
			return err
		}
		for _, t := range targets {
			d.Targets = append(d.Targets, t.Name)
		}
		d.validate(q, f.strict)
	} else {
		r, err := f.run()
		if err != nil {
			return err
		}
		oldExit := d.Exit
		d.Report = r
		d.Mode = d.Command
		d.Exit = max(oldExit, r.Exit)
		q = f.projection.Input
		if d.Command == "doctor" {
			if r.Status == "planned" || r.Status == "stale" || len(r.Stale) > 0 {
				d.problem("drift", "Destination drift detected.", "Run hs diff to review.")
			}
			if len(d.Issues) > 0 && r.Status == "clean" {
				d.Status = "review"
			}
			if d.Exit != 0 && r.Status == "clean" {
				d.Status = "needs_attention"
			}
		} else {
			d.filterDiff(f)
			if f.exitCode && (len(d.Operations) > 0 || len(d.Stale) > 0 || d.SourceChanged) {
				d.Exit = 3
			}
		}
	}
	d.Skills, d.Agents = q.Counts()
	return nil
}

func (d diagnostic) showsRecovery() bool {
	if d.Command == "diff" && d.FailureCode == "recovery_required" {
		return true
	}
	for _, issue := range d.Issues {
		if issue.Code == "pending" {
			return true
		}
	}
	return false
}

func (d diagnostic) print(out io.Writer, f diagnosticFlags) error {
	o := newOutput(out)
	title := strings.ToUpper(d.Command[:1]) + d.Command[1:]
	o.heading(title, strings.ReplaceAll(d.Status, "_", " "), reportTone(d.Status))
	if d.Source != "" {
		o.reportField("Source", fmt.Sprintf("%s (%s, %s)", harnessName(d.Source), countLabel(d.Skills, "skill"), countLabel(d.Agents, "agent")))
	}
	if o.rich && len(d.Targets) > 0 && (d.Command == "validate" || d.Status == "clean" || d.Status == "error") {
		o.row("Targets", harnessLabels(d.Targets))
	}
	if h := d.Handoff; h != nil {
		label := harnessName(h.Harness)
		if label == "" {
			label = "Not configured"
		}
		o.row("Assistance", label+" · "+h.Method)
		clip := h.Clipboard
		if clip == "" {
			clip = "Unavailable"
		}
		if h.Remote && !h.Forward {
			clip += " (remote session)"
		}
		if h.Forward {
			clip += "; delivery unconfirmed"
		}
		o.row("Clipboard", clip)
		o.row("Launch surface", h.LaunchSurface)
		o.row("Draft status", h.DraftStatus)
		o.row("Fallback", h.Fallback)
		o.row("Handoff reason", h.Reason)
		o.section("Harnesses")
	}
	health := o.table(tableColumn{"Harness", 18}, tableColumn{"Selection and files", 20})
	for _, h := range d.Harnesses {
		health.pair(harnessName(h.Name), h.String())
		if f.deep && h.Native != "" && h.Native != "unverified" {
			o.line("    %s", h.Native)
		}
	}
	if d.Command == "diff" && d.Status != "error" {
		o.line("%s, %d unchanged. No files written.", countLabel(len(d.Operations), "change"), len(d.Unchanged))
		if f.full {
			o.styled(warning, "Full diff may contain private content.")
		}
	}
	if d.Command != "validate" {
		o.changes(d.Report, f.verbose)
	}
	o.conflicts(d.Conflicts, f.verbose)
	o.list("Stale at preflight", d.Stale, len(d.Stale))
	o.list("Errors", d.Errors, len(d.Errors))
	if o.rich && d.Command == "diff" && d.FailureCode == "recovery_required" {
		o.recovery(f.state)
	}
	for _, detail := range d.Details {
		o.block(bold, o.path(detail.Path))
		o.diffText(detail.Text)
	}
	o.findings(d.Issues, f)
	o.reportNotes(d.Report, f.syncFlags)
	return o.flush(out)
}

func (d *diagnostic) validate(q inspection.Request, strict bool) {
	names := q.SnapshotNames()
	if _, err := plan.SnapshotSkills(q.Skills, names); err != nil {
		d.problem("assets", err.Error(), "Check the skill tree.")
	} else {
		d.validateAssets(q, names)
	}
	for _, issue := range q.Issues {
		d.Exit = 3
		d.Issues = append(d.Issues, finding{Code: "source", Severity: "error", Path: issue.Path, Message: issue.Reason})
	}
	if text := q.SkippedCopies(); text != "" {
		d.Issues = append(d.Issues, finding{Code: "source", Severity: "info", Path: q.Source, Message: text})
	}
	warn := func(h, name, text string) {
		d.Issues = append(d.Issues, finding{Code: "portability", Severity: "warning", Harness: h, Item: name, Message: text})
		if strict {
			d.Exit = 3
		}
	}
	if len(q.Targets) == 0 {
		for _, warning := range q.RouteWarnings("") {
			warn(q.Source, "", warning)
		}
	}
	for _, target := range q.Targets {
		for _, warning := range q.RouteWarnings(target.Name) {
			warn(target.Name, "", warning)
		}
	}
	if err := q.CheckRoutes(); err != nil {
		d.problem("eligibility", err.Error(), "Review withheld definitions before syncing.")
	}
	for _, ex := range q.Portability.Excluded {
		warn(q.Source, ex.Name, ex.Reason)
	}
	for _, msg := range q.Portability.Warnings {
		warn(q.Source, "", msg)
	}
	for _, render := range q.Rendered {
		for _, a := range render.Agents {
			if err := validateRendered(render.Target, []byte(a.Content)); err != nil {
				d.problem("render", fmt.Sprintf("%s/%s: %v", render.Target, a.Name, err), "Check the original definition.")
			}
			if a.SourceName != "" {
				d.Issues = append(d.Issues, finding{Code: "renamed_agent", Severity: "info", Harness: render.Target, Item: a.SourceName, Message: renameText(q.Names.Reason(render.Target, agentname.Agent, a.SourceName), render.Target, a.SourceName, a.Name)})
			}
			for _, msg := range a.Warnings {
				if msg != "native recognition and effective permissions are not verified" {
					warn(render.Target, a.Name, msg)
				}
			}
		}
		if q.Offline(render.Target) {
			continue
		}
		for _, name := range render.Skipped {
			reason := "This agent is not synced there."
			if render.Target == "grok" {
				reason = mdsource.GrokMCPWarning
			}
			warn(render.Target, name, reason)
		}
	}
	d.validateSkillNames(q, warn)
	if d.Exit != 0 {
		d.Status = "failed"
	} else if len(d.Issues) > 0 {
		d.Status = "review"
	}
}

type assistHealth struct {
	Harness       string `json:"harness"`
	Method        string `json:"method"`
	Clipboard     string `json:"clipboard"`
	LaunchSurface string `json:"launch_surface"`
	DraftStatus   string `json:"draft_status"`
	Fallback      string `json:"fallback"`
	Reason        string `json:"reason"`
	Remote        bool   `json:"remote"`
	Forward       bool   `json:"forward"`
}

func newAssistHealth(harness string, c handoff.Capability) *assistHealth {
	surface := "none"
	if c.CanLaunch {
		surface = "local terminal (empty launch)"
		if c.Harness == "devin-local" {
			surface = terminalName(c.Harness) + " (empty launch)"
		}
	} else if c.CanPrefill {
		surface = "verified OpenCode Desktop draft"
	}
	draft := "not verified"
	if c.CanPrefill && c.Harness == "opencode" {
		draft = "verified unsent draft"
	}
	fallback := "display"
	if c.CanCopy {
		fallback = "copy or display"
	}
	return &assistHealth{
		Harness: harness, Method: assistMethod(c), Clipboard: c.Clipboard,
		LaunchSurface: surface, DraftStatus: draft, Fallback: fallback, Reason: c.Reason,
		Remote: c.Remote, Forward: c.Forward,
	}
}
