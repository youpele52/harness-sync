// Package legacy compares the Python v2 manifest with independently selected
// roots. Matching paths and bytes are never evidence of Go ownership.
package legacy

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"harness-sync/internal/jsoncheck"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/securefs"
)

type Roots struct {
	Source, Home, Codex, Pi string
	// Skip leaves out source definitions that a sync leaves out too. It never
	// makes a record or a link acceptable.
	Skip mdsource.SkipManaged
}

type manifest struct {
	Version   int                        `json:"version"`
	ManagedBy string                     `json:"managed_by"`
	Source    string                     `json:"root"`
	Codex     string                     `json:"codex_home"`
	Pi        string                     `json:"pi_agent_dir"`
	Links     map[string]map[string]link `json:"links"`
	Generated map[string]map[string]file `json:"generated"`
}

type link struct {
	Path   string `json:"path"`
	Target string `json:"target"`
}

type file struct {
	Path         string `json:"path"`
	Source       string `json:"source"`
	Digest       string `json:"content_sha256"`
	SourceDigest string `json:"source_sha256"`
}

func readManifest(root *os.Root, roots Roots) (manifest, error) {
	var m manifest
	parent, err := securefs.OpenParentNoFollow(root, ".harness-sync/manifest.json")
	if err != nil {
		return m, err
	}
	defer parent.Close()
	data, err := parent.ReadRegular(8 << 20)
	if err != nil {
		return m, err
	}
	if err = jsoncheck.Validate(data); err != nil {
		return m, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&m); err != nil {
		return m, err
	}
	// Disallow case-insensitive field aliases accepted by encoding/json. The
	// Python manifest uses only objects, strings and a small integer version.
	encoded, err := json.Marshal(m)
	if err != nil {
		return m, err
	}
	var raw any
	if err = json.Unmarshal(data, &raw); err != nil {
		return m, err
	}

	var typed any
	if err = json.Unmarshal(encoded, &typed); err != nil {
		return m, err
	}

	if !reflect.DeepEqual(raw, typed) || m.Version != 2 || m.ManagedBy != "opencode-harness-sync" || m.Source != roots.Source || m.Codex != roots.Codex || m.Pi != roots.Pi || len(m.Links) != 5 || len(m.Generated) != 3 {
		return m, fmt.Errorf("expected complete Python v2 manifest matching the selected roots")
	}
	for _, name := range []string{"claude", "codex", "pi"} {
		if m.Links[name+"_agents"] == nil || m.Generated[name] == nil || (name != "pi" && m.Links[name+"_skills"] == nil) {
			return m, fmt.Errorf("missing Python %s records", name)
		}
		for id, item := range m.Generated[name] {
			if !mdsource.ValidName(id) || item.Source != "agents/"+id+".md" || !validDigest(item.Digest) || !validDigest(item.SourceDigest) {
				return m, fmt.Errorf("invalid generated %s record %q", name, id)
			}
		}
	}
	for _, group := range m.Links {
		for id := range group {
			if !mdsource.ValidName(id) {
				return m, fmt.Errorf("invalid link name %q", id)
			}
		}
	}
	return m, nil
}

func validDigest(s string) bool {
	_, err := hex.DecodeString(s)
	return len(s) == 64 && err == nil && strings.ToLower(s) == s
}

func (r Roots) resolve() (Roots, error) {
	if r.Codex == "" {
		r.Codex = filepath.Join(r.Home, ".codex")
	}
	if r.Pi == "" {
		r.Pi = filepath.Join(r.Home, ".pi", "agent")
	}
	for _, p := range []string{r.Source, r.Home, r.Codex, r.Pi} {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p {
			return r, fmt.Errorf("clean absolute source and home paths are required")
		}
	}
	return r, nil
}
