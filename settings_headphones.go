package main

import (
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/autoeq"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The correction of headphones (#616), in Settings › Playback › Equalizer:
// the Headphones row, the dialog of AutoEq's profiles it opens, and Import
// file…, which reads a ParametricEQ.txt.

// autoEqPage is AutoEq's page on GitHub, which the dialog credits.
const autoEqPage = "https://github.com/jaakkopasanen/AutoEq"

// headphonesRowHeight is the height of a row of the dialog's list, at the
// usual size of the text, and headphonesRowTall at the user's.
const headphonesRowHeight = 40

func (s *shell) headphonesRowTall() float32 { return s.lk.tall(headphonesRowHeight, s.lk.bodySize()) }

// headphonesPicker is the dialog of AutoEq's profiles.
type headphonesPicker struct {
	// open and query are signals, made as the dialog is (hpState); ver counts
	// what changed of the rest, which the dialog follows.
	open  *ui.Signal[bool]
	query *ui.Signal[string]
	ver   *ui.Signal[int]
	// loading is set while the list loads. list is it, once it did, with
	// hay, the words each of its profiles is found by; offline is why it
	// couldn't be checked again, and failed why it didn't load at all.
	loading         bool
	list            []autoeq.Entry
	hay             []string
	offline, failed error
	// getting is the folder of the profile that downloads, if any.
	getting string
	// rows are the rows of the list that the query found, which was
	// foundFor of the list as it was.
	rows     []headphonesItem
	foundFor string
	built    bool
	count    int
}

// hpState is the dialog's state, its signals made the first time.
func (s *shell) hpState() *headphonesPicker {
	hp := &s.headphones
	if hp.open == nil {
		hp.open, hp.query, hp.ver = ui.NewSignal(false), ui.NewSignal(""), ui.NewSignal(0)
	}
	return hp
}

// changed tells the dialog that what it shows of the picker changed.
func (hp *headphonesPicker) changed() { hp.ver.Set(hp.ver.Peek() + 1) }

// headphonesItem is a row of the dialog's list: None, a model whose
// profiles follow it, or a profile, which names its model when it is its
// only one.
type headphonesItem struct {
	none   bool
	model  string
	entry  *autoeq.Entry
	single bool
}

// headphonesDesc is what the row of Headphones says of h.
func headphonesDesc(h settings.Headphones) string {
	switch {
	case !h.On():
		return locales.EqualizerHeadphonesDesc()
	case h.ID == settings.HeadphonesFile:
		return locales.EqualizerHeadphonesFile(h.Name)
	case h.Rig != "":
		return locales.EqualizerHeadphonesProfileRig(h.Name, h.Source, h.Rig)
	}
	return locales.EqualizerHeadphonesProfile(h.Name, h.Source)
}

// headphonesRow tells what corrects the sound of the user's headphones,
// with Choose…, which opens AutoEq's list, and Import file….
func (s *shell) headphonesRow() {
	k := &s.lk
	h := s.set.Equalizer.Headphones
	desc := headphonesDesc(h)
	if !s.findable(locales.EqualizerHeadphones(), desc, locales.EqualizerHeadphonesImport(), "AutoEq ParametricEQ.txt") {
		return
	}
	s.show(func() {
		s.settingRow(func(text ui.Element) {
			text.Children(func() {
				ui.Text(locales.EqualizerHeadphones()).Style(style.FontSize(k.bodySize()))
				ui.Text(desc).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				ui.Row().Style(style.Gap(16), style.Wrap(true), style.Padding(4, 0, 0)).Children(func() {
					s.link("eq-headphones-import", locales.EqualizerHeadphonesImport(), func() { s.importHeadphones() })
				})
			})
		}, func() {
			s.button("eq-headphones", locales.EqualizerHeadphonesChoose(), false).OnClick(func() {
				s.openHeadphones()
			})
		})
	})
}

// openHeadphones opens the dialog of AutoEq's profiles, and loads their
// list: the one kept, which is checked again once a week, or GitHub's.
func (s *shell) openHeadphones() {
	hp := s.hpState()
	hp.query.Set("")
	hp.open.Set(true)
	if !hp.loading {
		s.loadHeadphones()
	}
}

// loadHeadphones loads AutoEq's list, beside the main thread.
func (s *shell) loadHeadphones() {
	hp := s.hpState()
	hp.loading, hp.failed = true, nil
	hp.changed()
	go func() {
		list, err := s.svc.Preferences.HeadphonesIndex(context.Background())
		s.update(func() {
			defer hp.changed()
			hp.loading = false
			if err != nil {
				hp.failed = err
				return
			}
			hp.offline = list.Offline
			if len(list.Entries) != len(hp.list) || len(hp.list) > 0 && &list.Entries[0] != &hp.list[0] {
				hp.list, hp.built = list.Entries, false
				hp.hay = make([]string, len(hp.list))
				for i, e := range hp.list {
					hp.hay[i] = strings.ToLower(e.Name + " " + e.Source + " " + e.Rig + " " + e.Form)
				}
			}
		})
	}()
}

// headphonesFound makes the rows of the list the query finds: None, then
// each model with a profile that holds every word typed, by its name,
// its source, its rig or its form, and those profiles.
func (hp *headphonesPicker) headphonesFound() {
	query := hp.query.Peek()
	if hp.built && hp.foundFor == query {
		return
	}
	hp.built, hp.foundFor = true, query
	words := strings.Fields(strings.ToLower(query))
	hp.rows = append(hp.rows[:0], headphonesItem{none: true})
	hp.count = 0
	for i := 0; i < len(hp.list); {
		j := i
		for j < len(hp.list) && hp.list[j].Name == hp.list[i].Name {
			j++
		}
		var found []int
		for n := i; n < j; n++ {
			all := true
			for _, w := range words {
				all = all && strings.Contains(hp.hay[n], w)
			}
			if all {
				found = append(found, n)
			}
		}
		switch {
		case len(found) == 1:
			hp.rows = append(hp.rows, headphonesItem{entry: &hp.list[found[0]], single: true})
		case len(found) > 1:
			hp.rows = append(hp.rows, headphonesItem{model: hp.list[i].Name})
			for _, n := range found {
				hp.rows = append(hp.rows, headphonesItem{entry: &hp.list[n]})
			}
		}
		hp.count += len(found)
		i = j
	}
}

// headphonesByOf tells who measured e, and on what rig.
func headphonesByOf(e autoeq.Entry) string {
	if e.Rig != "" {
		return locales.EqualizerHeadphonesByOn(e.Source, e.Rig)
	}
	return locales.EqualizerHeadphonesBy(e.Source)
}

// headphonesDialog shows AutoEq's profiles while it is open: a search, the
// list, None first, then each model and its profiles, by who measured
// them and on what rig, and AutoEq's credit. Picking a profile downloads
// it, once, and has it correct the sound; one that fails says why, and
// the correction stays as it was.
func (s *shell) headphonesDialog() {
	hp := s.hpState()
	k := &s.lk
	s.dialogFrame(hp.open, dialogOptions{key: "headphones", title: locales.EqualizerHeadphones(), width: 640}, func(panel ui.Element) {
		panel.Style(style.Padding(24), style.Gap(12))
		heading(ui.Text(locales.EqualizerHeadphones()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.NoShrink(true)), headTitle)
		s.keyboard(ui.TextInput(hp.query), fieldFind).Placeholder(k.sentence(locales.EqualizerHeadphonesSearch())).
			Key("headphones-search").AutoFocus().Label(locales.EqualizerHeadphonesSearch()).Style(style.NoShrink(true))
		status := func(text string) {
			ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.NoShrink(true))
		}
		ui.Dynamic(func() {
			hp.ver.Get()
			hp.query.Get()
			hp.headphonesFound()
			switch {
			case hp.loading && hp.list == nil:
				status(locales.EqualizerHeadphonesLoading())
			case hp.failed != nil && hp.list == nil:
				ui.Row().Style(style.Gap(12), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					s.alertText(locales.EqualizerHeadphonesListFailed(errorText(hp.failed))).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger), style.Grow(1), style.MinWidth(0))
					s.dialogButton("headphones-again", locales.EqualizerHeadphonesTryAgain(), false).OnClick(func() {
						s.loadHeadphones()
					})
				})
			default:
				if hp.offline != nil {
					status(locales.EqualizerHeadphonesOffline(errorText(hp.offline)))
				}
				switch {
				case hp.list == nil:
				case hp.count == 0:
					status(locales.EqualizerHeadphonesNoMatch())
				default:
					status(locales.EqualizerHeadphonesFound(hp.count))
				}
			}
		})
		// The list gives up room in a window too short for it, and
		// scrolls; it makes the rows in view alone.
		ui.Column().Key("headphones-scroll").Style(style.MaxHeight(420), style.MinHeight(0)).Children(func() {
			rows := func() []headphonesItem {
				hp.ver.Get()
				hp.query.Get()
				hp.headphonesFound()
				return slices.Clone(hp.rows)
			}
			list := ui.List(rows, func(it headphonesItem) string {
				switch {
				case it.none:
					return "none"
				case it.entry == nil:
					return "model " + it.model
				}
				return it.entry.Path
			}, func(it headphonesItem, _ ui.ListRow) {
				s.headphonesItemRow(it)
			}).RowHeight(s.headphonesRowTall()).Key("headphones-list").Label(locales.EqualizerHeadphones())
			s.readsOver(list)
		})
		s.linkedText(func() {
			inlineMessage(locales.EqualizerHeadphonesCredit(mark(0, locales.EqualizerHeadphonesAutoEq())), func(text string) {
				s.linkOf(text, autoEqPage)
			})
		}).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.NoShrink(true))
		ui.Row().Style(style.Justify(style.End), style.NoShrink(true)).Children(func() {
			s.dialogButton("headphones-close", locales.EqualizerHeadphonesClose(), false).OnClick(func() {
				hp.open.Set(false)
			})
		})
	})
}

// headphonesItemRow is a row of the dialog's list: a model's name, which
// heads its profiles, or a button that plays None or a profile, flooded
// while it plays. What it says of the profile downloading follows it; the
// rest is made as the dialog opens.
func (s *shell) headphonesItemRow(it headphonesItem) {
	k := &s.lk
	hp := s.hpState()
	h := s.set.Equalizer.Headphones
	if !it.none && it.entry == nil {
		ui.Row().Key("headphones-model-"+it.model).Style(style.Height(s.headphonesRowTall()), style.Padding(0, 12, 0, 12), style.Align(style.Center)).Children(func() {
			ui.Text(it.model).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight())), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
		})
		return
	}
	key, name, chosen := "headphones-none", locales.EqualizerHeadphonesNone(), !h.On()
	// by is who measured a profile that shows under its own name, as it
	// goes while it downloads.
	by := func() string { return "" }
	if e := it.entry; e != nil {
		key, name, chosen = "headphones-"+e.Path, e.Name, h.ID == e.Path
		if it.single {
			by = func() string {
				hp.ver.Get()
				if hp.getting == e.Path {
					return locales.EqualizerHeadphonesGetting()
				}
				return headphonesByOf(*e)
			}
		} else {
			// A profile under its model's name says who measured it.
			name = headphonesByOf(*e)
		}
	}
	row := s.buttonBase().Key(key).Style(style.Height(s.headphonesRowTall()), style.Padding(0, 12, 0, 12), style.Gap(12), style.Cursor(style.CursorPointer), style.Align(style.Center), style.Radius(k.radiusSm)).Label(name)
	hasBy := it.entry != nil && it.single
	if hasBy {
		row.Description(by)
	}
	ink, sub := k.text, k.muted
	if chosen {
		row.Style(style.Background(k.selected))
		ink, sub = k.selectedText, k.selectedSub
	} else {
		row.Style(s.hover(style.Background(k.hover)))
	}
	row.OnClick(func() {
		if it.entry == nil {
			s.set.Equalizer.Headphones = settings.Headphones{}
			s.save()
			hp.open.Set(false)
		} else {
			s.pickHeadphones(*it.entry)
		}
	})
	row.Children(func() {
		if !it.none && !it.single {
			ui.Box().Style(style.Width(16), style.NoShrink(true))
		}
		ui.Text(name).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		if hasBy {
			ui.Text(by).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		}
	})
}

// pickHeadphones downloads the profile e, beside the main thread, unless
// it is kept, and has it correct the sound, closing the dialog; one that
// fails says why, and the correction stays as it was.
func (s *shell) pickHeadphones(e autoeq.Entry) {
	hp := s.hpState()
	if hp.getting != "" {
		return
	}
	hp.getting = e.Path
	hp.changed()
	go func() {
		h, err := s.svc.Preferences.HeadphonesProfile(context.Background(), e)
		s.update(func() {
			hp.getting = ""
			hp.changed()
			if err != nil {
				s.tell(player.Notice{Message: locales.EqualizerHeadphonesPickFailed(e.Name, errorText(err)), Error: true})
				return
			}
			s.set.Equalizer.Headphones = h
			s.save()
			hp.open.Set(false)
		})
	}()
}

// importHeadphones asks for a ParametricEQ.txt, beside the main thread,
// and has it correct the sound; one that doesn't read says why, and the
// correction stays as it was.
func (s *shell) importHeadphones() {
	win := s.win
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{Parent: win, Title: locales.EqualizerHeadphonesImportTitle(),
			Filters: []mygo.FileFilter{{Name: locales.EqualizerHeadphonesFilter(), Extensions: []string{"txt"}}}})
		if err == nil && len(paths) == 0 {
			return
		}
		var h settings.Headphones
		if err == nil {
			h, err = s.svc.Preferences.ImportHeadphones(paths[0])
		}
		s.update(func() {
			if err != nil {
				s.tell(player.Notice{Message: locales.EqualizerHeadphonesImportFailed(errorText(err)), Error: true})
				return
			}
			s.set.Equalizer.Headphones = h
			s.save()
		})
	}()
}
