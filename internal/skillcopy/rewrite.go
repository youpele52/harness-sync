package skillcopy

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"harness-sync/internal/markdown"
)

const (
	definition    = "SKILL.md"
	maxDefinition = 4 << 20
)

// Source is a skill folder to copy. With a Name, the copy differs from Path
// only in the frontmatter name of its top-level SKILL.md. The digest, the file
// hashes and the staged copy all describe that derived tree.
type Source struct{ Path, Name string }

// Digest hashes the copy that Stage would create.
func (s Source) Digest() (string, error) { return digestTree(s, nil) }

func (s Source) check(w *treeWalker) error {
	if s.Name != "" && !w.renamed {
		return fmt.Errorf("%s: not found; a renamed skill needs it", filepath.Join(s.Path, definition))
	}
	return nil
}

// rewrite returns the changed definition, or nil for a file that stays as it is.
func (w *treeWalker) rewrite(name string, file *os.File, size int64) ([]byte, error) {
	if w.source.Name == "" || name != definition {
		return nil, nil
	}
	path := filepath.Join(w.source.Path, definition)
	if size > maxDefinition {
		return nil, fmt.Errorf("%s: exceeds %d bytes", path, maxDefinition)
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(file, data); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	data, err := markdown.WithName(data, w.source.Name)
	if err != nil {
		return nil, fmt.Errorf("cannot rename skill in %s: %w", path, err)
	}
	w.renamed = true
	return data, nil
}
