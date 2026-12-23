package main

// Keeping a mix in step with a playlist on YouTube Music (#642). Share ›
// As a YouTube Music playlist… and Save as a YouTube Music playlist, in a
// mix's More menu, have Keep it in step under the name, on at first: the
// playlist made then follows the mix's edits, and the edits made there
// come back to the mix as its page opens or is refreshed; cleared, the
// mix is copied once, as before. Keep in step with YouTube Music, in the
// More menu of a mix that isn't linked, links it to a new private
// playlist; Stop keeping in step unlinks it, and Open on YouTube Music
// opens the playlist. A linked mix's page says so under its name, and its
// Delete asks whether to delete the playlist too. The app sends the edits
// (internal/app/mixsync.go).

import (
	"context"
	"log"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// The changes of a mix's link that keeping it in step asks of the app;
// tests answer for YouTube Music.
var (
	linkOnYouTube = func(s *shell, ctx context.Context, id, title string, o app.SaveOptions) (app.Saved, error) {
		return s.svc.Collection.LinkMix(ctx, id, title, o)
	}
	bringBackFromYouTube = func(s *shell, ctx context.Context, id string) (bool, error) {
		return s.svc.Collection.BringBackMix(ctx, id)
	}
	mixLinkOf = func(s *shell, id string) (app.MixLink, bool) {
		return s.svc.Collection.MixLink(id)
	}
	unlinkOnYouTube = func(s *shell, id string) error {
		return s.svc.Collection.UnlinkMix(id)
	}
)

// bringBackWait is how long the bring-back of a mix's page waits for
// YouTube Music.
const bringBackWait = 2 * time.Minute

// nameCheck is a check box under the name a dialog asks for, which the
// dialog's done reads.
type nameCheck struct {
	label string
	on    bool
}

// mixSyncView is what the window holds of the mixes kept in step: the
// check box of the delete of one, for the mix deleteFor.
type mixSyncView struct {
	deleteToo bool
	deleteFor string
}

// mixLinkKey is the key of s.keeping that is set while the mix id is
// linked to a new playlist.
func mixLinkKey(id string) string { return "mix-link:" + id }

// isMix reports whether id is a mix's.
func isMix(id string) bool {
	source, _, err := media.ParseID(id)
	return err == nil && source == media.SourceLocal
}

// offerKeepInStep puts Keep it in step, on at first, under the name that
// the dialog just opened asks for, the name of a playlist on YouTube Music
// to make of the mix, whose tracks are tracks, while it isn't linked yet:
// ticked, the playlist made, that privacy says who may open, keeps in step
// with the mix; cleared, the dialog does what it did.
func (s *shell) offerKeepInStep(mix media.Playlist, tracks []media.Track, privacy media.Privacy) {
	p := s.naming
	if p == nil || !isMix(mix.ID) {
		return
	}
	if _, linked := mixLinkOf(s, mix.ID); linked {
		return
	}
	check := &nameCheck{label: locales.MixSyncKeepBox(), on: true}
	once := p.done
	p.check = check
	p.done = func(name string) {
		if !check.on {
			once(name)
			return
		}
		s.linkMix(mix, tracks, name, privacy, true)
	}
}

// linkMix links mix, whose tracks are tracks, to a new playlist on YouTube
// Music named name, that privacy says who may open, beside the window. Its
// toast counts up as the Spotify tracks are looked for there, as a save's
// does (savequeue.go), then tells how many went in, and why the others
// didn't. An unlisted one, shared, has its link copied, as Share's. The
// playlist joins the library's list, and opens when open is set.
func (s *shell) linkMix(mix media.Playlist, tracks []media.Track, name string, privacy media.Privacy, open bool) {
	key := mixLinkKey(mix.ID)
	s.keeping[key] = true
	id := saveToast()
	o := app.SaveOptions{Privacy: privacy, Finding: s.findingToast(id)}
	if findsOnYouTube(tracks) {
		s.keyedToasts = append(s.keyedToasts, ui.Toast{ID: id, Title: locales.ExploreFinding(), Timeout: -1})
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), saveWait(len(tracks)))
		defer cancel()
		saved, err := linkOnYouTube(s, ctx, mix.ID, name, o)
		s.update(func() {
			delete(s.keeping, key)
			s.forget("playlist:" + mix.ID)
			p := saved.Playlist
			if p.ID == "" {
				s.keyedToasts = append(s.keyedToasts, ui.Toast{ID: id, Title: locales.MixSyncLinkFailed(mix.Title, errorText(err)), Type: "error"})
				return
			}
			s.keepPlaylist("youtube:playlists", p)
			message := locales.MixSyncLinkedAll(mix.Title, saved.Added)
			if why := saveReasons(saved, err); why != "" {
				message = locales.MixSyncLinkedSome(mix.Title, saved.Added, saved.Asked, why)
			}
			s.keyedToasts = append(s.keyedToasts, ui.Toast{ID: id, Title: message})
			if privacy == media.Unlisted {
				copyText(p.URL)
				s.notes = append(s.notes, notice(locales.CollabShared(p.Title)))
			}
			if open {
				s.navigate(playlistPath(p.ID))
			}
		})
	}()
}

// withMixSync is menu, the More menu of the page of the mix p, whose
// tracks are tracks, with the items of its link: Keep in step with YouTube
// Music while it isn't linked and the user is signed in there; Open on
// YouTube Music and Stop keeping in step once it is.
func (s *shell) withMixSync(menu func(m *ui.Menu), p media.Playlist, tracks []media.Track) func(m *ui.Menu) {
	if !isMix(p.ID) {
		return menu
	}
	link, linked := mixLinkOf(s, p.ID)
	if !linked && !s.signedIn(media.SourceYouTube) {
		return menu
	}
	return func(m *ui.Menu) {
		menu(m)
		m.Separator()
		if !linked {
			m.Item(locales.MixSyncLinkItem()).Disabled(s.keeping[mixLinkKey(p.ID)]).OnClick(func() {
				s.linkMix(p, tracks, p.Title, media.Private, false)
			})
			return
		}
		m.Item(locales.LibraryOpenOn(sourceName(media.SourceYouTube))).OnClick(func() {
			s.openExternal(link.URL)
		})
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
		if m.Item(locales.MixSyncStopItem()).Chosen() {
			if err := unlinkOnYouTube(s, p.ID); err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.forget("playlist:" + p.ID)
			s.notes = append(s.notes, notice(locales.MixSyncStopped(p.Title)))
		}
	}
}

// mixLinkFact is the fact of the head of the mix p that tells it keeps in
// step with YouTube Music, and how many of its tracks stay out; or "".
func (s *shell) mixLinkFact(p media.Playlist) string {
	if !isMix(p.ID) {
		return ""
	}
	link, linked := mixLinkOf(s, p.ID)
	switch {
	case !linked:
		return ""
	case link.Out > 0:
		return locales.MixSyncLinkedOut(link.Out)
	}
	return locales.MixSyncLinked()
}

// bringingBack is get, which fetches the page of the playlist id, key,
// which for a mix kept in step brings back the edits made on YouTube Music
// too, beside the page, as it opens or is refreshed: once that changed the
// mix, the page reads it again.
func (s *shell) bringingBack(key, id string, get func(ctx context.Context) (media.Playlist, error)) func(ctx context.Context) (media.Playlist, error) {
	if !isMix(id) {
		return get
	}
	return func(ctx context.Context) (media.Playlist, error) {
		p, err := get(ctx)
		if _, linked := mixLinkOf(s, id); linked && err == nil {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), bringBackWait)
				defer cancel()
				changed, err := bringBackFromYouTube(s, ctx, id)
				if err != nil {
					log.Printf("mixmusic: bringing back the edits of a mix made on YouTube Music: %v", err)
				}
				if changed {
					s.update(func() { s.refetch(key) })
				}
			}()
		}
		return p, err
	}
}

// confirmMixDelete asks before the mix s.deleteID is deleted, while
// s.deleting is set, and reports whether the user chose to delete it. Of
// a mix kept in step, it asks whether to delete its playlist on YouTube
// Music too, with a check box, off at first: also deletes it then, once
// the mix is gone, and does nothing otherwise.
func (s *shell) confirmMixDelete() (chosen bool, also func()) {
	also = func() {}
	link, linked := mixLinkOf(s, s.deleteID)
	if !linked {
		return s.confirm("delete-mix", &s.deleting, locales.CollectionDeleteMix(), locales.CollectionDeleteMixQuestion(s.deleteTitle), locales.LibraryDelete()), also
	}
	v := &s.mixSync
	if v.deleteFor != s.deleteID {
		v.deleteFor, v.deleteToo = s.deleteID, false
	}
	message := locales.CollectionDeleteMixQuestion(s.deleteTitle)
	s.dialog(&s.deleting, dialogOptions{key: "delete-mix", title: locales.CollectionDeleteMix(), width: 480, alert: true, message: message}, func() {
		// TODO(mygo 1.0): .FontSize(s.lk.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(message).Style(style.FontSize(s.lk.bodySize()))
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep v.deleteToo in a *ui.Signal and pass it
		s.pointerKeys(ui.Checkbox(&v.deleteToo, locales.MixSyncDeleteToo()).Key("delete-mix-playlist"))
	}, func() {
		// TODO(mygo 1.0): this handler changes s.deleting, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("delete-mix-cancel", locales.ShortcutsCancel(), false).OnClick(func() {
			s.deleting = false
		})
		// TODO(mygo 1.0): this handler changes chosen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("delete-mix-ok", locales.LibraryDelete(), true).AutoFocus().OnClick(func() {
			s.deleting, chosen = false, true
		})
	})
	if !s.deleting {
		v.deleteFor = ""
	}
	if chosen && v.deleteToo {
		title, playlist := s.deleteTitle, link.Playlist
		also = func() { s.deleteLinkedPlaylist(title, playlist) }
	}
	return chosen, also
}

// deleteLinkedPlaylist deletes from YouTube Music the playlist, by its
// MixMusic ID, that the mix title, deleted, kept in step with, beside the
// window, and tells what came of it.
func (s *shell) deleteLinkedPlaylist(title, playlist string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := deleteOnYouTube(s, ctx, playlist)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, player.Notice{Message: locales.CollectionDeleteFailed(title, errorText(err)), Error: true})
				return
			}
			s.dropPlaylist("youtube:playlists", playlist)
			s.forget("playlist:" + playlist)
			s.notes = append(s.notes, notice(locales.CollectionDeletedYouTube(title)))
		})
	}()
}
