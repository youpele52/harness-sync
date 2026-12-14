package pi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// OwnedSkillEntry is a previously verified array slot from a validated
// ownership record. The caller must independently verify the settings file's
// identity and the record's provenance before treating this as owned.
type OwnedSkillEntry struct {
	Index    int
	Value    string
	Verified bool
}

// SettingsPreview contains prospective bytes only. No settings are written,
// backed up, journaled, claimed, or authorized by this function.
type SettingsPreview struct {
	Action          string
	Before          string
	After           string
	ExistingUnowned bool
	OtherEntries    []string
	OtherFields     []string
	Result          []byte
}

type span struct{ start, end int }

// PreviewSkillSetting preserves unrelated settings bytes and array ordering.
// Unowned equivalent paths are left untouched and never adopted.
func PreviewSkillSetting(settings []byte, owned *OwnedSkillEntry, desired string) (SettingsPreview, error) {
	if strings.TrimSpace(desired) == "" {
		return SettingsPreview{}, fmt.Errorf("skill path is required")
	}
	if !json.Valid(settings) || !uniqueKeys(settings) {
		return SettingsPreview{}, fmt.Errorf("settings must be a JSON object with unique keys")
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(settings, &object) != nil || object == nil {
		return SettingsPreview{}, fmt.Errorf("settings must be an object")
	}
	value, found, err := objectValue(settings, "skills")
	if err != nil {
		return SettingsPreview{}, err
	}
	quoted, _ := json.Marshal(desired)
	result := SettingsPreview{Action: "unchanged", Before: "", After: desired, OtherEntries: []string{}, OtherFields: []string{}, Result: append([]byte{}, settings...)}
	for key := range object {
		if key != "skills" {
			result.OtherFields = append(result.OtherFields, key)
		}
	}
	sort.Strings(result.OtherFields)
	if !found {
		if owned != nil {
			return SettingsPreview{}, fmt.Errorf("owned skills entry is missing")
		}
		end := len(settings) - 1
		for end >= 0 && isSpace(settings[end]) {
			end--
		}
		if end < 0 || settings[end] != '}' {
			return SettingsPreview{}, fmt.Errorf("settings must be an object")
		}
		prefix := ""
		if len(object) > 0 {
			prefix = ","
		}
		insert := []byte(prefix + `"skills":[` + string(quoted) + `]`)
		result.Result = replaceSpan(settings, span{end, end}, insert)
		result.Action = "insert"
		return result, nil
	}
	items, spans, err := skillItems(settings[value.start:value.end], value.start)
	if err != nil {
		return SettingsPreview{}, err
	}
	if owned != nil {
		if !owned.Verified || owned.Index < 0 || owned.Index >= len(items) || items[owned.Index] != owned.Value {
			return SettingsPreview{}, fmt.Errorf("owned skills entry cannot be verified")
		}
		for i, item := range items {
			if i != owned.Index {
				result.OtherEntries = append(result.OtherEntries, item)
			}
		}
		result.Before = owned.Value
		if owned.Value == desired {
			return result, nil
		}
		result.Result = replaceSpan(settings, spans[owned.Index], quoted)
		result.Action = "replace"
		return result, nil
	}
	result.OtherEntries = append(result.OtherEntries, items...)
	if slices.Contains(items, desired) {
		result.Before = desired
		result.ExistingUnowned = true
		return result, nil
	}
	end := value.end - 1
	for end > value.start && isSpace(settings[end]) {
		end--
	}
	if settings[end] != ']' {
		return SettingsPreview{}, fmt.Errorf("skills must be an array")
	}
	prefix := ""
	if len(items) > 0 {
		prefix = ","
	}
	result.Result = replaceSpan(settings, span{end, end}, append([]byte(prefix), quoted...))
	result.Action = "insert"
	return result, nil
}

func objectValue(data []byte, target string) (span, bool, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return span{}, false, fmt.Errorf("settings must be an object")
	}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return span{}, false, err
		}
		start := int(decoder.InputOffset())
		for start < len(data) && (isSpace(data[start]) || data[start] == ':') {
			start++
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return span{}, false, err
		}
		if key == target {
			return span{start, int(decoder.InputOffset())}, true, nil
		}
	}
	return span{}, false, nil
}

func skillItems(data []byte, offset int) ([]string, []span, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('[') {
		return nil, nil, fmt.Errorf("skills must be an array of strings")
	}
	var items []string
	var spans []span
	for decoder.More() {
		start := int(decoder.InputOffset())
		for start < len(data) && (isSpace(data[start]) || data[start] == ',') {
			start++
		}
		if start >= len(data) || data[start] != '"' {
			return nil, nil, fmt.Errorf("skills must be an array of strings")
		}
		var item string
		if err := decoder.Decode(&item); err != nil {
			return nil, nil, fmt.Errorf("skills must be an array of strings")
		}
		items = append(items, item)
		spans = append(spans, span{offset + start, offset + int(decoder.InputOffset())})
	}
	return items, spans, nil
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\r' || b == '\n' }
func replaceSpan(data []byte, s span, replacement []byte) []byte {
	result := make([]byte, 0, len(data)-s.end+s.start+len(replacement))
	result = append(result, data[:s.start]...)
	result = append(result, replacement...)
	return append(result, data[s.end:]...)
}
