package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"harness-sync/internal/skillcopy"
)

// A restart can give the volume another device number. The registered skill
// must still be recognized, but not another object with the same content.
func TestSkillAfterADeviceChange(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows records the volume serial number, which does not change")
	}
	for _, replaced := range []bool{false, true} {
		t.Run(map[bool]string{false: "same", true: "replaced"}[replaced], func(t *testing.T) {
			base := syntheticHome(t)
			stateDir := filepath.Join(base, "state")
			path := filepath.Join(base, ".config", "opencode", "skills", "harness-sync")
			run := func(command string) string {
				t.Helper()
				args := []string{command, "--json", "--state-dir", stateDir}
				if command != "status" {
					args = append(args, "--yes")
				}
				if command != "update" {
					args = append(args, "--target", "opencode")
				}
				var out, stderr bytes.Buffer
				if code := skillCommand(args, &out, &stderr, nil); code != 0 {
					t.Fatalf("%s: exit %d: %s", command, code, &stderr)
				}
				var result skillResult
				if err := json.Unmarshal(out.Bytes(), &result); err != nil || len(result.Items) != 1 {
					t.Fatalf("%s: %v %s", command, err, &out)
				}
				return result.Items[0].Status
			}
			changeDevice := func(bundle string) {
				t.Helper()
				saved, err := loadSkillRegistrations(stateDir)
				if err != nil || len(saved.Entries) != 1 {
					t.Fatal(saved, err)
				}
				entry := &saved.Entries[0]
				for _, identity := range []*string{&entry.Identity, &entry.RootIdentity} {
					parts := strings.Split(*identity, ":")
					parts[1] += "0"
					*identity = strings.Join(parts, ":")
				}
				if bundle != "" {
					entry.Bundle = bundle
				}
				if err := saveSkillRegistrations(stateDir, saved); err != nil {
					t.Fatal(err)
				}
			}
			run("install")
			changeDevice("")
			if !replaced {
				if got := run("status"); got != "current" {
					t.Fatal(got)
				}
				changeDevice("previous-bundle")
				if status, update := run("status"), run("update"); status != "outdated" || update != "update" {
					t.Fatal(status, update)
				}
				if got := run("status"); got != "current" {
					t.Fatal(got)
				}
				changeDevice("")
				if got := run("uninstall"); got != "remove" {
					t.Fatal(got)
				}
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatal("not removed:", err)
				}
				return
			}
			original := filepath.Join(base, "original")
			if err := os.Rename(path, original); err != nil {
				t.Fatal(err)
			}
			if _, err := skillcopy.Stage(original, path); err != nil {
				t.Fatal(err)
			}
			changeDevice("previous-bundle")
			for _, command := range []string{"status", "update", "uninstall"} {
				if got := run(command); got != "replaced" {
					t.Fatal(command, got)
				}
			}
			if _, err := os.Stat(filepath.Join(path, "SKILL.md")); err != nil {
				t.Fatal("foreign skill lost:", err)
			}
		})
	}
}
