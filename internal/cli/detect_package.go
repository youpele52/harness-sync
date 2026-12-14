package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"harness-sync/internal/jsoncheck"
	"harness-sync/internal/securefs"
)

// inspectPackageCandidate verifies only that local metadata names a known
// package and maps its command to the resolved PATH file. It cannot establish
// publisher authenticity, active installation, or native feature support.
func inspectPackageCandidate(binary, command, packageName string, checked *[]string) *installationCheck {
	if packageName == "" {
		return nil
	}
	if checked != nil {
		*checked = append(*checked, binary)
	}
	resolved, err := filepath.EvalSymlinks(binary)
	if err != nil {
		return nil
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return nil
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	directory := filepath.Dir(resolved)
	for depth := 0; depth < 6; depth++ {
		if checked != nil {
			*checked = append(*checked, filepath.Join(directory, "package.json"))
		}
		root, err := os.OpenRoot(directory)
		if err != nil {
			return nil
		}
		parent, err := securefs.OpenParentNoFollow(root, "package.json")
		if err != nil {
			root.Close()
			return nil
		}
		data, readErr := parent.ReadRegular(1 << 20)
		parent.Close()
		root.Close()
		if readErr == nil {
			identity, ok := matchingPackageMetadata(data, directory, resolved, command, packageName)
			if ok {
				return &identity
			}
			// A nearer package boundary cannot be replaced with an unrelated ancestor.
			return nil
		}
		if !os.IsNotExist(readErr) {
			return nil
		}
		next := filepath.Dir(directory)
		if next == directory {
			break
		}
		directory = next
	}
	return nil
}

func matchingPackageMetadata(data []byte, directory, resolved, command, packageName string) (installationCheck, bool) {
	object, ok := uniqueObject(data)
	if !ok {
		return installationCheck{}, false
	}
	var name, version string
	if json.Unmarshal(object["name"], &name) != nil || name != packageName {
		return installationCheck{}, false
	}
	if value := object["version"]; value != nil && json.Unmarshal(value, &version) != nil {
		return installationCheck{}, false
	}
	if len(version) > 128 {
		return installationCheck{}, false
	}
	var bin string
	if json.Unmarshal(object["bin"], &bin) != nil {
		bins, ok := uniqueObject(object["bin"])
		if !ok || json.Unmarshal(bins[command], &bin) != nil {
			return installationCheck{}, false
		}
	}
	if bin == "" || filepath.IsAbs(bin) {
		return installationCheck{}, false
	}
	candidate := filepath.Clean(filepath.Join(directory, filepath.FromSlash(bin)))
	relative, err := filepath.Rel(directory, candidate)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return installationCheck{}, false
	}
	candidate, err = filepath.EvalSymlinks(candidate)
	if err != nil {
		return installationCheck{}, false
	}
	relative, err = filepath.Rel(directory, candidate)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return installationCheck{}, false
	}
	a, errA := os.Stat(candidate)
	b, errB := os.Stat(resolved)
	if errA != nil || errB != nil || !a.Mode().IsRegular() || !os.SameFile(a, b) {
		return installationCheck{}, false
	}
	return installationCheck{Name: "npm_package_metadata_matches_resolved_launcher", Status: "verified", CheckedScope: filepath.Join(directory, "package.json"), Evidence: "local package name and bin mapping match the PATH candidate; publisher authenticity and native behavior are not verified", CandidateVersion: version}, true
}

// uniqueObject rejects ambiguous JSON before interpreting identity fields.
func uniqueObject(data []byte) (map[string]json.RawMessage, bool) {
	if jsoncheck.Validate(data) != nil {
		return nil, false
	}
	var result map[string]json.RawMessage
	if json.Unmarshal(data, &result) != nil || result == nil {
		return nil, false
	}
	return result, true
}

func knownNpmPackage(name string) string {
	switch name {
	case "opencode":
		return "@opencode/cli"
	case "claude-code":
		return "@anthropic-ai/claude-code"
	case "gemini":
		return "@google/gemini-cli"
	case "pi":
		return "@earendil-works/pi-coding-agent"
	case "codex":
		return "@openai/codex"
	case "copilot":
		return "@github/copilot"
	default:
		return ""
	}
}
