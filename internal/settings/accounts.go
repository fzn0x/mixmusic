package settings

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// ServerQualities are the qualities the tracks of the user's music server
// stream at, in kbit/s, as Settings › Accounts offers them: 0 is their
// files as the server keeps them.
var ServerQualities = []int{0, 320, 192, 128}

// pageIDRe matches the page ID of a YouTube brand channel, a number.
var pageIDRe = regexp.MustCompile(`^[0-9]{1,32}$`)

// countryRe matches the code of a country, in ISO 3166-1.
var countryRe = regexp.MustCompile(`^[A-Z]{2}$`)

// Accounts is how MixMusic uses the user's accounts: Settings › Accounts.
type Accounts struct {
	// SpotifyOn shows Spotify in MixMusic: on Home, in search, in the
	// library and in Settings › Accounts (#951). Off, MixMusic asks
	// Spotify nothing and opens neither its player nor its DRM; the
	// sign-in is kept for when it's on again, and the Spotify songs the
	// user saved play from YouTube Music.
	SpotifyOn bool `json:"spotifyOn"`
	// YouTubeMusicOn shows YouTube Music in MixMusic: on Home, in search,
	// in Explore, in the library and in Settings › Accounts (#951). Off,
	// MixMusic asks it as no account and keeps the sign-in for when it's
	// on again; songs still play from YouTube.
	YouTubeMusicOn bool `json:"youtubeMusicOn"`
	// ServicesOffered is set once MixMusic asked which services to show,
	// on the first start of a new install (#951). Settings of earlier
	// versions have it set: they never ask.
	ServicesOffered bool `json:"servicesOffered"`
	// SpotifyClientID is the Client ID of the user's Spotify app, which
	// they sign in to Spotify with; "" until they paste one.
	SpotifyClientID string `json:"spotifyClientId"`
	// ServerQuality is the most kbit/s the tracks of the user's music
	// server stream at, as a transcode: 320, 192 or 128; 0, the default,
	// streams their files as the server keeps them (#641).
	ServerQuality int `json:"serverQuality"`
	// ServerQualityOnMetered is ServerQuality over a metered connection, as
	// a phone's mobile data (#1620): 320, 192 or 128; 0, Same as Server
	// quality, at first, takes ServerQuality's. ServerQualityIn reads it.
	ServerQualityOnMetered int `json:"serverQualityOnMetered"`
	// Scrobbling sends what plays to Last.fm, once the user connected it.
	Scrobbling bool `json:"scrobbling"`
	// LastfmNowPlaying sends what plays to Last.fm as its now-playing
	// update, which the profile shows (#682). Off, only the scrobbles go.
	// It is on at first.
	LastfmNowPlaying bool `json:"lastfmNowPlaying"`
	// LastfmLoves sends the user's likes to Last.fm as loves, and their
	// unlikes as unloves, once they connected it.
	LastfmLoves bool `json:"lastfmLoves"`
	// ListenBrainzScrobbling sends what plays to ListenBrainz, or to the
	// user's own server of its API, once they connected it.
	ListenBrainzScrobbling bool `json:"listenbrainzScrobbling"`
	// ListenBrainzLoves sends the user's likes to ListenBrainz as loves,
	// and their unlikes as the loves taken back, once they connected it.
	ListenBrainzLoves bool `json:"listenbrainzLoves"`
	// LibrefmScrobbling sends what plays to Libre.fm, or to another GNU
	// FM server, once the user connected it.
	LibrefmScrobbling bool `json:"librefmScrobbling"`
	// LibrefmLoves sends the user's likes to Libre.fm as loves, and their
	// unlikes as unloves, once they connected it.
	LibrefmLoves bool `json:"librefmLoves"`
	// ScrobbleRadio sends the songs a radio station says are on air to the
	// scrobbling services (#924). Off at first: a station's words are its
	// own, and only "Artist - Title" counts.
	ScrobbleRadio bool `json:"scrobbleRadio"`
	// YouTubeHistory adds what the user plays to their history on YouTube
	// Music, once they signed in, for its recommendations, and where they
	// left episodes, which YouTube Music resumes them from.
	YouTubeHistory bool `json:"youtubeHistory"`
	// Private is the private session (#662), at the top of Settings ›
	// Accounts.
	Private Private `json:"private"`
	// YouTubeCountry is the country whose charts, releases and home
	// YouTube Music shows, by its code of ISO 3166-1, as "ID" (#650); ""
	// is the computer's own region, or the United States where YouTube
	// has no content of that region.
	YouTubeCountry string `json:"youtubeCountry"`
}

// defaultAccounts is how a new install uses the accounts.
func defaultAccounts() Accounts {
	var a Accounts
	a.SpotifyOn, a.YouTubeMusicOn = true, true
	a.Scrobbling = true
	a.LastfmNowPlaying = true
	a.ListenBrainzScrobbling = true
	a.LibrefmScrobbling = true
	a.YouTubeHistory = true
	a.Private = defaultPrivate()
	return a
}

// ServerQualityIn returns the quality of the tracks of the user's music
// server over a metered connection, or another.
func (a Accounts) ServerQualityIn(metered bool) int {
	if metered && a.ServerQualityOnMetered > 0 {
		return a.ServerQualityOnMetered
	}
	return a.ServerQuality
}

// clean is a without the spaces around its IDs, with a quality of the
// music server it offers, and a country of two letters, in upper case, or
// none.
func (a Accounts) clean() Accounts {
	a.SpotifyClientID = strings.TrimSpace(a.SpotifyClientID)
	if !slices.Contains(ServerQualities, a.ServerQuality) {
		a.ServerQuality = 0
	}
	if !slices.Contains(ServerQualities, a.ServerQualityOnMetered) {
		a.ServerQualityOnMetered = 0
	}
	if a.YouTubeCountry = strings.ToUpper(strings.TrimSpace(a.YouTubeCountry)); !countryRe.MatchString(a.YouTubeCountry) {
		a.YouTubeCountry = ""
	}
	return a
}

// PageID returns id, without the spaces around it, when it is the page ID
// of a YouTube brand channel, a number; "" otherwise.
func PageID(id string) string {
	if id = strings.TrimSpace(id); pageIDRe.MatchString(id) {
		return id
	}
	return ""
}

// FormerYouTubeChannel reads the brand channel that settings.json, data,
// kept as youtubeChannel before #684, when MixMusic kept one session: its
// page ID, "" for the account itself. had tells whether the file has the
// key, which MixMusic writes no more: the session keeps its channel now.
func FormerYouTubeChannel(data []byte) (pageID string, had bool) {
	text, _ := Text(data)
	var file struct {
		Channel *string `json:"youtubeChannel"`
	}
	if json.Unmarshal(text, &file) != nil || file.Channel == nil {
		return "", false
	}
	return PageID(*file.Channel), true
}
