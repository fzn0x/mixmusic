package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/soloist"
	"github.com/fzn0x/mixmusic/internal/volume"
	"github.com/fzn0x/mixmusic/locales"
)

// hereLoad is how long the page of MixMusic's own Spotify device may take
// to load.
const hereLoad = 20 * time.Second

// hereSounds is how long a track that MixMusic's own Spotify device took
// may load before the player has it play all the same.
const hereSounds = 10 * time.Second

// spotifyPlaysHere tells whether MixMusic plays Spotify itself here.
var spotifyPlaysHere = playsSpotifyOn(runtime.GOOS)

// SpotifyPlaysHere tells whether MixMusic plays Spotify itself on this
// system, for the settings to offer it.
func SpotifyPlaysHere() bool { return spotifyPlaysHere }

// playsSpotifyOn tells whether MixMusic plays Spotify itself on goos: where
// its webview decrypts Spotify's audio, WebView2 with Widevine on Windows,
// WKWebView with FairPlay on macOS. WebKitGTK has no EME (#295).
func playsSpotifyOn(goos string) bool { return goos == "windows" || goos == "darwin" }

// EffectiveSpotifyPlayback is the choice that takes effect: where MixMusic
// can't play Spotify itself, "In MixMusic" falls back to YouTube Music
// (player/playback.go), as a settings file from Windows or macOS still says
// "here" on Linux.
func EffectiveSpotifyPlayback(mode settings.SpotifyPlayback) settings.SpotifyPlayback {
	return effectiveSpotifyPlayback(spotifyPlaysHere, mode)
}

func effectiveSpotifyPlayback(playsHere bool, mode settings.SpotifyPlayback) settings.SpotifyPlayback {
	if mode == settings.SpotifyPlaybackHere && !playsHere || mode == settings.SpotifyPlaybackSoloist && !soloistRunsHere() {
		return settings.SpotifyPlaybackMatch
	}
	return mode
}

// soloistRunsHere tells whether Spotify has Soloist for this computer
// (soloist.Manager), not for phones and tablets. "In MixMusic through
// Spotify Soloist" plays from YouTube Music elsewhere, as a settings file
// from another computer may say (soloistOr). A variable for tests.
var soloistRunsHere = func() bool { return soloist.BuildHere(onPhone) }

// soloistOr is mode, or From YouTube Music where mode is "In MixMusic
// through Spotify Soloist" and Spotify has no Soloist for this computer.
func soloistOr(mode settings.SpotifyPlayback) settings.SpotifyPlayback {
	if mode == settings.SpotifyPlaybackSoloist && !soloistRunsHere() {
		return settings.SpotifyPlaybackMatch
	}
	return mode
}

// SoloistRunsHere tells whether Spotify has Soloist for this computer, for
// the settings to offer its way to play Spotify tracks.
func SoloistRunsHere() bool { return soloistRunsHere() }

// soloistRuns tells whether Soloist runs on this computer.
func (a *App) soloistRuns() bool { return soloistRunsHere() }

// herePage is how the page of the device runs on goos. On macOS the page
// of a hidden window is hidden, and WebKit slows its timers to once a
// second, which Spotify's player runs on: it keeps running there. WebView2
// keeps the page of a hidden window running, and its option is the whole
// browser's, which the first page sets.
func herePage(goos string) mygo.PageOptions {
	if goos == "darwin" {
		return mygo.PageOptions{BackgroundThrottling: mygo.ThrottlingOff}
	}
	return mygo.PageOptions{}
}

// spotifyHere is MixMusic's own Spotify device for the native interface:
// Spotify's Web Playback SDK, which plays Spotify's protected audio, in the
// page of a hidden window, public/spotify.html, as the web interface played
// it in its own page. Tracks play on it through the Web API, as on Spotify
// Connect, and the player follows it by asking the page. The window opens
// at the first Spotify track that plays in MixMusic, and closes when the
// sign-in or the settings change, or, on Windows, half an hour after the
// last Spotify track: a WebView2 takes memory, and its page rests while
// the device plays nothing (spotifyrest.go).
//
// mu is never held while a window is made or closed: both wait for the
// main thread, which takes mu as a window closes (closed), and as the main
// window closes (close).
type spotifyHere struct {
	a *App

	mu sync.Mutex
	// win is the window, and loaded is closed once its page is ready.
	win    hereWindow
	loaded chan struct{}
	// opening is closed once the window being opened is made, and shut
	// set when close ran meanwhile: that window closes at once.
	opening chan struct{}
	shut    bool
	// idled is the window closeIdle closed last: a play that took its page
	// as it closed opens another. closes counts the times close ran: a play
	// from before it opens none.
	idled  hereWindow
	closes uint64

	// newWin makes the window, and loads tells once its page is ready, or
	// false once it didn't get ready within hereLoad: mygo's, unless tests
	// replace them.
	newWin func() hereWindow
	loads  func(win hereWindow) bool

	rest pageRest
}

// hereWindow is what the device needs of its window: *mygo.Window's.
type hereWindow interface {
	Page() *mygo.Page
	OnClosed(fn func()) (off func())
	Close()
}

// hereTook runs as a play took the window whose page it waits for, and
// hereUses as it is about to use the page: variables for tests.
var hereTook, hereUses = func() {}, func() {}

// page returns the page of the device, opening its window if need be.
func (h *spotifyHere) page(ctx context.Context) (*mygo.Page, error) {
	if err := needWebView(webViewSpotify); err != nil {
		return nil, err
	}
	h.rest.closes(h.closeIdle)
	ctx, cancel := context.WithTimeout(ctx, hereLoad)
	defer cancel()
	h.mu.Lock()
	closes := h.closes
	h.mu.Unlock()
	for {
		page, again, err := h.opened(ctx, closes)
		if !again {
			return page, err
		}
		// Its window closed idle as the track came: another opens.
	}
}

// notLoaded is the error of a page that isn't there to play.
func notLoaded() error {
	return worded("MixMusic's Spotify player didn't load", locales.SpotifyHereNotLoaded(), nil)
}

// opened returns the page of the device, opening its window if need be, or
// tells to open another, as the window closed idle as its page was taken.
// A play that began before close ran, as the sign-in or the settings
// changed or the main window closed, of closes, opens no window.
func (h *spotifyHere) opened(ctx context.Context, closes uint64) (page *mygo.Page, again bool, err error) {
	h.mu.Lock()
	for h.win == nil && h.opening != nil {
		opening := h.opening
		h.mu.Unlock()
		select {
		case <-opening:
		case <-ctx.Done():
			return nil, false, notLoaded()
		}
		h.mu.Lock()
	}
	// A play that went away opens no window.
	if ctx.Err() != nil || h.closes != closes || h.win == nil && !h.openWin() {
		h.mu.Unlock()
		return nil, false, notLoaded()
	}
	win, loaded := h.win, h.loaded
	h.mu.Unlock()
	hereTook()
	select {
	case <-loaded:
	case <-ctx.Done():
		return nil, false, notLoaded()
	}
	// The play uses the page before it checks that the window is still
	// there: an idle close after the use keeps it (closeIdle).
	for used := false; ; used = true {
		h.mu.Lock()
		// A retry from before close opens nothing: opened checks closes.
		ours, idled := h.win == win, h.idled == win
		h.mu.Unlock()
		switch {
		case ours && used:
			return page, false, nil
		case ours:
			hereUses()
			page = win.Page()
			h.rest.use(page, usePlay)
		case idled:
			return nil, true, nil
		default:
			// It closed as the sign-in or the settings changed, or its
			// page didn't load.
			return nil, false, notLoaded()
		}
	}
}

// openWin opens the window, with h.mu held, which it releases as the window
// is made, and tells whether it's there: close may have run meanwhile.
func (h *spotifyHere) openWin() bool {
	opening := make(chan struct{})
	h.opening, h.shut = opening, false
	h.mu.Unlock()
	win := h.makeWin()
	win.OnClosed(func() { h.closed(win) })
	h.mu.Lock()
	h.opening = nil
	close(opening)
	if h.shut {
		h.shut = false
		h.mu.Unlock()
		win.Close()
		h.mu.Lock()
		return false
	}
	loaded := make(chan struct{})
	h.win, h.loaded = win, loaded
	go h.waitLoaded(win, loaded)
	return true
}

// makeWin makes the window.
func (h *spotifyHere) makeWin() hereWindow {
	if h.newWin != nil {
		return h.newWin()
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:       "MixMusic's Spotify player",
		Width:       320,
		Height:      240,
		Hidden:      true,
		SkipTaskbar: true,
		URL:         "/spotify.html",
		Page:        herePage(runtime.GOOS),
	})
	h.a.answerProxySignIn(win)
	return win
}

// waitLoaded closes loaded once the page of win defines its device, and
// has the page rest from then on, as the play that opened it may have gone
// meanwhile. A page that doesn't get ready closes: the next track opens
// another.
func (h *spotifyHere) waitLoaded(win hereWindow, loaded chan struct{}) {
	loads := h.loads
	if loads == nil {
		loads = func(win hereWindow) bool {
			// Each ask has its time: a page that never answers, as one
			// whose web view didn't start, tells nothing.
			ctx, cancel := context.WithTimeout(context.Background(), hereLoad)
			defer cancel()
			for ctx.Err() == nil && h.holds(win) {
				if ok, _ := eval[bool](ctx, win.Page(), "return typeof mm === 'object'"); ok {
					return true
				}
				select {
				case <-time.After(100 * time.Millisecond):
				case <-ctx.Done():
				}
			}
			return false
		}
	}
	if !loads(win) {
		// A window closed meanwhile is gone already.
		ours := h.holds(win)
		if ours {
			log.Printf("mixmusic: Spotify's player didn't load")
			h.closed(win)
		}
		close(loaded)
		if ours {
			win.Close()
		}
		return
	}
	h.mu.Lock()
	ours := h.win == win
	h.mu.Unlock()
	if ours {
		h.rest.use(win.Page(), usePlay)
	}
	close(loaded)
}

// holds tells whether win is the device's window.
func (h *spotifyHere) holds(win hereWindow) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.win == win
}

// closed forgets win, as it closed, if it's the device's.
func (h *spotifyHere) closed(win hereWindow) {
	h.mu.Lock()
	ours := h.win == win
	if ours {
		h.win, h.loaded = nil, nil
	}
	h.mu.Unlock()
	if ours {
		h.rest.forget()
	}
}

// open returns the page of the device for a command, or an ask of what it
// plays (useAsk), or nil while it isn't open: a device that never played is
// paused, as is one whose page sleeps.
func (h *spotifyHere) open(use hereUse) *mygo.Page {
	page := h.ready()
	if page == nil || !h.rest.use(page, use) {
		return nil
	}
	return page
}

// ready returns the page of the device once it's loaded, or nil.
func (h *spotifyHere) ready() *mygo.Page {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.win == nil {
		return nil
	}
	select {
	case <-h.loaded:
		return h.win.Page()
	default:
		return nil
	}
}

// closeIdle closes the window of the page asleep, unless the device used it
// since uses: checked with the window taken, so that a play either comes
// first and keeps it, or finds it gone (page).
func (h *spotifyHere) closeIdle(uses uint64) {
	h.mu.Lock()
	win := h.win
	if win == nil || !h.rest.unused(uses) {
		h.mu.Unlock()
		return
	}
	h.win, h.loaded, h.idled = nil, nil, win
	h.mu.Unlock()
	h.rest.forget()
	win.Close()
}

// close closes the window, or the one opening: MixMusic leaves the user's
// Spotify devices.
func (h *spotifyHere) close() {
	h.mu.Lock()
	win := h.win
	h.win, h.loaded = nil, nil
	h.shut = h.opening != nil
	h.closes++
	h.mu.Unlock()
	h.rest.forget()
	if win != nil {
		win.Close()
	}
}

// eval runs code in the page and decodes what it returns; what it throws
// is the page's own error, as it words it, of the problem it names
// (pageError).
func eval[T any](ctx context.Context, page interface {
	EvalContext(ctx context.Context, code string) (any, error)
}, code string) (T, error) {
	var out T
	v, err := page.EvalContext(ctx, code)
	if err != nil {
		var evalErr *mygo.EvalError
		if errors.As(err, &evalErr) {
			return out, pageError(strings.TrimPrefix(evalErr.Message, "Error: "))
		}
		return out, err
	}
	data, err := json.Marshal(v)
	if err == nil {
		err = json.Unmarshal(data, &out)
	}
	return out, err
}

// SpotifyPage is what the page of MixMusic's own Spotify device calls.
type SpotifyPage struct{ a *App }

// Token returns the access token of the user's Spotify sign-in, with which
// Spotify's player plays.
func (s *SpotifyPage) Token(ctx context.Context) (string, error) { return s.a.spotify.AccessToken(ctx) }

// Changed tells that what Spotify's player plays changed, as its track
// ended or it went on to the next: the player asks it at once, rather than
// at its next report, a second later. A page whose memory was lowered, as
// it played nothing, gets it back.
func (s *SpotifyPage) Changed(context.Context) error {
	if p := s.a.goPlayer.Load(); p != nil {
		p.HereChanged()
	}
	if page := s.a.here.ready(); page != nil {
		go s.a.here.rest.use(page, useStir)
	}
	return nil
}

// SpotifyHereCheck tells, for development, whether MixMusic's own
// Spotify device could play: its page loads, its webview decrypts
// Spotify's audio, and it reaches the app for a token, which it gets once
// the user signed in.
func (a *App) SpotifyHereCheck(ctx context.Context) (string, error) {
	page, err := a.here.page(ctx)
	if err != nil {
		return "", err
	}
	defer a.here.close()
	return eval[string](ctx, page, `
		const supported = await mm.supported();
		const token = await mygo.call("SpotifyPage.Token").then(() => "a token", (e) => "no token: " + e.message);
		return "decrypts Spotify's audio: " + supported + ", " + token;`)
}

// hereDevice is the player's view of MixMusic's own Spotify device.
type hereDevice struct{ h *spotifyHere }

func (d hereDevice) Play(ctx context.Context, t media.Track, at time.Duration) error {
	return d.PlayAhead(ctx, t, at, nil)
}

// PlayAhead plays t from at, and the tracks ahead after it, which Spotify
// goes on to by itself, without a gap.
func (d hereDevice) PlayAhead(ctx context.Context, t media.Track, at time.Duration, ahead []media.Track) error {
	switch a := d.h.a; {
	case !a.spotify.SignedIn():
		return worded("sign in to Spotify in Settings › Accounts to play it", locales.SpotifyHereSignIn(), nil)
	case !a.spotify.Granted("streaming"):
		return worded("sign in to Spotify again in Settings › Accounts, for MixMusic to play it itself", locales.SpotifyHereSignInAgain(), nil)
	}
	page, err := d.h.page(ctx)
	if err != nil {
		return err
	}
	// The device plays at the player's volume, which the player sends it
	// only while it plays: from its start, and again once it plays, as
	// what the user set while the track loaded didn't reach it.
	if _, err := page.EvalContext(ctx, "await mm.setVolume("+d.level()+")"); err != nil {
		return err
	}
	id, err := eval[string](ctx, page, "return await mm.device()")
	if err != nil {
		return err
	}
	// Spotify tells the track plays about 0.3 s before its sound starts:
	// the player has it load until then, so that it isn't paused or moved
	// before it plays. The page waits for it from before the play, and a
	// track played meanwhile waits for its own.
	_, spotifyID, _ := media.ParseID(t.ID)
	expected, err := eval[int](ctx, page, "return mm.expect("+strconv.Quote(spotifyID)+")")
	if err != nil {
		return err
	}
	if err := (&Player{d.h.a}).PlayHere(ctx, id, t, int(at/time.Millisecond), ahead...); err != nil {
		return err
	}
	if _, err := page.EvalContext(ctx, "await mm.setVolume("+d.level()+")"); err != nil {
		return err
	}
	// A player that never tells its sound started plays on all the same, as
	// the player follows it.
	_, err = page.EvalContext(ctx, "await mm.started("+strconv.Itoa(expected)+", "+strconv.FormatInt(hereSounds.Milliseconds(), 10)+")")
	if err == nil && len(ahead) > 0 {
		go d.inOrder(page, id)
	}
	return err
}

// inOrder has Spotify play the tracks it was given in their order, and
// stop after the last: it shuffles and repeats as the user last had it on
// their account, and the player would then follow it to tracks it doesn't
// play next, and stop them.
func (d hereDevice) inOrder(page *mygo.Page, deviceID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	order, err := eval[struct {
		Shuffle bool `json:"shuffle"`
		Repeat  int  `json:"repeat"`
	}](ctx, page, "return await mm.order()")
	if err != nil {
		return
	}
	if order.Shuffle {
		if err := d.h.a.spotify.Shuffle(ctx, deviceID, false); err != nil {
			log.Printf("mixmusic: Spotify's player shuffles: %v", err)
		}
	}
	if order.Repeat != 0 {
		if err := d.h.a.spotify.Repeat(ctx, deviceID, "off"); err != nil {
			log.Printf("mixmusic: Spotify's player repeats: %v", err)
		}
	}
}

// Settle is how long the page's reports may still tell what it played
// before a command: a moment, as it answers at once, and Play returns once
// the new track sounds.
func (d hereDevice) Settle() time.Duration { return time.Second }

// Hush silences what the device went on to by itself, at once, and stops
// it, until a track it is told to play sounds.
func (d hereDevice) Hush(ctx context.Context) error { return d.do(ctx, "await mm.hush()") }

// level is the gain of the player's volume, 0 when muted, for the page.
func (d hereDevice) level() string {
	v := volume.Of(0.8)
	if p := d.h.a.goPlayer.Load(); p != nil {
		st := p.State()
		v = st.Volume
		if st.Muted {
			v = 0
		}
	}
	return d.gain(v)
}

// gain is the gain of the volume v for the page, the gain MixMusic's own
// player plays it at, on the curve of the settings, so that both sound
// alike.
func (d hereDevice) gain(v float64) string {
	return strconv.FormatFloat(d.h.a.settings.Get().VolumeCurve.Gain(v), 'f', -1, 64)
}

// do runs a command of the device in its page, if it's open.
func (d hereDevice) do(ctx context.Context, code string) error {
	page := d.h.open(useCommand)
	if page == nil {
		return nil
	}
	_, err := page.EvalContext(ctx, code)
	return err
}

func (d hereDevice) Pause(ctx context.Context) error  { return d.do(ctx, "await mm.pause()") }
func (d hereDevice) Resume(ctx context.Context) error { return d.do(ctx, "await mm.resume()") }

func (d hereDevice) Seek(ctx context.Context, at time.Duration) error {
	return d.do(ctx, "await mm.seek("+strconv.FormatInt(at.Milliseconds(), 10)+")")
}

func (d hereDevice) SetVolume(ctx context.Context, v float64) error {
	return d.do(ctx, "await mm.setVolume("+d.gain(v)+")")
}

// hereState is what the page tells the device plays.
type hereState struct {
	Playing    bool         `json:"playing"`
	ProgressMs int          `json:"progressMs"`
	Track      *media.Track `json:"track"`
}

func (d hereDevice) State(ctx context.Context) (*player.DeviceState, error) {
	page := d.h.open(useAsk)
	if page == nil {
		return nil, nil
	}
	st, err := eval[*hereState](ctx, page, "return await mm.state()")
	if err != nil || st == nil {
		return nil, err
	}
	if st.Track != nil {
		st.Track.Source = media.SourceSpotify
	}
	return &player.DeviceState{Playing: st.Playing, Progress: time.Duration(st.ProgressMs) * time.Millisecond, Track: st.Track}, nil
}

// AskEvery is how often the player asks the device what it plays: its
// page answers at once.
func (d hereDevice) AskEvery() time.Duration { return time.Second }
