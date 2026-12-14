// Package bootstrap provides explicitly requested setup helpers for harnesses.
package bootstrap

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"harness-sync/internal/jsoncheck"
	"harness-sync/internal/securefs"
)

const piPackage = "npm:pi-subagents@0.65.0"

// Pi installs and verifies the pinned pi-subagents package in root. It requires
// an existing absolute Pi agent directory and private backupDir. Callers must
// invoke it only after an explicit bootstrap request and while holding their
// bootstrap lock. Pi never edits settings.json, including its skills array.
func Pi(root, backupDir string) (string, error) {
	return pi(root, backupDir, systemRunner{})
}

type commandResult struct {
	stdout    string
	stderr    string
	code      int
	truncated bool
}

type runner interface {
	run(root string, args ...string) (commandResult, error)
}

func pi(rootPath, backupPath string, commands runner) (string, error) {
	rootPath, root, err := openDirectory(rootPath, "Pi root", false)
	if err != nil {
		return "", err
	}
	defer root.Close()
	backupPath, backupRoot, err := openDirectory(backupPath, "backup directory", true)
	if err != nil {
		return "", err
	}
	defer backupRoot.Close()
	resolvedRoot, err := filepath.EvalSymlinks(rootPath)
	if err != nil {
		return "", fmt.Errorf("could not resolve Pi root: %w", err)
	}
	resolvedBackup, err := filepath.EvalSymlinks(backupPath)
	if err != nil {
		return "", fmt.Errorf("could not resolve backup directory: %w", err)
	}
	if sameOrWithin(resolvedRoot, resolvedBackup) {
		return "", errors.New("Pi backup directory must be outside the Pi root")
	}

	settings, existed, err := readSettings(root)
	if err != nil {
		return "", err
	}
	if existed {
		if err := validatePackages(settings); err != nil {
			return "", err
		}
	}
	backupName := ""
	if existed {
		backupName, err = backupSettings(backupRoot, settings)
		if err != nil {
			return "", err
		}
	}

	listed, err := commands.run(rootPath, "list")
	if err != nil {
		return "", err
	}
	if listed.code != 0 {
		return "", commandFailure("list", listed)
	}
	if listed.truncated {
		return "", errors.New("Pi package listing output exceeded the safe limit")
	}
	if !hasPackage(listed.stdout + "\n" + listed.stderr) {
		installed, runErr := commands.run(rootPath, "install", piPackage)
		if runErr != nil {
			return "", runErr
		}
		if installed.code != 0 {
			return "", commandFailure("install", installed)
		}
	}

	verified, err := commands.run(rootPath, "list")
	if err != nil {
		return "", err
	}
	if verified.code != 0 || verified.truncated || !hasPackage(verified.stdout+"\n"+verified.stderr) {
		return "", fmt.Errorf("Pi package verification did not find %s", piPackage)
	}
	if err := verifySettings(root, settings, existed); err != nil {
		return "", err
	}

	doctor, err := commands.run(rootPath, "--no-session", "--offline", "--mode", "json", "-p", "/subagents-doctor")
	if err != nil {
		return "", err
	}
	if doctor.code != 0 {
		return "", commandFailure("pi-subagents doctor", doctor)
	}
	if err := verifySettings(root, settings, existed); err != nil {
		return "", err
	}

	result := "Verified " + piPackage
	if backupName != "" {
		result += "; settings backup: " + filepath.Join(backupPath, backupName)
	} else {
		result += "; settings.json was absent, so no backup was needed"
	}
	return result, nil
}

func openDirectory(path, label string, private bool) (string, *os.Root, error) {
	if !filepath.IsAbs(path) {
		return "", nil, fmt.Errorf("%s must be an absolute path", label)
	}
	path = filepath.Clean(path)
	root, err := securefs.OpenRoot(path)
	if err != nil {
		return "", nil, fmt.Errorf("%s must be an existing real directory: %w", label, err)
	}
	if private {
		if err := checkPrivateDirectory(root); err != nil {
			root.Close()
			return "", nil, fmt.Errorf("%s must be private: %w", label, err)
		}
	}
	return path, root, nil
}

func readSettings(root *os.Root) ([]byte, bool, error) {
	parent, err := securefs.OpenParentNoFollow(root, "settings.json")
	if err != nil {
		return nil, false, fmt.Errorf("Pi settings could not be inspected: %w", err)
	}
	defer parent.Close()
	data, err := parent.ReadRegular(1 << 20)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("Pi settings must be a readable regular file: %w", err)
	}
	if err := jsoncheck.Validate(data); err != nil {
		return nil, false, fmt.Errorf("Pi settings must contain unambiguous valid JSON: %w", err)
	}
	return data, true, nil
}

func hasPackage(output string) bool {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-* "))
		if line == piPackage || strings.HasPrefix(line, piPackage+" ") || strings.HasPrefix(line, piPackage+"\t") {
			return true
		}
	}
	return false
}

func commandFailure(operation string, result commandResult) error {
	detail := sanitizeDiagnostic(result.stderr)
	if detail == "" {
		return fmt.Errorf("Pi %s failed with exit code %d", operation, result.code)
	}
	return fmt.Errorf("Pi %s failed with exit code %d: %s", operation, result.code, detail)
}

func sameOrWithin(parent, candidate string) bool {
	relative, err := filepath.Rel(parent, candidate)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}
