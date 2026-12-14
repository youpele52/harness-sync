package plan

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"harness-sync/internal/securefs"
)

// MissingParents observes existing directory components without following
// links and returns absent ancestors in parent-first order. It is a read-only
// snapshot, not authorization to create them.
func MissingParents(root *os.Root, relative string) ([]string, error) {
	if root == nil || !fs.ValidPath(relative) || relative == "." || strings.Contains(relative, `\`) {
		return nil, fmt.Errorf("invalid target path")
	}
	missing := []string{}
	prefix := ""
	missingAncestor := false
	for component := range strings.SplitSeq(path.Dir(relative), "/") {
		if component == "." {
			continue
		}
		prefix = path.Join(prefix, component)
		if missingAncestor {
			missing = append(missing, filepath.Join(root.Name(), filepath.FromSlash(prefix)))
			continue
		}
		parent, err := securefs.OpenParentNoFollow(root, prefix)
		if err != nil {
			return nil, err
		}
		observation, err := parent.Observe()
		closeErr := parent.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		switch observation.Kind {
		case "absent":
			missingAncestor = true
			missing = append(missing, filepath.Join(root.Name(), filepath.FromSlash(prefix)))
		case "directory":
		default:
			return nil, fmt.Errorf("unsafe non-directory target parent: %s", prefix)
		}
	}
	return missing, nil
}
