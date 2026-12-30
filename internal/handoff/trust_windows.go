//go:build windows

package handoff

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type windowsIdentity struct {
	size    int64
	modTime int64
	digest  [32]byte
}

var windowsLauncherPins = struct {
	sync.Mutex
	byPath map[string]windowsIdentity
}{byPath: make(map[string]windowsIdentity)}

func trustedTerminal(name string) (string, error) {
	if name == "muse" {
		return "", fmt.Errorf("Muse Code starts through a .cmd file, which hs does not launch")
	}
	return trustedLauncher(name)
}

func trustedLauncher(name string) (string, error) {
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\\`) {
		return "", fmt.Errorf("invalid launcher name %q", name)
	}
	if !strings.EqualFold(filepath.Ext(name), ".exe") {
		name += ".exe"
	}
	candidates := make([]string, 0, 8)
	if local := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(local) {
		candidates = append(candidates, filepath.Join(local, "Programs", "bin", name))
		if strings.EqualFold(name, "omp.exe") {
			candidates = append(candidates, filepath.Join(local, "omp", name))
		}
		if strings.EqualFold(name, "agy.exe") {
			candidates = append(candidates, filepath.Join(local, "agy", "bin", name))
		}
	}
	if home, err := effectiveHomeLookup(); err == nil && filepath.IsAbs(home) {
		candidates = append(candidates, filepath.Join(home, "bin", name))
		if strings.EqualFold(name, "grok.exe") {
			candidates = append(candidates, filepath.Join(home, ".grok", "bin", name))
		}
	}
	if root := os.Getenv("SystemRoot"); filepath.IsAbs(root) {
		candidates = append(candidates, filepath.Join(root, "System32", name))
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(dir) {
			candidates = append(candidates, filepath.Join(dir, name))
		}
	}
	for _, candidate := range candidates {
		candidate = filepath.Clean(candidate)
		if !trustedWindowsPath(candidate) {
			continue
		}
		identity, ok := inspectWindowsFile(candidate, true)
		if !ok {
			continue
		}
		windowsLauncherPins.Lock()
		if pinned, exists := windowsLauncherPins.byPath[candidate]; exists && pinned != identity {
			windowsLauncherPins.Unlock()
			continue
		}
		windowsLauncherPins.byPath[candidate] = identity
		windowsLauncherPins.Unlock()
		return candidate, nil
	}
	return "", fmt.Errorf("trusted launcher %q not found", name)
}

func trustedPath(path string) bool {
	if !trustedWindowsPath(path) {
		return false
	}
	abs := filepath.Clean(path)
	current := filepath.VolumeName(abs) + string(filepath.Separator)
	for _, component := range strings.Split(strings.TrimPrefix(abs, current), string(filepath.Separator)) {
		if component == "" {
			continue
		}
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	identity, ok := inspectWindowsFile(abs, false)
	if !ok {
		return false
	}
	windowsLauncherPins.Lock()
	pinned, exists := windowsLauncherPins.byPath[abs]
	windowsLauncherPins.Unlock()
	return !exists || pinned == identity
}

func trustedWindowsPath(path string) bool {
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".exe") || inCurrentProjectWindows(path) || !inTrustedWindowsRoot(path) {
		return false
	}
	abs := filepath.Clean(path)
	current := filepath.VolumeName(abs) + string(filepath.Separator)
	for _, component := range strings.Split(strings.TrimPrefix(abs, current), string(filepath.Separator)) {
		if component == "" {
			continue
		}
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	return true
}

func inspectWindowsFile(path string, reusePinned bool) (windowsIdentity, bool) {
	var zero windowsIdentity
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !isExecutable(info) {
		return zero, false
	}
	metadata := windowsIdentity{size: info.Size(), modTime: info.ModTime().UnixNano()}
	if reusePinned {
		windowsLauncherPins.Lock()
		pinned, exists := windowsLauncherPins.byPath[filepath.Clean(path)]
		windowsLauncherPins.Unlock()
		if exists && sameWindowsMetadata(pinned, metadata) {
			return pinned, true
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return zero, false
	}
	hash := sha256.New()
	_, copyErr := io.Copy(hash, file)
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		return zero, false
	}
	var digest [32]byte
	copy(digest[:], hash.Sum(nil))
	metadata.digest = digest
	return metadata, true
}

func sameWindowsMetadata(a, b windowsIdentity) bool {
	return a.size == b.size && a.modTime == b.modTime
}

func inTrustedWindowsRoot(path string) bool {
	roots := []string{os.Getenv("SystemRoot"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")}
	if home, err := effectiveHomeLookup(); err == nil {
		roots = append(roots, filepath.Join(home, "bin"))
		if strings.EqualFold(filepath.Clean(path), filepath.Join(home, ".grok", "bin", "grok.exe")) {
			return true
		}
	}
	cleanPath := filepath.Clean(path)
	for _, root := range roots {
		if !filepath.IsAbs(root) {
			continue
		}
		rel, err := filepath.Rel(filepath.Clean(root), cleanPath)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func inCurrentProjectWindows(path string) bool {
	cwd, err := os.Getwd()
	if err != nil {
		return false
	}
	root := cwd
	for dir := cwd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			root = dir
			break
		}
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			root = dir
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	rel, err := filepath.Rel(root, filepath.Clean(path))
	return err == nil && (rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))))
}
