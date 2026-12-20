package main

// The network folders of Settings › Playback › Music on this computer
// (#925): a folder of music on a WebDAV server, as a NAS's, the user's
// files on a Nextcloud server, or a folder of an SMB share, which MixMusic
// reads over the network. Add a network folder opens a form of its
// address, the user and the password, or for an SMB share, a guest's
// switch in their place, which the app checks before it keeps the password
// in the credential store and the settings keep the folder; each folder's
// row tells what the last scan found of it, with a way to type its
// password again and to take it out of the library. Phones read their own
// folder alone (phonemusic.go).

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The keys of the drafts of the network folders' inputs, and of what the
// form keeps between frames: shareOpenKey is "1" while the form shows, and
// shareGuestKey while an SMB share is to be read as a guest, shareBusyKey
// says what is under way, "add" or a folder's ID, and sharePasswordFor is
// the ID of the folder whose password is typed again.
const (
	shareAddressKey   = "share-address"
	shareUserKey      = "share-user"
	sharePasswordKey  = "share-password"
	shareGuestKey     = "share-guest"
	shareOpenKey      = "share-open"
	shareBusyKey      = "share-busy"
	sharePasswordFor  = "share-password-for"
	shareNewPassword  = "share-new-password"
	shareCheckTimeout = time.Minute
)

// addShareButton opens the form that adds a network folder.
func (s *shell) addShareButton(c *ui.Context) {
	if s.button(c, "computer-share-add", locales.ComputerSettingsAddShare(), false).Label(locales.ComputerSettingsAddShareLabel()).Clicked() {
		s.listenbrainzDraft(shareOpenKey).text = "1"
	}
}

// shareRows are the rows of the network folders, and the form that adds
// one while it's open.
func (s *shell) shareRows(c *ui.Context, st localfiles.Status) {
	for i, n := range s.set.NetworkShares {
		name := n.Name()
		f := folderStatus(st, localfiles.ShareRoot(n.ID))
		s.rowWith(c, name, func() { s.folderLine(c, st, f) }, func() {
			// A guest's keeps no password.
			if !n.Guest && s.button(c, "computer-share-password-"+count(i), locales.ComputerShareChangePassword(), false).
				Label(locales.ComputerShareChangePasswordLabel(name)).Clicked() {
				s.listenbrainzDraft(sharePasswordFor).text = n.ID
				s.listenbrainzDraft(shareNewPassword).text = ""
			}
			// Not while its password is checked, which would keep it for a
			// folder taken out.
			busy := s.listenbrainzDraft(shareBusyKey).text == n.ID
			if s.button(c, "computer-share-remove-"+count(i), locales.ComputerSettingsRemove(), false).Disabled(busy).
				Label(locales.ComputerSettingsRemoveLabel(name)).Clicked() {
				s.removeShare(n)
			}
		}, name, "webdav", "nextcloud", "smb", "samba", "windows", "nas", "network", "share")
		if s.listenbrainzDraft(sharePasswordFor).text == n.ID {
			s.sharePasswordRow(c, n)
		}
	}
	if s.listenbrainzDraft(shareOpenKey).text == "1" {
		s.shareForm(c)
	}
}

// shareForm is the form that adds a network folder: its address, the user
// and the password, with the warning of plain http, or of an SMB share's,
// which may be a guest's, of neither, and add, which checks them first.
func (s *shell) shareForm(c *ui.Context) {
	k := &s.lk
	about := locales.ComputerShareAbout(secretWhere())
	s.found(c, locales.ComputerSettingsAddShareLabel(), about+" WebDAV Nextcloud SMB Samba NAS", func() {
		ui.Text(c, about).FontSize(k.smallSize()).TextColor(k.muted).Padding(12, 0).MaxWidth(720)
		addr, user, password := s.listenbrainzDraft(shareAddressKey), s.listenbrainzDraft(shareUserKey), s.listenbrainzDraft(sharePasswordKey)
		s.rowOf(c, locales.LibrefmSettingsAddress(), locales.ComputerShareAddressHint(), func() {
			keyboard(ui.TextInput(c.Key(shareAddressKey), &addr.text), fieldURL).Placeholder("https://nas.example.com/dav/music").Width(260).
				Label(locales.LibrefmSettingsAddress())
		})
		smb := app.SMBAddress(addr.text)
		guestDraft := s.listenbrainzDraft(shareGuestKey)
		guest := smb && guestDraft.text == "1"
		if smb {
			s.rowOf(c, locales.ComputerShareGuest(), locales.ComputerShareGuestHint(), func() {
				on := guest
				if s.switchOf(c.Key(shareGuestKey), &on).Label(locales.ComputerShareGuest()).Changed() {
					guestDraft.text = ""
					if on {
						guestDraft.text = "1"
					}
				}
			})
		}
		if !guest {
			s.rowOf(c, locales.ServerSettingsUser(), "", func() {
				keyboard(ui.TextInput(c.Key(shareUserKey), &user.text), fieldCode).Width(260).Label(locales.ServerSettingsUser())
			})
			s.rowOf(c, locales.NetworkPassword(), locales.ComputerShareAppPassword(), func() {
				keyboard(ui.TextInput(c.Key(sharePasswordKey), &password.text), fieldCode).Password().Width(260).Label(locales.NetworkPassword())
			})
		}
		switch {
		case plainHTTP(addr.text):
			ui.Text(c, locales.ServerSettingsPlain()).FontSize(k.smallSize()).TextColor(k.danger).Padding(8, 0).MaxWidth(720)
		case smb && !guest:
			ui.Text(c, locales.ComputerShareSMBPlain()).FontSize(k.smallSize()).TextColor(k.muted).Padding(8, 0).MaxWidth(720)
		}
		busy := s.listenbrainzDraft(shareBusyKey).text == "add"
		label := locales.SuggestionsAdd()
		if busy {
			label = locales.ServerSettingsTesting()
		}
		a, u, p := strings.TrimSpace(addr.text), strings.TrimSpace(user.text), password.text
		// An SMB share is read as a user, or as a guest.
		missing := a == "" || smb && !guest && u == ""
		ui.Row(c).Gap(8).Padding(12, 0).Children(func() {
			if s.button(c, "computer-share-in", label, true).Disabled(busy || missing).Clicked() {
				s.addShare(a, u, p, guest)
			}
			if s.button(c, "computer-share-cancel", locales.LibraryCancel(), false).Disabled(busy).Clicked() {
				s.closeShareForm()
			}
		})
	})
}

// closeShareForm closes the form, forgetting what it held.
func (s *shell) closeShareForm() {
	for _, key := range []string{shareOpenKey, shareAddressKey, shareUserKey, sharePasswordKey, shareGuestKey} {
		s.listenbrainzDraft(key).text = ""
	}
}

// addShare checks the network folder at address, as user with password,
// or as a guest when guest is set, beside the main thread, and adds it to
// the library once it answers.
func (s *shell) addShare(address, user, password string, guest bool) {
	s.listenbrainzDraft(shareBusyKey).text = "add"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), shareCheckTimeout)
		defer cancel()
		var n settings.NetworkShare
		var err error
		if guest {
			n, err = s.svc.LocalFiles.AddShareAsGuest(ctx, address)
		} else {
			n, err = s.svc.LocalFiles.AddShare(ctx, address, user, password)
		}
		s.update(func() {
			s.listenbrainzDraft(shareBusyKey).text = ""
			if err != nil {
				s.notes = append(s.notes, wordsNotice(err))
				return
			}
			if slices.ContainsFunc(s.set.NetworkShares, func(o settings.NetworkShare) bool { return o.Address == n.Address && o.User == n.User }) {
				// The password kept for the new one goes, beside the main
				// thread: the folder's own stays.
				go s.svc.LocalFiles.ForgetShare(n.ID)
				s.notes = append(s.notes, notice(locales.ComputerInLibrary(n.Name())))
				return
			}
			s.closeShareForm()
			s.set.NetworkShares = append(slices.Clone(s.set.NetworkShares), n)
			s.save()
			s.notes = append(s.notes, notice(locales.ComputerReadingFolder(n.Name())))
		})
	}()
}

// sharePasswordRow is the field of the password of the network folder n,
// typed again, with save, which checks it first, and cancel.
func (s *shell) sharePasswordRow(c *ui.Context, n settings.NetworkShare) {
	password := s.listenbrainzDraft(shareNewPassword)
	busy := s.listenbrainzDraft(shareBusyKey).text == n.ID
	save := locales.LibrarySave()
	if busy {
		save = locales.ServerSettingsTesting()
	}
	// Under the search of the settings, as its folder's row is.
	s.found(c, n.Name(), locales.NetworkPassword(), func() {
		s.rowOf(c, locales.NetworkPassword(), locales.ComputerShareAppPassword(), func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				keyboard(ui.TextInput(c.Key(shareNewPassword), &password.text), fieldCode).Password().Width(200).
					Label(locales.ComputerShareChangePasswordLabel(n.Name()))
				if s.button(c, "computer-share-password-save", save, true).Disabled(busy).Clicked() {
					s.setSharePassword(n, password.text)
				}
				if s.button(c, "computer-share-password-cancel", locales.LibraryCancel(), false).Disabled(busy).Clicked() {
					s.listenbrainzDraft(sharePasswordFor).text = ""
					password.text = ""
				}
			})
		})
	})
}

// setSharePassword checks password with the network folder n, beside the
// main thread, and keeps it in place of its password once it's taken.
func (s *shell) setSharePassword(n settings.NetworkShare, password string) {
	s.listenbrainzDraft(shareBusyKey).text = n.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), shareCheckTimeout)
		defer cancel()
		err := s.svc.LocalFiles.SetSharePassword(ctx, n.ID, password)
		s.update(func() {
			s.listenbrainzDraft(shareBusyKey).text = ""
			if err != nil {
				s.notes = append(s.notes, wordsNotice(err))
				return
			}
			s.listenbrainzDraft(sharePasswordFor).text = ""
			s.listenbrainzDraft(shareNewPassword).text = ""
			s.notes = append(s.notes, notice(locales.ComputerReadingFolder(n.Name())))
		})
	}()
}

// removeShare takes the network folder n out of the library, after
// asking: the app forgets its password once the settings no longer name
// it, and its files stay on the server.
func (s *shell) removeShare(n settings.NetworkShare) {
	s.ask(locales.ComputerRemoveFolderTitle(), locales.ComputerRemoveFolderQuestion(n.Name()),
		locales.LibraryRemove(), func() {
			s.set.NetworkShares = slices.DeleteFunc(slices.Clone(s.set.NetworkShares), func(o settings.NetworkShare) bool { return o.ID == n.ID })
			s.save()
		})
}

// problemWords words why the music folder f can't be read: a network
// folder's problem names its server.
func (s *shell) problemWords(f localfiles.Folder) string {
	if id, rel, ok := localfiles.ShareOf(f.Path); ok && rel == "" {
		for _, n := range s.set.NetworkShares {
			if n.ID == id {
				return s.lk.sentence(app.ShareProblemWords(f.Problem, n.Host()))
			}
		}
	}
	return folderProblem(f.Problem)
}
