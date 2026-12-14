package pi

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestPreviewSkillSettingPreservesUnrelatedBytes(t *testing.T) {
	original := []byte("{\n  \"packages\": [\"x\"],\n  \"skills\": [\"user\", \"old\", \"user\"],\n  \"theme\": \"custom\"\n}\n")
	want := strings.Replace(string(original), `"old"`, `"new"`, 1)
	result, err := PreviewSkillSetting(original, &OwnedSkillEntry{Index: 1, Value: "old", Verified: true}, "new")
	if err != nil || result.Action != "replace" || result.Before != "old" || result.After != "new" || string(result.Result) != want {
		t.Fatalf("result %+v error %v", result, err)
	}
	if !reflect.DeepEqual(result.OtherEntries, []string{"user", "user"}) || !reflect.DeepEqual(result.OtherFields, []string{"packages", "theme"}) {
		t.Fatalf("untouched content: %+v", result)
	}
	if !strings.Contains(string(original), `"old"`) {
		t.Fatal("input modified")
	}
}

func TestPreviewSkillSettingInsertAndUnownedEquivalent(t *testing.T) {
	for _, source := range []string{`{}`, `{"other":1}`, `{"skills":[]}`, `{"skills":["other"]}`} {
		result, err := PreviewSkillSetting([]byte(source), nil, "/skills")
		if err != nil || result.Action != "insert" || !json.Valid(result.Result) {
			t.Fatalf("source %s result %+v error %v", source, result, err)
		}
		var decoded struct {
			Skills []string `json:"skills"`
		}
		if err := json.Unmarshal(result.Result, &decoded); err != nil || decoded.Skills[len(decoded.Skills)-1] != "/skills" {
			t.Fatalf("decoded %+v error %v", decoded, err)
		}
	}
	input := []byte(`{"skills":["/skills","other"]}`)
	result, err := PreviewSkillSetting(input, nil, "/skills")
	if err != nil || result.Action != "unchanged" || !result.ExistingUnowned || string(result.Result) != string(input) {
		t.Fatalf("result %+v error %v", result, err)
	}
}

func TestPreviewSkillSettingRejectsAmbiguousOrDriftedSettings(t *testing.T) {
	for _, tc := range []struct {
		source string
		owned  *OwnedSkillEntry
	}{
		{`{"skills":["old"]}`, &OwnedSkillEntry{Index: 0, Value: "old"}},
		{`{"skills":["changed"]}`, &OwnedSkillEntry{Index: 0, Value: "old", Verified: true}},
		{`{"skills":["old"]}`, &OwnedSkillEntry{Index: 1, Value: "old", Verified: true}},
		{`{"skills":[null]}`, nil}, {`{"skills":[{"path":"x"}]}`, nil},
		{`{"skills":[],"skills":[]}`, nil}, {`{"skills":[],"other":{"x":1,"x":2}}`, nil}, {`{"skills":["\ud800"]}`, nil}, {`[]`, nil},
	} {
		if _, err := PreviewSkillSetting([]byte(tc.source), tc.owned, "new"); err == nil {
			t.Fatalf("accepted %s %+v", tc.source, tc.owned)
		}
	}
}
