package cli

import (
	"fmt"
	"io"
	"io/fs"

	harnessskill "harness-sync/skills/harness-sync"
)

func printSkillBundle(out io.Writer, full bool) int {
	digest, err := harnessskill.Digest()
	if err != nil {
		fmt.Fprintln(out, err)
		return 3
	}
	fmt.Fprintf(out, "harness-sync %s | skill bundle sha256 %s\n\n", Version, digest)
	root, err := harnessskill.Files()
	if err != nil {
		fmt.Fprintln(out, err)
		return 3
	}
	paths := []string{"SKILL.md"}
	if full {
		matches, err := fs.Glob(root, "references/*.md")
		if err != nil {
			fmt.Fprintln(out, err)
			return 3
		}
		paths = append(paths, matches...)
	}
	for index, name := range paths {
		data, err := fs.ReadFile(root, name)
		if err != nil {
			fmt.Fprintln(out, err)
			return 3
		}
		if index > 0 {
			fmt.Fprintf(out, "\n\n--- %s ---\n\n", name)
		}
		if _, err := out.Write(data); err != nil {
			return 3
		}
	}
	return 0
}
