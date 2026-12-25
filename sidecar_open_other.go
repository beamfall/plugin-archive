//go:build !unix

package archive

import "os"

func sidecarOpenFlags() int {
	return os.O_RDONLY
}
