package archive

import (
	"os"
	"path/filepath"
	"strings"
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

func TestReadSidecarRejectsSymlinksAndNonRegularFiles(t *testing.T) {
	for _, tc := range []struct {
		name    string
		sidecar string
		target  string
		inDir   bool
	}{
		{name: "symlink .json outside dir", sidecar: "clip.json", target: "outside.json"},
		{name: "symlink .json inside dir", sidecar: "clip.json", target: "inside.json", inDir: true},
		{name: "symlink .info.json outside dir", sidecar: "clip.info.json", target: "outside.json"},
		{name: "symlink .info.json inside dir", sidecar: "clip.info.json", target: "inside.json", inDir: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := t.TempDir()
			dir := filepath.Join(parent, "library")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			targetDir := parent
			if tc.inDir {
				targetDir = dir
			}
			target := filepath.Join(targetDir, tc.target)
			if err := os.WriteFile(target, []byte(`{"title":"Secret"}`), 0o600); err != nil {
				t.Fatal(err)
			}
			linkTarget := target
			if tc.inDir {
				linkTarget = tc.target
			}
			if err := os.Symlink(linkTarget, filepath.Join(dir, tc.sidecar)); err != nil {
				t.Skipf("symlink: %v", err)
			}
			if got := readSidecar(filepath.Join(dir, "clip.mp4")); got != (sidecarMetadata{}) {
				t.Fatalf("symlink sidecar %q metadata = %#v, want empty", tc.sidecar, got)
			}
		})
	}

	t.Run("directory sidecar is ignored", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "clip.json"), 0o700); err != nil {
			t.Fatal(err)
		}
		if got := readSidecar(filepath.Join(dir, "clip.mp4")); got != (sidecarMetadata{}) {
			t.Fatalf("directory sidecar metadata = %#v, want empty", got)
		}
	})

	t.Run("non-local sidecar path is ignored", func(t *testing.T) {
		for _, name := range []string{"", ".", "..", "/"} {
			if _, _, ok := readSidecarRaw(name, maxSidecarBytes); ok {
				t.Fatalf("readSidecarRaw(%q) succeeded, want false", name)
			}
		}
	})

	t.Run("regular sidecar inside symlinked folder is read", func(t *testing.T) {
		realDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(realDir, "clip.json"), []byte(`{"title":"Vacation"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		linkDir := filepath.Join(t.TempDir(), "library")
		if err := os.Symlink(realDir, linkDir); err != nil {
			t.Skipf("symlink: %v", err)
		}
		if got := readSidecar(filepath.Join(linkDir, "clip.mp4")); got.Title != "Vacation" {
			t.Fatalf("regular sidecar in symlinked folder Title = %q, want %q", got.Title, "Vacation")
		}
	})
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

func TestClassImageMatchesBundleLabel(t *testing.T) {
	if _, ok := Bundle().MediaClassLabels[classImage]; !ok {
		t.Fatalf("Bundle().MediaClassLabels has no entry for classImage %q", classImage)
	}
}

func TestParseClassifiesImages(t *testing.T) {
	p := New()
	for _, tc := range []struct {
		path      string
		wantClass string
		wantTitle string
	}{
		{"Summer 2024/IMG_0001.jpg", classImage, "Summer 2024"},
		{"Summer 2024/sunset.JPEG", classImage, "sunset"},
		{"Scans/letter.png", classImage, "letter"},
		{"Photos/portrait.heic", classImage, "portrait"},
		{"Photos/panorama.webp", classImage, "panorama"},
		{"Summer 2024/MVI_0007.mp4", classHomeVideo, "Summer 2024"},
		{"Summer 2024/clip.mov", classHomeVideo, "clip"},
	} {
		got, ok := p.Parse(tc.path, sdk.ParseProbe{})
		if !ok {
			t.Fatalf("Parse(%q) = false, want true", tc.path)
		}
		if got.Class != tc.wantClass {
			t.Errorf("Parse(%q).Class = %q, want %q", tc.path, got.Class, tc.wantClass)
		}
		if got.Title != tc.wantTitle {
			t.Errorf("Parse(%q).Title = %q, want %q", tc.path, got.Title, tc.wantTitle)
		}
	}
}

func TestTitleFromCameraTimestamp(t *testing.T) {
	for path, want := range map[string]string{
		"Holiday/2024-03-01 12.30.45.mov":   "Holiday",
		"Holiday/2024-03-01 12-30-45.jpg":   "Holiday",
		"Holiday/2024-03-01 12.30.45-1.jpg": "Holiday",
		"2024-03-01 12.30.45.mov":           "2024-03-01 12 30 45",
		// The rename template's form keeps its title, whatever it is.
		"Holiday/2024-03-01 - 12 30 45.mov": "12 30 45",
		"Holiday/2024-03-01 Picnic.mov":     "Picnic",
		"Holiday/2024-03-01 99.99.99.mov":   "99 99 99",
	} {
		if got := titleFromPath(path); got != want {
			t.Errorf("titleFromPath(%q) = %q, want %q", path, got, want)
		}
	}
	got, ok := New().Parse("Holiday/2024-03-01 12.30.45.mov", sdk.ParseProbe{})
	if !ok || got.Title != "Holiday" || got.Year != 2024 {
		t.Errorf("Parse() = %+v, %v, want Title=Holiday Year=2024", got, ok)
	}
}

func TestReadInfoSidecarSizeLimit(t *testing.T) {
	for _, tc := range []struct {
		name string
		pad  int
		want string
	}{
		{"over the plain sidecar limit", maxSidecarBytes, "Real title"},
		{"over the info sidecar limit", maxInfoSidecarBytes, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := filepath.Join(t.TempDir(), "clip.info.json")
			body := `{"title":"Real title","automatic_captions":"` + strings.Repeat("x", tc.pad) + `"}`
			if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := readInfoSidecar(name).Title; got != tc.want {
				t.Errorf("Title = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTitleAndSourceFolderCleanPath(t *testing.T) {
	if got := titleFromPath("a/b/../c/IMG_0042.mp4"); got != "c" {
		t.Errorf("titleFromPath traversal = %q, want %q", got, "c")
	}
	if got := sourceFolder("a/b/../c/IMG_0042.mp4"); got != "c" {
		t.Errorf("sourceFolder traversal = %q, want %q", got, "c")
	}
	if got := sourceFolder("Family/.."); got != "" {
		t.Errorf("sourceFolder parent collapse = %q, want empty", got)
	}
}

func TestReadSidecarYtDlpInfoJSONAndPhotoExportExclusion(t *testing.T) {
	t.Run("photo-export .json still excludes description", func(t *testing.T) {
		dir := t.TempDir()
		photoExport := `{"title":"Beach","description":"Google Photos caption should be ignored"}`
		if err := os.WriteFile(filepath.Join(dir, "IMG_0001.json"), []byte(photoExport), 0o600); err != nil {
			t.Fatal(err)
		}
		got := readSidecar(filepath.Join(dir, "IMG_0001.jpg"))
		if got.Title != "Beach" {
			t.Errorf("Title = %q, want %q", got.Title, "Beach")
		}
		if got.Summary != "" {
			t.Errorf("Summary = %q, want empty (photo-export description must be excluded)", got.Summary)
		}
	})

	t.Run("yt-dlp .info.json extracts supported fields", func(t *testing.T) {
		dir := t.TempDir()
		infoJSON := `{
			"title": "Mountain Hike",
			"upload_date": "20230815",
			"uploader": "Trail Cam",
			"channel": "Fallback Channel",
			"webpage_url": "https://example.com/watch?v=123",
			"description": "4K hike through the ridge.",
			"extractor": "youtube"
		}`
		mediaPath := filepath.Join(dir, "hike.mp4")
		if err := os.WriteFile(mediaPath, []byte("video"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "hike.info.json"), []byte(infoJSON), 0o600); err != nil {
			t.Fatal(err)
		}

		p := New()
		parsed, ok := p.Parse(mediaPath, sdk.ParseProbe{})
		if !ok {
			t.Fatal("Parse() = false, want true")
		}
		if parsed.Title != "Mountain Hike" || parsed.Year != 2023 || parsed.Class != classHomeVideo {
			t.Errorf("Parse() = %+v, want Title='Mountain Hike', Year=2023, Class=%q", parsed, classHomeVideo)
		}

		fields := p.ParseTypedMediaFields(mediaPath, sdk.ParseProbe{})
		gotText := map[string]string{}
		var gotDate time.Time
		for _, f := range fields {
			if f.Name == "capture-date" {
				gotDate = f.Date
			} else {
				gotText[f.Name] = f.Text
			}
		}
		wantDate := time.Date(2023, time.August, 15, 12, 0, 0, 0, time.UTC)
		if !gotDate.Equal(wantDate) {
			t.Errorf("capture-date = %v, want %v", gotDate, wantDate)
		}
		for k, want := range map[string]string{
			"sidecar-title":   "Mountain Hike",
			"sidecar-summary": "4K hike through the ridge.",
			"uploader":        "Trail Cam",
			"extractor":       "youtube",
			"webpage-url":     "https://example.com/watch?v=123",
		} {
			if gotText[k] != want {
				t.Errorf("field %q = %q, want %q", k, gotText[k], want)
			}
		}
	})

	t.Run("yt-dlp .info.json falls back to channel when uploader is empty", func(t *testing.T) {
		dir := t.TempDir()
		infoJSON := `{"title":"Clip","channel":"My Channel"}`
		if err := os.WriteFile(filepath.Join(dir, "clip.info.json"), []byte(infoJSON), 0o600); err != nil {
			t.Fatal(err)
		}
		got := readSidecar(filepath.Join(dir, "clip.mp4"))
		if got.Uploader != "My Channel" {
			t.Errorf("Uploader = %q, want %q", got.Uploader, "My Channel")
		}
	})

	t.Run("archive .json wins over .info.json on overlapping fields", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "clip.json"), []byte(`{"title":"Custom Title","summary":"Custom Summary","captureDate":"2022-01-02"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "clip.info.json"), []byte(`{"title":"YT Title","description":"YT Desc","upload_date":"20230815","uploader":"YT User","extractor":"youtube"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		got := readSidecar(filepath.Join(dir, "clip.mp4"))
		if got.Title != "Custom Title" || got.Summary != "Custom Summary" || got.CaptureDate != "2022-01-02" {
			t.Errorf("archive .json should win: got %+v", got)
		}
		if got.Uploader != "YT User" || got.Extractor != "youtube" {
			t.Errorf(".info.json should fill missing fields: got %+v", got)
		}
	})

	t.Run("malformed .info.json is ignored", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "clip.info.json"), []byte(`{not json`), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := readSidecar(filepath.Join(dir, "clip.mp4")); got != (sidecarMetadata{}) {
			t.Errorf("malformed .info.json = %+v, want empty", got)
		}
	})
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
