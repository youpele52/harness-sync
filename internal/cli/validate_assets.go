package cli

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"harness-sync/internal/inspection"
	"harness-sync/internal/securefs"
)

var assetReference = regexp.MustCompile(`\]\((?:\./)?((?:references|scripts|assets)/[^\s#?)]+)`)

func (d *diagnostic) validateAssets(q inspection.Request) {
	for _, ids := range [][]string{q.Agents, q.Portability.Shared} {
		seen := map[string]string{}
		for _, id := range ids {
			key := strings.ToLower(id)
			if old, ok := seen[key]; ok {
				d.problem("name_collision", fmt.Sprintf("Names %q and %q collide on case-insensitive filesystems.", old, id), "Choose distinct portable names.")
			}
			seen[key] = id
		}
	}
	for _, skill := range q.Portability.Shared {
		if err := checkSkillAssets(q.Skills, skill); err != nil {
			d.Exit = 3
			d.Issues = append(d.Issues, finding{Code: "asset_reference", Severity: "error", Item: skill, Message: err.Error(), Remedy: "Check links under references/, scripts/ and assets/."})
		}
	}
}

func checkSkillAssets(dir, skill string) error {
	root, err := securefs.OpenRoot(filepath.Join(dir, skill))
	if err != nil {
		return err
	}
	defer root.Close()
	file, err := securefs.OpenParentNoFollow(root, "SKILL.md")
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := file.ReadRegular(8 << 20)
	if err != nil {
		return err
	}
	for _, ref := range assetReference.FindAllSubmatch(data, 1024) {
		path := filepath.FromSlash(string(ref[1]))
		if !filepath.IsLocal(path) || filepath.Clean(path) != path {
			return fmt.Errorf("invalid local reference: %s", path)
		}
		parent, err := securefs.OpenParentNoFollow(root, path)
		if err != nil {
			return err
		}
		obs, err := parent.ObserveBounded(8 << 20)
		parent.Close()
		if err != nil {
			return err
		}
		if obs.Kind != "file" && obs.Kind != "directory" {
			return fmt.Errorf("missing or unsafe local reference: %s", path)
		}
	}
	return nil
}
