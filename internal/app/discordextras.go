package app

import (
	"context"
	"strings"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// What the Discord status shows that the player's report doesn't tell
// (#682): the artist's picture, which their page on the service has, and
// the quality of what plays (nowquality.go).

// FormatOf is what a track's audio is: what the engine plays of the track
// playing, once it opened it, else what its file holds.
func FormatOf(info TrackInfo) (audio.Format, bool) {
	if e := info.Engine; e != nil && e.Ready {
		return e.Format, true
	}
	if f := info.File; f != nil && f.Problem == "" {
		return f.Format, true
	}
	return audio.Format{}, false
}

// FormatName names a codec in its kind of file, as "Opus in WebM", or
// "FLAC" alone, which is both.
func FormatName(codec, container string) string {
	switch container {
	case "", codec:
		return codec
	case "ADTS":
		container = locales.TrackInfoHLSPacked()
	}
	return locales.TrackInfoCodecIn(codec, container)
}

// discordUses reports whether a text of the Discord status that d shows
// holds the placeholder name.
func discordUses(d settings.Desktop, name string) bool {
	texts := []string{d.DiscordName, d.DiscordFirstLine, d.DiscordSecondLine, d.DiscordLargeText, d.DiscordSmallText}
	for i, on := range []bool{d.DiscordListenButton, d.DiscordButton2} {
		if on {
			texts = append(texts, d.DiscordButtons[i].Label, d.DiscordButtons[i].URL)
		}
	}
	for _, text := range texts {
		found := false
		eachDiscordField(text, func(_, field string, ok bool) {
			if ok && strings.EqualFold(strings.TrimSpace(field), name) {
				found = true
			}
		})
		if found {
			return true
		}
	}
	return false
}

// discordWantsArtist reports whether d shows the artist's picture.
func discordWantsArtist(d settings.Desktop) bool {
	return d.DiscordLarge() == settings.DiscordImageArtist || d.DiscordSmall() == settings.DiscordImageArtist
}

// DiscordWants tells which DiscordExtras d's status shows, for what
// finds them to ask for no more: the artist's picture, and the quality.
func DiscordWants(d settings.Desktop) (artist, quality bool) {
	return discordWantsArtist(d), discordUses(d, "quality")
}

// discordWords are the words of q the Discord status shows: "" for what
// Spotify plays itself, and for a cast device, which is nobody's to know.
func discordWords(q AudioQuality) string {
	if q.From == FromSpotify || q.Device != "" {
		return ""
	}
	return q.Short()
}

// discordQualityNow is the quality of t as the {quality} of the Discord
// status says it: "" unless it plays, and while it loads.
func (a *App) discordQualityNow(t media.Track) string {
	if q, of := (&Player{a}).NowQuality(); of == t.ID {
		return discordWords(q)
	}
	return ""
}

// DiscordQualityNow is the quality of t as the {quality} of the Discord
// status says it, for Settings to show: ok is false unless t plays, and
// while it loads.
func (p *Player) DiscordQualityNow(t media.Track) (words string, ok bool) {
	q, of := p.NowQuality()
	return discordWords(q), of == t.ID && q != (AudioQuality{})
}

// DiscordQuality is what DiscordQualityNow will be, as far as MixMusic
// knows, once t plays. It may read t's file.
func (p *Player) DiscordQuality(t media.Track) string {
	info, err := p.TrackInfo(context.Background(), t, nil)
	if err != nil {
		return ""
	}
	return discordWords(QualityOf(info))
}

// DiscordArtistImage is the picture of t's first artist from their page on
// their service: "" for an artist of none, or of a service MixMusic has no
// artist page of.
func (c *Catalog) DiscordArtistImage(ctx context.Context, t media.Track) (string, error) {
	if len(t.Artists) == 0 {
		return "", nil
	}
	id := t.Artists[0].ID
	if source, _, err := media.ParseID(id); err != nil || (source != media.SourceYouTube && source != media.SourceSpotify) {
		return "", nil
	}
	artist, err := c.Artist(ctx, id)
	if err != nil {
		return "", err
	}
	return largeArtwork(artist.Artwork), nil
}
