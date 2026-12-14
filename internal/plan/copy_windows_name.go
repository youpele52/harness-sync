package plan

import (
	"strings"
	"unicode/utf16"
)

// validWindowsCopyName rejects documented Windows filename hazards before a
// native filesystem-specific preflight. It does not prove name availability.
func validWindowsCopyName(name string) bool {
	if name == "" || name == "." || name == ".." || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") || len(utf16.Encode([]rune(name))) > 255 {
		return false
	}
	for _, ch := range name {
		if ch < 0x20 || strings.ContainsRune(`<>:"/\|?*`, ch) {
			return false
		}
	}
	stem := name
	if index := strings.IndexByte(stem, '.'); index >= 0 {
		stem = stem[:index]
	}
	stem = strings.ToUpper(strings.TrimRight(stem, " ."))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$", "CLOCK$", "COM¹", "COM²", "COM³", "LPT¹", "LPT²", "LPT³":
		return false
	}
	if len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '1' && stem[3] <= '9' {
		return false
	}
	return true
}
