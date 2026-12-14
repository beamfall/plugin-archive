package archive

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/beamfall/plugin-sdk"
)

func TestCaptureDateSkipsMalformedHigherPriorityValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	fallback := time.Date(2024, time.March, 4, 5, 6, 7, 0, time.UTC)
	if err := os.Chtimes(path, fallback, fallback); err != nil {
		t.Fatal(err)
	}
	sidecar := sidecarMetadata{CaptureDate: "unknown"}
	probe := sdk.ParseProbe{Tags: map[string]string{
		"creation_time": "invalid",
		"date":          "2023-01-02",
	}}
	want := time.Date(2023, time.January, 2, 12, 0, 0, 0, time.UTC)
	if got, ok := captureDate(path, probe, sidecar); !ok || !got.Equal(want) {
		t.Fatalf("tag fallback = %v, %t; want %v", got, ok, want)
	}
	delete(probe.Tags, "date")
	if got, ok := captureDate(path, probe, sidecar); !ok || !got.Equal(fallback) {
		t.Fatalf("mtime fallback = %v, %t; want %v", got, ok, fallback)
	}
}

// TestSidecarPathCleansTraversal pins the filepath.Clean defense-in-depth in
// sidecarPath(): a ".."-bearing path must resolve to the cleaned sidecar path,
// not the raw traversal path.
func TestSidecarPathCleansTraversal(t *testing.T) {
	got := sidecarPath("a/b/../c/IMG_0042.mp4")
	want := "a/c/IMG_0042.json"
	if got != want {
		t.Fatalf("sidecarPath traversal: got %q, want %q", got, want)
	}
}

// TestReadSidecarLegacyKeys pins the legacy-key fallback on well-typed sidecar
// JSON: the strict camelCase decode succeeds while matching none of the legacy
// keys (capture_date, capture-date, date, creation_time, camera_make,
// camera_model), so the per-key raw pass must still read them — previously it
// ran only when the strict decode errored, leaving a well-typed legacy-only
// sidecar silently empty. Canonical keys must still win when both are present.
func TestReadSidecarLegacyKeys(t *testing.T) {
	vectors := []struct {
		name    string
		sidecar string
		want    sidecarMetadata
	}{
		{
			name:    "legacy-only keys populate metadata",
			sidecar: `{"creation_time":"2019-05-04","camera_make":"Sony","camera_model":"FDR-AX53"}`,
			want:    sidecarMetadata{CaptureDate: "2019-05-04", CameraMake: "Sony", CameraModel: "FDR-AX53"},
		},
		{
			name:    "canonical keys win over legacy counterparts",
			sidecar: `{"captureDate":"2020-01-02","date":"1999-01-01","cameraMake":"Canon","camera_make":"Sony"}`,
			want:    sidecarMetadata{CaptureDate: "2020-01-02", CameraMake: "Canon"},
		},
		{
			name:    "kebab-case capture-date is read",
			sidecar: `{"capture-date":"2018-07-15"}`,
			want:    sidecarMetadata{CaptureDate: "2018-07-15"},
		},
	}
	for _, v := range vectors {
		v := v
		t.Run(v.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "clip.json"), []byte(v.sidecar), 0o644); err != nil {
				t.Fatalf("write sidecar fixture: %v", err)
			}
			if got := readSidecar(filepath.Join(dir, "clip.mp4")); got != v.want {
				t.Fatalf("readSidecar(...) = %+v, want %+v", got, v.want)
			}
		})
	}
}

func TestReadSidecarKeepsValidKeysAroundAFieldTypeError(t *testing.T) {
	dir := t.TempDir()
	const sidecar = `{"TITLE":"Example title","captureDate":42,"CAMERAMAKE":"Example camera","camera_model":"Example model"}`
	if err := os.WriteFile(filepath.Join(dir, "clip.json"), []byte(sidecar), 0o600); err != nil {
		t.Fatal(err)
	}
	want := sidecarMetadata{Title: "Example title", CameraMake: "Example camera", CameraModel: "Example model"}
	if got := readSidecar(filepath.Join(dir, "clip.mp4")); got != want {
		t.Fatalf("sidecar = %#v, want %#v", got, want)
	}
}

func TestReadSidecarIgnoresOversizedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clip.json")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxSidecarBytes + 1); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if got := readSidecar(filepath.Join(dir, "clip.mp4")); got != (sidecarMetadata{}) {
		t.Fatalf("oversized sidecar metadata = %#v, want empty", got)
	}
}

// TestPluginIDMatchesBundleID pins PluginID against Bundle().ID: core resolves this plugin's parser via PluginID and its
// declarative bundle via Bundle().ID, keyed by the same name. A rename of
// either without the other would silently break that name-keyed routing.
func TestPluginIDMatchesBundleID(t *testing.T) {
	if got := Bundle().ID; got != PluginID {
		t.Fatalf("Bundle().ID = %q, want PluginID %q", got, PluginID)
	}
}

// TestClassHomeVideoMatchesBundleLabel pins classHomeVideo (the Class value
// Parse assigns) against the MediaClassLabels key in Bundle(): the UI looks up a class's label by this key, so a rename of
// either without the other would silently break the class label.
func TestClassHomeVideoMatchesBundleLabel(t *testing.T) {
	if _, ok := Bundle().MediaClassLabels[classHomeVideo]; !ok {
		t.Fatalf("Bundle().MediaClassLabels has no entry for classHomeVideo %q", classHomeVideo)
	}
}

// QuickTime writes com.apple.quicktime.creationdate with a colon-less zone
// offset ("+0200"), which time.RFC3339 rejects. It is an explicitly supported
// capture-date tag, so the instant must be kept like any other zoned date.
func TestParseCaptureDateQuickTimeOffset(t *testing.T) {
	for raw, want := range map[string]time.Time{
		"2021-07-14T09:30:15+0200":     time.Date(2021, 7, 14, 7, 30, 15, 0, time.UTC),
		"2021-07-14T09:30:15.250-0700": time.Date(2021, 7, 14, 16, 30, 15, 250_000_000, time.UTC),
		"2021-07-14T09:30:15Z":         time.Date(2021, 7, 14, 9, 30, 15, 0, time.UTC),
	} {
		got, ok := parseCaptureDate(raw)
		if !ok || !got.Equal(want) {
			t.Errorf("parseCaptureDate(%q) = %v, %v; want %v", raw, got, ok, want)
		}
	}
}
