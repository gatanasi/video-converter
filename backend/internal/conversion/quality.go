package conversion

import (
	"log"
	"strings"

	"github.com/gatanasi/video-converter/internal/models"
)

var qualitySettings = map[string]models.QualitySetting{
	"default": {
		Name:   "default",
		Preset: "slow",
		CRF:    22,
	},
	"high": {
		Name:   "high",
		Preset: "slower",
		CRF:    20,
	},
	"fast": {
		Name:   "fast",
		Preset: "medium",
		CRF:    23,
	},
}

// ResolveQualitySetting returns the encoder parameters of a quality option. An empty name means
// the default quality, and so does an unknown one, which is logged.
func ResolveQualitySetting(name string) models.QualitySetting {
	if setting, ok := qualitySettings[strings.ToLower(strings.TrimSpace(name))]; ok {
		return setting
	}
	if name != "" {
		log.Printf("WARN: Unknown quality %q requested, using '%s'", name, models.DefaultQualityName)
	}
	return qualitySettings[models.DefaultQualityName]
}
