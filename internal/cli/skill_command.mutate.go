package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"harness-sync/internal/inspection"
	"harness-sync/internal/securefs"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/syncer"
	harnessskill "harness-sync/skills/harness-sync"
)

func applySkillChanges(command string, targets []skillTarget, registrations *skillRegistrationFile, result skillResult, bundle string) (tx *skillChangeTransaction, err error) {
	tx = &skillChangeTransaction{}
	defer func(tx *skillChangeTransaction) {
		if err != nil {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				err = fmt.Errorf("%w (rollback incomplete: %v)", err, rollbackErr)
			}
		}
	}(tx)
	source, cleanup, err := materializeSkillBundle()
	if err != nil {
		return nil, err
	}
	defer cleanup()
	for _, target := range targets {
		path := filepath.Join(target.root, "harness-sync")
		item := findSkillItem(result.Items, path)
		if item == nil {
			continue
		}
		record := findSkillRegistration(*registrations, path)
		switch item.Status {
		case "install":
			if err := syncer.PrepareBundleRoot(target.root, true); err != nil {
				return nil, err
			}
			if _, err := os.Lstat(path); err == nil {
				return nil, fmt.Errorf("destination appeared after preview: %s", path)
			} else if !os.IsNotExist(err) {
				return nil, err
			}
			digest, err := publishBundle(source, path)
			if err != nil {
				return nil, err
			}
			tx.add(path, digest, "", "")
			identity, err := skillObjectIdentity(path)
			if err != nil {
				return nil, err
			}
			rootIdentity, err := skillObjectIdentity(target.root)
			if err != nil {
				return nil, err
			}
			registrations.Entries = append(registrations.Entries, skillRegistration{Path: path, Root: target.root, RootIdentity: rootIdentity, Identity: identity, Digest: digest, Version: Version, Bundle: bundle, Consumers: strings.Split(target.name, ",")})
		case "register-consumer":
			if record == nil {
				return nil, fmt.Errorf("skill registration changed after preview: %s", path)
			}
			for _, consumer := range strings.Split(target.name, ",") {
				if !containsString(record.Consumers, consumer) {
					record.Consumers = append(record.Consumers, consumer)
				}
			}
		case "update":
			if record == nil {
				return nil, fmt.Errorf("skill registration changed after preview: %s", path)
			}
			oldDigest := record.Digest
			newDigest, backup, err := replaceRegisteredSkill(source, path, *record)
			if err != nil {
				return nil, err
			}
			tx.add(path, newDigest, backup, oldDigest)
			record.Digest, record.Bundle, record.Version = newDigest, bundle, Version
			record.Identity, err = skillObjectIdentity(path)
			if err != nil {
				return nil, err
			}
			record.RootIdentity, err = skillObjectIdentity(target.root)
			if err != nil {
				return nil, err
			}
		case "unregister-consumer":
			if record == nil {
				return nil, fmt.Errorf("skill registration changed after preview: %s", path)
			}
			removed := strings.Split(target.name, ",")
			kept := record.Consumers[:0]
			for _, consumer := range record.Consumers {
				if !containsString(removed, consumer) {
					kept = append(kept, consumer)
				}
			}
			record.Consumers = kept
		case "remove":
			if record == nil {
				return nil, fmt.Errorf("skill registration changed after preview: %s", path)
			}
			if err := verifySkillRegistration(path, *record); err != nil {
				return nil, err
			}
			backup, err := reserveSkillBackup(path)
			if err != nil {
				return nil, err
			}
			if err := syncer.MoveBundle(path, backup); err != nil {
				_ = os.Remove(filepath.Dir(backup))
				return nil, fmt.Errorf("stage registered skill for removal: %w", err)
			}
			if actual, err := skillcopy.Digest(backup); err != nil || actual != record.Digest {
				if restoreErr := syncer.MoveBundle(backup, path); restoreErr != nil {
					return nil, fmt.Errorf("registered skill changed while staging removal; original retained at %s: %v", backup, restoreErr)
				}
				_ = os.Remove(filepath.Dir(backup))
				return nil, fmt.Errorf("registered skill changed while staging removal; restored original")
			}
			tx.add(path, "", backup, record.Digest)
			removeSkillRegistration(registrations, path)
		}
	}
	return tx, nil
}

// A refresh changes the shared tree even when a different consumer was
// selected. Uninstall must remain possible without readable settings.
func checkDroidBundle(status string, target skillTarget, prior *skillRegistration) error {
	switch status {
	case "install", "register-consumer":
		if target.name != "droid" {
			return nil
		}
	case "update":
		if !containsString(prior.Consumers, "droid") {
			return nil
		}
	default:
		return nil
	}
	disabled, err := inspection.DroidDisabled(filepath.Dir(target.root), "harness-sync")
	if err != nil {
		return fmt.Errorf("cannot determine whether Factory Droid allows harness-sync: %w", err)
	}
	if disabled {
		return fmt.Errorf("Factory Droid has disabled the harness-sync skill")
	}
	return nil
}

func materializeSkillBundle() (string, func(), error) {
	dir, err := os.MkdirTemp("", "harness-sync-skill-*")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	root, err := harnessskill.Files()
	if err != nil {
		cleanup()
		return "", nil, err
	}
	if err := copyEmbeddedSkill(root, dir); err != nil {
		cleanup()
		return "", nil, err
	}
	return dir, cleanup, nil
}

func replaceRegisteredSkill(source, path string, record skillRegistration) (string, string, error) {
	if err := verifySkillRegistration(path, record); err != nil {
		return "", "", err
	}
	backup, err := reserveSkillBackup(path)
	if err != nil {
		return "", "", err
	}
	if err := syncer.MoveBundle(path, backup); err != nil {
		_ = os.Remove(filepath.Dir(backup))
		return "", "", fmt.Errorf("stage registered skill for update: %w", err)
	}
	// Verify the moved tree again before writing; if anything changed, restore it.
	if actual, err := skillcopy.Digest(backup); err != nil || actual != record.Digest {
		_ = syncer.MoveBundle(backup, path)
		_ = os.Remove(filepath.Dir(backup))
		return "", "", fmt.Errorf("registered skill changed during update; restored original")
	}
	digest, err := publishBundle(source, path)
	if err != nil {
		_ = syncer.MoveBundle(backup, path)
		return "", "", fmt.Errorf("install updated skill: %w", err)
	}
	return digest, backup, nil
}

func verifySkillRegistration(path string, record skillRegistration) error {
	if record.Root != "" && record.Root != filepath.Dir(path) {
		return fmt.Errorf("registered skill path no longer matches its root")
	}
	actual, err := skillcopy.Digest(path)
	if err != nil {
		return fmt.Errorf("registered skill is missing or unsafe: %w", err)
	}
	if actual != record.Digest {
		return fmt.Errorf("registered skill was modified; refusing to change %s", path)
	}
	identity, err := skillObjectIdentity(path)
	if err != nil {
		return err
	}
	rootIdentity, err := skillObjectIdentity(filepath.Dir(path))
	if err != nil {
		return err
	}
	if record.RootIdentity != "" && !securefs.SameObject(record.RootIdentity, rootIdentity) {
		return fmt.Errorf("registered skill root identity changed; refusing to change %s", path)
	}
	if record.Identity != "" && !securefs.SameObject(record.Identity, identity) {
		return fmt.Errorf("registered skill object identity changed; refusing to change %s", path)
	}
	return nil
}

func removeSkillRegistration(registrations *skillRegistrationFile, path string) {
	kept := registrations.Entries[:0]
	for _, entry := range registrations.Entries {
		if entry.Path != path {
			kept = append(kept, entry)
		}
	}
	registrations.Entries = kept
}

func findSkillItem(items []skillItem, path string) *skillItem {
	for i := range items {
		if items[i].Path == path {
			return &items[i]
		}
	}
	return nil
}

func containsString(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

type skillChange struct{ path, digest, backup, oldDigest string }
type skillChangeTransaction struct{ changes []skillChange }

func (tx *skillChangeTransaction) add(path, digest, backup, oldDigest string) {
	tx.changes = append(tx.changes, skillChange{path, digest, backup, oldDigest})
}

func (tx *skillChangeTransaction) Rollback() error {
	var first error
	for i := len(tx.changes) - 1; i >= 0; i-- {
		change := tx.changes[i]
		if change.backup != "" {
			if _, err := os.Lstat(change.path); err == nil {
				if change.digest == "" {
					if first == nil {
						first = fmt.Errorf("rollback destination unexpectedly exists: %s", change.path)
					}
					continue
				}
				if err := skillcopy.Remove(change.path, change.digest); err != nil {
					if first == nil {
						first = err
					}
					continue
				}
			} else if !os.IsNotExist(err) {
				if first == nil {
					first = err
				}
				continue
			}
			if err := syncer.MoveBundle(change.backup, change.path); err != nil {
				if first == nil {
					first = err
				}
			} else if err := os.Remove(filepath.Dir(change.backup)); err != nil && first == nil {
				first = err
			}
		} else if err := skillcopy.Remove(change.path, change.digest); err != nil && first == nil {
			first = err
		}
	}
	tx.changes = nil
	return first
}

func (tx *skillChangeTransaction) Commit() error {
	var first error
	for _, change := range tx.changes {
		if change.backup != "" {
			if err := skillcopy.Remove(change.backup, change.oldDigest); err != nil {
				if first == nil {
					first = err
				}
				continue
			}
			if err := os.Remove(filepath.Dir(change.backup)); err != nil && first == nil {
				first = err
			}
		}
	}
	tx.changes = nil
	return first
}

func reserveSkillBackup(path string) (string, error) {
	for attempt := 0; attempt < 10; attempt++ {
		dir := filepath.Join(filepath.Dir(path), ".harness-sync-skill-backup-"+randomSuffix())
		if err := os.Mkdir(dir, 0700); err == nil {
			return filepath.Join(dir, "bundle"), nil
		} else if !os.IsExist(err) {
			return "", err
		}
	}
	return "", fmt.Errorf("cannot reserve a unique skill backup directory")
}

func publishBundle(source, path string) (string, error) {
	stage := filepath.Join(filepath.Dir(path), ".hs-"+randomSuffix())
	digest, err := skillcopy.Stage(source, stage)
	if err != nil {
		return "", err
	}
	if err = syncer.MoveBundle(stage, path); err != nil {
		return "", fmt.Errorf("cannot publish %s; preserve %s: %w", path, stage, err)
	}
	return digest, nil
}
