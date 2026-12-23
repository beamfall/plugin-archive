# plugin-identity Specification

## Purpose

The identity the plugin presents to a host: the display name people see in library type pickers
and the plugin ID hosts key on.

## Requirements

### Requirement: Display name

The bundle SHALL declare the display name "Archive" for `en` and "Archives" for `fr`, and SHALL
use the plugin ID `archive` (renamed from the legacy `familyarchive` ID in `v0.2.0`).

#### Scenario: A host lists library types

- **WHEN** a host reads the bundle's display name for the `en` locale
- **THEN** it receives "Archive"

#### Scenario: A French host lists library types

- **WHEN** a host reads the bundle's display name for the `fr` locale
- **THEN** it receives "Archives"

#### Scenario: Hosts resolve the renamed plugin

- **WHEN** a host looks the bundle up by the ID `archive`
- **THEN** it finds this bundle

### Requirement: Media labels

The bundle SHALL label its default media "Video" for `en` and "Vidéo" for `fr`, SHALL give the
`home-video` media class the same labels, SHALL give the `image` media class the label "Photo"
for `en` and `fr`, and SHALL classify image files as `image` while keeping `home-video` for
video and other media files.

#### Scenario: A host labels an item

- **WHEN** a host reads the bundle's media label for the `en` locale
- **THEN** it receives "Video"

#### Scenario: A host labels the home-video media class

- **WHEN** a host reads the label of the `home-video` class for the `fr` locale
- **THEN** it receives "Vidéo"

#### Scenario: A host labels the image media class

- **WHEN** a host reads the label of the `image` class for the `en` or `fr` locale
- **THEN** it receives "Photo"

#### Scenario: Stored video media keep their class

- **WHEN** the parser classifies a video or non-image file
- **THEN** the class ID is `home-video`

#### Scenario: Image files use the image class

- **WHEN** the parser classifies an image file
- **THEN** the class ID is `image`
