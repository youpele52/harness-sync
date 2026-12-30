package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"harness-sync/internal/mdsource"
)

// A PATH match alone never authorizes executing a launcher, including one with
// matching package metadata.
func verifiedExecutable(name, label, expected string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil || !filepath.IsAbs(path) {
		return "", fmt.Errorf("cannot resolve %s executable", label)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 512<<20 || info.Mode().Perm()&0022 != 0 {
		return "", fmt.Errorf("untrusted %s executable", label)
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, io.LimitReader(file, (512<<20)+1)); err != nil || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), expected) {
		return "", fmt.Errorf("%s executable checksum mismatch", label)
	}
	current, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, current) {
		return "", fmt.Errorf("%s executable changed", label)
	}
	return path, nil
}

// Native providers load user settings.
func probeClaude(root, expected string) ([]string, error) {
	path, err := verifiedExecutable("claude", "Claude Code", expected)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "agents")
	cmd.Dir = filepath.VolumeName(path) + string(filepath.Separator)
	cmd.WaitDelay = time.Second
	cmd.Env = []string{"CLAUDE_CONFIG_DIR=" + root, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "DISABLE_AUTOUPDATER=1", "NO_COLOR=1", "CI=1"}
	for _, key := range []string{"HOME", "USERPROFILE", "SystemRoot"} {
		if value := os.Getenv(key); value != "" {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	var output probeOutput
	cmd.Stdout = &output
	if err = cmd.Run(); err != nil {
		return nil, fmt.Errorf("local agent listing failed: %w", err)
	}
	return listedAgents(output.String()), nil
}

type probeOutput struct{ buf bytes.Buffer }

func (p *probeOutput) Write(b []byte) (int, error) {
	if len(b)+p.buf.Len() > 256<<10 {
		return 0, fmt.Errorf("native output limit exceeded")
	}
	return p.buf.Write(b)
}

func (p *probeOutput) String() string { return p.buf.String() }

func listedAgents(text string) []string {
	var names []string
	user := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "User agents") {
			user = true
			continue
		}
		if strings.Contains(line, " agents") && !strings.Contains(line, " · ") {
			user = false
			continue
		}
		if !user {
			continue
		}
		name, _, ok := strings.Cut(line, " · ")
		if ok && mdsource.ValidName(name) {
			names = append(names, name)
		}
	}
	return names
}
