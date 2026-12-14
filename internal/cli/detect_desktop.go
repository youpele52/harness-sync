package cli

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	"harness-sync/internal/pathcheck"
	"harness-sync/internal/securefs"
)

// Read a bounded set of metadata paths without invoking a launcher, helper,
// shell, package manager or desktop entry. A match never selects a target.
func desktopDirs(home string) []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{filepath.Join(home, "Applications"), "/Applications"}
	case "linux":
		data := os.Getenv("XDG_DATA_HOME")
		if !filepath.IsAbs(data) {
			data = filepath.Join(home, ".local/share")
		}
		return []string{filepath.Join(data, "applications"), "/usr/local/share/applications", "/usr/share/applications"}
	case "windows":
		var dirs []string
		if local := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(local) {
			dirs = append(dirs, filepath.Join(local, "Programs"))
		}
		if programs := os.Getenv("ProgramFiles"); filepath.IsAbs(programs) {
			dirs = append(dirs, programs)
		}
		return dirs
	}
	return nil
}

func desktopEvidence(d *detection, platform string, dirs []string) (found, unknown bool) {
	product := map[string]string{"opencode": "OpenCode", "cursor": "Cursor", "devin-local": "Devin"}[d.Name]
	if product == "" {
		return false, false
	}
	if len(dirs) == 0 {
		d.CheckedScope = append(d.CheckedScope, "desktop roots unavailable")
		return false, true
	}
	for _, dir := range dirs {
		var relative string
		switch platform {
		case "darwin":
			relative = product + ".app/Contents/Info.plist"
		case "linux":
			relative = strings.ToLower(product) + ".desktop"
		case "windows":
			relative = product + "/" + product + ".exe"
		default:
			return false, true
		}
		path := filepath.Join(dir, relative)
		d.CheckedScope = append(d.CheckedScope, "desktop candidate: "+path)
		if d.Name == "devin-local" && pathcheck.RejectLegacyDevinRoot(path) != nil {
			unknown = true
			continue
		}
		info, err := os.Lstat(path)
		if os.IsNotExist(err) && pathcheck.MissingAncestor(path) == nil {
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			unknown = true
			continue
		}
		evidence, err := desktopMetadata(dir, relative, platform)
		if err != nil {
			unknown = true
			d.Evidence = append(d.Evidence, "desktop metadata could not be verified at "+path)
			continue
		}
		found = true
		d.Evidence = append(d.Evidence, "desktop candidate at "+path+": "+evidence+"; product identity and native recognition unverified")
	}
	return found, unknown
}

func desktopMetadata(dir, relative, platform string) (string, error) {
	root, err := securefs.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if platform == "windows" {
		file, err := securefs.OpenSnapshotEntry(root, relative, false)
		if err != nil {
			return "", err
		}
		defer file.Close()
		var magic [2]byte
		if _, err := io.ReadFull(file.File(), magic[:]); err != nil || string(magic[:]) != "MZ" {
			return "", fmt.Errorf("missing executable header")
		}
		return "executable header only, publisher not checked", file.Finish()
	}
	parent, err := securefs.OpenParentNoFollow(root, relative)
	if err != nil {
		return "", err
	}
	defer parent.Close()
	data, err := parent.ReadRegular(1 << 20)
	if err != nil {
		return "", err
	}
	if platform == "linux" {
		return desktopEntry(data)
	}
	return bundleMetadata(data)
}

func metadataText(s string) bool {
	return s != "" && len(s) <= 256 && strings.IndexFunc(s, unicode.IsControl) < 0
}

// Only the primary group is relevant. Never expand field codes or run Exec.
func desktopEntry(data []byte) (string, error) {
	if !utf8.Valid(data) {
		return "", fmt.Errorf("invalid desktop encoding")
	}
	fields := map[string]string{}
	active, seen := false, false
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			active = line == "[Desktop Entry]"
			if active && seen {
				return "", fmt.Errorf("ambiguous desktop group")
			}
			seen = seen || active
			continue
		}
		if !active {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || (key != "Type" && key != "Name" && key != "Exec" && key != "Hidden") {
			continue
		}
		if _, ok := fields[key]; ok {
			return "", fmt.Errorf("ambiguous desktop field")
		}
		fields[key] = value
	}
	name := fields["Name"]
	if fields["Type"] != "Application" || !metadataText(name) || fields["Exec"] == "" || fields["Hidden"] == "true" || legacyName(name+" "+fields["Exec"]) {
		return "", fmt.Errorf("unsupported desktop metadata")
	}
	return fmt.Sprintf("desktop entry %q, launcher not verified", name), nil
}

func legacyName(value string) bool {
	v := strings.ToLower(value)
	return strings.Contains(v, "windsurf") || strings.Contains(v, "cascade") || strings.Contains(v, "codeium")
}

// Only top-level string fields in XML plists count. Binary plists and
// ambiguous records stay unknown; no external entity resolution is enabled.
func bundleMetadata(data []byte) (string, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	fields := map[string]string{}
	key := ""
	depth := 0
	seen := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		switch v := token.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 && (v.Name.Local != "plist" || seen) || depth == 2 && (v.Name.Local != "dict" || seen) {
				return "", fmt.Errorf("unexpected plist structure")
			}
			if depth == 2 {
				seen = true
			}
			if depth != 3 {
				continue
			}
			if key == "" {
				if v.Name.Local != "key" {
					return "", fmt.Errorf("missing key")
				}
				if err := decoder.DecodeElement(&key, &v); err != nil {
					return "", err
				}
				depth--
				if _, ok := fields[key]; ok || key == "" {
					return "", fmt.Errorf("ambiguous key")
				}
				fields[key] = ""
				continue
			}
			if v.Name.Local == "string" {
				var value string
				if err := decoder.DecodeElement(&value, &v); err != nil {
					return "", err
				}
				depth--
				fields[key] = value
			} else if v.Name.Local == "key" {
				return "", fmt.Errorf("missing value")
			}
			key = ""
		case xml.EndElement:
			depth--
		}
	}
	id, version, exe := fields["CFBundleIdentifier"], fields["CFBundleShortVersionString"], fields["CFBundleExecutable"]
	if key != "" || !metadataText(id) || !metadataText(version) || !metadataText(exe) || legacyName(id+" "+exe) {
		return "", fmt.Errorf("missing or unsupported bundle identity")
	}
	return fmt.Sprintf("bundle identifier %q, version %q, executable %q", id, version, exe), nil
}
