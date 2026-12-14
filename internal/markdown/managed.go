package markdown

import (
	"regexp"
	"strings"
)

// GeneratedMarker detects harness-sync adapter markers as a reason to reject
// source promotion. A marker never establishes destination ownership.
var generatedMarker = regexp.MustCompile(`^(?:<!-- harness-sync:managed version=[0-9]+ target=[a-z-]+ source=[^ ]+ -->|# harness-sync:managed version=[0-9]+ target=[a-z-]+ source=[^ ]+)$`)

func GeneratedMarker(data []byte) bool {
	for line := range strings.SplitSeq(string(data), "\n") {
		if generatedMarker.MatchString(strings.TrimSpace(line)) {
			return true
		}
	}
	return false
}
