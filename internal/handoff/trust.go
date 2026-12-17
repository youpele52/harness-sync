package handoff

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func isExecutable(info os.FileInfo) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Ext(info.Name()), ".exe") || filepath.Ext(info.Name()) == ""
	}
	return info.Mode()&0111 != 0
}
