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
// the format and bitrate of what plays, which Track info shows.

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

// TrackQuality is the format and the bitrate of what plays of a track, as
// Track info shows them, as "Opus in WebM · 160 kbit/s": either alone where
// the other isn't known, and "" where neither is, as for what Spotify plays
// itself.
func TrackQuality(info TrackInfo) string {
	switch info.Plays {
	case PlaysSpotify, PlaysConnect:
		return ""
	}
	var parts []string
	st, sv := info.Stream, info.Server
	found := sv != nil && sv.Found
	f, ok := FormatOf(info)
	switch {
	case ok:
		parts = append(parts, FormatName(f.Codec, f.Container))
	case st != nil:
		parts = append(parts, FormatName(st.Codec, st.Container))
	case found && info.File == nil && sv.Format != "":
		parts = append(parts, strings.ToUpper(sv.Format))
	}
	switch file := info.File; {
	case st != nil && st.Bitrate > 0:
		parts = append(parts, locales.TrackInfoBitrateValue(int(st.Bitrate+0.5)))
	case file != nil && file.Bitrate() > 0:
		parts = append(parts, locales.TrackInfoBitrateAverage(int(file.Bitrate()+0.5)))
	case found && sv.Original && sv.Bitrate > 0:
		parts = append(parts, locales.TrackInfoBitrateValue(sv.Bitrate))
	}
	return strings.Join(parts, " · ")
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

// DiscordQuality is the format and bitrate of what plays of t, as the
// {quality} of the Discord status says them: "" while they aren't known.
func (p *Player) DiscordQuality(t media.Track) string {
	info, err := p.TrackInfo(context.Background(), t, nil)
	if err != nil {
		return ""
	}
	return TrackQuality(info)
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
