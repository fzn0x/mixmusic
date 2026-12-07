package app

// Linking a mix to a new playlist on YouTube Music, which keeps in step
// with it from then on (mixsync.go), and unlinking it.

import (
	"context"
	"strings"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// stepFirst is the most videos the playlist is made with: the others go in
// edits after it, as YouTube Music's website adds them.
const stepFirst = 50

// errAlreadyLinked is a link of a mix kept in step with a playlist already.
var errAlreadyLinked = wordedLater("that mix keeps in step with a playlist already", locales.MixSyncAlreadyLinked, nil)

// MixLink is how a mix keeps in step with its playlist on YouTube Music,
// as its page tells.
type MixLink struct {
	// Playlist is the playlist's MixMusic ID, and URL its page on YouTube
	// Music.
	Playlist, URL string
	// Out counts the mix's tracks that stay out of it.
	Out int
	// Waiting is set while edits of the mix wait to be sent.
	Waiting bool
}

// MixLink returns how the mix id keeps in step with its playlist on
// YouTube Music, if it does.
func (c *Collection) MixLink(id string) (MixLink, bool) {
	native, err := localID(id)
	if err != nil {
		return MixLink{}, false
	}
	link, ok := c.a.library.Link(native)
	if !ok {
		return MixLink{}, false
	}
	return MixLink{
		Playlist: media.ID(media.SourceYouTube, link.Playlist),
		URL:      "https://music.youtube.com/playlist?list=" + link.Playlist,
		Out:      link.Files + link.Missing,
		Waiting:  link.Unsent,
	}, true
}

// LinkMix makes a playlist on YouTube Music of the mix id, named title,
// without the < and > YouTube refuses in a name (stepTitle), private
// unless o says otherwise, and keeps it in step with the mix from
// then on. It holds the mix's tracks in its order, a track the mix holds
// twice twice; Spotify tracks go in as their recordings there, found as a
// save of tracks finds them (trackVideos), as o.Finding tells, and files
// on this computer and those with no recording stay out, which Saved
// counts. When YouTube took the playlist but not all the adds after it,
// the playlist is made with what went in, and the error says the others
// go later, with a send.
func (c *Collection) LinkMix(ctx context.Context, id, title string, o SaveOptions) (Saved, error) {
	a := c.a
	native, err := localID(id)
	if err != nil {
		return Saved{}, err
	}
	r := a.stepRemote()
	if !r.signedIn() {
		return Saved{}, errNotSignedIn
	}
	lock := a.steps.lockOf(native)
	lock.Lock()
	defer lock.Unlock()
	mix, err := a.library.Mix(native)
	switch {
	case err != nil:
		return Saved{}, err
	case mix.Link.Playlist != "":
		return Saved{}, errAlreadyLinked
	}
	title = stepTitle(title)
	account := r.account(ctx)
	o.Sure = false
	saved, videos, err := a.trackVideos(ctx, mix.Tracks, o)
	if err != nil {
		return saved, err
	}
	privacy := o.Privacy
	if privacy == "" {
		privacy = media.Private
	}
	want := sentVideos(videos)
	first := firstVideos(want)
	list, err := r.create(ctx, title, first, privacy)
	if err != nil {
		return saved, err
	}
	a.steps.noteWrite(native)
	var adds []youtube.PlaylistChange
	for _, v := range want[len(first):] {
		adds = append(adds, youtube.PlaylistChange{Kind: youtube.ChangeAdd, VideoID: v})
	}
	done, addErr := 0, error(nil)
	if len(adds) > 0 {
		_, done, addErr = r.change(ctx, list, adds, youtube.ChangeOptions{Fresh: true})
	}
	sent := want[:len(first)+done]
	saved.Added = len(sent)
	saved.Playlist = media.Playlist{
		ID:         media.ID(media.SourceYouTube, list),
		Source:     media.SourceYouTube,
		Title:      strings.TrimSpace(title),
		TrackCount: len(sent),
		Tracks:     []media.Track{},
		Artwork:    []media.Image{},
		Editable:   true,
		Deletable:  true,
		Mine:       true,
		Privacy:    privacy,
		URL:        "https://music.youtube.com/playlist?list=" + list,
	}
	link := library.YouTubeLink{Playlist: list, Account: account, Title: mix.Title, Sent: sent,
		Unsent: addErr != nil, Files: saved.Files, Missing: saved.NotFound}
	if err := a.library.LinkMix(native, mix, link); err != nil {
		return saved, err
	}
	if addErr != nil {
		a.sendLater(native, stepSettle)
		inner := addErr
		addErr = wordedLater(inner.Error()+"; the others go in once YouTube Music takes them",
			func() string { return locales.MixSyncWhyLater(ErrorWords(inner)) }, inner)
	}
	return saved, addErr
}

// firstVideos returns the videos the playlist is made with: the first of
// want, up to stepFirst, and up to the first that comes again, which
// YouTube would leave out.
func firstVideos(want []string) []string {
	seen := map[string]bool{}
	for i, v := range want {
		if i == stepFirst || seen[v] {
			return want[:i]
		}
		seen[v] = true
	}
	return want
}

// UnlinkMix stops keeping the mix id in step with its playlist on YouTube
// Music, which stays as it is: edits that wait to be sent don't go.
func (c *Collection) UnlinkMix(id string) error {
	native, err := localID(id)
	if err != nil {
		return err
	}
	if err := c.a.library.Unlink(native); err != nil {
		return err
	}
	c.a.steps.forget(native)
	return nil
}
