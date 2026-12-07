package youtube

import (
	"slices"
	"strings"
)

// Regions are the countries whose content YouTube Music shows (#650): its
// home, its charts, and Explore's new releases and moods. They are the
// content regions of YouTube, as the YouTube Data API's i18nRegions list
// gives them, kept here: MixMusic asks that API nothing. Each is a code of
// ISO 3166-1, as the requests' gl field takes it, in its order.
var Regions = []string{
	"AE", "AR", "AT", "AU", "AZ", "BA", "BD", "BE", "BG", "BH", "BO", "BR", "BY", "CA", "CH", "CL",
	"CO", "CR", "CY", "CZ", "DE", "DK", "DO", "DZ", "EC", "EE", "EG", "ES", "FI", "FR", "GB", "GE",
	"GH", "GR", "GT", "HK", "HN", "HR", "HU", "ID", "IE", "IL", "IN", "IQ", "IS", "IT", "JM", "JO",
	"JP", "KE", "KH", "KR", "KW", "KZ", "LA", "LB", "LI", "LK", "LT", "LU", "LV", "LY", "MA", "ME",
	"MK", "MT", "MX", "MY", "NG", "NI", "NL", "NO", "NP", "NZ", "OM", "PA", "PE", "PG", "PH", "PK",
	"PL", "PR", "PT", "PY", "QA", "RO", "RS", "RU", "SA", "SE", "SG", "SI", "SK", "SN", "SV", "TH",
	"TN", "TR", "TW", "TZ", "UA", "UG", "US", "UY", "VE", "VN", "YE", "ZA", "ZW",
}

// DefaultRegion is the region of a computer whose own isn't among
// Regions.
const DefaultRegion = "US"

// IsRegion reports whether code, in upper case, is one of Regions.
func IsRegion(code string) bool {
	_, ok := slices.BinarySearch(Regions, code)
	return ok
}

// RegionOf returns the region of locale, a BCP 47 tag of the computer's
// regional formats as "id-ID" or "zh-Hant-TW", when it names one of
// Regions, else DefaultRegion: a locale of a language alone, as "en",
// names none.
func RegionOf(locale string) string {
	locale, _, _ = strings.Cut(locale, "-u-")
	locale, _, _ = strings.Cut(locale, ".") // POSIX: en_US.UTF-8
	locale, _, _ = strings.Cut(locale, "@")
	parts := strings.FieldsFunc(locale, func(r rune) bool { return r == '-' || r == '_' })
	for _, p := range parts[min(1, len(parts)):] {
		if code := strings.ToUpper(p); len(p) == 2 && IsRegion(code) {
			return code
		}
	}
	return DefaultRegion
}
