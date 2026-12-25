package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// TestQualityMarks gives each quality its icons and words: the wave and
// "Lossless" beside the codec, FLAC's as its logo writes it, the symbol of Opus,
// levels for the other codecs that leave some of the sound out, and none of
// anything while nothing is known.
func TestQualityMarks(t *testing.T) {
	for _, test := range []struct {
		q    app.AudioQuality
		want string
	}{
		{app.AudioQuality{}, ""},
		{app.AudioQuality{From: app.FromStream, Codec: "Opus", Bitrate: 131, SampleRate: 48000, Channels: 2, YouTube: true}, "opus:Opus"},
		{app.AudioQuality{Codec: "MP3", Bitrate: 320, SampleRate: 44100, Channels: 2}, "bars:MP3"},
		{app.AudioQuality{Codec: "FLAC", Container: "FLAC", SampleRate: 44100, BitDepth: 16, Channels: 2}, "wave:Lossless flac:"},
		{app.AudioQuality{Codec: "FLAC", Container: "FLAC", SampleRate: 96000, BitDepth: 24, Channels: 2}, "wave:Lossless 24/96 flac:"},
		{app.AudioQuality{Codec: "ALAC", Container: "MP4", SampleRate: 44100, BitDepth: 16, Channels: 2}, "wave:Lossless :ALAC"},
		{app.AudioQuality{Codec: "PCM", Container: "WAV", SampleRate: 44100, BitDepth: 16, Channels: 2}, "wave:Lossless :WAV"},
		{app.AudioQuality{Codec: "FLAC", SampleRate: 48000, BitDepth: 24, Channels: 6}, "surround:5.1 flac:"},
		{app.AudioQuality{Codec: "E-AC-3", Bitrate: 384, Channels: 6}, "surround:5.1 :E-AC-3"},
		{app.AudioQuality{From: app.FromSpotify, Tier: app.TierLossless}, "wave:Lossless"},
		{app.AudioQuality{From: app.FromSpotify}, ":Spotify"},
		{app.AudioQuality{Codec: "FLAC", Device: "Kitchen"}, "cast:On Kitchen"},
	} {
		var got []string
		for _, m := range qualityMarks(test.q) {
			if m.icon != "" && badgeIcons[m.icon] == nil {
				t.Errorf("%+v has a badge with %q, which is no icon", test.q, m.icon)
			}
			got = append(got, m.icon+":"+m.word)
		}
		if got := strings.Join(got, " "); got != test.want {
			t.Errorf("%+v shows as %q, not %q", test.q, got, test.want)
		}
	}
}

// TestQualityNumbers words the card of the badges: the bitrate, over what else
// is known, or all of it where no bitrate is.
func TestQualityNumbers(t *testing.T) {
	for _, test := range []struct {
		q          app.AudioQuality
		head, rest string
	}{
		{app.AudioQuality{Codec: "Opus", Bitrate: 151, SampleRate: 48000, Channels: 2}, "151 kbit/s", "Opus, 48 kHz, stereo"},
		{app.AudioQuality{Codec: "FLAC", Container: "FLAC", SampleRate: 96000, BitDepth: 24, Channels: 2, Bitrate: 2841, Average: true}, "About 2841 kbit/s, on average", "FLAC, 24-bit, 96 kHz"},
		{app.AudioQuality{Codec: "FLAC", Container: "FLAC", SampleRate: 44100, BitDepth: 16, Channels: 2}, "FLAC, 16-bit, 44.1 kHz", ""},
		// The most a music server was asked for, not what it sent.
		{app.AudioQuality{Codec: "MP3", Bitrate: 320, AtMost: true, SampleRate: 44100, Channels: 2}, app.AudioQuality{Codec: "MP3", Bitrate: 320, AtMost: true, SampleRate: 44100, Channels: 2}.Long(), ""},
	} {
		if head, rest := qualityNumbers(test.q); head != test.head || rest != test.rest {
			t.Errorf("%+v has %q over %q, not %q over %q", test.q, head, rest, test.head, test.rest)
		}
	}
}

// playsAt has the shell's track play at the quality q.
func playsAt(t *testing.T, s *shell, q app.AudioQuality) {
	t.Helper()
	was := nowQuality
	t.Cleanup(func() { nowQuality = was })
	nowQuality = func(s *shell) (app.AudioQuality, string) {
		cur, _ := s.st.Current()
		return q, cur.Track.ID
	}
	s.qualityVer.Set(s.qualityVer.Peek() + 1)
}

var opusQuality = app.AudioQuality{Codec: "Opus", Bitrate: 151, SampleRate: 48000, Channels: 2, YouTube: true}

// opusLabel is what a screen reader reads of its badges.
const opusLabel = "151 kbit/s, Opus, 48 kHz, stereo"

// TestBadgesTellTheBitrate brings up the card with the bitrate as the pointer
// rests on the badges of the full-screen lyrics and of the full-screen player,
// and takes it away as it leaves, and with the player's controls.
func TestBadgesTellTheBitrate(t *testing.T) {
	const bitrate, rest = "151 kbit/s", "Opus, 48 kHz, stereo"
	card := func(tt *ui.Tester) bool {
		return slices.Contains(tt.Texts(), bitrate) && slices.Contains(tt.Texts(), rest)
	}
	for name, open := range map[string]func(s *shell){
		"the full-screen lyrics": (*shell).toggleStage,
		"the full-screen player": (*shell).toggleFullPlayer,
	} {
		t.Run(name, func(t *testing.T) {
			s, tt := stageOn(t, stageSong, time.Second, false)
			s.toggleStage() // stageOn opened the lyrics
			playsAt(t, s, opusQuality)
			open(s)
			frames(s, tt)
			badge, ok := tt.Find(opusLabel)
			if !ok {
				t.Fatalf("no badges: %q", tt.Texts())
			}
			if card(tt) {
				t.Error("the card shows with no pointer on the badges")
			}
			tt.MoveTo(pt(badge.X+badge.W/2, badge.Y+badge.H/2))
			tt.Advance(100 * time.Millisecond)
			if !card(tt) {
				t.Errorf("under the pointer, no card with %q and %q: %q", bitrate, rest, tt.Texts())
			}
			tt.MoveTo(pt(badge.X+badge.W/2, badge.Y+badge.H+200))
			tt.Advance(100 * time.Millisecond)
			if card(tt) {
				t.Error("the card stays as the pointer leaves the badges")
			}
			if name != "the full-screen player" {
				return
			}
			tt.MoveTo(pt(badge.X+badge.W/2, badge.Y+badge.H/2))
			tt.Advance(100 * time.Millisecond)
			if !card(tt) {
				t.Error("no card as the pointer comes back")
			}
			tt.Advance(fullIdle + time.Second)
			if card(tt) {
				t.Error("the card stays as the player's controls go")
			}
		})
	}
}

// TestPhoneBadgesTellTheBitrate brings up the card with a tap on a phone, which
// has no pointer to rest, and takes it away with one elsewhere.
func TestPhoneBadgesTellTheBitrate(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s, tt := stageOn(t, stageSong, time.Second, false)
	tt.Resize(390, 844)
	playsAt(t, s, opusQuality)
	frames(s, tt)
	card := func() bool { return slices.Contains(tt.Texts(), "151 kbit/s") }
	badge, ok := tt.Find(opusLabel)
	if !ok || badge.W > 100 || card() {
		t.Fatalf("the badges are at %v, %v, the card %v", badge, ok, card())
	}
	tt.ClickAt(pt(badge.X+badge.W/2, badge.Y+badge.H/2))
	frames(s, tt)
	if !card() {
		t.Errorf("a tap on the badges brings up no card: %q", tt.Texts())
	}
	// The tap that takes it away is on a line of the lyrics, which plays from
	// there else.
	line, ok := tt.Find(stageSong[3].Text)
	if !ok || line.Y > 844 {
		t.Fatalf("the line to tap is at %v, %v", line, ok)
	}
	at := s.p.State().Position
	tt.ClickAt(pt(line.X+line.W/2, line.Y+line.H/2))
	time.Sleep(50 * time.Millisecond)
	frames(s, tt)
	if card() {
		t.Error("the card stays after a tap elsewhere")
	}
	if now := s.p.State().Position; now > at+3*time.Second {
		t.Errorf("the tap that takes the card away plays from %v, not %v", now, at)
	}
}

// TestLosslessBadgesReadTheBitrate reads the average bitrate of a lossless file
// to a screen reader too, as its card shows it.
func TestLosslessBadgesReadTheBitrate(t *testing.T) {
	s, tt := stageOn(t, stageSong, time.Second, false)
	playsAt(t, s, app.AudioQuality{Codec: "FLAC", Container: "FLAC", SampleRate: 192000, BitDepth: 24, Channels: 2, Bitrate: 5123, Average: true})
	frames(s, tt)
	if want := "About 5123 kbit/s, on average, FLAC, 24-bit, 192 kHz"; !slices.ContainsFunc(tt.AccessAll(), func(a ui.AccessInfo) bool { return a.Name == want }) {
		t.Errorf("no badges read %q", want)
	}
}

// TestBadgesMoveNoControls has the buttons of the full-screen player, and of the
// player on the full-screen lyrics, stay where they are as the badges come.
func TestBadgesMoveNoControls(t *testing.T) {
	for name, c := range map[string]struct {
		open func(s *shell)
		next string
	}{
		"the full-screen lyrics": {(*shell).toggleStage, locales.CmdPlayerNext()},
		"the full-screen player": {(*shell).toggleFullPlayer, locales.PlayerNext()},
	} {
		s, tt := stageOn(t, stageSong, time.Second, false)
		s.toggleStage() // stageOn opened the lyrics
		playsAt(t, s, app.AudioQuality{})
		c.open(s)
		frames(s, tt)
		next := func() ui.Rect {
			for _, a := range tt.AccessAll() {
				if a.Name == c.next && !a.Offscreen && a.Bounds.W > 0 {
					return a.Bounds
				}
			}
			t.Fatalf("%s: no next button: %q", name, tt.Texts())
			return ui.Rect{}
		}
		before := next()
		playsAt(t, s, opusQuality)
		frames(s, tt)
		if _, ok := tt.Find(opusLabel); !ok {
			t.Fatalf("%s: no badges", name)
		}
		if after := next(); max(after.Y-before.Y, before.Y-after.Y, after.X-before.X, before.X-after.X) > 0.01 {
			t.Errorf("%s: the next button goes from %v to %v as the badges come", name, before, after)
		}
	}
}

// spotifyPlays is testPlayer whose Spotify tracks play on Spotify: their
// quality is known at once, and that of the others isn't, as no engine opens
// their audio.
type spotifyPlays struct{ testPlayer }

func (p spotifyPlays) Prepare(ctx context.Context, t media.Track) (player.Source, error) {
	src, err := p.testPlayer.Prepare(ctx, t)
	if t.Source == media.SourceSpotify {
		src.Mode, src.URL = player.ModeConnect, ""
	}
	return src, err
}

// TestStageQualityFollowsTheTrack shows the badges under the artist, and
// takes them away, and the room it had, as a track plays whose quality
// isn't known.
func TestStageQualityFollowsTheTrack(t *testing.T) {
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return spotifyPlays{testPlayer{a: a}} }, player.Saved{})
	s.a.FollowQuality(s.p)
	tracks := slices.Clone(testTracks[1:3])
	for _, tr := range tracks {
		s.loads["lyrics:"+tr.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: "en", Lines: stageSong}}
	}
	s.panel.Set("")
	s.p.PlayTracks(tracks, 0)
	s.settle(t, func(st player.State) bool { return st.Index == 0 && !st.Loading })
	tt := testerOf(t, s, 1280, 820)
	s.toggleStage()
	all := app.AudioQuality{From: app.FromSpotify}.Long()
	shows := func(want bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			drain(s)
			tt.Frame()
			if _, ok := tt.Find(all); ok == want {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("the quality shows %v, not %v: %q", !want, want, tt.Texts())
			}
		}
	}
	shows(true)
	s.p.PlayAt(1)
	s.settle(t, func(st player.State) bool { return st.Index == 1 && !st.Loading })
	shows(false)
	s.p.PlayAt(0)
	s.settle(t, func(st player.State) bool { return st.Index == 0 && !st.Loading })
	shows(true)
}
