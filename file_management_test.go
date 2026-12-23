package archive

import (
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

func TestFileManagementTagWritebackExcludesGPSAndBiometrics(t *testing.T) {
	tw := Bundle().FileManagement.TagWriteback
	if tw == nil {
		t.Fatal("TagWriteback is nil")
	}
	forbidden := []string{"gps", "lat", "lon", "location", "face", "biometric", "person"}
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
