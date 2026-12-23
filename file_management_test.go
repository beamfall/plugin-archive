package archive

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	sdk "github.com/beamfall/plugin-sdk"
	"github.com/beamfall/plugin-sdk/filetemplate"
	"github.com/beamfall/plugin-sdk/sdktest"
)

func TestFileManagementConformance(t *testing.T) {
	bundle := Bundle()
	if err := sdk.ValidateBundle(bundle); err != nil {
		t.Fatalf("sdk.ValidateBundle: %v", err)
	}

	sdktest.RunFileManagementConformance(t, bundle, []sdktest.FileManagementFixture{
		{
			Name:     "year-event-or-trip full context",
			PresetID: "year-event-or-trip",
			Context: filetemplate.Context{
				Title: "Campfire Singalong",
				Ext:   "mp4",
				MediaFields: map[string]string{
					"capture-date": "2024-07-18",
				},
				Relations: map[string]filetemplate.RelationValue{
					"contains": {Title: "Yosemite Trip"},
				},
			},
			WantPath: "2024/Yosemite Trip/2024-07-18 - Campfire Singalong.mp4",
		},
		{
			Name:     "year-event-or-trip without event collapses container",
			PresetID: "year-event-or-trip",
			Context: filetemplate.Context{
				Title: "Backyard Snow",
				Ext:   "mov",
				MediaFields: map[string]string{
					"capture-date": "2025-01-09",
				},
			},
			WantPath: "2025/2025-01-09 - Backyard Snow.mov",
		},
		{
			Name:     "year-source-folder full context",
			PresetID: "year-source-folder",
			Context: filetemplate.Context{
				Title: "Birthday Candles",
				Ext:   "mp4",
				MediaFields: map[string]string{
					"capture-date":  "2023-11-04",
					"source-folder": "Mom's Camcorder",
				},
			},
			WantPath: "2023/Mom's Camcorder/2023-11-04 - Birthday Candles.mp4",
		},
		{
			Name:     "chronological full context",
			PresetID: "chronological",
			Context: filetemplate.Context{
				Title: "First Steps",
				Ext:   "mp4",
				MediaFields: map[string]string{
					"capture-date": "2022-05-21",
				},
			},
			WantPath: "2022/05/2022-05-21 - First Steps.mp4",
		},
		{
			Name:     "chronological missing required title",
			PresetID: "chronological",
			Context: filetemplate.Context{
				Ext: "mp4",
				MediaFields: map[string]string{
					"capture-date": "2022-05-21",
				},
			},
			WantPath:            "2022/05/2022-05-21 - .mp4",
			WantMissingRequired: true,
		},
	})
}

func TestYTDLPCompanion(t *testing.T) {
	for _, s := range Bundle().FileManagement.CompanionSidecars {
		if s.Kind == "metadata" && s.MatchMode == "stem-suffix" && s.RenameWithMedia &&
			slices.Contains(s.Suffixes, ".info") && slices.Contains(s.Extensions, "json") {
			return
		}
	}
	t.Fatalf("missing rename rule for yt-dlp companion %q", infoSidecarPath("hike.mp4"))
}

func TestChronologicalTitleRoundTrip(t *testing.T) {
	var template string
	for _, p := range Bundle().FileManagement.Presets {
		if p.ID == "chronological" {
			template = p.Template
		}
	}
	tmpl, err := filetemplate.Parse(template)
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"009", "IMG 1234"} {
		ctx := filetemplate.Context{
			Title:       title,
			Ext:         "mp4",
			MediaFields: map[string]string{"capture-date": "2024-07-18"},
		}
		path := tmpl.Render(ctx).Path
		got, ok := New().Parse(path, sdk.ParseProbe{})
		if !ok || got.Title != title {
			t.Errorf("Parse(%q) title = %q, want %q", path, got.Title, title)
		}
	}
}

func TestFileManagementRenameParseRenameIdempotent(t *testing.T) {
	var tmplStr string
	for _, p := range Bundle().FileManagement.Presets {
		if p.ID == "year-event-or-trip" {
			tmplStr = p.Template
			break
		}
	}
	tmpl, err := filetemplate.Parse(tmplStr)
	if err != nil {
		t.Fatalf("filetemplate.Parse: %v", err)
	}

	dir := t.TempDir()
	const want = "2024/2024-07-18 - Picnic.mp4"
	for _, name := range []string{"2024-07-18 Picnic.mp4", want} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		mtime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		if err := os.Chtimes(path, mtime, mtime); err != nil {
			t.Fatal(err)
		}
		parser := New()
		parsed, ok := parser.Parse(path, sdk.ParseProbe{})
		if !ok || parsed.Title != "Picnic" || parsed.Year != 2024 {
			t.Errorf("Parse(%q) = %+v", name, parsed)
		}
		fields := make(map[string]string)
		for _, f := range parser.ParseTypedMediaFields(path, sdk.ParseProbe{}) {
			if f.Name == "capture-date" {
				fields[f.Name] = f.Date.UTC().Format(time.DateOnly)
			}
		}
		if got := tmpl.Render(filetemplate.Context{Title: parsed.Title, Ext: "mp4", MediaFields: fields}); got.Path != want {
			t.Errorf("render after parsing %q = %q, want %q", name, got.Path, want)
		}
	}
}

func TestArchivePrefixValidationAndPriority(t *testing.T) {
	invalid := filepath.Join(t.TempDir(), "2023-02-29 Picnic.mp4")
	if got, ok := New().Parse(invalid, sdk.ParseProbe{}); !ok || got.Title != "2023-02-29 Picnic" || got.Year != 0 {
		t.Errorf("invalid date changed title or supplied year: %+v", got)
	}
	path := "2024-02-29 - Picnic.mp4"
	probe := sdk.ParseProbe{Tags: map[string]string{"date": "2021-01-01"}}
	if d, ok := captureDate(path, probe, sidecarMetadata{}); !ok || d.Year() != 2021 {
		t.Errorf("tag should win over filename: %v", d)
	}
	if d, ok := captureDate(path, probe, sidecarMetadata{CaptureDate: "2020-01-01"}); !ok || d.Year() != 2020 {
		t.Errorf("sidecar should win over tag and filename: %v", d)
	}
}

func TestFileManagementTagWritebackExcludesGPSAndBiometrics(t *testing.T) {
	tw := Bundle().FileManagement.TagWriteback
	if tw == nil {
		t.Fatal("TagWriteback is nil")
	}
	forbidden := []string{"gps", "geo", "lat", "lon", "location", "located-media", "place", "features", "face", "biometric", "person"}
	for _, m := range tw.FieldMappings {
		src := strings.ToLower(m.Source)
		for _, bad := range forbidden {
			if strings.Contains(src, bad) {
				t.Errorf("TagWriteback source %q must not map GPS or biometric field %q", m.Source, bad)
			}
		}
		for fmtName, key := range m.FormatKeys {
			k := strings.ToLower(key)
			for _, bad := range forbidden {
				if strings.Contains(k, bad) {
					t.Errorf("TagWriteback formatKey %s=%q must not map GPS or biometric field %q", fmtName, key, bad)
				}
			}
		}
	}
}
