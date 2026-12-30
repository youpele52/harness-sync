package syncer

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"harness-sync/internal/jsoncheck"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

const assistDirectory = ".assist"
const assistHistoryFile = "history.json"
const assistSettingsFile = "settings.json"
const assistHistoryLimit = 10
const assistHistoryMaxBytes = 64 << 10
const assistMaxAge = 7 * 24 * time.Hour

type assistHistory struct {
	Version int            `json:"version"`
	Records []AssistRecord `json:"records"`
}

func ensureAssistDirectory(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("state directory must be a clean absolute path")
	}
	_, err := os.Lstat(path)
	if err == nil {
		return directory(path, false)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	parent := filepath.Dir(path)
	if parent == path {
		return fmt.Errorf("state directory does not exist")
	}
	if err := ensureAssistDirectory(parent); err != nil {
		return err
	}
	if err := securefs.MkdirPrivate(path); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return directory(path, false)
}

func assistRoot(dir string, create bool) (*os.Root, error) {
	if create {
		if err := ensureAssistDirectory(dir); err != nil {
			return nil, err
		}
	} else if err := directory(dir, false); err != nil {
		return nil, err
	}
	root, err := securefs.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	if err = securefs.CheckStateRoot(root); err != nil {
		root.Close()
		return nil, err
	}
	return root, nil
}

func assistStore(root *os.Root, create bool) (*os.Root, error) {
	if create {
		path := filepath.Join(root.Name(), assistDirectory)
		if err := securefs.MkdirPrivate(path); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	path := filepath.Join(root.Name(), assistDirectory)
	if err := directory(path, false); err != nil {
		return nil, err
	}
	store, err := securefs.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	if err = securefs.CheckStateRoot(store); err != nil {
		store.Close()
		return nil, err
	}
	return store, nil
}

func withAssistStore(dir string, create bool, fn func(*os.Root, *state.MutationLock) error) error {
	root, err := assistRoot(dir, create)
	if err != nil {
		return err
	}
	defer root.Close()
	store, err := assistStore(root, create)
	if err != nil {
		return err
	}
	defer store.Close()
	lock, err := lockAssist(store, create)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	return fn(store, lock)
}

func readAssistFile(root *os.Root, name string, limit int64) ([]byte, error) {
	parent, err := securefs.OpenParentNoFollow(root, name)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	return parent.ReadPrivateRegular(limit)
}

func readAssistSettings(root *os.Root) (AssistSettings, error) {
	data, err := readAssistFile(root, assistSettingsFile, 4096)
	if errors.Is(err, os.ErrNotExist) {
		return AssistSettings{}, nil
	}
	if err != nil {
		return AssistSettings{}, err
	}
	var settings AssistSettings
	if err := decodeAssist(data, &settings); err != nil || !validAssistSettings(settings) {
		return AssistSettings{}, fmt.Errorf("invalid assistance settings")
	}
	return settings, nil
}

func readAssistHistory(root *os.Root) ([]AssistRecord, error) {
	data, err := readAssistFile(root, assistHistoryFile, assistHistoryMaxBytes)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var history assistHistory
	if err := decodeAssist(data, &history); err != nil || history.Version != 1 || len(history.Records) > assistHistoryLimit {
		return nil, fmt.Errorf("invalid assistance history")
	}
	now := time.Now().UTC()
	visible := make([]AssistRecord, 0, len(history.Records))
	seen := make(map[string]bool, len(history.Records))
	for _, record := range history.Records {
		if err := validAssistRecord(record, true); err != nil || record.Time.IsZero() || seen[record.ID] {
			return nil, fmt.Errorf("invalid assistance history record")
		}
		seen[record.ID] = true
		if now.Sub(record.Time) <= assistMaxAge {
			visible = append(visible, record)
		}
	}
	sort.Slice(visible, func(i, j int) bool { return visible[i].Time.After(visible[j].Time) })
	return visible, nil
}

// ReadAssist reads settings and unexpired reports without creating state.
func ReadAssist(dir string) (AssistSettings, []AssistRecord, error) {
	var settings AssistSettings
	var records []AssistRecord
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		return settings, nil, nil
	} else if err != nil {
		return settings, nil, err
	}
	root, err := assistRoot(dir, false)
	if err != nil {
		return settings, nil, err
	}
	defer root.Close()
	storePath := filepath.Join(dir, assistDirectory)
	if _, err := os.Lstat(storePath); errors.Is(err, os.ErrNotExist) {
		return settings, nil, nil
	} else if err != nil {
		return settings, nil, err
	}
	if err := directory(storePath, false); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return settings, nil, nil
		}
		return settings, nil, err
	}
	store, err := securefs.OpenRoot(storePath)
	if err != nil {
		return settings, nil, err
	}
	defer store.Close()
	if err := securefs.CheckStateRoot(store); err != nil {
		return settings, nil, err
	}
	lock, err := lockAssist(store, false)
	if err != nil {
		return settings, nil, err
	}
	defer lock.Close()
	settings, err = readAssistSettings(store)
	if err == nil {
		records, err = readAssistHistory(store)
	}
	return settings, records, err
}

func encodeAssist(value any) ([]byte, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func decodeAssist(data []byte, target any) error {
	if err := jsoncheck.Validate(data); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("trailing assistance data")
	}
	return nil
}

func writeAssistFile(root *os.Root, name string, data []byte) error {
	path := filepath.Join(root.Name(), name)
	prior, err := observe(path, false)
	if err != nil {
		return err
	}
	if prior.Exists && prior.Object.Kind != "file" {
		return fmt.Errorf("assistance file is not regular")
	}
	return writeState(path, data, prior)
}

// ConfigureAssist validates and replaces only the assistance preferences.
func ConfigureAssist(dir string, settings AssistSettings) error {
	if !validAssistSettings(settings) {
		return fmt.Errorf("invalid assistance settings")
	}
	if err := state.RetiredError(settings.Harness); err != nil {
		return err
	}
	data, err := encodeAssist(settings)
	if err != nil {
		return err
	}
	return withAssistStore(dir, true, func(root *os.Root, _ *state.MutationLock) error {
		if _, err := readAssistSettings(root); err != nil {
			return err
		}
		if _, err := readAssistHistory(root); err != nil {
			return err
		}
		return writeAssistFile(root, assistSettingsFile, data)
	})
}

// SaveAssist stores a valid report, applying expiry and ten-report bounds.
func SaveAssist(dir string, record AssistRecord) (AssistRecord, error) {
	var saved AssistRecord
	if err := withAssistStore(dir, true, func(root *os.Root, _ *state.MutationLock) error {
		settings, err := readAssistSettings(root)
		if err != nil {
			return err
		}
		record.ID, record.Time = "", time.Now().UTC()
		if record.OS == "" {
			record.OS = runtime.GOOS
		}
		if record.Arch == "" {
			record.Arch = runtime.GOARCH
		}
		if err := validAssistRecord(record, false); err != nil {
			return err
		}
		if settings.HistoryDisabled {
			return nil
		}
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return err
		}
		record.ID = hex.EncodeToString(id[:])
		previous, err := readAssistHistory(root)
		if err != nil {
			return err
		}
		all := append([]AssistRecord{record}, previous...)
		if len(all) > assistHistoryLimit {
			all = all[:assistHistoryLimit]
		}
		data, err := encodeAssist(assistHistory{Version: 1, Records: all})
		if err != nil {
			return err
		}
		if len(data) > assistHistoryMaxBytes {
			return fmt.Errorf("assistance history exceeds storage limit")
		}
		if err := writeAssistFile(root, assistHistoryFile, data); err != nil {
			return err
		}
		saved = record
		return nil
	}); err != nil {
		return AssistRecord{}, err
	}
	return saved, nil
}

// ClearAssist deletes only the diagnostic history, leaving settings and sync
// ownership, backups, receipts, and pending recovery state untouched.
func ClearAssist(dir string) error {
	if err := directory(dir, false); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	storePath := filepath.Join(dir, assistDirectory)
	if _, err := os.Lstat(storePath); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return withAssistStore(dir, false, func(root *os.Root, lock *state.MutationLock) error {
		if _, err := readAssistHistory(root); err != nil {
			return err
		}
		if err := lock.Revalidate(root); err != nil {
			return err
		}
		if err := root.Remove(assistHistoryFile); errors.Is(err, os.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		return syncDir(filepath.Join(dir, assistDirectory))
	})
}
