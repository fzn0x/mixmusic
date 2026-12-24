package main

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// TestAndroidUpdates names Android's copy the APK in About, offers the
// download of a new version's, and tells how it installs over this copy
// (#906); an iPhone's copy, which AltStore or SideStore updates, looks for
// none.
func TestAndroidUpdates(t *testing.T) {
	if got, ok := buildName("android"); !ok || got != locales.UpdatesBuildApk() {
		t.Errorf("About calls Android's copy %q", got)
	}
	if got := downloadLabel("android"); got != locales.UpdatesDownloadApk() {
		t.Errorf("Android's download is %q", got)
	}
	const apk = "mixmusic-0.6.0-android-arm64-v8a.apk"
	if got := replacing("android", apk); !strings.Contains(got, apk) || got != locales.UpdatesReplaceApk(apk) {
		t.Errorf("a new version on Android says %q", got)
	}
	// No APK for the device's architecture: nothing to tell of one.
	if got := replacing("android", ""); got != "" {
		t.Errorf("a new version on Android without an APK says %q", got)
	}
	if got := newVersionDoes(app.UpdateStatus{Kind: "android", AutomaticChecks: true}); got != locales.UpdatesOffers() {
		t.Errorf("the checks on Android say a new version %q", got)
	}
	if !noReleases("ios") || !noReleases("development") || noReleases("android") {
		t.Errorf("no releases: ios %v, development %v, android %v", noReleases("ios"), noReleases("development"), noReleases("android"))
	}
}
