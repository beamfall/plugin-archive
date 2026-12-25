//go:build unix

package archive

import (
	"os"

	"golang.org/x/sys/unix"
)

// sidecarOpenFlags prevents OpenFile from blocking if a regular sidecar is
// swapped for a FIFO between Lstat and OpenFile, and refuses a trailing symlink.
func sidecarOpenFlags() int {
	return os.O_RDONLY | unix.O_NONBLOCK | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NOCTTY
}
