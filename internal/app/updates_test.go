package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/locales"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.3.0", "0.2.0", true},
		{"0.2.0", "0.2.0", false},
		{"0.2.0", "0.3.0", false},
		{"0.10.0", "0.9.1", true},
		{"v1.0.0", "0.99.99", true},
		{"0.2.1", "0.2", true},
		{"0.2", "0.2.0", false},
		{"0.3.0", "0.3.0-beta.1", true},
		{"0.3.0-beta.1", "0.3.0", false},
		{"0.3.0-beta.2", "0.3.0-beta.1", true},
		{"0.3.0-beta.1", "0.2.0", true},
	} {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestKindOf(t *testing.T) {
	const installer = `C:\Users\me\AppData\Local\Programs\MixMusic`
	for _, c := range []struct {
		name     string
		goos     string
		dir      string
		appImage bool
		files    []string
		want     string
	}{
		{"installer", "windows", installer, false, []string{filepath.Join(installer, "Uninstall.exe")}, "installer"},
		{"portable zip", "windows", `D:\Apps\MixMusic`, false, nil, "portable"},
		{"app bundle", "darwin", "/Applications/MixMusic.app/Contents/MacOS", false, nil, "app"},
		{"deb", "linux", "/opt/mixmusic", false, []string{"/var/lib/dpkg/info/mixmusic.list"}, "deb"},
		{"rpm", "linux", "/opt/mixmusic", false, nil, "rpm"},
		{"AUR", "linux", "/opt/mixmusic", false, []string{"/var/lib/pacman/local"}, "pacman"},
		{"AppImage", "linux", "/tmp/.mount_MixMusXYZ/usr/bin", true, nil, "appimage"},
		{"Flatpak", "linux", "/app/lib/mixmusic", false, []string{"/.flatpak-info"}, "flatpak"},
		{"install.sh", "linux", "/home/me/.local/share/mixmusic", false, nil, "archive"},
		{"Nix", "linux", "/nix/store/0abc-mixmusic-0.5.14/bin", false, nil, "nix"},
		{"a folder that only looks like Nix's", "linux", "/home/me/nix/store/mixmusic", false, nil, "archive"},
		{"Android's APK", "android", "/data/app/~~x==/app.mixmusic-y==/lib/arm64", false, nil, "android"},
		{"iPhone and iPad", "ios", "/private/var/containers/Bundle/Application/X/MixMusic.app", false, nil, "ios"},
	} {
		exists := func(p string) bool {
			for _, f := range c.files {
				if f == p {
					return true
				}
			}
			return false
		}
		if got := kindOf(c.goos, c.dir, c.appImage, exists); got != c.want {
			t.Errorf("%s: kindOf = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestReleaseFile(t *testing.T) {
	for kind, want := range map[string]string{
		"installer":   "mixmusic-0.3.0-windows-amd64-setup.exe",
		"portable":    "mixmusic-0.3.0-windows-amd64-portable.zip",
		"app":         "mixmusic-0.3.0-macos13-universal.dmg",
		"archive":     "mixmusic-0.3.0-linux-gtk4-amd64.tar.gz",
		"deb":         "mixmusic-0.3.0-linux-gtk4-amd64.deb",
		"rpm":         "mixmusic-0.3.0-linux-gtk4-amd64.rpm",
		"appimage":    "mixmusic-0.3.0-linux-gtk4-amd64.AppImage",
		"flatpak":     "mixmusic-0.3.0-linux-amd64.flatpak",
		"pacman":      "",
		"development": "",
		"ios":         "",
		"android":     "mixmusic-0.3.0-android-x86_64.apk",
	} {
		if got := releaseFile(kind, "0.3.0", "amd64"); got != want {
			t.Errorf("releaseFile(%q) = %q, want %q", kind, got, want)
		}
	}
	// Android's APKs are named by the ABI, as Android names it (#1012).
	for arch, want := range map[string]string{
		"arm64": "mixmusic-0.3.0-android-arm64-v8a.apk",
		"arm":   "mixmusic-0.3.0-android-armeabi-v7a.apk",
		"386":   "",
	} {
		if got := releaseFile("android", "0.3.0", arch); got != want {
			t.Errorf("releaseFile(android, %s) = %q, want %q", arch, got, want)
		}
	}
	if got, want := anyChipFile("android", "0.3.0"), "mixmusic-0.3.0-android.apk"; got != want {
		t.Errorf("anyChipFile(android) = %q, want %q", got, want)
	}
	if got := anyChipFile("deb", "0.3.0"); got != "" {
		t.Errorf("anyChipFile(deb) = %q", got)
	}
	// The TV build's, the TV's (#1013).
	if got, want := releaseFile("android-tv", "0.3.0", "arm"), "mixmusic-0.3.0-android-tv-armeabi-v7a.apk"; got != want {
		t.Errorf("releaseFile(android-tv, arm) = %q, want %q", got, want)
	}
	if got, want := anyChipFile("android-tv", "0.3.0"), "mixmusic-0.3.0-android-tv.apk"; got != want {
		t.Errorf("anyChipFile(android-tv) = %q, want %q", got, want)
	}
}

// TestTVReleaseKind updates the TV build from the TV's APKs, and every
// other copy as it was installed (#1013).
func TestTVReleaseKind(t *testing.T) {
	tv := &App{opts: Options{TVApp: true}}
	want := installKind()
	if want == "android" {
		want = "android-tv"
	}
	if got := tv.releaseKind(); got != want {
		t.Errorf("the TV build updates as %q, want %q", got, want)
	}
	if got := (&App{}).releaseKind(); got != installKind() {
		t.Errorf("a copy updates as %q, installed as %q", got, installKind())
	}
}

// The release notes link each APK an update offers, by its name (#1012),
// the TV's too (#1013).
func TestReleaseNotesLinkEachAPK(t *testing.T) {
	b, err := os.ReadFile("../../.github/release-notes.md")
	if err != nil {
		t.Fatal(err)
	}
	notes := strings.NewReplacer("{repo}", "fzn0x/mixmusic", "{tag}", "v1.2.3", "{version}", "1.2.3").Replace(string(b))
	var files []string
	for _, kind := range []string{"android", "android-tv"} {
		files = append(files, anyChipFile(kind, "1.2.3"))
		for arch := range androidABIs {
			files = append(files, releaseFile(kind, "1.2.3", arch))
		}
	}
	for _, file := range files {
		if !strings.Contains(notes, "(https://github.com/fzn0x/mixmusic/releases/download/v1.2.3/"+file+")") {
			t.Errorf(".github/release-notes.md links to no %s", file)
		}
	}
}

// TestAndroidReleaseFile offers Android the APK of its own ABI, and the
// one of every ABI when the release has none of its own (#1012).
func TestAndroidReleaseFile(t *testing.T) {
	assets := func(names ...string) string {
		var a []string
		for _, n := range names {
			a = append(a, `{"name": "`+n+`", "browser_download_url": "https://example.com/`+n+`"}`)
		}
		return `{"tag_name": "v0.3.0", "assets": [` + strings.Join(a, ",") + `]}`
	}
	for _, c := range []struct {
		name, body, arch, want string
	}{
		{"its own ABI's", assets("mixmusic-0.3.0-android.apk", "mixmusic-0.3.0-android-arm64-v8a.apk", "mixmusic-0.3.0-android-armeabi-v7a.apk"), "arm64", "mixmusic-0.3.0-android-arm64-v8a.apk"},
		{"32-bit Arm's", assets("mixmusic-0.3.0-android-armeabi-v7a.apk", "mixmusic-0.3.0-android.apk"), "arm", "mixmusic-0.3.0-android-armeabi-v7a.apk"},
		{"every ABI's, as none is its own", assets("mixmusic-0.3.0-android.apk", "mixmusic-0.3.0-android-arm64-v8a.apk"), "amd64", "mixmusic-0.3.0-android.apk"},
		{"none", assets("mixmusic-0.3.0-linux-amd64.deb"), "arm64", ""},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(c.body)) }))
		r, err := latestRelease(context.Background(), srv.Client(), srv.URL, "android", c.arch, "0.2.0")
		srv.Close()
		if err != nil {
			t.Fatal(err)
		}
		if r.File != c.want || (c.want != "" && r.Download != "https://example.com/"+c.want) {
			t.Errorf("%s: the update offers %q (%s)", c.name, r.File, r.Download)
		}
	}
}

func TestLatestRelease(t *testing.T) {
	body := strings.ReplaceAll(`{
		"tag_name": "v0.3.0",
		"html_url": "https://github.com/fzn0x/mixmusic/releases/tag/v0.3.0",
		"published_at": "2026-10-21T10:00:00Z",
		"body": "Playlists of your own, and an [About page](https://example.com) that shows the newest version.\r\n\r\n### Added\r\n\r\n- Make playlists.",
		"assets": [
			{"name": "mixmusic-0.3.0-linux-gtk4-amd64.deb", "browser_download_url": "https://example.com/amd64.deb"},
			{"name": "mixmusic-0.3.0-linux-gtk4-arm64.deb", "browser_download_url": "https://example.com/arm64.deb"},
			{"name": "mixmusic-0.3.0-linux-amd64.flatpak", "browser_download_url": "https://example.com/amd64.flatpak"},
			{"name": "update-ARM64.json", "browser_download_url": "https://example.com/v0.3.0/update-arm64.json"},
			{"name": "update-AMD64.json", "browser_download_url": "https://example.com/v0.3.0/update-amd64.json"},
			{"name": "SHA256SUMS", "browser_download_url": "https://example.com/SHA256SUMS"}
		]
	}`, "ARM64", updateTarget(runtime.GOOS, "arm64"))
	body = strings.ReplaceAll(body, "AMD64", updateTarget(runtime.GOOS, "amd64"))
	var agent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent = r.Header.Get("User-Agent")
		w.Write([]byte(body))
	}))
	defer srv.Close()

	r, err := latestRelease(context.Background(), srv.Client(), srv.URL, "deb", "arm64", "0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	want := Release{
		Version:  "0.3.0",
		Newer:    true,
		Date:     "2026-10-21T10:00:00Z",
		Notes:    "Playlists of your own, and an About page that shows the newest version.",
		Page:     "https://github.com/fzn0x/mixmusic/releases/tag/v0.3.0",
		Download: "https://example.com/arm64.deb",
		File:     "mixmusic-0.3.0-linux-gtk4-arm64.deb",
		manifest: "https://example.com/v0.3.0/update-arm64.json",
	}
	if r != want {
		t.Errorf("latestRelease = %+v, want %+v", r, want)
	}
	if agent != "MixMusic/0.2.0" {
		t.Errorf("User-Agent = %q", agent)
	}

	// The release has no file for this copy: only its page.
	r, err = latestRelease(context.Background(), srv.Client(), srv.URL, "rpm", "amd64", "0.3.0")
	if err != nil {
		t.Fatal(err)
	}
	if r.Newer || r.Download != "" || r.File != "" {
		t.Errorf("latestRelease of an rpm, up to date = %+v", r)
	}

	// A Flatpak is offered the next bundle of its architecture.
	r, err = latestRelease(context.Background(), srv.Client(), srv.URL, "flatpak", "amd64", "0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if r.Download != "https://example.com/amd64.flatpak" || r.File != "mixmusic-0.3.0-linux-amd64.flatpak" {
		t.Errorf("latestRelease of a Flatpak = %+v", r)
	}
	r, err = latestRelease(context.Background(), srv.Client(), srv.URL, "flatpak", "arm64", "0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Newer || r.Download != "" || r.File != "" {
		t.Errorf("latestRelease of an Arm64 Flatpak, which has no bundle = %+v", r)
	}
}

// TestReleaseByHand tells a release whose update files are named for a
// newer system than this copy looks for, as 0.5.15's were for 0.5.14's
// (#1810), from one that has this copy's, and from one whose update files
// aren't there yet.
func TestReleaseByHand(t *testing.T) {
	own := "update-" + updateTarget(runtime.GOOS, "arm64") + ".json"
	for _, c := range []struct {
		name  string
		files []string
		want  bool
	}{
		{"this copy's file", []string{"SHA256SUMS", own, "update-plan9-arm64.json"}, false},
		{"other files alone", []string{"SHA256SUMS", "update-plan9-arm64.json"}, true},
		{"no update file yet", []string{"SHA256SUMS", "mixmusic-9.9.9-windows-arm64-setup.exe"}, false},
	} {
		var assets []string
		for _, f := range c.files {
			assets = append(assets, `{"name": "`+f+`", "browser_download_url": "https://example.com/`+f+`"}`)
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte(`{"tag_name": "v9.9.9", "assets": [` + strings.Join(assets, ",") + `]}`))
		}))
		r, err := latestRelease(context.Background(), srv.Client(), srv.URL, "installer", "arm64", "0.5.14")
		srv.Close()
		if err != nil {
			t.Fatal(err)
		}
		if r.ByHand != c.want {
			t.Errorf("%s: ByHand = %v, want %v", c.name, r.ByHand, c.want)
		}
	}
}

// TestInstallFindsNoFile tells a copy whose install failed that the newest
// version, out since it was offered an older one, has no update file for
// it, and offers that version in its place, with its page (#1810). Where
// the release has none at all yet, the first failure stands.
func TestInstallFindsNoFile(t *testing.T) {
	files := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"tag_name": "v9.9.9", "html_url": "https://example.com/v9.9.9", "assets": [` + files + `]}`))
	}))
	defer srv.Close()
	defer func(was string) { releasesAPI = was }(releasesAPI)
	releasesAPI = srv.URL
	a := &App{opts: Options{Version: "0.5.14"}, offer: &Release{Version: "0.5.17"}}
	sys := &System{a}
	failed := errors.New("GET update.json: 404 Not Found")
	if _, err := a.checkTagged(context.Background(), failed); !errors.Is(err, failed) || errors.Is(err, ErrByHand) {
		t.Errorf("with no update file yet, the install fails with %v", err)
	}
	if o := sys.UpdateOffer(); o == nil || o.Version != "0.5.17" {
		t.Errorf("with no update file yet, the offer is %+v", o)
	}
	files = `{"name": "update-plan9-arm64.json", "browser_download_url": "https://example.com/u"}`
	_, err := a.checkTagged(context.Background(), failed)
	if !errors.Is(err, ErrByHand) || !errors.Is(err, failed) || ErrorWords(err) != locales.UpdatesByHand() {
		t.Errorf("without this copy's file, the install fails with %v, which says %q", err, ErrorWords(err))
	}
	if o := sys.UpdateOffer(); o == nil || o.Version != "9.9.9" || !o.ByHand || o.Page != "https://example.com/v9.9.9" {
		t.Errorf("without this copy's file, the offer is %+v", o)
	}
}

// TestLatestReleaseRefusesBetas: a pre-release, as the betas of beta.yml
// are, is never offered as the newest version (#1281).
func TestLatestReleaseRefusesBetas(t *testing.T) {
	for _, body := range []string{
		`{"tag_name": "beta-20261212-abcdef0", "prerelease": true, "assets": []}`,
		`{"tag_name": "v9.9.9", "prerelease": true, "assets": []}`,
		`{"tag_name": "v9.9.9", "draft": true, "assets": []}`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(body))
		}))
		r, err := latestRelease(context.Background(), srv.Client(), srv.URL, "android", "arm64", "0.5.14")
		srv.Close()
		if err == nil || r.Newer {
			t.Errorf("latestRelease(%s) = %+v, %v; want an error", body, r, err)
		}
	}
}

// TestTaggedManifest: when GitHub's latest/download address fails, the
// update is read from the release's own address (#412).
func TestTaggedManifest(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if agent := r.Header.Get("User-Agent"); agent != "mygo-updater" {
			t.Errorf("User-Agent = %q", agent)
		}
		switch r.URL.Path {
		case "/v0.3.0/update.json":
			w.Write([]byte(`{"version":"0.3.0"}`))
		case "/v0.3.0/app.tar.gz":
			w.Write([]byte("archive"))
		default:
			http.Error(w, "", http.StatusGatewayTimeout)
		}
	}))
	defer srv.Close()
	client := updateClient
	updateClient = srv.Client()
	defer func() { updateClient = client }()

	var src mygo.UpdateSource = taggedManifest(srv.URL + "/v0.3.0/update.json")
	read := func(rc io.ReadCloser, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	ctx := context.Background()
	if got := read(src.Manifest(ctx, false)); got != `{"version":"0.3.0"}` {
		t.Errorf("Manifest = %q", got)
	}
	if got := read(src.Open(ctx, srv.URL+"/v0.3.0/app.tar.gz")); got != "archive" {
		t.Errorf("Open = %q", got)
	}
	if _, err := src.Open(ctx, srv.URL+"/latest/download/app.tar.gz"); err == nil || !strings.Contains(err.Error(), "504 Gateway Timeout") {
		t.Errorf("Open of a file GitHub doesn't send: err = %v, want its status", err)
	}
	if _, err := src.Open(ctx, "http://example.com/app.tar.gz"); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Errorf("Open over HTTP: err = %v, want a refusal", err)
	}
}

func TestLatestReleaseRateLimited(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
	}))
	defer srv.Close()
	_, err := latestRelease(context.Background(), srv.Client(), srv.URL, "installer", "amd64", "0.2.0")
	if err == nil || !strings.Contains(err.Error(), "try again in an hour") {
		t.Errorf("err = %v, want one that says to try again later", err)
	}
}

func TestSummary(t *testing.T) {
	for _, c := range []struct{ notes, want string }{
		{"MixMusic tells you when a yt-dlp you installed\nis out of date, and offers `its own`.\n\n### Added\n\n- More.", "MixMusic tells you when a yt-dlp you installed is out of date, and offers its own."},
		{"**Discord** shows what plays, on [Windows](https://example.com) too.", "Discord shows what plays, on Windows too."},
		{"### Fixed\n\n- A crash.", ""},
		{"", ""},
	} {
		if got := summary(c.notes); got != c.want {
			t.Errorf("summary(%q) = %q, want %q", c.notes, got, c.want)
		}
	}
}

func TestDecideUpdate(t *testing.T) {
	on := true
	newer := Release{Version: "0.5.0", Newer: true}
	for _, c := range []struct {
		name       string
		r          Release
		p          updatePrefs
		installed  string
		canInstall bool
		want       updateAction
	}{
		{"up to date", Release{Version: "0.4.0"}, updatePrefs{}, "", true, updateNothing},
		{"asks", newer, updatePrefs{AutomaticChecks: &on}, "", true, updateOffer},
		{"installs without asking", newer, updatePrefs{AutomaticDownloads: true}, "", true, updateInstall},
		{"offers a copy that cannot install", newer, updatePrefs{AutomaticDownloads: true}, "", false, updateOffer},
		{"offers a version without its update file", Release{Version: "0.5.0", Newer: true, ByHand: true}, updatePrefs{AutomaticDownloads: true}, "", true, updateOffer},
		{"installed already", newer, updatePrefs{}, "0.5.0", true, updateNothing},
		{"newer than the one installed", newer, updatePrefs{}, "0.4.1", true, updateOffer},
		{"skipped", newer, updatePrefs{SkippedVersion: "0.5.0"}, "", true, updateNothing},
		{"a version after the one skipped", newer, updatePrefs{SkippedVersion: "0.4.1"}, "", true, updateOffer},
	} {
		if got := decideUpdate(c.r, c.p, c.installed, c.canInstall); got != c.want {
			t.Errorf("%s: decideUpdate = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestUpdatePrefsOfTheUpdateWindow(t *testing.T) {
	// updater.json as MyGo's update window wrote it.
	path := filepath.Join(t.TempDir(), "updater.json")
	data := `{"automaticChecks":false,"automaticDownloads":true,"skippedVersion":"0.3.1","lastCheck":"2026-10-20T04:04:16.7979378+07:00"}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := store.Open(path, updatePrefs{})
	if err != nil {
		t.Fatal(err)
	}
	p := f.Get()
	if p.checks() || !p.AutomaticDownloads || p.SkippedVersion != "0.3.1" || p.LastCheck.IsZero() {
		t.Errorf("prefs = %+v", p)
	}
	// Until the user chose, MixMusic checks.
	if !(updatePrefs{}).checks() {
		t.Error("new prefs do not check")
	}
}

// TestOldNamesLeftBehind: the update files of Linux and macOS are named
// anew since 0.5.15 (updateTarget), so that 0.5.14, which looks for the old
// names, offers no version that its system may not start; Windows' keep
// theirs, and so do the Flatpaks.
func TestOldNamesLeftBehind(t *testing.T) {
	for goos, want := range map[string]string{
		"linux":   "linux-gtk4-amd64",
		"darwin":  "darwin-macos13-amd64",
		"windows": "windows-amd64",
	} {
		if got := updateTarget(goos, "amd64"); got != want {
			t.Errorf("updateTarget(%s) = %q, want %q", goos, got, want)
		}
	}
	if updateFeed("windows") != nil {
		t.Error("Windows reads its updates from a feed of its own, not MyGo's")
	}
	if got, want := updateFeed("linux"), taggedManifest(releaseDownloads+"update-linux-gtk4-"+runtime.GOARCH+".json"); got != want {
		t.Errorf("Linux's feed = %v, want %v", got, want)
	}
	for _, kind := range []string{"archive", "deb", "rpm", "appimage", "app"} {
		old := map[string]string{
			"archive":  "mixmusic-1.0.0-linux-amd64.tar.gz",
			"deb":      "mixmusic-1.0.0-linux-amd64.deb",
			"rpm":      "mixmusic-1.0.0-linux-amd64.rpm",
			"appimage": "mixmusic-1.0.0-linux-amd64.AppImage",
			"app":      "mixmusic-1.0.0-macos-universal.dmg",
		}[kind]
		if got := releaseFile(kind, "1.0.0", "amd64"); got == old {
			t.Errorf("releaseFile(%s) keeps 0.5.14's name %s", kind, old)
		}
	}
	if got := releaseFile("flatpak", "1.0.0", "amd64"); got != "mixmusic-1.0.0-linux-amd64.flatpak" {
		t.Errorf("the Flatpak's name changed: %s", got)
	}
}
