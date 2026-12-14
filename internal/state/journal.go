package state

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"strings"

	"harness-sync/internal/securefs"
)

// Journal is a restricted pending-operation record. A parsed record is not
// proof that it was durably persisted or that any object was installed.
// Bootstrap phases and durable publication are not implemented here.
type Journal struct {
	Version            int                `json:"version"`
	Transaction        string             `json:"transaction"`
	PlanID             string             `json:"plan_id"`
	ManifestGeneration string             `json:"manifest_generation"`
	ManifestSHA256     string             `json:"manifest_sha256,omitempty"`
	Operations         []JournalOperation `json:"operations"`
}

type JournalPrecondition struct {
	Kind          string `json:"kind"`
	Identity      string `json:"identity"`
	Target        string `json:"target"`
	ContentSHA256 string `json:"content_sha256"`
}

type JournalOperation struct {
	ID                    string              `json:"id"`
	Destination           string              `json:"destination"`
	Action                string              `json:"action"`
	Kind                  string              `json:"kind"`
	Precondition          JournalPrecondition `json:"precondition"`
	Desired               string              `json:"desired"`
	StageName             string              `json:"stage_name"`
	StagedIdentity        string              `json:"staged_identity"`
	StageEvidenceRecorded bool                `json:"stage_evidence_recorded"`
	CompletionRecorded    bool                `json:"completion_recorded"`
}

// ParseJournal rejects ambiguous records and requires staged identity for any
// claimed completed create or replacement. A missing path alone cannot prove a
// completed deletion; a committed manifest must be verified separately.
func ParseJournal(data []byte) (Journal, error) {
	if err := uniqueJSON(data); err != nil {
		return Journal{}, fmt.Errorf("invalid journal: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var journal Journal
	if err := decoder.Decode(&journal); err != nil {
		return Journal{}, fmt.Errorf("invalid journal: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return Journal{}, fmt.Errorf("journal contains trailing data")
	}
	if (journal.Version != 1 && journal.Version != 2) || journal.Transaction == "" || len(journal.Transaction) > 256 || !validHash(journal.PlanID) || journal.ManifestGeneration == "" || len(journal.ManifestGeneration) > 256 || journal.Operations == nil || len(journal.Operations) > MaxJournalOperations || (journal.ManifestSHA256 != "" && !validHash(journal.ManifestSHA256)) {
		return Journal{}, fmt.Errorf("invalid journal header")
	}
	if journal.Version == 2 && (len(journal.Transaction) > 128 || len(journal.ManifestGeneration) > 128) {
		return Journal{}, fmt.Errorf("v2 journal header exceeds field limits")
	}
	ids, destinations, stages := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, op := range journal.Operations {
		if op.ID == "" || op.ID == "$manifest" || len(op.ID) > 256 || (journal.Version == 2 && len(op.ID) > 128) || strings.IndexByte(op.ID, 0) >= 0 || ids[op.ID] || len(op.Destination) > 4096 || !filepath.IsAbs(op.Destination) || filepath.Clean(op.Destination) != op.Destination {
			return Journal{}, fmt.Errorf("invalid journal operation")
		}
		ids[op.ID] = true
		key := op.Destination
		if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
			key = strings.ToLower(key)
		}
		if destinations[key] || stages[key] {
			return Journal{}, fmt.Errorf("duplicate or staged journal destination: %s", op.Destination)
		}
		destinations[key] = true
		if op.Kind != "link" && op.Kind != "file" && op.Kind != "copy" && op.Kind != "directory" {
			return Journal{}, fmt.Errorf("unsupported journal object kind")
		}
		if err := validateJournalPrecondition(op); err != nil {
			return Journal{}, err
		}
		switch op.Action {
		case "create", "replace":
			if journal.ManifestSHA256 != "" && !op.CompletionRecorded {
				return Journal{}, fmt.Errorf("manifest digest requires completed operations")
			}
			if op.Kind == "directory" && op.Action == "replace" {
				return Journal{}, fmt.Errorf("directory replacement is unsupported")
			}
			if op.Desired == "" || len(op.Desired) > 4096 || len(op.StagedIdentity) > 1024 || !securefs.ValidStageName(op.StageName) || (journal.Version == 2 && len(op.StagedIdentity) > 512) || (op.StageEvidenceRecorded != (op.StagedIdentity != "")) || (op.CompletionRecorded && !op.StageEvidenceRecorded) {
				return Journal{}, fmt.Errorf("journal operation lacks result or staged identity evidence")
			}
			stagePath := filepath.Join(filepath.Dir(op.Destination), op.StageName)
			stageKey := stagePath
			if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
				stageKey = strings.ToLower(stageKey)
			}
			if stageKey == key || stages[stageKey] || destinations[stageKey] {
				return Journal{}, fmt.Errorf("duplicate or unsafe staged destination")
			}
			stages[stageKey] = true
			if op.Kind == "link" && (!filepath.IsAbs(op.Desired) || filepath.Clean(op.Desired) != op.Desired) {
				return Journal{}, fmt.Errorf("invalid journal link target")
			}
			if op.Kind == "directory" && op.Desired != "directory" {
				return Journal{}, fmt.Errorf("invalid journal directory result")
			}
			if op.Kind != "link" && op.Kind != "directory" && !validHash(op.Desired) {
				return Journal{}, fmt.Errorf("invalid journal content hash")
			}
		case "delete":
			if op.Desired != "" || op.StageName != "" || op.StagedIdentity != "" || op.StageEvidenceRecorded || op.CompletionRecorded {
				return Journal{}, fmt.Errorf("unverified deletion completion cannot be journaled as proven")
			}
		default:
			return Journal{}, fmt.Errorf("unsupported journal action")
		}
	}
	return journal, nil
}

func validateJournalPrecondition(op JournalOperation) error {
	p := op.Precondition
	if op.Action == "create" {
		if p.Kind != "absent" || p.Identity != "" || p.Target != "" || p.ContentSHA256 != "" {
			return fmt.Errorf("creation requires an absent precondition")
		}
		return nil
	}
	if p.Kind != op.Kind || p.Identity == "" {
		return fmt.Errorf("operation requires an identified prior object")
	}
	switch p.Kind {
	case "link":
		if len(p.Target) > 4096 || len(p.Identity) > 1024 || !filepath.IsAbs(p.Target) || filepath.Clean(p.Target) != p.Target || p.ContentSHA256 != "" {
			return fmt.Errorf("invalid prior link precondition")
		}
	case "file", "copy":
		if len(p.Identity) > 1024 || p.Target != "" || !validHash(p.ContentSHA256) {
			return fmt.Errorf("invalid prior content precondition")
		}
	case "directory":
		if len(p.Identity) > 1024 || p.Target != "" || p.ContentSHA256 != "" {
			return fmt.Errorf("invalid prior directory precondition")
		}
	default:
		return fmt.Errorf("unsupported prior object kind")
	}
	return nil
}
