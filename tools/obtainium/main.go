// Command obtainium prints the links of MixMusic's Obtainium badge (#1466),
// which add MixMusic to Obtainium, an app that installs Android apps from
// their releases and updates them, with its settings filled in.
//
// The badge's link is Obtainium's page that opens the app, and offers
// Obtainium to whoever doesn't have it; the other opens the app alone. Both
// hold the app as JSON, as Obtainium's BADGING.md describes:
// https://github.com/ImranR98/apps.obtainium.imranr.dev/blob/main/BADGING.md
//
// Its test checks that the READMEs, the docs and the website have these
// links: after a change here, put what this prints there.
//
//	go run ./tools/obtainium
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
)

// app is an app as Obtainium's links hold it.
type app struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Author string `json:"author"`
	Name   string `json:"name"`
	// Settings is JSON of its own, in a string.
	Settings string `json:"additionalSettings"`
}

// settings are the settings of an app from GitHub that MixMusic sets, by
// Obtainium's names (its lib/app_sources/github.dart and app_source.dart).
// Obtainium fills in the others with its defaults.
type settings struct {
	// IncludePrereleases offers pre-releases too: the betas and the nightly.
	IncludePrereleases bool `json:"includePrereleases"`
	// APKFilter is a regular expression of the APKs offered, by their names.
	APKFilter string `json:"apkFilterRegEx"`
	// FilterByArch keeps those of the device's chip.
	FilterByArch bool `json:"autoApkFilterByArch"`
}

// phoneAPKs matches the names of the APKs of each chip for phones and
// tablets: neither the TV's, named android-tv, nor the one of every chip.
// The READMEs and docs/getting-started.md give it too, to type.
const phoneAPKs = `-android-(arm64-v8a|armeabi-v7a|x86_64)\.apk$`

// release follows MixMusic's releases.
var release = settings{APKFilter: phoneAPKs, FilterByArch: true}

// appLink opens Obtainium, which asks before it adds MixMusic with the
// settings, in place of the MixMusic it has, if any.
func appLink(s settings) (string, error) {
	set, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(app{
		ID:       "app.mixmusic",
		URL:      "https://github.com/fzn0x/mixmusic",
		Author:   "fzn0x",
		Name:     "MixMusic",
		Settings: string(set),
	})
	if err != nil {
		return "", err
	}
	// QueryEscape leaves nothing that ends a Markdown link or an HTML
	// attribute. It writes a space as +, which Obtainium would keep: there
	// is none.
	return "obtainium://app/" + url.QueryEscape(string(data)), nil
}

// badgeLink is the badge's: Obtainium's page that opens the app.
func badgeLink(s settings) (string, error) {
	link, err := appLink(s)
	return "https://apps.obtainium.imranr.dev/redirect?r=" + link, err
}

func main() {
	badge, err := badgeLink(release)
	if err != nil {
		log.Fatal(err)
	}
	link, err := appLink(release)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("The badge:\n%s\n\nWithout Obtainium's page:\n%s\n", badge, link)
}
