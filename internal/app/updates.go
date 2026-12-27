package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	"github.com/fzn0x/mixmusic/locales"
)

// releasesAPI answers with the newest release of MixMusic. Tests set it.
var releasesAPI = "https://api.github.com/repos/fzn0x/mixmusic/releases/latest"

// ErrByHand is why InstallUpdate failed where the newest version has no
// update file for this copy (Release.ByHand): System.UpdateOffer has it.
var ErrByHand = errors.New("the newest version has no update file for this copy")

// releaseDownloads is where the newest release's files are, by name.
const releaseDownloads = "https://github.com/fzn0x/mixmusic/releases/latest/download/"

// The Linux and macOS files of a release are named for what MixMusic needs
// there since 0.5.15, on MyGo 1.0: GTK 4.14 with WebKitGTK 6.0, and macOS 13.
// MixMusic 0.5.14 and before look for them by their old names, find none,
// and so neither install a version that the systems they may run on, as
// Ubuntu 22.04 or macOS 12, can't start, nor offer its download: their
// notice links the release's page, whose notes say what it needs. Windows'
// files keep their names, and so do the Flatpaks, whose runtime brings GTK.
const (
	linuxFiles = "linux-gtk4"
	macFiles   = "macos13"
)

// updateTarget is what the update files of a copy on goos for arch are
// named for: update-<target>.json and mixmusic-<version>-<target>.tar.gz.
func updateTarget(goos, arch string) string {
	switch goos {
	case "linux":
		return linuxFiles + "-" + arch
	case "darwin":
		return "darwin-" + macFiles + "-" + arch
	}
	return goos + "-" + arch
}

// updateFeed is where a copy on goos reads the newest version's update
// manifest: MyGo's own feed, of update-<os>-<arch>.json, nil, but for the
// files named anew (updateTarget).
func updateFeed(goos string) mygo.UpdateSource {
	if goos != "linux" && goos != "darwin" {
		return nil
	}
	return taggedManifest(releaseDownloads + "update-" + updateTarget(goos, runtime.GOARCH) + ".json")
}

const (
	// firstUpdateCheck is how long after start MixMusic looks for a new
	// version.
	firstUpdateCheck = 10 * time.Second
	// updateEvery is how often it looks again while it runs.
	updateEvery = 6 * time.Hour
	// updateRetry is how soon it looks again after a check failed.
	updateRetry = time.Hour
	// putOff is how long "later" puts off the version offered while
	// MixMusic runs; the next start offers it again.
	putOff = 24 * time.Hour
)

// updatePrefs are the user's choices of updates. They are kept in
// updater.json, where MyGo's update window kept them until MixMusic 0.4.0,
// so that the choices made there carry over.
type updatePrefs struct {
	// AutomaticChecks is nil until the user chose, which checks.
	AutomaticChecks    *bool `json:"automaticChecks,omitempty"`
	AutomaticDownloads bool  `json:"automaticDownloads,omitempty"`
	// SkippedVersion is the version the user chose not to be offered.
	SkippedVersion string    `json:"skippedVersion,omitempty"`
	LastCheck      time.Time `json:"lastCheck,omitzero"`
}

// checks reports whether MixMusic looks for new versions.
func (p updatePrefs) checks() bool { return p.AutomaticChecks == nil || *p.AutomaticChecks }

// UpdateStatus is whether MixMusic updates itself, and how.
type UpdateStatus struct {
	// Enabled is false for builds that cannot replace themselves: those
	// of development, and installs of a package manager.
	Enabled bool `json:"enabled"`
	// Kind is how this copy was installed, which decides the download of
	// a release that replaces it: "installer", "portable", "app",
	// "archive", "nix" (a build in the Nix store, which the user's Nix
	// configuration updates), "deb", "rpm", "pacman" (the AUR's
	// mixmusic-bin, which pacman updates, and no download replaces),
	// "appimage", "flatpak",
	// "flathub" (Flathub's, which the software center updates), "android"
	// (the release's APK, which the user installs over it), "ios" (which
	// AltStore, SideStore or whoever built it updates) or "development".
	Kind string `json:"kind"`
	// AutomaticChecks looks for a new version at start and every few
	// hours.
	AutomaticChecks bool `json:"automaticChecks"`
	// AutomaticDownloads installs new versions without asking; they run
	// at the next launch.
	AutomaticDownloads bool `json:"automaticDownloads"`
	// LastCheck is when MixMusic last checked, as RFC 3339, or "".
	LastCheck string `json:"lastCheck"`
	// Installed is the version InstallUpdate put in place of this one,
	// which runs once MixMusic restarts, or "".
	Installed string `json:"installed"`
}

func (a *App) updateStatus() UpdateStatus {
	p := a.updates.Get()
	s := UpdateStatus{
		Enabled:            mygo.Updater.Enabled(),
		Kind:               installKind(),
		AutomaticChecks:    p.checks(),
		AutomaticDownloads: p.AutomaticDownloads,
	}
	if !p.LastCheck.IsZero() {
		s.LastCheck = p.LastCheck.Format(time.RFC3339)
	}
	a.mu.Lock()
	s.Installed = a.installed
	a.mu.Unlock()
	return s
}

// watchUpdates looks for a new version a few seconds after start, then
// every few hours, when the computer wakes up after a check is due, and
// when the user turns checks on. Development builds never look.
func (a *App) watchUpdates() {
	// MyGo's updater downloads through the proxy of every other request
	// too, rather than reading the system's settings itself.
	updater.SetHTTPClient(updateClient)
	if feed := updateFeed(runtime.GOOS); feed != nil {
		mygo.Updater.SetSource(feed)
	}
	if kind := installKind(); kind == "development" || kind == "ios" {
		return
	}
	mygo.Power.OnResume(func() {
		if time.Since(a.updates.Get().LastCheck) >= updateEvery {
			a.checkUpdatesNow()
		}
	})
	go func() {
		timer := time.NewTimer(firstUpdateCheck)
		for {
			select {
			case <-timer.C:
			case <-a.checkUpdates:
				timer.Stop()
			}
			timer.Reset(a.lookForUpdate())
		}
	}()
}

// checkUpdatesNow has MixMusic look for a new version at once.
func (a *App) checkUpdatesNow() {
	select {
	case a.checkUpdates <- struct{}{}:
	default: // a check is coming already
	}
}

// updateAction is what MixMusic does of the newest release.
type updateAction int

const (
	updateNothing updateAction = iota
	updateInstall
	updateOffer
)

// decideUpdate tells what to do of release r, under the user's choices p,
// when installed is the version installed to run at the next start and
// canInstall tells whether this copy can replace itself: install it when
// the user chose so and the release has the files for it, else offer it,
// unless they skipped it.
func decideUpdate(r Release, p updatePrefs, installed string, canInstall bool) updateAction {
	switch {
	case !r.Newer || r.Version == installed:
		return updateNothing
	case p.AutomaticDownloads && canInstall && !r.ByHand:
		return updateInstall
	case r.Version == p.SkippedVersion:
		return updateNothing
	}
	return updateOffer
}

// lookForUpdate looks for a new version once, installs it or offers it,
// and returns when to look again.
func (a *App) lookForUpdate() time.Duration {
	p := a.updates.Get()
	if !p.checks() {
		return updateEvery
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	r, err := latestRelease(ctx, http.DefaultClient, releasesAPI, a.releaseKind(), runtime.GOARCH, a.version())
	cancel()
	if err != nil {
		log.Printf("mixmusic: looking for a new version: %v", err)
		return updateRetry
	}
	if err := a.updates.Update(func(p *updatePrefs) error { p.LastCheck = time.Now(); return nil }); err != nil {
		log.Printf("mixmusic: keeping the update preferences: %v", err)
	}
	notify()
	a.mu.Lock()
	installed := a.installed
	a.mu.Unlock()
	switch decideUpdate(r, p, installed, mygo.Updater.Enabled()) {
	case updateInstall:
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if _, err := a.installUpdate(ctx, nil); err != nil {
			// As when GitHub lists the release before its update files.
			log.Printf("mixmusic: installing MixMusic %s: %v", r.Version, err)
			return updateRetry
		}
	case updateOffer:
		a.offerUpdate(r)
	}
	return updateEvery
}

// offerUpdate has the main window offer release r, unless the user put it
// off.
func (a *App) offerUpdate(r Release) {
	a.mu.Lock()
	if a.putOff == r.Version && time.Now().Before(a.putOffUntil) {
		a.mu.Unlock()
		return
	}
	a.offer = &r
	a.mu.Unlock()
	notify()
}

// Updates returns whether MixMusic updates itself, and how.
func (s *System) Updates() UpdateStatus { return s.a.updateStatus() }

// SetUpdates turns the checks for new versions and the installs without
// asking on or off. Turned on, MixMusic looks for a new version at once.
func (s *System) SetUpdates(automaticChecks, automaticDownloads bool) (UpdateStatus, error) {
	before := s.a.updates.Get()
	err := s.a.updates.Update(func(p *updatePrefs) error {
		p.AutomaticChecks = &automaticChecks
		p.AutomaticDownloads = automaticDownloads && automaticChecks
		return nil
	})
	if err != nil {
		return UpdateStatus{}, err
	}
	if automaticChecks && (!before.checks() || automaticDownloads && !before.AutomaticDownloads) {
		s.a.checkUpdatesNow()
	}
	status := s.a.updateStatus()
	notify()
	return status, nil
}

// UpdateOffer returns the new version the main window offers, until the
// user answers, or nil.
func (s *System) UpdateOffer() *Release {
	s.a.mu.Lock()
	defer s.a.mu.Unlock()
	if s.a.offer == nil {
		return nil
	}
	r := *s.a.offer
	return &r
}

// DismissUpdate answers the offer of a new version with later, which
// offers it again at the next start or in a day, or with skip, which
// never offers that version again.
func (s *System) DismissUpdate(skip bool) error {
	a := s.a
	a.mu.Lock()
	offer := a.offer
	a.offer = nil
	if offer != nil {
		a.putOff, a.putOffUntil = offer.Version, time.Now().Add(putOff)
	}
	a.mu.Unlock()
	if offer == nil || !skip {
		return nil
	}
	return a.updates.Update(func(p *updatePrefs) error { p.SkippedVersion = offer.Version; return nil })
}

// Release is the newest release of MixMusic, as this copy gets it.
type Release struct {
	// Version is the newest version, without its "v".
	Version string `json:"version"`
	// Newer is whether it is newer than this copy.
	Newer bool `json:"newer"`
	// Date is when it was published, as RFC 3339.
	Date string `json:"date"`
	// Notes tells what the release brings: the first paragraph of its
	// notes, in plain text, or "".
	Notes string `json:"notes"`
	// Page is the release's page: its notes and all of its downloads.
	Page string `json:"page"`
	// Download is the address of the release's file made for this copy,
	// such as its .deb, which copies that do not update themselves are
	// replaced with; "" when the release has none.
	Download string `json:"download"`
	// File is the name of that file.
	File string `json:"file"`
	// ByHand is set where the release has update files, but none for copies
	// on this system: their names change as MixMusic comes to need a newer
	// one (updateTarget). A copy that replaces itself can't install such a
	// version, and offers its download, or its page (#1810).
	ByHand bool `json:"byHand"`
	// manifest is the address of the release's update manifest for this
	// platform, update-<target>.json (updateTarget), under the release's
	// own tag; "" when the release has none.
	manifest string
}

// LatestRelease asks GitHub for the newest release of MixMusic.
func (s *System) LatestRelease(ctx context.Context) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return latestRelease(ctx, http.DefaultClient, releasesAPI, s.a.releaseKind(), runtime.GOARCH, s.a.version())
}

// installUpdate installs the newest version, telling progress, when not
// nil, how far its download went.
func (a *App) installUpdate(ctx context.Context, progress func(done, total int64)) (string, error) {
	if !a.updating.TryLock() {
		return "", wordedLater("the update is downloading already", locales.UpdatesDownloadingAlready, nil)
	}
	defer a.updating.Unlock()
	up, err := mygo.Updater.Check(ctx)
	if err != nil && !errors.Is(err, mygo.ErrUpdatesDisabled) {
		up, err = a.checkTagged(ctx, err)
	}
	switch {
	case errors.Is(err, mygo.ErrUpdatesDisabled):
		return "", wordedLater("this copy of MixMusic cannot replace its own files: download the new version instead", locales.UpdatesCantReplace, nil)
	case err != nil:
		return "", err
	case up == nil:
		// GitHub lists a release before its update files are uploaded.
		return "", wordedLater("no update is ready to install yet; try again in a few minutes", locales.UpdatesNotReady, nil)
	}
	if err := up.Install(ctx, progress); err != nil {
		return "", err
	}
	a.mu.Lock()
	a.installed = up.Version
	if a.offer != nil && !newerVersion(a.offer.Version, up.Version) {
		a.offer = nil
	}
	a.mu.Unlock()
	notify()
	return up.Version, nil
}

// checkTagged checks for a new version again after the check failed with
// failed, reading the manifest at the newest release's own address, such
// as .../releases/download/v0.5.10/update-windows-amd64.json. MyGo's feed
// is .../releases/latest/download/, a redirect that GitHub can fail alone:
// on 2026-11-08 it answered 504 Gateway Timeout for hours while the
// release's address and the API worked (#412). It returns failed when the
// API doesn't tell the release's manifest, and ErrByHand, once it offers
// the release, where that has none for this copy.
func (a *App) checkTagged(ctx context.Context, failed error) (*mygo.Update, error) {
	log.Printf("mixmusic: checking for updates again, at the release's address: %v", failed)
	apiCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	r, err := latestRelease(apiCtx, http.DefaultClient, releasesAPI, a.releaseKind(), runtime.GOARCH, a.version())
	cancel()
	if err == nil && r.ByHand {
		a.offerUpdate(r)
		return nil, wordedLater(ErrByHand.Error()+": download it from its page", locales.UpdatesByHand, errors.Join(ErrByHand, failed))
	}
	if err != nil || r.manifest == "" {
		return nil, failed
	}
	mygo.Updater.SetSource(taggedManifest(r.manifest))
	// The update Check returns keeps downloading from this source.
	defer mygo.Updater.SetSource(updateFeed(runtime.GOOS))
	return mygo.Updater.Check(ctx)
}

// taggedManifest is an update source that reads the manifest at its
// address, and the files the manifest names at theirs.
type taggedManifest string

func (m taggedManifest) Manifest(ctx context.Context, _ bool) (io.ReadCloser, error) {
	return getUpdateFile(ctx, string(m))
}

func (m taggedManifest) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	return getUpdateFile(ctx, url)
}

// updateClient downloads updates through the proxy of every other
// request, which internal/sysproxy picks for http.DefaultTransport, as the
// check for a new version does with http.DefaultClient.
var updateClient = &http.Client{}

// getUpdateFile downloads a file of an update, over HTTPS only.
func getUpdateFile(ctx context.Context, url string) (io.ReadCloser, error) {
	if !strings.HasPrefix(url, "https://") {
		return nil, fmt.Errorf("refusing to download %s: updates need HTTPS", url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// MyGo's: GitHub's store of release files answers 400 to a User-Agent
	// with bytes outside ASCII.
	req.Header.Set("User-Agent", "mygo-updater")
	res, err := updateClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, wordedLater(fmt.Sprintf("GET %s: %s", url, res.Status), func() string { return locales.UpdatesFileFailed(res.Status) }, nil)
	}
	return res.Body, nil
}

// Restart quits MixMusic and starts it again, as the update it installed.
func (s *System) Restart() { mygo.App.Relaunch() }

// githubRelease is what GitHub tells of a release.
type githubRelease struct {
	TagName     string `json:"tag_name"`
	Prerelease  bool   `json:"prerelease"`
	Draft       bool   `json:"draft"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Body        string `json:"body"`
	Assets      []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// latestRelease reads the newest release from api, GitHub's, for a copy
// of the version running, installed as kind on arch.
func latestRelease(ctx context.Context, client *http.Client, api, kind, arch, running string) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "MixMusic/"+running)
	res, err := client.Do(req)
	if err != nil {
		return Release{}, wordedLater(fmt.Sprintf("asking GitHub for the newest version: %v", err), func() string { return locales.UpdatesGitHubUnreachable(ErrorText(err)) }, err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusTooManyRequests:
		return Release{}, wordedLater("GitHub limits how often it answers; try again in an hour", locales.UpdatesGitHubLimit, nil)
	case res.StatusCode != http.StatusOK:
		return Release{}, wordedLater(fmt.Sprintf("asking GitHub for the newest version: it answered %s", res.Status), func() string { return locales.UpdatesGitHubAnswered(res.Status) }, nil)
	}
	var gh githubRelease
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&gh); err != nil {
		return Release{}, wordedLater(fmt.Sprintf("reading the newest version: %v", err), locales.UpdatesUnreadable, err)
	}
	// GitHub's releases/latest never answers a pre-release or a draft, as
	// the betas (beta.yml) are; this keeps one out should the address ever
	// list them.
	if gh.Prerelease || gh.Draft {
		return Release{}, wordedLater("reading the newest version: it is a pre-release", locales.UpdatesUnreadable, nil)
	}
	version := strings.TrimPrefix(gh.TagName, "v")
	if version == "" {
		return Release{}, wordedLater("reading the newest version: the release has no version", locales.UpdatesUnreadable, nil)
	}
	r := Release{Version: version, Newer: newerVersion(version, running), Date: gh.PublishedAt, Notes: summary(gh.Body), Page: gh.HTMLURL}
	for _, file := range []string{releaseFile(kind, version, arch), anyChipFile(kind, version)} {
		for _, a := range gh.Assets {
			if file != "" && a.Name == file && r.File == "" {
				r.Download, r.File = a.URL, file
			}
		}
	}
	others := false
	for _, a := range gh.Assets {
		if a.Name == "update-"+updateTarget(runtime.GOOS, arch)+".json" {
			r.manifest = a.URL
		} else if strings.HasPrefix(a.Name, "update-") && strings.HasSuffix(a.Name, ".json") {
			others = true
		}
	}
	// A release with no update file at all may still get them.
	r.ByHand = others && r.manifest == ""
	return r, nil
}

// markdownLink matches a link of Markdown, its text first.
var markdownLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

// markdownImage is a picture in Markdown, ![alt](address).
var markdownImage = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)

// summary returns what release notes tell before their first heading, the
// first paragraph, in plain text: the summary at the top of a release's
// page (.github/releases). A paragraph that is only a picture, as a
// banner, says nothing here and is passed over (#1422).
func summary(notes string) string {
	notes = strings.TrimSpace(strings.ReplaceAll(notes, "\r\n", "\n"))
	for _, para := range strings.Split(notes, "\n\n") {
		if strings.HasPrefix(strings.TrimSpace(para), "#") {
			return ""
		}
		// A picture goes, and then a link it was in, as a banner that
		// links to the website, leaves nothing.
		para = markdownImage.ReplaceAllString(para, "")
		para = markdownLink.ReplaceAllString(para, "$1")
		para = strings.NewReplacer("**", "", "`", "").Replace(para)
		if para = strings.Join(strings.Fields(para), " "); para != "" {
			return para
		}
	}
	return ""
}

// releaseFile names the file of a release that replaces a copy installed
// as kind on arch, as the release workflow names it; "" when none does.
func releaseFile(kind, version, arch string) string {
	switch kind {
	case "installer":
		return fmt.Sprintf("mixmusic-%s-windows-%s-setup.exe", version, arch)
	case "portable":
		return fmt.Sprintf("mixmusic-%s-windows-%s-portable.zip", version, arch)
	case "app":
		return fmt.Sprintf("mixmusic-%s-%s-universal.dmg", version, macFiles)
	case "archive":
		return fmt.Sprintf("mixmusic-%s-%s-%s.tar.gz", version, linuxFiles, arch)
	case "deb":
		return fmt.Sprintf("mixmusic-%s-%s-%s.deb", version, linuxFiles, arch)
	case "rpm":
		return fmt.Sprintf("mixmusic-%s-%s-%s.rpm", version, linuxFiles, arch)
	case "appimage":
		return fmt.Sprintf("mixmusic-%s-%s-%s.AppImage", version, linuxFiles, arch)
	case "flatpak":
		return fmt.Sprintf("mixmusic-%s-linux-%s.flatpak", version, arch)
	case "android", "android-tv":
		// The APK of the ABI this copy runs as, as Android names it (#1012),
		// the TV's for the TV build (#1013).
		if abi := androidABIs[arch]; abi != "" {
			return fmt.Sprintf("mixmusic-%s-%s-%s.apk", version, kind, abi)
		}
	}
	return ""
}

// releaseKind is the kind of copy whose files of a release replace this
// one: the kind it was installed as, but on Android the TV build's for the
// TV build (#1013), which updates from the TV APKs.
func (a *App) releaseKind() string {
	kind := installKind()
	if kind == "android" && a.opts.TVApp {
		return "android-tv"
	}
	return kind
}

// androidABIs are Android's names of the GOARCHes its APKs are built for.
var androidABIs = map[string]string{"arm64": "arm64-v8a", "arm": "armeabi-v7a", "amd64": "x86_64"}

// anyChipFile names the file of a release that replaces a copy installed
// as kind on any architecture, when the release has none of its own: on
// Android, the APK of every ABI (#1012), the TV's for the TV build (#1013).
// "" for the other kinds.
func anyChipFile(kind, version string) string {
	if kind == "android" || kind == "android-tv" {
		return fmt.Sprintf("mixmusic-%s-%s.apk", version, kind)
	}
	return ""
}

// installKind tells how this copy of MixMusic was installed.
func installKind() string {
	if mygo.IsDev() {
		return "development"
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return kindOf(runtime.GOOS, filepath.Dir(exe), os.Getenv("APPIMAGE") != "", func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	})
}

// kindOf tells how a copy whose executable is in dir was installed on
// goos: the Windows installer leaves its uninstaller beside it, a Flatpak
// has /.flatpak-info at the root of its sandbox, Flathub's build
// flathubMarker too, and the .deb, the .rpm and the AUR's mixmusic-bin
// put it in /opt/mixmusic, which dpkg keeps a list of for the .deb, and
// which pacman's database tells the AUR's by. A Nix build runs from its
// own folder of the store, which nothing writes to and no release's file
// replaces: its updates come with the user's Nix configuration.
func kindOf(goos, dir string, appImage bool, exists func(string) bool) string {
	switch goos {
	case "windows":
		if exists(filepath.Join(dir, "Uninstall.exe")) {
			return "installer"
		}
		return "portable"
	case "darwin":
		return "app"
	case "android":
		// MyGo's updater does nothing on phones: the release's APK
		// installs over this copy, as the user downloads it (#906).
		return "android"
	case "ios":
		// AltStore and SideStore offer the new version of the IPA they
		// installed, from the release's source (#1463), and a copy built
		// from the source is its builder's to build again: MixMusic
		// tells nothing of it there.
		return "ios"
	}
	switch {
	case inNixStore(dir):
		return "nix"
	case exists(flathubMarker):
		return "flathub"
	case exists("/.flatpak-info"):
		return "flatpak"
	case appImage:
		return "appimage"
	case dir == "/opt/mixmusic" && exists("/var/lib/dpkg/info/mixmusic.list"):
		return "deb"
	case dir == "/opt/mixmusic" && exists("/var/lib/pacman/local"):
		return "pacman"
	case dir == "/opt/mixmusic":
		return "rpm"
	}
	return "archive"
}

// nixStore is where Nix keeps what it builds, each in a folder of its own.
const nixStore = "/nix/store/"

// inNixStore tells whether dir is in the Nix store. The executable's path,
// with its links followed, is what tells: every way to run a Nix build
// (nix run, nix profile, NixOS, home-manager) starts it from there, and
// nothing else is installed there.
func inNixStore(dir string) bool { return strings.HasPrefix(filepath.ToSlash(dir)+"/", nixStore) }

// newerVersion reports whether version a comes after b: their numbers one
// by one, then a release after its pre-releases.
func newerVersion(a, b string) bool {
	an, apre, _ := strings.Cut(strings.TrimPrefix(a, "v"), "-")
	bn, bpre, _ := strings.Cut(strings.TrimPrefix(b, "v"), "-")
	as, bs := strings.Split(an, "."), strings.Split(bn, ".")
	for i := range max(len(as), len(bs)) {
		if x, y := versionPart(as, i), versionPart(bs, i); x != y {
			return x > y
		}
	}
	if apre == "" || bpre == "" {
		return apre == "" && bpre != ""
	}
	return apre > bpre
}

// versionPart returns the number at i of a version's parts, 0 past its
// end.
func versionPart(parts []string, i int) int {
	if i >= len(parts) {
		return 0
	}
	n, _ := strconv.Atoi(parts[i])
	return n
}
