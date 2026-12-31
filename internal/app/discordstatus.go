package app

import (
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/discord"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The Discord status shows what plays as Settings › Desktop chooses (#352,
// #682): its activity, what comes after it, which line the member list
// shows, and two lines, all made from templates, a large and a small
// picture, each the cover, the artist's picture, a badge of the track's
// service or an image of the user's, with what each says as it is hovered,
// the time left, up to two buttons, and, while paused, the track marked as
// paused or nothing.

// DiscordPlaceholders are the placeholders of the lines of the Discord
// status, which name the track's title, artists, album and service, the speed
// it plays at, and the format and bitrate of what plays.
var DiscordPlaceholders = []string{"title", "artist", "album", "service", "speed", "quality"}

// discordBadges is where the badges of the Discord status are, which
// Discord reads: brand/discord's images, from GitHub, so that they show
// whatever the Discord application, the user's own too.
const discordBadges = "https://raw.githubusercontent.com/fzn0x/mixmusic/main/brand/discord/"

// discordBadgesDrawn ends the address of each badge, telling which drawing
// of the badges it asks for. Discord keeps a copy of a picture by its
// address, so a new drawing, as the services' icons (#1874), takes a new
// one, which GitHub serves the same file at.
const discordBadgesDrawn = ".png?v=2"

// The badges of the Discord status, by the names of their files: the
// services' and the one of a paused track.
const (
	BadgeYouTube  = "youtube-music"
	BadgeSpotify  = "spotify"
	BadgeComputer = "computer"
	BadgePaused   = "paused"
)

// DiscordBadge names the badge that image, an image of a Discord activity,
// is, as BadgeSpotify, or "" for another image, as a cover.
func DiscordBadge(image string) string {
	file, ours := strings.CutPrefix(image, discordBadges)
	name, drawn := strings.CutSuffix(file, discordBadgesDrawn)
	if ours && drawn && slices.Contains([]string{BadgeYouTube, BadgeSpotify, BadgeComputer, BadgePaused}, name) {
		return name
	}
	return ""
}

// discordBadgeImage is the address of the badge name.
func discordBadgeImage(name string) string { return discordBadges + name + discordBadgesDrawn }

// DiscordExtras are what the Discord status shows of the track that the
// player's report doesn't tell: the artist's picture from their page on
// the service, and the format and bitrate of what plays, as Track info
// shows them. Either is empty while it isn't known.
type DiscordExtras struct {
	ArtistImage, Quality string
}

// DiscordActivity is what the Discord status shows of np at now, as d
// chooses, with no more than the report tells (DiscordActivityWith).
func DiscordActivity(d settings.Desktop, np NowPlaying, now time.Time) *discord.Activity {
	return DiscordActivityWith(d, np, now, DiscordExtras{})
}

// discordActivityTypes are the activities of the settings as Discord's
// local RPC takes them.
var discordActivityTypes = map[string]discord.ActivityType{
	settings.DiscordListening: discord.Listening,
	settings.DiscordPlaying:   discord.Playing,
	settings.DiscordWatching:  discord.Watching,
	settings.DiscordCompeting: discord.Competing,
}

// DiscordActivityWith is what the Discord status shows of np at now, as d
// chooses, with x: nil while nothing plays, and while it is paused, but
// where d keeps it then. Discord's times are the clock's: at 2×, a track 1
// minute in started half a minute ago, and ends in half the time left. A
// live stream has no end: Discord tells how long it played.
func DiscordActivityWith(d settings.Desktop, np NowPlaying, now time.Time, x DiscordExtras) *discord.Activity {
	if np.Track == nil {
		return nil
	}
	playing := np.plays()
	if !playing && !d.DiscordKeepWhilePaused {
		return nil
	}
	t := *np.Track
	f := discordFacts{track: t, speed: np.speed(), quality: x.Quality}
	typ, ok := discordActivityTypes[d.DiscordActivity]
	if !ok {
		typ = discord.Listening
	}
	a := &discord.Activity{
		Type:    typ,
		Name:    expandDiscordText(d.DiscordName, f),
		Details: expandDiscordText(d.DiscordFirstLine, f),
		State:   expandDiscordText(d.DiscordSecondLine, f),
	}
	switch d.DiscordMemberLine {
	case settings.DiscordMemberFirst:
		a.StatusDisplay = discord.ShowDetails
	case settings.DiscordMemberSecond:
		a.StatusDisplay = discord.ShowState
	}
	if playing && d.DiscordTimeLeft {
		a.Start = presenceStart(np, now)
		durationMs := np.DurationMs
		switch {
		case np.Live:
			durationMs = 0
		case durationMs == 0:
			durationMs = t.DurationMs
		}
		if durationMs > 0 {
			a.End = a.Start.Add(time.Duration(float64(durationMs) * float64(time.Millisecond) / np.speed()))
		}
	}
	a.LargeImage = discordImage(d.DiscordLarge(), d.DiscordLargeURL, t, x)
	if a.LargeImage != "" {
		a.LargeText = expandDiscordText(d.DiscordLargeText, f.under(d.DiscordLarge()))
	}
	switch badge := discordImage(d.DiscordSmall(), d.DiscordSmallURL, t, x); {
	case !playing:
		a.SmallImage, a.SmallText = discordBadgeImage(BadgePaused), locales.DiscordBadgePaused()
	case badge != "":
		a.SmallImage, a.SmallText = badge, expandDiscordText(d.DiscordSmallText, f.under(d.DiscordSmall()))
	}
	// Discord shows the small image on the cover alone: without one, the
	// badge takes its place.
	if a.LargeImage == "" && a.SmallImage != "" {
		a.LargeImage, a.LargeText, a.SmallImage, a.SmallText = a.SmallImage, a.SmallText, "", ""
	}
	for i, on := range []bool{d.DiscordListenButton, d.DiscordButton2} {
		if b, ok := discordButton(d.DiscordButtons[i], i == 0, t, f); on && ok {
			a.Buttons = append(a.Buttons, b)
		}
	}
	return a
}

// discordImage is the address of the picture of kind of the Discord status
// that shows t, with custom, the link the user gave, and x: "" where there
// is none, as for a file's cover, which Discord can't read.
func discordImage(kind, custom string, t media.Track, x DiscordExtras) string {
	switch kind {
	case settings.DiscordImageCover:
		// The covers of the user's music server ask for its sign-in, and
		// their address would tell Discord's users where it is.
		if discordSource(t) == media.SourceServer {
			return ""
		}
		return largeArtwork(t.Artwork)
	case settings.DiscordImageArtist:
		return x.ArtistImage
	case settings.DiscordImageBadge:
		if badge := discordServiceBadge(t); badge != "" {
			return discordBadgeImage(badge)
		}
	case settings.DiscordImageCustom:
		return custom
	}
	return ""
}

// discordButton is the button spec, the first of the two or not, makes of
// the track t with its facts f, and false for none: one whose link is
// none, as the track of a file has, or whose label is empty, but for the
// first, which says Listen on and the service.
func discordButton(spec settings.DiscordButton, first bool, t media.Track, f discordFacts) (discord.Button, bool) {
	label, link := expandDiscordText(spec.Label, f), ""
	switch spec.Link {
	case settings.DiscordLinkTrack:
		_, link = discordListen(t)
	case settings.DiscordLinkArtist:
		if len(t.Artists) > 0 {
			link = discordPage(media.LinkArtist, t.Artists[0].ID, t)
		}
	case settings.DiscordLinkAlbum:
		if t.Album != nil {
			link = discordPage(media.LinkAlbum, t.Album.ID, t)
		}
	case settings.DiscordLinkCustom:
		link = expandDiscordLink(spec.URL, f)
	}
	if label == "" && first {
		label = locales.DiscordListenOn(discordServiceName(t))
	}
	if label == "" || link == "" {
		return discord.Button{}, false
	}
	return discord.Button{Label: label, URL: link}, true
}

// discordPage is the address of the page of kind (an artist's or an
// album's) with ID id on t's service, "" where there is none: the services
// MixMusic knows the page's address of are YouTube Music and Spotify.
func discordPage(kind media.LinkKind, id string, t media.Track) string {
	source, _, err := media.ParseID(id)
	if err != nil || (source != media.SourceYouTube && source != media.SourceSpotify) || t.IsEpisode() {
		return ""
	}
	return media.Link{Kind: kind, Source: source, ID: id}.URL()
}

// presenceStart is when the track of np would have started, at its
// position, for it to be there now: earlier at a lower speed.
func presenceStart(np NowPlaying, now time.Time) time.Time {
	return now.Add(-time.Duration(float64(np.PositionMs) * float64(time.Millisecond) / np.speed()))
}

// discordFacts are what the placeholders of the Discord status tell: the
// track, the speed it plays at, and the format and bitrate of what plays.
type discordFacts struct {
	track   media.Track
	speed   float64
	quality string
	// service, when set, is what {service} says in place of the service's
	// name.
	service string
}

// under is f for the hover text of a picture of kind: under the badge of a
// file, {service} says what the badge says, as it did before the texts could
// be chosen.
func (f discordFacts) under(kind string) discordFacts {
	if kind == settings.DiscordImageBadge && discordSource(f.track) == media.SourceFile {
		f.service = discordFileBadge()
	}
	return f
}

// ExpandDiscordLine is a line of the Discord status, template, of t, at
// its own speed: see expandDiscordText.
func ExpandDiscordLine(template string, t media.Track) string {
	return expandDiscordText(template, discordFacts{track: t, speed: 1})
}

// expandDiscordText is a line, a label or a hover text of the Discord
// status, template, of f: each placeholder, as {title}, in braces, is f's,
// whatever its case. What isn't a placeholder shows as typed, braces too.
// Where a placeholder has nothing to show, as a song of no album, the
// separators it leaves at the text's ends go, as the " · " of "{artist} ·
// {album}".
func expandDiscordText(template string, f discordFacts) string {
	return expandDiscord(template, f, nil)
}

// expandDiscordLink is a link of the Discord status, template, of f: each
// placeholder shows as an address's part, escaped, and a placeholder with
// nothing to show leaves nothing.
func expandDiscordLink(template string, f discordFacts) string {
	return strings.TrimSpace(expandDiscord(template, f, url.QueryEscape))
}

// expandDiscord fills template's placeholders with f's, each passed
// through escape when it is set, which is for a link: its separators stay.
func expandDiscord(template string, f discordFacts, escape func(string) string) string {
	var b strings.Builder
	empty := false
	eachDiscordField(template, func(text, name string, field bool) {
		b.WriteString(text)
		v, ok := discordPlaceholder(name, f)
		switch {
		case !field:
		case !ok:
			b.WriteString("{" + name + "}")
		case v == "":
			empty = true
		case escape != nil:
			b.WriteString(escape(v))
		default:
			b.WriteString(v)
		}
	})
	line := strings.TrimSpace(b.String())
	if empty && escape == nil {
		line = strings.Trim(line, discordSeparators)
	}
	return line
}

// discordSeparators are what may part two placeholders of a line, which a
// placeholder with nothing to show leaves at the line's ends.
const discordSeparators = " \t·•-–—|,;:/~"

// UnknownDiscordPlaceholders returns the names in braces in template that
// are no placeholder, in their order, each once: they show as typed.
func UnknownDiscordPlaceholders(template string) []string {
	var unknown []string
	eachDiscordField(template, func(_, name string, field bool) {
		if _, ok := discordPlaceholder(name, discordFacts{}); field && !ok && !slices.Contains(unknown, name) {
			unknown = append(unknown, name)
		}
	})
	return unknown
}

// eachDiscordField calls f with each name in braces of template, and the
// text before it, field set, then with the text after the last, field
// unset. A brace that opens another before it closes, or never closes, is
// text.
func eachDiscordField(template string, f func(text, name string, field bool)) {
	rest := template
	for {
		open := strings.IndexByte(rest, '{')
		if open < 0 {
			break
		}
		end := strings.IndexAny(rest[open+1:], "{}")
		if end < 0 {
			break
		}
		end += open + 1
		if rest[end] == '{' {
			f(rest[:end], "", false)
			rest = rest[end:]
			continue
		}
		f(rest[:open], rest[open+1:end], true)
		rest = rest[end+1:]
	}
	f(rest, "", false)
}

// discordPlaceholder returns what the placeholder name shows of f, and
// whether name is one.
func discordPlaceholder(name string, f discordFacts) (string, bool) {
	t := f.track
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "title":
		return t.Title, true
	case "artist":
		return t.ArtistNames(), true
	case "album":
		if t.Album == nil {
			return "", true
		}
		return t.Album.Name, true
	case "service":
		if f.service != "" {
			return f.service, true
		}
		return discordServiceName(t), true
	case "speed":
		return discordSpeed(f.speed), true
	case "quality":
		return f.quality, true
	}
	return "", false
}

// discordSpeed shows a speed as "1.25×", and nothing at the track's own.
func discordSpeed(speed float64) string {
	speed = math.Round(speed*100) / 100
	if speed <= 0 || speed == 1 {
		return ""
	}
	return strconv.FormatFloat(speed, 'f', -1, 64) + "×"
}

// discordSource is the service t comes from, which its ID tells when the
// track doesn't.
func discordSource(t media.Track) media.Source {
	if t.Source != "" {
		return t.Source
	}
	source, _, _ := media.ParseID(t.ID)
	return source
}

// discordServiceName names the service of t, as the Discord status shows
// it to the others.
func discordServiceName(t media.Track) string {
	switch discordSource(t) {
	case media.SourceYouTube:
		return "YouTube Music"
	case media.SourceSpotify:
		return "Spotify"
	case media.SourceFile:
		// A phone's or a tablet's file, once a phone shows a status (#1151).
		if onPhone {
			return locales.DiscordMyDevice()
		}
		return locales.DiscordMyComputer()
	}
	return "MixMusic"
}

// discordBadgeText is what the badge of t's service tells as it is
// hovered.
func discordBadgeText(t media.Track) string {
	if discordSource(t) == media.SourceFile {
		return discordFileBadge()
	}
	return discordServiceName(t)
}

// discordFileBadge is what the badge of a file tells as it is hovered: a
// file on the computer, or on the phone or the tablet.
func discordFileBadge() string {
	if onPhone {
		return locales.DiscordBadgeFileDevice()
	}
	return locales.DiscordBadgeFile()
}

// discordServiceBadge names the badge of t's service, "" for none.
func discordServiceBadge(t media.Track) string {
	switch discordSource(t) {
	case media.SourceYouTube:
		return BadgeYouTube
	case media.SourceSpotify:
		return BadgeSpotify
	case media.SourceFile:
		return BadgeComputer
	}
	return ""
}

// discordListen is the label and the link of the button that opens t on
// its service, or none for a track of no service, as one on this
// computer.
func discordListen(t media.Track) (label, link string) {
	source := discordSource(t)
	switch source {
	case media.SourceYouTube, media.SourceSpotify:
		label = locales.DiscordListenOn(discordServiceName(t))
	default:
		return "", ""
	}
	if strings.HasPrefix(t.URL, "https://") {
		return label, t.URL
	}
	_, native, err := media.ParseID(t.ID)
	if err != nil {
		return "", ""
	}
	if source == media.SourceYouTube {
		return label, "https://music.youtube.com/watch?v=" + url.QueryEscape(native)
	}
	kind := "track"
	if t.IsEpisode() {
		kind = "episode"
	}
	return label, "https://open.spotify.com/" + kind + "/" + url.PathEscape(native)
}
