//go:build !darwin && !linux && !windows

package securefs

import (
	"fmt"
	"os"
)

// CheckStateRoot fails closed until native state-directory ownership and ACL
// validation is implemented and tested for the platform.
func CheckStateRoot(_ *os.Root) error {
	return fmt.Errorf("native state-root ownership and ACL validation is not implemented on this platform")
}
