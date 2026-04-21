package config

import "strings"

func envTransform(key string) string {
	trimmed := strings.TrimPrefix(key, "SAMO_")
	trimmed = strings.ToLower(trimmed)

	return strings.ReplaceAll(trimmed, "__", ".")
}
