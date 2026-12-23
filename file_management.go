package archive

import sdk "github.com/beamfall/plugin-sdk"

// fileManagementSpec declares how Archive Libraries organize personal archive
// files, match sidecar metadata and captions, and write back non-biometric,
// non-GPS descriptive fields to JSON and XMP sidecars.
func fileManagementSpec() *sdk.FileManagementSpec {
	return &sdk.FileManagementSpec{
		StorageBacked:  true,
		FolderUnitMode: "none",
		Presets: []sdk.NamingPresetSpec{
			{
				ID:          "year-event-or-trip",
				DisplayName: sdk.LocaleString{"en": "Year / Event or Trip", "fr": "Année / Événement ou voyage"},
				Template:    `[{media.capture-date|year}/][{rel.contains.title}/][{media.capture-date|iso} - ]{title}.{ext}`,
				Default:     true,
			},
			{
				ID:          "year-source-folder",
				DisplayName: sdk.LocaleString{"en": "Year / Source Folder", "fr": "Année / Dossier source"},
				Template:    `[{media.capture-date|year}/][{media.source-folder}/][{media.capture-date|iso} - ]{title}.{ext}`,
			},
			{
				ID:          "chronological",
				DisplayName: sdk.LocaleString{"en": "Chronological (Year / Month)", "fr": "Chronologique (Année / Mois)"},
				Template:    `[{media.capture-date|year}/][{media.capture-date|month}/][{media.capture-date|iso} - ]{title}.{ext}`,
			},
		},
		CompanionSidecars: []sdk.CompanionSidecarSpec{
			{
				Kind:            "metadata",
				MatchMode:       "stem-exact",
				Extensions:      []string{"json", "xmp"},
				RenameWithMedia: true,
			},
			{
				Kind:            "metadata",
				MatchMode:       "stem-suffix",
				Suffixes:        []string{".info"},
				Extensions:      []string{"json"},
				RenameWithMedia: true,
			},
			{
				Kind:            "caption",
				MatchMode:       "stem-exact",
				Extensions:      []string{"srt", "vtt"},
				RenameWithMedia: true,
			},
			{
				Kind:            "caption",
				MatchMode:       "stem-dot",
				Extensions:      []string{"srt", "vtt"},
				RenameWithMedia: true,
			},
		},
		TagWriteback: &sdk.TagWritebackSpec{
			Formats: []string{"json-sidecar", "xmp-sidecar"},
			FieldMappings: []sdk.TagFieldMappingSpec{
				{
					Source: "title",
					FormatKeys: map[string]string{
						"json-sidecar": "title",
						"xmp-sidecar":  "dc:title",
					},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source: "media.sidecar-summary",
					FormatKeys: map[string]string{
						"json-sidecar": "summary",
						"xmp-sidecar":  "dc:description",
					},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source: "media.capture-date",
					FormatKeys: map[string]string{
						"json-sidecar": "captureDate",
						"xmp-sidecar":  "xmp:CreateDate",
					},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source: "media.camera-make",
					FormatKeys: map[string]string{
						"json-sidecar": "cameraMake",
						"xmp-sidecar":  "tiff:Make",
					},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source: "media.camera-model",
					FormatKeys: map[string]string{
						"json-sidecar": "cameraModel",
						"xmp-sidecar":  "tiff:Model",
					},
					MultiValue: "first",
					Writable:   true,
				},
			},
		},
		HygieneRules: &sdk.DiskHygieneSpec{
			JunkGlobs:             []string{".DS_Store", "Thumbs.db", "desktop.ini", "*.tmp", "*.part"},
			FlagUnmatchedSidecars: true,
		},
	}
}
