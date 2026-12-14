package storage

import "fmt"

// PaddedName returns a 20-digit zero-padded segment name.
func PaddedName(baseOffset uint64) string {
	return fmt.Sprintf("%020d", baseOffset)
}
