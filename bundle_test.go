package archive

import (
	"slices"
	"testing"

	sdk "github.com/beamfall/plugin-sdk"
)

// wantBundleVersion is the release semver this head carries: the release step
// tags the head `v`+wantBundleVersion, so a bundle Version left behind by a
// tag bump fails here instead of shipping a stale identity.
const wantBundleVersion = "0.1.4"

// CORE-2364: the scanner uses this declaration for both admission and
// retirement of previously catalogued images (CORE-2361).
func TestBundlePreservesArchivePhotos(t *testing.T) {
	classes := Bundle().MediaClasses
	for _, class := range []string{"video", "image"} {
		if !slices.Contains(classes, class) {
			t.Errorf("archive classes %v exclude %q content", classes, class)
		}
	}
}

// TestBundleVersionMatchesReleaseTag pins Bundle().Version to the semver of
// the release tag applied to this head.
func TestBundleVersionMatchesReleaseTag(t *testing.T) {
	if got := Bundle().Version; got != wantBundleVersion {
		t.Fatalf("Bundle().Version = %q, want %q", got, wantBundleVersion)
	}
}

// TestBundleCompatibleWithPinnedSDK pins the declared [SDKFloor, SDKCeiling]
// range against the SDK identity this module pins, so a bundle whose range
// excludes its own pinned SDK fails here rather than at core load time
// (see sdk.CompatibleWithSDK).
func TestBundleCompatibleWithPinnedSDK(t *testing.T) {
	b := Bundle()
	if !sdk.CompatibleWithSDK(b, sdk.Version) {
		t.Fatalf("Bundle() compat range [%s, %s] excludes pinned SDK %s", b.SDKFloor, b.SDKCeiling, sdk.Version)
	}
}

// TestBundleDisplayName pins the name hosts show for this plugin and the ID
// they key on: the label is "Archive" and the ID is "archive" (renamed from the
// legacy "familyarchive" ID in v0.2.0).
func TestBundleDisplayName(t *testing.T) {
	b := Bundle()
	if b.ID != "archive" {
		t.Fatalf("Bundle().ID = %q, want %q", b.ID, "archive")
	}
	for locale, want := range map[string]string{"en": "Archive", "fr": "Archives"} {
		if got := b.DisplayName[locale]; got != want {
			t.Errorf("Bundle().DisplayName[%q] = %q, want %q", locale, got, want)
		}
	}
}

// TestBundleMediaLabels pins what hosts call this plugin's media: the media
// label and the home-video class label both read "Video", while the class ID
// stored on parsed media stays home-video.
func TestBundleMediaLabels(t *testing.T) {
	b := Bundle()
	for locale, want := range map[string]string{"en": "Video", "fr": "Vidéo"} {
		if got := b.MediaLabel[locale]; got != want {
			t.Errorf("Bundle().MediaLabel[%q] = %q, want %q", locale, got, want)
		}
		if got := b.MediaClassLabels["home-video"][locale]; got != want {
			t.Errorf("Bundle().MediaClassLabels[home-video][%q] = %q, want %q", locale, got, want)
		}
	}
}

// TestBundleLibraryTypes pins the LibraryTypes declaration (ADR-0248,
// CORE-4026): the bundle validates cleanly and exposes the archive folder type
// with its en/fr copy, icon, group, and folder bounds.
func TestBundleLibraryTypes(t *testing.T) {
	b := Bundle()
	if err := sdk.ValidateBundle(b); err != nil {
		t.Fatalf("sdk.ValidateBundle(Bundle()) = %v, want nil", err)
	}
	spec, ok := sdk.LibraryTypeByID(b, "archive")
	if !ok {
		t.Fatalf("sdk.LibraryTypeByID(Bundle(), %q) not found", "archive")
	}
	if spec.Group != sdk.LibraryGroupLocal {
		t.Errorf("LibraryType %q Group = %q, want %q", spec.ID, spec.Group, sdk.LibraryGroupLocal)
	}
	if spec.Icon != "camera" {
		t.Errorf("LibraryType %q Icon = %q, want %q", spec.ID, spec.Icon, "camera")
	}
	if spec.Setup.Kind != sdk.LibrarySetupFolder {
		t.Errorf("LibraryType %q Setup.Kind = %q, want %q", spec.ID, spec.Setup.Kind, sdk.LibrarySetupFolder)
	}
	wantFolders := sdk.LibraryFolderRange{Min: 1, Max: 0}
	if spec.Setup.Folders != wantFolders {
		t.Errorf("LibraryType %q Setup.Folders = %+v, want %+v", spec.ID, spec.Setup.Folders, wantFolders)
	}
	for locale, want := range map[string]string{"en": "Archive", "fr": "Archives"} {
		if got := spec.DisplayName[locale]; got != want {
			t.Errorf("LibraryType %q DisplayName[%q] = %q, want %q", spec.ID, locale, got, want)
		}
	}
	for locale, want := range map[string]string{
		"en": "Home videos, photos, and personal media.",
		"fr": "Vidéos familiales, photos et médias personnels.",
	} {
		if got := spec.Description[locale]; got != want {
			t.Errorf("LibraryType %q Description[%q] = %q, want %q", spec.ID, locale, got, want)
		}
	}
}

func TestBundleMediaSubtitle(t *testing.T) {
	segments := Bundle().MediaSubtitle
	if len(segments) == 0 {
		t.Fatal("Bundle().MediaSubtitle is empty")
	}
	lookup := func(fields map[string]string) func(string) (string, bool) {
		return func(name string) (string, bool) {
			v, ok := fields[name]
			return v, ok
		}
	}
	got := sdk.RenderMediaSubtitle(segments, "en", lookup(map[string]string{
		"source-folder": "Summer 2024",
		"uploader":      "Family Cam",
		"camera-model":  "FDR-AX53",
	}))
	if got != "Summer 2024 · Family Cam · FDR-AX53" {
		t.Fatalf("RenderMediaSubtitle = %q, want %q", got, "Summer 2024 · Family Cam · FDR-AX53")
	}
	if got := sdk.RenderMediaSubtitle(segments, "en", lookup(nil)); got != "" {
		t.Fatalf("RenderMediaSubtitle(empty) = %q, want empty", got)
	}
}

func TestBundleSupportsPreviewClips(t *testing.T) {
	if !Bundle().SupportsPreviewClips {
		t.Fatal("Bundle().SupportsPreviewClips = false, want true")
	}
}

func TestBundleHomeRows(t *testing.T) {
	b := Bundle()
	if err := sdk.ValidateBundle(b); err != nil {
		t.Fatalf("sdk.ValidateBundle(Bundle()) = %v, want nil", err)
	}
	if len(b.HomeRows) == 0 {
		t.Fatal("Bundle().HomeRows is empty")
	}
	if len(b.HomeRows) > sdk.MaxHomeRows {
		t.Fatalf("len(Bundle().HomeRows) = %d, want <= %d", len(b.HomeRows), sdk.MaxHomeRows)
	}

	suggested := 0
	gotIDs := make([]string, 0, len(b.HomeRows))
	for _, row := range b.HomeRows {
		gotIDs = append(gotIDs, row.ID)
		if !slices.Contains(sdk.HomeRowKinds(), row.Kind) {
			t.Errorf("HomeRow %q Kind = %q, want one of %v", row.ID, row.Kind, sdk.HomeRowKinds())
		}
		for _, locale := range []string{"en", "fr"} {
			if row.Title[locale] == "" {
				t.Errorf("HomeRow %q missing Title[%q]", row.ID, locale)
			}
		}
		if row.Suggested {
			suggested++
		}
	}
	if suggested != 2 || suggested > sdk.MaxSuggestedHomeRows {
		t.Fatalf("suggested HomeRows = %d, want 2 (<= %d)", suggested, sdk.MaxSuggestedHomeRows)
	}
	wantIDs := []string{"recently-added", "events", "trips"}
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("HomeRows IDs = %v, want %v", gotIDs, wantIDs)
	}
}
