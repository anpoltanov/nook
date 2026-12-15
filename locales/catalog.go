// Package locales holds the English and Russian UI catalogs.
// Card text is not translated. These strings are the chrome only.
package locales

import (
	"embed"
	"fmt"
)

//go:embed en.json ru.json
var Files embed.FS

// JSON returns the catalog for en or ru.
func JSON(locale string) ([]byte, error) {
	switch locale {
	case "en", "ru":
		return Files.ReadFile(locale + ".json")
	default:
		return nil, fmt.Errorf("unsupported locale %q", locale)
	}
}
