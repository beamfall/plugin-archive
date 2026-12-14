//go:build unix

package archive

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A FIFO named like a sidecar must be skipped, never opened: opening one for
// reading blocks until a writer appears, which would hang the scan.
func TestReadSidecarFIFOIsSkipped(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "clip.json"), 0o644); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	done := make(chan sidecarMetadata, 1)
	go func() { done <- readSidecar(filepath.Join(dir, "clip.mp4")) }()
	select {
	case got := <-done:
		if got != (sidecarMetadata{}) {
			t.Fatalf("FIFO sidecar metadata = %#v, want empty", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("readSidecar hung on a FIFO sidecar")
	}
}
