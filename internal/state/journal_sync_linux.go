//go:build linux

package state

import "os"

// syncJournalFile propagates filesystem sync failures. Native Linux durability
// and the complete transaction ordering have not been validated.
func syncJournalFile(file *os.File) error {
	return file.Sync()
}
