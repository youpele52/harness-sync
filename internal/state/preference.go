package state

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// Preference is stored independently of destination ownership and last apply.
type Preference struct {
	Version int    `json:"version"`
	Source  string `json:"source"`
}

// ParsePreference treats only an explicitly absent file as unset; an
// invalid or unreadable configured preference must never silently fall back.
func ParsePreference(data []byte, absent bool) (Preference, error) {
	if absent {
		if len(data) != 0 {
			return Preference{}, fmt.Errorf("absent preference cannot contain data")
		}
		return Preference{Version: 1}, nil
	}
	if err := uniqueJSON(data); err != nil {
		return Preference{}, fmt.Errorf("invalid source preference: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var preference Preference
	if err := decoder.Decode(&preference); err != nil {
		return Preference{}, fmt.Errorf("invalid source preference: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return Preference{}, fmt.Errorf("source preference contains trailing data")
	}
	if preference.Version != 1 || !Known(preference.Source) {
		return Preference{}, fmt.Errorf("invalid source preference")
	}
	return preference, nil
}

// NewPreference constructs a preference without changing ownership or writing
// state. An absent preference is distinct from an explicit selection.
func NewPreference(source string) (Preference, error) {
	if err := checkActive(source); err != nil {
		return Preference{}, err
	}
	return Preference{Version: 1, Source: source}, nil
}

// EncodePreference serializes a validated preference; it does not persist it.
func EncodePreference(preference Preference) ([]byte, error) {
	if preference.Version != 1 || !Active(preference.Source) {
		return nil, fmt.Errorf("invalid source preference")
	}
	data, err := json.Marshal(preference)
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// ResolveSource selects a one-run override without modifying the preference.
func ResolveSource(preference Preference, override string) (string, error) {
	if preference.Version != 1 || preference.Source != "" && !Known(preference.Source) {
		return "", fmt.Errorf("invalid source preference")
	}
	if override != "" {
		if err := checkActive(override); err != nil {
			return "", err
		}
		return override, nil
	}
	if preference.Source == "" {
		return "", fmt.Errorf("no default source; run hs interactively, use hs source set HARNESS, or pass --source HARNESS")
	}
	if err := RetiredError(preference.Source); err != nil {
		return "", err
	}
	return preference.Source, nil
}
