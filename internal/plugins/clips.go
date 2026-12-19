package plugins

// The sources of clips plugins add: a song's own short video (#635), as
// Spotify's Canvas, which loops muted in place of its cover on the now
// playing page, and an album's (#927), which does the same after the
// song's. MixMusic asks no service of its own for them: a plugin's clip
// function gets the track that plays and answers with the clip's https
// address, or a file of its own folder, or null for none, and its album
// function gets the album's title, artists and length and answers with
// the renditions of the album's clip, at https addresses, or null; the
// app keeps what they give (internal/app/songclips.go, albumclips.go). A source
// that fails clipFailures times in a row, as when its service changed its
// addresses, isn't asked again until its plugin starts again, and
// Settings says why.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/grafana/sobek"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	// clipFailures is how many times in a row a source of clips fails
	// before MixMusic stops asking it.
	clipFailures = 3
	// clipWait bounds how long a source takes to answer.
	clipWait = 30 * time.Second
)

// errClipStopped is a clip asked of a plugin that stopped.
var errClipStopped = errors.New("the plugin stopped")

// ClipSource is a source of songs' clips, albums' or both a plugin adds.
type ClipSource struct {
	// ID is the plugin's ID and the source's, as "canvas.canvas"; Name
	// is the plugin's name, which Settings shows.
	Plugin, ID, Name string
	pl               *plugin
	// clip gives songs' clips and album albums' (nil for none).
	clip, album jsFunc
	// key names the source in the store of clips: its plugin, the
	// plugin's version and its ID.
	key string

	mu sync.Mutex
	// fails counts the times in a row each of its functions failed, and
	// failed is why it failed last, once they reached clipFailures: apart
	// for songs' clips and albums', as a service that gives the one may
	// not give the other.
	fails  [2]int
	failed [2]string
}

// The functions of a source, which count their failures apart.
const (
	songKind = iota
	albumKind
)

// clipAnswer is what a plugin's clip function answers.
type clipAnswer struct {
	URL  string `json:"url"`
	File string `json:"file"`
	Type string `json:"type"`
}

func (pl *plugin) clipSource(id string, clip, album jsFunc) *ClipSource {
	return &ClipSource{Plugin: pl.id, ID: pl.id + "." + id, Name: pl.name, pl: pl, clip: clip, album: album,
		key: pl.id + "@" + pl.version + "/" + id}
}

// Key names the source in the store of clips.
func (c *ClipSource) Key() string { return c.key }

// Failed tells why MixMusic stopped asking the source, or "" while it
// asks it.
func (c *ClipSource) Failed() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	// A source that still gives one of its kinds of clips is asked.
	why := ""
	for kind, fn := range [2]jsFunc{songKind: c.clip, albumKind: c.album} {
		if fn == nil {
			continue
		}
		if c.failed[kind] == "" {
			return ""
		}
		if why == "" {
			why = c.failed[kind]
		}
	}
	return why
}

// failedAt tells why MixMusic stopped asking the function of a kind, or ""
// while it asks it.
func (c *ClipSource) failedAt(kind int) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.failed[kind]
}

// SongClip asks the plugin for the clip of the song t, clipWait at most:
// app.ErrNoClip when it answers none.
func (c *ClipSource) SongClip(ctx context.Context, t media.Track) (app.SongClip, error) {
	if c.clip == nil {
		return app.SongClip{}, app.ErrNoClip
	}
	wait, cancel := context.WithTimeout(ctx, clipWait)
	defer cancel()
	var answer clipAnswer
	none := false
	err := c.pl.askClip(wait, func() (sobek.Value, error) { return c.clip(sobek.Undefined(), c.pl.fromGo(t)) }, func(v sobek.Value) error {
		if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
			none = true
			return nil
		}
		return c.pl.decodeClip(v, &answer)
	})
	var clip app.SongClip
	switch {
	case err == nil && none:
		err = app.ErrNoClip
	case err == nil:
		clip, err = c.songClip(answer)
	case errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil:
		err = fmt.Errorf("it gave no clip in %v", clipWait)
	}
	// What MixMusic stopped, as the plugin or the frame that asked, isn't
	// the source's failure.
	if !errors.Is(err, errClipStopped) && ctx.Err() == nil {
		c.told(songKind, err)
	}
	return clip, err
}

// albumQuery is what an album function gets: the track that plays, as the
// album's clip is looked for by it.
type albumQuery struct {
	Title   string   `json:"title"`
	Artists []string `json:"artists"`
	Album   string   `json:"album"`
	// Length is in milliseconds, 0 when unknown.
	Length int64 `json:"length"`
}

// albumRendition is a rendition of an album's clip a plugin answers.
type albumRendition struct {
	URL   string `json:"url"`
	Type  string `json:"type"`
	Codec string `json:"codec"`
	// Width, Height and Bitrate are numbers that may be fractions, as
	// JavaScript's are; Bitrate is in bits a second.
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
	Bitrate float64 `json:"bitrate"`
}

// AlbumClips asks the plugin for the renditions of the clip of the album
// q names, clipWait at most: app.ErrNoClip when it answers none.
func (c *ClipSource) AlbumClips(ctx context.Context, q app.ClipQuery) ([]app.ClipRendition, error) {
	if c.album == nil {
		return nil, app.ErrNoClip
	}
	wait, cancel := context.WithTimeout(ctx, clipWait)
	defer cancel()
	query := albumQuery{Title: q.Title, Artists: q.Artists, Album: q.Album, Length: q.Length.Milliseconds()}
	if query.Artists == nil {
		query.Artists = []string{}
	}
	var raw string
	none := false
	err := c.pl.askClip(wait, func() (sobek.Value, error) { return c.album(sobek.Undefined(), c.pl.fromGo(query)) }, func(v sobek.Value) error {
		if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
			none = true
			return nil
		}
		if _, ok := v.(*sobek.Object); !ok {
			return fmt.Errorf("its album's clip is %s, not a rendition or a list of them", c.pl.describe(v))
		}
		s, err := c.pl.stringify(sobek.Undefined(), v)
		if err != nil {
			return jsError(err)
		}
		raw = s.String()
		return nil
	})
	var out []app.ClipRendition
	switch {
	case err == nil && none:
		err = app.ErrNoClip
	case err == nil:
		out, err = albumRenditions(raw)
	case errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil:
		err = fmt.Errorf("it gave no clip in %v", clipWait)
	}
	if !errors.Is(err, errClipStopped) && ctx.Err() == nil {
		c.told(albumKind, err)
	}
	return out, err
}

// albumRenditions reads a plugin's answer, one rendition or a list of
// them: those at an https address, of MP4, in H.264 (as "avc1", "avc3" or
// "h264" or "H.264", also with the parameters of RFC 6381, as
// "avc1.64001f", which an empty codec is) or HEVC ("hvc1", "hev1", "hevc",
// "h265" or "H.265"; "hev1" is kept apart, as Apple's web views play only
// "hvc1"). A rendition
// that isn't one of them is left out, and the answer fails only when none
// is.
func albumRenditions(raw string) ([]app.ClipRendition, error) {
	var list []albumRendition
	if strings.HasPrefix(strings.TrimSpace(raw), "[") {
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			return nil, fmt.Errorf("its album's clip isn't what MixMusic takes: %v", err)
		}
	} else {
		var one albumRendition
		if err := json.Unmarshal([]byte(raw), &one); err != nil {
			return nil, fmt.Errorf("its album's clip isn't what MixMusic takes: %v", err)
		}
		list = []albumRendition{one}
	}
	if len(list) == 0 {
		return nil, app.ErrNoClip
	}
	out := make([]app.ClipRendition, 0, len(list))
	var first error
	for _, r := range list {
		got, err := albumRendition1(r)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		out = append(out, got)
	}
	if len(out) == 0 {
		return nil, first
	}
	return out, nil
}

// albumRendition1 checks a rendition of an album's clip.
func albumRendition1(r albumRendition) (app.ClipRendition, error) {
	u, err := url.Parse(r.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return app.ClipRendition{}, fmt.Errorf("its album's clip's url %q isn't an https address", r.URL)
	}
	if r.Type != "" && r.Type != "video/mp4" {
		return app.ClipRendition{}, fmt.Errorf("its album's clip is %q: MixMusic plays video/mp4 in H.264 or HEVC", r.Type)
	}
	name := strings.ToLower(strings.TrimSpace(r.Codec))
	family, _, _ := strings.Cut(name, ".")
	switch name {
	case "h.264":
		family = "h264"
	case "h.265":
		family = "h265"
	}
	var codec string
	switch family {
	case "", "avc1", "avc3", "h264":
		codec = "avc1"
	case "hvc1", "hevc", "h265":
		codec = "hvc1"
	case "hev1":
		codec = "hev1"
	default:
		return app.ClipRendition{}, fmt.Errorf("its album's clip is in %q: MixMusic plays H.264 and HEVC", r.Codec)
	}
	whole := func(f float64) int {
		if f < 0 || f != f || f > 1<<31 {
			return 0
		}
		return int(math.Round(f))
	}
	return app.ClipRendition{URL: u.String(), Mime: "video/mp4", Codec: codec,
		Width: whole(r.Width), Height: whole(r.Height), Bitrate: whole(r.Bitrate)}, nil
}

// told counts what a source answered: a clip or none ends a run of
// failures, and the source fails once clipFailures came in a row.
func (c *ClipSource) told(kind int, err error) {
	if err != nil && errors.Is(err, app.ErrNoClip) {
		err = nil
	}
	c.mu.Lock()
	changed := false
	switch {
	case err == nil:
		c.fails[kind] = 0
	default:
		c.fails[kind]++
		if c.fails[kind] >= clipFailures && c.failed[kind] == "" {
			c.failed[kind] = err.Error()
			changed = true
		}
	}
	c.mu.Unlock()
	if changed {
		c.pl.h.changed()
	}
}

// songClip is the clip a plugin answered, once checked: at an https
// address, or in a file of the plugin's own folder, of MP4 or WebM.
func (c *ClipSource) songClip(a clipAnswer) (app.SongClip, error) {
	var clip app.SongClip
	switch {
	case a.URL != "" && a.File != "":
		return clip, errors.New("its clip has a url and a file: it gives one of them")
	case a.URL != "":
		u, err := url.Parse(a.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return clip, fmt.Errorf("its clip's url %q isn't an https address", a.URL)
		}
		clip.URL = u.String()
		clip.Mime = a.Type
		if clip.Mime == "" {
			clip.Mime = clipType(u.Path)
		}
	case a.File != "":
		if !addons.ValidFile(a.File) {
			return clip, fmt.Errorf("its clip's file %q isn't a file of its folder", a.File)
		}
		h, id, name := c.pl.h, c.Plugin, a.File
		clip.File = name
		clip.Open = func() (io.ReadCloser, error) {
			files, err := h.a.AddonFiles(addons.KindPlugin, id)
			if err != nil {
				return nil, err
			}
			return files.Open(name)
		}
		clip.Mime = a.Type
		if clip.Mime == "" {
			clip.Mime = clipType(name)
		}
	default:
		return clip, errors.New("its clip has neither a url nor a file")
	}
	if clip.Mime != "video/mp4" && clip.Mime != "video/webm" {
		return app.SongClip{}, fmt.Errorf("its clip is %q: MixMusic plays video/mp4 and video/webm", clip.Mime)
	}
	return clip, nil
}

// clipType is the type of a clip by the extension of its name: WebM, or
// MP4 for any other.
func clipType(name string) string {
	if strings.EqualFold(path.Ext(name), ".webm") {
		return "video/webm"
	}
	return "video/mp4"
}

// decodeClip reads a plugin's answer into out, through JSON.
func (pl *plugin) decodeClip(v sobek.Value, out *clipAnswer) error {
	if _, ok := v.(*sobek.Object); !ok {
		return fmt.Errorf("its clip is %s, not an object with a url or a file", pl.describe(v))
	}
	s, err := pl.stringify(sobek.Undefined(), v)
	if err != nil {
		return jsError(err)
	}
	if err := json.Unmarshal([]byte(s.String()), out); err != nil {
		return fmt.Errorf("its clip isn't what MixMusic takes: %v", err)
	}
	return nil
}

// askClip calls a function of the plugin on its loop, with call, and
// hands what it gives, once settled when it's a promise, to take, on the
// loop too. It returns what take returns, or what the function threw or
// the promise was rejected with, unless ctx ends first, or the plugin
// stops.
func (pl *plugin) askClip(ctx context.Context, call func() (sobek.Value, error), take func(sobek.Value) error) error {
	// The first answer counts; the loop never waits on the channel.
	done := make(chan error, 1)
	send := func(err error) {
		select {
		case done <- err:
		default:
		}
	}
	posted := pl.loop.post(func() {
		if pl.stopping {
			send(errClipStopped)
			return
		}
		v, err := call()
		if err != nil {
			send(jsError(err))
			return
		}
		// Promise.resolve settles a value, a promise and a thenable alike.
		vm := pl.vm
		promise := vm.Get("Promise").ToObject(vm)
		resolve, ok := sobek.AssertFunction(promise.Get("resolve"))
		if !ok {
			send(errors.New("its Promise has no resolve"))
			return
		}
		settled, err := resolve(promise, v)
		if err != nil {
			send(jsError(err))
			return
		}
		then, ok := sobek.AssertFunction(settled.ToObject(vm).Get("then"))
		if !ok {
			send(errors.New("its Promise has no then"))
			return
		}
		fulfilled := vm.ToValue(func(call sobek.FunctionCall) sobek.Value {
			send(take(call.Argument(0)))
			return sobek.Undefined()
		})
		rejected := vm.ToValue(func(call sobek.FunctionCall) sobek.Value {
			send(jsValueError(call.Argument(0)))
			return sobek.Undefined()
		})
		if _, err := then(settled, fulfilled, rejected); err != nil {
			send(jsError(err))
		}
	})
	if !posted {
		return errClipStopped
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-pl.ctx.Done():
		return errClipStopped
	}
}

// ClipSources returns the sources of songs' and albums' clips plugins add,
// in the order they're asked, those MixMusic stopped asking too.
func (h *Host) ClipSources() []*ClipSource {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]*ClipSource(nil), h.clipSources...)
}

// SongClipSources returns the sources of songs' clips MixMusic asks, in
// their order: those that didn't fail.
func (h *Host) SongClipSources() []app.SongClipSource {
	var out []app.SongClipSource
	for _, c := range h.ClipSources() {
		if c.clip != nil && c.failedAt(songKind) == "" {
			out = append(out, c)
		}
	}
	return out
}

// AlbumClipSources returns the sources of albums' clips MixMusic asks, in
// their order: those that didn't fail.
func (h *Host) AlbumClipSources() []app.AlbumClipSource {
	var out []app.AlbumClipSource
	for _, c := range h.ClipSources() {
		if c.album != nil && c.failedAt(albumKind) == "" {
			out = append(out, c)
		}
	}
	return out
}
