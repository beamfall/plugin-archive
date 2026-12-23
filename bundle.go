// Package archive is the first-party Archive Domain Plugin (formerly
// familyarchive / Family Archive): household home videos and personal archive
// Media organized by Event, Person, Place, and Trip Entity Kinds. The bundle is
// purely declarative, adds no schema or query strings, and performs no network
// scraping by default.
package archive

import sdk "github.com/beamfall/plugin-sdk"

// Bundle returns the Archive plugin's declarative contribution.
func Bundle() sdk.Bundle {
	return sdk.Bundle{
		ID:                   PluginID,
		Version:              "0.1.4",
		SDKFloor:             "0.7.1",
		SDKCeiling:           "0.7.1",
		PlayerSpecs:          playerSpecs(),
		FileManagement:       fileManagementSpec(),
		DisplayName:          sdk.LocaleString{"en": "Archive", "fr": "Archives"},
		MediaLabel:           sdk.LocaleString{"en": "Video", "fr": "Vidéo"},
		MediaClasses:         []string{"video", "image"},
		SupportsPreviewClips: true,
		IdentificationPolicy: sdk.IdentificationPolicyQueue,
		Accent:               "#4B8A7A",
		LibraryTypes: []sdk.LibraryTypeSpec{{
			ID:          "archive",
			DisplayName: sdk.LocaleString{"en": "Archive", "fr": "Archives"},
			Description: sdk.LocaleString{
				"en": "Home videos, photos, and personal media.",
				"fr": "Vidéos familiales, photos et médias personnels.",
			},
			Icon:  "camera",
			Group: sdk.LibraryGroupLocal,
			Setup: sdk.LibrarySetupSpec{
				Kind:    sdk.LibrarySetupFolder,
				Folders: sdk.LibraryFolderRange{Min: 1},
			},
		}},
		MediaFields: []sdk.FieldSpec{
			{Name: "class", Type: "text",
				Label: sdk.LocaleString{"en": "Class", "fr": "Classe"}},
			{Name: "capture-date", Type: "date", Sortable: true,
				Label: sdk.LocaleString{"en": "Captured", "fr": "Date de capture"}},
			// PII disclosure: source-folder is the parent
			// directory's name, which commonly contains personal identifiers
			// (people, places, events). See sourceFolder in parse.go.
			{Name: "source-folder", Type: "text", Filterable: true,
				Label: sdk.LocaleString{"en": "Source Folder", "fr": "Dossier source"}},
			{Name: "sidecar-title", Type: "text", Searchable: true,
				Label: sdk.LocaleString{"en": "Sidecar Title", "fr": "Titre du fichier compagnon"}},
			{Name: "sidecar-summary", Type: "text", Searchable: true,
				Label: sdk.LocaleString{"en": "Sidecar Summary", "fr": "Résumé du fichier compagnon"}},
			{Name: "camera-make", Type: "text",
				Label: sdk.LocaleString{"en": "Camera Make", "fr": "Marque de l'appareil"}},
			{Name: "camera-model", Type: "text",
				Label: sdk.LocaleString{"en": "Camera Model", "fr": "Modèle de l'appareil"}},
			{Name: "uploader", Type: "text", Filterable: true, Searchable: true,
				Label: sdk.LocaleString{"en": "Uploader", "fr": "Auteur"}},
			{Name: "extractor", Type: "text", Filterable: true,
				Label: sdk.LocaleString{"en": "Source", "fr": "Source"}},
			{Name: "webpage-url", Type: "url",
				Label: sdk.LocaleString{"en": "Webpage URL", "fr": "URL de la page"}},
		},
		MediaClassLabels: map[string]sdk.LocaleString{
			classHomeVideo: {"en": "Video", "fr": "Vidéo"},
			classImage:     {"en": "Photo", "fr": "Photo"},
		},
		MediaSubtitle: []sdk.LocaleString{
			{"en": "{source-folder}"},
			{"en": "{uploader}"},
			{"en": "{camera-model}"},
		},
		EntityKinds: []sdk.EntityKind{
			{
				Name:              "event",
				DisplayName:       sdk.LocaleString{"en": "Event", "fr": "Événement"},
				PluralDisplayName: sdk.LocaleString{"en": "Events", "fr": "Événements"},
				Archetype:         "container",
				OrderedChildren:   true,
				Fields: []sdk.FieldSpec{
					{Name: "date", Type: "date", Sortable: true,
						Label: sdk.LocaleString{"en": "Date", "fr": "Date"}},
					{Name: "summary", Type: "text", Searchable: true,
						Label: sdk.LocaleString{"en": "Summary", "fr": "Résumé"}},
				},
				Relations: []sdk.RelationSpec{
					{Name: "contains", ToKind: sdk.MediaKindName},
					{Name: "at-place", ToKind: "place"},
					{Name: "features", ToKind: "person"},
				},
			},
			{
				// Person is manual-only: "appears-in" is a
				// user-curated relation. This plugin performs no face
				// recognition or other automated biometric tagging, and adding
				// any would be a new privacy-sensitive capability needing its
				// own design review, not an incremental change here.
				Name:              "person",
				DisplayName:       sdk.LocaleString{"en": "Person", "fr": "Personne"},
				PluralDisplayName: sdk.LocaleString{"en": "People", "fr": "Personnes"},
				Archetype:         "person",
				Fields: []sdk.FieldSpec{
					// PII disclosure: free-text biographic notes,
					// Searchable means the host's full-text index will contain
					// this personal data; hosts should encrypt the index at rest.
					{Name: "notes", Type: "text", Searchable: true,
						Label: sdk.LocaleString{"en": "Notes", "fr": "Notes"}},
				},
				Relations: []sdk.RelationSpec{
					{Name: "appears-in", ToKind: sdk.MediaKindName},
				},
			},
			{
				Name:              "place",
				DisplayName:       sdk.LocaleString{"en": "Place", "fr": "Lieu"},
				PluralDisplayName: sdk.LocaleString{"en": "Places", "fr": "Lieux"},
				Archetype:         "category",
				Fields: []sdk.FieldSpec{
					// PII disclosure: see person.notes above —
					// same searchable-index-at-rest caveat applies.
					{Name: "notes", Type: "text", Searchable: true,
						Label: sdk.LocaleString{"en": "Notes", "fr": "Notes"}},
				},
				Relations: []sdk.RelationSpec{
					{Name: "located-media", ToKind: sdk.MediaKindName},
				},
			},
			{
				Name:              "trip",
				DisplayName:       sdk.LocaleString{"en": "Trip", "fr": "Voyage"},
				PluralDisplayName: sdk.LocaleString{"en": "Trips", "fr": "Voyages"},
				Archetype:         "container",
				OrderedChildren:   true,
				Fields: []sdk.FieldSpec{
					{Name: "start-date", Type: "date", Sortable: true,
						Label: sdk.LocaleString{"en": "Start Date", "fr": "Date de début"}},
					{Name: "end-date", Type: "date", Sortable: true,
						Label: sdk.LocaleString{"en": "End Date", "fr": "Date de fin"}},
					{Name: "summary", Type: "text", Searchable: true,
						Label: sdk.LocaleString{"en": "Summary", "fr": "Résumé"}},
				},
				Relations: []sdk.RelationSpec{
					{Name: "contains", ToKind: sdk.MediaKindName},
					{Name: "visits", ToKind: "place"},
					{Name: "features", ToKind: "person"},
				},
			},
		},
		Layouts: []sdk.LayoutSpec{{ID: "home", Role: "browse", Sections: []sdk.SectionSpec{
			{ID: "recently-added", Kind: "shelf",
				Title:       sdk.LocaleString{"en": "Recently Added", "fr": "Ajouts récents"},
				ArtworkSlot: "thumb", Source: sdk.SourceSpec{Kind: "recently-added"}},
			{ID: "events", Kind: "grid",
				Title:       sdk.LocaleString{"en": "Events", "fr": "Événements"},
				ArtworkSlot: "poster", Source: sdk.SourceSpec{Kind: "entity-items", EntityKind: "event"}},
			{ID: "trips", Kind: "grid",
				Title:       sdk.LocaleString{"en": "Trips", "fr": "Voyages"},
				ArtworkSlot: "poster", Source: sdk.SourceSpec{Kind: "entity-items", EntityKind: "trip"}},
			{ID: "people", Kind: "grid",
				Title:       sdk.LocaleString{"en": "People", "fr": "Personnes"},
				ArtworkSlot: "portrait", Source: sdk.SourceSpec{Kind: "entity-items", EntityKind: "person"}},
			{ID: "places", Kind: "grid",
				Title:       sdk.LocaleString{"en": "Places", "fr": "Lieux"},
				ArtworkSlot: "poster", Source: sdk.SourceSpec{Kind: "entity-items", EntityKind: "place"}},
			{ID: "all-videos", Kind: "grid",
				Title:       sdk.LocaleString{"en": "All Videos", "fr": "Toutes les vidéos"},
				ArtworkSlot: "thumb", Source: sdk.SourceSpec{Kind: "all-items"}},
		}}},
		HomeRows: []sdk.HomeRowSpec{
			{
				SectionSpec: sdk.SectionSpec{
					ID:          "recently-added",
					Kind:        "shelf",
					Title:       sdk.LocaleString{"en": "Recently Added", "fr": "Ajouts récents"},
					ArtworkSlot: "thumb",
					Source:      sdk.SourceSpec{Kind: "recently-added"},
				},
				Suggested: true,
			},
			{
				SectionSpec: sdk.SectionSpec{
					ID:          "events",
					Kind:        "shelf",
					Title:       sdk.LocaleString{"en": "Events", "fr": "Événements"},
					ArtworkSlot: "poster",
					Source:      sdk.SourceSpec{Kind: "entity-items", EntityKind: "event"},
				},
				Suggested: true,
			},
			{
				SectionSpec: sdk.SectionSpec{
					ID:          "trips",
					Kind:        "shelf",
					Title:       sdk.LocaleString{"en": "Trips", "fr": "Voyages"},
					ArtworkSlot: "poster",
					Source:      sdk.SourceSpec{Kind: "entity-items", EntityKind: "trip"},
				},
			},
		},
	}
}
