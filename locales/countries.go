package locales

import (
	_ "embed"
	"strings"
	"sync"

	"github.com/egoist/mygo/i18n"
)

// countriesTSV holds the names of the countries of YouTube Music's
// content in each language MixMusic shows (#650), as CLDR has them:
// tools/countrynames writes it, a line of the countries' codes, then one
// per language, by its tag, of their names in the same order.
//
//go:embed countries.tsv
var countriesTSV string

// countries is countriesTSV read: the countries' names by language, then
// by code.
var countries = sync.OnceValue(func() map[string]map[string]string {
	lines := strings.Split(strings.TrimRight(countriesTSV, "\n"), "\n")
	codes := strings.Split(lines[0], "\t")[1:]
	out := make(map[string]map[string]string, len(lines)-1)
	for _, line := range lines[1:] {
		fields := strings.Split(line, "\t")
		names := make(map[string]string, len(codes))
		for i, code := range codes {
			if i+1 < len(fields) && fields[i+1] != "" {
				names[code] = fields[i+1]
			}
		}
		out[fields[0]] = names
	}
	return out
})

// CountryName is the name of the country of code, as "ID", in the language
// the app shows.
func CountryName(code string) string { return In(i18n.Locale()).CountryName(code) }

// CountryName is the name of the country of code in the language of msgs:
// of the catalog that says its messages, else in English, else its code.
func (msgs Messages) CountryName(code string) string {
	_, lang, _ := Catalog.Message(msgs.locale, "languageName")
	for _, tag := range []string{lang, "en"} {
		if name := countries()[tag][code]; name != "" {
			return name
		}
	}
	return code
}
