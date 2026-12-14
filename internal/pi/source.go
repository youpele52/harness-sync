package pi

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"harness-sync/internal/mdsource"
)

// SourceInventory is deliberately incomplete: Pi also supports configured
// skill paths and other forms, and extension agent recognition is unverified.
type SourceInventory struct {
	mdsource.Inventory
	Extension       ExtensionEvidence `json:"extension"`
	SharedSkillRoot string            `json:"shared_skill_root"`
}

// InspectSource inventories direct directory skills and reports agent files
// skipped without reading them. It neither launches Pi nor authorizes source
// promotion, and does not infer that settings entries are independently owned.
func InspectSource(rootPath string) (SourceInventory, error) {
	return InspectFiltered(rootPath, nil)
}
func InspectFiltered(rootPath string, skip mdsource.SkipManaged) (SourceInventory, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return SourceInventory{}, fmt.Errorf("Pi shared user skill root cannot be resolved")
	}
	sharedSkillRoot := filepath.Join(home, ".agents", "skills")
	inventory, err := mdsource.Inspect(rootPath, mdsource.Options{Skip: skip})
	if err != nil {
		return SourceInventory{}, err
	}
	extension := InspectExtension(rootPath)
	inventory.Warnings = append(inventory.Warnings, "Pi configured skill paths, shared .agents/skills discovery, and standalone skill forms are not inspected", "Pi agents skipped: extension recognition is not verified")
	issues, err := skippedAgentFiles(rootPath)
	if err != nil {
		return SourceInventory{}, err
	}
	inventory.Issues = append(inventory.Issues, issues...)
	return SourceInventory{Inventory: inventory, Extension: extension, SharedSkillRoot: sharedSkillRoot}, nil
}

func skippedAgentFiles(rootPath string) ([]mdsource.Issue, error) {
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat("agents")
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("Pi agents root is not a real directory")
	}
	issues := []mdsource.Issue{}
	err = fs.WalkDir(root.FS(), "agents", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if name == "agents" || entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			issues = append(issues, mdsource.Issue{Path: name, Reason: "symlinked Pi agent path not inspected"})
		} else if strings.HasSuffix(path.Base(name), ".md") && !strings.HasSuffix(name, ".chain.md") {
			issues = append(issues, mdsource.Issue{Path: name, Reason: "Pi agent definition skipped; extension recognition not verified"})
		}
		return nil
	})
	return issues, err
}
