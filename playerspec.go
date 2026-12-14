package archive

import sdk "github.com/beamfall/plugin-sdk"

// playerSpecs declares how the player presents archive Media (ADR-0246): the
// video host preset with the auto stage, so a recording with a picture plays
// on the video stage and an audio-only recording gets the audio stage. It
// selects every play.
func playerSpecs() []sdk.PlayerSpec {
	return []sdk.PlayerSpec{{
		SchemaVersion:        sdk.PlayerSpecSchemaVersion,
		ID:                   "recording",
		Extends:              "video",
		RequiredCapabilities: []string{},
		Stage:                "auto",
	}}
}
