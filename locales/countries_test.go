package locales

import (
	"strings"
	"testing"
)

// TestCountryNames names a country in each language of the catalog, in the
// language whose words show: English where CLDR has no name, and the code
// of a country the table doesn't hold.
func TestCountryNames(t *testing.T) {
	for _, lang := range Catalog.Languages() {
		if strings.HasPrefix(lang, "en-") {
			continue // the pseudo-languages
		}
		if _, ok := countries()[lang]; !ok {
			t.Errorf("countries.tsv has no names in %s: go run ./tools/countrynames", lang)
		}
	}
	for _, c := range []struct{ locale, code, want string }{
		{"en", "JP", "Japan"},
		{"de", "JP", "Japan"},
		{"ja", "DE", "ドイツ"},
		{"zh-Hant", "US", "美國"},
		{"id-ID-u-fw-mon", "DE", "Jerman"}, // as i18n.Locale gives it
		{"ha", "HK", "Hong Kong SAR China"},
		{"en", "XX", "XX"},
	} {
		if got := In(c.locale).CountryName(c.code); got != c.want {
			t.Errorf("CountryName(%s) in %s = %q, want %q", c.code, c.locale, got, c.want)
		}
	}
}
