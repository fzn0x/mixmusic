package main

// The estimate of a YouTube track's dislikes in Track info (#664), which
// Return YouTube Dislike makes, and the setting that turns it on.

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/dislikes"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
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
var dislikesOf = func(s *shell, ctx context.Context, t media.Track, now *player.Source) (dislikeEstimate, error) {
	n, ok, err := s.svc.Player.Dislikes(ctx, t, now)
	return dislikeEstimate{n, ok}, err
}

func trackDislikesKey(t media.Track) string { return "track-dislikes:" + t.ID }

// dislikeRows shows the Dislikes row of Track info of t, which says it is
// an estimate and credits Return YouTube Dislike with a link to its site,
// as its usage rights ask. It loads on its own, once the rest of Track
// info shows, and only while Show dislike estimates is on: there is no row
// while it loads, when the service has no estimate, and when it fails, as
// at its limits, and the rest of Track info shows as usual.
func (s *shell) dislikeRows(t media.Track) {
	if !s.set.ShowDislikes {
		return
	}
	// Read here, as signals are the main thread's alone, and not followed:
	// the estimate is asked for once.
	now := ui.Untrack(func() *player.Source { return s.playingSource(t) })
	l := fetch(s, trackDislikesKey(t), func(ctx context.Context) (dislikeEstimate, error) { return dislikesOf(s, ctx, t, now) })
	if !l.done || l.err != nil || !l.value.found {
		return
	}
	k := &s.lk
	ui.Row().Style(style.Gap(16), style.Align(style.Start), s.stacked(2)).Children(func() {
		ui.Text(locales.TrackInfoDislikes()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Width(k.wide(112)), style.NoShrink(true))
		ui.RichText(func() {
			inlineMessage(locales.TrackInfoDislikesValue(compactCount(l.value.count), mark(0, dislikes.Name)),
				func(text string) { s.linkOf(text, dislikes.Site) })
		}).Style(style.FontSize(k.smallSize()), style.Grow(1), style.Shrink(1), style.MinWidth(0))
	})
}

func init() { addSettings("playback", 38, (*shell).dislikeSettings) }

// dislikeRows are the rows of Settings › Playback › Track info, which
// register from their features' files.
const dislikeRows = "playback › Track info"

// dislikeSettings show the rows of the group Track info of Settings ›
// Playback.
func (s *shell) dislikeSettings() {
	s.group(locales.DislikesGroup(), func() { s.settingsOf(dislikeRows) })
}

func init() { addSettings(dislikeRows, 10, (*shell).dislikesRow) }

// dislikesRow turns the Dislikes row of Track info on, which sends the
// video ID of a YouTube track to Return YouTube Dislike when its Track
// info opens.
func (s *shell) dislikesRow() {
	s.row(locales.DislikesTitle(), locales.DislikesDesc(), func() {
		s.toggle(func(x *settings.Settings) *bool { return &x.ShowDislikes }, locales.DislikesTitle()).Key("show-dislikes")
	}, "return youtube dislike estimate votes track info")
}
