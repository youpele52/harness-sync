package state

import "harness-sync/internal/jsoncheck"

func uniqueJSON(data []byte) error {
	return jsoncheck.Validate(data)
}
