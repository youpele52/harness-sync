package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/fsnotify/fsnotify"

	"harness-sync/internal/model"
	"harness-sync/internal/syncer"
)

func (w *watchScope) relevant(path string) bool {
	name := filepath.Base(path)
	if strings.HasPrefix(name, ".hs-") || strings.HasSuffix(name, "~") {
		return false
	}
	for _, t := range w.targets {
		ledger := filepath.Dir(path) == t.Root && (name == "settings.json" || name == "settings.local.json")
		if t.Name == "droid" && (ledger || path == t.Root || strings.HasPrefix(t.Root, path+string(filepath.Separator))) {
			return true
		}
	}
	if path == w.flags.root || path == w.skills || path == filepath.Dir(w.skills) {
		return true
	}
	if filepath.Dir(path) == w.flags.root {
		if w.flags.source == "droid" && name == "settings.local.json" {
			return true
		}
		switch name {
		case "config.toml", "settings.json", "opencode.json", "opencode.jsonc", model.AgentDir(w.flags.source), "skills":
			return true
		}
		return false
	}
	for _, dir := range []string{w.skills, filepath.Join(w.flags.root, model.AgentDir(w.flags.source))} {
		rel, err := filepath.Rel(dir, path)
		if err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

func (w *watchScope) subscribe(events *fsnotify.Watcher) error {
	roots := []string{w.skills, filepath.Join(w.flags.root, model.AgentDir(w.flags.source))}
	protected, err := syncer.BundlePaths(w.flags.state)
	if err != nil {
		return err
	}
	wanted := map[string]bool{w.flags.root: true}
	for _, t := range w.targets {
		if t.Name != "droid" {
			continue
		}
		for dir := t.Root; ; dir = filepath.Dir(dir) {
			info, err := os.Lstat(dir)
			if err == nil && info.IsDir() {
				wanted[dir] = true
				if dir == t.Root {
					wanted[filepath.Dir(dir)] = true
				}
				break
			}
			if !os.IsNotExist(err) || dir == filepath.Dir(dir) {
				return fmt.Errorf("cannot monitor Droid settings at %s", dir)
			}
		}
	}
	for _, root := range roots {
		if _, err := os.Lstat(root); os.IsNotExist(err) {
			parent := filepath.Dir(root)
			for {
				info, e := os.Lstat(parent)
				if e == nil && info.IsDir() {
					wanted[parent] = true
					break
				}
				if !os.IsNotExist(e) || parent == filepath.Dir(parent) {
					return fmt.Errorf("cannot monitor %s", root)
				}
				parent = filepath.Dir(parent)
			}
			continue
		}
		count := 0
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			count++
			if count > 32768 {
				return fmt.Errorf("watch tree exceeds entry limit")
			}
			if !entry.IsDir() {
				return nil
			}
			if protected[path] || strings.HasPrefix(entry.Name(), ".hs-") {
				return filepath.SkipDir
			}
			wanted[path] = true
			return nil
		})
		if err != nil {
			return err
		}
	}
	for _, path := range events.WatchList() {
		if !wanted[path] {
			if err := events.Remove(path); err != nil && !errors.Is(err, fsnotify.ErrNonExistentWatch) {
				return err
			}
		} else {
			delete(wanted, path)
		}
	}
	for path := range wanted {
		if err := events.Add(path); err != nil {
			return fmt.Errorf("watch %s: %w", path, err)
		}
	}
	return nil
}
