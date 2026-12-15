// Package harnessskill embeds the user-facing operating guide.
package harnessskill

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

//go:embed SKILL.md references/*.md
var files embed.FS

// Version is the CLI version associated with this bundle, set from the CLI at runtime.
const BundleFormatVersion = 1

// Files returns a fresh read-only allowlisted filesystem containing Markdown only.
func Files() (fs.FS, error) {
	return fs.Sub(files, ".")
}

// Read returns one allowlisted Markdown file from the embedded bundle.
func Read(name string) ([]byte, error) {
	if name != "SKILL.md" && (!strings.HasPrefix(name, "references/") || !strings.HasSuffix(name, ".md")) {
		return nil, fmt.Errorf("unsupported skill bundle path %q", name)
	}
	return files.ReadFile(name)
}

// Digest deterministically hashes all allowlisted bundle paths and contents.
func Digest() (string, error) {
	paths := []string{"SKILL.md"}
	entries, err := fs.Glob(files, "references/*.md")
	if err != nil {
		return "", err
	}
	paths = append(paths, entries...)
	sort.Strings(paths)
	hash := sha256.New()
	for _, name := range paths {
		data, err := Read(name)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(hash, "%d:%s:%d:", len(name), name, len(data))
		hash.Write(data)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
