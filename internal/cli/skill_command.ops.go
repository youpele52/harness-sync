package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"harness-sync/internal/plan"
	"harness-sync/internal/prompt"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
	harnessskill "harness-sync/skills/harness-sync"
)

type skillResult struct {
	FormatVersion int         `json:"format_version"`
	Command       string      `json:"command"`
	Version       string      `json:"version"`
	BundleDigest  string      `json:"bundle_digest"`
	Items         []skillItem `json:"items"`
}
type skillItem struct {
	Target string `json:"target"`
	Path   string `json:"path"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

func runSkillOperation(command string, args []string, out, stderr io.Writer, ui prompt.UI) int {
	_, opts, code, done := skillFlags(command, args, out, stderr)
	if done {
		return code
	}
	authorized := opts.yes && command != "status" && !opts.dry
	fail := func(err error) int {
		if errors.Is(err, prompt.ErrCanceled) {
			return 130
		}
		a := incident("skill", "", syncer.Report{Exit: 3, Targets: []string{opts.target}}, err)
		if authorized {
			a.save(opts.stateDir)
		} else {
			a.Effects = "read_only"
		}
		if opts.machine {
			_ = json.NewEncoder(stderr).Encode(map[string]any{"error": err.Error(), "assistance": a, "exit_code": 3})
		} else {
			message(stderr, failure, err)
			a.offer(stderr, ui, opts.stateDir, "", false)
		}
		return 3
	}
	// An older copy can still be listed and removed.
	if err := state.RetiredError(opts.target); err != nil && command != "status" && command != "uninstall" {
		return fail(err)
	}
	if opts.target != "" && !state.Known(opts.target) {
		return fail(fmt.Errorf("unknown skill target %q", opts.target))
	}
	if opts.dry && command == "status" {
		if opts.machine {
			stderr = plainLog{stderr}
		}
		message(stderr, failure, "--dry-run is not applicable to status")
		return 2
	}
	stateDir, err := preferenceDir(opts.stateDir)
	if err != nil {
		return fail(err)
	}
	bundle, err := harnessskill.Digest()
	if err != nil {
		return fail(err)
	}
	registrations, err := loadSkillRegistrations(stateDir)
	if err != nil {
		return fail(err)
	}
	result := skillResult{FormatVersion: 1, Command: command, Version: Version, BundleDigest: bundle, Items: []skillItem{}}
	if command == "status" {
		return reportSkillStatus(registrations, bundle, opts, result, out, stderr)
	}
	selected, err := skillOperationTargets(command, opts, registrations, ui)
	if err != nil {
		return fail(err)
	}
	for _, target := range selected {
		path := filepath.Join(target.root, "harness-sync")
		if err := plan.CheckOverlaps([]string{stateDir}, []string{target.root}); err != nil {
			return fail(err)
		}
		if err := syncer.PrepareBundleRoot(target.root, false); err != nil {
			return fail(err)
		}
		item := skillItem{Target: target.name, Path: path}
		prior := findSkillRegistration(registrations, path)
		digest, digestErr := skillcopy.Digest(path)
		_, statErr := os.Lstat(path)
		present := statErr == nil
		if statErr != nil && !os.IsNotExist(statErr) {
			return fail(statErr)
		}
		if prior != nil && digestErr == nil && digest == prior.Digest {
			if err := verifySkillRegistration(path, *prior); err != nil {
				item.Status = "replaced"
				item.Reason = err.Error()
				result.Items = append(result.Items, item)
				continue
			}
		}
		switch command {
		case "install":
			if prior != nil && !present {
				item.Status = "missing-or-unsafe"
			} else if prior != nil && digestErr == nil && digest == prior.Digest && containsString(prior.Consumers, target.name) {
				item.Status = "current"
			} else if prior != nil && present && digestErr == nil && digest == prior.Digest {
				item.Status = "register-consumer"
			} else if present {
				item.Status, item.Reason = "foreign", "destination already exists; never overwritten"
			} else {
				item.Status = "install"
			}
		case "update":
			if prior == nil {
				item.Status, item.Reason = "unregistered", "not adopted or recreated"
			} else if digestErr != nil {
				item.Status, item.Reason = "missing-or-unsafe", digestErr.Error()
			} else if digest != prior.Digest {
				item.Status, item.Reason = "modified", "local edits preserved"
			} else if prior.Bundle == bundle {
				item.Status = "current"
			} else {
				item.Status = "update"
			}
		case "uninstall":
			if prior == nil {
				item.Status, item.Reason = "unregistered", "not removed"
			} else if digestErr != nil {
				item.Status, item.Reason = "missing-or-unsafe", digestErr.Error()
			} else if digest != prior.Digest {
				item.Status, item.Reason = "modified", "local edits preserved"
			} else if remainingConsumers(prior.Consumers, strings.Split(target.name, ",")) {
				item.Status = "unregister-consumer"
			} else {
				item.Status = "remove"
			}
		}
		if err := checkDroidBundle(item.Status, target, prior); err != nil {
			if command == "install" {
				return fail(err)
			}
			item.Status, item.Reason = "withheld", err.Error()+"; existing copy preserved"
		}
		result.Items = append(result.Items, item)
	}
	if opts.dry {
		return emitSkillResult(result, "Preview", opts.machine, out, stderr)
	}
	if !hasSkillMutation(result.Items) {
		return emitSkillResult(result, "No changes applied", opts.machine, out, stderr)
	}
	if !opts.yes {
		if !opts.machine {
			emitSkillResult(result, "Preview", false, out, stderr)
		}
		if opts.machine || ui == nil {
			return fail(errors.New("mutations require --yes for automation or an interactive confirmation; use --dry-run to preview"))
		}
		approved, promptErr := ui.Confirm("Apply the listed harness-sync skill changes?")
		if promptErr != nil || !approved {
			message(out, info, "Canceled.")
			return 130
		}
	}
	authorized = true
	err = syncer.WithBundleLock(stateDir, func() error {
		current, err := loadSkillRegistrations(stateDir)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(registrations, current) {
			return errors.New("skill registrations changed after preview; retry the operation")
		}
		registrations = current
		if err := revalidateSkillPreview(command, selected, registrations, result); err != nil {
			return err
		}
		tx, err := applySkillChanges(command, selected, &registrations, result, bundle)
		if err != nil {
			return err
		}
		if err := saveSkillRegistrations(stateDir, registrations); err != nil {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				err = fmt.Errorf("%w (rollback incomplete: %v)", err, rollbackErr)
			}
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return fail(err)
	}
	return emitSkillResult(result, "Changes applied", opts.machine, out, stderr)
}

func revalidateSkillPreview(command string, targets []skillTarget, registrations skillRegistrationFile, result skillResult) error {
	for _, target := range targets {
		path := filepath.Join(target.root, "harness-sync")
		item := findSkillItem(result.Items, path)
		if item == nil || !hasSkillItemMutation(item.Status) {
			continue
		}
		record := findSkillRegistration(registrations, path)
		switch command {
		case "install":
			if item.Status == "install" {
				if _, err := os.Lstat(path); err == nil || !os.IsNotExist(err) {
					return fmt.Errorf("destination changed after preview: %s", path)
				}
			} else if record == nil || verifySkillRegistration(path, *record) != nil {
				return fmt.Errorf("registered skill changed after preview: %s", path)
			}
		case "update", "uninstall":
			if record == nil {
				return fmt.Errorf("skill registration changed after preview: %s", path)
			}
			if err := verifySkillRegistration(path, *record); err != nil {
				return fmt.Errorf("skill changed after preview: %w", err)
			}
		}
		if err := checkDroidBundle(item.Status, target, record); err != nil {
			return err
		}
	}
	return nil
}

func hasSkillItemMutation(status string) bool {
	return status == "install" || status == "register-consumer" || status == "update" || status == "remove" || status == "unregister-consumer"
}

func hasSkillMutation(items []skillItem) bool {
	for _, item := range items {
		if hasSkillItemMutation(item.Status) {
			return true
		}
	}
	return false
}

func findSkillRegistration(regs skillRegistrationFile, path string) *skillRegistration {
	for i := range regs.Entries {
		if regs.Entries[i].Path == path {
			return &regs.Entries[i]
		}
	}
	return nil
}

type skillTarget struct{ name, root string }

func skillTargets(opts *skillOptions) ([]skillTarget, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var overrides rootOverrides
	if opts.root != "" {
		overrides = rootOverrides{opts.target: filepath.Clean(opts.root)}
	}
	report := discover(overrides, desktopDirs)
	var targets []skillTarget
	for _, item := range report.Harnesses {
		if len(item.Capabilities) == 0 || item.Capabilities[0].CandidateRoot == "" {
			continue
		}
		if item.State == "unknown" {
			if item.Name == opts.target && strings.HasPrefix(item.RootResolution, "invalid") {
				return nil, fmt.Errorf("%s: %s", item.Name, item.RootResolution)
			}
			continue
		}
		if opts.target != "" && item.Name != opts.target {
			continue
		}
		if opts.target == "" && !item.AutoTarget {
			continue
		}
		root := item.Capabilities[0].CandidateRoot
		if !filepath.IsAbs(root) {
			root = filepath.Join(home, root)
		}
		found := false
		for i, t := range targets {
			if pathKey(t.root) == pathKey(root) {
				targets[i].name += "," + item.Name
				found = true
				break
			}
		}
		if !found {
			targets = append(targets, skillTarget{name: item.Name, root: filepath.Clean(root)})
		}
	}
	if opts.target != "" && len(targets) == 0 {
		return nil, fmt.Errorf("unsupported skill target %q", opts.target)
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("no detected eligible targets; select --target NAME or --all")
	}
	return targets, nil
}

func skillOperationTargets(command string, opts *skillOptions, regs skillRegistrationFile, ui prompt.UI) ([]skillTarget, error) {
	if command == "install" {
		if opts.target != "" || opts.all {
			return skillTargets(opts)
		}
		if opts.machine || ui == nil {
			return nil, fmt.Errorf("select --target NAME or explicitly pass --all")
		}
		candidates, err := skillTargets(&skillOptions{all: true})
		if err != nil {
			return nil, err
		}
		choices := make([]prompt.Choice, len(candidates)+1)
		choices[0] = prompt.Choice{Label: "All detected targets"}
		for i, target := range candidates {
			choices[i+1] = prompt.Choice{Label: harnessName(target.name)}
		}
		selected, err := ui.Choose("Choose skill installation target", choices, 0)
		if err != nil {
			return nil, err
		}
		if selected == 0 {
			return candidates, nil
		}
		if selected < 1 || selected > len(candidates) {
			return nil, fmt.Errorf("invalid target selection")
		}
		return []skillTarget{candidates[selected-1]}, nil
	}
	if opts.target == "" {
		selected := make([]skillTarget, 0, len(regs.Entries))
		for _, entry := range regs.Entries {
			selected = append(selected, skillTarget{name: strings.Join(entry.Consumers, ","), root: entry.Root})
		}
		return selected, nil
	}

	for _, entry := range regs.Entries {
		for _, consumer := range entry.Consumers {
			if consumer == opts.target {
				return []skillTarget{{name: consumer, root: entry.Root}}, nil
			}
		}
	}
	return nil, fmt.Errorf("no registered skill for %s", opts.target)
}

func remainingConsumers(all, removed []string) bool {
	for _, consumer := range all {
		if !containsString(removed, consumer) {
			return true
		}
	}
	return false
}
