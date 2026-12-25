//go:build unix

package archive

import (
	"os"
	"syscall"
)

// sidecarOpenFlags prevents OpenFile from blocking if a regular sidecar is
// swapped for a FIFO between Lstat and OpenFile, and refuses a trailing symlink.
func sidecarOpenFlags() int {
	return os.O_RDONLY | syscall.O_NONBLOCK | syscall.O_NOFOLLOW
}
