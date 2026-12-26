package stream

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/tools"
)

// Asking as the account: YouTube serves YouTube Music Premium's audio of a
// higher bitrate, Opus of format 774 and AAC-LC of format 141, only to a
// request made as a Premium account. yt-dlp asks as one with the cookies
// of its session (--cookies), with the clients it picks for a signed-in
// session, but those accountArgs leaves out, and YouTube Music's own web
// client too for a music.youtube.com address. Those need a challenge
// solved, which takes a JavaScript runtime.

// accountArgs are the extractor arguments of yt-dlp's run as the
// account. Of the clients yt-dlp 2026.11.23 asks for a Premium account,
// web_creator, tv_samsung and web, and web_music for a music.youtube.com
// address, it leaves out web_creator and web, YouTube's own web clients,
// whose audio is the same as tv_samsung's: web_music, YouTube Music's,
// serves Premium's formats, and tv_samsung, which needs no PO token, an
// account without Premium. Of those yt-dlp asks for one without, web
// goes too. It skips the HLS and DASH manifests, which take a request
// each and hold no stream it takes but a live one's, which the account
// doesn't take (takenAsAccount). Each client and manifest left out is a
// request less, of the several seconds the run takes (#955).
const accountArgs = "youtube:player_client=default,-web_creator,-web;skip=hls,dash"

// SessionFilePrefix begins the names of the files that hand the session of
// the user's YouTube Music account to yt-dlp, one a run: the app removes
// those a MixMusic that stopped meanwhile left, as it does the copies of
// browsers' cookies, which are named alike.
const SessionFilePrefix = "mixmusic-cookies-"

// accountTimeout bounds yt-dlp's run as the account, which leaves the rest
// of resolveTimeout to the ways that ask signed out. Tests shorten it.
var accountTimeout = 30 * time.Second

// maxRefusedAsAccount bounds how many videos the resolver remembers of
// those whose stream found as the account YouTube refused.
const maxRefusedAsAccount = 500

// refusalMark is how long a video is found signed out once YouTube
// refused its stream found as the account (refused): YouTube may refuse
// it for a while, or only on the network it was found on, before a move
// to another or to a VPN, after which the account finds one that plays.
const refusalMark = 10 * time.Minute

// SetAsAccount has the resolver ask for streams as the user's YouTube Music
// account from now on, while Session gives a session, or signed out:
// streams found before are found again, and the videos YouTube refused
// the stream of found as the account are asked for as it again.
func (r *Resolver) SetAsAccount(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.asAccount != on {
		r.asAccount = on
		r.calls = map[string]*resolution{}
		r.startedSignedOut = nil
		r.refusedAsAccount = nil
	}
}

// ForgetAccountStreams drops the streams found so far, as SetAsAccount
// does as the switch changes, while the user asks for their account's
// audio, as every one found as the account is the former identity's: the
// app calls it as MixMusic uses another Google account or brand channel
// (useYouTubeAccount). The streams are found again as they are asked for,
// and the refusals go as ForgetRefusals has them.
func (r *Resolver) ForgetAccountStreams() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.asAccount && !r.whenAsked && len(r.onceAsAccount) == 0 {
		return
	}
	r.calls = map[string]*resolution{}
	r.startedSignedOut = nil
	r.refusedAsAccount = nil
}

// ForgetRefusals asks as the account again at once for the videos YouTube
// refused the stream of found as it. The app calls it as MixMusic signs in
// to YouTube Music, or uses it as another Google account or channel: the
// marks go then, rather than as the next video asked for tells another
// session (marked), which a switch away and back before it wouldn't. The
// streams found signed out only for a mark go too (Stream.pastMark), so
// the next play of their video asks as the account; every other stream
// found stays.
func (r *Resolver) ForgetRefusals() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refusedAsAccount = nil
	for videoID, res := range r.calls {
		select {
		case <-res.done:
			if res.err == nil && res.stream.pastMark {
				delete(r.calls, videoID)
			}
		default: // running: it ends as it was asked
		}
	}
}

// accountStream has yt-dlp find the stream of a video as the user's YouTube
// Music account, for Premium's higher bitrate, when accountSession gives
// a session to ask as. It tells how the try went: why it didn't ask, or
// why it found no stream the engine plays, when it didn't take one: the
// stream is found signed out then, as without the switch, so a track
// never fails for it. ask.again asks after the signed-out ways
// (againAsAccount): once more, of Every track, or as YouTube asked to
// sign in, of Only when YouTube asks to sign in. The log tells how it
// went, never the session nor the stream's URL.
func (r *Resolver) accountStream(ctx context.Context, videoID string, quality Quality, ask asking) (Stream, accountTry) {
	cookies, skip := r.accountSession(videoID, quality, ask)
	if cookies == nil {
		return Stream{}, accountTry{skip: skip}
	}
	more, then := "", "it's found signed out"
	switch {
	case ask.again && r.everyTrack(quality):
		more, then = " once more", "nor is it signed out, where YouTube plays it only to some signed-in viewers"
	case ask.again:
		more, then = " as YouTube asked to sign in", "nor is it signed out, where YouTube asks to sign in"
	}
	start := time.Now()
	actx, cancel := context.WithTimeout(ctx, accountTimeout)
	syncID, err := r.dataSyncID(actx)
	var s Stream
	if err == nil {
		s, err = r.ytdlpAsAccount(actx, videoID, quality, cookies, syncID)
	}
	if err != nil && ctx.Err() == nil && errors.Is(actx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("yt-dlp gave no answer in %s", accountTimeout)
	}
	cancel()
	if err == nil {
		err = takenAsAccount(s)
	}
	took := time.Since(start).Round(10 * time.Millisecond)
	if err != nil {
		log.Printf("mixmusic: yt-dlp found no stream of %s as your YouTube Music account%s in %s (%s); %s",
			videoID, more, took, strings.TrimPrefix(err.Error(), "stream: "), then)
		return Stream{}, accountTry{err: err}
	}
	s.AsAccount = true
	if s.Surround != nil {
		s.Surround.AsAccount = true
	}
	log.Printf("mixmusic: found the stream of %s as your YouTube Music account%s in %s with yt-dlp: %s at %.0f kbit/s",
		videoID, more, took, s.Codec, s.Bitrate)
	return s, accountTry{}
}

// syncIDForm is what yt-dlp's data_sync_id argument takes: one or two
// IDs of digits, as Google's are, joined by "||". Nothing else goes onto
// its command line, where "," and ";" part arguments.
var syncIDForm = regexp.MustCompile(`^[0-9]+(\|\|[0-9]*)?$`)

// dataSyncID returns the data sync ID yt-dlp is told to ask as, "" for
// the account itself, which DataSyncID gives, or why it can't be told,
// which the log tells once: the run is found signed out then.
func (r *Resolver) dataSyncID(ctx context.Context) (string, error) {
	if r.DataSyncID == nil {
		return "", nil
	}
	id, err := r.DataSyncID(ctx)
	if err == nil && id != "" && !syncIDForm.MatchString(id) {
		err = errors.New("the data sync ID YouTube listed is not one yt-dlp takes")
	}
	if err != nil {
		r.noChannel.Do(func() {
			log.Printf("mixmusic: yt-dlp can't be told the brand channel chosen in Settings › Accounts (%s): "+
				"streams are found signed out",
				strings.TrimPrefix(err.Error(), "stream: "))
		})
		return "", err
	}
	return id, nil
}

// againAsAccount has yt-dlp find the stream of a video as the account
// after err, why the signed-out ways found none. Of Every track, once
// more, when err is YouTube's sign-in wall (signInWall) and YouTube
// refused the stream of the video found as the account less than
// refusalMark ago: the account may pass the wall with a stream that
// plays, as after a move to another network. Of Only when YouTube asks
// to sign in, when err is YouTube asking to sign in (asksToSignIn), its
// check of bots too, unless the account was refused the video less than
// refusalMark ago (#644). It asks once a resolve, and not after a run
// as the account before the signed-out ways, so a track whose stream
// YouTube refuses again fails rather than asks on.
func (r *Resolver) againAsAccount(ctx context.Context, videoID string, quality Quality, err error, once bool) (Stream, accountTry) {
	wall := signInWall(err)
	if !r.everyTrack(quality) {
		wall = asksToSignIn(err)
	}
	if ctx.Err() != nil || !wall {
		return Stream{}, accountTry{skip: accountOnce}
	}
	return r.accountStream(ctx, videoID, quality, asking{again: true, once: once})
}

// signInWalls are parts of yt-dlp's errors, as plainErrors has them, of a
// video YouTube plays only to signed-in viewers: its "Please sign in", its
// check of age, a channel's members only, and YouTube Music Premium's
// members only, which an account with Premium passes. Its check of bots
// is not one: it is of the network, not the viewer.
var signInWalls = []string{"please sign in", "confirm your age", "members-only", "premium"}

// signInWall reports whether err, why the signed-out ways found no stream,
// is YouTube's wall before a video it plays only to signed-in viewers, in
// the plain words of one of signInWalls.
func signInWall(err error) bool {
	var f failure
	if !errors.As(err, &f) {
		return false
	}
	for _, match := range signInWalls {
		if plain, _ := plainError(match); plain == f.msg {
			return true
		}
	}
	return false
}

// accountSession returns the session to ask for the stream of a video as,
// or nil to ask signed out, with why (one of the Account constants,
// accountMarked, accountOnce or accountLater): while the user asks for it
// (SetAsAccount, SetAsAccountWhenAsked, AsAccountOnce) and session gives
// one, but with data saver, with a JavaScript runtime, unless YouTube
// refused the stream of the video found as the account less than
// refusalMark ago, as the same session. Every track, of the best quality,
// which alone gains from Premium, and a video asked for once (ask.once)
// ask first, before the signed-out ways; ask.again asks after those
// (againAsAccount): of Every track only for a video YouTube refused so,
// once more, and of Only when YouTube asks to sign in, which Every track
// is at QualityNormal (every), only for one it didn't.
func (r *Resolver) accountSession(videoID string, quality Quality, ask asking) ([]*http.Cookie, string) {
	r.mu.Lock()
	every, asked := r.every(quality), r.asAccount || r.whenAsked
	r.mu.Unlock()
	first := every || ask.once
	switch {
	case !first && !asked:
		return nil, AccountOff
	case !first && !ask.again:
		return nil, accountLater
	}
	cookies, skip := r.session()
	r.mu.Lock()
	refused := r.marked(videoID, sessionKey(cookies))
	r.mu.Unlock()
	switch {
	case skip != "":
		return nil, skip
	case quality == QualitySaver:
		return nil, AccountSaver
	// The clients yt-dlp asks as for an account need a challenge solved,
	// which takes a runtime, as the 5.1 audio does.
	case !r.findsSurround():
		return nil, AccountNoTools
	// Every track asks once more after the wall for a video it was
	// refused (#578); the others don't ask again for refusalMark (#644).
	case refused && (!ask.again || !every):
		return nil, accountMarked
	case !refused && ask.again && first:
		return nil, accountOnce
	}
	return cookies, ""
}

// session returns the session of the user's YouTube Music account that
// yt-dlp asks as, which Session gives, or nil, with why there is none: as
// NoSession tells, else AccountSignedOut; and AccountEnded for one yt-dlp
// doesn't take for a signed-in one, which the log tells once.
func (r *Resolver) session() ([]*http.Cookie, string) {
	var cookies []*http.Cookie
	if r.Session != nil {
		cookies = r.Session()
	}
	switch {
	case len(cookies) == 0:
		if r.NoSession != nil {
			if why := r.NoSession(); why != "" {
				return nil, why
			}
		}
		return nil, AccountSignedOut
	case !signedInFor(cookies):
		r.noLogin.Do(func() {
			log.Print("mixmusic: the YouTube Music session lacks its LOGIN_INFO or SAPISID cookie, without which yt-dlp asks signed out: " +
				"streams are found signed out; signing in to YouTube Music again may bring them")
		})
		return nil, AccountEnded
	}
	return cookies, ""
}

// signedOut reports whether MixMusic isn't signed in to YouTube Music, as
// session tells.
func (r *Resolver) signedOut() bool {
	_, why := r.session()
	return why == AccountSignedOut
}

// signedInFor reports whether yt-dlp takes cookies for a signed-in session,
// which it asks as: those holding LOGIN_INFO, beside a cookie that signs
// requests, SAPISID or one of its secure twins.
func signedInFor(cookies []*http.Cookie) bool {
	login, signs := false, false
	for _, c := range cookies {
		if c == nil || c.Value == "" {
			continue
		}
		switch c.Name {
		case "LOGIN_INFO":
			login = true
		case "SAPISID", "__Secure-1PAPISID", "__Secure-3PAPISID":
			signs = true
		}
	}
	return login && signs
}

// sessionKey tells sessions apart by the cookies that sign the user in,
// LOGIN_INFO and SAPISID's, which YouTube sets as they sign in and keeps
// while the session lasts, unlike those it refreshes as it goes: a hash
// of them, so that the resolver keeps no copy of the session, or "" for
// none.
func sessionKey(cookies []*http.Cookie) string {
	h := sha256.New()
	signs := false
	for _, c := range cookies {
		if c == nil || c.Value == "" {
			continue
		}
		switch c.Name {
		case "LOGIN_INFO", "SAPISID", "__Secure-1PAPISID", "__Secure-3PAPISID":
			fmt.Fprintf(h, "%s=%s\n", c.Name, c.Value)
			signs = true
		}
	}
	if !signs {
		return ""
	}
	return string(h.Sum(nil))
}

// takenAsAccount tells why s, the stream yt-dlp found as the account, isn't
// taken, or nil: one of a codec the engine doesn't play, which the stream
// found signed out may have, or a live one, whose audio is no better as
// the account.
func takenAsAccount(s Stream) error {
	switch {
	case s.Live:
		return errors.New("a live video, whose audio is the same signed out")
	case !strings.EqualFold(s.Codec, "opus") && s.Codec != "mp4a.40.2":
		return fmt.Errorf("its audio is %q, which MixMusic doesn't play", s.Codec)
	}
	return nil
}

// ytdlpAsAccount asks yt-dlp for the stream of an audio key the full way, as
// ytdlp does, with the cookies of the session in a file of their own,
// which goes once yt-dlp ran, and the data sync ID of the brand channel
// to ask as, unless it is "".
func (r *Resolver) ytdlpAsAccount(ctx context.Context, key string, quality Quality, cookies []*http.Cookie, syncID string) (Stream, error) {
	videoID, want := SplitKey(key)
	file, err := writeSession(cookies, time.Now())
	if err != nil {
		return Stream{}, err
	}
	defer os.Remove(file)
	args := []string{"-J", "--no-playlist", "-f", formatsFor(quality, formatIn(ctx), want), "--cookies", file, "--extractor-args", accountArgs}
	// A brand channel of the account is told as yt-dlp takes it: the
	// channel's ID is the X-Goog-PageId of its requests (data_sync_id of
	// yt-dlp's YouTube arguments).
	if syncID != "" {
		args = append(args, "--extractor-args", "youtube:data_sync_id="+syncID)
	}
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
	return s.found(RouteAccount, args), nil
}

// writeSession writes cookies, of a YouTube Music session, into a new file
// of the Netscape format, which yt-dlp reads with --cookies, and writes
// again as it ends: readable by the user alone, as os.CreateTemp makes it,
// in the system's temporary folder. The caller removes it once yt-dlp ran.
// Each cookie goes to every host of youtube.com, as MixMusic's own
// requests to music.youtube.com send them all, and yt-dlp asks
// www.youtube.com too. Those that expired, a second of a name, and those
// whose name or value would break a line are left out.
func writeSession(cookies []*http.Cookie, now time.Time) (string, error) {
	var b strings.Builder
	b.WriteString(tools.NetscapeHeader)
	seen := map[string]bool{}
	for _, c := range cookies {
		if c == nil || c.Name == "" || seen[c.Name] || strings.ContainsAny(c.Name+c.Value, "\t\r\n") ||
			!c.Expires.IsZero() && !c.Expires.After(now) {
			continue
		}
		seen[c.Name] = true
		// 0 is a cookie that ends with the session.
		var expires int64
		if !c.Expires.IsZero() {
			expires = c.Expires.Unix()
		}
		fmt.Fprintf(&b, ".youtube.com\tTRUE\t/\tTRUE\t%d\t%s\t%s\n", expires, c.Name, c.Value)
	}
	f, err := os.CreateTemp("", SessionFilePrefix+"*.txt")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(b.String())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// refused remembers that YouTube refused the stream of a video found as
// the account, when res, which the resolver drops, holds one, while it
// asks as the account for every track: it is found signed out for
// refusalMark from then on. Of the other ways, it is the stream of a
// video the signed-out ways can't find, whose next play asks for one
// again, or offers to (OffersAccount). It runs under the resolver's
// mutex.
func (r *Resolver) refused(videoID string, res *resolution) {
	if res.err != nil || !res.stream.AsAccount || !r.every(r.quality) {
		return
	}
	r.mark(videoID)
}

// mark remembers that YouTube refused the video as the account now, in
// any of its audio tracks. It runs under the resolver's mutex.
func (r *Resolver) mark(videoID string) {
	videoID, _ = SplitKey(videoID)
	if r.refusedAsAccount == nil || len(r.refusedAsAccount) >= maxRefusedAsAccount {
		r.refusedAsAccount = map[string]time.Time{}
	}
	r.refusedAsAccount[videoID] = time.Now()
}

// marked reports whether YouTube refused the stream of a video found as
// the account less than refusalMark ago, forgetting a mark older than
// that, as the session of key (sessionKey): every mark goes once Session
// gives another, as signing in or out, YouTube ending the session, or
// another Google account of it do. It runs under the resolver's mutex.
func (r *Resolver) marked(videoID, key string) bool {
	videoID, _ = SplitKey(videoID)
	if key != r.markedSession {
		r.refusedAsAccount, r.markedSession = nil, key
		return false
	}
	at, ok := r.refusedAsAccount[videoID]
	if ok && time.Since(at) >= refusalMark {
		delete(r.refusedAsAccount, videoID)
		return false
	}
	return ok
}
