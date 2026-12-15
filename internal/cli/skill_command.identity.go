package cli

import (
	"fmt"

	"harness-sync/internal/securefs"
)

func skillObjectIdentity(path string) (string, error) {
	root, err := securefs.OpenRoot(path)
	if err != nil {
		return "", fmt.Errorf("open skill object identity: %w", err)
	}
	defer root.Close()
	return securefs.RootIdentity(root)
}
