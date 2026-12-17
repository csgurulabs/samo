package middleware

import (
	"fmt"

	"github.com/go-viper/mapstructure/v2"
)

// Decode fills out (a pointer to a struct with `koanf` tags) from a
// middleware's config block. Unknown keys are an error, so a typo in the
// YAML fails at start instead of being silently ignored. Numbers and
// booleans written as strings, and durations such as "30s", are accepted.
func Decode(cfg map[string]any, out any) error {
	dec, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		TagName:          "koanf",
		ErrorUnused:      true,
		WeaklyTypedInput: true,
		DecodeHook:       mapstructure.StringToTimeDurationHookFunc(),
		Result:           out,
	})
	if err != nil {
		return fmt.Errorf("decoder: %w", err)
	}
	if cfg == nil {
		return nil
	}
	if err := dec.Decode(cfg); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return nil
}
