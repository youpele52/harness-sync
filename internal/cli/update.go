package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"harness-sync/internal/prompt"
	"harness-sync/internal/syncer"
)

type updateResult struct {
	Assistance *assistance `json:"assistance,omitempty"`
	Version    int         `json:"format_version"`
	Command    string      `json:"command"`
	Method     string      `json:"method,omitempty"`
	Status     string      `json:"status"`
	Current    string      `json:"current,omitempty"`
	Latest     string      `json:"latest,omitempty"`
	Detail     string      `json:"detail"`
	Exit       int         `json:"exit_code"`
}

func installedPath(checkout bool) (string, error) {
	if !checkout {
		return os.Executable()
	}
	if exe, err := exec.LookPath("hs"); err == nil {
		return filepath.Abs(exe)
	} else if !errors.Is(err, exec.ErrNotFound) {
		return "", fmt.Errorf("refusing a relative hs launcher")
	}
	name := "hs"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dirs, _ := goBinaryDirectories()
	dirs = append(dirs, filepath.Join(home, ".local", "bin"))
	found := ""
	for _, dir := range dirs {
		candidate := filepath.Join(dir, name)
		if _, err := os.Lstat(candidate); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return "", err
		}
		if found != "" && candidate != found {
			return "", fmt.Errorf("multiple installations; put the intended hs first on PATH")
		}
		found = candidate
	}
	if found == "" {
		return "", fmt.Errorf("no installed hs found; use just install-hs or install from a release first")
	}
	return found, nil
}

func updateCommand(args []string, out, stderr io.Writer, checkout bool, ui prompt.UI) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		printOptions(fs, "Usage: hs update [--check | --auto on|off|status] [--json]\nRebuild from Go source or install a verified stable release.")
	}
	check := fs.Bool("check", false, "check the installation without changing it")
	auto := fs.String("auto", "", "control automatic stable updates for curl installs")
	source := fs.String("source-dir", "", "trusted local checkout for Go installs")
	machine := fs.Bool("json", false, "emit JSON")
	if code, done := parseOptions(fs, args, out); done {
		return code
	}
	invalid := false
	fs.Visit(func(opt *flag.Flag) {
		if opt.Name == "auto" && *auto == "" || opt.Name == "source-dir" && *source == "" {
			invalid = true
		}
	})
	if invalid || *auto != "" && (*source != "" || *check || *auto != "on" && *auto != "off" && *auto != "status") {
		fs.Usage()
		return 2
	}
	result := updateResult{Version: 1, Command: "update"}
	run := func() error {
		if *auto != "" {
			dir, err := preferenceDir("")
			if err != nil {
				return err
			}
			if *auto != "status" {
				enable := *auto == "on"
				if _, err = syncer.ChangeNotices(dir, &enable); err != nil {
					return err
				}
			}
			settings, err := syncer.ReadNoticeSettings(dir)
			if err != nil {
				return err
			}
			result.Status = "on"
			if settings.Disabled {
				result.Status = "off"
			}
			result.Detail = "Automatic updates for verified curl installs: " + result.Status + "."
			return nil
		}
		path, err := installedPath(checkout)
		if err != nil {
			return err
		}
		current, _, err := syncer.InstalledRelease(path)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		if current == "" {
			detail, err := goUpdate(ctx, path, *source, *check)
			if err != nil {
				return fmt.Errorf("%w; for a package manager installation use its own updater", err)
			}
			result.Method = "go"
			result.Status = "rebuilt"
			if *check {
				result.Status = "ready"
			}
			result.Detail = detail
			return nil
		}
		if *source != "" {
			return fmt.Errorf("--source-dir is only for Go installations")
		}
		result.Method = "curl"
		result.Current = current
		latest, available, err := checkRelease(ctx, nil, current)
		if err != nil {
			return err
		}
		result.Latest = latest.Tag
		result.Status = "up_to_date"
		result.Detail = "No newer stable release than " + current + "."
		if available {
			result.Status = "available"
			result.Detail = fmt.Sprintf("%s → %s available.", current, latest.Tag)
			if !*check {
				var log io.Writer = out
				if *machine {
					log = stderr
				}
				if err := applyRelease(ctx, nil, path, current, latest, log); err != nil {
					return err
				}
				result.Status = "updated"
				result.Detail = fmt.Sprintf("Installed %s (previously %s).", latest.Tag, current)
			}
		}
		return nil
	}
	if err := run(); err != nil {
		result.Status = "blocked"
		result.Exit = 3
		result.Detail = err.Error()
		result.Assistance = incident("update", "", syncer.Report{Exit: 3}, err)
		if !*check && *auto != "status" {
			result.Assistance.save("", *source)
		} else {
			result.Assistance.Effects = "read_only"
		}
	}
	if *machine {
		if err := json.NewEncoder(out).Encode(result); err != nil {
			return 3
		}
	} else {
		w := out
		if result.Exit != 0 {
			w = stderr
		}
		o := newOutput(w)
		style := info
		switch result.Status {
		case "blocked":
			style = failure
		case "updated", "rebuilt", "up_to_date":
			style = success
		}
		o.heading("Update", result.Status, style)
		o.line("%s", result.Detail)
		if err := o.flush(w); err != nil {
			return 3
		}
	}
	if !*machine {
		result.Assistance.offer(stderr, ui, "", "", false)
	}
	return result.Exit
}
