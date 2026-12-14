package opencode

import "harness-sync/internal/markdown"

func managedMarker(data []byte) bool { return markdown.GeneratedMarker(data) }
