//go:build unix

package record

import (
	"os"
	"syscall"
)

// A swapped FIFO must not block Open while we verify the handle's identity.
const readFlags = os.O_RDONLY | syscall.O_NONBLOCK

func singleLink(_ *os.File, info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}
