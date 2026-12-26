package settings

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
)

// The lines of the Discord status of a new install, as they were before
// they could be chosen: the application's name after "Listening to", then
// the title and the artists.
const (
	DefaultDiscordName       = ""
	DefaultDiscordFirstLine  = "{title}"
	DefaultDiscordSecondLine = "{artist}"
)

// DiscordLineMax is the longest line of the Discord status, as Discord
// counts characters, in UTF-16 code units: it shows no more.
const DiscordLineMax = 128

// cleanDiscordLine is a line of the Discord status on one line, without the
// spaces around it, cut to DiscordLineMax.
func cleanDiscordLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	n := 0
	for i, r := range s {
		if n += utf16.RuneLen(r); n > DiscordLineMax {
			return strings.TrimRightFunc(s[:i], unicode.IsSpace)
		}
	}
	return s
}

// The activities of the Discord status (#682): what Discord says the user
// does, the four types its local RPC takes of an application. A setting
// that is none of them is DiscordListening.
const (
	DiscordListening = "listening"
	DiscordPlaying   = "playing"
	DiscordWatching  = "watching"
	DiscordCompeting = "competing"
)

// DiscordActivities lists the activities in the order Settings shows them.
var DiscordActivities = []string{DiscordListening, DiscordPlaying, DiscordWatching, DiscordCompeting}

// What the member list shows beside the user's name: the application's
// name, or the status's first or second line, the second at first.
const (
	DiscordMemberName   = "name"
	DiscordMemberFirst  = "first"
	DiscordMemberSecond = "second"
)

// DiscordMemberLines lists the choices of the member list's line in the
// order Settings shows them.
var DiscordMemberLines = []string{DiscordMemberName, DiscordMemberFirst, DiscordMemberSecond}

// What a picture of the Discord status shows: the track's cover, the
// artist's picture from their page on the service, the service's badge, an
// image at a link of the user's, or nothing.
const (
	DiscordImageCover  = "cover"
	DiscordImageArtist = "artist"
	DiscordImageBadge  = "badge"
	DiscordImageCustom = "custom"
	DiscordImageNone   = "none"
)

// DiscordImages lists the choices of a picture in the order Settings shows
// them.
var DiscordImages = []string{DiscordImageCover, DiscordImageArtist, DiscordImageBadge, DiscordImageCustom, DiscordImageNone}

// Where a button of the Discord status leads: the track on its service,
// the artist's page, the album's page, or a link of the user's.
const (
	DiscordLinkTrack  = "track"
	DiscordLinkArtist = "artist"
	DiscordLinkAlbum  = "album"
	DiscordLinkCustom = "custom"
)

// DiscordLinks lists the choices of a button's link in the order Settings
// shows them.
var DiscordLinks = []string{DiscordLinkTrack, DiscordLinkArtist, DiscordLinkAlbum, DiscordLinkCustom}

// The most characters, as Discord counts them, of a button's label, of
// the link of a button, and of the link of a picture.
const (
	DiscordLabelMax    = 32
	DiscordLinkMax     = 512
	DiscordImageURLMax = 256
)

// DefaultDiscordLargeText and DefaultDiscordSmallText are the hover texts
// of the status's pictures at first: the album, and the service.
const (
	DefaultDiscordLargeText = "{album}"
	DefaultDiscordSmallText = "{service}"
)

// DiscordButton is how a button of the Discord status looks and where it
// leads. Whether it shows is DiscordListenButton for the first, and
// DiscordButton2 for the second.
type DiscordButton struct {
	// Label is the button's text, a template with placeholders, up to
	// DiscordLabelMax characters. Empty, the first button says "Listen on"
	// and the service, and the second is left out.
	Label string `json:"label"`
	// Link is one of DiscordLinks.
	Link string `json:"link"`
	// URL is the link of a DiscordLinkCustom button, an http or https
	// address that may hold placeholders, up to DiscordLinkMax characters.
	URL string `json:"url"`
}

// cleanChoice returns v when it is one of choices, else def.
func cleanChoice(v string, choices []string, def string) string {
	if v = strings.TrimSpace(v); slices.Contains(choices, v) {
		return v
	}
	return def
}

// cleanDiscordText is s on one line, without the spaces around it, cut to
// n characters as Discord counts them.
func cleanDiscordText(s string, n int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s))
	used := 0
	for i, r := range s {
		if used += utf16.RuneLen(r); used > n {
			return strings.TrimRightFunc(s[:i], unicode.IsSpace)
		}
	}
	return s
}

// clean is b with a link that is one, and a label and an address that fit.
func (b DiscordButton) clean(def string) DiscordButton {
	b.Label = cleanDiscordText(b.Label, DiscordLabelMax)
	b.Link = cleanChoice(b.Link, DiscordLinks, def)
	b.URL = cleanDiscordText(b.URL, DiscordLinkMax)
	return b
}

// DiscordLarge is what the status's large picture shows: the choice, or,
// until one is made, what the Cover switch of earlier versions said.
func (d Desktop) DiscordLarge() string {
	switch {
	case d.DiscordLargeImage != "":
		return d.DiscordLargeImage
	case d.DiscordCover:
		return DiscordImageCover
	}
	return DiscordImageNone
}

// DiscordSmall is what the status's small picture shows: the choice, or,
// until one is made, what the Service badge switch of earlier versions
// said.
func (d Desktop) DiscordSmall() string {
	switch {
	case d.DiscordSmallImage != "":
		return d.DiscordSmallImage
	case d.DiscordServiceBadge:
		return DiscordImageBadge
	}
	return DiscordImageNone
}

// cleanDiscordImage is a choice of a picture that is one, or "" for the
// earlier switches' to say.
func cleanDiscordImage(v string) string { return cleanChoice(v, DiscordImages, "") }

// cleanDiscordImageURL is the link of a picture if it is an https address
// that Discord takes, else "".
func cleanDiscordImageURL(s string) string {
	s = cleanDiscordText(s, DiscordImageURLMax)
	if !strings.HasPrefix(s, "https://") {
		return ""
	}
	return s
}
