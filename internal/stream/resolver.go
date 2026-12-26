// Package stream finds the audio streams of YouTube videos, through
// YouTube's player API as YouTube's visionOS app, else with yt-dlp, and
// serves them to the player's audio element through a local scheme, with
// range requests, so it can seek. The stream of a live video is an HLS
// playlist, which OpenLive follows as the broadcast goes on. Whether a
// video has 5.1 surround audio, YouTube's player API tells YouTube's TV
// app, and yt-dlp finds that audio as it is asked for.
package stream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/proc"
	"github.com/fzn0x/mixmusic/internal/sysproxy"
	"github.com/fzn0x/mixmusic/internal/tools"
)

// Quality chooses how many bits the streams take.
type Quality string

const (
	// QualityBest is the best audio YouTube gives: Premium's, of about 256
	// kbit/s, asked for as the user's account, else QualityNormal's.
	QualityBest Quality = "best"
	// QualityNormal is the best audio YouTube gives everyone, of about 130
	// kbit/s, to a Premium account too.
	QualityNormal Quality = "normal"
	// QualitySaver is the smallest, of about 50 kbit/s.
	QualitySaver Quality = "saver"
)

// Format chooses the codec of the streams (#1622).
type Format string

const (
	// FormatAuto is Opus, of 48 kHz, else AAC for a video without it.
	FormatAuto Format = ""
	// FormatAAC is AAC-LC, of 44.1 kHz for a song, else Opus for a video
	// without it.
	FormatAAC Format = "aac"
)

// in is the format the streams of quality q take: QualitySaver's are Opus
// whatever f says, as YouTube has no AAC-LC below about 130 kbit/s.
func (f Format) in(q Quality) Format {
	if q == QualitySaver {
		return FormatAuto
	}
	return f
}

// codecs are the codecs of the formats f takes, as yt-dlp names them, the
// first one it finds before the other.
func (f Format) codecs() []string {
	if f == FormatAAC {
		return []string{"mp4a.40.2", "opus"}
	}
	return []string{"opus", "mp4a.40.2"}
}

// notPremium are yt-dlp's filters that pass over the formats YouTube
// serves only to a Premium account: Opus of format 774 and AAC-LC of
// format 141, whose IDs go on with a track's number where a video has
// several, as "774-1".
const notPremium = "[format_id!^=774][format_id!^=141]"

// picks are the choice of yt-dlp's each quality takes, with its filters.
var picks = map[Quality]string{
	QualityBest:   "bestaudio",
	QualityNormal: "bestaudio" + notPremium,
	QualitySaver:  "worstaudio",
}

// lasts are what the selectors of each quality end with: a live video's
// audio, then any (formats).
var lasts = map[Quality]string{
	QualityBest:   "234/233/bestaudio",
	QualityNormal: "234/233/bestaudio",
	QualitySaver:  "233/234/worstaudio",
}

// formats are yt-dlp's format selectors for each quality: Opus in WebM
// first, else AAC-LC in MP4, of itag 140, for a video YouTube has only in
// AAC, never the HE-AAC of itag 139, which the engine doesn't play. Normal
// takes the best of what isn't Premium's alone (notPremium), and data
// saver the smallest Opus, else AAC-LC too. YouTube's stable-volume
// formats, whose IDs end in -drc, come only when a video has no other of
// their codec: their dynamics are squeezed, and the loudness YouTube
// measured is of the original audio. Both are stereo, or mono: a video's
// surround formats (AC-3 and E-AC-3 in 5.1, or Opus or AAC of more
// channels) never come before them, though the 5.1 ones are its best; a
// format whose channels yt-dlp doesn't know passes. A live video has the
// AAC-LC of formats 234 and 233 in HLS, whose codec yt-dlp doesn't tell:
// data saver takes 233 before 234, as liveFormats has it. Any other audio
// comes last, which the engine then refuses, naming its format. The 5.1
// one the engine plays comes beside the stereo one, as the Stream's
// Surround, from the formats yt-dlp lists.
var formats = map[Quality]string{
	QualityBest:   selector(QualityBest, FormatAuto),
	QualityNormal: selector(QualityNormal, FormatAuto),
	QualitySaver:  selector(QualitySaver, FormatAuto),
}

// selector returns yt-dlp's format selector of quality q in the format f, of
// a video's original track: as formats tells, or with AAC-LC before Opus.
func selector(q Quality, f Format) string { return trackTiers(picks[q], f.in(q)) + lasts[q] }

// trackTiers returns the selectors of one choice of which (one of picks)
// for each audio track rank, with the stereo codecs in the
// order f takes them: the original track's (yt-dlp's language preference
// of 10), then YouTube's default (5), then any track: yt-dlp's filters
// take no negative number, so a dub (-1) and an audio description (-10)
// share the last tier, which also takes a video of one track, with no
// language preference. yt-dlp sorts by quality before language, and a
// smaller Opus is the same in every track, so without the tiers data saver
// took the track yt-dlp ranks lowest: a dub, or an audio description. Each
// selector ends in a "/".
func trackTiers(which string, f Format) string {
	var b strings.Builder
	for _, track := range []string{"[language_preference>=10]", "[language_preference>=5]", ""} {
		for _, codec := range f.codecs() {
			plain := which + "[acodec=" + codec + "][audio_channels<=?2]" + track
			b.WriteString(plain + "[format_id!*=drc]/" + plain + "/")
		}
	}
	return b.String()
}

// formatsFor returns yt-dlp's format selector of quality q in the format f
// for the audio track want, a track or a language, asks for (trackMatch):
// selector's own, of the original track, for "". Else the tiers of trackTiers of that
// very track come first, as yt-dlp's language names it, then of its
// language, without a region or with any, of no audio description (whose
// language ends in "-desc"), and formats' own after them, for a video
// that has no such track.
func formatsFor(q Quality, f Format, want string) string {
	if want == "" || !ValidTrack(want) {
		return selector(q, f)
	}
	which := picks[q]
	base := BaseLanguage(want)
	codes := []string{base}
	for old, c := range oldCodes {
		if c == base {
			codes = append(codes, old)
		}
	}
	slices.Sort(codes[1:])
	filters := []string{"[language=" + want + "]"}
	for _, c := range codes {
		if c != want {
			filters = append(filters, "[language="+c+"]")
		}
	}
	for _, c := range codes {
		filters = append(filters, "[language^="+c+"-][language!$="+descSuffix+"]")
	}
	var b strings.Builder
	for _, track := range filters {
		for _, codec := range f.in(q).codecs() {
			plain := which + "[acodec=" + codec + "][audio_channels<=?2]" + track
			b.WriteString(plain + "[format_id!*=drc]/" + plain + "/")
		}
	}
	return b.String() + selector(q, f)
}

// liveFormats are the itags of the audio of a live video, in the order
// each quality takes them: AAC-LC at 44.1 kHz in stereo, of about 128
// kbit/s (234), or, with data saver, at 22.05 kHz (233), which is HE-AAC,
// whose AAC-LC core the engine plays. YouTube serves both in HLS, as
// packed audio.
var liveFormats = map[Quality][]string{
	QualityBest:   {"234", "233"},
	QualityNormal: {"234", "233"},
	QualitySaver:  {"233", "234"},
}

// resolveTimeout bounds one run of yt-dlp.
const resolveTimeout = 90 * time.Second

// expiryMargin is how long before a stream URL expires it is resolved
// again, so that a track started near the expiry plays to its end.
const expiryMargin = 30 * time.Minute

var videoIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// ErrBadVideoID is returned for strings that are not YouTube video IDs.
var ErrBadVideoID = errors.New("stream: not a YouTube video id")

// ValidVideoID reports whether id is a YouTube video ID.
func ValidVideoID(id string) bool { return videoIDRe.MatchString(id) }

// Stream is the audio stream of a video.
type Stream struct {
	// URL is the stream's: of its file, or of the HLS media playlist of a
	// live stream.
	URL      string
	Header   http.Header
	MimeType string
	// Size is the length of the stream in bytes, 0 when unknown.
	Size     int64
	Duration time.Duration
	Codec    string
	// Bitrate is in kbit/s.
	Bitrate float64
	Expires time.Time
	// Available is when YouTube starts serving the stream, a few seconds
	// after yt-dlp found it: it refuses the URL until then. It is zero
	// when yt-dlp did not tell.
	Available time.Time
	// Loudness is the integrated loudness of the stream's audio, in LKFS,
	// as YouTube measured it, when Measured: YouTube's player API tells
	// it, and yt-dlp doesn't.
	Loudness float64
	Measured bool
	// Quality is the quality the stereo stream was found in, which the cache
	// keeps it by (Quality.found): "" for the streams beside it.
	Quality Quality
	// AsAccount is set for a stream yt-dlp found as the user's YouTube
	// Music account (Resolver.SetAsAccount), and false for one asked for
	// signed out, as every stream was before.
	AsAccount bool
	// pastMark is set for a stream found signed out only because YouTube
	// refused the stream of the video found as the account a while ago,
	// which the account is asked for otherwise: it goes as the marks do
	// (ForgetRefusals).
	pastMark bool
	// Route is how the stream was found, and Args, of a run of yt-dlp, the
	// arguments it ran with: they may name the user's folders and the file
	// of their session, so what shows them hides those (ShownArgs).
	Route Route
	Args  []string
	// Surround is the video's 5.1 surround audio, AC-3 or E-AC-3 in MP4,
	// beside the stereo audio of the Stream, when YouTube has one the
	// engine plays: nil otherwise, in the Surround stream itself, and in
	// a live stream. Its URL is "" when YouTube's player API told only
	// that it is there: Resolver.Surround has yt-dlp find it.
	Surround *Stream
	// AAC is the video's stereo AAC-LC in MP4, of itag 140, beside a
	// Stream of Opus in WebM, for a cast device that plays no WebM: nil
	// when the Stream is AAC itself, or YouTube lists none.
	AAC *Stream
	// Tracks are the audio tracks of the video, when it has more than one,
	// the original first (#663), and Track the ID of the one the stream is
	// of: "" when it is the original's, or the video has one, so that
	// AudioKey of the video and Track is the key of what plays.
	Tracks []AudioTrack
	Track  string
	// later is the answer of YouTube's TV app of the video's 5.1 surround
	// audio, while Surround is nil and the answer hadn't come as the
	// direct route found the stream: the resolver keeps it with the stream
	// as it comes (Resolver.Told).
	later *toldLater
	// Videos are the streams of the video's picture, which yt-dlp and
	// YouTube's player API list beside the audio, for the now playing page.
	Videos []Video
	// Live is set for the stream of a live video, as it goes on: the
	// packed audio of the segments of an HLS media playlist, which has no
	// size, nor a length.
	Live bool
}

// Route is how a stream was found.
type Route string

const (
	// RoutePlayerAPI is YouTube's player API, asked as YouTube's visionOS
	// app, the direct route.
	RoutePlayerAPI Route = "player-api"
	// RouteQuick is yt-dlp's quick run, as the visionOS client alone.
	RouteQuick Route = "yt-dlp-quick"
	// RouteFull is yt-dlp's full run, with its default clients and the
	// JavaScript runtime.
	RouteFull Route = "yt-dlp-full"
	// RouteAccount is yt-dlp's full run with the user's YouTube Music
	// session, as their account (Resolver.SetAsAccount).
	RouteAccount Route = "yt-dlp-account"
)

// found returns s, which a run of yt-dlp with args found, or the player
// API, with how it was found: the 5.1 surround audio beside it too.
func (s Stream) found(route Route, args []string) Stream {
	s.Route, s.Args = route, append([]string(nil), args...)
	if s.Surround != nil {
		sur := *s.Surround
		sur.Route, sur.Args = s.Route, s.Args
		s.Surround = &sur
	}
	if s.AAC != nil {
		aac := *s.AAC
		aac.Route, aac.Args = s.Route, s.Args
		s.AAC = &aac
	}
	return s
}

// slowResolve is how long finding a stream takes before the log tells.
const slowResolve = time.Second

// Resolver finds streams and remembers them until they expire.
type Resolver struct {
	Tools *tools.Manager
	// CacheDir is where yt-dlp caches what it learns of YouTube's player.
	CacheDir string
	// Direct, when set, finds streams first, in a fraction of the time
	// yt-dlp takes; yt-dlp finds those it can't.
	Direct *Direct
	// Run runs yt-dlp with args and returns what it printed; tests replace
	// it.
	Run func(ctx context.Context, args ...string) ([]byte, error)
	// Told, when set, is called with a video's audio key, of the track
	// that plays (keyOf), once YouTube's TV app told, after Resolve
	// returned the video's stream, that the video has 5.1 surround audio:
	// the stream Resolve returns has its Surround from then on, and the
	// track that plays it can offer it. It is called on a goroutine of its
	// own.
	Told func(videoID string)
	// Session, when set, returns the cookies of the user's YouTube Music
	// session that yt-dlp asks for streams as, while SetAsAccount asks for
	// that: nil asks signed out.
	Session func() []*http.Cookie
	// NoSession, when set, tells why Session gives no session: one of
	// AccountSignedOut, AccountEnded and AccountNotFirst; "" counts as
	// signed out. The failure of a track YouTube plays only to some
	// signed-in viewers tells what to change (Account).
	NoSession func() string
	// DataSyncID, when set, tells which of the session's identities yt-dlp
	// asks as, as the account or the brand channel the user chose: the
	// data sync ID it takes for its data_sync_id argument, such as
	// "channel||account", or "" for the account itself, which yt-dlp asks
	// as with no argument. It may ask YouTube, so it gets the run's time
	// (accountTimeout). An error finds the stream signed out, and the log
	// tells why, once.
	DataSyncID func(ctx context.Context) (string, error)

	mu      sync.Mutex
	quality Quality
	format  Format
	// asAccount is set while the user asks for streams as their account,
	// and refusedAsAccount holds when YouTube refused the stream of a
	// video found so: the video is found signed out for refusalMark, while
	// the session is the one of markedSession (account.go).
	asAccount        bool
	refusedAsAccount map[string]time.Time
	markedSession    string
	// refusedWays holds, by video, which way found a stream YouTube
	// refused, and when: the next search of it passes the visionOS ways
	// a while (refusedways.go).
	refusedWays map[string]wayRefused
	// whenAsked is set while the user asks for streams as their account
	// only once YouTube asks to sign in, and onceAsAccount holds the
	// videos they asked to play as it once (whenasked.go).
	whenAsked     bool
	onceAsAccount map[string]bool
	// noLogin tells the log once of a session yt-dlp can't ask as.
	noLogin sync.Once
	// noChannel tells the log once of an identity yt-dlp can't be told.
	noChannel sync.Once
	calls     map[string]*resolution
	// surrounds are the 5.1 surround audio yt-dlp found of videos whose
	// stream YouTube's player API gave.
	surrounds map[string]*resolution
	// startedSignedOut are the streams found signed out that tracks started
	// with while the account's were found (ResolveFirst, first.go).
	startedSignedOut map[string]*resolution
	// surround is set while 5.1 surround is on (SetSurround).
	surround bool
}

// resolution is the result of resolving a video, shared by every caller
// asking for it while it runs.
type resolution struct {
	done   chan struct{}
	stream Stream
	err    error
	// surround is the 5.1 surround audio YouTube's TV app told of after
	// the stream was found, or yt-dlp's full run found behind its quick
	// run, under the resolver's mutex (keepTold).
	surround *Stream
	// lookedBehind is set once the full run looks for the 5.1 surround
	// audio of a stream the quick run found, under the resolver's mutex
	// (lookBehind).
	lookedBehind bool
}

// fresh reports whether a resolution that ended found a stream that isn't
// about to expire.
func (res *resolution) fresh() bool {
	return res.err == nil && time.Until(res.stream.Expires) >= expiryMargin
}

// NewResolver returns a resolver that runs the yt-dlp of t.
func NewResolver(t *tools.Manager, cacheDir string) *Resolver {
	r := &Resolver{Tools: t, CacheDir: cacheDir, quality: QualityBest, calls: map[string]*resolution{}, surrounds: map[string]*resolution{}}
	r.Run = r.runYTDLP
	return r
}

// SetQuality changes the quality of the streams resolved from now on.
func (r *Resolver) SetQuality(q Quality) {
	if _, ok := formats[q]; !ok {
		q = QualityBest
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.quality != q {
		r.quality = q
		r.calls = map[string]*resolution{}
		r.startedSignedOut = nil
	}
}

// Quality returns the quality of the streams resolved from now on.
func (r *Resolver) Quality() Quality {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.quality
}

// SetFormat changes the format of the streams resolved from now on: one it
// doesn't know is FormatAuto.
func (r *Resolver) SetFormat(f Format) {
	if f != FormatAAC {
		f = FormatAuto
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.format != f {
		r.format = f
		r.calls = map[string]*resolution{}
		r.startedSignedOut = nil
	}
}

// Format returns the format of the streams resolved from now on.
func (r *Resolver) Format() Format {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.format
}

// formatKey is the key of the format a context carries.
type formatKey struct{}

// inFormat returns ctx carrying f, the format one search of a stream takes
// whichever way finds it, however the user changes it meanwhile.
func inFormat(ctx context.Context, f Format) context.Context {
	return context.WithValue(ctx, formatKey{}, f)
}

// formatIn is the format ctx carries: FormatAuto when it carries none.
func formatIn(ctx context.Context) Format {
	f, _ := ctx.Value(formatKey{}).(Format)
	return f
}

// Resolve returns the audio stream of a video, of its audio key: of its
// original audio for its ID, else of the track the key asks for, or the
// original when it has none (AudioKey). While 5.1 is on, one that yt-dlp's
// quick run found has the full run look for its 5.1 audio behind it
// (lookBehind). The stream is kept by the key it was asked for and by the
// key of what plays (keyOf), so that asking either again finds it.
func (r *Resolver) Resolve(ctx context.Context, videoID string) (Stream, error) {
	s, err := r.resolveStereo(ctx, videoID)
	if err == nil && s.Route == RouteQuick && s.Surround == nil {
		r.lookBehind(videoID)
	}
	return s, err
}

// resolveStereo is Resolve for what keeps the stereo audio alone, a
// download: no 5.1 audio is looked for behind it.
func (r *Resolver) resolveStereo(ctx context.Context, videoID string) (Stream, error) {
	if !ValidKey(videoID) {
		return Stream{}, ErrBadVideoID
	}
	return r.share(ctx, videoID, false, r.resolve)
}

// errNoAAC is why the proxy serves no AAC audio of a video YouTube has
// none of.
var errNoAAC = errors.New("YouTube has no AAC audio of this track")

// AAC returns the stereo AAC-LC audio of a video, in MP4: its stream, when
// it is AAC, or the AAC beside its Opus.
func (r *Resolver) AAC(ctx context.Context, videoID string) (Stream, error) {
	s, err := r.Resolve(ctx, videoID)
	switch {
	case err != nil:
		return Stream{}, err
	case s.Live:
		return Stream{}, errNoAAC
	case strings.HasPrefix(s.MimeType, "audio/mp4"):
		return s, nil
	case s.AAC != nil:
		return *s.AAC, nil
	}
	return Stream{}, errNoAAC
}

// Surround returns the 5.1 surround audio of a video, which the stream
// Resolve returns tells of: errNoSurround when YouTube has none. Of most
// videos, YouTube's player API tells only that it is there: yt-dlp finds
// it then, as it is asked for, once, and it is kept until it is about to
// expire, as Resolve's streams are.
func (r *Resolver) Surround(ctx context.Context, videoID string) (Stream, error) {
	s, err := r.Resolve(ctx, videoID)
	switch {
	case err != nil:
		return Stream{}, err
	case s.Surround == nil:
		return Stream{}, errNoSurround
	case s.Surround.URL != "":
		return *s.Surround, nil
	}
	return r.share(ctx, videoID, true, r.findSurround)
}

// share returns what find finds of a video, shared by every caller asking
// for it while it runs, and kept until it fails or is about to expire: in
// calls, or surrounds for the 5.1 surround audio.
func (r *Resolver) share(ctx context.Context, videoID string, surround bool,
	find func(ctx context.Context, videoID string, quality Quality) (Stream, error)) (Stream, error) {
	r.mu.Lock()
	calls := r.calls
	if surround {
		calls = r.surrounds
	}
	res := r.begin(calls, videoID, find)
	r.mu.Unlock()
	return r.wait(ctx, res)
}

// begin returns the resolution of a video in calls: the one that runs, or
// that holds a stream not about to expire, else a new one, which find
// runs. It runs under the resolver's mutex.
func (r *Resolver) begin(calls map[string]*resolution, videoID string,
	find func(ctx context.Context, videoID string, quality Quality) (Stream, error)) *resolution {
	res := calls[videoID]
	if res != nil {
		select {
		case <-res.done:
			if !res.fresh() {
				res = nil // failed or about to expire: resolve again
			}
		default: // running: the caller waits for it
		}
	}
	if res == nil {
		res = &resolution{done: make(chan struct{})}
		calls[videoID] = res
		quality, format := r.quality, r.format
		go func() {
			// Not the caller's context: other callers may wait for this.
			ctx, cancel := context.WithTimeout(inFormat(context.Background(), format), resolveTimeout)
			s, err := find(ctx, videoID, quality)
			cancel()
			later := s.later
			s.later = nil
			res.stream, res.err = s, err
			// Asked for in a language, the stream is of a very track, or the
			// original: the proxy asks for it by that key.
			if err == nil {
				if found := keyOf(videoID, s); found != videoID {
					r.mu.Lock()
					if held := calls[found]; held == nil || held.ended() && !held.fresh() {
						calls[found] = res
					}
					r.mu.Unlock()
				}
			}
			close(res.done)
			// The TV app's answer of 5.1 audio that came after the stream.
			if later != nil {
				r.hear(videoID, res, later)
			}
		}()
	}
	return res
}

// wait returns what a resolution found once it ends, or why ctx ended
// first.
func (r *Resolver) wait(ctx context.Context, res *resolution) (Stream, error) {
	select {
	case <-res.done:
		return r.result(res)
	case <-ctx.Done():
		return Stream{}, ctx.Err()
	}
}

// Fresh reports whether the resolver holds a stream of a video that isn't
// about to expire, which Resolve returns without running yt-dlp.
func (r *Resolver) Fresh(videoID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	res := r.calls[videoID]
	if res == nil {
		return false
	}
	select {
	case <-res.done:
		return res.fresh()
	default:
		return false
	}
}

// Live reports whether the resolver holds a stream of a video that is a
// live one.
func (r *Resolver) Live(videoID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	res := r.calls[videoID]
	if res == nil {
		return false
	}
	select {
	case <-res.done:
		return res.err == nil && res.stream.Live
	default:
		return false
	}
}

// Forget drops what the resolver remembers of an audio key, its 5.1
// surround audio too, for example after its stream URL was refused: by
// every key it was kept by.
func (r *Resolver) Forget(videoID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, calls := range []map[string]*resolution{r.calls, r.surrounds} {
		if res := calls[videoID]; res != nil {
			select {
			case <-res.done:
				r.refused(videoID, res)
				forgetRes(calls, res)
			default:
			}
		}
	}
}

// forgetRes deletes res from calls, by every key it is kept by.
func forgetRes(calls map[string]*resolution, res *resolution) {
	for k, held := range calls {
		if held == res {
			delete(calls, k)
		}
	}
}

// resolve finds the stream of a video as the user's account first, while
// they ask for that for every track, or for the video once
// (accountStream), else the signed-out ways (signedOutWays), and as the
// account after YouTube asked to sign in (againAsAccount): once more, for
// a video whose stream found so it refused, or while they ask for that
// only then. A stream the signed-out ways find only because a refusal
// mark sent the video past the account is told so (pastMark). A failure
// tells how asking as the account went (asAccountFailure), and, when the
// account was refused too, keeps it from asking again for a while
// (markAsked).
func (r *Resolver) resolve(ctx context.Context, videoID string, quality Quality) (Stream, error) {
	once := r.takeOnce(videoID)
	s, first := r.accountStream(ctx, videoID, quality, asking{once: once})
	if first.took() {
		return quality.found(s), nil
	}
	s, err := r.signedOutWays(ctx, videoID, quality)
	if err == nil {
		s.pastMark = first.skip == accountMarked
		return quality.found(s), nil
	}
	s, again := r.againAsAccount(ctx, videoID, quality, err, once)
	if again.took() {
		return quality.found(s), nil
	}
	r.markAsked(videoID, quality, err, first, again)
	return Stream{}, r.asAccountFailure(videoID, quality, err, first, again)
}

// signedOutWays finds the stream of a video through the direct route, when
// the resolver has it, else with yt-dlp, quickly first (findWithYTDLP).
// The log tells when it took a while, and why and how yt-dlp found it,
// never the stream's URL, which carries the user's IP address.
func (r *Resolver) signedOutWays(ctx context.Context, videoID string, quality Quality) (Stream, error) {
	start := time.Now()
	// YouTube refused streams the visionOS ways found: the full run looks
	// first, when it asks as other clients, for fullFirstTimeout at most,
	// then they do, when it found none (refusedways.go).
	var full error
	if r.passesVisionOS(videoID) && r.asksOtherClients() {
		fctx, cancel := context.WithTimeout(ctx, fullFirstTimeout)
		s, err := r.ytdlp(fctx, videoID, quality)
		cancel()
		took := time.Since(start).Round(10 * time.Millisecond)
		switch {
		case err == nil:
			log.Printf("mixmusic: found the stream of %s with yt-dlp's full run in %s, as YouTube refused streams the visionOS ways found lately", videoID, took)
			return s, nil
		case ctx.Err() != nil:
			return Stream{}, err
		case !errors.Is(err, tools.ErrNoYTDLP) && !errors.Is(err, tools.ErrPhone):
			full = err
			log.Printf("mixmusic: yt-dlp's full run found no stream of %s in %s (%s); the visionOS ways look for it", videoID, took, err)
		}
	}
	var direct error
	if r.Direct != nil {
		s, err := r.direct(ctx, videoID, quality)
		if err == nil {
			if took := time.Since(start); took > slowResolve {
				log.Printf("mixmusic: found the stream of %s in %s, through YouTube's player API", videoID, took.Round(10*time.Millisecond))
			}
			s = s.found(RoutePlayerAPI, nil)
			if s.Surround != nil && s.Surround.URL == "" && !r.findsSurround() {
				log.Printf("mixmusic: YouTube has 5.1 surround audio of %s, which takes yt-dlp and a JavaScript runtime to play", videoID)
				s.Surround = nil
			}
			return s, nil
		}
		direct = err
	}
	s, run, err := r.findWithYTDLP(ctx, videoID, quality, direct, full)
	if err != nil {
		// Without yt-dlp, why YouTube gave the direct route no stream is
		// the better answer, when it is a plain one.
		var refused playabilityError
		if errors.Is(err, tools.ErrNoYTDLP) && errors.As(direct, &refused) {
			if plain, kind := plainError(refused.Reason); plain != "" {
				return Stream{}, failure{plain, kind}
			}
		}
		// A phone has no yt-dlp to try after the direct route: why it found
		// no stream is the answer, in plain words (phoneFailure).
		if errors.Is(err, tools.ErrPhone) && direct != nil {
			return Stream{}, phoneFailure(direct)
		}
		if direct != nil {
			return Stream{}, bothFailed{direct, err}
		}
		return Stream{}, err
	}
	took := time.Since(start).Round(10 * time.Millisecond)
	switch {
	case direct != nil:
		log.Printf("mixmusic: found the stream of %s in %s with yt-dlp's %s run in %s (%s)", videoID, took, run.name, run.took,
			strings.TrimPrefix(direct.Error(), "stream: "))
	case took > slowResolve:
		log.Printf("mixmusic: found the stream of %s in %s with yt-dlp's %s run in %s", videoID, took, run.name, run.took)
	}
	return s, nil
}

// direct asks the direct route for a stream. Where it is the only way
// (Direct.SetAlone), a try that runs out of its time or fails for the
// network is asked again, which asks YouTube for a new URL, up to
// aloneTries: one slow answer doesn't fail the track.
func (r *Resolver) direct(ctx context.Context, videoID string, quality Quality) (Stream, error) {
	tries, limit := 1, directTimeout
	if r.Direct.alone {
		tries, limit = aloneTries, aloneTimeout
	}
	var s Stream
	var err error
	for i := range tries {
		if i > 0 {
			log.Printf("mixmusic: YouTube's player API was too slow for %s (%v); asking again", videoID, loggable(err))
			t := time.NewTimer(aloneRetryWait)
			select {
			case <-t.C:
			case <-ctx.Done():
				t.Stop()
				return Stream{}, err
			}
		}
		dctx, cancel := context.WithTimeout(ctx, limit)
		s, err = r.Direct.Stream(dctx, videoID, quality)
		cancel()
		if err == nil || ctx.Err() != nil || !slowNetwork(err) {
			break
		}
	}
	return s, err
}

// aloneTimeout is _aloneTimeout, unless a test shortens it.
var aloneTimeout = _aloneTimeout

// aloneRetryWait is the pause before the direct route asks again, where it
// is the only way; tests shorten it.
var aloneRetryWait = 500 * time.Millisecond

// slowNetwork reports whether err tells that the network was too slow or
// failed, not that YouTube refused.
func slowNetwork(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || IsNetwork(err)
}

// phoneFailure is why a phone found no stream, of the error of the direct
// route, which is the only way there: the network was too slow (slowError),
// YouTube said why in plain words, YouTube gave no audio the engine plays,
// or it refused, which is the rest. None names yt-dlp, which phones lack.
func phoneFailure(direct error) error { return onPhone{phoneWhy(direct)} }

// onPhone is a phone's failure to find a stream. It is still tools.ErrPhone
// to errors.Is, for the downloads, which tell phones apart; the windows
// tell its reason.
type onPhone struct{ why error }

func (e onPhone) Error() string   { return e.why.Error() }
func (e onPhone) Unwrap() []error { return []error{e.why, tools.ErrPhone} }

// phoneWhy is the reason of phoneFailure.
func phoneWhy(direct error) error {
	var told playabilityError
	switch {
	case slowNetwork(direct):
		return slowError{direct}
	case errors.As(direct, &told):
		if plain, kind := plainError(told.Reason); plain != "" {
			return failure{plain, kind}
		}
		if !told.botCheck() {
			return noFormat
		}
	case errors.Is(direct, errNoStream), errors.Is(direct, errNoDirectURL), errors.Is(direct, errNoLiveStream):
		return noFormat
	}
	return refusedError{direct}
}

// noFormat is the failure of a video YouTube gave no audio of the engine
// plays; the windows tell it as ReasonNoFormat.
var noFormat = failure{"YouTube gave no audio for this track; updating yt-dlp in Settings › Playback often fixes it", nil}

// refusedError is a phone's direct route turned down: ReasonRefused.
type refusedError struct{ direct error }

func (e refusedError) Error() string        { return e.direct.Error() }
func (e refusedError) Unwrap() error        { return e.direct }
func (e refusedError) Is(target error) bool { return target == errExpired }

// slowError is why a phone found no stream: YouTube's player API, the only
// way there, didn't answer in time, or the network failed, even asked
// again. The windows tell it as ReasonStalled, in plain words.
type slowError struct{ direct error }

func (e slowError) Error() string        { return e.direct.Error() }
func (e slowError) Unwrap() error        { return e.direct }
func (e slowError) Is(target error) bool { return target == errStalled }

// findsSurround reports whether yt-dlp can find the 5.1 surround audio
// YouTube's player API tells only of: its URL plays once yt-dlp solved a
// challenge, which takes a JavaScript runtime. A resolver without tools,
// as in tests, runs a yt-dlp of its own.
func (r *Resolver) findsSurround() bool { return r.asksOtherClients() }

// asksOtherClients reports whether yt-dlp's full run asks YouTube as its
// default clients, with the JavaScript runtime that solves their
// challenge: without one, yt-dlp asks as the visionOS app alone, as the
// quick run does (refusedways.go).
func (r *Resolver) asksOtherClients() bool {
	if r.Tools == nil {
		return true
	}
	_, err := r.Tools.YTDLP()
	_, _, ok := r.Tools.JSRuntime()
	return err == nil && ok
}

// findSurround has yt-dlp find the 5.1 surround audio of a video, which
// YouTube's player API told only of.
func (r *Resolver) findSurround(ctx context.Context, videoID string, quality Quality) (Stream, error) {
	start := time.Now()
	s, err := r.ytdlp(ctx, videoID, quality)
	if err != nil {
		return Stream{}, err
	}
	if s.Surround == nil {
		return Stream{}, errNoSurround
	}
	log.Printf("mixmusic: found the 5.1 surround audio of %s in %s with yt-dlp", videoID, time.Since(start).Round(10*time.Millisecond))
	return *s.Surround, nil
}

// ytdlp asks yt-dlp for the stream of an audio key the full way: with its
// default clients and the JavaScript runtime, which find what the quick
// run can't, and the 5.1 surround audio, as the stream's Surround. It asks
// signed out, also when the user signed in to YouTube Music: with an
// account's cookies, YouTube answers yt-dlp with fewer streams, often none
// it can play, and it may flag the account for using yt-dlp. Only the
// user's own choice asks as their account, before it (accountStream).
func (r *Resolver) ytdlp(ctx context.Context, key string, quality Quality) (Stream, error) {
	videoID, want := SplitKey(key)
	args := []string{"-J", "--no-playlist", "-f", formatsFor(quality, formatIn(ctx), want)}
	if r.Tools != nil {
		args = append(args, r.Tools.YTDLPArgs(r.CacheDir)...)
	}
	args = append(args, "--", "https://music.youtube.com/watch?v="+videoID)
	out, err := r.Run(ctx, args...)
	if err != nil {
		return Stream{}, err
	}
	s, err := parseInfo(out)
	if err != nil {
		return Stream{}, err
	}
	return s.found(RouteFull, args), nil
}

// runYTDLP runs yt-dlp, turning its error output into the error.
func (r *Resolver) runYTDLP(ctx context.Context, args ...string) ([]byte, error) {
	path, err := r.Tools.YTDLP()
	if err != nil {
		return nil, err
	}
	var stderr strings.Builder
	cmd := proc.Command(ctx, path, args...)
	// The sign-in of the proxy of the settings, off the command line.
	cmd.Env = r.Tools.YTDLPEnv()
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if f := ytdlpFailure(stderr.String()); f != nil {
			return nil, f
		}
		return nil, fmt.Errorf("yt-dlp: %w", err)
	}
	return out, nil
}

// ytdlpFailure is the error yt-dlp printed last, in plain words when it is
// one of plainErrors, with its kind; nil when it printed none.
func ytdlpFailure(stderr string) error {
	msg := ytdlpError(stderr)
	if msg == "" {
		return nil
	}
	if plain, kind := plainError(msg); plain != "" {
		log.Printf("mixmusic: %s", msg)
		return failure{plain, kind}
	}
	// The proxy didn't answer, or refused the sign-in, which the windows
	// say naming it (sysproxy.Failed).
	if kind := sysproxy.YTDLPFailure(msg); kind != nil {
		return failure{msg, kind}
	}
	return failure{msg, networkKind(msg)}
}

// ytdlpError returns the last error line yt-dlp printed, without its
// prefixes.
func ytdlpError(stderr string) string {
	if line := tools.ErrorLine(stderr); line != "" {
		return "yt-dlp: " + line
	}
	return ""
}

// plainErrors say in plain words why yt-dlp found no stream, for the
// errors it reports most, by a part of yt-dlp's message, with their kind:
// the first that matches applies.
var plainErrors = []struct {
	match, plain string
	kind         error
}{
	{"not a bot", "YouTube asks to confirm this is not a bot; try again in a while", ErrThrottled},
	{"try again later", "YouTube is turning down requests from this network for now; try again in a while", ErrThrottled},
	{"confirm your age", "YouTube plays this track only to signed-in adults", ErrUnavailable},
	{"age-restricted", "YouTube plays this track only to signed-in adults", ErrUnavailable},
	{"inappropriate for some users", "YouTube plays this track only to signed-in adults", ErrUnavailable},
	// YouTube's LOGIN_REQUIRED of a video it plays only to signed-in
	// viewers, as M83's "Midnight City", rather than its check of bots.
	// The resolver tells what to change for the account to be asked
	// (asAccountFailure).
	{"please sign in", "YouTube plays this track only to signed-in viewers", ErrUnavailable},
	{"in your country", "this track is not available in your country", ErrUnavailable},
	{"private video", "this track is private", ErrUnavailable},
	{"members-only", "only the members of its channel can play this track", ErrUnavailable},
	{"join this channel", "only the members of its channel can play this track", ErrUnavailable},
	{"premium", "only YouTube Music Premium members can play this track", ErrUnavailable},
	{"requested format is not available", "YouTube gave no audio for this track; updating yt-dlp in Settings › Playback often fixes it", nil},
	{"video unavailable", "this track is no longer on YouTube Music", ErrUnavailable},
	{"this video is unavailable", "this track is no longer on YouTube Music", ErrUnavailable},
}

// plainError returns msg, an error of yt-dlp, in plain words, with its
// kind, or "" when it is not one of plainErrors.
func plainError(msg string) (string, error) {
	lower := strings.ToLower(msg)
	for _, e := range plainErrors {
		if strings.Contains(lower, e.match) {
			return e.plain, e.kind
		}
	}
	return "", nil
}

// networkErrors are parts of yt-dlp's messages when it couldn't reach
// YouTube, or YouTube didn't answer it.
var networkErrors = []string{"unable to download", "urlopen error", "timed out", "connection reset", "connection refused",
	"getaddrinfo", "name resolution", "network is unreachable"}

// networkKind is ErrNetwork when msg, an error of yt-dlp, tells that it
// couldn't reach YouTube, else nil.
func networkKind(msg string) error {
	lower := strings.ToLower(msg)
	for _, m := range networkErrors {
		if strings.Contains(lower, m) {
			return ErrNetwork
		}
	}
	return nil
}

// failure is why no stream was found, in the words the player shows, and
// its kind, if known.
type failure struct {
	msg  string
	kind error
}

func (f failure) Error() string { return f.msg }
func (f failure) Unwrap() error { return f.kind }

// info is what yt-dlp prints of a video with one format selected: the
// fields of that format, and the formats of the video.
type info struct {
	ytFormat
	Duration float64 `json:"duration"`
	// LiveStatus is "is_live" for a live video, as it goes on, whose
	// stream comes over Protocol "m3u8_native": an HLS media playlist.
	LiveStatus string     `json:"live_status"`
	Formats    []ytFormat `json:"formats"`
}

// ytFormat is what yt-dlp prints of a format.
type ytFormat struct {
	FormatID      string  `json:"format_id"`
	URL           string  `json:"url"`
	Ext           string  `json:"ext"`
	Protocol      string  `json:"protocol"`
	ACodec        string  `json:"acodec"`
	VCodec        string  `json:"vcodec"`
	ABR           float64 `json:"abr"`
	AudioChannels int     `json:"audio_channels"`
	// Language is the language of the format's audio track, as YouTube's
	// ID of it tells it, "-desc" after it for an audio description: an
	// AudioTrack's ID, "" when a video has one track.
	Language string `json:"language"`
	// FormatNote names the format's audio track, as "Spanish (US), low",
	// and of a format of YouTube's HLS manifest, whether YouTube dubbed it
	// itself: "es-US - dubbed-auto".
	FormatNote string `json:"format_note"`
	// LanguagePreference ranks the audio track: 10 for the original, 5 for
	// YouTube's default, -1 for any other, -10 for an audio description;
	// 0 when a video has one track and yt-dlp tells none.
	LanguagePreference int               `json:"language_preference"`
	Filesize           int64             `json:"filesize"`
	FilesizeApprox     int64             `json:"filesize_approx"`
	Headers            map[string]string `json:"http_headers"`
	AvailableAt        float64           `json:"available_at"` // Unix seconds
	// HasDRM is true, false or "maybe".
	HasDRM any `json:"has_drm"`
	// Width, Height, FPS and TBR are a video format's, which the now
	// playing page shows the picture of (ytdlpVideos).
	Width  int     `json:"width"`
	Height int     `json:"height"`
	FPS    float64 `json:"fps"`
	TBR    float64 `json:"tbr"`
}

// surroundRank ranks the codecs of the 5.1 surround formats the engine
// plays, as they are named: AC-3 first, whose decoding the tests check
// whole, then E-AC-3; 0 for any other.
func surroundRank(codec string) int {
	switch strings.ToLower(codec) {
	case "ac-3", "ac3":
		return 2
	case "ec-3", "eac3":
		return 1
	}
	return 0
}

// surround reports whether f is a 5.1 surround format the engine plays:
// AC-3 or E-AC-3 in MP4, of six channels, of the original dynamics,
// unencrypted, whole, over plain HTTPS.
func (f ytFormat) surround() bool {
	return surroundRank(f.ACodec) > 0 && f.AudioChannels == 6 && (f.VCodec == "" || f.VCodec == "none") &&
		(f.Ext == "m4a" || f.Ext == "mp4") && (f.Protocol == "" || f.Protocol == "https") &&
		f.URL != "" && f.HasDRM != true && f.HasDRM != "maybe" && !strings.Contains(f.FormatID, "drc")
}

// betterSurround reports whether the surround format f is a better pick
// than o: of a better audio track, then of a better codec, then of more
// bits.
func (f ytFormat) betterSurround(o ytFormat) bool {
	switch {
	case f.LanguagePreference != o.LanguagePreference:
		return f.LanguagePreference > o.LanguagePreference
	case surroundRank(f.ACodec) != surroundRank(o.ACodec):
		return surroundRank(f.ACodec) > surroundRank(o.ACodec)
	}
	return f.ABR > o.ABR
}

// stream returns the Stream of f, of a video of duration seconds.
func (f ytFormat) stream(duration float64) Stream {
	s := Stream{
		URL:      f.URL,
		Header:   http.Header{},
		MimeType: mimeType(f.Ext, f.ACodec),
		Size:     f.Filesize,
		Duration: time.Duration(duration * float64(time.Second)),
		Codec:    f.ACodec,
		Bitrate:  f.ABR,
		Expires:  expiry(f.URL),
	}
	for k, v := range f.Headers {
		s.Header.Set(k, v)
	}
	if f.AvailableAt > 0 {
		s.Available = monotonic(time.UnixMilli(int64(math.Round(f.AvailableAt * 1000))))
	}
	return s
}

// monotonic returns t, a time the wall clock tells, with a reading of the
// monotonic clock too, which timers run on: the waits for it (served) and
// the checks of it (SurroundReady) both read that one then. The wall clock
// can run behind it, as Windows slews it to the network's time, and a
// timer for the wall clock's distance to t would end before the wall clock
// tells t came.
func monotonic(t time.Time) time.Time {
	now := time.Now()
	return now.Add(t.Sub(now.Round(0)))
}

// parseInfo reads the stream of yt-dlp's -J output.
func parseInfo(out []byte) (Stream, error) {
	var in info
	if err := json.Unmarshal(out, &in); err != nil {
		return Stream{}, fmt.Errorf("yt-dlp: unexpected output: %w", err)
	}
	if in.URL == "" {
		return Stream{}, errors.New("yt-dlp found no audio stream")
	}
	if strings.HasPrefix(in.Protocol, "m3u8") {
		// The engine plays HLS only as a live stream goes on.
		if in.LiveStatus != "is_live" {
			return Stream{}, errors.New("YouTube gave no audio for this track that MixMusic plays")
		}
		s := Stream{URL: in.URL, Header: http.Header{}, MimeType: "audio/aac", Codec: "mp4a.40.2", Expires: expiry(in.URL), Live: true}
		for k, v := range in.Headers {
			s.Header.Set(k, v)
		}
		return s, nil
	}
	s := in.ytFormat.stream(in.Duration)
	s.Videos = ytdlpVideos(in.Formats)
	s.Tracks = ytdlpTracks(in.Formats)
	if in.Language != ytdlpOriginal(in.Formats) {
		s.Track = in.Language
	}
	// The 5.1 surround beside it, of its audio track, of the best codec,
	// then the most bits.
	var best *ytFormat
	for i, f := range in.Formats {
		if !f.surround() || f.Language != in.Language {
			continue
		}
		if best == nil || f.betterSurround(*best) {
			best = &in.Formats[i]
		}
	}
	if best != nil {
		sur := best.stream(in.Duration)
		sur.Track, sur.Tracks = s.Track, s.Tracks
		s.Surround = &sur
	}
	// The AAC beside an Opus stream, of its audio track, of the original
	// dynamics, then the most bits.
	if !strings.HasPrefix(s.MimeType, "audio/mp4") {
		var aac *ytFormat
		for i, f := range in.Formats {
			if f.aacLC() && f.Language == in.Language && (aac == nil || f.betterAAC(*aac)) {
				aac = &in.Formats[i]
			}
		}
		if aac != nil {
			a := aac.stream(in.Duration)
			a.Track, a.Tracks = s.Track, s.Tracks
			s.AAC = &a
		}
	}
	return s, nil
}

// audioOnly reports whether f is a format of audio alone, served whole
// over plain HTTPS, as the engine plays them.
func (f ytFormat) audioOnly() bool {
	return (f.VCodec == "" || f.VCodec == "none") && f.ACodec != "" && f.ACodec != "none" &&
		(f.Protocol == "" || f.Protocol == "https") && f.URL != ""
}

// ytdlpOriginal returns the language of the original audio track of a
// video, of the formats yt-dlp lists: of the highest language preference,
// as the tiers of formats rank them, of two the lower; "" for a video of
// one track.
func ytdlpOriginal(formats []ytFormat) string {
	best, pref, found := "", 0, false
	for _, f := range formats {
		if !f.audioOnly() || f.Language == "" {
			continue
		}
		if !found || f.LanguagePreference > pref || f.LanguagePreference == pref && f.Language < best {
			best, pref, found = f.Language, f.LanguagePreference, true
		}
	}
	return best
}

// ytdlpTracks returns the audio tracks of a video, of the formats yt-dlp
// lists, the original first: nil for a video of one. yt-dlp tells an
// audio description by its language preference, and YouTube's own dubs
// only in the names of the formats of YouTube's HLS manifest, which the
// full run reads and the quick run skips: a dub it doesn't tell is
// Dubbed.
func ytdlpTracks(formats []ytFormat) []AudioTrack {
	original := ytdlpOriginal(formats)
	auto := map[string]bool{}
	for _, f := range formats {
		if strings.HasPrefix(f.Protocol, "m3u8") && strings.HasSuffix(f.FormatNote, " - dubbed-auto") {
			auto[f.Language] = true
		}
	}
	var tracks []AudioTrack
	for _, f := range formats {
		if !f.audioOnly() || !ValidTrack(f.Language) || slices.ContainsFunc(tracks, func(t AudioTrack) bool { return t.ID == f.Language }) {
			continue
		}
		name, _, _ := strings.Cut(f.FormatNote, ", ")
		name = strings.TrimSuffix(strings.TrimSuffix(name, " (default)"), " (original)")
		t := AudioTrack{ID: f.Language, Kind: TrackDubbed, Name: name}
		switch {
		case f.Language == original:
			t.Kind = TrackOriginal
		case f.LanguagePreference <= -10 || strings.HasSuffix(f.Language, descSuffix):
			t.Kind = TrackDescription
		case auto[f.Language]:
			t.Kind = TrackAutoDubbed
		}
		tracks = append(tracks, t)
	}
	if len(tracks) < 2 {
		return nil
	}
	return sortTracks(tracks)
}

// aacLC reports whether f is stereo or mono AAC-LC in MP4, as itag 140 is,
// unencrypted, whole, over plain HTTPS.
func (f ytFormat) aacLC() bool {
	return f.ACodec == "mp4a.40.2" && f.AudioChannels <= 2 && (f.VCodec == "" || f.VCodec == "none") &&
		(f.Ext == "m4a" || f.Ext == "mp4") && (f.Protocol == "" || f.Protocol == "https") &&
		f.URL != "" && f.HasDRM != true && f.HasDRM != "maybe"
}

// betterAAC reports whether the AAC format f is a better pick than o: of a
// better audio track, then of the original dynamics, then of more bits.
func (f ytFormat) betterAAC(o ytFormat) bool {
	fd, od := strings.Contains(f.FormatID, "drc"), strings.Contains(o.FormatID, "drc")
	switch {
	case f.LanguagePreference != o.LanguagePreference:
		return f.LanguagePreference > o.LanguagePreference
	case fd != od:
		return !fd
	}
	return f.ABR > o.ABR
}

// mimeType returns the content type of a stream of a container and codec.
func mimeType(ext, codec string) string {
	switch {
	case ext == "webm" && codec != "":
		return `audio/webm; codecs="` + codec + `"`
	case ext == "webm":
		return "audio/webm"
	case ext == "m4a" || ext == "mp4":
		return "audio/mp4"
	case ext == "mp3":
		return "audio/mpeg"
	}
	return "application/octet-stream"
}

// expiry reads when a googlevideo URL expires, from its expire parameter,
// or, in the URL of an HLS playlist, its path's expire segment; in six
// hours when it has neither.
func expiry(raw string) time.Time {
	if u, err := url.Parse(raw); err == nil {
		if sec, err := strconv.ParseInt(u.Query().Get("expire"), 10, 64); err == nil {
			return time.Unix(sec, 0)
		}
		if _, rest, ok := strings.Cut(u.Path, "/expire/"); ok {
			v, _, _ := strings.Cut(rest, "/")
			if sec, err := strconv.ParseInt(v, 10, 64); err == nil {
				return time.Unix(sec, 0)
			}
		}
	}
	return time.Now().Add(6 * time.Hour)
}
