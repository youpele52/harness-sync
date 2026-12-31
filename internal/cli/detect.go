package cli

import (
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"harness-sync/internal/model"
	"harness-sync/internal/pathcheck"
	"harness-sync/internal/pi"
)

type featureDetection struct {
	Artifact      string                `json:"artifact"`
	Status        string                `json:"status"`
	SourceStatus  string                `json:"source_status"`
	TargetStatus  string                `json:"target_status"`
	CandidateRoot string                `json:"candidate_user_root"`
	Documentation string                `json:"documentation_note"`
	Scope         string                `json:"checked_scope"`
	Evidence      []string              `json:"evidence"`
	Extension     *pi.ExtensionEvidence `json:"extension,omitempty"`
}

type installationVerification struct {
	Status       string              `json:"status"`
	CheckedScope string              `json:"checked_scope"`
	Evidence     string              `json:"evidence"`
	NamedChecks  []installationCheck `json:"named_checks"`
}

type installationCheck struct {
	Name             string   `json:"name"`
	Status           string   `json:"status"`
	CheckedScope     string   `json:"checked_scope"`
	AttemptedPaths   []string `json:"attempted_paths"`
	Evidence         string   `json:"evidence"`
	CandidateVersion string   `json:"candidate_version,omitempty"`
}

type detection struct {
	launcherFound            bool // Named executable or desktop evidence, independent of automatic selection.
	launcherUnknown          bool
	rootUnknown              bool
	AutoTarget               bool                     `json:"automatic_candidate"`
	Name                     string                   `json:"name"`
	Root                     string                   `json:"config_root"`
	RootResolution           string                   `json:"root_resolution"`
	RootWarnings             []string                 `json:"root_warnings,omitempty"`
	State                    string                   `json:"state"`
	DiscoveryStatus          string                   `json:"discovery_status"`
	InstallationVerification installationVerification `json:"installation_verification"`
	Evidence                 []string                 `json:"evidence"`
	CheckedScope             []string                 `json:"checked_scope"`
	Version                  string                   `json:"version"`
	Capabilities             []featureDetection       `json:"capabilities"`
}

type detectionReport struct {
	FormatVersion int         `json:"format_version"`
	Scope         string      `json:"scope"`
	OS            string      `json:"os"`
	Arch          string      `json:"arch"`
	Harnesses     []detection `json:"harnesses"`
	Errors        []string    `json:"errors"`
	ExitCode      int         `json:"exit_code"`
}

// detect reports candidates only. A path or a configuration folder alone is
// not proof of product identity, version, or native capability.
func detect(args []string, stdout, stderr io.Writer) int {
	return detectWithDesktop(args, stdout, stderr, desktopDirs)
}

func detectWithDesktop(args []string, stdout, stderr io.Writer, dirs func(string) []string) int {
	flags := flag.NewFlagSet("detect", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { printOptions(flags, "Usage: hs detect [options]") }
	machine := flags.Bool("json", false, "emit JSON")
	verbose := flags.Bool("verbose", false, "show all checked paths, installation evidence and capability checks")
	var overrides rootOverrides
	flags.Var(&overrides, "root", "override a candidate config root (repeatable; does not verify installation)")
	if code, done := parseOptions(flags, args, stdout); done {
		return code
	}
	return emitDetection(discoverCandidates(overrides, dirs, !*machine), *machine, *verbose, stdout, stderr)
}

func discover(overrides rootOverrides, dirs func(string) []string) detectionReport {
	return discoverCandidates(overrides, dirs, false)
}

func discoverCandidates(overrides rootOverrides, dirs func(string) []string, showInstallation bool) detectionReport {
	report := detectionReport{FormatVersion: 1, Scope: "passive-candidates", OS: runtime.GOOS, Arch: runtime.GOARCH, Harnesses: []detection{}, Errors: []string{}}
	home, err := os.UserHomeDir()
	if err != nil {
		report.Errors, report.ExitCode = append(report.Errors, err.Error()), 3
		return report
	}
	config := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(config) {
		config = filepath.Join(home, ".config")
	}
	root := func(env, fallback string) string {
		if value := os.Getenv(env); filepath.IsAbs(value) {
			return filepath.Clean(value)
		}
		return fallback
	}
	devinDir := filepath.Join(home, ".config", "devin")
	// Windows uses APPDATA for Devin's documented user root.
	if os.PathSeparator == '\\' && filepath.IsAbs(os.Getenv("APPDATA")) {
		devinDir = filepath.Join(os.Getenv("APPDATA"), "devin")
	}
	ompDir, ompOrigin, ompErr := resolveOmpRoot(home)
	items := []struct{ name, dir, binary string }{
		{"opencode", filepath.Join(config, "opencode"), "opencode"},
		{"claude-code", root("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude")), "claude"},
		{"codex", root("CODEX_HOME", filepath.Join(home, ".codex")), "codex"},
		{"pi", root("PI_CODING_AGENT_DIR", filepath.Join(home, ".pi", "agent")), "pi"},
		{"grok", root("GROK_HOME", filepath.Join(home, ".grok")), "grok"},
		{"antigravity", filepath.Join(home, ".gemini", "config"), "agy"},
		{"muse", filepath.Join(config, "muse"), "muse"},
		{"copilot", root("COPILOT_HOME", filepath.Join(home, ".copilot")), "copilot"},
		{"devin-local", devinDir, ""},
		{"omp", ompDir, "omp"},
		{"droid", filepath.Join(home, ".factory"), "droid"},
		{"kiro", filepath.Join(home, ".kiro"), "kiro-cli"},
	}
	for _, item := range items {
		d := detection{Name: item.name, Root: item.dir, State: "not_found_in_checked_locations", Evidence: []string{}, CheckedScope: []string{}, Version: "unknown", Capabilities: []featureDetection{
			{Artifact: "skills", Status: "not_checked", Scope: "none", Evidence: []string{"native skill recognition not checked"}},
			{Artifact: "agents", Status: "not_checked", Scope: "none", Evidence: []string{"native agent recognition not checked"}},
		}}
		d.InstallationVerification = installationVerification{Status: "not_checked", CheckedScope: "no product identity verification performed", Evidence: "config paths and executable candidates do not establish an installed product or version", NamedChecks: []installationCheck{}}
		unknown := false
		candidateFound := false
		d.RootResolution = "default candidate"
		if dir, ok := overrides[item.name]; ok {
			d.Root = dir
			d.RootResolution = "explicit override"
			d.Evidence = append(d.Evidence, "explicit config root (not installation proof)")
		} else if item.name == "omp" {
			d.RootResolution = ompOrigin
			d.RootWarnings = ompEnvWarnings(home, d.Root, ompOrigin)
			if ompErr != nil {
				d.Evidence = append(d.Evidence, ompErr.Error()+"; displayed default is only a candidate")
				unknown = true
			}
		} else if envName := detectionRootEnvironment(item.name); envName != "" && os.Getenv(envName) != "" {
			if filepath.IsAbs(os.Getenv(envName)) {
				d.RootResolution = "environment candidate: " + envName
			} else {
				d.RootResolution = "invalid environment override: " + envName
				d.Evidence = append(d.Evidence, "relative config override is invalid; displayed default is only a candidate")
				unknown = true
			}
		}
		if item.name == "kiro" {
			resolved, err := resolveKiroRoot(home, overrides[item.name])
			if err != nil {
				d.RootResolution = "invalid Kiro configuration: " + err.Error()
				d.Evidence = append(d.Evidence, d.RootResolution)
				unknown = true
				d.Root = item.dir
			} else {
				d.Root = resolved
				if overrides[item.name] == "" && os.Getenv("KIRO_HOME") != "" {
					d.RootResolution = "environment candidate: KIRO_HOME"
				}
			}
		}
		if _, explicit := overrides[item.name]; !explicit && item.name == "devin-local" && runtime.GOOS == "windows" && os.Getenv("APPDATA") == "" {
			d.RootResolution = "unknown: APPDATA is unset"
			d.Evidence = append(d.Evidence, "Windows Devin user root cannot be resolved without APPDATA")
			unknown = true
		}
		if item.name == "kiro" {
			d.RootWarnings = append(d.RootWarnings, "Kiro CLI V3 only. Global files may also affect IDE sessions; active engine and permissions unverified.")
		} else if item.name == "droid" {
			d.RootWarnings = append(d.RootWarnings, "Factory Droid personal files may also affect desktop sessions; native behavior and permissions unverified.")
		}
		skillsRoot, agentsRoot, note := candidateRoots(item.name, d.Root, home)
		for i := range d.Capabilities {
			d.Capabilities[i].SourceStatus = "not_checked"
			d.Capabilities[i].TargetStatus = "not_checked"
			d.Capabilities[i].Documentation = note
		}
		d.Capabilities[0].CandidateRoot = skillsRoot
		d.Capabilities[1].CandidateRoot = agentsRoot
		if item.name == "devin-local" {
			if err := pathcheck.RejectLegacyDevinRoot(d.Root); err != nil {
				d.rootUnknown, d.launcherUnknown = true, true
				d.State = "unknown"
				d.DiscoveryStatus = d.State
				// An excluded config root still blocks selection. Only the human
				// installation column needs an independent desktop lookup here.
				if showInstallation {
					d.CheckedScope = append(d.CheckedScope, "Devin root alias check")
					d.launcherFound, d.launcherUnknown = desktopEvidence(&d, runtime.GOOS, dirs(home))
				} else {
					d.CheckedScope = append(d.CheckedScope, "Devin root alias check; desktop identity not checked")
				}
				d.Evidence = append(d.Evidence, "candidate root excluded or unresolved; no legacy installation was inspected")
				report.Harnesses = append(report.Harnesses, d)
				continue
			}
		}
		if item.name == "pi" {
			extension := pi.ExtensionEvidence{Status: "not_checked", CheckedScope: "none", Message: "extension not verified; Pi root is unresolved"}
			if !unknown {
				extension = pi.InspectExtension(d.Root)
			}
			d.Capabilities[1].Scope = extension.Scope()
			d.Capabilities[1].Evidence = []string{extension.Message, "native agent recognition not checked"}
			d.Capabilities[1].Extension = &extension
		}
		d.CheckedScope = append(d.CheckedScope, "config path: "+d.Root)
		if info, statErr := os.Lstat(d.Root); statErr == nil {
			if info.IsDir() {
				candidateFound = true
				d.Evidence = append(d.Evidence, "config directory exists (not installation proof)")
			} else {
				unknown = true
				d.Evidence = append(d.Evidence, "config path exists but is not a real directory")
			}
		} else if !os.IsNotExist(statErr) {
			unknown = true
			d.Evidence = append(d.Evidence, "config path could not be inspected")
		} else if pathcheck.MissingAncestor(d.Root) != nil {
			unknown = true
			d.Evidence = append(d.Evidence, "config path ancestor could not be inspected safely")
		}
		// Pi uses the same variable, so its folder says nothing about omp.
		if item.name == "omp" && strings.HasSuffix(d.RootResolution, "PI_CODING_AGENT_DIR") {
			d.Evidence = append(d.Evidence, "PI_CODING_AGENT_DIR is shared with Pi (not evidence of omp)")
			if _, lookupErr := exec.LookPath(item.binary); errors.Is(lookupErr, exec.ErrNotFound) {
				candidateFound, unknown = false, false
			}
		}
		d.rootUnknown = unknown
		if item.binary != "" {
			d.CheckedScope = append(d.CheckedScope, "PATH lookup: "+item.binary)
			if binary, lookupErr := exec.LookPath(item.binary); lookupErr == nil {
				d.launcherFound = true
				candidateFound = true
				d.Evidence = append(d.Evidence, "PATH candidate: "+binary+" (identity unverified)")
				if packageName := knownNpmPackage(item.name); packageName != "" {
					d.InstallationVerification.Status = "unknown"
					d.InstallationVerification.CheckedScope = "PATH candidate and up to six ancestor package metadata locations"
					d.InstallationVerification.Evidence = "package identity could not be established from the bounded passive check; installation remains unknown"
					attempted := []string{}
					check := inspectPackageCandidate(binary, item.binary, packageName, &attempted)
					if check == nil {
						check = &installationCheck{Name: "npm_package_metadata_matches_resolved_launcher", Status: "unknown", CheckedScope: binary + " and up to six ancestor package.json locations", Evidence: "metadata was absent, inaccessible, ambiguous, or did not match; no installation conclusion"}
					} else {
						d.InstallationVerification.Status = "unverified"
						d.InstallationVerification.Evidence = "local package metadata matched; installation authenticity and native capabilities remain unverified"
					}
					check.AttemptedPaths = attempted
					d.InstallationVerification.NamedChecks = append(d.InstallationVerification.NamedChecks, *check)
				}
			} else if !errors.Is(lookupErr, exec.ErrNotFound) {
				d.launcherUnknown = true
				d.Evidence = append(d.Evidence, "PATH candidate could not be resolved safely")
			}
		}
		desktop, uncertain := desktopEvidence(&d, runtime.GOOS, dirs(home))
		d.launcherFound = d.launcherFound || desktop
		candidateFound = candidateFound || desktop
		d.launcherUnknown = d.launcherUnknown || uncertain
		if d.rootUnknown || d.launcherUnknown {
			d.State = "unknown"
		} else if candidateFound {
			d.State = "unverified"
		}
		d.AutoTarget = d.launcherFound && d.State == "unverified" && !model.OfflineAdapter(item.name)
		d.DiscoveryStatus = d.State
		report.Harnesses = append(report.Harnesses, d)
	}
	return report
}
