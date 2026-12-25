//go:build unix

package archive

import (
	"os"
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

	// Simulate a regular file swapped to a FIFO after root.Lstat: opening with
	// sidecarOpenFlags must return immediately without a writer, and f.Stat
	// must identify it as non-regular so readSidecarRaw rejects it.
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	openDone := make(chan error, 1)
	go func() {
		f, err := root.OpenFile("clip.json", sidecarOpenFlags(), 0)
		if err != nil {
			openDone <- err
			return
		}
		info, statErr := f.Stat()
		_ = f.Close()
		if statErr != nil {
			openDone <- statErr
			return
		}
		if info.Mode().IsRegular() {
			openDone <- os.ErrInvalid
			return
		}
		openDone <- nil
	}()
	select {
	case err := <-openDone:
		if err != nil {
			t.Fatalf("non-blocking FIFO open check failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("root.OpenFile with sidecarOpenFlags hung on a FIFO")
	}
}
