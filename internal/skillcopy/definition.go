package skillcopy

import (
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
)

// InspectCopy binds the reviewed definition to the exact staged tree digest.
// A nested skill is not a passive asset on recursive discovery paths.
func (s Source) InspectCopy() (definitionBytes []byte, digest string, nested bool, err error) {
	digest, err = digestTree(s, func(name string, _ fs.FileMode, dir bool, r io.Reader, size int64) error {
		if dir {
			return nil
		}
		if name != definition {
			nested = nested || strings.EqualFold(path.Base(name), definition)
			_, err := io.CopyN(io.Discard, r, size)
			return err
		}
		if size > 4194304 {
			return fmt.Errorf("skill definition exceeds size limit")
		}
		definitionBytes = make([]byte, size)
		_, err := io.ReadFull(r, definitionBytes)
		return err
	})
	return
}
