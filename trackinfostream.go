package main

// How a stream was found, in Track info (#475): the route that found the
// stream of a YouTube Music track, the arguments of the run of yt-dlp that
// did, whether it was asked for as the user's account, the proxy its audio
// comes through (#660), and Copy stream URL, which copies the address the
// engine plays. A bug report about a stream that fails, or sounds wrong,
// needs them.

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/locales"
)

// streamRows are the rows of Track info that tell how the stream st was
// found: by which route, with which arguments, and as whom; and the proxy
// its audio comes through, without its sign-in.
func streamRows(st *app.TrackStream) []infoRow {
	if st == nil || st.Route == "" {
		return nil
	}
	rows := []infoRow{{locales.TrackInfoFound(), routeLine(st.Route), false}}
	if st.Command != "" {
		rows = append(rows, infoRow{locales.TrackInfoYtDlpRan(), st.Command, false})
	}
	signed := locales.TrackInfoSignedOut()
	if st.AsAccount {
		signed = locales.TrackInfoSignedInYes()
	}
	proxy := st.Proxy
	if proxy == "" {
		proxy = locales.TrackInfoProxyNone()
	}
	return append(rows, infoRow{locales.TrackInfoSignedIn(), signed, false}, infoRow{locales.TrackInfoProxy(), proxy, false})
}

// routeLine tells how a route finds a stream.
func routeLine(r stream.Route) string {
	switch r {
	case stream.RoutePlayerAPI:
		return deviceWords(locales.TrackInfoRoutePlayerAPI, locales.TrackInfoRoutePlayerAPIDevice)
	case stream.RouteQuick:
		return locales.TrackInfoRouteQuick()
	case stream.RouteFull:
		return locales.TrackInfoRouteFull()
	case stream.RouteAccount:
		return locales.TrackInfoRouteAccount()
	}
	return string(r)
}

// streamCopy shows Copy stream URL, with its note beside it, when MixMusic
// holds the stream of the track st, which the engine plays through its
// proxy. Copying says so, and logs nothing of the address.
func (s *shell) streamCopy(st *app.TrackStream) {
	if st == nil || st.URL == "" {
		return
	}
	k := &s.lk
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(16), style.Align(style.Center)).Margin(8, 0, 0).Children(func() {
		// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("track-info-copy-url", locales.TrackInfoCopyURL(), false).OnClick(func() {
			copyText(st.URL)
			s.notes = append(s.notes, notice(locales.TrackInfoCopied()))
		})
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.TrackInfoStreamNote()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Grow(1), style.Shrink(1), style.MinWidth(0))
	})
}
