package pi

import (
	"encoding/json"
	"fmt"
)

// SkillEntries reads only the settings skills array. Unsupported shapes are
// reported rather than interpreted as proof of absence.
func SkillEntries(settings []byte) ([]string, error) {
	if !json.Valid(settings) || !uniqueKeys(settings) {
		return nil, fmt.Errorf("settings must be a JSON object with unique keys")
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(settings, &object) != nil || object == nil {
		return nil, fmt.Errorf("settings must be an object")
	}
	value, found, err := objectValue(settings, "skills")
	if err != nil {
		return nil, err
	}
	if !found {
		return []string{}, nil
	}
	items, _, err := skillItems(settings[value.start:value.end], value.start)
	return items, err
}
