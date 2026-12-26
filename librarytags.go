package main

// Tags of the library (internal/library/tags.go): Tags…, in the menu of a
// mix, of a playlist or an album of a service's library, and of an album
// on this computer, on its tile and in its page's More menu, puts the
// user's tags on it and takes them off, and makes a new one. Manage tags
// makes, renames, recolours, orders and deletes them, and its Choose
// items… tags many items at once. Once a tag exists, a row of chips above
// Library › Mixes, and in Library › Tags, which shows the mixes, the
// services' playlists and albums and the albums on this computer
// together, chooses the tags they show: those with any of them, or with
// all. settings.json keeps the choice, by the tags' IDs, and a tag
// deleted leaves it. An album's tags hold for every version its tile
// groups. Each tag has a colour of a palette made to read on every
// theme, light and dark.

import (
	"image/color"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/hct"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// tagsView is how the user tags their library, beyond what library.json
// and settings.json keep.
type tagsView struct {
	// itemSig is what the Tags… dialog tags, nil while it's closed, and
	// managingSig whether Manage tags shows (item, managing).
	itemSig     *ui.Signal[*tagTarget]
	managingSig *ui.Signal[bool]
	// edit is the tag Manage tags shows, choosing the tag whose items it
	// lists, and deleting the tag it asks to delete, "" for none: handlers
	// change them, and touch makes the dialog again.
	edit, choosing, deleting string
	// nameSig is the name of a new tag, as typed in Manage tags; renameSig
	// the name of the tag edit, as typed; querySig the search of Choose
	// items (name, rename, query).
	nameSig, renameSig, querySig *ui.Signal[string]
	// inks are the tags' colours as they read on the grounds asked.
	inks map[tagInkKey]style.Color
}

func (v *tagsView) item() *ui.Signal[*tagTarget] { return signalOf(&v.itemSig, nil) }
func (v *tagsView) managing() *ui.Signal[bool]   { return signalOf(&v.managingSig, false) }
func (v *tagsView) name() *ui.Signal[string]     { return signalOf(&v.nameSig, "") }
func (v *tagsView) rename() *ui.Signal[string]   { return signalOf(&v.renameSig, "") }
func (v *tagsView) query() *ui.Signal[string]    { return signalOf(&v.querySig, "") }

// tagTarget is what the Tags… dialog tags: its mark, and the IDs it goes
// by, its own first, then those of the other versions of an album its tile
// groups.
type tagTarget struct {
	mark library.Mark
	ids  []string
}

// tagHue is a colour of the tags' palette: its name, which library.json
// keeps, and its hue and chroma in HCT, Material's colour space, whose
// tone sets how light it shows (tagShade).
type tagHue struct {
	name        string
	hue, chroma float64
}

// tagPalette are the tags' colours, in the order Manage tags shows them:
// round the wheel, then the quiet ones.
var tagPalette = []tagHue{
	{"red", 25, 70}, {"coral", 40, 60}, {"orange", 55, 64}, {"amber", 70, 60}, {"gold", 86, 52},
	{"yellow", 102, 60}, {"lime", 122, 58}, {"olive", 108, 30}, {"green", 140, 56}, {"emerald", 155, 50},
	{"mint", 170, 40}, {"teal", 185, 46}, {"cyan", 205, 44}, {"sky", 230, 44}, {"blue", 258, 56},
	{"indigo", 275, 60}, {"violet", 290, 64}, {"purple", 305, 60}, {"plum", 320, 34}, {"magenta", 335, 64},
	{"pink", 350, 56}, {"rose", 8, 46}, {"brown", 55, 26}, {"sand", 80, 16}, {"slate", 250, 8},
}

// tagNext is the order new tags take the palette's colours in: the
// first no tag has, far apart from those before.
var tagNext = []string{"blue", "red", "green", "orange", "purple", "teal", "pink", "yellow", "indigo", "lime",
	"magenta", "cyan", "coral", "emerald", "violet", "gold", "sky", "rose", "mint", "amber", "plum", "olive",
	"brown", "sand", "slate"}

// The tones of the tags' colours: light on dark grounds, and dark on
// light ones, which read at 3:1 on the grounds of the built-in themes.
const (
	tagToneDark  = 72
	tagToneLight = 48
)

// tagInkKey is a colour of the palette, on a ground, in a mode.
type tagInkKey struct {
	name   string
	ground style.Color
	dark   bool
}

// tagHueOf is the colour of the palette named name: the first for a
// name unknown, as a later version's.
func tagHueOf(name string) tagHue {
	for _, h := range tagPalette {
		if h.name == name {
			return h
		}
	}
	return tagPalette[0]
}

// tagShade is the shade of h for dark grounds, or light ones.
func tagShade(h tagHue, dark bool) color.NRGBA {
	tone := float64(tagToneLight)
	if dark {
		tone = tagToneDark
	}
	r, g, b := hct.From(h.hue, h.chroma, tone).ARGB().RGB()
	return color.NRGBA{R: r, G: g, B: b, A: 255}
}

// tagInk is the colour named name as it reads on ground: its shade of the
// look's mode, made to read there at 3:1 where a theme's ground or a
// colour file takes it too close.
func (s *shell) tagInk(name string, ground style.Color) style.Color {
	v := &s.order.tags
	key := tagInkKey{name, ground, s.lk.dark}
	if c, ok := v.inks[key]; ok {
		return c
	}
	if v.inks == nil || len(v.inks) >= 512 {
		v.inks = map[tagInkKey]style.Color{}
	}
	c := col(readableOn(tagShade(tagHueOf(name), s.lk.dark), nrgba(ground)))
	v.inks[key] = c
	return c
}

// The grounds the tags' colours show on: the chips' fill, and the
// dialogs'.
func (s *shell) chipGround() style.Color   { return col(over(nrgba(s.lk.surface2), nrgba(s.lk.bg))) }
func (s *shell) dialogGround() style.Color { return col(over(nrgba(s.lk.surface), nrgba(s.lk.bg))) }

// tagDot is the dot of a tag's colour, of size, as it reads on ground,
// with a ring of ring around it, unless ring is clear.
func (s *shell) tagDot(name string, ground style.Color, size float32, ring style.Color) {
	d := ui.Box().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.NoShrink(true), style.Background(s.tagInk(name, ground)))
	if ring.A > 0 {
		d.Style(style.BorderWidth(1.5), style.BorderColor(ring))
	}
}

// nextTagColor is the colour of a new tag, of tags: the first of tagNext
// none of them has, or one in turn once they have them all.
func nextTagColor(tags []library.Tag) string {
	for _, name := range tagNext {
		if !slices.ContainsFunc(tags, func(t library.Tag) bool { return t.Color == name }) {
			return name
		}
	}
	return tagNext[len(tags)%len(tagNext)]
}

// tagAt is where the tag of id is among tags, or -1.
func tagAt(tags []library.Tag, id string) int {
	return slices.IndexFunc(tags, func(t library.Tag) bool { return t.ID == id })
}

// tagsOn returns the IDs of the tags on the item of ids: on any of them,
// as on any version of an album.
func (s *shell) tagsOn(ids []string) []string {
	col := s.svc.Collection
	if len(ids) == 1 {
		return col.TagsOf(ids[0])
	}
	var out []string
	for _, id := range ids {
		for _, t := range col.TagsOf(id) {
			if !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	}
	return out
}

// tagsMatch reports whether an item of the tags on shows for the tags
// chosen: with any of them, or, if all, with every one. None chosen shows
// every item.
func tagsMatch(on, chosen []string, all bool) bool {
	if len(chosen) == 0 {
		return true
	}
	for _, id := range chosen {
		has := slices.Contains(on, id)
		switch {
		case all && !has:
			return false
		case !all && has:
			return true
		}
	}
	return all
}

// chosenTags returns the IDs of the tags the chips chose, of tags: a tag
// gone leaves the choice.
func (s *shell) chosenTags(tags []library.Tag) []string {
	var out []string
	for _, id := range s.set.TagFilter {
		if tagAt(tags, id) >= 0 {
			out = append(out, id)
		}
	}
	return out
}

// setTagFilter chooses the tags of ids, which settings.json keeps.
func (s *shell) setTagFilter(ids []string) {
	s.set.TagFilter = append([]string{}, ids...)
	s.save()
}

// swapTagFilter has the choice follow the tag of from, which became the
// tag of to, or, when to is "", went.
func (s *shell) swapTagFilter(from, to string) {
	if !slices.Contains(s.set.TagFilter, from) {
		return
	}
	var ids []string
	for _, id := range s.set.TagFilter {
		switch {
		case id != from:
			if id != to {
				ids = append(ids, id)
			}
		case to != "":
			ids = append(ids, to)
		}
	}
	s.setTagFilter(ids)
}

// albumIDs returns the IDs the album a goes by: its own, then those of
// the other versions its tile groups.
func (s *shell) albumIDs(a media.Album) []string {
	ids := []string{a.ID}
	for _, v := range s.versions.of[a.ID] {
		if v.ID != a.ID {
			ids = append(ids, v.ID)
		}
	}
	return ids
}

// tagsItem is the item of a menu that opens Tags… for mark's item, which
// goes by the IDs of ids, its own first.
func (s *shell) tagsItem(m *ui.Menu, mark library.Mark, ids []string) {
	m.Item(locales.LibraryTagsItem()).OnClick(func() {
		s.order.tags.item().Set(&tagTarget{mark: mark, ids: ids})
	})
}

// playlistTagsItem and albumTagsItem are tagsItem of a playlist, and of
// an album, with all its versions.
func (s *shell) playlistTagsItem(m *ui.Menu, p media.Playlist) {
	s.tagsItem(m, playlistMark(p), []string{p.ID})
}

func (s *shell) albumTagsItem(m *ui.Menu, a media.Album) { s.tagsItem(m, albumMark(a), s.albumIDs(a)) }

// withTags is the menu of a page, base, with Tags… of its item, mark's,
// which goes by the IDs of ids.
func (s *shell) withTags(base func(m *ui.Menu), mark library.Mark, ids []string) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		if base != nil {
			base(m)
		}
		s.tagsItem(m, mark, ids)
	}
}

// albumLibraryItems end the menu of the tile of an album of a service's
// library: Pin to top or Unpin, Tags… and Hide from library.
func (s *shell) albumLibraryItems(a media.Album) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		m.Separator()
		s.pinItem(m, albumMark(a))
		s.albumTagsItem(m, a)
		s.hideItem(m, albumMark(a))
	}
}

// tagChip is a chip of the row of tags, under key, labelled label, with
// the dot of the colour named dot unless it's "". A toggle tells
// assistive technology whether it's on. It runs onClick when clicked.
func (s *shell) tagChip(key, label, dot string, on, toggle bool, glyph string, onClick func()) {
	k := &s.lk
	b := s.buttonBase().Key(key).Style(style.Height(32), style.Padding(0, 14, 0, 14), style.Gap(8), style.Radius(k.round(32)), style.Cursor(style.CursorPointer), style.Align(style.Center),
		s.pressLook(0.95, 0)).Label(label)
	if toggle {
		b.Role(ui.RoleToggleButton).Checked(on)
	}
	ink := k.text
	if on {
		ink = k.selectedText
		b.Style(style.Background(k.selected))
	} else {
		b.Style(style.Background(k.surface2), s.hover(style.Background(k.surface2.Mix(k.text, 0.08))), style.Pressed(style.Background(k.surface3)))
	}
	b.Style(style.TextColor(ink))
	k.outlined(b)
	b.OnClick(onClick)
	b.Children(func() {
		switch {
		case dot != "" && on:
			// The chosen chip's fill takes the accent, which the dot's
			// colour may not stand out from: its ring does.
			s.tagDot(dot, s.chipGround(), 12, k.selectedText)
		case dot != "":
			s.tagDot(dot, s.chipGround(), 12, style.Transparent)
		case glyph != "":
			ui.Icon(icon(glyph)).Style(style.FontSize(16))
		}
		t := ui.Text(label).Style(style.FontSize(k.smallSize()), style.SingleLine(true))
		k.labelWeight(t)
	})
}

// tagChips are the row of the tags, once there are some, under key: All,
// which chooses none, the tags in the user's order, which each turn on
// and off, and Manage tags, then Match any and Match all.
func (s *shell) tagChips(key string) {
	tags := s.svc.Collection.Tags()
	if len(tags) == 0 {
		return
	}
	k := &s.lk
	chosen := s.chosenTags(tags)
	ui.Row().Key(key+"-tags").Style(style.Gap(16), style.Wrap(true), style.Align(style.Center)).Style(style.Margin(0, 0, 24)).Children(func() {
		chips := ui.Row().Key(key + "-tag-chips").Role(ui.RoleGroup).Label(locales.LibraryTagsFilter())
		chips.Style(style.Gap(8), style.Wrap(true), style.Align(style.Center), style.Shrink(1), style.MinWidth(0)).Children(func() {
			s.tagChip(key+"-tag-all", k.sentence(locales.LibraryTagsAll()), "", len(chosen) == 0, true, "", func() {
				s.setTagFilter(nil)
				s.touch()
			})
			for _, t := range tags {
				on := slices.Contains(chosen, t.ID)
				s.tagChip(key+"-tag-"+t.ID, t.Name, t.Color, on, true, "", func() {
					if on {
						s.setTagFilter(slices.DeleteFunc(slices.Clone(chosen), func(id string) bool { return id == t.ID }))
					} else {
						s.setTagFilter(append(slices.Clone(chosen), t.ID))
					}
					s.touch()
				})
			}
			s.tagChip(key+"-tag-manage", k.sentence(locales.LibraryTagsManage()), "", false, false, "tag", s.openManageTags)
		})
		way := ui.NewSignal(b2i(s.set.TagsMatchAll))
		s.segmented(key+"-tag-match", locales.LibraryTagsMatchLabel(), way, func() {
			s.set.TagsMatchAll = way.Peek() == 1
			s.save()
			s.touch()
		}, locales.LibraryTagsMatchAny(), locales.LibraryTagsMatchAll())
	})
}

// taggedItem is an item of the library that takes tags: a mix, a
// playlist or an album, by where it comes from, "mix", "spotify",
// "youtube" or "computer", and the IDs it goes by, its own first.
type taggedItem struct {
	from     string
	playlist *media.Playlist
	album    *media.Album
	ids      []string
}

func (it taggedItem) id() string { return it.ids[0] }

func (it taggedItem) title() string {
	if it.album != nil {
		return it.album.Title
	}
	return it.playlist.Title
}

func (it taggedItem) mark() library.Mark {
	if it.album != nil {
		return albumMark(*it.album)
	}
	return playlistMark(*it.playlist)
}

// kindOf tells what it is and where, under its name in Choose items.
func (it taggedItem) kindOf() string {
	service := onThisDevice()
	switch it.from {
	case "mix":
		return locales.LibraryTagsKindOf("mix", "")
	case "spotify", "youtube":
		service = sourceName(media.Source(it.from))
	}
	kind := "playlist"
	if it.album != nil {
		kind = "album"
	}
	return locales.LibraryTagsKindOf(kind, service)
}

// taggables returns what of the library takes tags: the mixes, as the
// user sorted them, the playlists of the services the user signed in
// to, as they sorted those, their saved albums, one for the versions of
// each, and the albums on this computer, without what the user hid.
// loading is set while a list of a service still comes.
func (s *shell) taggables() (items []taggedItem, loading bool) {
	col := s.svc.Collection
	for _, p := range col.Playlists() {
		items = append(items, taggedItem{from: "mix", playlist: &p, ids: []string{p.ID}})
	}
	accounts := s.accounts()
	type lists struct {
		key       string
		playlists *loaded[[]media.Playlist]
		albums    *loaded[[]media.Album]
	}
	var services []lists
	if accounts.Spotify.SignedIn {
		services = append(services, lists{"spotify", fetch(s, "spotify:playlists", col.SpotifyPlaylists), fetch(s, "spotify:albums", col.SpotifyAlbums)})
	}
	if accounts.YouTube.SignedIn {
		services = append(services, lists{"youtube", s.youtubePlaylists(), s.youtubeAlbums()})
	}
	for _, l := range services {
		loading = loading || !l.playlists.done || !l.albums.done
		for _, p := range s.playlistsView("tags-"+l.key, l.playlists.shown(), "") {
			items = append(items, taggedItem{from: l.key, playlist: &p, ids: []string{p.ID}})
		}
	}
	for _, l := range services {
		albums := pinnedFirst(s, l.albums.shown(), func(a media.Album) string { return a.ID }, true)
		for _, g := range s.albumGroups("tags-"+l.key+"-album", albums) {
			a := s.preferredVersion(g)
			ids := []string{a.ID}
			for _, v := range g {
				if v.ID != a.ID {
					ids = append(ids, v.ID)
				}
			}
			items = append(items, taggedItem{from: l.key, album: &a, ids: ids})
		}
	}
	for _, a := range s.svc.LocalFiles.Albums() {
		items = append(items, taggedItem{from: "computer", album: &a, ids: []string{a.ID}})
	}
	return items, loading
}

// tagsLibrary is Library › Tags: the row of tags, then all that has the
// tags chosen, or, with none chosen, all that has a tag, together in one
// grid, the pinned first.
func (s *shell) tagsLibrary() {
	col := s.svc.Collection
	s.tagChips("tags")
	chosen := s.chosenTags(col.Tags())
	items, loading := s.taggables()
	var shown []taggedItem
	for _, it := range items {
		if on := s.tagsOn(it.ids); len(on) > 0 && tagsMatch(on, chosen, s.set.TagsMatchAll) {
			shown = append(shown, it)
		}
	}
	slices.SortStableFunc(shown, func(a, b taggedItem) int { return comparePins(col.PinAt(a.id()), col.PinAt(b.id())) })
	if len(shown) > 0 {
		s.tileWrap(func() {
			for _, it := range shown {
				s.taggedTile(it)
			}
		})
	}
	switch {
	case loading:
		s.moreComing("tags")
	case len(shown) == 0 && len(chosen) == 0:
		s.emptyLine(locales.LibraryTagsNothingTagged())
	case len(shown) == 0:
		s.emptyLine(locales.LibraryTagsNoItemMatch())
	}
}

// taggedTile is the tile of it in Library › Tags, whose menu is the one
// of its own list's.
func (s *shell) taggedTile(it taggedItem) {
	key := "tagged-" + it.id()
	switch {
	case it.from == "mix":
		s.playlistTileOf(key, *it.playlist, nil, nil)
	case it.playlist != nil:
		s.playlistTileWith(key, *it.playlist, s.libraryItems(it.from))
	case it.from == "computer":
		s.albumTile(key, *it.album)
	default:
		s.albumTileWith(key, *it.album, s.albumLibraryItems(*it.album))
	}
}

// libraryTagDialogs are the dialogs of the tags: Tags… and Manage tags.
func (s *shell) libraryTagDialogs() {
	s.itemTagsDialog()
	s.manageTagsDialog()
}

// tagCheck is the check box of the tag t, under key, on when on: its
// colour's dot as it reads on the dialog, and its name. changed runs with
// whether the user turned it on or off.
func (s *shell) tagCheck(key string, t library.Tag, on bool, changed func(on bool)) {
	s.checkRow(key, t.Name, "", on, func() { s.tagDot(t.Color, s.dialogGround(), 12, style.Transparent) }, changed)
}

// checkRow is a row of a dialog that checks what it names, title, with
// sub under it unless it's "", and what lead shows before the title: on
// when on. changed runs with whether the user turned it on or off.
func (s *shell) checkRow(key, title, sub string, on bool, lead func(), changed func(on bool)) {
	k := &s.lk
	checked := ui.NewSignal(on)
	box := checkboxBase(checked).Key(key).Label(title).Style(style.Direction(style.Horizontal), style.Gap(12), style.Align(style.Center), style.Padding(6, 8, 6, 8), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer),
		s.hover(style.Background(k.hover)))
	box.OnChange(func() { changed(checked.Peek()) })
	box.Children(func() {
		face := ui.Box().Style(style.Width(18), style.Height(18), style.Radius(4), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
			style.When(checked.Get, style.Background(k.accent)), style.When(func() bool { return !checked.Get() }, style.BorderWidth(2), style.BorderColor(k.outline)))
		face.Children(func() {
			ui.Show(checked.Get, func() {
				ui.Icon(icon("check")).Style(style.FontSize(14), style.TextColor(k.accentText))
			})
		})
		if lead != nil {
			lead()
		}
		ui.Column().Style(style.Gap(2), style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Text(title).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
			if sub != "" {
				ui.Text(sub).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
			}
		})
	})
}

// newTagField is the field that names a new tag, under key, with Add tag
// beside it, among tags: a tag made, or the tag of the name already,
// goes to made. At the most tags, it says so instead.
func (s *shell) newTagField(key string, name *ui.Signal[string], tags []library.Tag, made func(t library.Tag)) {
	k := &s.lk
	if len(tags) >= library.MaxTags {
		ui.Text(locales.LibraryTagsFull(library.MaxTags)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		return
	}
	ui.Row().Key(key).Style(style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
		label := locales.LibraryTagsNewLabel()
		add := func() {
			clean := library.TagName(name.Peek())
			if clean == "" {
				return
			}
			t, err := s.svc.Collection.NewTag(clean, nextTagColor(tags))
			if err != nil {
				s.tell(noticeOf(err))
				return
			}
			name.Set("")
			made(t)
			s.touch()
		}
		s.keyboard(ui.TextInput(name).Placeholder(k.sentence(label)).MaxLength(library.MaxTagName).OnSubmit(add), fieldName).
			Key(key+"-name").Label(label).Style(style.Width(260), style.Shrink(1), style.MinWidth(160))
		s.dialogButton(key+"-add", locales.LibraryTagsAdd(), false).Disabled(func() bool { return library.TagName(name.Get()) == "" }).OnClick(add)
	})
}

// itemTagsDialog is the dialog Tags… opens: the tags as check boxes,
// which put each on the item or take it off at once, and the field that
// makes a new one, on it.
func (s *shell) itemTagsDialog() {
	dialogOf(s.order.tags.item(), func(it *tagTarget, open *ui.Signal[bool]) {
		k := &s.lk
		name := ui.NewSignal("")
		s.dialog(open, dialogOptions{key: "item-tags", title: locales.LibraryTagsItemTitle(it.mark.Title), width: 480}, func() {
			// The tags it lists are made again as one is put on or taken off,
			// or made.
			s.island(func() {
				tags := s.svc.Collection.Tags()
				on := s.tagsOn(it.ids)
				if len(tags) == 0 {
					ui.Text(locales.LibraryTagsNone()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
				} else {
					ui.Column().Key("item-tags-list").Style(style.Gap(2)).Children(func() {
						for _, t := range tags {
							s.tagCheck("item-tag-"+t.ID, t, slices.Contains(on, t.ID), func(now bool) {
								s.setTagged(t.ID, it, now)
								s.touch()
							})
						}
					})
				}
				s.newTagField("item-tags-new", name, tags, func(t library.Tag) { s.setTagged(t.ID, it, true) })
			})
		}, func() {
			s.dialogButton("item-tags-manage", locales.LibraryTagsManageItem(), false).OnClick(func() {
				s.closeDialog(open)
				s.openManageTags()
			})
			s.dialogButton("item-tags-done", locales.LibraryTagsDone(), true).OnClick(func() {
				s.closeDialog(open)
			})
		})
	})
}

// setTagged puts the tag of id on it, or takes it off it, with all the
// IDs it goes by.
func (s *shell) setTagged(id string, it *tagTarget, on bool) {
	var err error
	if on {
		err = s.svc.Collection.ChangeTagged(id, []library.Mark{it.mark}, nil)
	} else {
		err = s.svc.Collection.ChangeTagged(id, nil, it.ids)
	}
	if err != nil {
		s.tell(noticeOf(err))
	}
}

// openManageTags opens Manage tags, on the list of the tags.
func (s *shell) openManageTags() {
	v := &s.order.tags
	v.edit, v.choosing, v.deleting = "", "", ""
	v.name().Set("")
	v.query().Set("")
	v.managing().Set(true)
	s.touch()
}

// manageTagsDialog is Manage tags, while it shows: the list of the
// tags, a tag, its Choose items… or the question before it's deleted.
// Escape goes back a step. The dialog is made again as the step changes,
// which handlers tell with touch.
func (s *shell) manageTagsDialog() {
	v := &s.order.tags
	managing := v.managing()
	s.island(func() {
		if !managing.Get() {
			return
		}
		tags := s.svc.Collection.Tags()
		i := tagAt(tags, v.edit)
		if v.edit != "" && i < 0 {
			// The tag went meanwhile: the list shows again.
			v.edit, v.choosing, v.deleting = "", "", ""
		}
		open := ui.NewSignal(true)
		ui.Watch(open.Get, func(on, was bool) {
			if !on && was {
				s.manageBack(tags)
			}
		})
		switch {
		case i >= 0 && v.deleting == v.edit:
			s.deleteTagView(open, tags[i])
		case i >= 0 && v.choosing == v.edit:
			s.chooseItemsView(open, tags[i])
		case i >= 0:
			s.editTagView(open, tags[i])
		default:
			s.tagListView(open, tags)
		}
	})
}

// manageBack goes a step back in Manage tags, of the tags of tags: from
// a question or Choose items to its tag, from a tag, named as typed, to
// the list, and from the list out.
func (s *shell) manageBack(tags []library.Tag) {
	v := &s.order.tags
	switch {
	case v.deleting != "":
		v.deleting = ""
	case v.choosing != "":
		v.choosing = ""
		v.query().Set("")
	case v.edit != "":
		if i := tagAt(tags, v.edit); i >= 0 {
			s.renameTag(tags[i])
		}
		v.edit = ""
	default:
		v.managing().Set(false)
	}
	s.touch()
}

// manageDone closes Manage tags, the tag shown named as typed.
func (s *shell) manageDone(tags []library.Tag) {
	v := &s.order.tags
	if i := tagAt(tags, v.edit); i >= 0 && v.deleting == "" {
		s.renameTag(tags[i])
	}
	v.edit, v.choosing, v.deleting = "", "", ""
	v.managing().Set(false)
	s.touch()
}

// tagListView is the list of Manage tags: a row of each tag, which opens
// it and moves among the others, by drag or with Alt and the arrows, and
// the field of a new tag.
func (s *shell) tagListView(open *ui.Signal[bool], tags []library.Tag) {
	k := &s.lk
	v := &s.order.tags
	keys := make([]string, len(tags))
	for i, t := range tags {
		keys[i] = t.ID
	}
	s.dialog(open, dialogOptions{key: "manage-tags", title: locales.LibraryTagsManage(), width: 520}, func() {
		if len(tags) == 0 {
			ui.Text(locales.LibraryTagsNone()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
		} else {
			ui.Text(s.hintFor(locales.LibraryTagsManageHint, locales.LibraryTagsManageHintTouch, locales.LibraryTagsManageHintRemote)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			ui.Column().Key("manage-tags-list").Style(style.Gap(2)).Children(func() {
				for _, t := range tags {
					s.tagRow(t, keys)
				}
			})
		}
		s.newTagField("manage-tags-new", v.name(), tags, func(library.Tag) {})
	}, func() {
		s.dialogButton("manage-tags-done", locales.LibraryTagsDone(), true).OnClick(func() {
			s.manageDone(tags)
		})
	})
}

// tagRow is the row of the tag t in Manage tags, among the tags of keys:
// its colour, its name and how many items it's on. A click, or Enter,
// opens it.
func (s *shell) tagRow(t library.Tag, keys []string) {
	if !television() {
		s.tagRowButton(t, keys, false)
		return
	}
	// A Move up and a Move down button follow the row.
	i := slices.Index(keys, t.ID)
	ui.Row().Key("tag-line-"+t.ID).Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		s.tagRowButton(t, keys, true)
		s.moveButtons("tag-"+t.ID, i, len(keys), func(by int) {
			if err := s.svc.Collection.MoveTag(t.ID, keys[i+by], nil); err != nil {
				s.tell(noticeOf(err))
			}
			s.touch()
		})
	})
}

// openTag opens the tag t in Manage tags, its name as it is.
func (s *shell) openTag(t library.Tag) {
	v := &s.order.tags
	v.edit = t.ID
	v.rename().Set(t.Name)
	s.touch()
}

// tagRowButton is the button of the row of the tag t, which opens the tag,
// and grows to its line if grow.
func (s *shell) tagRowButton(t library.Tag, keys []string, grow bool) {
	k := &s.lk
	row := s.buttonBase().Key("tag-row-"+t.ID).Style(style.Direction(style.Horizontal), style.Gap(12), style.Align(style.Center), style.Padding(10, 12, 10, 12), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer),
		s.hover(style.Background(k.hover))).Label(locales.LibraryTagsRow(t.Name, len(t.Items)))
	if grow {
		row.Style(style.Grow(1))
	}
	row.OnClick(func() { s.openTag(t) })
	s.orderable(row, row, "tags", t.ID, keys, false, func(string, string) bool { return true }, func(from, onto string) {
		if err := s.svc.Collection.MoveTag(from, onto, nil); err != nil {
			s.tell(noticeOf(err))
		}
		s.touch()
	})
	// The row drags: on a phone its words take the tap, so that a swipe
	// from them scrolls (#1257).
	row.Children(func() {
		s.dragFace("tag-face-"+t.ID, t.Name, func(face ui.Element) {
			face.Style(style.Gap(12), style.Align(style.Center))
		}, func() { s.openTag(t) }, func() {
			s.tagDot(t.Color, s.dialogGround(), 14, style.Transparent)
			ui.Text(t.Name).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			ui.Text(count(len(t.Items))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
			ui.Icon(lineIcon("chevronRight")).Style(style.FontSize(14), style.TextColor(k.muted), style.NoShrink(true))
		})
	})
}

// renameTag names the tag t as typed, if that changed it. Named as
// another, it becomes one with it, which the choice of the chips and
// Manage tags follow.
func (s *shell) renameTag(t library.Tag) {
	v := &s.order.tags
	name := library.TagName(v.rename().Peek())
	if name == "" || name == t.Name {
		v.rename().Set(t.Name)
		return
	}
	into, err := s.svc.Collection.RenameTag(t.ID, name)
	if err != nil {
		s.tell(noticeOf(err))
		return
	}
	if into != t.ID {
		s.swapTagFilter(t.ID, into)
		for _, id := range []*string{&v.edit, &v.choosing, &v.deleting} {
			if *id == t.ID {
				*id = into
			}
		}
	}
	v.rename().Set(name)
	s.touch()
}

// editTagView is a tag of Manage tags: its name, which takes what is
// typed on Enter, Back or Done; its colour, of the palette; Choose
// items…, and Delete tag.
func (s *shell) editTagView(open *ui.Signal[bool], t library.Tag) {
	k := &s.lk
	v := &s.order.tags
	tags := s.svc.Collection.Tags()
	s.dialog(open, dialogOptions{key: "manage-tags-edit", title: locales.LibraryTagsEditTitle(), width: 520}, func() {
		ui.Column().Style(style.Gap(6)).Children(func() {
			ui.Text(locales.LibraryTagsName()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			s.keyboard(ui.TextInput(v.rename()).MaxLength(library.MaxTagName).OnSubmit(func() { s.renameTag(t) }), fieldName).
				Key("tag-name").Label(locales.LibraryTagsName()).Style(style.Width(320), style.Shrink(1), style.MinWidth(160))
			ui.Text(locales.LibraryTagsOnCount(len(t.Items))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		})
		ui.Column().Style(style.Gap(8)).Children(func() {
			ui.Text(locales.LibraryTagsColour()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			s.tagSwatches(t)
		})
		ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
			s.dialogButton("tag-choose", locales.LibraryTagsChooseItems(), false).OnClick(func() {
				s.renameTag(t)
				v.choosing = v.edit
				v.query().Set("")
				s.touch()
			})
			s.dialogButton("tag-delete", locales.LibraryTagsDelete(), false).OnClick(func() {
				v.deleting = t.ID
				s.touch()
			})
		})
	}, func() {
		s.dialogButton("tag-back", locales.LibraryTagsBack(), false).OnClick(func() {
			s.manageBack(tags)
		})
		s.dialogButton("tag-done", locales.LibraryTagsDone(), true).OnClick(func() {
			s.manageDone(tags)
		})
	})
}

// tagSwatches are the colours of the palette, as radio buttons, the one
// of the tag t chosen: a ring around it, and a check on it.
func (s *shell) tagSwatches(t library.Tag) {
	k := &s.lk
	ground := s.dialogGround()
	chosen := tagHueOf(t.Color).name
	withRole(ui.Row().Key("tag-colours"), ui.RoleRadioGroup).Label(locales.LibraryTagsColour()).Style(style.Wrap(true), style.Gap(6)).Children(func() {
		for _, h := range tagPalette {
			on := h.name == chosen
			name := locales.LibraryTagsColourName(h.name)
			b := s.buttonBase().Key("tag-colour-"+h.name).Style(style.Width(34), style.Height(34), style.Radius(17), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Role(ui.RoleRadio).Checked(on).
				Label(name).Tooltip(name)
			if on {
				b.Style(style.BorderWidth(2), style.BorderColor(k.text))
			} else {
				b.Style(s.hover(style.BorderWidth(2), style.BorderColor(k.muted)))
			}
			b.OnClick(func() {
				if on {
					return
				}
				if err := s.svc.Collection.RecolorTag(t.ID, h.name); err != nil {
					s.tell(noticeOf(err))
				}
				s.touch()
			})
			ink := s.tagInk(h.name, ground)
			b.Children(func() {
				ui.Box().Style(style.Width(24), style.Height(24), style.Radius(12), style.Align(style.Center), style.Justify(style.Center), style.Background(ink)).Children(func() {
					if on {
						ui.Icon(icon("check")).Style(style.FontSize(16), style.TextColor(col(inkOn(nrgba(ink)))))
					}
				})
			})
		}
	})
}

// chooseShown is how many items Choose items lists at once: a search
// finds the others.
const chooseShown = 300

// chooseItemsView is Choose items… of the tag t: every playlist and album
// of the library with a check box, which puts the tag on it or takes it
// off at once, and a search.
func (s *shell) chooseItemsView(open *ui.Signal[bool], t library.Tag) {
	k := &s.lk
	v := &s.order.tags
	tags := s.svc.Collection.Tags()
	query := v.query()
	s.dialog(open, dialogOptions{key: "manage-tags-choose", title: locales.LibraryTagsChooseTitle(t.Name), width: 600}, func() {
		ui.Text(locales.LibraryTagsChooseHint(t.Name)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		s.filterBox("tag-items-search", locales.LibraryTagsSearchPlaceholder(), locales.LibraryTagsSearchLabel(), query, false,
			func() { query.Set("") })
		// The search leaves its box as it is: only the items follow it.
		s.island(func() {
			q := strings.TrimSpace(query.Get())
			items, loading := s.taggables()
			var shown []taggedItem
			for _, it := range items {
				if library.Matches(it.title(), q) {
					shown = append(shown, it)
				}
			}
			ui.Column().Key("tag-items").Style(style.Gap(2)).Children(func() {
				for _, it := range shown[:min(len(shown), chooseShown)] {
					had := slices.Contains(s.tagsOn(it.ids), t.ID)
					s.checkRow("tag-item-"+it.id(), it.title(), it.kindOf(), had, nil, func(now bool) {
						var err error
						if !now {
							err = s.svc.Collection.ChangeTagged(t.ID, nil, it.ids)
						} else {
							err = s.svc.Collection.ChangeTagged(t.ID, []library.Mark{it.mark()}, nil)
						}
						if err != nil {
							s.tell(noticeOf(err))
						}
					})
				}
			})
			switch {
			case len(shown) > chooseShown:
				ui.Text(locales.LibraryTagsSomeShown(chooseShown, len(shown))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			case q != "" && len(shown) == 0:
				s.emptyLine(locales.LibraryTagsNoMatch(q))
			}
			if loading {
				ui.Spinner().Key("tag-items-coming").Label(locales.LibraryLoadingMore())
			}
		})
	}, func() {
		s.dialogButton("tag-items-back", locales.LibraryTagsBack(), false).OnClick(func() {
			s.manageBack(tags)
		})
		s.dialogButton("tag-items-done", locales.LibraryTagsDone(), true).OnClick(func() {
			s.manageDone(tags)
		})
	})
}

// deleteTagView asks before the tag t is deleted, which takes it off all
// it's on, and out of the chips' choice.
func (s *shell) deleteTagView(open *ui.Signal[bool], t library.Tag) {
	v := &s.order.tags
	body := locales.LibraryTagsDeleteBody(len(t.Items))
	s.dialog(open, dialogOptions{key: "manage-tags-delete", title: locales.LibraryTagsDeleteTitle(t.Name), width: 480, alert: true, message: body}, func() {
		ui.Text(body).Style(style.FontSize(s.lk.bodySize()))
	}, func() {
		s.dialogButton("tag-delete-cancel", locales.ShortcutsCancel(), false).OnClick(func() {
			v.deleting = ""
			s.touch()
		})
		s.dialogButton("tag-delete-ok", locales.LibraryTagsDeleteButton(), true).AutoFocus().OnClick(func() {
			if err := s.svc.Collection.DeleteTag(t.ID); err != nil {
				s.tell(noticeOf(err))
			}
			s.swapTagFilter(t.ID, "")
			v.edit, v.deleting, v.choosing = "", "", ""
			s.touch()
		})
	})
}

// The icon of Manage tags: a tag, with its hole.
func init() {
	icons["tag"] = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="square" stroke-linejoin="miter"><path d="M3.5 3.5h8.5l8.5 8.5-8.5 8.5-8.5-8.5zM8 8h.01"/></svg>`))
}

func init() { addSettings(colorTypeRows, 65, (*shell).tagFiltersRow) }

// tagFiltersRow shows the row of the tags' chips above Library › Mixes,
// in Settings › Appearance › Colour and type.
func (s *shell) tagFiltersRow() {
	s.row(locales.LibraryTagsShowFilters(), locales.LibraryTagsShowFiltersDescription(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.TagFilters }, locales.LibraryTagsShowFilters()).Key("tag-filters")
	}, "tags", "chips", "labels")
}
