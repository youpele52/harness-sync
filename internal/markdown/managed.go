package markdown

import (
	"regexp"
	"strings"
)

// GeneratedMarker detects harness-sync adapter markers as a reason to reject
// source promotion. A marker never establishes destination ownership.
var generatedMarker = regexp.MustCompile(`^(?:<!-- harness-sync:managed version=[0-9]+ target=([a-z-]+) source=[^ ]+ -->|# harness-sync:managed version=[0-9]+ target=([a-z-]+) source=[^ ]+)$`)

func GeneratedMarker(data []byte) bool { return MarkerTarget(data) != "" }

// MarkerTarget names the harness in the first marker, or returns "".
func MarkerTarget(data []byte) string {
	for line := range strings.SplitSeq(string(data), "\n") {
		if match := generatedMarker.FindStringSubmatch(strings.TrimSpace(line)); match != nil {
			return match[1] + match[2]
		}
	}
	return ""
}
