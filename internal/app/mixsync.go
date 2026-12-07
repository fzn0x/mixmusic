package app

// Keeping a mix in step with a playlist on YouTube Music (#642). A link
// (library.YouTubeLink) ties them. About stepWait after the last edit of
// the mix, a send reads the playlist, then adds, takes out and moves its
// tracks until it holds the mix's in its order, and renames it when the
// mix was renamed (mixsync_plan.go). Edits made offline, signed out or
// before quitting go at the next start, sign-in or edit. When the mix's
// page opens or is refreshed, a bring-back reads the playlist and takes
// in the edits made there (mixsync_back.go). For one mix, a send, a
// bring-back and the link itself never run at once.

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// The times of keeping mixes in step; tests shorten them.
var (
	// stepWait is how long a send waits after the last edit of a mix, for
	// the edits made together to go in one.
	stepWait = 5 * time.Second
	// stepStart is how long after MixMusic starts the edits that waited
	// go: once the accounts are read.
	stepStart = 10 * time.Second
	// stepSettle is how long after a send wrote to a playlist that reads
	// of it may not show what it wrote yet: a bring-back waits for it,
	// and moves that had to wait go then.
	stepSettle = time.Minute
	// stepAgain is how long a send that failed waits to go again, at
	// first: each failure doubles it, up to stepAgainMost.
	stepAgain     = time.Minute
	stepAgainMost = 30 * time.Minute
	// stepTime is how long a send or a bring-back waits for YouTube.
	stepTime = 5 * time.Minute
)

var (
	// errStepSignedOut is a send while signed out of YouTube Music.
	errStepSignedOut = errors.New("sign in to YouTube Music to send the edits of the mix")
	// errStepOtherAccount is a send while signed in as another account or
	// brand channel than the playlist's, or to a playlist that isn't the
	// account's to edit.
	errStepOtherAccount = errors.New("the mix keeps in step with a playlist of another YouTube Music account or channel")
	// errStepNoAccount is a send while YouTube Music doesn't say which
	// account is signed in: it goes again later.
	errStepNoAccount = errors.New("YouTube Music didn't say which account is signed in")
	// errStepGone is a send to a playlist deleted on YouTube Music, which
	// unlinked the mix.
	errStepGone = errors.New("the mix's playlist is gone from YouTube Music")
	// errStepEmpty is a read of a playlist whose header counts tracks
	// that its answer holds none of: a failed answer.
	errStepEmpty = errors.New("YouTube Music gave the playlist without its tracks")
	// errStepMovesLater is a send whose adds YouTube gave no places of,
	// which moves need: they go with a send after stepSettle.
	errStepMovesLater = errors.New("YouTube Music didn't give the places of the tracks added: they move later")
)

// stepRemote is what keeping mixes in step asks of YouTube Music; tests
// answer for it.
type stepRemote interface {
	signedIn() bool
	// account names the account or brand channel signed in, as listAccount
	// does: "" when it can't tell.
	account(ctx context.Context) string
	// read returns a playlist of YouTube Music whole, by its ID there.
	read(ctx context.Context, playlist string) (media.Playlist, error)
	// listed reports whether the playlist is one the user may add to.
	listed(ctx context.Context, playlist string) (bool, error)
	create(ctx context.Context, title string, videos []string, privacy media.Privacy) (string, error)
	change(ctx context.Context, playlist string, changes []youtube.PlaylistChange, o youtube.ChangeOptions) (entries []string, done int, err error)
}

// youtubeSteps is YouTube Music, as keeping mixes in step asks it.
type youtubeSteps struct{ a *App }

func (r youtubeSteps) signedIn() bool { return r.a.youtube.SignedIn() }

func (r youtubeSteps) account(ctx context.Context) string {
	return r.a.listAccount(ctx, media.SourceYouTube)
}

func (r youtubeSteps) read(ctx context.Context, playlist string) (media.Playlist, error) {
	return r.a.wholePlaylist(ctx, media.ID(media.SourceYouTube, playlist))
}

func (r youtubeSteps) listed(ctx context.Context, playlist string) (bool, error) {
	ids, err := r.a.youtube.PlaylistsToAddTo(ctx)
	return ids[playlist], err
}

func (r youtubeSteps) create(ctx context.Context, title string, videos []string, privacy media.Privacy) (string, error) {
	return r.a.youtube.CreatePlaylistAs(ctx, title, videos, privacy)
}

func (r youtubeSteps) change(ctx context.Context, playlist string, changes []youtube.PlaylistChange, o youtube.ChangeOptions) ([]string, int, error) {
	return r.a.youtube.ChangePlaylist(ctx, playlist, changes, o)
}

// mixSteps is what keeping mixes in step holds while MixMusic runs, by
// the mixes' IDs in the library.
type mixSteps struct {
	mu sync.Mutex
	// remote is YouTube Music when nil; tell tells the windows, through
	// the player, when nil.
	remote stepRemote
	tell   func(player.Notice)
	// waits are the sends waiting for a mix's edits to settle, or to go
	// again; busy the locks that let one send, bring-back or link of a
	// mix run at once.
	waits map[string]*time.Timer
	busy  map[string]*sync.Mutex
	// wrote is when a send last wrote to a mix's playlist, and brought
	// when a bring-back last read it.
	wrote, brought map[string]time.Time
	// told is what a toast last told of a mix's sends, which it tells
	// once until a send goes; again how long the next try waits.
	told  map[string]string
	again map[string]time.Duration
}

// init makes the maps of s, which s.mu guards.
func (s *mixSteps) init() {
	if s.waits == nil {
		s.waits, s.busy = map[string]*time.Timer{}, map[string]*sync.Mutex{}
		s.wrote, s.brought = map[string]time.Time{}, map[string]time.Time{}
		s.told, s.again = map[string]string{}, map[string]time.Duration{}
	}
}

// lockOf returns the lock of the mix id.
func (s *mixSteps) lockOf(id string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.init()
	l := s.busy[id]
	if l == nil {
		l = &sync.Mutex{}
		s.busy[id] = l
	}
	return l
}

// noteWrite notes that a send wrote to the playlist of the mix id now.
func (s *mixSteps) noteWrite(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.init()
	s.wrote[id] = time.Now()
}

// forget stops the send waiting for the mix id, and forgets what was told
// of it, as it's unlinked.
func (s *mixSteps) forget(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.init()
	if t := s.waits[id]; t != nil {
		t.Stop()
		delete(s.waits, id)
	}
	delete(s.told, id)
	delete(s.again, id)
}

// stepRemote returns YouTube Music, or the remote tests gave.
func (a *App) stepRemote() stepRemote {
	a.steps.mu.Lock()
	defer a.steps.mu.Unlock()
	if r := a.steps.remote; r != nil {
		return r
	}
	return youtubeSteps{a}
}

// tellStep has the windows tell n, through the player.
func (a *App) tellStep(n player.Notice) {
	a.steps.mu.Lock()
	tell := a.steps.tell
	a.steps.mu.Unlock()
	switch p := a.goPlayer.Load(); {
	case tell != nil:
		tell(n)
	case p != nil:
		p.Tell(n)
	}
}

// keepMixesInStep sends the edits of the mixes kept in step as they're
// made, and, stepStart after MixMusic starts and as the accounts change,
// those that wait: from the last run, or for a sign-in.
func (a *App) keepMixesInStep() {
	a.library.OnLinkedEdit(a.mixEdited)
	a.Watch(a.sendWaiting)
	time.AfterFunc(stepStart, a.sendWaiting)
}

// mixEdited has the edits of the linked mix id sent, stepWait after the
// last.
func (a *App) mixEdited(id string) { a.sendLater(id, stepWait) }

// sendWaiting has the edits of the linked mixes that wait to be sent, and
// that no send waits for, sent stepWait from now.
func (a *App) sendWaiting() {
	_, unsent := a.library.LinkedMixes()
	for _, id := range unsent {
		a.steps.mu.Lock()
		a.steps.init()
		waiting := a.steps.waits[id] != nil
		a.steps.mu.Unlock()
		if !waiting {
			a.sendLater(id, stepWait)
		}
	}
}

// sendLater sends the edits of the mix id after wait, in place of the send
// that waited for it, if any.
func (a *App) sendLater(id string, wait time.Duration) {
	s := &a.steps
	s.mu.Lock()
	defer s.mu.Unlock()
	s.init()
	if t := s.waits[id]; t != nil {
		t.Stop()
	}
	var t *time.Timer
	t = time.AfterFunc(wait, func() {
		s.mu.Lock()
		mine := s.waits[id] == t
		if mine {
			delete(s.waits, id)
		}
		s.mu.Unlock()
		if mine {
			a.sendNow(id)
		}
	})
	s.waits[id] = t
}

// sendNow sends the edits of the mix id, once no send, bring-back or link
// of it runs, and tells what came of it.
func (a *App) sendNow(id string) {
	lock := a.steps.lockOf(id)
	lock.Lock()
	defer lock.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), stepTime)
	defer cancel()
	a.toldSend(id, a.sendMix(ctx, id))
}

// toldSend tells what a send of the mix id came to, and has a failed one
// go again later. A refused edit or a sign-in lost is told once, until a
// send goes: the mix stays linked. Signed out, or as another account, the
// send waits for the accounts to change.
func (a *App) toldSend(id string, err error) {
	s := &a.steps
	if err == nil {
		s.mu.Lock()
		s.init()
		delete(s.told, id)
		delete(s.again, id)
		s.mu.Unlock()
		return
	}
	switch {
	case errors.Is(err, errStepGone):
		return
	case errors.Is(err, errStepMovesLater):
		a.sendLater(id, stepSettle)
		return
	}
	mix, merr := a.library.Mix(id)
	if merr != nil {
		return
	}
	kind, message, retry := "failed", locales.MixSyncSendFailed(mix.Title, ErrorWords(err)), true
	switch {
	case errors.Is(err, errStepSignedOut), errors.Is(err, youtube.ErrSignedOut), errors.Is(err, youtube.ErrSessionRejected):
		kind, message, retry = "signed out", locales.MixSyncSignedOut(mix.Title), false
	case errors.Is(err, errStepOtherAccount):
		kind, message, retry = "another account", locales.MixSyncOtherAccount(mix.Title), false
	case errors.Is(err, errStepNoAccount), errors.Is(err, errStepEmpty), errors.Is(err, context.Canceled):
		// Unsure, rather than refused: not told.
		kind = ""
	}
	log.Printf("mixmusic: sending the edits of a mix to YouTube Music: %v", err)
	s.mu.Lock()
	s.init()
	first := kind != "" && s.told[id] != kind
	if kind != "" {
		s.told[id] = kind
	}
	wait := max(s.again[id], stepAgain)
	s.again[id] = min(2*wait, stepAgainMost)
	s.mu.Unlock()
	if first {
		a.tellStep(player.Notice{Message: message, Error: true})
	}
	if retry {
		a.sendLater(id, wait)
	}
}

// sendMix sends the edits of the mix id to its playlist, if they wait to
// be sent: it reads the playlist, takes out what it sent that the mix no
// longer holds, adds what it lacks, puts the mix's tracks in its order
// and renames the playlist when the mix was renamed.
func (a *App) sendMix(ctx context.Context, id string) error {
	mix, err := a.library.Mix(id)
	if err != nil || mix.Link.Playlist == "" || !mix.Link.Unsent {
		// Gone, unlinked or sent meanwhile.
		return nil
	}
	r := a.stepRemote()
	if !r.signedIn() {
		return errStepSignedOut
	}
	if err := sameStepAccount(ctx, r, mix.Link); err != nil {
		return err
	}
	// A track that couldn't be looked for fails the send, which would
	// take out what it sent of it.
	saved, videos, err := a.trackVideos(ctx, mix.Tracks, SaveOptions{Sure: true})
	if err != nil {
		return err
	}
	want := sentVideos(videos)
	p, err := a.readStep(ctx, r, id, mix)
	if err != nil {
		return err
	}
	keep, remove, add := planSend(want, mix.Link.Sent, playlistEntries(p.Tracks))
	var changes []youtube.PlaylistChange
	for _, e := range remove {
		changes = append(changes, youtube.PlaylistChange{Kind: youtube.ChangeRemove, VideoID: e.video, Entry: e.entry})
	}
	for _, i := range add {
		changes = append(changes, youtube.PlaylistChange{Kind: youtube.ChangeAdd, VideoID: want[i]})
	}
	if title := stepTitle(mix.Title); mix.Title != mix.Link.Title && title != "" && title != p.Title {
		changes = append(changes, youtube.PlaylistChange{Kind: youtube.ChangeRename, Title: title})
	}
	entries, err := a.changeStep(ctx, r, id, mix.Link.Playlist, changes)
	if err != nil {
		return err
	}
	// The playlist now: the entries kept, then those added, at its end.
	list := keep
	whole := true
	for k, i := range add {
		if k >= len(entries) || entries[k] == "" {
			whole = false
			break
		}
		list = append(list, stepEntry{video: want[i], entry: entries[k], mix: i})
	}
	if whole {
		if _, err := a.changeStep(ctx, r, id, mix.Link.Playlist, planMoves(list)); err != nil {
			return err
		}
	}
	err = a.library.Sent(id, mix, want, saved.Files, saved.NotFound, whole)
	switch {
	case errors.Is(err, library.ErrNotLinked), errors.Is(err, library.ErrNoPlaylist):
		return nil
	case err != nil:
		return err
	case !whole:
		return errStepMovesLater
	}
	return nil
}

// changeStep makes changes to the playlist of the mix id, noting that it
// wrote once any went, and returns the entries of the videos added.
func (a *App) changeStep(ctx context.Context, r stepRemote, id, playlist string, changes []youtube.PlaylistChange) ([]string, error) {
	if len(changes) == 0 {
		return nil, nil
	}
	entries, done, err := r.change(ctx, playlist, changes, youtube.ChangeOptions{})
	if done > 0 {
		a.steps.noteWrite(id)
	}
	return entries, err
}

// readStep reads the playlist of the mix id whole. A playlist YouTube
// Music says isn't there, and that isn't among those the user may add to
// either, was deleted there: the mix is unlinked, and the toast says so.
// One the account may not edit is another's.
func (a *App) readStep(ctx context.Context, r stepRemote, id string, mix library.LinkedMix) (media.Playlist, error) {
	p, err := r.read(ctx, mix.Link.Playlist)
	var api *youtube.APIError
	if errors.Is(err, youtube.ErrNotFound) || errors.As(err, &api) && api.Status == http.StatusNotFound {
		if listed, lerr := r.listed(ctx, mix.Link.Playlist); lerr == nil && !listed {
			if uerr := a.library.Unlink(id); uerr == nil {
				a.steps.forget(id)
				a.tellStep(player.Notice{Message: locales.MixSyncGone(mix.Title), Error: true})
			}
			return p, errStepGone
		}
	}
	switch {
	case err != nil:
		return p, err
	case !p.Editable:
		return p, errStepOtherAccount
	case len(p.Tracks) == 0 && p.TrackCount > 0:
		return p, errStepEmpty
	}
	return p, nil
}

// sameStepAccount reports, with nil, that the account signed in is the
// one the playlist of link is of, or that the link doesn't say.
func sameStepAccount(ctx context.Context, r stepRemote, link library.YouTubeLink) error {
	if link.Account == "" {
		return nil
	}
	now := r.account(ctx)
	switch {
	case now == "":
		return errStepNoAccount
	case accountPart(now) != accountPart(link.Account):
		return errStepOtherAccount
	}
	return nil
}

// accountPart is the account and brand channel a key of youtubeKey names,
// without the index of the Google account in the session, which another
// sign-in may change.
func accountPart(key string) string {
	if _, rest, ok := strings.Cut(strings.TrimPrefix(key, "youtube:"), "/"); ok {
		return rest
	}
	return key
}

// sentVideos returns videos without those that stay out.
func sentVideos(videos []string) []string {
	out := make([]string, 0, len(videos))
	for _, v := range videos {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// playlistEntries returns the entries of the tracks of a playlist of
// YouTube Music as read.
func playlistEntries(tracks []media.Track) []stepEntry {
	out := make([]stepEntry, 0, len(tracks))
	for _, t := range tracks {
		_, video, _ := media.ParseID(t.ID)
		out = append(out, stepEntry{video: video, entry: t.EntryID, mix: -1})
	}
	return out
}

// stepTitle is a mix's name as its playlist can take it: YouTube refuses
// a name that holds < or >.
func stepTitle(title string) string {
	return strings.TrimSpace(strings.NewReplacer("<", "", ">", "").Replace(title))
}
