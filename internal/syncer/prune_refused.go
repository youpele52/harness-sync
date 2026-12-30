package syncer

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"harness-sync/internal/inspection"
	"harness-sync/internal/pi"
	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// cannotCleanUp comes before what has to change until --prune is accepted.
const cannotCleanUp = " hs cannot clean up yet. "

// sourceRefusal is the one place that decides whether a source rules out
// --prune, so that no advice suggests a command that hs then refuses.
func sourceRefusal(q inspection.Request) (reason, first string) {
	switch {
	case q.Source == "pi" && pi.InspectExtension(q.Roots[0]).Status != "unverified":
		return "cannot prune while Pi source agents are unverified", "Add pi-subagents to Pi's settings, or choose another source, first."
	case len(q.Unsynced) > 0:
		return "cannot prune while Muse Code agents are not synced", "Muse Code agents are not synced yet, so choose a source that has your agents first."
	case len(q.Issues) > 0:
		return "cannot prune with skipped source definitions", "Fix the skipped source files first; the warnings name them."
	case len(q.Linked) > 0:
		return "cannot prune with skipped source definitions", "Remove or replace these links and generated files in the source, or choose another source, first: " + shortList(q.Linked) + "."
	}
	return "", ""
}

func shortList(paths []string) string {
	text := strings.Join(paths[:min(len(paths), 3)], ", ")
	if more := len(paths) - 3; more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return text
}

// Copies that hs wrote into the source rule out only the other harnesses: the
// folders of retired ones are cleaned whatever the source holds.
const removesNothing = "hs removes nothing from your other harnesses here, because the source also holds copies that hs wrote earlier."

// retiredOnly reports whether --prune is limited to the retired folders.
func (b *batch) retiredOnly() bool { return len(b.Input.Managed) > 0 }

// checkPrune stops a prune that cannot do anything.
func (b *batch) checkPrune() error {
	if !b.Input.Prune {
		return nil
	}
	if reason, _ := sourceRefusal(b.Input); reason != "" {
		return errors.New(reason)
	}
	if !b.retiredOnly() || b.AllTargets {
		return nil
	}
	if folders := b.ownedRetired(); folders != "" {
		return errors.New(removesNothing + " hs --prune without --target cleans up the old " + folders + ".")
	}
	return errors.New(removesNothing)
}

// ownedRetired names the retired folders that still hold files hs owns.
func (b *batch) ownedRetired() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	var names []string
	for _, harness := range state.RetiredNames() {
		for _, root := range retiredRoots(harness, home) {
			if slices.ContainsFunc(retiredFolders(harness, root), func(folder retiredFolder) bool {
				return len(b.retiredEntries(folder)) > 0 && !b.inUse(folder.path)
			}) && !slices.Contains(names, state.RetiredDisplayName(harness)) {
				names = append(names, state.RetiredDisplayName(harness))
			}
		}
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0] + " folder"
	}
	return strings.Join(names, " and ") + " folders"
}

// keepUnclear records a file that the source may still want: it lacks the
// item, but also holds copies of items that hs does not read from there.
func (b *batch) keepUnclear(path string) {
	if len(b.Input.Issues)+len(b.Input.Linked) > 0 || !b.Input.Prune && !b.Input.Status {
		return
	}
	if _, err := os.Lstat(path); err == nil {
		b.report.Kept = append(b.report.Kept, path)
	}
}

func (b *batch) warnUnclear() {
	warn := func(text string) { b.report.Warnings = append(b.report.Warnings, text) }
	if b.Input.Prune && b.retiredOnly() {
		text := removesNothing
		if slices.ContainsFunc(b.report.Operations, func(op plan.Intent) bool { return op.Action == "remove" }) {
			text = strings.Replace(text, "nothing", "nothing else", 1) // old files got a new name in this run
		}
		if folders := b.ownedRetired(); folders != "" {
			text += " Only the old " + folders + map[bool]string{true: " are", false: " is"}[strings.HasSuffix(folders, "s")] + " cleaned up."
		}
		warn(text)
	}
	switch n := len(b.report.Kept); {
	case n == 1:
		warn("hs keeps 1 item from an earlier source, because it cannot tell whether it is still wanted.")
	case n > 1:
		warn(fmt.Sprintf("hs keeps %s from an earlier source, because it cannot tell whether they are still wanted.", count(n)))
	}
}

// leftFile is a warning about an old file in one of this run's destinations.
type leftFile struct{ text, end string }

// warnLeft runs after every target is planned, like the advice for retired
// folders, so that it never suggests a command that fails or leaves the file.
func (b *batch) warnLeft() {
	for _, file := range b.left {
		text := file.text
		switch refused := b.pruneRefused(); {
		case b.ImportInto != "":
			text += file.end
		case refused != "":
			text += "." + refused
		case b.retiredOnly():
			text += ". hs --prune does not cover it, because the source also holds copies that hs wrote earlier."
		case b.TargetCommand != "":
			text += " until you clean up." + CleanUp + b.TargetCommand
		default:
			text += " until you run hs --prune" + file.end
		}
		b.report.Warnings = append(b.report.Warnings, text)
	}
}

const (
	switchFirst   = "Sync from the new source first; that needs --switch-source."
	conflictFirst = "Resolve the conflicts first."
)

// pruneRefused is empty where a later hs --prune can go ahead.
func (b *batch) pruneRefused() string {
	_, first := sourceRefusal(b.Input)
	switch {
	case first != "":
	case b.report.SourceChanged && (b.DryRun || b.Input.Status):
		first = switchFirst
	case len(b.report.Conflicts) > 0:
		first = conflictFirst
	default:
		return ""
	}
	return cannotCleanUp + first
}

// PruneRefused does the same for a run without targets, which never gets as
// far as a batch. It only reads.
func PruneRefused(q inspection.Request) string {
	if _, first := sourceRefusal(q); first != "" {
		return cannotCleanUp + first
	}
	root, err := securefs.OpenRoot(q.State)
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		return cannotCleanUp + err.Error()
	}
	defer root.Close()
	if err := checkPending(root); err != nil {
		return cannotCleanUp + err.Error()
	}
	m, err := state.ReadManifest(root)
	if err != nil {
		return cannotCleanUp + err.Error()
	}
	if m == nil {
		return ""
	}
	sources, err := sourceRoots(q)
	if err != nil {
		return cannotCleanUp + err.Error()
	}
	transition, err := plan.PreviewSourceTransition(m.LastAppliedSource, q.Source, m.LastAppliedRoots, sources)
	if err != nil {
		return cannotCleanUp + err.Error()
	}
	if transition.RequiresReviewedPlan {
		return cannotCleanUp + switchFirst
	}
	return ""
}

func sourceRoots(q inspection.Request) ([]state.SourceRoot, error) {
	var sources []state.SourceRoot
	for i, path := range q.Roots {
		if q.Source == "pi" && i > 0 {
			continue
		}
		root, err := securefs.OpenRoot(path)
		if i > 0 && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		id, err := securefs.RootIdentity(root)
		root.Close()
		if err != nil {
			return nil, err
		}
		sources = append(sources, state.SourceRoot{Path: path, Identity: id})
	}
	return sources, nil
}
