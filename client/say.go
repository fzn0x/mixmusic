package main

// What the user's screen reader says (#1612, internal/app/say.go): the commands
// Say what's playing and Say this line of the lyrics, and, in Settings ›
// Playback › Screen reader, Read each new track, on at first, and Read the lyrics
// as they're sung, off at first, as speech covers the music.

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("playback", 62, (*shell).screenReaderSettings) }

// readerWords find the rows by the names of screen readers, in the search of the
// settings.
const readerWords = "screen reader speak speech voice aloud announce accessibility blind narrator nvda jaws voiceover orca talkback"

// screenReaderSettings choose what the screen reader says as the music goes on.
func (s *shell) screenReaderSettings() {
	s.group(locales.SayGroup(), func() {
		s.row(locales.SayTracksTitle(), locales.SayTracksAbout(), func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.ReadTracks }, locales.SayTracksTitle()).Key("read-tracks")
		}, readerWords)
		s.row(locales.SayLyricsTitle(), locales.SayLyricsAbout(), func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.ReadLyrics }, locales.SayLyricsTitle()).Key("read-lyrics")
		}, readerWords)
	})
}

// sayCommands are the commands that have the screen reader say something.
func (s *shell) sayCommands() []command {
	return []command{
		{"player.sayPlaying", locales.CmdSayPlaying(), "", locales.CmdGroupPlayback(), func() { s.say(s.a.PlayingSaid()) }},
		// The lyrics may have to be looked up.
		{"player.sayLine", locales.CmdSayLine(), "", locales.CmdGroupPlayback(), func() { go func() { s.say(s.a.LineSaid()) }() }},
	}
}

// say has the screen reader say text through the window, from any goroutine.
func (s *shell) say(text string) {
	s.update(func() {
		if s.ctx != nil {
			s.ctx.Announce(text)
		}
	})
}

// followSay has the window say what the app tells, while it is in front: the
// windows that playingInFront counts, so that no notification tells it too.
func (s *shell) followSay() {
	if s.win != nil {
		ui.OnCleanup(s.a.OnSay(s.win, s.say))
	}
}
