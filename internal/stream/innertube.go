package stream

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The client the direct route asks YouTube's player API as: YouTube's app
// for visionOS. YouTube answers it, signed out, with Opus streams that play
// at once: their URLs need no challenge solved, and its answers carry no
// pre-roll ad, for which YouTube holds the streams of other clients back.
// When YouTube changes what it asks of this client, these change with it.
const (
	visionName    = "VISIONOS"
	visionVersion = "1.02"
	// visionNumber is visionName's number, for the headers.
	visionNumber = "101"
	visionAgent  = "Mozilla/5.0 (Macintosh; Intel Mac OS X 15_7_3) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15"
	visionMake   = "Apple"
	visionModel  = "RealityDevice17,1"
	visionOS     = "visionOS"
	visionOSVer  = "26.5.23O471"
)

// The client the direct route asks, beside the visionOS one, whether a
// video has 5.1 surround audio: YouTube's app for Samsung's TVs, which
// YouTube tells of the AC-3 and E-AC-3 streams it lists to the visionOS
// app none of. Their URLs need a challenge solved first, which only
// yt-dlp does, as its tv_samsung client: the route learns from it only
// that they are there. These change with yt-dlp's.
const (
	tvName    = "TVHTML5"
	tvVersion = "5.20260707"
	// tvNumber is tvName's number, for the headers.
	tvNumber = "7"
	tvAgent  = "Mozilla/5.0 (SMART-TV; Linux; Tizen 2.4.0) AppleWebKit/538.1 (KHTML, like Gecko) Version/2.4.0 TV Safari/538.1"
	tvMake   = "Samsung"
	tvModel  = "UKS9800"
	tvOS     = "Tizen"
	tvOSVer  = "2.4.0"
)

// apiClient is a client of YouTube's API the route asks as.
type apiClient struct {
	name, version, number, agent, deviceMake, deviceModel, os, osVersion string
}

var (
	visionClient = apiClient{visionName, visionVersion, visionNumber, visionAgent, visionMake, visionModel, visionOS, visionOSVer}
	tvClient     = apiClient{tvName, tvVersion, tvNumber, tvAgent, tvMake, tvModel, tvOS, tvOSVer}
)

// signatureTimestamp is the version of YouTube's web player the TV client
// tells it plays in, without which YouTube answers it that the page needs
// to be reloaded: the day the version came out, in days since 1970, as
// yt-dlp reads it from the player's code. YouTube takes the versions of
// the last few months, so the route tells that of a week ago, rather than
// load the player's 3 MB.
func signatureTimestamp(now time.Time) int { return int(now.Unix()/(24*60*60)) - 7 }

// innertubeURL is the origin of YouTube's player API.
const innertubeURL = "https://www.youtube.com"

const (
	// visitorTTL is how long the direct route goes on with one visitor ID.
	visitorTTL = 6 * time.Hour
	// directTimeout bounds the direct route, so that an answer that doesn't
	// come leaves yt-dlp the time to find the stream.
	directTimeout = 4 * time.Second
	// _aloneTimeout bounds a try of the direct route where it is the only
	// way (Direct.SetAlone): a phone on a slow network needs more than
	// directTimeout, and has no yt-dlp to wait for. aloneTries is how many
	// tries a stream gets, each asking YouTube for a new URL.
	_aloneTimeout = 20 * time.Second
	aloneTries    = 3
	// After pauseAfter refusals in a row, the direct route rests, a few
	// minutes at first (directrest.go), and the TV client for pauseFor:
	// yt-dlp alone finds streams meanwhile.
	pauseAfter = 3
	pauseFor   = 30 * time.Minute
)

var (
	// errDirectPaused is returned while the direct route rests.
	errDirectPaused = errors.New("stream: YouTube's player API refused the last streams; resting")
	// errRefused is returned when the media server refuses a stream URL
	// YouTube's player API just gave.
	errRefused = errors.New("stream: YouTube's media server refused the stream")
	// errNoStream is returned for a video with no Opus or AAC-LC stream
	// the engine plays, and errNoDirectURL for one whose streams of them
	// all need what only yt-dlp does: a signature or a challenge solved.
	errNoStream    = errors.New("stream: YouTube's player API gave no Opus or AAC-LC stream")
	errNoDirectURL = errors.New("stream: YouTube's player API gave no Opus or AAC-LC stream that plays as given")
	// errNoLiveStream is returned for a live video whose HLS playlists list
	// no audio of liveFormats.
	errNoLiveStream = errors.New("stream: YouTube's player API gave no HLS audio of the live stream")
	// errBadAnswer is returned for an answer the direct route can't read.
	errBadAnswer = errors.New("stream: unexpected answer of YouTube's player API")
	// ErrNoLoudness is returned when YouTube tells no loudness of a video.
	ErrNoLoudness = errors.New("stream: YouTube tells no loudness of this video")
)

// apiStatusError is returned when YouTube's player API answers with an
// HTTP status other than 200.
type apiStatusError int

func (e apiStatusError) Error() string {
	return fmt.Sprintf("stream: YouTube's player API answered HTTP %d", int(e))
}

// playabilityError is why YouTube's player API gave no streams of a video,
// as it said.
type playabilityError struct{ Status, Reason string }

func (e playabilityError) Error() string {
	if e.Reason == "" {
		return "stream: YouTube's player API answered " + e.Status
	}
	return "stream: YouTube's player API answered " + e.Status + ": " + e.Reason
}

// botCheck tells whether YouTube asks to confirm this is not a bot, which it
// asks of a visitor ID it does not trust.
func (e playabilityError) botCheck() bool {
	return e.Status == "LOGIN_REQUIRED" && strings.Contains(strings.ToLower(e.Reason), "not a bot")
}

// refusal tells whether err says that YouTube no longer gives the direct
// route streams, rather than that a video has none for it, or that the
// network failed: refusals in a row pause the route.
func refusal(err error) bool {
	var status apiStatusError
	var playability playabilityError
	return errors.Is(err, errRefused) || errors.Is(err, errNoDirectURL) || errors.Is(err, errBadAnswer) ||
		errors.As(err, &status) || errors.As(err, &playability) && playability.botCheck()
}

// Direct finds the audio streams of videos by asking YouTube's player API
// itself, as YouTube's visionOS app, signed out: in a fraction of the time
// yt-dlp takes, and with streams YouTube serves at once. YouTube gives it
// no streams of some videos, such as those made for children, which yt-dlp
// still finds. It asks as YouTube's TV app too, beside, whether a video
// has 5.1 surround audio, whose URL yt-dlp finds, and tells of it with the
// stream or, without waiting for it, after it. Its methods are safe for
// concurrent use.
type Direct struct {
	// HTTP asks the API, and the media server whether it serves a stream.
	HTTP *http.Client
	// BaseURL is the API's origin, replaced in tests.
	BaseURL string
	// now tells the time; tests replace it.
	now func() time.Time
	// media sends the checks of streams, to their other servers too.
	media mediaServers
	// alone is set where no yt-dlp finds the streams the route doesn't, on
	// phones (SetAlone).
	alone bool

	mu sync.Mutex
	// visitor is the visitor ID YouTube gave the route, since visitorAt.
	// It lives in memory only, and is never the signed-in session's, so
	// that what the route asks can't be tied to the account, nor to other
	// runs.
	visitor   string
	visitorAt time.Time
	asking    *visitorCall // the request of a visitor ID under way, or nil
	// rest is how the route rests after refusals in a row (directrest.go).
	rest restState
	// tvRefused counts the TV client's refusals in a row; it isn't asked
	// until tvPausedUntil.
	tvRefused     int
	tvPausedUntil time.Time
}

// visitorCall is a request of a visitor ID, shared by every stream that
// waits for it.
type visitorCall struct {
	done chan struct{}
	id   string
	err  error
}

// NewDirect returns the direct route to YouTube's player API.
func NewDirect() *Direct {
	// The default transport, which the proxy's client uses too, keeps the
	// connection the check opened to the media server for its requests.
	return &Direct{HTTP: &http.Client{Timeout: 8 * time.Second}, BaseURL: innertubeURL, now: time.Now}
}

// SetAlone tells the route that nothing else finds streams, as on phones,
// which run no yt-dlp (#887): it gets aloneTimeout for each try, the
// resolver tries again when one runs out of its time or the network
// fails (aloneTries), and a slow network never rests it (#1246).
func (d *Direct) SetAlone() {
	d.alone = true
	if d.HTTP != nil && d.HTTP.Timeout > 0 {
		d.HTTP.Timeout = max(d.HTTP.Timeout, aloneTimeout)
	}
}

func (d *Direct) stream(ctx context.Context, key string, q Quality) (Stream, error) {
	videoID, want := SplitKey(key)
	// The TV client is asked at once, beside, whether the video has 5.1
	// surround audio. The stream doesn't wait for its answer: one that
	// comes after it goes with it (Stream.later), and the request is given
	// up when no stream is found.
	tv, stop := d.askTV(ctx, key)
	handed := false
	defer func() {
		if !handed {
			stop()
		}
	}()
	ans, err := d.answer(ctx, videoID)
	if err != nil {
		return Stream{}, err
	}
	if ans.VideoDetails.IsLive {
		return d.live(ctx, ans.StreamingData.HLSManifestURL, q)
	}
	formats := ans.StreamingData.AdaptiveFormats
	length := time.Duration(ans.VideoDetails.LengthSeconds) * time.Second
	f, err := pickAudio(formats, q, formatIn(ctx), length, want)
	if err != nil {
		return Stream{}, err
	}
	track := f.trackID()
	st := f.stream()
	st.Loudness, st.Measured = ans.loudness(&f, track)
	st.Tracks = directTracks(formats, length)
	if track != chosenTrack(formats, length, "") {
		st.Track = track
	}
	st.Videos = directVideos(formats, length)
	if err := d.check(ctx, &st); err != nil {
		return Stream{}, err
	}
	// The AAC beside an Opus stream, of its track, unchecked, for a cast
	// device that plays no WebM.
	if f.opus() {
		if af, ok, _ := pickOf(formats, QualityBest, length, track, playerFormat.aacLC); ok {
			aac := af.stream()
			aac.Loudness, aac.Measured = ans.loudness(&af, track)
			aac.Track, aac.Tracks = st.Track, st.Tracks
			st.AAC = &aac
		}
	}
	// The 5.1 surround beside it, of its track, unchecked: few play it,
	// and its first request tells if YouTube refuses it. YouTube lists
	// none to the visionOS app, of the videos seen: the TV client tells of
	// it then.
	if sf, ok := pickSurround(formats, length, true, track); ok {
		sur := sf.stream()
		sur.Loudness, sur.Measured = ans.loudness(&sf, track)
		sur.Track, sur.Tracks = st.Track, st.Tracks
		st.Surround = &sur
	} else if tv != nil {
		// The TV client's 5.1 audio, without a URL, when its answer came
		// already, as it mostly does: else it goes with the stream.
		if sur, came := tv.now(); came {
			st.Surround = sur
		} else {
			st.later, handed = tv, true
		}
	}
	return st, nil
}

// askTV asks the TV client whether a video has 5.1 surround audio, in the
// track of its audio key, unless it rests, and returns where its answer
// comes, nil while it rests, with what gives the request up. The request
// isn't ctx's: it goes on after the stream was found, for surroundTimeout
// at most. Its answer tells the 5.1 audio's stream, without a URL, or nil
// when the video has none, and is counted as it comes.
func (d *Direct) askTV(ctx context.Context, key string) (*toldLater, context.CancelFunc) {
	d.mu.Lock()
	resting := d.now().Before(d.tvPausedUntil)
	d.mu.Unlock()
	if resting {
		return nil, func() {}
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), surroundTimeout)
	told := &toldLater{done: make(chan struct{})}
	go func() {
		defer cancel()
		s, err := d.tvSurround(ctx, key)
		d.countTV(err)
		told.surround = s
		close(told.done)
	}()
	return told, cancel
}

// countTV takes in how asking the TV client went, and has it rest after
// pauseAfter refusals in a row, as YouTube may have changed what it asks
// of the client: the videos found meanwhile have no 5.1 audio.
func (d *Direct) countTV(err error) {
	var status apiStatusError
	var playability playabilityError
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case err == nil:
		d.tvRefused = 0
	case errors.Is(err, errBadAnswer) || errors.As(err, &status) || errors.As(err, &playability):
		d.tvRefused++
		if d.tvRefused >= pauseAfter {
			d.tvRefused = 0
			d.tvPausedUntil = d.now().Add(pauseFor)
			log.Printf("mixmusic: YouTube's player API refused the TV app %d times in a row (%s); it isn't asked of 5.1 surround audio for %d minutes",
				pauseAfter, strings.TrimPrefix(err.Error(), "stream: "), int(pauseFor/time.Minute))
		}
	}
}

// tvSurround asks YouTube's player API, as the TV client, for the 5.1
// surround audio of a video, in the track of its audio key the visionOS
// client's stream is of (chosenTrack): of the formats it lists, the one
// pickSurround picks, without its URL, which only yt-dlp makes play; nil
// when it lists none. Without a visitor ID, which YouTube asks of the
// client, it isn't asked.
func (d *Direct) tvSurround(ctx context.Context, key string) (*Stream, error) {
	videoID, want := SplitKey(key)
	visitor, err := d.visitorID(ctx)
	if err != nil {
		return nil, nil
	}
	var ans playerAnswer
	sts := map[string]any{"signatureTimestamp": signatureTimestamp(d.now())}
	if err := d.call(ctx, tvClient, "player", playerBody(videoID, sts), visitor, &ans); err != nil {
		return nil, err
	}
	if s := ans.status(); s.Status != "OK" {
		return nil, s
	}
	if ans.VideoDetails.VideoID != videoID {
		return nil, fmt.Errorf("%w: the streams of another video", errBadAnswer)
	}
	formats := ans.StreamingData.AdaptiveFormats
	length := time.Duration(ans.VideoDetails.LengthSeconds) * time.Second
	track := chosenTrack(formats, length, want)
	f, ok := pickSurround(formats, length, false, track)
	if !ok {
		return nil, nil
	}
	s := f.stream()
	s.URL, s.Header = "", http.Header{}
	s.Loudness, s.Measured = ans.loudness(&f, track)
	s.Tracks = directTracks(formats, length)
	if track != chosenTrack(formats, length, "") {
		s.Track = track
	}
	return &s, nil
}

// live returns the stream of a live video in quality q: the HLS media
// playlist of its audio of liveFormats that the master playlist at master
// lists, once the media server answered for it. A live stream's audio is
// of no loudness YouTube measured.
func (d *Direct) live(ctx context.Context, master string, q Quality) (Stream, error) {
	if master == "" {
		return Stream{}, errNoLiveStream
	}
	text, base, err := d.playlist(ctx, master)
	if err != nil {
		return Stream{}, err
	}
	renditions, err := audioRenditions(text, base)
	if err != nil {
		return Stream{}, fmt.Errorf("%w: %v", errBadAnswer, err)
	}
	for _, itag := range liveFormats[q] {
		uri := renditions[itag]
		if uri == "" {
			continue
		}
		// Its first load fails here, where yt-dlp can still find the
		// stream, rather than in the player.
		text, base, err := d.playlist(ctx, uri)
		if err != nil {
			return Stream{}, err
		}
		if _, err := parseMediaPlaylist(text, base); err != nil {
			return Stream{}, fmt.Errorf("%w: %v", errBadAnswer, err)
		}
		s := Stream{URL: uri, Header: http.Header{}, MimeType: "audio/aac", Codec: "mp4a.40.2", Expires: expiry(uri), Live: true}
		s.Header.Set("User-Agent", visionAgent)
		return s, nil
	}
	return Stream{}, errNoLiveStream
}

// maxPlaylist bounds the playlists the live route reads: YouTube's of a
// live stream hold an hour of segments, of some 900 kB, which come
// compressed to some 12 kB.
const maxPlaylist = 16 << 20

// playlist fetches the HLS playlist at rawURL, as the media server serves
// it to the visionOS client, and returns it with its URL, which its URIs
// are relative to.
func (d *Direct) playlist(ctx context.Context, rawURL string) (string, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", nil, fmt.Errorf("%w: a playlist URL that doesn't parse", errBadAnswer)
	}
	req.Header.Set("User-Agent", visionAgent)
	res, err := d.HTTP.Do(req)
	if err != nil {
		// The error quotes the URL, which carries the user's IP address.
		return "", nil, fmt.Errorf("stream: loading the live stream's playlist: %w", loggable(err))
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden, http.StatusGone:
		return "", nil, errRefused
	default:
		return "", nil, statusError(res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxPlaylist))
	if err != nil {
		return "", nil, fmt.Errorf("stream: loading the live stream's playlist: %w", loggable(err))
	}
	return string(b), req.URL, nil
}

// Loudness asks YouTube how loud the audio of an audio key is: the
// integrated loudness of its audio, in LKFS, as YouTube measured it: of
// the video, for its original audio, else of the track the key asks for,
// as each dub has its own. Streams of the direct route carry it already;
// this is for those yt-dlp found. It returns ErrNoLoudness when YouTube
// gave no measure, as of videos it gives the route no streams of.
func (d *Direct) Loudness(ctx context.Context, key string) (float64, error) {
	videoID, want := SplitKey(key)
	ans, err := d.answer(ctx, videoID)
	var refused playabilityError
	if errors.As(err, &refused) {
		return 0, ErrNoLoudness
	}
	if err != nil {
		return 0, err
	}
	formats := ans.StreamingData.AdaptiveFormats
	length := time.Duration(ans.VideoDetails.LengthSeconds) * time.Second
	track := chosenTrack(formats, length, want)
	var f *playerFormat
	if track != chosenTrack(formats, length, "") {
		// Of a dub, the measure of a stream of it comes first.
		for i, af := range formats {
			if af.trackID() == track && strings.HasPrefix(af.MimeType, "audio/") && !af.IsDrc {
				f = &formats[i]
				break
			}
		}
	}
	if v, ok := ans.loudness(f, track); ok {
		return v, nil
	}
	return 0, ErrNoLoudness
}

// answer returns the answer of YouTube's player API about a video, when it
// gave the video's streams.
func (d *Direct) answer(ctx context.Context, videoID string) (playerAnswer, error) {
	visitor, err := d.visitorID(ctx)
	if err != nil && ctx.Err() != nil {
		return playerAnswer{}, err
	}
	// Without a visitor ID it trusts, YouTube asks to confirm this is not
	// a bot. Its answer carries a new one, which passes; else the route
	// asks for one again.
	ans, err := d.player(ctx, videoID, visitor)
	if err == nil && ans.status().botCheck() {
		d.dropVisitor(visitor)
		fresh := ans.ResponseContext.VisitorData
		if fresh == "" || fresh == visitor {
			fresh, err = d.visitorID(ctx)
		}
		visitor = fresh
		if err == nil {
			ans, err = d.player(ctx, videoID, visitor)
		}
	}
	if err != nil {
		return playerAnswer{}, err
	}
	s := ans.status()
	if !s.botCheck() {
		d.keepVisitor(cmp.Or(ans.ResponseContext.VisitorData, visitor))
	}
	if s.Status != "OK" {
		return playerAnswer{}, s
	}
	if ans.VideoDetails.VideoID != videoID {
		return playerAnswer{}, fmt.Errorf("%w: the streams of another video", errBadAnswer)
	}
	return ans, nil
}

// visitorID returns the route's visitor ID, asking YouTube for one when it
// has none, or an old one. Streams found at once share one request.
func (d *Direct) visitorID(ctx context.Context) (string, error) {
	d.mu.Lock()
	if d.visitor != "" && d.now().Sub(d.visitorAt) < visitorTTL {
		v := d.visitor
		d.mu.Unlock()
		return v, nil
	}
	call := d.asking
	if call == nil {
		call = &visitorCall{done: make(chan struct{})}
		d.asking = call
		go func() {
			// Not the caller's context: other streams may wait for it.
			ctx, cancel := context.WithTimeout(context.Background(), directTimeout)
			defer cancel()
			id, err := d.askVisitor(ctx)
			d.mu.Lock()
			call.id, call.err = id, err
			if err == nil {
				d.visitor, d.visitorAt = id, d.now()
			}
			d.asking = nil
			d.mu.Unlock()
			close(call.done)
		}()
	}
	d.mu.Unlock()
	select {
	case <-call.done:
		return call.id, call.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// keepVisitor keeps the visitor ID of an answer YouTube played.
func (d *Direct) keepVisitor(id string) {
	if id == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.visitor != id {
		d.visitor, d.visitorAt = id, d.now()
	}
}

// dropVisitor forgets a visitor ID YouTube no longer trusts.
func (d *Direct) dropVisitor(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.visitor == id {
		d.visitor = ""
	}
}

// askVisitor asks YouTube for a visitor ID.
func (d *Direct) askVisitor(ctx context.Context) (string, error) {
	var ans struct {
		ResponseContext struct {
			VisitorData string `json:"visitorData"`
		} `json:"responseContext"`
	}
	if err := d.call(ctx, visionClient, "visitor_id", nil, "", &ans); err != nil {
		return "", err
	}
	if ans.ResponseContext.VisitorData == "" {
		return "", fmt.Errorf("%w: no visitor ID", errBadAnswer)
	}
	return ans.ResponseContext.VisitorData, nil
}

// player asks YouTube's player API, as the visionOS client, for the
// streams of a video.
func (d *Direct) player(ctx context.Context, videoID, visitor string) (playerAnswer, error) {
	var ans playerAnswer
	err := d.call(ctx, visionClient, "player", playerBody(videoID, map[string]any{}), visitor, &ans)
	return ans, err
}

// playerBody is what the route asks the player endpoint of a video, with
// playback, what its client tells of the player it plays in.
func playerBody(videoID string, playback map[string]any) map[string]any {
	playback["html5Preference"] = "HTML5_PREF_WANTS"
	return map[string]any{
		"videoId":         videoID,
		"playbackContext": map[string]any{"contentPlaybackContext": playback},
		"contentCheckOk":  true,
		"racyCheckOk":     true,
	}
}

// call posts body, with the context of client c, to an endpoint of
// YouTube's API, and reads its answer into out. It sends no cookie and no
// account: the route asks signed out.
func (d *Direct) call(ctx context.Context, c apiClient, endpoint string, body map[string]any, visitor string, out any) error {
	client := map[string]any{
		"clientName":       c.name,
		"clientVersion":    c.version,
		"deviceMake":       c.deviceMake,
		"deviceModel":      c.deviceModel,
		"osName":           c.os,
		"osVersion":        c.osVersion,
		"userAgent":        c.agent,
		"hl":               "en",
		"timeZone":         "UTC",
		"utcOffsetMinutes": 0,
	}
	if visitor != "" {
		client["visitorData"] = visitor
	}
	payload := map[string]any{"context": map[string]any{"client": client}}
	for k, v := range body {
		payload[k] = v
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	u := strings.TrimRight(d.BaseURL, "/") + "/youtubei/v1/" + endpoint + "?prettyPrint=false"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", c.agent)
	req.Header.Set("Origin", innertubeURL)
	req.Header.Set("X-YouTube-Client-Name", c.number)
	req.Header.Set("X-YouTube-Client-Version", c.version)
	if visitor != "" {
		req.Header.Set("X-Goog-Visitor-Id", visitor)
	}
	res, err := d.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("stream: asking YouTube's player API: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return apiStatusError(res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return fmt.Errorf("stream: reading YouTube's player API: %w", err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%w: %v", errBadAnswer, err)
	}
	return nil
}

// check asks the media server for the last byte of a stream, so that a
// URL it refuses fails here, where yt-dlp can still find the stream, and
// not in the player. The first byte wouldn't tell: of the streams it gave
// some visitor IDs, YouTube serves only the first minute or so, and
// refuses the rest (#1323). A stream whose format didn't tell its size
// has its first byte asked for first, whose answer tells it. When the
// stream's server can't be reached, it asks the stream's other servers,
// and the stream goes on with the one that answered.
func (d *Direct) check(ctx context.Context, s *Stream) error {
	if s.Size == 0 {
		if err := d.checkByte(ctx, s, 0); err != nil || s.Size <= 1 {
			return err
		}
	}
	return d.checkByte(ctx, s, s.Size-1)
}

// checkByte asks the media server for the byte at off of a stream, for
// check, and reads the stream's size of its answer when it has none.
func (d *Direct) checkByte(ctx context.Context, s *Stream, off int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return fmt.Errorf("%w: a stream URL that doesn't parse", errBadAnswer)
	}
	for k, v := range s.Header {
		req.Header[k] = v
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", off, off))
	res, moved, err := d.media.do(d.HTTP, req)
	if err != nil {
		// The error quotes the URL, which carries the user's IP address.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("stream: checking the stream: %w", err)
	}
	// Read to its end, the connection stays open for the proxy's requests.
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	res.Body.Close()
	switch res.StatusCode {
	case http.StatusPartialContent, http.StatusOK:
	case http.StatusForbidden, http.StatusGone:
		return errRefused
	default:
		return statusError(res.StatusCode)
	}
	if s.Size == 0 {
		_, total, _ := strings.Cut(res.Header.Get("Content-Range"), "/")
		if size, err := strconv.ParseInt(total, 10, 64); err == nil && size > 0 {
			s.Size = size
		}
	}
	if moved != "" {
		s.URL = moved
	}
	return nil
}

// playerAnswer is what the direct route reads of YouTube's player API's
// answer.
type playerAnswer struct {
	ResponseContext struct {
		VisitorData string `json:"visitorData"`
	} `json:"responseContext"`
	PlayabilityStatus struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	} `json:"playabilityStatus"`
	VideoDetails struct {
		VideoID       string `json:"videoId"`
		LengthSeconds number `json:"lengthSeconds"`
		// IsLive is set for a live video while it goes on, whose audio is
		// in HLS, of the master playlist of HLSManifestURL.
		IsLive bool `json:"isLive"`
	} `json:"videoDetails"`
	// Captions lists the video's captions (captions.go).
	Captions     captionList `json:"captions"`
	PlayerConfig struct {
		// AudioConfig tells how loud the video is, as YouTube measured it
		// with ITU-R BS.1770, and the level its apps play it at.
		AudioConfig struct {
			TrackAbsoluteLoudnessLkfs *float64 `json:"trackAbsoluteLoudnessLkfs"`
			PerceptualLoudnessDb      *float64 `json:"perceptualLoudnessDb"`
			LoudnessTargetLkfs        *float64 `json:"loudnessTargetLkfs"`
			// LoudnessDb is how far above the target the video is.
			LoudnessDb *float64 `json:"loudnessDb"`
		} `json:"audioConfig"`
	} `json:"playerConfig"`
	StreamingData struct {
		AdaptiveFormats []playerFormat `json:"adaptiveFormats"`
		HLSManifestURL  string         `json:"hlsManifestUrl"`
	} `json:"streamingData"`
}

// loudness returns the integrated loudness of a video's audio, in LKFS, as
// YouTube measured it: of format f, when it is not nil and YouTube measured
// it, else of the video, else of its first audio format of the original
// dynamics in track, the audio track f is of, as each dub has a loudness
// of its own. A measure is taken only in [-70, 0]: anything else is no
// loudness a track can have.
func (a playerAnswer) loudness(f *playerFormat, track string) (float64, bool) {
	ac := a.PlayerConfig.AudioConfig
	target := -14.0
	if ac.LoudnessTargetLkfs != nil {
		target = *ac.LoudnessTargetLkfs
	}
	above := func(db *float64) *float64 {
		if db == nil {
			return nil
		}
		v := target + *db
		return &v
	}
	var measures []*float64
	if f != nil {
		measures = append(measures, f.TrackAbsoluteLoudnessLkfs, above(f.LoudnessDb))
	}
	measures = append(measures, ac.TrackAbsoluteLoudnessLkfs, ac.PerceptualLoudnessDb, above(ac.LoudnessDb))
	for _, af := range a.StreamingData.AdaptiveFormats {
		if strings.HasPrefix(af.MimeType, "audio/") && !af.IsDrc && af.trackID() == track {
			measures = append(measures, af.TrackAbsoluteLoudnessLkfs, above(af.LoudnessDb))
			break
		}
	}
	for _, v := range measures {
		if v != nil && *v >= -70 && *v <= 0 {
			return *v, true
		}
	}
	return 0, false
}

func (a playerAnswer) status() playabilityError {
	return playabilityError{a.PlayabilityStatus.Status, a.PlayabilityStatus.Reason}
}

// playerFormat is a stream of a video, as YouTube's player API lists it.
type playerFormat struct {
	Itag              int               `json:"itag"`
	URL               string            `json:"url"`
	SignatureCipher   string            `json:"signatureCipher"`
	MimeType          string            `json:"mimeType"`
	Width             number            `json:"width"`
	Height            number            `json:"height"`
	FPS               number            `json:"fps"`
	Bitrate           number            `json:"bitrate"`
	AverageBitrate    number            `json:"averageBitrate"`
	ContentLength     number            `json:"contentLength"`
	ApproxDurationMs  number            `json:"approxDurationMs"`
	AudioChannels     number            `json:"audioChannels"`
	SpatialAudioType  string            `json:"spatialAudioType"`
	IsDrc             bool              `json:"isDrc"`
	Type              string            `json:"type"`
	TargetDurationSec number            `json:"targetDurationSec"`
	DrmFamilies       []json.RawMessage `json:"drmFamilies"`
	// TrackAbsoluteLoudnessLkfs is how loud the format's audio is, and
	// LoudnessDb how far above the video's loudness target.
	TrackAbsoluteLoudnessLkfs *float64 `json:"trackAbsoluteLoudnessLkfs"`
	LoudnessDb                *float64 `json:"loudnessDb"`
	// AudioTrack is the audio track of the format, of a video that has
	// several.
	AudioTrack *formatTrack `json:"audioTrack"`
}

// formatTrack is the audio track of a format, as YouTube's player API
// tells it: its ID, as "es.3", the language before the dot, its name in
// English, the language the route asks in, whether YouTube plays it by
// default, and whether YouTube dubbed it itself.
type formatTrack struct {
	ID             string `json:"id"`
	DisplayName    string `json:"displayName"`
	AudioIsDefault bool   `json:"audioIsDefault"`
	IsAutoDubbed   bool   `json:"isAutoDubbed"`
}

// number is a number YouTube's API sends as a JSON number, or as a string
// of one, as it does sizes and durations.
type number float64

func (n *number) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return err
	}
	*n = number(v)
	return nil
}

// codec returns the codec of f's stream, as its MIME type's codecs
// parameter names it: "opus", or "mp4a.40.2" for AAC-LC.
func (f playerFormat) codec() string {
	_, params, err := mime.ParseMediaType(f.MimeType)
	if err != nil {
		return ""
	}
	return params["codecs"]
}

func (f playerFormat) opus() bool {
	return strings.HasPrefix(f.MimeType, "audio/webm") && strings.Contains(f.MimeType, "opus")
}

// aacLC tells whether f is AAC-LC in MP4, as itag 140 is, which the engine
// plays when a video has no Opus. It doesn't play HE-AAC, mp4a.40.5, as
// itag 139 is.
func (f playerFormat) aacLC() bool {
	return strings.HasPrefix(f.MimeType, "audio/mp4") && f.codec() == "mp4a.40.2"
}

// plain tells whether f is a stream the engine plays as YouTube's apps
// play it: mono or stereo, of the original dynamics rather than YouTube's
// stable volume, unencrypted, and whole, not cut short. length is the
// video's, 0 when unknown.
func (f playerFormat) plain(length time.Duration) bool {
	dur := time.Duration(f.ApproxDurationMs) * time.Millisecond
	return !f.IsDrc && len(f.DrmFamilies) == 0 && f.Type != "FORMAT_STREAM_TYPE_OTF" && f.TargetDurationSec == 0 &&
		f.AudioChannels <= 2 && f.SpatialAudioType == "" && !(length > 0 && dur > 0 && dur < length/2)
}

// surround tells whether f is a 5.1 surround stream the engine plays: AC-3
// or E-AC-3 in MP4, of six channels, of the original dynamics,
// unencrypted, and whole. length is the video's, 0 when unknown.
func (f playerFormat) surround(length time.Duration) bool {
	dur := time.Duration(f.ApproxDurationMs) * time.Millisecond
	return strings.HasPrefix(f.MimeType, "audio/mp4") && surroundRank(f.codec()) > 0 && f.AudioChannels == 6 &&
		!f.IsDrc && len(f.DrmFamilies) == 0 && f.Type != "FORMAT_STREAM_TYPE_OTF" && f.TargetDurationSec == 0 &&
		!(length > 0 && dur > 0 && dur < length/2)
}

// direct tells whether f's URL plays as given: YouTube sends some only
// with a signature, or with a challenge to solve first, as yt-dlp does.
func (f playerFormat) direct() bool {
	if f.URL == "" {
		return false
	}
	u, err := url.Parse(f.URL)
	return err == nil && !u.Query().Has("n")
}

// trackRank ranks the audio track of f: a video's only one first, then its
// original, then the one YouTube plays by default, then any other dub, and
// audio descriptions last. The names are in English, the language the
// route asks in.
func (f playerFormat) trackRank() int {
	t := f.AudioTrack
	if t == nil {
		return 3
	}
	name := strings.ToLower(t.DisplayName)
	switch {
	case strings.Contains(name, "descriptive"):
		return -1
	case strings.Contains(name, "original"):
		return 2
	case t.AudioIsDefault:
		return 1
	}
	return 0
}

// trackID returns the ID of the audio track of f, as an AudioTrack's: ""
// of a video of one track, which lists none.
func (f playerFormat) trackID() string {
	t := f.AudioTrack
	if t == nil {
		return ""
	}
	id, _, _ := strings.Cut(t.ID, ".")
	if strings.Contains(strings.ToLower(t.DisplayName), "descriptive") {
		id += descSuffix
	}
	if !ValidTrack(id) {
		return ""
	}
	return id
}

// chosenTrack returns the ID of the audio track of a video that want, a
// track or a language, asks for (trackMatch), of the formats of stereo
// or 5.1 audio the engine plays: else, and for "", its original
// (trackRank). Of two of one rank, the one of the lower ID, so that each
// quality takes the same. length is the video's, 0 when unknown.
func chosenTrack(formats []playerFormat, length time.Duration, want string) string {
	best, rank, found := "", 0, false
	for _, f := range formats {
		if !((f.opus() || f.aacLC()) && f.plain(length) || f.surround(length)) {
			continue
		}
		id := f.trackID()
		r := trackMatch(want, id)*10 + f.trackRank()
		if !found || r > rank || r == rank && id < best {
			best, rank, found = id, r, true
		}
	}
	return best
}

// directTracks returns the audio tracks of a video, as YouTube's player API
// lists them in its formats, the original first: nil for a video of one.
// The original is the track the Original choice plays (chosenTrack).
func directTracks(formats []playerFormat, length time.Duration) []AudioTrack {
	original := chosenTrack(formats, length, "")
	var tracks []AudioTrack
	for _, f := range formats {
		id := f.trackID()
		if id == "" || !strings.HasPrefix(f.MimeType, "audio/") ||
			slices.ContainsFunc(tracks, func(t AudioTrack) bool { return t.ID == id }) {
			continue
		}
		t := AudioTrack{ID: id, Kind: TrackDubbed, Name: f.AudioTrack.DisplayName}
		switch {
		case id == original:
			t.Kind = TrackOriginal
		case strings.HasSuffix(id, descSuffix):
			t.Kind = TrackDescription
		case f.AudioTrack.IsAutoDubbed:
			t.Kind = TrackAutoDubbed
		}
		tracks = append(tracks, t)
	}
	if len(tracks) < 2 {
		return nil
	}
	return sortTracks(tracks)
}

// stream is the Stream of f.
func (f playerFormat) stream() Stream {
	bitrate := f.AverageBitrate
	if bitrate == 0 {
		bitrate = f.Bitrate
	}
	s := Stream{
		URL:      f.URL,
		Header:   http.Header{},
		MimeType: f.MimeType,
		Size:     int64(f.ContentLength),
		Duration: time.Duration(f.ApproxDurationMs) * time.Millisecond,
		Codec:    f.codec(),
		Bitrate:  float64(bitrate) / 1000,
		Expires:  expiry(f.URL),
	}
	s.Header.Set("User-Agent", visionAgent)
	return s
}

// pickAudio picks the stream of a video in quality q that the engine plays,
// of the audio track want, a track or a language, asks for, its original
// for "" (chosenTrack): the best or the smallest Opus stream of the track,
// else, for a video YouTube has only in AAC, its AAC-LC stream. In
// FormatAAC, the AAC-LC stream comes first, where one plays as given. A video
// whose Opus streams need yt-dlp goes to yt-dlp, which finds them. Asked
// signed out, YouTube lists none of Premium's, so that the best is
// QualityNormal's too. length is the video's, 0 when unknown.
func pickAudio(formats []playerFormat, q Quality, as Format, length time.Duration, want string) (playerFormat, error) {
	track := chosenTrack(formats, length, want)
	if as.in(q) == FormatAAC {
		if aac, found, _ := pickOf(formats, q, length, track, playerFormat.aacLC); found {
			return aac, nil
		}
	}
	best, found, ciphered := pickOf(formats, q, length, track, playerFormat.opus)
	if !found && !ciphered {
		best, found, ciphered = pickOf(formats, q, length, track, playerFormat.aacLC)
	}
	switch {
	case found:
		return best, nil
	case ciphered:
		return playerFormat{}, errNoDirectURL
	}
	return playerFormat{}, errNoStream
}

// pickSurround picks the 5.1 surround stream of a video the engine plays,
// of the audio track track, as the stereo stream beside it is, AC-3
// first, then of the most bits: when direct, of those whose URL plays as
// given, else of any, as the TV client's, whose URLs only yt-dlp makes
// play. length is the video's, 0 when unknown.
func pickSurround(formats []playerFormat, length time.Duration, direct bool, track string) (best playerFormat, found bool) {
	codec := 0
	for _, f := range formats {
		if !f.surround(length) || direct && !f.direct() || f.trackID() != track {
			continue
		}
		c := surroundRank(f.codec())
		switch {
		case !found, c > codec:
		case c < codec, f.Bitrate <= best.Bitrate:
			continue
		}
		best, codec, found = f, c, true
	}
	return best, found
}

// pickOf picks, of the formats of the audio track track of a codec, which
// of tells, the best or the smallest stream in quality q, and tells
// whether it passed over one that needs yt-dlp.
func pickOf(formats []playerFormat, q Quality, length time.Duration, track string, of func(playerFormat) bool) (best playerFormat, found, ciphered bool) {
	for _, f := range formats {
		if !of(f) || !f.plain(length) || f.trackID() != track {
			continue
		}
		if !f.direct() {
			ciphered = true
			continue
		}
		switch {
		case !found:
		case q == QualitySaver && f.Bitrate >= best.Bitrate, q != QualitySaver && f.Bitrate <= best.Bitrate:
			continue
		}
		best, found = f, true
	}
	return best, found, ciphered
}
