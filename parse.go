// Package archive is the Archive filename/tag parser hook (formerly
// familyarchive / Family Archive). It implements the scan-facing parser seams
// via the plugin SDK (github.com/beamfall/plugin-sdk) plus the standard library.
//
// Sidecar JSON is optional and lives beside media as the same base name with a
// .json extension. The supported object fields are title, summary,
// captureDate, cameraMake, and cameraModel; legacy fallback keys are limited to
// capture_date, capture-date, date, creation_time, camera_make, and
// camera_model.
//
// Capture dates with an explicit timezone are kept as instants. Capture dates
// without timezone data are treated as local calendar dates, not UTC instants,
// and are pinned to noon UTC after dropping sub-day time. Missing, unreadable,
// or non-JSON sidecars and missing files are silently ignored so one bad local
// asset cannot fail a scan; a sidecar that parses as JSON but has an unexpected
// type on one field only drops that field, not the whole sidecar. GPS,
// face-recognition, and other biometric/location PII are intentionally never
// extracted from sidecars or tags.
package archive

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	sdk "github.com/beamfall/plugin-sdk"
)

// PluginID and classHomeVideo are the two identifiers this plugin hands to
// core: PluginID must match Bundle().ID (core's name-keyed plugin routing;
// renamed from legacy "familyarchive" in v0.2.0), and classHomeVideo must match
// the MediaClassLabels key in bundle.go (the UI's class label lookup). Sharing
// one const block, pinned together by TestPluginIDMatchesBundleID and
// TestClassHomeVideoMatchesBundleLabel in parse_test.go, means a rename of
// either can't silently break its pairing.
const (
	PluginID        = "archive"
	classHomeVideo  = "home-video"
	classImage      = "image"
	maxSidecarBytes = 1 << 20
	// A yt-dlp .info.json also holds every format, automatic caption track and
	// optional comment, so it is often larger than a hand-written sidecar.
	maxInfoSidecarBytes = 32 << 20
)

// Parser implements scan.FilenameParser plus typed and legacy Media field seams.
type Parser struct{}

// New returns a ready Parser.
func New() *Parser { return &Parser{} }

type sidecarMetadata struct {
	Title       string `json:"title"`
	Summary     string `json:"summary"`
	CaptureDate string `json:"captureDate"`
	CameraMake  string `json:"cameraMake"`
	CameraModel string `json:"cameraModel"`
	Uploader    string `json:"-"`
	Extractor   string `json:"-"`
	WebpageURL  string `json:"-"`
}

// Parse derives an Archive Media title and class from a sibling sidecar,
// then from local path context. Capture year is filled when a local date parses.
func (p *Parser) Parse(path string, probe sdk.ParseProbe) (sdk.ParsedMedia, bool) {
	sidecar := readSidecar(path)
	title := firstNonEmpty(sidecar.Title, titleFromPath(path))
	if title == "" {
		return sdk.ParsedMedia{}, false
	}
	class := classHomeVideo
	if isImagePath(path) {
		class = classImage
	}
	parsed := sdk.ParsedMedia{Title: title, Class: class}
	if captured, ok := captureDate(path, probe, sidecar); ok {
		parsed.Year = captured.Year()
	}
	return parsed, true
}

// ParseMediaFields derives text-only field hints from local sources.
func (p *Parser) ParseMediaFields(path string, probe sdk.ParseProbe) []sdk.ParsedTextField {
	sidecar := readSidecar(path)
	return parseMediaFields(path, probe, sidecar)
}

// parseMediaFields derives text-only field hints from an already-read sidecar.
func parseMediaFields(path string, probe sdk.ParseProbe, sidecar sidecarMetadata) []sdk.ParsedTextField {
	fields := make([]sdk.ParsedTextField, 0, 8)
	addField := func(name, text string) {
		if trimmed := strings.TrimSpace(text); trimmed != "" {
			fields = append(fields, sdk.ParsedTextField{Name: name, Text: trimmed})
		}
	}

	addField("source-folder", sourceFolder(path))
	addField("sidecar-title", sidecar.Title)
	addField("sidecar-summary", sidecar.Summary)
	addField("camera-make", firstNonEmpty(sidecar.CameraMake, tagValue(probe.Tags, "make", "camera_make", "com.apple.quicktime.make")))
	addField("camera-model", firstNonEmpty(sidecar.CameraModel, tagValue(probe.Tags, "model", "camera_model", "com.apple.quicktime.model")))
	addField("uploader", sidecar.Uploader)
	addField("extractor", sidecar.Extractor)
	addField("webpage-url", sidecar.WebpageURL)
	if len(fields) == 0 {
		return nil
	}
	return fields
}

// ParseTypedMediaFields derives typed local hints. Capture dates stay date
// fields, not text fields, so date Sources and sorts can use them.
func (p *Parser) ParseTypedMediaFields(path string, probe sdk.ParseProbe) []sdk.ParsedField {
	sidecar := readSidecar(path)
	fields := make([]sdk.ParsedField, 0, 6)
	for _, field := range parseMediaFields(path, probe, sidecar) {
		fields = append(fields, sdk.ParsedField{Name: field.Name, Text: field.Text})
	}
	if captured, ok := captureDate(path, probe, sidecar); ok {
		fields = append(fields, sdk.ParsedField{Name: "capture-date", Date: captured})
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

// readSidecar returns supported metadata from sibling .json and yt-dlp .info.json sidecars.
func readSidecar(path string) sidecarMetadata {
	metadata := readArchiveSidecar(sidecarPath(path))
	info := readInfoSidecar(infoSidecarPath(path))
	metadata.Title = firstNonEmpty(metadata.Title, info.Title)
	metadata.Summary = firstNonEmpty(metadata.Summary, info.Summary)
	if _, ok := parseCaptureDate(metadata.CaptureDate); !ok && info.CaptureDate != "" {
		metadata.CaptureDate = info.CaptureDate
	}
	metadata.Uploader = firstNonEmpty(metadata.Uploader, info.Uploader)
	metadata.Extractor = firstNonEmpty(metadata.Extractor, info.Extractor)
	metadata.WebpageURL = firstNonEmpty(metadata.WebpageURL, info.WebpageURL)
	return metadata
}

// readSidecarRaw reads and JSON-decodes a regular sidecar file up to limit bytes.
func readSidecarRaw(name string, limit int) ([]byte, map[string]json.RawMessage, bool) {
	dir, base := filepath.Dir(name), filepath.Base(name)
	if !filepath.IsLocal(base) || base == "." {
		return nil, nil, false
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, false
	}
	defer func() { _ = root.Close() }()
	// Opening a FIFO for reading blocks until a writer appears, which would
	// hang the scan on a sidecar that is not a regular file. Lstat refuses
	// symlinks and special files before Open; sidecarOpenFlags sets O_NONBLOCK
	// and O_NOFOLLOW on Unix so a swap to a FIFO or symlink between Lstat and
	// OpenFile cannot hang or escape; f.Stat and SameFile confirm the opened
	// descriptor is the same regular file within limit.
	info, err := root.Lstat(base)
	if err != nil || !info.Mode().IsRegular() || info.Size() > int64(limit) {
		return nil, nil, false
	}
	f, err := root.OpenFile(base, sidecarOpenFlags(), 0)
	if err != nil {
		// Intentional: a missing/unreadable sidecar is the common case (most
		// media has no sidecar at all), not a fault. Callers fall back to
		// path-derived title/date, so an empty metadata is the correct result.
		return nil, nil, false
	}
	defer func() { _ = f.Close() }()
	openedInfo, err := f.Stat()
	if err != nil || !openedInfo.Mode().IsRegular() || openedInfo.Size() > int64(limit) || !os.SameFile(info, openedInfo) {
		return nil, nil, false
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil || len(b) > limit {
		return nil, nil, false
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(b, &raw) != nil {
		return b, nil, false
	}
	return b, raw, true
}

func rawJSONString(raw map[string]json.RawMessage, key string) string {
	var s string
	if json.Unmarshal(raw[key], &s) != nil {
		return ""
	}
	return s
}

func readArchiveSidecar(name string) sidecarMetadata {
	var metadata sidecarMetadata
	b, raw, ok := readSidecarRaw(name, maxSidecarBytes)
	if len(b) == 0 {
		return metadata
	}
	if err := json.Unmarshal(b, &metadata); err != nil {
		// The decoder skips fields whose JSON types do not match. Preserve
		// the other fields, including case variants accepted by the decoder.
		var typeError *json.UnmarshalTypeError
		if !errors.As(err, &typeError) {
			return sidecarMetadata{}
		}
	}
	if !ok {
		// Intentional: the sidecar exists but is not valid JSON in either
		// shape we understand. Treated as "no sidecar metadata" rather than
		// a hard failure so one malformed sidecar can't break a scan.
		return metadata
	}
	// Aliases below are deliberately narrow: "description"
	// and bare "make"/"model" are common third-party schema keys (Google/Apple
	// Photos exports, generic camera dumps) unrelated to this plugin's fields,
	// and silently adopting them would absorb unrelated sidecar content into
	// searchable Media fields. Only Archive-shaped keys are accepted.
	// GPS coordinates and face-recognition metadata are intentionally never
	// extracted from the sidecar, in any key shape.
	//
	// rawJSONString reads only fields whose JSON value is itself a string; a
	// field with an unexpected type (e.g. captureDate as a JSON number)
	// fails to decode into a string and is skipped. This pass reads the legacy
	// keys on every sidecar because the struct decode matches only canonical
	// keys. Populated canonical text values win over their legacy fallbacks.
	metadata.Title = firstNonEmpty(metadata.Title, rawJSONString(raw, "title"))
	metadata.Summary = firstNonEmpty(metadata.Summary, rawJSONString(raw, "summary"))
	// A malformed date must not hide a valid alias in the same sidecar.
	// Check validity here only when there are distinct values to choose from.
	metadata.CaptureDate = strings.TrimSpace(metadata.CaptureDate)
	for _, key := range []string{"captureDate", "capture_date", "capture-date", "date", "creation_time"} {
		alias := strings.TrimSpace(rawJSONString(raw, key))
		if alias == "" || alias == metadata.CaptureDate {
			continue
		}
		if _, ok := parseCaptureDate(metadata.CaptureDate); ok {
			break
		}
		metadata.CaptureDate = alias
	}
	metadata.CameraMake = firstNonEmpty(metadata.CameraMake, rawJSONString(raw, "cameraMake"), rawJSONString(raw, "camera_make"))
	metadata.CameraModel = firstNonEmpty(metadata.CameraModel, rawJSONString(raw, "cameraModel"), rawJSONString(raw, "camera_model"))
	return metadata
}

// readInfoSidecar reads yt-dlp .info.json metadata without relaxing .json
// photo-export exclusions.
func readInfoSidecar(name string) sidecarMetadata {
	_, raw, ok := readSidecarRaw(name, maxInfoSidecarBytes)
	if !ok {
		return sidecarMetadata{}
	}
	return sidecarMetadata{
		Title:       strings.TrimSpace(rawJSONString(raw, "title")),
		Summary:     strings.TrimSpace(rawJSONString(raw, "description")),
		CaptureDate: strings.TrimSpace(rawJSONString(raw, "upload_date")),
		Uploader:    firstNonEmpty(rawJSONString(raw, "uploader"), rawJSONString(raw, "channel")),
		WebpageURL:  strings.TrimSpace(rawJSONString(raw, "webpage_url")),
		Extractor:   strings.TrimSpace(rawJSONString(raw, "extractor")),
	}
}

func siblingSidecarPath(path, suffix string) string {
	path = filepath.Clean(path)
	ext := filepath.Ext(path)
	if ext == "" {
		return path + suffix
	}
	return strings.TrimSuffix(path, ext) + suffix
}

// sidecarPath maps a media path to its cleaned sibling JSON sidecar path.
func sidecarPath(path string) string {
	return siblingSidecarPath(path, ".json")
}

// infoSidecarPath maps a media path to its cleaned sibling yt-dlp .info.json sidecar path.
func infoSidecarPath(path string) string {
	return siblingSidecarPath(path, ".info.json")
}

func isImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(filepath.Clean(path))) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic", ".heif", ".avif", ".tiff", ".tif", ".bmp", ".dng", ".cr2", ".nef", ".arw":
		return true
	default:
		return false
	}
}

// cameraStem matches default camera and phone file stems (IMG_1234, DSC01234,
// PXL_20240101_120000, MVI_0007). They say nothing about the video, so the
// folder name titles such a file instead.
var (
	cameraStem           = regexp.MustCompile(`(?i)^(img|mvi|dsc|dscn|pxl|vid|mov|gopr|gx|dji|mah|clip)[ _-]?\d[\w -]*$`)
	leadingISODatePrefix = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:\s+-\s+|\s+)`)
	// cameraTimestampStem matches a cleaned stem that is only a date and time
	// ("2024-03-01 12.30.45"), with an optional burst number. The rename
	// template writes "date - title", so its files never match.
	cameraTimestampStem = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\s+(?:[01]\d|2[0-3])[ -][0-5]\d[ -][0-5]\d(?:[ -]\d{1,3})?$`)
)

// datedStem recognizes a calendar date only when a title follows it.
func datedStem(path string) (string, time.Time) {
	stem := cleanName(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	prefix := leadingISODatePrefix.FindString(stem)
	if prefix != "" && len(prefix) < len(stem) {
		if date, err := time.Parse(time.DateOnly, prefix[:len(time.DateOnly)]); err == nil && date.Year() > 0 {
			return stem[len(prefix):], dateOnlyUTC(date)
		}
	}
	return stem, time.Time{}
}

// titleFromPath derives a title from the file stem. A leading ISO date prefix
// ("2024-07-18 - Picnic" or "2024-07-18 Picnic") is stripped so organizing a
// file with a date-prefixed template and re-scanning stays idempotent. A
// camera-default or date-and-time stem is titled by the parent folder alone; a stem with no
// letters ("009") is titled "<folder> - <stem>" so a course folder of numbered
// lessons stays distinct.
func titleFromPath(path string) string {
	path = filepath.Clean(path)
	stem, date := datedStem(path)
	fullStem := cleanName(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	timestamped := !date.IsZero() && cameraTimestampStem.MatchString(fullStem)
	if timestamped {
		stem = fullStem
	} else if !date.IsZero() {
		// The template already supplied a title. Its destination folder
		// (often a year or month) is not evidence for a new one.
		return stem
	}
	folder := ""
	if dir := filepath.Dir(path); dir != "." && dir != "/" {
		folder = cleanName(filepath.Base(dir))
	}
	switch {
	case stem == "":
		return folder
	case folder == "":
		return stem
	case timestamped || cameraStem.MatchString(stem):
		return folder
	case !strings.ContainsFunc(stem, unicode.IsLetter):
		return folder + " - " + stem
	}
	return stem
}

// sourceFolder surfaces the parent directory's name as a filterable Media
// field. This is PII by design, not by accident: home-video
// import folders are commonly named after people, places, or events (e.g.
// "Grandma's 80th", "Sarah_Kindergarten"), and that is the label users expect
// to filter/browse by. Callers/hosts that index this field should treat it as
// personal data, same as sidecar-title/sidecar-summary.
func sourceFolder(path string) string {
	path = filepath.Clean(path)
	dir := filepath.Dir(path)
	if dir == "." || dir == "/" {
		return ""
	}
	return cleanName(filepath.Base(dir))
}

// captureDate prefers sidecar and embedded dates, then filename, then mtime.
func captureDate(path string, probe sdk.ParseProbe, sidecar sidecarMetadata) (time.Time, bool) {
	if date, ok := parseCaptureDate(sidecar.CaptureDate); ok {
		return date, true
	}
	for _, key := range []string{"creation_time", "date", "datetimeoriginal", "date_time_original", "com.apple.quicktime.creationdate"} {
		if date, ok := parseCaptureDate(probe.Tags[key]); ok {
			return date, true
		}
	}
	if _, date := datedStem(filepath.Clean(path)); !date.IsZero() {
		return date, true
	}
	info, err := os.Stat(path)
	if err != nil {
		// Intentional: no usable sidecar/tag date and the file itself can't be
		// stat'd (e.g. transient scan-time race). Fall back to "not found"
		// rather than erroring, matching Parse's tolerance of unresolvable
		// capture dates.
		return time.Time{}, false
	}
	// Filesystem mtime is import/copy time, not true capture time; use it only
	// as a best-effort fallback when no other date exists.
	return info.ModTime().UTC(), true
}

// tzLayouts carry an explicit zone token: their offset is authoritative, so the
// instant is kept as parsed. noTZLayouts have no zone; time.Parse would silently
// stamp them UTC, shifting the calendar date by the user's offset for a
// Sortable primary browse axis. We instead drop the (untrustworthy) clock time
// and keep only the local calendar date at a fixed UTC hour.
var (
	// "Z0700" is the no-colon offset QuickTime writes in
	// com.apple.quicktime.creationdate ("2021-07-14T09:30:15+0200").
	tzLayouts   = []string{time.RFC3339, "2006-01-02T15:04:05Z0700"}
	noTZLayouts = []string{
		"2006-01-02",
		"20060102",
		"2006:01:02 15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
)

// parseCaptureDate parses known capture-date layouts and preserves date-only local dates.
func parseCaptureDate(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	for _, layout := range tzLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t, true
		}
	}
	for _, layout := range noTZLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return dateOnlyUTC(t), true
		}
	}
	return time.Time{}, false
}

// dateOnlyUTC keeps only the local calendar date the EXIF layout carried,
// discarding the sub-day clock time (honestly dropping ordering we cannot place
// on the timeline without a zone) and pinning it to noon UTC so the date never
// straddles a midnight boundary under later zone conversion.
func dateOnlyUTC(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, time.UTC)
}

// tagValue returns the first non-empty tag value for the requested names.
func tagValue(tags map[string]string, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(tags[name]); value != "" {
			return value
		}
	}
	return ""
}

// cleanName turns path-ish names into compact user-visible labels.
func cleanName(raw string) string {
	if raw == "" || raw == "." || raw == "/" {
		return ""
	}
	replaced := strings.NewReplacer("_", " ", ".", " ").Replace(raw)
	return strings.Join(strings.Fields(replaced), " ")
}

// firstNonEmpty returns the first non-empty trimmed string.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
