package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func clearOmpEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"PI_CODING_AGENT_DIR", "OMP_PROFILE", "PI_PROFILE", "PI_CONFIG_DIR", "GROK_HOME"} {
		t.Setenv(name, "")
	}
}

func TestSyncOmpRootRules(t *testing.T) {
	home := t.TempDir()
	in := func(parts ...string) string { return filepath.Join(append([]string{home}, parts...)...) }
	custom := in("custom")
	for _, tc := range []struct {
		name string
		env  map[string]string
		want string // "" expects an error
	}{
		{"default", nil, in(".omp", "agent")},
		{"config dir", map[string]string{"PI_CONFIG_DIR": ".other"}, in(".other", "agent")},
		{"profile", map[string]string{"OMP_PROFILE": " work ", "PI_CODING_AGENT_DIR": custom}, in(".omp", "profiles", "work", "agent")},
		{"default profile", map[string]string{"OMP_PROFILE": "default"}, in(".omp", "agent")},
		{"old profile name", map[string]string{"PI_PROFILE": "work"}, in(".omp", "profiles", "work", "agent")},
		{"defined but empty wins", map[string]string{"OMP_PROFILE": "", "PI_PROFILE": "work"}, in(".omp", "agent")},
		{"agent dir", map[string]string{"PI_CODING_AGENT_DIR": custom}, custom},
		{"relative agent dir", map[string]string{"PI_CODING_AGENT_DIR": "custom"}, ""},
		{"left over agent dir", map[string]string{"OMP_PROFILE": "", "PI_PROFILE": "work", "PI_CODING_AGENT_DIR": in(".omp", "profiles", "work", "agent")}, in(".omp", "agent")},
		{"agent dir beside invalid old profile", map[string]string{"OMP_PROFILE": "", "PI_PROFILE": "../x", "PI_CODING_AGENT_DIR": custom}, custom},
		{"path in profile", map[string]string{"OMP_PROFILE": "../x"}, ""},
		{"upper case", map[string]string{"OMP_PROFILE": "Work"}, ""},
		{"trailing dot", map[string]string{"OMP_PROFILE": "work."}, ""},
		{"device", map[string]string{"OMP_PROFILE": "con"}, ""},
		{"device with extension", map[string]string{"PI_PROFILE": "lpt1.txt"}, ""},
		{"too long", map[string]string{"OMP_PROFILE": strings.Repeat("a", 65)}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearOmpEnv(t)
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			os.Unsetenv("OMP_PROFILE")
			for name, value := range tc.env {
				t.Setenv(name, value)
			}
			got, origin, err := resolveOmpRoot(home)
			if tc.want == "" {
				if err == nil || !strings.HasPrefix(origin, "invalid environment override: ") {
					t.Fatalf("accepted %s %s", got, origin)
				}
				if _, err := resolveNativeRoot("omp", ""); err == nil {
					t.Fatal("source accepted")
				}
			} else if err != nil || got != tc.want {
				t.Fatalf("%s %v, want %s", got, err, tc.want)
			}
			if got, err := resolveNativeRoot("omp", custom); err != nil || got != custom {
				t.Fatalf("explicit root: %s %v", got, err)
			}
		})
	}
	if runtime.GOOS == "windows" {
		t.Setenv("PI_CONFIG_DIR", `C:\omp`)
		if _, _, err := resolveOmpRoot(home); err == nil {
			t.Fatal("volume accepted")
		}
	}
}

func TestSyncOmpInvalidRootNeedsExplicitFix(t *testing.T) {
	base := syntheticHome(t)
	mockLauncher(t, base, "omp")
	t.Setenv("OMP_PROFILE", "../x")
	if got := runSync(t, 3, "--source", "opencode", "--target", "omp", "--dry-run"); !strings.Contains(strings.Join(got.Errors, " "), "OMP_PROFILE") {
		t.Fatal(got)
	}
	runSync(t, 0, "--source", "opencode", "--target-root-for", "omp="+filepath.Join(base, "omp-root"), "--dry-run")
}

func TestDoctorOmpEnvFiles(t *testing.T) {
	const secret = "sentinel-value-1f9"
	for _, tc := range []struct{ name, file, content, want string }{
		{"home", ".env", "OTHER=1\nexport PI_CODING_AGENT_DIR=/" + secret + "\n", "sets the agent directory"},
		{"config root", ".omp/.env", "OMP_CODING_AGENT_DIR = \"" + secret + "\"\r\n", "sets the agent directory"},
		{"agent dir", ".omp/agent/.env", "PI_CODING_AGENT_DIR=" + secret, "sets the agent directory"},
		{"oversized", ".env", "# " + strings.Repeat(secret, 8<<10), "could not be checked"},
		{"symlink", ".env", "", "could not be checked"},
		{"unrelated", ".env", "API_KEY=" + secret + "\n# PI_CODING_AGENT_DIR=x\nMY_PI_CODING_AGENT_DIR=x\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := syntheticHome(t)
			mockLauncher(t, base, "omp")
			file := filepath.Join(base, filepath.FromSlash(tc.file))
			if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
				t.Fatal(err)
			}
			if tc.name == "symlink" {
				outside := filepath.Join(base, "outside")
				writeFile(t, outside, "PI_CODING_AGENT_DIR="+secret)
				if err := os.Symlink(outside, file); err != nil {
					t.Skip(err)
				}
			} else {
				writeFile(t, file, tc.content)
			}
			for _, args := range [][]string{
				{"detect", "--verbose"}, {"detect", "--json"}, {"doctor", "--source", "opencode"}, {"doctor", "--source", "opencode", "--json"},
				{"--source", "opencode", "--target", "omp", "--dry-run", "--verbose"}, {"--source", "opencode", "--target", "omp", "--dry-run", "--json"},
			} {
				var out bytes.Buffer
				Main(args, &out, &out)
				// Text output wraps by width, even inside a path.
				packed := func(text string) string { return strings.Join(strings.Fields(text), "") }
				text := packed(out.String())
				if strings.Contains(text, secret) {
					t.Fatalf("%v printed the value: %s", args, &out)
				}
				if warned := strings.Contains(text, ".env"); warned != (tc.want != "") || !strings.Contains(text, packed(tc.want)) {
					t.Fatalf("%v: %s", args, &out)
				}
			}
			t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(base, "elsewhere"))
			var out bytes.Buffer
			var report detectionReport
			detectCommand := []string{"detect", "--json"}
			if Main(detectCommand, &out, &out) != 0 || json.Unmarshal(out.Bytes(), &report) != nil || len(report.Harnesses[9].RootWarnings) != 0 {
				t.Fatal(out.String())
			}
		})
	}
}
