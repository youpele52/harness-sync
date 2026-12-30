package mdsource

import (
	"io/fs"
	"os"
	"path"
	"strings"

	"harness-sync/internal/markdown"
)

const folderAgentFile = "agent.md"

// agentFolder finds <name>/agent.md. It returns nothing for an ordinary file.
// If <name>.md exists too, neither is used, because the harness does not say
// which one it loads.
func agentFolder(root *os.Root, dir string, entry fs.DirEntry) (file, issue string) {
	name, single := strings.CutSuffix(entry.Name(), ".md")
	if !entry.IsDir() && !single {
		return "", ""
	}
	if entry.IsDir() {
		name = entry.Name()
	}
	inFolder := path.Join(dir, name, folderAgentFile)
	folder, folderErr := root.Lstat(inFolder)
	other, fileErr := root.Lstat(path.Join(dir, name+".md"))
	if folderErr == nil && fileErr == nil && !other.IsDir() {
		return "", "both " + name + ".md and " + name + "/" + folderAgentFile + " define this agent; keep one"
	}
	switch {
	case !entry.IsDir():
		return "", ""
	case folderErr != nil:
		return "", "no " + folderAgentFile + " in this folder"
	case !folder.Mode().IsRegular():
		return "", folderAgentFile + " is not a regular file"
	}
	return inFolder, ""
}

// folderDeclaredNames is best effort for a definition that is not used.
func folderDeclaredNames(root *os.Root, item string) []string {
	var names []string
	for _, file := range []string{item, path.Join(item, folderAgentFile)} {
		if data, err := ReadDefinition(root, file); err == nil {
			if parsed, err := markdown.ParsePortable(data); err == nil {
				names = append(names, declaredNames(parsed.Metadata)...)
			}
		}
	}
	return names
}
