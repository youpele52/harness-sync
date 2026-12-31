package cli

import (
	"fmt"
	"io"
	"io/fs"

	harnessskill "harness-sync/skills/harness-sync"
)

type guideFile struct {
	name string
	data []byte
}

func printSkillBundle(out io.Writer, full bool) int {
	digest, err := harnessskill.Digest()
	if err != nil {
		message(out, failure, err)
		return 3
	}
	files, err := readSkillGuide(full)
	if err != nil {
		message(out, failure, err)
		return 3
	}
	if err := writeSkillGuide(out, newOutput(out), digest, files); err != nil {
		return 3
	}
	return 0
}

func readSkillGuide(full bool) ([]guideFile, error) {
	root, err := harnessskill.Files()
	if err != nil {
		return nil, err
	}
	paths := []string{"SKILL.md"}
	if full {
		matches, err := fs.Glob(root, "references/*.md")
		if err != nil {
			return nil, err
		}
		paths = append(paths, matches...)
	}
	files := make([]guideFile, 0, len(paths))
	for _, name := range paths {
		data, err := fs.ReadFile(root, name)
		if err != nil {
			return nil, err
		}
		files = append(files, guideFile{name, data})
	}
	return files, nil
}

func writeSkillGuide(out io.Writer, o *output, digest string, files []guideFile) error {
	// Never mix a rendered prefix with raw Markdown, even if only the last
	// reference uses unfamiliar syntax. A failed write is not a parse error.
	if o.rich && renderSkillGuide(o, digest, files) {
		return o.flush(out)
	}

	version := Version
	if o.tty {
		version = terminalText(version)
	}
	if _, err := fmt.Fprintf(out, "harness-sync %s | skill bundle sha256 %s\n\n", version, digest); err != nil {
		return err
	}
	for i, file := range files {
		if i > 0 {
			if _, err := fmt.Fprintf(out, "\n\n--- %s ---\n\n", file.name); err != nil {
				return err
			}
		}
		if _, err := out.Write(file.data); err != nil {
			return err
		}
	}
	return nil
}
