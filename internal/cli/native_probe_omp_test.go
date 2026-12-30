package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDoctorOmpListingParsers(t *testing.T) {
	linked := []string{"example", "reviewer-custom"}
	skills, err := listedOmpSkills(`{"skills":[{"name":"example"},{"name":"other"}],"warnings":[]}`, linked)
	if err != nil || !slices.Equal(skills, []string{"example"}) {
		t.Fatal(skills, err)
	}
	if _, err := listedOmpSkills("not json", linked); err == nil {
		t.Fatal("unknown listing accepted")
	}
	text := "# Agents\n- `reviewer`: built in\n- `reviewer-custom`: Yours\n- `reviewer-custom` again\nmentions - `example`\n- `example"
	if got := listedOmpAgents(text, linked); !slices.Equal(got, []string{"reviewer-custom"}) {
		t.Fatal(got)
	}
}

func TestDoctorOmpHashNeedsDeep(t *testing.T) {
	syntheticHome(t)
	runText(t, 2, "doctor", "--omp-sha256", strings.Repeat("a", 64))
}

func mockOmp(t *testing.T, base, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("executables are rejected on Windows, as for Claude Code")
	}
	path := filepath.Join(base, "bin", "omp")
	writeFile(t, path, "#!/bin/sh\n"+script)
	if err := os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("#!/bin/sh\n" + script))
	return hex.EncodeToString(sum[:])
}

func TestDoctorOmpProbeIsIsolated(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "reviewer", "Prompt")
	writeFile(t, filepath.Join(base, ".claude", "skills", "example", "SKILL.md"), "---\nname: example\ndescription: Example\n---\nBody\n")
	scope := []string{"--source", "claude-code", "--target", "omp"}
	runSync(t, 0, append(scope, "--copy-skills")...)
	log := filepath.Join(base, "log")
	digest := mockOmp(t, base, `
{ /usr/bin/env; pwd; echo "args: $*"; echo "agents: $(/bin/ls "$HOME/.omp/agent/agents")"; } >> "`+log+`"
echo cache > "$HOME/.omp/agent/cache"
case "$1" in
skill) echo '{"skills":[{"name":"example"},{"name":"foreign"}],"warnings":[]}' ;;
render-system) echo '- `+"`reviewer-custom`"+`: Yours'; echo '- `+"`reviewer`"+`: built in' ;;
esac
`)
	t.Setenv("ANTHROPIC_API_KEY", "sentinel-credential")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(base, "cache"))
	t.Setenv("PI_CODING_AGENT_DIR", "")
	root := filepath.Join(base, ".omp", "agent")
	before := snapshot(t, root)
	text := strings.Join(strings.Fields(runText(t, 0, append([]string{"doctor", "--deep", "--omp-sha256", digest}, scope...)...)), " ")
	for _, want := range []string{"1 skill (example)", "1 agent (reviewer-custom)", "files load in an isolated omp profile"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q: %s", want, text)
		}
	}
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Fatal("the probe changed the user's folder")
	}
	seen := readFile(t, log)
	for _, banned := range []string{"sentinel-credential", "XDG_", "PI_CODING_AGENT_DIR", "HOME=" + base + "\n"} {
		if strings.Contains(seen, banned) {
			t.Fatalf("%q reached the probe: %s", banned, seen)
		}
	}
	for _, want := range []string{"OMP_PROFILE=\n", "NO_COLOR=1", "CI=1", "args: skill list --json", "args: render-system --tool task", "agents: reviewer-custom.md"} {
		if !strings.Contains(seen, want) {
			t.Fatalf("missing %q: %s", want, seen)
		}
	}
	for line := range strings.Lines(seen) {
		if home, ok := strings.CutPrefix(line, "HOME="); ok {
			if _, err := os.Stat(strings.TrimSpace(home)); !os.IsNotExist(err) {
				t.Fatal("temporary home left behind")
			}
		}
	}
}

func TestDoctorOmpProbeRejectsBadLaunchers(t *testing.T) {
	base := syntheticHome(t)
	root := filepath.Join(base, ".omp", "agent")
	marker := filepath.Join(base, "ran")
	digest := mockOmp(t, base, "echo ran > '"+marker+"'\n")
	if _, _, err := probeOmp(root, strings.Repeat("0", 64)); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("untrusted launcher ran")
	}
	if _, _, err := probeOmp(root, digest); err == nil {
		t.Fatal("empty listing accepted")
	}
	digest = mockOmp(t, base, "while :; do echo xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx; done\n")
	if _, _, err := probeOmp(root, digest); err == nil {
		t.Fatal("unlimited output accepted")
	}
	old := ompProbeTimeout
	ompProbeTimeout = 200 * time.Millisecond
	t.Cleanup(func() { ompProbeTimeout = old })
	digest = mockOmp(t, base, "exec /bin/sleep 30\n")
	started := time.Now()
	if _, _, err := probeOmp(root, digest); err == nil || time.Since(started) > 10*time.Second {
		t.Fatal(err, time.Since(started))
	}
}

// Only enable on a trusted runner with an independently verified local binary.
func TestDoctorOmpNativeRecognition(t *testing.T) {
	expected := os.Getenv("HS_TEST_OMP_SHA256")
	if expected == "" {
		t.Skip("native application probe requires explicit HS_TEST_OMP_SHA256")
	}
	launcher, err := exec.LookPath("omp")
	if err != nil {
		t.Fatal(err)
	}
	base := syntheticHome(t)
	t.Setenv("PATH", filepath.Dir(launcher))
	writeFile(t, filepath.Join(base, ".config", "opencode", "agents", "reviewer.md"), "---\ndescription: Review\nmode: subagent\n---\nPrompt\n")
	runSync(t, 0, "--source", "opencode", "--target", "omp")
	skills, agents, err := probeOmp(filepath.Join(base, ".omp", "agent"), expected)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(skills, "example") || !slices.Contains(agents, "reviewer-custom") {
		t.Fatalf("omp did not list the fixtures: %v %v", skills, agents)
	}
}
