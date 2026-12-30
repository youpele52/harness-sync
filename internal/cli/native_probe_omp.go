package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"harness-sync/internal/mdsource"
)

var ompProbeTimeout = 20 * time.Second

// probeOmp lists which synced files omp loads. omp writes to its own folder and
// can start extensions, so it only sees links in a temporary home.
func probeOmp(root, expected string) (skills, agents []string, err error) {
	path, err := verifiedExecutable("omp", "Oh My Pi", expected)
	if err != nil {
		return nil, nil, err
	}
	home, err := os.MkdirTemp("", "hs-omp-")
	if err != nil {
		return nil, nil, err
	}
	// RemoveAll removes links without following them.
	defer func() { err = errors.Join(err, os.RemoveAll(home)) }()
	work := filepath.Join(home, "work")
	temp := filepath.Join(home, "tmp")
	for _, dir := range []string{work, temp} {
		if err = os.Mkdir(dir, 0700); err != nil {
			return nil, nil, err
		}
	}
	linkedSkills, linkedAgents, err := linkOmpProfile(root, filepath.Join(home, ".omp", "agent"))
	if err != nil {
		return nil, nil, err
	}
	run := func(args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), ompProbeTimeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.Dir = work
		cmd.WaitDelay = time.Second
		cmd.Env = []string{"HOME=" + home, "USERPROFILE=" + home, "TMPDIR=" + temp, "TMP=" + temp, "TEMP=" + temp, "OMP_PROFILE=", "NO_COLOR=1", "CI=1"}
		if value := os.Getenv("SystemRoot"); value != "" {
			cmd.Env = append(cmd.Env, "SystemRoot="+value)
		}
		var output probeOutput
		cmd.Stdout = &output
		if err := cmd.Run(); err != nil {
			return "", fmt.Errorf("omp %s failed: %w", args[0], err)
		}
		return output.String(), nil
	}
	text, err := run("skill", "list", "--json")
	if err != nil {
		return nil, nil, err
	}
	if skills, err = listedOmpSkills(text, linkedSkills); err != nil {
		return nil, nil, err
	}
	if text, err = run("render-system", "--tool", "task"); err != nil {
		return nil, nil, err
	}
	return skills, listedOmpAgents(text, linkedAgents), nil
}

func linkOmpProfile(root, profile string) (skills, agents []string, err error) {
	for _, kind := range []string{"skills", "agents"} {
		dir := filepath.Join(profile, kind)
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, nil, err
		}
		entries, err := os.ReadDir(filepath.Join(root, kind))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		for _, entry := range entries {
			source := filepath.Join(root, kind, entry.Name())
			name, file := entry.Name(), filepath.Join(source, "SKILL.md")
			if kind == "agents" {
				name, file = strings.TrimSuffix(name, ".md"), source
				if name == entry.Name() {
					continue
				}
			}
			if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() || !mdsource.ValidName(name) {
				continue
			}
			if err := os.Symlink(source, filepath.Join(dir, entry.Name())); err != nil {
				return nil, nil, err
			}
			if kind == "skills" {
				skills = append(skills, name)
			} else {
				agents = append(agents, name)
			}
		}
	}
	return skills, agents, nil
}

func listedOmpSkills(text string, linked []string) ([]string, error) {
	var report struct {
		Skills []struct {
			Name string `json:"name"`
		} `json:"skills"`
	}
	if err := json.Unmarshal([]byte(text), &report); err != nil {
		return nil, fmt.Errorf("unknown omp skill listing: %w", err)
	}
	var names []string
	for _, skill := range report.Skills {
		if slices.Contains(linked, skill.Name) {
			names = append(names, skill.Name)
		}
	}
	return names, nil
}

func listedOmpAgents(text string, linked []string) []string {
	var names []string
	for line := range strings.Lines(text) {
		rest, ok := strings.CutPrefix(line, "- `")
		name, _, closed := strings.Cut(rest, "`")
		if ok && closed && slices.Contains(linked, name) && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}
