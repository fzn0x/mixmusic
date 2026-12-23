package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/locales"
)

// TestDownloadWords says each hold, failure reason, phase and move error
// of the downloads in the language: en-XA brackets each message.
func TestDownloadWords(t *testing.T) {
	usePseudoLocale(t)
	said := map[string]string{}
	for _, st := range []downloads.Status{
		{HoldKind: downloads.HoldPaused}, {HoldKind: downloads.HoldOffline}, {HoldKind: downloads.HoldMetered},
		{HoldKind: downloads.HoldThrottled}, {HoldKind: downloads.HoldDisk},
		{HoldKind: downloads.HoldFolder, HoldArgs: []string{"/media/usb"}},
		{HoldKind: downloads.HoldFolder, HoldArgs: []string{"/media/usb", "permission denied"}},
		{HoldKind: downloads.HoldFailing, HoldArgs: []string{downloads.ReasonNetwork, "dial tcp: timeout"}},
		{HoldKind: downloads.HoldMoving, HoldArgs: []string{"/media/usb"}},
	} {
		said[st.HoldKind+strings.Join(st.HoldArgs, ",")] = downloadHold(st)
	}
	for _, r := range []string{downloads.ReasonNeedsYTDLP, downloads.ReasonNoAudio, downloads.ReasonNoMatch, downloads.ReasonBadAudio,
		downloads.ReasonNotYouTube, downloads.ReasonNoMatcher, downloads.ReasonNetwork, downloads.ReasonDiskFull, downloads.ReasonExplicit} {
		said[r] = downloadReason(r, "the English words")
	}
	said["phase"] = downloadPhase(downloads.PhaseFinding)
	for _, err := range []error{downloads.ErrNoDownloads, downloads.ErrMoving, downloads.ErrSameFolder, downloads.ErrIntoTheirs,
		downloads.ErrCacheFolder, &downloads.WriteError{Folder: "/media/usb", Err: errors.New("read-only file system")}} {
		said[err.Error()] = downloadMoveError(err)
	}
	for what, txt := range said {
		if !strings.HasPrefix(txt, "[") {
			t.Errorf("%s says %q, which no catalog translates", what, txt)
		}
	}
	// A failure of no reason known is its own words, which the message
	// around it leads.
	if got := downloadReason("", "YouTube answered HTTP 500"); got != "YouTube answered HTTP 500" {
		t.Errorf("another failure says %q", got)
	}
}

// TestPhoneDownloadsWaitForWiFi says, on a phone or a tablet, that the
// downloads wait for Wi-Fi, where a computer says a connection that isn't
// metered, and names the switch that lets them go on after mobile data's
// (#905).
func TestPhoneDownloadsWaitForWiFi(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	if got := downloadHold(downloads.Status{HoldKind: downloads.HoldMetered}); got != locales.DownloadsHoldMetered() {
		t.Errorf("a computer says %q", got)
	}
	onPhone = true
	if got := downloadHold(downloads.Status{HoldKind: downloads.HoldMetered}); got != locales.DownloadsHoldWiFi() {
		t.Errorf("a phone says %q", got)
	}
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 6000)
	show(s, tt, settingsPath("playback", ""))
	if !tt.HasText(locales.DownloadSettingsMobileData()) || !tt.HasText(locales.DownloadSettingsMobileDataDesc()) {
		t.Errorf("a phone's switch isn't of mobile data: %q", tt.Texts())
	}
	if tt.HasText(locales.DownloadSettingsMetered()) {
		t.Error("a phone's switch says metered")
	}
	if s.set.DownloadOnMetered {
		t.Error("a phone downloads on mobile data at first")
	}
}

// TestDownloadReasonNamesNoYTDLPOnPhones says a download YouTube refused,
// or found no audio of, with no yt-dlp to update on phones and tablets
// (#1243), and with it on computers: of a refusal, only while yt-dlp is
// outdated (#1520).
func TestDownloadReasonNamesNoYTDLPOnPhones(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, reason := range []string{downloads.ReasonRefused, downloads.ReasonRefusedOld, downloads.ReasonNoFormat} {
		onPhone = true
		if got := downloadReason(reason, "English why"); got == "English why" || reason != downloads.ReasonRefusedOld && strings.Contains(got, "yt-dlp") {
			t.Errorf("a phone says %q for %q", got, reason)
		}
		onPhone = false
		if got := downloadReason(reason, "English why"); got == "English why" || strings.Contains(got, "yt-dlp") != (reason != downloads.ReasonRefused) {
			t.Errorf("a computer says %q for %q", got, reason)
		}
	}
}
