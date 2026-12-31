package syncer

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/version"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"harness-sync/internal/jsoncheck"
	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// v0.1.0 predates receipts. Only its published platform digests authorize
// the one-time transition; an unknown installed program is never executed.
var initialRelease = map[string]string{
	"darwin-amd64":  "20925e4d0ad737bafe9cb9ae88302ee4b7e4652c2ead5ce3bc8f0e427d1c2e3c",
	"darwin-arm64":  "52f2716e93842028b50827ded05e8330dbb63a6fedd2819c05123c6e2cc8e390",
	"linux-amd64":   "b536aff1da9f8aa5bbc16aeb891d835bed88b85eaf47871e54e492b9252e2893",
	"linux-arm64":   "90b2f1aff35b2c036b2a9ac99d06ba35556e75aced46f9e0cd0e0a8d245945f4",
	"windows-amd64": "3e2bf69ef0eea72ddcd6de06b00c43b305b7b754ba605c1ab9e808740957d3b5",
	"windows-arm64": "45436128ed7f24c706df7e3fde32820df8fa1da9c43b512a48bc5780141e9732",
}

type installReceipt struct {
	Version  string `json:"version"`
	Path     string `json:"path"`
	Identity string `json:"identity"`
	SHA256   string `json:"sha256"`
	StateDir string `json:"state_dir"`
}

func releaseVersion(tag string) string {
	if !strings.HasPrefix(tag, "v") || strings.Count(tag, ".") != 2 || strings.Trim(tag[1:], "0123456789.") != "" {
		return ""
	}
	v := "go" + tag[1:]
	if !version.IsValid(v) {
		return ""
	}
	return v
}

func checkInstalled(path, receipt, stateDir, tag string, old, prior plan.ObservedOutput) error {
	if !old.Exists || old.Object.Kind != "file" {
		return fmt.Errorf("upgrade requires an existing regular hs binary")
	}
	previous := "v0.1.0"
	if !prior.Exists {
		if initialRelease[runtime.GOOS+"-"+runtime.GOARCH] != old.Object.ContentSHA256 {
			return fmt.Errorf("no installation receipt or matching v0.1.0 release; refusing to replace %s", path)
		}
	} else {
		data, err := readFile(receipt)
		var r installReceipt
		if err != nil || digest(data) != prior.Object.ContentSHA256 || jsoncheck.Validate(data) != nil || json.Unmarshal(data, &r) != nil || r.Path != path || !securefs.SameObject(r.Identity, old.Object.Identity) || r.SHA256 != old.Object.ContentSHA256 || r.StateDir != stateDir || releaseVersion(r.Version) == "" {
			return fmt.Errorf("installed hs, its receipt or state directory changed; refusing upgrade")
		}
		previous = r.Version
	}
	if version.Compare(releaseVersion(tag), releaseVersion(previous)) < 0 {
		return fmt.Errorf("refusing downgrade from %s to %s", previous, tag)
	}
	return nil
}

// The verified download runs from a temporary directory. Copy it to a new
// file so Windows never needs to rename the currently running executable.
func InstallRelease(dir, stateDir, tag, expected string, upgrade bool, refresh func() error) (string, error) {
	if releaseVersion(tag) == "" || !filepath.IsAbs(dir) || !filepath.IsAbs(stateDir) {
		return "", fmt.Errorf("invalid release or installation path")
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(exe)
	if err != nil || digest(data) != expected {
		return "", fmt.Errorf("running installer binary differs from release checksum")
	}
	name := "hs"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	private := filepath.Join(dir, ".hs-install")
	receipt := filepath.Join(private, "receipt.json")
	err = withLock(private, func(root *os.Root, lock *state.MutationLock) error {
		old, err := observeRelease(path)
		if err != nil {
			return err
		}
		prior, err := observe(receipt, false)
		if err != nil {
			return err
		}
		if upgrade {
			if err = checkInstalled(path, receipt, stateDir, tag, old, prior); err != nil {
				return err
			}
		} else if old.Exists || prior.Exists {
			return fmt.Errorf("Refusing to overwrite %s or its receipt", path)
		}
		publish := func() error {
			if err := lock.Revalidate(root); err != nil {
				return err
			}
			if old.Exists && old.Object.ContentSHA256 == expected {
				return nil
			}
			return publishRelease(path, receipt, stateDir, tag, expected, data, old, prior)
		}
		if upgrade {
			if err := WithBundleLock(stateDir, publish); err != nil {
				return err
			}
			// Serialize through the refresh so an earlier installer cannot
			// restore its bundle after a newer upgrade has already finished.
			return refresh()
		}
		return publish()
	})
	return path, err
}

func observeRelease(path string) (plan.ObservedOutput, error) {
	return observeLimit(path, false, 128<<20)
}

func publishRelease(path, receipt, stateDir, tag, expected string, data []byte, old, prior plan.ObservedOutput) (err error) {
	dir := filepath.Dir(receipt)
	stage := filepath.Join(dir, "new-"+token()+filepath.Ext(path))
	if err = writeNew(stage, data); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		if err = os.Chmod(stage, 0700); err != nil {
			return err
		}
	}
	prepared, err := observeRelease(stage)
	if err != nil || prepared.Object.ContentSHA256 != expected {
		return fmt.Errorf("cannot verify staged executable")
	}
	id, closeStage, err := pinStage(stage, prepared.Object.Identity, false)
	if err != nil {
		return err
	}
	defer closeStage()
	backup := ""
	if old.Exists {
		backup = filepath.Join(dir, "previous-"+token()+filepath.Ext(path))
		if err = exclusive(path, backup); err != nil {
			return fmt.Errorf("cannot move installed hs; stop active processes: %w", err)
		}
		defer func() {
			if err != nil {
				if restore := exclusive(backup, path); restore != nil {
					err = errors.Join(err, fmt.Errorf("previous executable preserved at %s: %w", backup, restore))
				}
			}
		}()
		moved, e := observeRelease(backup)
		if e != nil || !sameEvidence(moved, old) {
			return fmt.Errorf("installed executable changed during upgrade")
		}
	}
	if err = exclusive(stage, path); err != nil {
		return err
	}
	defer func() {
		if err == nil {
			return
		}
		actual, e := observeRelease(path)
		identity, idErr := id()
		if e == nil && idErr == nil && actual.Object.Identity == identity && actual.Object.ContentSHA256 == expected {
			err = errors.Join(err, exclusive(path, stage))
		}
	}()
	actual, err := observeRelease(path)
	identity, idErr := id()
	if err != nil || idErr != nil || actual.Object.Identity != identity || actual.Object.ContentSHA256 != expected {
		return fmt.Errorf("installed release failed verification")
	}
	if err = syncDir(filepath.Dir(path)); err != nil {
		return err
	}
	record, err := json.Marshal(installReceipt{tag, path, identity, expected, stateDir})
	if err != nil {
		return err
	}
	if err = writeState(receipt, record, prior); err != nil {
		if current, e := readFile(receipt); e == nil && digest(current) == digest(record) {
			return nil
		}
		return err
	}
	return nil
}
