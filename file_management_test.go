package archive

import (
	"slices"
	"strings"
	"testing"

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

	ctx := filetemplate.Context{
		Title: "Picnic",
		Ext:   "mp4",
		MediaFields: map[string]string{
			"capture-date": "2024-07-18",
		},
		Relations: map[string]filetemplate.RelationValue{
			"contains": {Title: "Yosemite Trip"},
		},
	}
	first := tmpl.Render(ctx)
	if first.Path != "2024/Yosemite Trip/2024-07-18 - Picnic.mp4" {
		t.Fatalf("first render = %q, want %q", first.Path, "2024/Yosemite Trip/2024-07-18 - Picnic.mp4")
	}

	parsed, ok := New().Parse(first.Path, sdk.ParseProbe{})
	if !ok {
		t.Fatalf("Parse(%q) returned ok=false", first.Path)
	}
	if parsed.Title != "Picnic" {
		t.Fatalf("Parse(%q).Title = %q, want %q", first.Path, parsed.Title, "Picnic")
	}

	ctx.Title = parsed.Title
	second := tmpl.Render(ctx)
	if second.Path != first.Path {
		t.Fatalf("second render = %q, want %q (date prefix must not repeat)", second.Path, first.Path)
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
