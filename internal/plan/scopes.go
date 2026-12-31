package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// validateOutputScopes constrains an adapter to known direct-child output
// locations. It does not prove installation, ownership or capability.
func validateOutputScopes(roots []*os.Root, scopes []TargetOutputScope) error {
	if len(scopes) == 0 {
		return fmt.Errorf("declared output scopes are required")
	}
	seen := map[string]bool{}
	resolvedScopes := []string{}
	for _, scope := range scopes {
		if !filepath.IsAbs(scope.Root) || filepath.Clean(scope.Root) != scope.Root {
			return fmt.Errorf("output scope root must be clean and absolute")
		}
		switch scope.Artifact {
		case "skill":
			if scope.Suffix != "" {
				return fmt.Errorf("skill scope cannot have a suffix")
			}
		case "agent":
			if scope.Suffix != ".md" && scope.Suffix != ".agent.md" && scope.Suffix != ".toml" {
				return fmt.Errorf("unsupported agent scope suffix")
			}
		default:
			return fmt.Errorf("unsupported output scope")
		}
		matched := false
		for _, root := range roots {
			if root.Name() == scope.Root {
				matched = true
				continue
			}
			if _, err := targetRelative(root.Name(), scope.Root); err == nil {
				matched = true
			}
		}
		if !matched {
			return fmt.Errorf("output scope lies outside target roots: %s", scope.Root)
		}
		key := targetPathKey(scope.Root)
		if seen[key] {
			return fmt.Errorf("duplicate output scope root")
		}
		seen[key] = true
		resolved, err := ResolvePath(scope.Root)
		if err != nil {
			return err
		}
		resolved = targetPathKey(resolved)
		for _, other := range resolvedScopes {
			if contains(other, resolved) || contains(resolved, other) {
				return fmt.Errorf("overlapping output scopes: %s and %s", other, resolved)
			}
		}
		resolvedScopes = append(resolvedScopes, resolved)
	}
	return nil
}

func targetForDestination(destination string, scopes []TargetOutputScope) string {
	for _, scope := range scopes {
		if filepath.Dir(destination) == scope.Root {
			return scope.Target
		}
	}
	return ""
}

func targetForDirectory(directory string, scopes []TargetOutputScope) string {
	target := ""
	for _, scope := range scopes {
		if contains(directory, scope.Root) || contains(scope.Root, directory) {
			if target != "" && target != scope.Target {
				return ""
			}
			target = scope.Target
		}
	}
	return target
}

func matchesOutputScope(destination, kind string, scopes []TargetOutputScope) bool {
	return outputScope(destination, kind, scopes) != nil
}

func outputScope(destination, kind string, scopes []TargetOutputScope) *TargetOutputScope {
	for i := range scopes {
		scope := &scopes[i]
		if filepath.Dir(destination) != scope.Root {
			continue
		}
		name := filepath.Base(destination)
		switch scope.Artifact {
		case "skill":
			if (kind == "link" || kind == "copy") && portableName.MatchString(name) {
				return scope
			}
		case "agent":
			if (kind == "file" || kind == "copy") && strings.HasSuffix(name, scope.Suffix) && portableName.MatchString(strings.TrimSuffix(name, scope.Suffix)) {
				return scope
			}
		}
	}
	return nil
}
