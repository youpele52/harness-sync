//go:build !windows

package handoff

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
)

var launcherPins = struct {
	sync.Mutex
	byPath map[string]fileIdentity
}{byPath: make(map[string]fileIdentity)}

type fileIdentity struct {
	dev, ino uint64
	mode     os.FileMode
	size     int64
	modTime  int64
	uid      uint32
	digest   [32]byte
}

func trustedLauncher(name string) (string, error) {
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\\`) {
		return "", fmt.Errorf("invalid launcher name %q", name)
	}
	candidates := make([]string, 0, 8)
	for _, dir := range preferredLauncherDirs() {
		candidates = append(candidates, filepath.Join(dir, name))
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(dir) {
			candidates = append(candidates, filepath.Join(dir, name))
		}
	}
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		candidate = filepath.Clean(candidate)
		if _, ok := seen[candidate]; ok {
			continue
		}
		seen[candidate] = struct{}{}
		if pinLauncher(candidate) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("trusted launcher %q not found", name)
}

func pinLauncher(path string) bool {
	identity, ok := inspectTrustedFile(path, true)
	if !ok {
		return false
	}
	launcherPins.Lock()
	defer launcherPins.Unlock()
	if pinned, exists := launcherPins.byPath[path]; exists && pinned != identity {
		return false
	}
	launcherPins.byPath[path] = identity
	return true
}

func trustedPath(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	identity, ok := inspectTrustedFile(path, false)
	if !ok {
		return false
	}
	launcherPins.Lock()
	pinned, exists := launcherPins.byPath[filepath.Clean(path)]
	launcherPins.Unlock()
	return !exists || pinned == identity
}

func inspectTrustedFile(path string, reusePinned bool) (fileIdentity, bool) {
	var zero fileIdentity
	abs, err := filepath.Abs(path)
	if err != nil || abs != filepath.Clean(path) || inCurrentProject(abs) {
		return zero, false
	}
	if !trustedDirectory(filepath.Dir(abs)) {
		return zero, false
	}
	info, err := os.Lstat(abs)
	if err != nil || !info.Mode().IsRegular() || !isExecutable(info) || info.Mode().Perm()&0022 != 0 || !safeOwner(info) {
		return zero, false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return zero, false
	}
	metadata := fileIdentity{dev: uint64(stat.Dev), ino: uint64(stat.Ino), mode: info.Mode(), size: info.Size(), modTime: info.ModTime().UnixNano(), uid: stat.Uid}
	if reusePinned {
		launcherPins.Lock()
		pinned, exists := launcherPins.byPath[abs]
		launcherPins.Unlock()
		if exists && sameUnixMetadata(pinned, metadata) {
			return pinned, true
		}
	}
	file, err := os.Open(abs)
	if err != nil {
		return zero, false
	}
	digest := sha256.New()
	_, copyErr := io.Copy(digest, file)
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		return zero, false
	}
	var sum [32]byte
	copy(sum[:], digest.Sum(nil))
	metadata.digest = sum
	return metadata, true
}

func sameUnixMetadata(a, b fileIdentity) bool {
	return a.dev == b.dev && a.ino == b.ino && a.mode == b.mode && a.size == b.size && a.modTime == b.modTime && a.uid == b.uid
}

func trustedDirectory(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	for {
		info, err := os.Lstat(path)
		if err != nil || !safeDirectory(info) {
			return false
		}
		parent := filepath.Dir(path)
		if parent == path {
			return true
		}
		path = parent
	}
}

func safeDirectory(info os.FileInfo) bool {
	return info.IsDir() && info.Mode().Perm()&0022 == 0 && safeOwner(info)
}

func safeOwner(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && (stat.Uid == 0 || stat.Uid == uint32(os.Geteuid()))
}

func inCurrentProject(path string) bool {
	cwd, err := os.Getwd()
	if err != nil {
		return true
	}
	cwd, err = filepath.Abs(cwd)
	if err != nil {
		return true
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
	rel, err := filepath.Rel(root, path)
	return err != nil || (rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))))
}

func preferredLauncherDirs() []string {
	home, _ := effectiveHomeLookup()
	dirs := []string{"/usr/bin", "/bin", "/usr/local/bin"}
	if runtime.GOOS == "darwin" {
		dirs = append(dirs, "/opt/homebrew/bin")
	}
	if home != "" && filepath.IsAbs(home) {
		dirs = append(dirs, filepath.Join(home, ".local", "bin"), filepath.Join(home, "bin"))
	}
	return dirs
}
