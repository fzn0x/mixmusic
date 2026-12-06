package plugins

// The sources of songs' clips plugins add (#635): a song's own short
// video, as Spotify's Canvas, which loops muted in place of its cover on
// the now playing page. MixMusic asks no service of its own for them: a
// plugin's clip function gets the track that plays and answers with the
// clip's https address, or a file of its own folder, or null for none,
// and the app keeps what it gives (internal/app/songclips.go). A source
// that fails clipFailures times in a row, as when its service changed its
// addresses, isn't asked again until its plugin starts again, and
// Settings says why.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

// ClipSource is a source of songs' clips a plugin adds.
type ClipSource struct {
	// ID is the plugin's ID and the source's, as "canvas.canvas"; Name
	// is the plugin's name, which Settings shows.
	Plugin, ID, Name string
	pl               *plugin
	clip             jsFunc
	// key names the source in the store of clips: its plugin, the
	// plugin's version and its ID.
	key string

	mu sync.Mutex
	// fails counts the times in a row it failed, and failed is why it
	// failed last, once they reached clipFailures.
	fails  int
	failed string
}

// clipAnswer is what a plugin's clip function answers.
type clipAnswer struct {
	URL  string `json:"url"`
	File string `json:"file"`
	Type string `json:"type"`
}

func (pl *plugin) clipSource(id string, clip jsFunc) *ClipSource {
	return &ClipSource{Plugin: pl.id, ID: pl.id + "." + id, Name: pl.name, pl: pl, clip: clip,
		key: pl.id + "@" + pl.version + "/" + id}
}

// Key names the source in the store of clips.
func (c *ClipSource) Key() string { return c.key }

// Failed tells why MixMusic stopped asking the source, or "" while it
// asks it.
func (c *ClipSource) Failed() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.failed
}

// SongClip asks the plugin for the clip of the song t, clipWait at most:
// app.ErrNoClip when it answers none.
func (c *ClipSource) SongClip(ctx context.Context, t media.Track) (app.SongClip, error) {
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
		c.told(err)
	}
	return clip, err
}

// told counts what a source answered: a clip or none ends a run of
// failures, and the source fails once clipFailures came in a row.
func (c *ClipSource) told(err error) {
	if err != nil && errors.Is(err, app.ErrNoClip) {
		err = nil
	}
	c.mu.Lock()
	changed := false
	switch {
	case err == nil:
		c.fails = 0
	default:
		c.fails++
		if c.fails >= clipFailures && c.failed == "" {
			c.failed = err.Error()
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

// ClipSources returns the sources of songs' clips plugins add, in the
// order they're asked, those MixMusic stopped asking too.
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
		if c.Failed() == "" {
			out = append(out, c)
		}
	}
	return out
}
