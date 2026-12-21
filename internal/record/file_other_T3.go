//go:build !unix && !windows

package record

import "os"

const readFlags = os.O_RDONLY

// No supported link-count check on this platform.
func singleLink(*os.File, os.FileInfo) bool { return false }
