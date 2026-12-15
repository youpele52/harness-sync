package syncer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"harness-sync/internal/jsoncheck"
	"harness-sync/internal/state"
)

// InstalledRelease identifies installer-managed binaries without executing them.
// A mismatched receipt must not fall through to a different install method.
func InstalledRelease(path string) (string, string, error) {
	if filepath.Base(path) != "hs" && filepath.Base(path) != "hs.exe" {
		return "", "", nil
	}
	receipt := filepath.Join(filepath.Dir(path), ".hs-install", "receipt.json")
	prior, err := observe(receipt, false)
	if err != nil {
		return "", "", err
	}
	old, err := observeRelease(path)
	if err != nil {
		return "", "", err
	}
	if !prior.Exists {
		if old.Exists && old.Object.ContentSHA256 == initialRelease[runtime.GOOS+"-"+runtime.GOARCH] {
			return "v0.1.0", "", nil
		}
		return "", "", nil
	}
	var r installReceipt
	data, err := readFile(receipt)
	if err != nil || json.Unmarshal(data, &r) != nil || !filepath.IsAbs(r.StateDir) {
		return "", "", fmt.Errorf("invalid installation receipt")
	}
	if err = checkInstalled(path, receipt, r.StateDir, r.Version, old, prior); err != nil {
		return "", "", err
	}
	return r.Version, r.StateDir, nil
}

type NoticeSettings struct {
	Disabled    bool  `json:"disabled"`
	LastAttempt int64 `json:"last_attempt"`
}

func ReadNoticeSettings(dir string) (NoticeSettings, error) {
	var settings NoticeSettings
	path := filepath.Join(dir, "release-notices.json")
	item, err := observe(path, false)
	if err != nil || !item.Exists {
		return settings, err
	}
	data, err := readFile(path)
	if err != nil || digest(data) != item.Object.ContentSHA256 || jsoncheck.Validate(data) != nil || json.Unmarshal(data, &settings) != nil {
		return settings, fmt.Errorf("invalid release notification settings")
	}
	return settings, nil
}

func ChangeNotices(dir string, enabled *bool) (bool, error) {
	changed := false
	err := withLock(dir, func(root *os.Root, lock *state.MutationLock) error {
		path := filepath.Join(dir, "release-notices.json")
		before, err := observe(path, false)
		if err != nil {
			return err
		}
		settings, err := ReadNoticeSettings(dir)
		if err != nil {
			return err
		}
		if enabled != nil {
			settings.Disabled = !*enabled
		} else {
			if settings.Disabled || time.Since(time.Unix(settings.LastAttempt, 0)) < 24*time.Hour {
				return nil
			}
			settings.LastAttempt = time.Now().Unix()
		}
		data, err := json.Marshal(settings)
		if err != nil {
			return err
		}
		if err = lock.Revalidate(root); err != nil {
			return err
		}
		if err = writeState(path, data, before); err != nil {
			return err
		}
		changed = true
		return nil
	})
	return changed, err
}
