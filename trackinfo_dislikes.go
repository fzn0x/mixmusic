package main

// The estimate of a YouTube track's dislikes in Track info (#664), which
// Return YouTube Dislike makes, and the setting that turns it on.

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/dislikes"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// dislikeEstimate is what the service tells of a track: its estimate, and
// whether it has one.
type dislikeEstimate struct {
	count int64
	found bool
}

// dislikesOf asks for the estimate of the dislikes of t, when it plays as
// now tells; tests replace it.
var dislikesOf = func(s *shell, ctx context.Context, t media.Track) (dislikeEstimate, error) {
	n, ok, err := s.svc.Player.Dislikes(ctx, t, s.playingSource(t))
	return dislikeEstimate{n, ok}, err
}

func trackDislikesKey(t media.Track) string { return "track-dislikes:" + t.ID }

// dislikeRows shows the Dislikes row of Track info of t, which says it is
// an estimate and credits Return YouTube Dislike with a link to its site,
// as its usage rights ask. It loads on its own, once the rest of Track
// info shows, and only while Show dislike estimates is on: there is no row
// while it loads, when the service has no estimate, and when it fails, as
// at its limits, and the rest of Track info shows as usual.
func (s *shell) dislikeRows(c *ui.Context, t media.Track) {
	if !s.set.ShowDislikes {
		return
	}
	l := fetch(s, trackDislikesKey(t), func(ctx context.Context) (dislikeEstimate, error) { return dislikesOf(s, ctx, t) })
	if !l.done || l.err != nil || !l.value.found {
		return
	}
	k := &s.lk
	ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
		ui.Text(c, locales.TrackInfoDislikes()).FontSize(k.smallSize()).TextColor(k.muted).Width(112).Shrink(0)
		ui.RichText(c).FontSize(k.smallSize()).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			inlineMessage(c, locales.TrackInfoDislikesValue(compactCount(l.value.count), mark(0, dislikes.Name)),
				func(text string) { s.linkOf(c, text, dislikes.Site) })
		})
	})
}

func init() { addSettings("playback", 38, (*shell).dislikeSettings) }

// dislikeRows are the rows of Settings › Playback › Track info, which
// register from their features' files.
const dislikeRows = "playback › Track info"

// dislikeSettings show the rows of the group Track info of Settings ›
// Playback.
func (s *shell) dislikeSettings(c *ui.Context) {
	s.group(c, locales.DislikesGroup(), func() { s.settingsOf(c, dislikeRows) })
}

func init() { addSettings(dislikeRows, 10, (*shell).dislikesRow) }

// dislikesRow turns the Dislikes row of Track info on, which sends the
// video ID of a YouTube track to Return YouTube Dislike when its Track
// info opens.
func (s *shell) dislikesRow(c *ui.Context) {
	s.row(c, locales.DislikesTitle(), locales.DislikesDesc(), func() {
		if s.switchOf(c.Key("show-dislikes"), &s.set.ShowDislikes).Label(locales.DislikesTitle()).Changed() {
			s.save()
		}
	}, "return youtube dislike estimate votes track info")
}
