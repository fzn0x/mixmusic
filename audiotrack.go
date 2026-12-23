package main

// Audio tracks (#663): a video may have several, its original audio, dubs,
// some made by YouTube itself, and audio descriptions. Audio language, in
// Settings › Playback › Sound, chooses the one each plays in: Original, as
// at first, or a language, whatever the track's region. The Audio track
// button by the player, and the menu of the track that plays, choose
// another for the video that plays, which plays it from where it is: they
// show while it has more than one track, once YouTube told them.

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 51, (*shell).audioLanguageRow) }

// audioLanguageRow chooses the language of the audio track of the videos
// that have several: Original, as at first, then the languages of
// audioLanguages, by name.
func (s *shell) audioLanguageRow() {
	title := locales.AudioLanguageTitle()
	codes, labels := audioLanguages()
	chosen := labels[0]
	if i := slices.Index(codes, s.set.AudioLanguage); i > 0 {
		chosen = labels[i]
	}
	s.row(title, locales.AudioLanguageDescription(), func() {
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(260)).Label(title).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 {
				s.set.AudioLanguage = codes[i]
				s.save()
			}
		}
	}, "audio track", "dub", "dubbed", "dubbing", "language", "original", "audio description")
}

// audioLanguages returns the codes and the names of the choices of Audio
// language, in the language shown: "" for Original, first, then the
// languages Translate lyrics names of an ISO 639-1 code, of two letters,
// and Chinese in its traditional script, a track of its own on YouTube, in
// that list's order.
func audioLanguages() (codes, labels []string) {
	codes, labels = []string{""}, []string{locales.AudioTrackOriginal()}
	for _, l := range translateLanguages {
		if len(l.code) == 2 || l.code == "zh-Hant" {
			codes, labels = append(codes, l.code), append(labels, l.name())
		}
	}
	return codes, labels
}

// audioTracksOf returns the audio tracks of the video the player plays,
// when it has more than one, as its Source tells them.
func audioTracksOf(st player.State) []player.AudioTrack {
	src := st.Source
	if src == nil || src.Mode != player.ModeStream || src.Live || len(src.AudioTracks) < 2 {
		return nil
	}
	return src.AudioTracks
}

// audioTrackButton chooses the audio track of the video that plays, of
// one that has several: a menu of them, the one that plays checked, as
// the Audio track submenu of its track's menu.
func (s *shell) audioTrackButton() {
	label := locales.PlayerAudioTrack()
	s.iconButton("audio-track", "language", label, false, 18).Menu(func(m *ui.Menu) {
		s.audioTrackChoices(m)
	})
}

// audioTrackItems are the audio tracks of t, while it's the track that
// plays and its video has several, in its menu: a submenu of them.
func (s *shell) audioTrackItems(m *ui.Menu, t media.Track) {
	cur, ok := s.st.Current()
	if !ok || cur.Track.ID != t.ID || audioTracksOf(s.st) == nil {
		return
	}
	m.Submenu(locales.PlayerAudioTrack(), s.audioTrackChoices)
}

// audioTrackChoices are the audio tracks of the video that plays, by name,
// the one that plays checked: one chosen plays from where the track is.
func (s *shell) audioTrackChoices(m *ui.Menu) {
	tracks := audioTracksOf(s.st)
	if tracks == nil {
		return
	}
	playing := s.st.Source.AudioTrack
	for _, t := range tracks {
		m.Item(audioTrackName(t, tracks)).Radio(t.ID == playing).OnClick(func() {
			s.p.SetAudioTrack(t)
		})
	}
}

// audioTrackName names an audio track of a video, as the Audio track menu
// and Track info show it: its language, in the language shown, and what it
// is, as "Spanish (Dubbed)". Of tracks, the video's, two of one name, as
// Portuguese and Portuguese of Brazil, are told apart by their codes.
func audioTrackName(t player.AudioTrack, tracks []player.AudioTrack) string {
	name := audioTrackLanguage(t)
	for _, o := range tracks {
		if trackLanguage(o) != trackLanguage(t) && audioTrackLanguage(o) == name {
			name += " " + trackLanguage(t)
			break
		}
	}
	return locales.AudioTrackName(name, audioTrackKind(t.Kind))
}

// trackLanguage is the code of the language of an audio track: its ID,
// without the mark of an audio description.
func trackLanguage(t player.AudioTrack) string {
	return stream.AudioTrack{ID: t.ID}.Language()
}

// audioTrackLanguage is the name of the language of an audio track, in the
// language shown, as Translate lyrics names it, of the code YouTube gives
// it or the one of ISO 639-1 in its place; else YouTube's own name of it,
// in English.
func audioTrackLanguage(t player.AudioTrack) string {
	code := trackLanguage(t)
	if name := captionLanguageName(code, ""); name != code {
		return name
	}
	base := stream.BaseLanguage(code)
	if name := captionLanguageName(base, ""); name != base {
		return name
	}
	if t.Name != "" {
		return strings.TrimSpace(strings.TrimSuffix(t.Name, " original"))
	}
	return code
}

// audioTrackKind names what an audio track is: Original, Dubbed,
// Auto-dubbed or Audio description.
func audioTrackKind(kind string) string {
	switch kind {
	case player.TrackOriginal:
		return locales.AudioTrackOriginal()
	case player.TrackAutoDubbed:
		return locales.AudioTrackAutoDubbed()
	case player.TrackDescription:
		return locales.AudioTrackDescription()
	}
	return locales.AudioTrackDubbed()
}
