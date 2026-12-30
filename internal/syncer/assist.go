package syncer

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"time"
)

// AssistRecord is the sanitized, structured metadata stored for a diagnostic.
// It intentionally has no free-text fields.
type AssistRecord struct {
	ID        string    `json:"id,omitempty"`
	Time      time.Time `json:"time"`
	Operation string    `json:"operation"`
	Code      string    `json:"code"`
	Source    string    `json:"source"`
	Version   string    `json:"version"`
	OS        string    `json:"os"`
	Arch      string    `json:"arch"`
	Targets   []string  `json:"targets"`
	Exit      int       `json:"exit_code"`
}

// AssistSettings stores assistance-only preferences separately from source.
type AssistSettings struct {
	Harness         string `json:"harness"`
	Method          string `json:"method"`
	HistoryDisabled bool   `json:"history_disabled"`
}

var assistIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
var assistVersionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

var assistHarnesses = map[string]bool{
	"opencode": true, "claude-code": true, "codex": true, "pi": true,
	"cursor": true, "gemini": true, "copilot": true, "devin-local": true, "omp": true,
}
var assistOperations = map[string]bool{
	"sync": true, "import": true, "watch": true, "rollback": true,
	"source": true, "skill": true, "update": true, "doctor": true,
	"diff": true, "validate": true, "status": true,
}
var assistCodes = map[string]bool{
	"conflict": true, "partial": true, "rolled_back": true,
	"recovery_required": true, "bootstrap_failed": true, "invalid": true,
	"failed": true, "no_source": true, "inventory": true, "scope": true, "health": true, "permission": true, "unavailable": true,
}

// ValidAssistID reports whether id is an opaque ID emitted by SaveAssist.
func ValidAssistID(id string) bool { return assistIDPattern.MatchString(id) }

func validAssistSettings(settings AssistSettings) bool {
	return (settings.Harness == "" || assistHarnesses[settings.Harness]) &&
		(settings.Method == "" || settings.Method == "copy-launch" || settings.Method == "copy" || settings.Method == "display" || settings.Method == "prefill")
}

func validAssistRecord(record AssistRecord, requireID bool) error {
	if requireID && !ValidAssistID(record.ID) || !requireID && record.ID != "" && !ValidAssistID(record.ID) {
		return fmt.Errorf("invalid assistance record ID")
	}
	if !record.Time.IsZero() && (record.Time.Location() != time.UTC || record.Time.After(time.Now().UTC().Add(5*time.Minute))) {
		return fmt.Errorf("invalid assistance record time")
	}
	if !assistOperations[record.Operation] || !assistCodes[record.Code] || record.Source != "" && !assistHarnesses[record.Source] {
		return fmt.Errorf("invalid assistance record category")
	}
	if record.Version != "dev" && !assistVersionPattern.MatchString(record.Version) {
		return fmt.Errorf("invalid assistance record version")
	}
	if record.OS != runtime.GOOS || record.Arch != runtime.GOARCH || record.Exit < 0 || record.Exit > 255 || len(record.Targets) > len(assistHarnesses) {
		return fmt.Errorf("invalid assistance record runtime or targets")
	}
	seen := make(map[string]bool, len(record.Targets))
	for _, target := range record.Targets {
		if !assistHarnesses[target] || seen[target] {
			return fmt.Errorf("invalid assistance record target")
		}
		seen[target] = true
	}
	return nil
}

func assistCause(err error) string {
	switch {
	case errors.Is(err, ErrInterruptedSync):
		return "recovery_required"
	case errors.Is(err, os.ErrPermission):
		return "permission"
	case errors.Is(err, os.ErrNotExist):
		return "unavailable"
	}
	return ""
}
