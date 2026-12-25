// Command obtainium prints the links of MixMusic's Obtainium badges (#1466),
// which add MixMusic to Obtainium, an app that installs Android apps from
// their releases and updates them, with its settings filled in: one follows
// the releases, the other the nightly (#1462).
//
// A badge's link is Obtainium's page that opens the app, and offers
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

// nightlySettings are the settings of the nightly's badge, which has more
// to set.
type nightlySettings struct {
	settings
	// TitleFilter is a regular expression of the releases offered, by their
	// titles.
	TitleFilter string `json:"filterReleaseTitlesByRegEx"`
	// VersionSource says what gives a release's version, and TitleAsVersion
	// says it to an Obtainium from before it had VersionSource.
	VersionSource  string `json:"versionSource"`
	TitleAsVersion bool   `json:"releaseTitleAsVersion"`
	// VersionDetection compares a release's version with the one Android
	// has for the app.
	VersionDetection bool `json:"versionDetection"`
	// RefreshBeforeDownload looks the release up again before a download.
	RefreshBeforeDownload bool `json:"refreshBeforeDownload"`
	// FilteredReleases and StaleRelease are after how many releases left
	// out, and how many days without one, Obtainium warns of the app.
	FilteredReleases string `json:"updateHealthFilteredReleases"`
	StaleRelease     string `json:"updateHealthStaleRelease"`
}

// nightly follows the nightly, one pre-release whose tag and date stay while
// nightly.yml replaces its files and its title. So the title is its version:
// a new one is an update. Android can't tell one nightly from the next, as
// each has package.json's version, so Obtainium goes by what it installed.
//
// The filter of the files begins with the nightly's name: while they are
// replaced, the new ones stand beside the old, named new-mixmusic-nightly-*.
// Obtainium keeps a file's address by its ID, which goes with the file, so it
// looks the nightly up again before it downloads one it found earlier.
//
// The releases and the betas after the first nightly are left out, and its
// date stays, so Obtainium would warn of both for good. It still warns when
// the version hasn't changed for long.
var nightly = nightlySettings{
	settings:       settings{IncludePrereleases: true, APKFilter: "^mixmusic-nightly" + phoneAPKs, FilterByArch: true},
	TitleFilter:    "^Nightly",
	VersionSource:  "releaseTitle",
	TitleAsVersion: true,

	RefreshBeforeDownload: true,
	FilteredReleases:      "off",
	StaleRelease:          "off",
}

// appLink opens Obtainium, which asks before it adds MixMusic with the
// settings s, release or nightly, in place of the MixMusic it has, if any.
func appLink(s any) (string, error) {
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

// badgeLink is a badge's: Obtainium's page that opens the app.
func badgeLink(s any) (string, error) {
	link, err := appLink(s)
	return "https://apps.obtainium.imranr.dev/redirect?r=" + link, err
}

func main() {
	for _, b := range []struct {
		name     string
		settings any
	}{{"releases", release}, {"nightly", nightly}} {
		badge, err := badgeLink(b.settings)
		if err != nil {
			log.Fatal(err)
		}
		link, err := appLink(b.settings)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("The badge of the %s:\n%s\n\nWithout Obtainium's page:\n%s\n\n", b.name, badge, link)
	}
}
