package main

// Track info (#342): the item of every track's menu that tells, in a
// dialog, what a track is and how it plays: where it comes from, its codec
// and file, its bitrate, sample rate, bit depth, channels and length, and
// of a file on this computer, its path, size and tags; of the track that
// plays, what MixMusic's audio engine plays and how loud. What it tells
// comes from internal/app's TrackInfo.

import (
	"context"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// trackInfoView is the dialog of Track info: whether it shows, the track
// it tells of, and when it opened and last asked for what it shows.
type trackInfoView struct {
	open          bool
	track         media.Track
	opened, asked time.Time
}

// trackInfoWait is how long the dialog of the track playing asks again,
// once a second, for what the engine plays of it, until the engine opened
// it.
const trackInfoWait = 10 * time.Second

// showInFolder shows a file in the system's file manager; tests replace
// it.
var showInFolder = func(path string) { mygo.Shell.ShowItemInFolder(path) }

// trackInfoOf tells what MixMusic knows of t, which plays as now tells
// when it's the track playing; tests replace it.
var trackInfoOf = func(s *shell, ctx context.Context, t media.Track, now *player.Source) (app.TrackInfo, error) {
	return s.svc.Player.TrackInfo(ctx, t, now)
}

// trackInfoItem is the item of a track's menu that shows its Track info.
func (s *shell) trackInfoItem(m *ui.Menu, t media.Track) {
	m.Item(locales.TrackInfoMenuItem()).OnClick(func() {
		s.showTrackInfo(t)
	})
}

// showTrackInfo shows the Track info of t, read anew, and its likes once
// more where they failed (trackinfolikes.go).
func (s *shell) showTrackInfo(t media.Track) {
	s.trackInfo = trackInfoView{open: true, track: t}
	s.forget(trackInfoKey(t))
	s.forgetFailedLikes(t)
}

func trackInfoKey(t media.Track) string { return "track-info:" + t.ID }

// playingSource is how t plays, while it's the track that plays: nil
// otherwise, and until the player knows.
func (s *shell) playingSource(t media.Track) *player.Source {
	cur, ok := s.st.Current()
	if !ok || cur.Track.ID != t.ID || s.st.Source == nil {
		return nil
	}
	src := *s.st.Source
	return &src
}

// trackInfoDialog shows the Track info of the track the dialog tells of,
// over the window, with Close, and Show in Explorer or Finder for a file.
func (s *shell) trackInfoDialog() {
	c := ui.Current()
	v := &s.trackInfo
	if !v.open {
		stopSpectra()
		return
	}
	t := v.track
	now := s.playingSource(t)
	key := trackInfoKey(t)
	l := fetch(s, key, func(ctx context.Context) (app.TrackInfo, error) { return trackInfoOf(s, ctx, t, now) })
	at := c.Now()
	if v.opened.IsZero() {
		v.opened, v.asked = at, at
	}
	// The track started or stopped playing, or the engine opens it a
	// moment after it's asked to: what the dialog shows is asked again.
	if l.done && l.err == nil && (l.value.Playing != (now != nil) || waitsForEngine(l.value, now)) &&
		at.Sub(v.asked) >= time.Second && at.Sub(v.opened) < trackInfoWait {
		v.asked = at
		s.refetch(key)
	}
	s.dialog(&v.open, dialogOptions{key: "track-info", title: locales.TrackInfoTitle(), width: 560}, func() {
		s.trackInfoBody(t, l)
	}, func() {
		if f := l.value.File; l.done && f != nil && f.Kind != app.FileCache && f.Problem != locales.TrackInfoFileNotFound() {
			s.dialogButton("track-info-show", strings.ToLower(showInFolderLabel()), false).OnClick(func() {
				showInFolder(f.Path)
			})
		}
		// TODO(mygo 1.0): this handler changes v.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("track-info-close", locales.TrackInfoClose(), true).AutoFocus().OnClick(func() {
			v.open = false
		})
	})
}

// waitsForEngine reports whether info, of the track playing as now
// tells, waits for the engine to open it.
func waitsForEngine(info app.TrackInfo, now *player.Source) bool {
	return now != nil && now.Mode == player.ModeStream && info.Plays == app.PlaysEngine &&
		(info.Engine == nil || !info.Engine.Ready)
}

// showInFolderLabel names the action that shows a file in the system's
// file manager: on a phone, which has none, Share, as the share sheet
// opens then.
func showInFolderLabel() string {
	if onPhone {
		return locales.ShareMenu()
	}
	switch runtime.GOOS {
	case "darwin":
		return locales.TrackInfoShowInFinder()
	case "linux":
		return locales.TrackInfoShowInFolder()
	}
	return locales.TrackInfoShowInExplorer()
}

// trackInfoBody is what the dialog of Track info tells of t: its title
// and artists, then the facts of l, its tags, and its copies.
func (s *shell) trackInfoBody(t media.Track, l *loaded[app.TrackInfo]) {
	k := &s.lk
	ui.Column().Style(style.Gap(4)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight()))).Selectable()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if line := trackByline(t); line != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Selectable()
		}
	})
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case !l.done:
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.TrackInfoReading()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		return
	case l.err != nil:
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(errorText(l.err)).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
		return
	}
	s.infoRows(trackFacts(t, l.value))
	// Steinberg's logo beside the row that names ASIO (asio.go), which
	// shows while the track plays.
	if l.value.Playing && asioLine(l.value) {
		asioLogo(64)
	}
	// What the audio of its file really holds (trackinfospectrum.go).
	s.trackSpectrum(l.value)
	s.dislikeRows(t)
	if rows := s.automixRows(t); len(rows) > 0 {
		s.infoRows(rows)
	}
	// How many like it on YouTube (trackinfolikes.go).
	if rows := s.likesRows(t); len(rows) > 0 {
		s.infoRows(rows)
	}
	s.streamCopy(l.value.Stream)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if rows := tagRows(l.value); len(rows) > 0 {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(k.sentence(locales.TrackInfoTags())).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight()))).Margin(8, 0, 0)
		s.infoRows(rows)
	}
	s.trackCopies(t, l.value)
}

// trackByline is the artists and the album of t, as "M83 · Hurry Up,
// We're Dreaming".
func trackByline(t media.Track) string {
	parts := []string{}
	if a := names(t.Artists); a != "" {
		parts = append(parts, a)
	}
	if t.Album != nil && t.Album.Name != "" {
		parts = append(parts, t.Album.Name)
	}
	return strings.Join(parts, " · ")
}

// infoRow is a fact of Track info: its label, and its value, which a
// problem shows in the danger colour.
type infoRow struct {
	label, value string
	problem      bool
}

// infoRows shows rows of facts, each label beside its value, which can be
// selected and copied.
func (s *shell) infoRows(rows []infoRow) {
	k := &s.lk
	ui.Column().Style(style.Gap(8)).Children(func() {
		for _, r := range rows {
			ui.Row().Style(style.Gap(16), style.Align(style.Start)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(r.label).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Width(112), style.NoShrink(true))
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				v := ui.Text(r.value).Style(style.FontSize(k.smallSize()), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Selectable()
				if r.problem {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					v.TextColor(k.danger)
				}
			})
		}
	})
}

// trackFacts are the rows of Track info of t: where it comes from, what
// plays it, what its audio is, the file it plays from, what the engine
// plays of it while it plays, and how loud.
func trackFacts(t media.Track, info app.TrackInfo) []infoRow {
	rows := []infoRow{{locales.TrackInfoSource(), sourceLine(t, info), false}}
	if r := info.Recording; r != nil {
		rows = append(rows, infoRow{locales.TrackInfoPlaysAs(), locales.TrackInfoRecording(r.Title, names(r.Artists)), false})
	}
	if a := info.AudioTrack; a != nil {
		rows = append(rows, infoRow{locales.PlayerAudioTrack(), audioTrackName(*a, nil), false})
	}
	switch info.Plays {
	case app.PlaysSpotify, app.PlaysConnect:
		where := locales.TrackInfoPlaysSpotify()
		if info.Plays == app.PlaysConnect {
			where = locales.TrackInfoPlaysConnect()
		}
		rows = append(rows, infoRow{locales.TrackInfoPlays(), where, false},
			infoRow{locales.PlaybackQuality(), locales.TrackInfoQualitySpotify(), false})
		if t.DurationMs > 0 {
			rows = append(rows, infoRow{locales.TrackInfoLength(), clockLength(ms(t.DurationMs)), false})
		}
		return append(rows, infoRow{locales.TrackInfoLoudness(), locales.TrackInfoLoudnessSpotify(), false})
	}
	f, ok := formatOf(info)
	st := info.Stream
	sv := info.Server
	found := sv != nil && sv.Found
	// The stream a plugin's source of music gave (#918).
	pl := info.Plugin
	streamed := pl != nil && pl.Found
	switch {
	case ok:
		rows = append(rows, infoRow{locales.TrackInfoFormat(), formatName(f.Codec, f.Container), false})
	case st != nil:
		rows = append(rows, infoRow{locales.TrackInfoFormat(), formatName(st.Codec, st.Container), false})
	case found && info.File == nil && sv.Format != "":
		rows = append(rows, infoRow{locales.TrackInfoFormat(), strings.ToUpper(sv.Format), false})
	case streamed && info.File == nil && pl.Format != "":
		rows = append(rows, infoRow{locales.TrackInfoFormat(), strings.ToUpper(pl.Format), false})
	case info.File == nil && t.Source == media.SourceSpotify && info.Recording == nil:
		rows = append(rows, infoRow{locales.TrackInfoFormat(), locales.TrackInfoFormatSpotify(), false})
	case info.File == nil:
		rows = append(rows, infoRow{locales.TrackInfoFormat(), locales.TrackInfoFormatStream(), false})
	}
	if found {
		quality := locales.TrackInfoServerOriginal(sv.Name)
		if !sv.Original {
			quality = locales.TrackInfoServerTranscode(sv.Bitrate)
		}
		rows = append(rows, infoRow{locales.PlaybackQuality(), quality, false})
	}
	switch file := info.File; {
	case st != nil && st.Bitrate > 0:
		rows = append(rows, infoRow{locales.TrackInfoBitrate(), locales.TrackInfoBitrateValue(int(st.Bitrate + 0.5)), false})
	case file != nil && file.Bitrate() > 0:
		rows = append(rows, infoRow{locales.TrackInfoBitrate(), locales.TrackInfoBitrateAverage(int(file.Bitrate() + 0.5)), false})
	case found && sv.Original && sv.Bitrate > 0:
		rows = append(rows, infoRow{locales.TrackInfoBitrate(), locales.TrackInfoBitrateValue(sv.Bitrate), false})
	case streamed && pl.Bitrate > 0:
		rows = append(rows, infoRow{locales.TrackInfoBitrate(), locales.TrackInfoBitrateValue(pl.Bitrate), false})
	}
	switch {
	case ok && f.SampleRate > 0:
		rows = append(rows, infoRow{locales.TrackInfoSampleRate(), kilohertz(f.SampleRate), false})
	case found && sv.Original && sv.SampleRate > 0:
		rows = append(rows, infoRow{locales.TrackInfoSampleRate(), kilohertz(sv.SampleRate), false})
	case streamed && pl.SampleRate > 0:
		rows = append(rows, infoRow{locales.TrackInfoSampleRate(), kilohertz(pl.SampleRate), false})
	}
	if ok && f.BitDepth > 0 {
		depth := locales.TrackInfoBitDepth(f.BitDepth)
		if f.Float {
			depth = locales.TrackInfoBitDepthFloat(f.BitDepth)
		}
		rows = append(rows, infoRow{locales.TrackInfoBitDepthLabel(), depth, false})
	}
	if ok && f.Channels > 0 {
		rows = append(rows, infoRow{locales.TrackInfoChannelsLabel(), channelsName(f.Channels), false})
	}
	if length := lengthOf(t, info, f); length != "" {
		rows = append(rows, infoRow{locales.TrackInfoLength(), length, false})
	}
	if file := info.File; file != nil {
		value := file.Path
		if file.Problem != "" {
			value = locales.TrackInfoFileProblem(file.Path, file.Problem)
		}
		rows = append(rows, infoRow{fileLabel(file.Kind), value, file.Problem != ""})
		if file.Size > 0 {
			rows = append(rows, infoRow{locales.CacheSettingsSize(), byteSize(file.Size), false})
		}
	} else if st != nil && st.Size > 0 {
		rows = append(rows, infoRow{locales.CacheSettingsSize(), byteSize(st.Size), false})
	}
	rows = append(rows, streamRows(st)...)
	if info.Playing {
		rows = append(rows, infoRow{locales.TrackInfoPlaying(), playingLine(info), false})
		if line := exclusiveLine(info); line != "" {
			rows = append(rows, infoRow{locales.OutputDevice(), line, false})
		}
	}
	return append(rows, infoRow{locales.TrackInfoLoudness(), loudnessLine(t, info), false})
}

// formatOf is what a track's audio is: what the engine plays of the track
// playing, once it opened it, else what its file holds.
func formatOf(info app.TrackInfo) (audio.Format, bool) { return app.FormatOf(info) }

// sourceLine tells where t comes from: its service, and whether it plays
// from its download, or this computer, or the user's music server.
func sourceLine(t media.Track, info app.TrackInfo) string {
	if t.Source == media.SourceFile {
		if onPhone {
			return locales.TrackInfoFileSourceDevice()
		}
		return locales.TrackInfoFileSource()
	}
	if sv := info.Server; sv != nil {
		return locales.ServerSettingsAt(sv.Name, sv.Host)
	}
	if p := info.Plugin; p != nil {
		return locales.LyricsSourcePluginName(p.Source, p.Plugin)
	}
	line := sourceName(t.Source)
	if f := info.File; f != nil && f.Kind == app.FileDownload {
		line = locales.TrackInfoDownloaded(line)
	}
	return line
}

// formatName names a codec in its kind of file, as "Opus in WebM", or
// "FLAC" alone, which is both.
func formatName(codec, container string) string { return app.FormatName(codec, container) }

// kilohertz writes a sample rate as "44.1 kHz".
func kilohertz(hz int) string {
	return locales.FormatKilohertz(strconv.FormatFloat(float64(hz)/1000, 'f', -1, 64))
}

// channelsName names a count of channels: "Mono", "Stereo", "5.1
// surround", or "4 channels".
func channelsName(n int) string {
	switch n {
	case 1:
		return locales.TrackInfoMono()
	case 2:
		return locales.TrackInfoStereo()
	case 6:
		return locales.TrackInfoSurround()
	}
	return locales.TrackInfoChannels(n)
}

// lengthOf is how long t plays: as its audio tells, else its stream, else
// its service; "Live" for a live stream.
func lengthOf(t media.Track, info app.TrackInfo, f audio.Format) string {
	switch st := info.Stream; {
	case st != nil && st.Live:
		return locales.TrackInfoLive()
	case f.Duration > 0:
		return clockLength(f.Duration)
	case st != nil && st.Duration > 0:
		return clockLength(st.Duration)
	case t.DurationMs > 0:
		return clockLength(ms(t.DurationMs))
	}
	return ""
}

// fileLabel labels the file a track plays from, of its kind.
func fileLabel(kind app.FileKind) string {
	switch kind {
	case app.FileDownload:
		return locales.TrackInfoDownload()
	case app.FileCache:
		return locales.TrackInfoOfflineCopy()
	case app.FileOwn:
		return locales.TrackInfoOwnFile()
	}
	return locales.TrackInfoFile()
}

// playingLine tells what MixMusic's audio engine plays of the track
// playing, and from where, once it opened it.
func playingLine(info app.TrackInfo) string {
	e := info.Engine
	if e == nil || !e.Ready {
		return locales.TrackInfoEngineOpening()
	}
	how := locales.TrackInfoEngineStreamed()
	switch f := info.File; {
	case f != nil && (f.Kind == app.FileMusic || f.Kind == app.FileOwn):
		how = locales.TrackInfoEngineFile()
	case f != nil && f.Kind == app.FileDownload:
		how = locales.TrackInfoEngineDownload()
	case f != nil && f.Kind == app.FileCache:
		how = locales.TrackInfoEngineCache()
	case info.Stream != nil && info.Stream.Live:
		how = locales.TrackInfoEngineLive()
	}
	if info.Surround {
		how = locales.TrackInfoEngineSurround(how)
	}
	line := locales.TrackInfoEngineLine(how)
	// The engine plays at Rate, or, while exclusive mode is on, at the
	// rate the output plays the track at (#657).
	plays := audio.Rate
	if e.Rate > 0 {
		plays = e.Rate
	}
	if r := e.Format.SampleRate; r > 0 && r != plays {
		line = locales.TrackInfoEngineConverted(line, kilohertz(plays))
	}
	return line
}

// loudnessLine tells how loud t plays: as YouTube measured it, or a file
// on this computer is (#923), and what Even loudness and Volume levelling
// make of it: how far Even loudness turns it down, or up (#656).
func loudnessLine(t media.Track, info app.TrackInfo) string {
	line, file := fileLoudnessLine(t, info)
	switch {
	case file:
	case info.Measured && !info.EvenLoudness:
		line = locales.TrackInfoMeasuredOff(lkfs(info.LKFS))
	case info.Measured && info.Trim < -0.05:
		line = locales.TrackInfoMeasuredTurnDown(lkfs(info.LKFS), strconv.FormatFloat(-info.Trim, 'f', 1, 64))
	case info.Measured && info.Trim > 0.05:
		line = locales.TrackInfoMeasuredTurnUp(lkfs(info.LKFS), strconv.FormatFloat(info.Trim, 'f', 1, 64))
	case info.Measured:
		line = locales.TrackInfoMeasuredLeave(lkfs(info.LKFS), lkfs(info.LoudnessLevel))
	default:
		line = locales.TrackInfoNoMeasure()
	}
	if info.Levelling {
		line = locales.TrackInfoLevelling(line)
	}
	return line
}

// lkfs writes a loudness as "−9.2 LKFS", with a minus sign.
func lkfs(v float64) string {
	return strings.Replace(strconv.FormatFloat(v, 'f', 1, 64), "-", "−", 1) + " LKFS"
}

// tagRows are the rows of the tags of a file on this computer: those it
// has.
func tagRows(info app.TrackInfo) []infoRow {
	f := info.File
	if f == nil || f.Tags == nil {
		return nil
	}
	tg := f.Tags
	var rows []infoRow
	add := func(label, value string) {
		if value != "" {
			rows = append(rows, infoRow{label, value, false})
		}
	}
	number := func(n int) string {
		if n <= 0 {
			return ""
		}
		return strconv.Itoa(n)
	}
	add(locales.TrackInfoTagTitle(), tg.Title)
	add(locales.TrackInfoTagArtist(), strings.Join(tg.Artists, ", "))
	add(locales.TrackInfoTagAlbum(), tg.Album)
	add(locales.TrackInfoTagAlbumArtist(), strings.Join(tg.AlbumArtists, ", "))
	add(locales.TrackInfoTagTrack(), number(tg.Track))
	add(locales.TrackInfoTagDisc(), number(tg.Disc))
	add(locales.TrackInfoTagYear(), number(tg.Year))
	return rows
}
