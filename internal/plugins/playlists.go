package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/grafana/sobek"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/playlistio"
)

// The sources of playlists plugins add with api.playlists.addSource
// (#654): the app asks them for the songs of a playlist of Spotify's that
// Spotify shows apps none of the tracks of, as one someone else made,
// when the user copies it into a mix (internal/app's playlistplugins.go),
// and reads none of Spotify's pages for them itself. A source's read gets
// the playlist, with its link, and answers on the plugin's loop with its
// songs, or with null for one it can't read.

// addPlaylistSource adds the plugin's source of playlists id, which read
// answers for. It goes as the plugin stops, or as the function returned is
// called; the windows hear of it as it comes and goes.
func (pl *plugin) addPlaylistSource(id string, read jsFunc) func() {
	h := pl.h
	remove := h.a.AddPlaylistSource(app.PluginPlaylistSource{Plugin: pl.id, PluginName: pl.name, ID: id,
		Read: func(ctx context.Context, q app.PlaylistQuery) (app.PluginPlaylist, error) {
			return pl.playlistOf(ctx, read, q)
		}})
	gone := func() {
		remove()
		h.changed()
	}
	stop := context.AfterFunc(pl.ctx, gone)
	h.changed()
	return func() {
		if stop() {
			gone()
		}
	}
}

// playlistOf asks read, on the plugin's loop, for the songs of the
// playlist q names, and waits for its answer, for ctx to end, or for the
// plugin to stop. A read that ended before the loop came to it isn't
// asked.
func (pl *plugin) playlistOf(ctx context.Context, read jsFunc, q app.PlaylistQuery) (app.PluginPlaylist, error) {
	type answer struct {
		p   app.PluginPlaylist
		err error
	}
	answered := make(chan answer, 1)
	tell := func(p app.PluginPlaylist, err error) {
		select {
		case answered <- answer{p, err}:
		default:
		}
	}
	asked := pl.loop.post(func() {
		if ctx.Err() != nil {
			return
		}
		if pl.stopping {
			tell(app.PluginPlaylist{}, errStopped)
			return
		}
		v, err := read(sobek.Undefined(), pl.fromGo(playlistQueryOf(q)))
		if err != nil {
			tell(app.PluginPlaylist{}, thrown(err))
			return
		}
		pl.await(v, func(v sobek.Value, err error) {
			if err != nil {
				tell(app.PluginPlaylist{}, err)
				return
			}
			tell(pl.playlistValue(v))
		})
	})
	if !asked {
		return app.PluginPlaylist{}, errStopped
	}
	select {
	case a := <-answered:
		return a.p, a.err
	case <-ctx.Done():
		return app.PluginPlaylist{}, ctx.Err()
	case <-pl.ctx.Done():
		return app.PluginPlaylist{}, errStopped
	}
}

// playlistValue reads what a source's read gave: a playlist, of the SDK's
// SourcePlaylist; null or undefined, app.ErrNoPlaylist. The app holds its
// songs to what a list's file gives (playlistio.Checked).
func (pl *plugin) playlistValue(v sobek.Value) (app.PluginPlaylist, error) {
	if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
		return app.PluginPlaylist{}, app.ErrNoPlaylist
	}
	if _, ok := v.(*sobek.Object); !ok {
		return app.PluginPlaylist{}, fmt.Errorf("its answer is %s, not a playlist", pl.describe(v))
	}
	s, err := pl.stringify(sobek.Undefined(), v)
	if err != nil {
		return app.PluginPlaylist{}, thrown(err)
	}
	var in sourcePlaylist
	if s == nil || sobek.IsUndefined(s) {
		return app.PluginPlaylist{}, fmt.Errorf("its answer is %s, not a playlist", pl.describe(v))
	}
	if err := json.Unmarshal([]byte(s.String()), &in); err != nil {
		return app.PluginPlaylist{}, fmt.Errorf("its answer isn't a playlist MixMusic takes: %v", err)
	}
	return in.playlist(), nil
}

// sourcePlaylist is a playlist as a source's read gives it, the SDK's
// SourcePlaylist: its numbers may be of any kind.
type sourcePlaylist struct {
	Title  string `json:"title"`
	Tracks []struct {
		Title      string   `json:"title"`
		Artists    []string `json:"artists"`
		Album      string   `json:"album"`
		DurationMs float64  `json:"durationMs"`
		ISRC       string   `json:"isrc"`
		SpotifyID  string   `json:"spotifyId"`
		VideoID    string   `json:"videoId"`
	} `json:"tracks"`
	Total float64 `json:"total"`
}

// playlist is in as the app takes it, its lengths and its total in whole
// numbers.
func (in sourcePlaylist) playlist() app.PluginPlaylist {
	p := app.PluginPlaylist{Title: in.Title, Songs: make([]playlistio.Entry, len(in.Tracks)), Total: max(wholeMs(in.Total), 0)}
	for i, t := range in.Tracks {
		p.Songs[i] = playlistio.Entry{Title: t.Title, Artists: t.Artists, Album: t.Album,
			Duration: time.Duration(max(wholeMs(t.DurationMs), 0)) * time.Millisecond, ISRC: t.ISRC, SpotifyID: t.SpotifyID,
			VideoID: t.VideoID}
	}
	return p
}

// playlistQuery is what a source of playlists is asked to read, the SDK's
// PlaylistQuery.
type playlistQuery struct {
	ID         string `json:"id"`
	Source     string `json:"source"`
	URL        string `json:"url"`
	Title      string `json:"title,omitempty"`
	Owner      string `json:"owner,omitempty"`
	TrackCount int    `json:"trackCount,omitempty"`
}

func playlistQueryOf(q app.PlaylistQuery) playlistQuery {
	return playlistQuery{ID: q.ID, Source: string(q.Source), URL: q.URL, Title: q.Title, Owner: q.Owner, TrackCount: q.TrackCount}
}
