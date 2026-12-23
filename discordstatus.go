package main

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/discord"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// What the Discord status shows is chosen under Show what plays on Discord
// (#352, #682): a preview of the status as Discord's card has it, its
// activity, what comes after it, what the member list shows, its two lines,
// the large and the small picture with what each says as it is hovered, the
// time left, two buttons, and keeping it while paused.

func init() { addSettings(desktopRows, 5, (*shell).discordStatusRows) }

// The keys of the inputs of the status's texts, whose drafts the preview
// shows as they are typed.
const (
	discordNameKey       = "discord-name"
	discordFirstLineKey  = "discord-first-line"
	discordSecondLineKey = "discord-second-line"
	discordLargeTextKey  = "discord-large-text"
	discordSmallTextKey  = "discord-small-text"
	discordLargeURLKey   = "discord-large-url"
	discordSmallURLKey   = "discord-small-url"
)

// discordButtonKey is the key of a button's input of kind, "label" or
// "url", whose draft the preview shows as it is typed.
func discordButtonKey(i int, kind string) string { return "discord-button-" + count(i+1) + "-" + kind }

// discordTyped lists the inputs of the status whose drafts the preview
// shows as they are typed, with where each puts its text.
func discordTyped() []struct {
	key string
	put func(d *settings.Desktop, text string)
} {
	typed := []struct {
		key string
		put func(d *settings.Desktop, text string)
	}{
		{discordNameKey, func(d *settings.Desktop, t string) { d.DiscordName = t }},
		{discordFirstLineKey, func(d *settings.Desktop, t string) { d.DiscordFirstLine = t }},
		{discordSecondLineKey, func(d *settings.Desktop, t string) { d.DiscordSecondLine = t }},
		{discordLargeTextKey, func(d *settings.Desktop, t string) { d.DiscordLargeText = t }},
		{discordSmallTextKey, func(d *settings.Desktop, t string) { d.DiscordSmallText = t }},
		{discordLargeURLKey, func(d *settings.Desktop, t string) { d.DiscordLargeURL = t }},
		{discordSmallURLKey, func(d *settings.Desktop, t string) { d.DiscordSmallURL = t }},
	}
	for i := range 2 {
		typed = append(typed,
			struct {
				key string
				put func(d *settings.Desktop, text string)
			}{discordButtonKey(i, "label"), func(d *settings.Desktop, t string) { d.DiscordButtons[i].Label = t }},
			struct {
				key string
				put func(d *settings.Desktop, text string)
			}{discordButtonKey(i, "url"), func(d *settings.Desktop, t string) { d.DiscordButtons[i].URL = t }})
	}
	return typed
}

// discordAbout describes the Discord switch: in the Flatpak it adds that a
// Discord installed any other way is reached only if it ran before MixMusic
// started, as the sandbox binds its socket's file only while it exists.
func discordAbout(flatpak bool) string {
	if flatpak {
		return locales.DesktopSettingsDiscordAboutFlatpak()
	}
	return locales.DesktopSettingsDiscordAbout()
}

// discordStatusRows choose what the Discord status shows, while it shows.
func (s *shell) discordStatusRows() {
	c := ui.Current()
	if !s.set.DiscordPresence {
		return
	}
	shown := s.discordLook()
	s.found(locales.DiscordPreview(), discordPreviewWords, func() { s.discordPreview(shown) })
	d := &s.set.Desktop
	s.discordPick("discord-activity", locales.DiscordActivity(), locales.DiscordActivityDescription(), "discord status activity type listening playing watching competing",
		d.DiscordActivity, settings.DiscordActivities,
		[]string{locales.DiscordActivityListening(), locales.DiscordActivityPlaying(), locales.DiscordActivityWatching(), locales.DiscordActivityCompeting()},
		func(v string) { d.DiscordActivity = v })
	// A phone's status is always named, MixMusic unless the user names it,
	// whatever its application, where a computer's shows the application's
	// name (#1151).
	nameHint, nameAbout := locales.DiscordNamePlaceholder(), locales.DiscordNamePlaceholdersLabel
	memberAbout, memberName := locales.DiscordMemberLineDescription(), locales.DiscordMemberLineName()
	if onPhone {
		nameHint, nameAbout = app.PhoneStatusName, locales.DiscordNamePlaceholdersLabelDevice
		memberAbout, memberName = locales.DiscordMemberLineDescriptionDevice(), locales.DiscordMemberLineNameDevice()
	}
	s.discordTemplateRow(discordNameKey, discordNameTitle(d.DiscordActivity), &d.DiscordName, settings.DefaultDiscordName,
		nameHint, nameAbout, settings.DiscordLineMax, "listening to header name application")
	s.discordPick("discord-member", locales.DiscordMemberLine(), memberAbout, "discord status member list beside name",
		d.DiscordMemberLine, settings.DiscordMemberLines,
		[]string{memberName, locales.DiscordMemberLineFirst(), locales.DiscordMemberLineSecond()},
		func(v string) { d.DiscordMemberLine = v })
	s.discordLineRow(discordFirstLineKey, locales.DiscordFirstLine(), &d.DiscordFirstLine, settings.DefaultDiscordFirstLine)
	s.discordLineRow(discordSecondLineKey, locales.DiscordSecondLine(), &d.DiscordSecondLine, settings.DefaultDiscordSecondLine)
	images := []string{locales.DiscordImageCover(), locales.DiscordImageArtist(), locales.DiscordImageBadge(), locales.DiscordImageCustom(), locales.DiscordImageNone()}
	s.discordPick("discord-large-image", locales.DiscordLargeImage(), locales.DiscordLargeImageDescription(), "discord status picture cover artist badge image large",
		d.DiscordLarge(), settings.DiscordImages, images, func(v string) { d.DiscordLargeImage = v })
	if d.DiscordLarge() == settings.DiscordImageCustom {
		s.discordLinkRow(discordLargeURLKey, locales.DiscordLargeURLLabel(), &d.DiscordLargeURL, settings.DiscordImageURLMax, "https://", locales.DiscordImageURLNote())
	}
	s.discordTemplateRow(discordLargeTextKey, locales.DiscordLargeText(), &d.DiscordLargeText, settings.DefaultDiscordLargeText,
		locales.DiscordLinePlaceholder(), locales.DiscordHoverPlaceholdersLabel, settings.DiscordLineMax, "hover tooltip picture large")
	s.discordPick("discord-small-image", locales.DiscordSmallImage(), locales.DiscordSmallImageDescription(), "discord status picture cover artist badge image small",
		d.DiscordSmall(), settings.DiscordImages, images, func(v string) { d.DiscordSmallImage = v })
	if d.DiscordSmall() == settings.DiscordImageCustom {
		s.discordLinkRow(discordSmallURLKey, locales.DiscordSmallURLLabel(), &d.DiscordSmallURL, settings.DiscordImageURLMax, "https://", locales.DiscordImageURLNote())
	}
	s.discordTemplateRow(discordSmallTextKey, locales.DiscordSmallText(), &d.DiscordSmallText, settings.DefaultDiscordSmallText,
		locales.DiscordLinePlaceholder(), locales.DiscordHoverPlaceholdersLabel, settings.DiscordLineMax, "hover tooltip picture small")
	toggle := func(key, title, label, description string, v *bool) {
		s.row(title, description, func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(v).Label(label).Changed() {
				s.save()
			}
		}, "discord status rich presence")
	}
	toggle("discord-time", locales.DiscordTimeLeft(), locales.DiscordTimeLeftLabel(), locales.DiscordTimeLeftDescription(), &d.DiscordTimeLeft)
	s.discordButtonRows(0, &d.DiscordListenButton)
	s.discordButtonRows(1, &d.DiscordButton2)
	toggle("discord-paused", locales.DiscordKeepWhilePaused(), locales.DiscordKeepWhilePausedLabel(), locales.DiscordKeepWhilePausedDescription(), &d.DiscordKeepWhilePaused)
	// The preview came before the texts: what was typed since shows in
	// the next frame.
	if typed := s.discordLook(); !reflect.DeepEqual(typed, shown) {
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
}

// discordNameTitle is the title of the row of what Discord shows after the
// activity.
func discordNameTitle(activity string) string {
	switch activity {
	case settings.DiscordPlaying:
		return locales.DiscordNamePlaying()
	case settings.DiscordWatching:
		return locales.DiscordNameWatching()
	case settings.DiscordCompeting:
		return locales.DiscordNameCompeting()
	}
	return locales.DiscordName()
}

// discordHeader is the first line of Discord's card: what the user does,
// with the name of the application, or what they chose for it.
func discordHeader(activity, name string) string {
	switch activity {
	case settings.DiscordPlaying:
		return locales.DiscordPlayingHeader(name)
	case settings.DiscordWatching:
		return locales.DiscordWatchingHeader(name)
	case settings.DiscordCompeting:
		return locales.DiscordCompetingHeader(name)
	}
	return locales.DiscordListeningTo(name)
}

// discordPick is the row of a choice among values, which a select shows as
// labels: current is the one chosen, and save puts a new one in the
// settings, which are then saved.
func (s *shell) discordPick(key, title, description, words, current string, values, labels []string, save func(string)) {
	chosen := labels[max(slices.Index(values, current), 0)]
	s.row(title, description, func() {
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(240)).Label(title).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 {
				save(values[i])
				s.save()
			}
		}
	}, words)
}

// discordButtonRows are the rows of the status's button i: its switch,
// and, while it shows, its label, where it leads and, for a link of the
// user's, the link.
func (s *shell) discordButtonRows(i int, on *bool) {
	k := &s.lk
	n := i + 1
	b := &s.set.DiscordButtons[i]
	title := locales.DiscordButtonTitle(n)
	describe := func() {
		listed := make([]string, len(app.DiscordPlaceholders))
		for j, name := range app.DiscordPlaceholders {
			listed[j] = mark(0, "{"+name+"}")
		}
		inlineMessage(locales.DiscordButtonDescription(strings.Join(listed, ", ")), func(text string) {
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text).Style(style.TextColor(k.text))
		})
	}
	s.rowWith(title, describe, func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(on).Label(locales.DiscordButtonSwitchLabel(n)).Changed() {
			s.save()
		}
	}, "discord status rich presence button link label")
	if !*on {
		return
	}
	s.discordTemplateRow(discordButtonKey(i, "label"), locales.DiscordButtonLabelLabel(n), &b.Label, "",
		locales.DiscordButtonLabelPlaceholder(), func(string) string { return "" }, settings.DiscordLabelMax, "button label")
	links := []string{locales.DiscordButtonLinkTrack(), locales.DiscordButtonLinkArtist(), locales.DiscordButtonLinkAlbum(), locales.DiscordButtonLinkCustom()}
	s.discordPick("discord-button-"+count(n)+"-link", locales.DiscordButtonLinkLabel(n), "", "button link leads track artist album",
		b.Link, settings.DiscordLinks, links, func(v string) { b.Link = v })
	if b.Link == settings.DiscordLinkCustom {
		s.discordLinkRow(discordButtonKey(i, "url"), locales.DiscordButtonURLLabel(n), &b.URL, settings.DiscordLinkMax, "http:// or https://", locales.DiscordButtonURLNote())
	}
}

// discordLinkRow is the row of a link of the user's, of up to limit
// characters, which is one of the status's: with its address's start in
// the empty field, and note under it while what is typed is no link Discord
// takes. A button's may hold placeholders.
func (s *shell) discordLinkRow(key, title string, link *string, limit int, hint, note string) {
	k := &s.lk
	text := *link
	if dr := s.drafts[key]; dr != nil && dr.focused {
		text = dr.text
	}
	secure := strings.HasPrefix(hint, "https")
	valid := text == "" || (strings.HasPrefix(text, "https://") || (!secure && strings.HasPrefix(text, "http://"))) && utf8.RuneCountInString(text) <= limit
	describe := func() {
		if !valid {
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(note).Style(style.TextColor(k.danger))
		}
	}
	s.rowWith(title, describe, func() {
		in, _ := s.settingInput(key, *link, func(v string) {
			*link = v
			s.save()
		})
		in.Placeholder(hint).Width(260).MaxLength(limit).Label(title)
	}, "discord status link url "+lower(title))
}

// discordPreviewWords find the preview in the search of the settings.
const discordPreviewWords = "What your Discord profile shows of what plays, as you choose it below. discord status rich presence card"

// discordLook is the settings of the Discord status, with the texts as
// they are typed.
func (s *shell) discordLook() settings.Desktop {
	d := s.set.Desktop
	for _, t := range discordTyped() {
		if dr := s.drafts[t.key]; dr != nil && dr.focused {
			t.put(&d, dr.text)
		}
	}
	return d
}

// discordLineRow is the row of a line of the status: a template, which
// tells the placeholders, and those typed that aren't any.
func (s *shell) discordLineRow(key, title string, line *string, def string) {
	s.discordTemplateRow(key, title, line, def, locales.DiscordLinePlaceholder(), locales.DiscordPlaceholdersLabel, settings.DiscordLineMax, "")
}

// discordTemplateRow is a Discord status template row with its own
// empty-input placeholder and placeholder-list message, and up to limit
// characters.
func (s *shell) discordTemplateRow(key, title string, line *string, def, emptyPlaceholder string, placeholdersMsg func(string) string, limit int, extraWords string) {
	k := &s.lk
	text := *line
	if dr := s.drafts[key]; dr != nil && dr.focused {
		text = dr.text
	}
	describe := func() {
		// Each placeholder shows in the text's ink.
		listed := make([]string, len(app.DiscordPlaceholders))
		for i, name := range app.DiscordPlaceholders {
			listed[i] = mark(0, "{"+name+"}")
		}
		inlineMessage(placeholdersMsg(strings.Join(listed, ", ")), func(text string) {
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text).Style(style.TextColor(k.text))
		})
		if unknown := app.UnknownDiscordPlaceholders(text); len(unknown) > 0 {
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(" " + discordUnknownNote(unknown)).Style(style.TextColor(k.danger))
		}
	}
	words := "discord status rich presence template placeholders title artist album service speed quality"
	if extraWords != "" {
		words += " " + extraWords
	}
	s.rowWith(title, describe, func() {
		if *line != def && s.link(key+"-reset", locales.DiscordLineReset()) {
			*line = def
			delete(s.drafts, key)
			s.save()
		}
		in, _ := s.settingInput(key, *line, func(v string) {
			*line = v
			s.save()
		})
		in.Placeholder(emptyPlaceholder).Width(260).MaxLength(limit).Label(locales.DiscordLineLabel(title))
	}, words)
}

// discordUnknownNote tells that names in braces are no placeholders.
func discordUnknownNote(names []string) string {
	braced := make([]string, len(names))
	for i, n := range names {
		braced[i] = "{" + n + "}"
	}
	return locales.DiscordUnknownNote(len(names), strings.Join(braced, ", "))
}

// discordSample is the track the preview shows while nothing plays.
func discordSample() media.Track {
	return media.Track{ID: "yt:sample", Source: media.SourceYouTube, Title: locales.DiscordSampleTitle(),
		Artists: []media.Ref{{Name: locales.DiscordSampleArtist()}}, Album: &media.Ref{Name: locales.DiscordSampleAlbum()}, DurationMs: 214000}
}

// discordPreview shows what Discord shows of what plays, as d chooses, as
// a card of Discord's: what comes after "Listening to" (or the
// application's name), the cover with its badge, the two lines, the time,
// and the button. While nothing plays, it shows a song of the sample's;
// while a track is paused that the status doesn't keep, it shows it as it
// will once it plays again.
func (s *shell) discordPreview(d settings.Desktop) {
	k := &s.lk
	np, note := s.discordNowPlaying()
	now := time.Now()
	var x app.DiscordExtras
	if note == "" {
		x = s.discordExtras(d, np)
	}
	a := app.DiscordActivityWith(d, np, now, x)
	if a == nil {
		note = locales.DiscordPreviewPausedNote()
		np.Playing = true
		a = app.DiscordActivityWith(d, np, now, x)
	}
	if a == nil {
		return
	}
	header := a.Name
	// A phone's status is always named, whatever its application (#1151).
	if header == "" && onPhone {
		header = app.PhoneStatusName
	}
	if header == "" {
		header = "MixMusic"
		// The user's application: the one they pasted, or the one to
		// come in a copy built without MixMusic's own (#1151).
		if d.DiscordAppID != "" || settings.OwnDiscordApp() == "" {
			header = locales.DiscordYourApplication()
		}
	}
	ui.Column().Style(style.Gap(10), style.Padding(16, 0)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.DiscordPreview()).Style(style.FontSize(k.bodySize()))
		// As wide as Discord's card, or the row in a window as narrow as a
		// phone's, rather than past its end (#1117).
		// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(k.radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		card := ui.Column().Key("discord-preview").Style(style.Gap(12), style.Padding(16), style.Width(360), style.MaxWidth(style.Percent(100)), style.Shrink(1), style.Background(k.surface2), style.Radius(k.radius)).Label(locales.DiscordPreviewCardLabel())
		card.Children(func() {
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(discordHeader(d.DiscordActivity, header)).Style(style.FontSize(k.captionSize()), style.FontWeight(600), style.TextColor(k.muted), style.SingleLine(true))
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				if a.LargeImage != "" {
					s.discordPicture(a)
				}
				ui.Column().Style(style.Gap(3), style.Grow(1), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.Details != "" {
						// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(a.Details).Style(style.FontSize(k.bodySize()), style.FontWeight(600), style.SingleLine(true))
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.State != "" {
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(a.State).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
					}
					s.discordTimes(a, now)
				})
			})
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, b := range a.Buttons {
				// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(k.surface3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("discord-button-"+count(i)).Style(style.Width(style.Fill), style.Padding(8, 12), style.Radius(k.radiusSm), style.Background(k.surface3)).Tooltip(b.URL).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(b.Label).Style(style.FontSize(k.smallSize()), style.TextAlign(style.Center), style.Width(style.Fill))
				})
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if note != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(note).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(520))
		}
	})
}

// discordExtras finds what the status shows of what plays that the player
// doesn't report, as the app does: the artist's picture, and the quality,
// asked once for each track, beside the window.
func (s *shell) discordExtras(d settings.Desktop, np app.NowPlaying) app.DiscordExtras {
	var x app.DiscordExtras
	if np.Track == nil {
		return x
	}
	t := *np.Track
	artist, quality := app.DiscordWants(d)
	if artist && len(t.Artists) > 0 && t.Artists[0].ID != "" {
		if l := fetch(s, "discord-artist:"+t.Artists[0].ID, func(ctx context.Context) (string, error) {
			return s.svc.Catalog.DiscordArtistImage(ctx, t)
		}); l.done && l.err == nil {
			x.ArtistImage = l.value
		}
	}
	if quality {
		if l := fetch(s, "discord-quality:"+t.ID, func(context.Context) (string, error) {
			return s.svc.Player.DiscordQuality(t), nil
		}); l.done && l.err == nil {
			x.Quality = l.value
		}
	}
	return x
}

// discordNowPlaying is what plays, as the app tells Discord of it, or the
// sample while nothing does, with a note that says so.
func (s *shell) discordNowPlaying() (app.NowPlaying, string) {
	cur, ok := s.st.Current()
	if !ok {
		t := discordSample()
		return app.NowPlaying{Track: &t, Playing: true, PositionMs: 72000},
			locales.DiscordNothingPlays()
	}
	t := cur.Track
	return app.NowPlaying{Track: &t, Playing: s.st.Playing, Loading: s.st.Loading,
		PositionMs: int(s.st.Position / time.Millisecond), DurationMs: int(s.st.Duration / time.Millisecond),
		Live: s.st.Live, Speed: s.st.Speed}, ""
}

// discordPicture is the activity's picture, the cover or a badge, with
// the badge at its corner; each tells its text as it is hovered, as on
// Discord.
func (s *shell) discordPicture(a *discord.Activity) {
	k := &s.lk
	const size, small = 72, 26
	frame := ui.Box().Key("discord-picture").Style(style.Width(size+6), style.Height(size+6), style.NoShrink(true))
	frame.Children(func() {
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.surface3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		pic := ui.Box().Key("discord-cover").Style(style.Width(size), style.Height(size), style.Radius(k.radiusSm), style.Overflow(style.Clip), style.Background(k.surface3))
		if a.LargeText != "" {
			pic.Tooltip(a.LargeText)
		}
		pic.Children(func() {
			if badge := app.DiscordBadge(a.LargeImage); badge != "" {
				discordBadgeBox("discord-large-badge", badge, a.LargeText, size, false)
				return
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if b := s.art.getLarge(a.LargeImage, s.artPixels(size)); b != nil {
				ui.Image(b).Fit(ui.Cover).Style(style.Width(size), style.Height(size))
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if badge := app.DiscordBadge(a.SmallImage); badge != "" {
			// A ring of the card's colour parts the badge from the cover.
			// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ring := ui.Box().Key("discord-small").Style(style.Position(style.Absolute), style.Right(0), style.Bottom(0), style.Width(small+4), style.Height(small+4), style.Radius((small+4)/2), style.Background(k.surface2), style.Padding(2))
			if a.SmallText != "" {
				ring.Tooltip(a.SmallText)
			}
			ring.Children(func() { discordBadgeBox("discord-small-badge", badge, a.SmallText, small, true) })
		}
	})
}

// The colours of the badges, as tools/discordbadges draws them.
var (
	discordBadgeGround = style.RGB(0x30, 0x30, 0x30)
	discordBadgeInks   = map[string]style.Color{
		app.BadgeSpotify: style.RGB(0x1e, 0xd7, 0x60), app.BadgeYouTube: style.RGB(0xff, 0x40, 0x40),
		app.BadgeComputer: style.RGB(0xff, 0xff, 0xff), app.BadgePaused: style.RGB(0xff, 0xff, 0xff),
	}
)

// discordBadgeBox draws the badge name at size, round as Discord shows a
// small image, labelled with its text.
func discordBadgeBox(key, name, label string, size float32, round bool) {
	radius := float32(0)
	if round {
		radius = size / 2
	}
	ui.Box().Key(key).Style(style.Width(size), style.Height(size)).Label(label).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, discordBadgeGround, radius)
		ink := discordBadgeInks[name]
		at := func(x0, y0, x1, y1 float32) ui.Rect {
			return ui.Rect{X: r.X + x0*r.W, Y: r.Y + y0*r.H, W: (x1 - x0) * r.W, H: (y1 - y0) * r.H}
		}
		switch name {
		case app.BadgeSpotify:
			p.Fill(at(0.25, 0.25, 0.75, 0.75), ink, r.W/4)
		case app.BadgeYouTube:
			p.Fill(at(0.29, 0.29, 0.71, 0.71), ink, 0)
		case app.BadgeComputer:
			var ring ui.Path
			ring.Circle(r.X+r.W/2, r.Y+r.H/2, 0.235*r.W)
			p.StrokePath(&ring, 0.09*r.W, ink)
			p.Fill(at(0.44, 0.44, 0.56, 0.56), ink, 0.06*r.W)
		case app.BadgePaused:
			p.Fill(at(0.35, 0.29, 0.45, 0.71), ink, 0)
			p.Fill(at(0.55, 0.29, 0.65, 0.71), ink, 0)
		}
	})
}

// discordTimes is the time of the activity at now, as Discord shows it:
// the time played, a bar and the length, or how long it played, of a
// track of no end; nothing without a start.
func (s *shell) discordTimes(a *discord.Activity, now time.Time) {
	k := &s.lk
	if a.Start.IsZero() {
		return
	}
	played := now.Sub(a.Start)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.End.IsZero() {
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.DiscordElapsed(clock(played))).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
		return
	}
	length := a.End.Sub(a.Start)
	f := float32(0)
	if length > 0 {
		f = float32(max(0, min(1, played.Seconds()/length.Seconds())))
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Direction(ui.LeftToRight).Style(style.Gap(8), style.Align(style.Center)).Margin(4, 0, 0).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(clock(played)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
		ui.Box().Style(style.Grow(1), style.Height(4)).Label(locales.DiscordTimeBarLabel()).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, k.border, r.H/2)
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * f, H: r.H}, k.text, r.H/2)
		})
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(clockLength(length)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
	})
}
