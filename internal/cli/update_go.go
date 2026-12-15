package cli

import (
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"harness-sync/internal/syncer"
)

const goModulePath = "harness-sync"

// goUpdate rebuilds an installed source binary from a trusted local checkout.
func goUpdate(ctx context.Context, exe, sourceDir string, check bool) (string, error) {
	exe, err := filepath.Abs(exe)
	if err != nil {
		return "", fmt.Errorf("resolve executable: %w", err)
	}
	binary, err := inspectGoInstall(exe)
	if err != nil {
		return "", err
	}
	if sourceDir == "" {
		sourceDir = compiledSourceRoot()
	}
	if sourceDir == "" {
		return "", fmt.Errorf("cannot locate the matching source checkout; provide --source-dir")
	}
	sourceDir, err = filepath.Abs(sourceDir)
	if err != nil {
		return "", fmt.Errorf("resolve source directory: %w", err)
	}
	if err := validateGoSource(sourceDir, binary); err != nil {
		return "", err
	}
	if check {
		if err := refuseActiveWatch(); err != nil {
			return "", err
		}
		return fmt.Sprintf("Go source checkout is ready to rebuild %s from %s; no files changed", filepath.Base(exe), sourceDir), nil
	}
	stateDir, err := preferenceDir("")
	if err != nil {
		return "", err
	}
	var detail string
	err = syncer.WithBundleLock(stateDir, func() error {
		var updateErr error
		detail, updateErr = rebuildGoBinary(ctx, exe, sourceDir, binary)
		return updateErr
	})
	if err != nil {
		return "", err
	}
	return detail, nil
}

type goInstall struct {
	packagePath string
	name        string
	fingerprint [32]byte
	info        os.FileInfo
}

func inspectGoInstall(exe string) (goInstall, error) {
	var result goInstall
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return result, fmt.Errorf("resolve installed executable: %w", err)
	}
	if !samePath(resolved, exe) {
		return result, fmt.Errorf("refusing to update a symlinked executable")
	}
	info, err := os.Stat(exe)
	if err != nil || !isExecutableFile(exe, info) {
		return result, fmt.Errorf("not an executable regular file: %s", exe)
	}
	configuredBins, err := goBinaryDirectories()
	if err != nil {
		return result, err
	}
	inGoBin := false
	for _, dir := range configuredBins {
		if samePath(filepath.Dir(exe), dir) {
			inGoBin = true
			break
		}
	}
	if !inGoBin {
		return result, fmt.Errorf("executable is not in the configured Go GOBIN or GOPATH/bin")
	}
	name := filepath.Base(exe)
	if runtime.GOOS == "windows" {
		name = strings.TrimSuffix(strings.ToLower(name), ".exe")
	}
	if name != "hs" && name != "harness-sync" {
		return result, fmt.Errorf("unsupported Go executable name %q", name)
	}
	bi, err := buildinfo.ReadFile(exe)
	if err != nil {
		return result, fmt.Errorf("read Go build information: %w", err)
	}
	packagePath := goModulePath + "/cmd/" + name
	if bi.Path != packagePath {
		return result, fmt.Errorf("refusing to update unknown Go program %q", bi.Path)
	}
	if isReleaseGoBuild(bi) {
		return result, fmt.Errorf("refusing to update release-tagged Go build %q", bi.Main.Version)
	}
	content, err := os.ReadFile(exe)
	if err != nil {
		return result, err
	}
	result = goInstall{packagePath: packagePath, name: name, fingerprint: sha256.Sum256(content), info: info}
	return result, nil
}

func goBinaryDirectories() ([]string, error) {
	readEnv := func(name string) (string, error) {
		output, err := exec.Command("go", "env", name).Output()
		if err != nil {
			return "", fmt.Errorf("read Go %s: %w", name, err)
		}
		return strings.TrimSpace(string(output)), nil
	}
	gobin, err := readEnv("GOBIN")
	if err != nil {
		return nil, err
	}
	gopath, err := readEnv("GOPATH")
	if err != nil {
		return nil, err
	}
	var dirs []string
	if gobin != "" {
		dirs = append(dirs, gobin)
	} else {
		for _, path := range filepath.SplitList(gopath) {
			dirs = append(dirs, filepath.Join(path, "bin"))
		}
	}
	for i, dir := range dirs {
		absolute, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		dirs[i] = filepath.Clean(absolute)
	}
	return dirs, nil
}

func compiledSourceRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok || file == "" || !filepath.IsAbs(file) {
		return ""
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func validateGoSource(root string, binary goInstall) error {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root {
		return fmt.Errorf("source directory must be a clean absolute path")
	}
	module, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil || !strings.Contains(string(module), "module "+goModulePath+"\n") {
		return fmt.Errorf("source directory is not a harness-sync module checkout")
	}
	commandDir := filepath.Join(root, "cmd", binary.name)
	entries, err := os.ReadDir(commandDir)
	if err != nil {
		return fmt.Errorf("source checkout is missing %s: %w", binary.packagePath, err)
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			return nil
		}
	}
	return fmt.Errorf("source checkout is missing Go files for %s", binary.packagePath)
}

func refuseActiveWatch() error {
	dir, err := preferenceDir("")
	if err != nil {
		return err
	}
	status, err := syncer.ReadWatchStatus(dir)
	if err != nil {
		return fmt.Errorf("cannot verify watch status: %w", err)
	}
	if status.Status != "stopped" {
		return fmt.Errorf("an active or unresponsive watch blocks Go updates; stop it and retry")
	}
	return nil
}

func rebuildGoBinary(ctx context.Context, exe, sourceDir string, original goInstall) (string, error) {
	stage, err := os.MkdirTemp(filepath.Dir(exe), ".harness-sync-update-")
	if err != nil {
		return "", fmt.Errorf("create private build directory: %w", err)
	}
	defer os.RemoveAll(stage)
	command := exec.CommandContext(ctx, "go", "install", "-mod=readonly", "./cmd/"+original.name)
	command.Dir = sourceDir
	command.Env = append(os.Environ(), "GOBIN="+stage)
	if output, err := command.CombinedOutput(); err != nil {
		return "", fmt.Errorf("build Go update: %w: %s", err, strings.TrimSpace(string(output)))
	}
	candidate := filepath.Join(stage, executableName(original.name))
	if _, err := inspectStagedBinary(candidate, original); err != nil {
		return "", err
	}
	if err := verifyOriginal(exe, original); err != nil {
		return "", err
	}
	backup := filepath.Join(filepath.Dir(exe), "."+filepath.Base(exe)+".backup-"+filepath.Base(stage))
	if err := syncer.MoveBundle(exe, backup); err != nil {
		return "", fmt.Errorf("preserve existing executable: %w", err)
	}
	if err := syncer.MoveBundle(candidate, exe); err != nil {
		restoreErr := restoreOriginalCopy(backup, exe, original.info.Mode())
		return "", errors.Join(fmt.Errorf("install rebuilt executable: %w", err), fmt.Errorf("original backup retained at %s", backup), restoreErr)
	}
	if err := os.Remove(backup); err != nil {
		return fmt.Sprintf("Updated %s from %s; backup retained at %s", filepath.Base(exe), sourceDir, backup), nil
	}
	return fmt.Sprintf("Updated %s from %s", filepath.Base(exe), sourceDir), nil
}

func inspectStagedBinary(candidate string, original goInstall) (os.FileInfo, error) {
	info, err := os.Stat(candidate)
	if err != nil || !isExecutableFile(candidate, info) {
		return nil, fmt.Errorf("Go build did not produce an executable candidate")
	}
	bi, err := buildinfo.ReadFile(candidate)
	if err != nil || bi.Path != original.packagePath {
		return nil, fmt.Errorf("built candidate is not %s", original.packagePath)
	}
	return info, nil
}

func verifyOriginal(exe string, original goInstall) error {
	current, err := os.Stat(exe)
	if err != nil || !os.SameFile(original.info, current) {
		return fmt.Errorf("installed executable changed during update; refusing replacement")
	}
	content, err := os.ReadFile(exe)
	if err != nil || sha256.Sum256(content) != original.fingerprint {
		return fmt.Errorf("installed executable changed during update; refusing replacement")
	}
	return nil
}

func executableName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func isExecutableFile(path string, info os.FileInfo) bool {
	if info == nil || !info.Mode().IsRegular() {
		return false
	}
	return runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(path), ".exe") || info.Mode().Perm()&0111 != 0
}

// macOS exposes temporary and per-user cache directories via system aliases.
func macSystemPath(path string) string {
	if runtime.GOOS == "darwin" {
		for _, alias := range []string{"/var", "/tmp", "/etc"} {
			if path == alias || strings.HasPrefix(path, alias+"/") {
				if target, err := filepath.EvalSymlinks(alias); err == nil && target == "/private"+alias {
					return "/private" + path
				}
			}
		}
	}
	return path
}

func samePath(left, right string) bool {
	left, _ = filepath.Abs(left)
	right, _ = filepath.Abs(right)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
	}
	return macSystemPath(filepath.Clean(left)) == macSystemPath(filepath.Clean(right))
}

func isReleaseGoBuild(info *buildinfo.BuildInfo) bool {
	checkout := false
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" && setting.Value != "" {
			checkout = true
		}
		if setting.Key == "vcs.tag" && setting.Value != "" || setting.Key == "-trimpath" && setting.Value == "true" {
			return true
		}
	}
	// Go stamps a clean checkout at a tag with that exact module version.
	if checkout && info.Main.Sum == "" {
		return false
	}
	version := info.Main.Version
	return strings.HasPrefix(version, "v") && !strings.Contains(version, "-")
}

func restoreOriginalCopy(backup, exe string, mode os.FileMode) error {
	source, err := os.Open(backup)
	if err != nil {
		return fmt.Errorf("cannot reopen original backup: %w", err)
	}
	defer source.Close()
	restore, err := os.CreateTemp(filepath.Dir(exe), ".harness-sync-restore-")
	if err != nil {
		return fmt.Errorf("cannot stage original restoration: %w", err)
	}
	path := restore.Name()
	defer os.Remove(path)
	if err := restore.Chmod(mode); err != nil {
		restore.Close()
		return fmt.Errorf("cannot set restored executable mode: %w", err)
	}
	if _, err := io.Copy(restore, source); err != nil {
		restore.Close()
		return fmt.Errorf("cannot copy original executable: %w", err)
	}
	if err := restore.Sync(); err != nil {
		restore.Close()
		return fmt.Errorf("cannot sync restored executable: %w", err)
	}
	if err := restore.Close(); err != nil {
		return fmt.Errorf("cannot close restored executable: %w", err)
	}
	if err := syncer.MoveBundle(path, exe); err != nil {
		return fmt.Errorf("original backup retained; could not restore executable path: %w", err)
	}
	return nil
}
