package app

// Song recognition (#637): a take names the song this computer, MixMusic
// or a file plays, or the room around the microphone
// (identify_microphone.go), through AudD or ACRCloud with the listener's
// own key (internal/recognize), and Library › Identified keeps what it
// named.
//
// What a take sends, and where: the sound it heard, as a WAV file of 4 to
// 12 seconds, 16 kHz mono, to the service of the key, and nothing before
// the listener starts a take. While it hears this computer, MixMusic
// pauses what it plays here, as the loopback of Windows' default device
// can't leave MixMusic and its web view out, and plays it again after.
// The key stays in the system's credential store.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/recognize"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/locales"
)

// identifySecret is the key of song recognition's service in the
// credential store.
const identifySecret = "song recognition key"

// The services song recognition asks.
const (
	IdentifyAudD     = "audd"
	IdentifyACRCloud = "acrcloud"
)

// IdentifyServices are the services, in the order the settings list them.
var IdentifyServices = []string{IdentifyAudD, IdentifyACRCloud}

// IdentifyServiceName names a service.
func IdentifyServiceName(service string) string {
	switch service {
	case IdentifyAudD:
		return "AudD"
	case IdentifyACRCloud:
		return "ACRCloud"
	}
	return service
}

// IdentifyKey is the listener's key of a service: AudD's API token, or an
// ACRCloud project's host, access key and access secret.
type IdentifyKey struct {
	Service      string `json:"service"`
	Token        string `json:"token,omitempty"`
	Host         string `json:"host,omitempty"`
	AccessKey    string `json:"accessKey,omitempty"`
	AccessSecret string `json:"accessSecret,omitempty"`
}

// ErrNoIdentifyKey is why a take doesn't start: no service has a key.
var ErrNoIdentifyKey = errors.New("song recognition has no key of a service")

// cleaned returns the key with its fields trimmed, and an ACRCloud host
// as recognize.ACRHost writes it, or why it isn't whole.
func (k IdentifyKey) cleaned() (IdentifyKey, error) {
	k.Token, k.Host = strings.TrimSpace(k.Token), strings.TrimSpace(k.Host)
	k.AccessKey, k.AccessSecret = strings.TrimSpace(k.AccessKey), strings.TrimSpace(k.AccessSecret)
	switch k.Service {
	case IdentifyAudD:
		if k.Token == "" {
			return k, ErrNoIdentifyKey
		}
		return IdentifyKey{Service: k.Service, Token: k.Token}, nil
	case IdentifyACRCloud:
		host, err := recognize.ACRHost(k.Host)
		if err != nil {
			return k, err
		}
		if k.AccessKey == "" || k.AccessSecret == "" {
			return k, ErrNoIdentifyKey
		}
		return IdentifyKey{Service: k.Service, Host: host, AccessKey: k.AccessKey, AccessSecret: k.AccessSecret}, nil
	}
	return k, ErrNoIdentifyKey
}

// service returns the recognize.Service of the key.
func (k IdentifyKey) service(userAgent string) recognize.Service {
	if k.Service == IdentifyACRCloud {
		return &recognize.ACRCloud{Host: k.Host, AccessKey: k.AccessKey, AccessSecret: k.AccessSecret,
			HTTP: recognize.NewHTTP(), UserAgent: userAgent}
	}
	return &recognize.AudD{Token: k.Token, HTTP: recognize.NewHTTP(), UserAgent: userAgent}
}

// IdentifyKeyStatus is what the settings show of the key: its service,
// "" for none, and the last characters of the token or access key.
type IdentifyKeyStatus struct {
	Service, Hint string
}

// Identified is a song a take named, as Library › Identified keeps it.
type Identified struct {
	ID   string         `json:"id"`
	Song recognize.Song `json:"song"`
	// Source is what the take heard, as settings.IdentifySources names
	// it, and File the name of the file it read.
	Source string    `json:"source"`
	File   string    `json:"file,omitempty"`
	At     time.Time `json:"at"`
}

// IdentifyTake is the take that runs, or ran last, as its sheet shows it.
type IdentifyTake struct {
	// Seq counts the takes, from 1; 0 before the first.
	Seq uint64
	// Source is what it hears, and File the path of the file it reads.
	Source, File string
	Running      bool
	// Level is the level of the sound heard last, from 0 to 1, and Heard
	// how much of it came, while it runs.
	Level float64
	Heard time.Duration
	// Found is the song it named; Err why it named none, nil while it
	// runs and once cancelled.
	Found *Identified
	Err   error
	// Paused is set while MixMusic paused what it plays for the take.
	Paused bool
	// Anywhere is set for a take the tray or a global shortcut started,
	// which answers in a notification.
	Anywhere bool
}

// identifyState is song recognition's, made as it's first used.
type identifyState struct {
	once    sync.Once
	keys    *secretStore
	history *store.File[[]Identified]

	mu sync.Mutex
	// key is the key kept, once read: the settings and the sheet ask for
	// it at each frame. keyErr is why there is none.
	keyRead bool
	key     IdentifyKey
	keyErr  error
	take    IdentifyTake
	cancel  context.CancelFunc
	rec     *recognize.Recording
	paused  atomic.Bool
	// hearing is set while the microphone is open for a take, which the
	// permission's dialog, over a phone's app, is not.
	hearing atomic.Bool
	// client is the client of the key keyID, kept while the key is the
	// same, for its pace and the answers it keeps.
	client *recognize.Client
	keyID  string
	// watchers are told of the take's changes.
	watchers []*func()
	// lastID makes the IDs of the songs named.
	lastID int64
}

// captureSystem starts hearing this computer: output.CaptureSystem, which
// tests replace.
var captureSystem = output.CaptureSystem

// identifier returns song recognition's state, made on first use.
func (a *App) identifier() *identifyState {
	st := &a.identify
	st.once.Do(func() {
		st.keys = newSecretStore(a.opts.DataDir, identifySecret, "identify-key.json", "identify-key.dpapi")
		if testing.Testing() {
			// Tests keep keys apart from the user's credential store.
			st.keys.keep, st.keys.seal = &memorySecrets{}, nil
		}
		h, err := store.Open(filepath.Join(a.opts.DataDir, "identified.json"), []Identified{})
		if err != nil {
			log.Printf("mixmusic: opening the songs identified: %v", err)
			h, _ = store.Open(filepath.Join(a.opts.DataDir, "identified.json.unread"), []Identified{})
		}
		st.history = h
	})
	return st
}

// loadKey returns the key kept, or ErrNoIdentifyKey, read once.
func (st *identifyState) loadKey() (IdentifyKey, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if !st.keyRead {
		st.key, st.keyErr = st.readKey()
		st.keyRead = true
	}
	return st.key, st.keyErr
}

// keep keeps k as the key read, or that there is none for err.
func (st *identifyState) keep(k IdentifyKey, err error) {
	st.mu.Lock()
	st.key, st.keyErr, st.keyRead = k, err, true
	st.mu.Unlock()
}

// readKey reads the key from the credential store.
func (st *identifyState) readKey() (IdentifyKey, error) {
	data, err := st.keys.Load()
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return IdentifyKey{}, ErrNoIdentifyKey
	}
	if err != nil {
		return IdentifyKey{}, err
	}
	var k IdentifyKey
	if err := json.Unmarshal(data, &k); err != nil {
		return IdentifyKey{}, ErrNoIdentifyKey
	}
	return k.cleaned()
}

// IdentifyKeyStatus tells which service has a key, if any.
func (a *App) IdentifyKeyStatus() IdentifyKeyStatus {
	k, err := a.identifier().loadKey()
	if err != nil {
		return IdentifyKeyStatus{}
	}
	shown := k.Token
	if k.Service == IdentifyACRCloud {
		shown = k.AccessKey
	}
	if r := []rune(shown); len(r) > 4 {
		shown = string(r[len(r)-4:])
	} else {
		shown = ""
	}
	return IdentifyKeyStatus{Service: k.Service, Hint: shown}
}

// SetIdentifyKey keeps k as song recognition's key, in place of another's,
// once it's whole: recognize.ErrHost for an ACRCloud host that isn't
// ACRCloud's, ErrNoIdentifyKey for a field missing.
func (a *App) SetIdentifyKey(k IdentifyKey) error {
	k, err := k.cleaned()
	if err != nil {
		return err
	}
	data, err := json.Marshal(k)
	if err != nil {
		return err
	}
	st := a.identifier()
	if err := st.keys.Save(data); err != nil {
		return err
	}
	st.keep(k, nil)
	notify()
	return nil
}

// ClearIdentifyKey forgets song recognition's key.
func (a *App) ClearIdentifyKey() error {
	st := a.identifier()
	err := st.keys.Clear()
	st.keep(IdentifyKey{}, ErrNoIdentifyKey)
	notify()
	return err
}

// serviceOf returns the service of a key: IdentifyKey.service, which
// tests replace.
var serviceOf = IdentifyKey.service

// clientOf returns the client of k, the one kept while k is the same.
func (st *identifyState) clientOf(k IdentifyKey, userAgent string) *recognize.Client {
	svc := serviceOf(k, userAgent)
	id := k.Service + "\x00" + svc.Key()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.client == nil || st.keyID != id {
		st.client, st.keyID = recognize.NewClient(svc), id
	}
	return st.client
}

// OnIdentify has fn told, from any goroutine, as a take starts, ends, or
// pauses or plays again what MixMusic plays, until off.
func (a *App) OnIdentify(fn func()) (off func()) {
	st := a.identifier()
	f := &fn
	st.mu.Lock()
	st.watchers = append(slices.Clone(st.watchers), f)
	st.mu.Unlock()
	return func() {
		st.mu.Lock()
		st.watchers = slices.DeleteFunc(slices.Clone(st.watchers), func(g *func()) bool { return g == f })
		st.mu.Unlock()
	}
}

// changed tells the watchers.
func (st *identifyState) changed() {
	st.mu.Lock()
	fns := st.watchers
	st.mu.Unlock()
	for _, fn := range fns {
		(*fn)()
	}
}

// IdentifyState returns the take that runs, or ran last, with the level
// and the length of what it heard so far.
func (a *App) IdentifyState() IdentifyTake {
	st := a.identifier()
	st.mu.Lock()
	t, rec := st.take, st.rec
	st.mu.Unlock()
	t.Paused = st.paused.Load()
	if rec != nil && t.Running {
		t.Level, t.Heard = rec.Level(), rec.Heard()
	}
	return t
}

// IdentifyStart starts a take of source, as settings.IdentifySources
// names it, of the file at path for settings.IdentifyFile, in place of
// one that runs. It keeps source as the one the tray and a global
// shortcut hear. It fails with ErrNoIdentifyKey while no service has a
// key.
func (a *App) IdentifyStart(source, path string) error {
	return a.startTake(source, path, false)
}

// IdentifyCancel cancels the take that runs, if any: what MixMusic
// paused plays again.
func (a *App) IdentifyCancel() {
	st := a.identifier()
	st.mu.Lock()
	cancel := st.cancel
	st.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *App) startTake(source, path string, anywhere bool) error {
	st := a.identifier()
	k, err := st.loadKey()
	if err != nil {
		return err
	}
	client := st.clientOf(k, a.userAgent())
	ctx, cancel := context.WithCancel(context.Background())
	st.mu.Lock()
	if st.cancel != nil {
		st.cancel()
	}
	seq := st.take.Seq + 1
	st.take = IdentifyTake{Seq: seq, Source: source, File: path, Running: true, Anywhere: anywhere}
	st.cancel, st.rec = cancel, nil
	st.mu.Unlock()
	if !anywhere && a.settings.Get().Identify.Source != source {
		if _, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.Identify.Source = source }); err != nil {
			log.Printf("mixmusic: keeping the source song recognition heard: %v", err)
		}
	}
	st.changed()
	go func() {
		song, err := a.runTake(ctx, seq, client, source, path)
		cancel()
		a.endTake(seq, song, err)
	}()
	return nil
}

// runTake names the song of source.
func (a *App) runTake(ctx context.Context, seq uint64, client *recognize.Client, source, path string) (recognize.Song, error) {
	switch source {
	case settings.IdentifyFile:
		return a.identifyFile(ctx, client, path)
	case settings.IdentifyMicrophone:
		return a.identifyMicrophone(ctx, seq, client)
	case settings.IdentifyMixMusic:
		return a.identifyEngine(ctx, seq, client)
	}
	return a.identifyComputer(ctx, seq, client)
}

// recording starts the recording of the take seq, of sound of rate and
// channels.
func (st *identifyState) recording(seq uint64, rate, channels int) *recognize.Recording {
	rec, err := recognize.NewRecording(rate, channels)
	if err != nil {
		// A rate resample takes: never.
		panic(err)
	}
	st.mu.Lock()
	if st.take.Seq == seq {
		st.rec = rec
	}
	st.mu.Unlock()
	return rec
}

// settle is how long a take of this computer, or of the microphone,
// waits after MixMusic paused, for its sound to end before it hears.
const settle = 300 * time.Millisecond

// identifyComputer names the song this computer plays, with what
// MixMusic plays here paused.
func (a *App) identifyComputer(ctx context.Context, seq uint64, client *recognize.Client) (recognize.Song, error) {
	if err := a.pauseAndSettle(ctx); err != nil {
		return recognize.Song{}, err
	}
	return hear(ctx, client, a.identifier().recording(seq, output.Rate, 2), captureSystem)
}

// pauseAndSettle pauses what MixMusic plays on this computer for a take,
// and waits for its sound to end. What it paused plays again as the take
// ends (endTake).
func (a *App) pauseAndSettle(ctx context.Context) error {
	if !a.pauseForTake() {
		return nil
	}
	select {
	case <-time.After(settle):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// hear names the song of what capture hears, written to rec, and stops
// it as the take ends: on a song named, on an error, or cancelled.
func hear(ctx context.Context, client *recognize.Client, rec *recognize.Recording,
	capture func(func([]float32)) (output.Hearing, error)) (recognize.Song, error) {
	c, err := capture(rec.Write)
	if err != nil {
		return recognize.Song{}, &recognize.Error{Kind: recognize.Capture, Err: err}
	}
	defer c.Stop()
	watched := make(chan struct{})
	defer close(watched)
	go func() {
		t := time.NewTicker(200 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-watched:
				return
			case <-t.C:
				if err := c.Err(); err != nil {
					rec.Fail(err)
					return
				}
			}
		}
	}()
	return client.Listen(ctx, rec)
}

// pauseForTake pauses what MixMusic plays on this computer, its engine or
// Spotify in its web view, and reports whether it did.
func (a *App) pauseForTake() bool {
	p := a.goPlayer.Load()
	if p == nil {
		return false
	}
	s := p.State()
	if !s.Playing || s.Source == nil || (s.Source.Mode != player.ModeStream && s.Source.Mode != player.ModeSpotify) {
		return false
	}
	p.Pause()
	a.identifier().paused.Store(true)
	a.identifier().changed()
	return true
}

// resumeAfterTake plays again what pauseForTake paused, unless it plays
// already, as when the user played it meanwhile.
func (a *App) resumeAfterTake() {
	st := a.identifier()
	if !st.paused.Swap(false) {
		return
	}
	if p := a.goPlayer.Load(); p != nil && !p.State().Playing {
		p.Play()
	}
	st.changed()
}

// heardEvery is how often a take of MixMusic's own sound takes what its
// engine played.
const heardEvery = 100 * time.Millisecond

// identifyEngine names the song MixMusic's engine played last: its last
// 12 seconds, and what it plays during the take.
func (a *App) identifyEngine(ctx context.Context, seq uint64, client *recognize.Client) (recognize.Song, error) {
	e := a.nativeEngine()
	if e == nil {
		return recognize.Song{}, &recognize.Error{Kind: recognize.Capture, Err: errors.New("no engine")}
	}
	if p := a.goPlayer.Load(); p != nil {
		// Spotify, as it plays its own tracks, never reaches the engine:
		// what the engine kept is of something else.
		if s := p.State(); s.Playing && s.Source != nil && s.Source.Mode != player.ModeStream {
			return recognize.Song{}, &recognize.Error{Kind: recognize.Silence}
		}
	}
	rec := a.identifier().recording(seq, audio.Rate, 1)
	frames, mark := e.Heard(-1)
	rec.Write(frames)
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(heardEvery)
		defer t.Stop()
		for {
			if !a.enginePlays() {
				// What it played is all there is.
				rec.End()
				return
			}
			select {
			case <-done:
				return
			case <-t.C:
			}
			frames, mark = e.Heard(mark)
			rec.Write(frames)
		}
	}()
	return client.Listen(ctx, rec)
}

// enginePlays reports whether the player plays on MixMusic's engine.
func (a *App) enginePlays() bool {
	p := a.goPlayer.Load()
	if p == nil {
		return false
	}
	s := p.State()
	return s.Playing && s.Source != nil && s.Source.Mode == player.ModeStream
}

// The parts of a file a take reads: from 30 seconds in, then from its
// middle, 12 seconds of each.
const (
	fileFrom   = 30 * time.Second
	fileLength = recognize.Longest
)

// IdentifyFileKinds are the extensions of the files a take reads: those
// the library takes, and the videos of Matroska with Opus and QuickTime
// with AAC.
var IdentifyFileKinds = func() []string {
	var out []string
	for _, e := range localfiles.Extensions() {
		out = append(out, "."+e)
	}
	return append(out, ".mkv", ".mov")
}()

// identifyFile names the song of the file at path.
func (a *App) identifyFile(ctx context.Context, client *recognize.Client, path string) (recognize.Song, error) {
	f, err := os.Open(path)
	if err != nil {
		return recognize.Song{}, &recognize.Error{Kind: recognize.Capture, Err: err}
	}
	defer f.Close()
	s, err := audio.OpenStretches(f)
	if err != nil {
		return recognize.Song{}, &recognize.Error{Kind: recognize.Capture, Err: err}
	}
	var clips [][]float32
	for _, from := range fileParts(s.Length()) {
		rec, err := recognize.NewRecording(audio.Rate, 1)
		if err != nil {
			return recognize.Song{}, err
		}
		if err := s.Read(from, from+fileLength, rec.Write); err != nil {
			return recognize.Song{}, &recognize.Error{Kind: recognize.Capture, Err: err}
		}
		if ctx.Err() != nil {
			return recognize.Song{}, ctx.Err()
		}
		clips = append(clips, rec.Sound())
	}
	return client.Clips(ctx, clips...)
}

// fileParts returns where the parts a take reads of a file of length
// start: 30 seconds in, or the last 12 seconds of a shorter file, then the
// middle, unless the parts would overlap by half or more. A file that
// doesn't tell its length is read from 30 seconds in alone.
func fileParts(length time.Duration) []time.Duration {
	first := fileFrom
	if length > 0 && length < fileFrom+fileLength {
		first = max(0, length-fileLength)
	}
	parts := []time.Duration{first}
	if length <= 0 {
		return parts
	}
	if mid := max(0, length/2-fileLength/2); mid-first > fileLength/2 || first-mid > fileLength/2 {
		parts = append(parts, mid)
	}
	return parts
}

// endTake ends the take seq with what it named, unless another replaced
// it: it keeps the song in the history, plays it when the settings say
// so, and tells of it in a notification when the tray or a global
// shortcut started it.
func (a *App) endTake(seq uint64, song recognize.Song, err error) {
	st := a.identifier()
	set := a.settings.Get().Clean().Identify
	st.mu.Lock()
	if st.take.Seq != seq {
		st.mu.Unlock()
		return
	}
	t := &st.take
	t.Running, st.rec, st.cancel = false, nil, nil
	if errors.Is(err, context.Canceled) {
		err = nil
	}
	t.Err = err
	if err == nil && song.Title != "" {
		st.lastID = max(st.lastID+1, time.Now().UnixNano())
		found := Identified{ID: strconv.FormatInt(st.lastID, 36), Song: song, Source: t.Source, At: time.Now()}
		if t.Source == settings.IdentifyFile {
			found.File = filepath.Base(t.File)
		}
		t.Found = &found
	}
	done := *t
	st.mu.Unlock()
	// A private session keeps the songs named out of Identified (#662).
	if done.Found != nil && set.History && !a.searchesPrivate() {
		if err := st.history.Update(func(h *[]Identified) error {
			*h = append([]Identified{*done.Found}, *h...)
			return nil
		}); err != nil {
			log.Printf("mixmusic: keeping the song identified: %v", err)
		}
	}
	st.changed()
	if done.Found != nil && set.Play {
		go a.playIdentified(done.Found.Song)
	} else {
		a.resumeAfterTake()
	}
	if done.Anywhere && (done.Found != nil || done.Err != nil) {
		a.tellTake(done)
	}
}

// playIdentified plays the track of a song named, once found, in place
// of what MixMusic paused for the take, which plays again where no track
// is found.
func (a *App) playIdentified(song recognize.Song) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	t, err := a.IdentifiedTrack(ctx, song)
	p := a.goPlayer.Load()
	if err != nil || p == nil {
		if err != nil {
			log.Printf("mixmusic: playing the song identified: %v", err)
		}
		a.resumeAfterTake()
		return
	}
	a.identifier().paused.Store(false)
	p.PlayTracks([]media.Track{t}, 0)
	a.identifier().changed()
}

// ErrNoIdentifiedTrack is why a song named has no track to play: neither
// Spotify nor YouTube Music has one close enough.
var ErrNoIdentifiedTrack = errors.New("no track of the song identified was found")

// IdentifiedTrack returns the track the actions of a song named play,
// like and queue: Spotify's of the same ID, when Spotify tracks play from
// Spotify (not from YouTube Music, as a web session plays them, #1513),
// else the closest song YouTube Music has, else
// ErrNoIdentifiedTrack, for a search.
func (a *App) IdentifiedTrack(ctx context.Context, song recognize.Song) (media.Track, error) {
	s := a.settings.Get().Clean()
	if a.spotifyPlays(s) != settings.SpotifyPlaybackMatch && song.SpotifyID != "" && a.spotify.SignedIn() {
		t, err := a.spotify.Track(ctx, song.SpotifyID)
		if err == nil && (song.ISRC == "" || t.ISRC == "" || strings.EqualFold(t.ISRC, song.ISRC)) {
			return t, nil
		}
	}
	if !s.YouTubeMusicOn || a.matcher == nil {
		return media.Track{}, ErrNoIdentifiedTrack
	}
	want := media.Track{Title: song.Title, ISRC: song.ISRC}
	if song.Artist != "" {
		want.Artists = []media.Ref{{Name: song.Artist}}
	}
	if song.Album != "" {
		want.Album = &media.Ref{Name: song.Album}
	}
	found, err := a.matcher.Find(ctx, want, match.FindOptions{})
	if err != nil {
		return media.Track{}, err
	}
	if found.Verdict == match.NotFound {
		return media.Track{}, ErrNoIdentifiedTrack
	}
	return found.Track, nil
}

// Identified returns the songs named, the latest first.
func (a *App) Identified() []Identified { return a.identifier().history.Get() }

// DeleteIdentified forgets a song named.
func (a *App) DeleteIdentified(id string) error {
	err := a.identifier().history.Update(func(h *[]Identified) error {
		*h = slices.DeleteFunc(*h, func(e Identified) bool { return e.ID == id })
		return nil
	})
	a.identifier().changed()
	return err
}

// ClearIdentified forgets every song named.
func (a *App) ClearIdentified() error {
	err := a.identifier().history.Update(func(h *[]Identified) error {
		*h = nil
		return nil
	})
	a.identifier().changed()
	return err
}

// IdentifyPage is the path that opens song recognition's sheet, and
// IdentifiedPage the one of a song's card, by its ID.
const IdentifyPage = "/identify"

func IdentifiedPage(id string) string { return IdentifyPage + "/" + id }

// identifyAnywhere starts a take from the tray or a global shortcut, of
// the source the last take heard, this computer for a file: it answers in
// a notification. Without a key, the sheet opens, which asks for one.
func (a *App) identifyAnywhere() {
	source := a.settings.Get().Clean().Identify.Source
	if source == settings.IdentifyFile {
		source = settings.IdentifyComputer
	}
	if err := a.startTake(source, "", true); err != nil {
		a.showMain()
		a.navigateTo(IdentifyPage)
	}
}

// tellTake tells what a take the tray or a global shortcut started named,
// in a notification that opens its card, or the sheet that says why it
// named none. While MixMusic is in front, or with notifications off, the
// window shows them at once.
func (a *App) tellTake(t IdentifyTake) {
	page, title, body := IdentifyPage, locales.IdentifyTitle(), IdentifyErrorText(t.Err, t.Source)
	if t.Found != nil {
		page, title, body = IdentifiedPage(t.Found.ID), t.Found.Song.Title, t.Found.Song.Artist
	}
	if a.inFront() || !a.settings.Get().Notifications {
		a.showMain()
		a.navigateTo(page)
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{ID: "identify", Title: title, Body: body})
	n.OnClick(func() {
		a.showMain()
		a.navigateTo(page)
	})
	go func() {
		if err := showNote(n); err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
			log.Printf("mixmusic: notification: %v", err)
		}
	}()
}

// identifyTrayItem is Identify a song in the tray icon's menu.
func (a *App) identifyTrayItem() *mygo.MenuItem {
	return &mygo.MenuItem{Label: locales.IdentifyTitle(), Click: func(*mygo.MenuItem, *mygo.Window) { a.identifyAnywhere() }}
}

// IdentifyErrorText says why a take of source named no song, in the words
// of the interface.
func IdentifyErrorText(err error, source string) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNoIdentifyKey):
		return locales.IdentifyErrorNoKey()
	case errors.Is(err, output.ErrRefused):
		return locales.IdentifyErrorRefused()
	case errors.Is(err, output.ErrNoSoundServer):
		return locales.IdentifyErrorNoSoundServer()
	case errors.Is(err, output.ErrNoLoopback):
		return locales.IdentifyErrorNoLoopback()
	case errors.Is(err, output.ErrMicrophoneRefused):
		if onPhone {
			return locales.IdentifyErrorMicrophoneRefusedPhone()
		}
		if runtime.GOOS == "darwin" {
			return locales.IdentifyErrorMicrophoneRefusedMac()
		}
		return locales.IdentifyErrorMicrophoneRefusedWindows()
	case errors.Is(err, output.ErrNoMicrophone):
		return identifyErrorNoMicrophoneWords()
	case errors.Is(err, output.ErrMicrophoneBusy):
		return locales.IdentifyErrorMicrophoneBusy()
	}
	var e *recognize.Error
	if !errors.As(err, &e) {
		return locales.IdentifyErrorCapture(ErrorText(err))
	}
	switch e.Kind {
	case recognize.NoMatch:
		return locales.IdentifyErrorNoMatch()
	case recognize.Silence:
		switch source {
		case settings.IdentifyMicrophone:
			return locales.IdentifyErrorSilentMicrophone()
		case settings.IdentifyMixMusic:
			return locales.IdentifyErrorSilentMixMusic()
		case settings.IdentifyFile:
			return locales.IdentifyErrorSilentFile()
		}
		return locales.IdentifyErrorSilentComputer()
	case recognize.Busy:
		return locales.IdentifyErrorBusy(e.Service)
	case recognize.Offline:
		return locales.IdentifyErrorOffline(e.Service)
	case recognize.Refused:
		return locales.IdentifyErrorKeyRefused(e.Service)
	case recognize.Limit:
		return locales.IdentifyErrorLimit(e.Service)
	case recognize.Unreadable:
		return locales.IdentifyErrorUnreadable(e.Service)
	}
	if source == settings.IdentifyFile {
		return locales.IdentifyErrorFile()
	}
	if e.Err != nil {
		return locales.IdentifyErrorCapture(ErrorText(e.Err))
	}
	return locales.IdentifyErrorCaptureStopped()
}

// ChooseIdentifyFile asks for a file a take reads, of IdentifyFileKinds:
// its path, "" when the user chose none.
func (a *App) ChooseIdentifyFile(parent *mygo.Window) (string, error) {
	exts := make([]string, len(IdentifyFileKinds))
	for i, e := range IdentifyFileKinds {
		exts[i] = strings.TrimPrefix(e, ".")
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: locales.IdentifyTitle(),
		Filters: []mygo.FileFilter{{Name: locales.LocalFilesDialogFilter(), Extensions: exts}}})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// memorySecrets is a credential store in memory, for tests.
type memorySecrets struct {
	mu   sync.Mutex
	kept map[string][]byte
}

func (k *memorySecrets) Get(key string) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.kept[key]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	return v, nil
}

func (k *memorySecrets) Set(key string, value []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.kept == nil {
		k.kept = map[string][]byte{}
	}
	k.kept[key] = value
	return nil
}

func (k *memorySecrets) Delete(key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.kept, key)
	return nil
}

// identifyErrorNoMicrophoneWords says a take found no microphone: on a
// computer it offers another source, and on a phone, a tablet or a TV,
// which have no source to choose, it names this device (#1401).
func identifyErrorNoMicrophoneWords() string {
	if onPhone {
		return locales.IdentifyErrorNoMicrophoneDevice()
	}
	return locales.IdentifyErrorNoMicrophone()
}
