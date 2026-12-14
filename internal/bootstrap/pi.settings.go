package bootstrap

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
)

func backupSettings(backupRoot *os.Root, contents []byte) (string, error) {
	for attempt := 0; attempt < 8; attempt++ {
		var random [12]byte
		if _, err := rand.Read(random[:]); err != nil {
			return "", fmt.Errorf("could not generate a Pi settings backup name: %w", err)
		}
		name := "pi-settings-" + hex.EncodeToString(random[:]) + ".json"
		file, err := backupRoot.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("could not create Pi settings backup: %w", err)
		}
		if _, err := io.Copy(file, bytes.NewReader(contents)); err != nil {
			file.Close()
			backupRoot.Remove(name)
			return "", fmt.Errorf("could not write Pi settings backup: %w", err)
		}
		if err := file.Sync(); err != nil {
			file.Close()
			backupRoot.Remove(name)
			return "", fmt.Errorf("could not sync Pi settings backup: %w", err)
		}
		if err := file.Close(); err != nil {
			backupRoot.Remove(name)
			return "", fmt.Errorf("could not close Pi settings backup: %w", err)
		}
		return name, nil
	}
	return "", errors.New("could not allocate a unique Pi settings backup name")
}

func verifySettings(root *os.Root, before []byte, existed bool) error {
	after, nowExists, err := readSettings(root)
	if err != nil {
		return err
	}
	if !existed {
		if !nowExists {
			return nil
		}
		created, decodeErr := decodeSettings(after)
		if decodeErr != nil || len(created) != 1 {
			return errors.New("Pi bootstrap created settings.json with unrelated settings")
		}
		packages, found := created["packages"]
		items, ok := packages.([]any)
		if !found || !ok || !allStrings(items) || !onlyPinnedPackages(items) {
			return errors.New("Pi bootstrap created settings.json with unrelated packages or settings")
		}
		return nil
	}
	if !nowExists {
		return errors.New("Pi bootstrap unexpectedly removed settings.json")
	}
	beforeSettings, err := decodeSettings(before)
	if err != nil {
		return err
	}
	afterSettings, err := decodeSettings(after)
	if err != nil {
		return err
	}
	beforePackages, beforeHasPackages := beforeSettings["packages"]
	afterPackages, afterHasPackages := afterSettings["packages"]
	delete(beforeSettings, "packages")
	delete(afterSettings, "packages")
	if !reflect.DeepEqual(beforeSettings, afterSettings) {
		return errors.New("Pi bootstrap changed unrelated Pi settings; the original backup was retained")
	}
	if !packagesPreserved(beforePackages, beforeHasPackages, afterPackages, afterHasPackages) {
		return errors.New("Pi bootstrap changed unrelated Pi packages; the original backup was retained")
	}
	return nil
}

func decodeSettings(data []byte) (map[string]any, error) {
	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil || settings == nil {
		return nil, errors.New("Pi settings must be a JSON object")
	}
	return settings, nil
}

func validatePackages(settings []byte) error {
	object, err := decodeSettings(settings)
	if err != nil {
		return err
	}
	packages, exists := object["packages"]
	if !exists {
		return nil
	}
	items, ok := packages.([]any)
	if !ok || !allStrings(items) {
		return errors.New("Pi settings packages must be an array of strings before bootstrap")
	}
	return nil
}

func packagesPreserved(before any, beforeExists bool, after any, afterExists bool) bool {
	if !beforeExists {
		if !afterExists {
			return true
		}
		items, ok := after.([]any)
		return ok && allStrings(items) && onlyPinnedPackages(items)
	}
	oldItems, oldOK := before.([]any)
	newItems, newOK := after.([]any)
	if !oldOK || !newOK || !allStrings(oldItems) || !allStrings(newItems) {
		return false
	}
	oldIndex := 0
	addedPinned := false
	for _, item := range newItems {
		if oldIndex < len(oldItems) && reflect.DeepEqual(item, oldItems[oldIndex]) {
			oldIndex++
			continue
		}
		if item != piPackage || addedPinned {
			return false
		}
		addedPinned = true
	}
	return oldIndex == len(oldItems)
}

func allStrings(items []any) bool {
	for _, item := range items {
		if _, ok := item.(string); !ok {
			return false
		}
	}
	return true
}

func onlyPinnedPackages(items []any) bool {
	if len(items) > 1 {
		return false
	}
	for _, item := range items {
		if item != piPackage {
			return false
		}
	}
	return true
}
