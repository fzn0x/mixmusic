package main

import (
	"cmp"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// trackSorts are the orders a list of tracks shows in, the list's own
// first, and their labels after it.
var trackSorts = []string{"order", "title", "artist", "length", "plays"}

// episodeSorts are the orders a list of episodes shows in: the list's own,
// newest first, the title and the length.
var episodeSorts = []string{"order", "title", "length"}

// addedSort is the order of when the tracks' files came to the library,
// newest first, which the songs on this computer offer after the others
// (#645).
const addedSort = "added"

// trackToolsOptions are what the tools of a list offer besides the sorts
// of every list: none, of the zero value.
type trackToolsOptions struct {
	// added ranks the tracks by when their files came to the library,
	// newest first, by their IDs: set, the sorts offer Date added.
	added map[string]int
	// reverse offers Reverse order, which turns any sort the other way.
	reverse bool
	// episodes is set for a list of podcast episodes, sorted newest first
	// as it comes: its sorts are the day released, which is that order,
	// the title and the length (#683).
	episodes bool
}

// trackTool is how the user sorted a list of tracks, and what they search
// in it.
type trackTool struct {
	sort  string
	query string
	// reverse turns the sort the other way, and added is what the sort by
	// Date added ranks by (trackToolsOptions).
	reverse bool
	added   map[string]int
	// view is the view made last: of the tracks of, sorted by viewSort and
	// searched for viewQuery. A list of thousands of tracks sorts once, not
	// in every frame.
	view                trackView
	of                  []media.Track
	viewSort, viewQuery string
	// viewReverse is whether the view made last is turned the other way.
	viewReverse bool
	// viewPlays is the version of the library whose plays a view sorted
	// by plays counted, 0 for the other sorts.
	viewPlays uint64
}

// viewOf returns the view of tracks the user's sort and search make, made
// again only when one of them changed, or, sorted by plays, the history
// of plays. Lists of tracks are replaced when they change, not changed in
// place: the same slice holds the same tracks.
func (t *trackTool) viewOf(tracks []media.Track, plays playCounter) trackView {
	same := len(t.of) == len(tracks) && (len(tracks) == 0 || &t.of[0] == &tracks[0])
	version := playsVersion(t.sort, plays)
	if !same || t.viewSort != t.sort || t.viewQuery != t.query || t.viewPlays != version || t.viewReverse != t.reverse {
		counts := playCounts(t.sort, plays)
		if t.sort == addedSort {
			counts = t.added
		}
		t.view = viewTracksOf(tracks, t.sort, t.query, counts, t.reverse)
		t.of, t.viewSort, t.viewQuery, t.viewPlays, t.viewReverse = tracks, t.sort, t.query, version, t.reverse
	}
	return t.view
}

// trackView is a list of tracks as the user sorted and searched it: its
// tracks, and where each is in the list.
type trackView struct {
	tracks  []media.Track
	indices []int
}

// trackTools is the search box and the sort of a list of tracks, which
// noun names, as the user left them in the list of key. It returns the
// view of tracks they make, whole until the list has two tracks.
//
// They stay pinned under the top bar once the page scrolled past them
// (pinRow). There, what the user searches or sorts shows from the list's
// start, under them, and the page keeps the room for them to stay there,
// however few tracks match.
func (s *shell) trackTools(key, noun string, tracks []media.Track) trackView {
	return s.trackToolsWith(key, noun, tracks, trackToolsOptions{})
}

// trackToolsWith is trackTools, whose sorts offer what opts does too.
func (s *shell) trackToolsWith(key, noun string, tracks []media.Track, opts trackToolsOptions) trackView {
	k := &s.lk
	tool := s.tools[key]
	if tool == nil {
		tool = &trackTool{sort: "order"}
		s.tools[key] = tool
	}
	if len(tracks) < 2 {
		return viewTracks(tracks, "order", "", nil)
	}
	tool.added = opts.added
	view := tool.viewOf(tracks, s.svc.Collection)
	row, pin := s.pinRow(key + "-tools")
	query, sort, reverse := tool.query, tool.sort, tool.reverse
	row.Gap(12).Children(func() {
		s.filterBox(key+"-search", locales.TrackToolsSearchPlaceholder(noun), locales.TrackToolsSearchLabel(noun), &tool.query, false, func() { tool.query = "" })
		s.trackSortSelect(key, noun, tool, opts)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if strings.TrimSpace(tool.query) != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.TrackToolsShown(len(view.tracks), len(tracks))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
		}
	})
	if pin != nil && pin.pinned {
		if tool.query != query || tool.sort != sort || tool.reverse != reverse {
			// The page builds again from there (pageScroll).
			s.pageScrolled().Y = pin.at()
		}
		if strings.TrimSpace(tool.query) != "" {
			s.here.room = max(s.here.room, pin.at()+s.here.view)
		}
	}
	return view
}

// trackSortSelect is the menu of the sorts of the list of key, which noun
// names, as tool has them, and those opts offers: Date added, after the
// others, and Reverse order, which turns the sort chosen the other way,
// and shows it so.
func (s *shell) trackSortSelect(key, noun string, tool *trackTool, opts trackToolsOptions) {
	sorts := trackSorts
	labels := []string{locales.TrackToolsOrder(noun), locales.TrackToolsSortTitle(), locales.TrackToolsSortArtist(), locales.TrackToolsSortLength(), locales.TrackToolsSortPlays()}
	if opts.episodes {
		sorts = episodeSorts
		labels = []string{locales.TrackToolsSortReleased(), locales.TrackToolsSortTitle(), locales.TrackToolsSortLength()}
	}
	if opts.added != nil {
		sorts = append(slices.Clone(sorts), addedSort)
		labels = append(labels, locales.TrackToolsSortAdded())
	}
	at := max(slices.Index(sorts, tool.sort), 0)
	if tool.reverse && opts.reverse {
		labels[at] = locales.TrackToolsSortReversed(labels[at])
	}
	options := labels
	if opts.reverse {
		options = append(slices.Clone(labels), locales.TrackToolsReverse())
	}
	chosen := labels[at]
	// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if !s.selectOf(&chosen, options).Style(style.Width(180)).Label(locales.TrackToolsSortBy()).Changed() {
		return
	}
	switch i := slices.Index(options, chosen); {
	case opts.reverse && i == len(options)-1:
		tool.reverse = !tool.reverse
	case i >= 0 && i < len(sorts) && sorts[i] != tool.sort:
		tool.sort, tool.reverse = sorts[i], false
	}
}

// filterBox is the 36px box, outlined or, with tonal controls, filled,
// that searches what a page shows, as "search this playlist" does, in its
// own key: the user's text is query, which Escape clears with clear, and
// goes on once it's clear. focus gives the box the keyboard focus. It
// returns the box's input.
func (s *shell) filterBox(key, placeholder, label string, query *string, focus bool, clear func()) ui.Element {
	k := &s.lk
	// TODO(mygo 1.0): .Radius(k.round(36)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Row().Style(style.Height(36), style.Width(320), style.Shrink(1), style.MinWidth(160), style.Gap(8), style.Padding(0, 12, 0, 12), style.Radius(k.round(36)), style.Cursor(style.CursorText))
	var in ui.Element
	box.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon("search")).Style(style.FontSize(16), style.TextColor(k.muted))
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		in = keyboard(ui.TextInputBase(query).Key(key), fieldFind).Placeholder(k.sentence(placeholder)).Style(style.Grow(1), style.MinWidth(0), style.FontSize(k.bodySize())).Label(label)
		if *query != "" {
			in.OnShortcut(0, ui.KeyEscape, clear)
		}
		if focus {
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			in.Focus()
		}
	})
	switch {
	case in.Focused():
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		box.Border(2, k.accent)
	case k.tonal:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(k.surface2)
	default:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		box.Border(2, k.outline)
	}
	if in.Focused() && k.tonal {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(k.surface2)
	}
	return in
}

// searching is what the user searches in the list of key, if anything.
func (s *shell) searching(key string) string {
	if tool := s.tools[key]; tool != nil {
		return strings.TrimSpace(tool.query)
	}
	return ""
}

// viewTracks keeps the tracks whose title, artists or album hold every
// word of query, in the order sort says, as the web interface's track
// tools do: tracks that sort the same keep the list's order. plays counts
// the plays of each track, by its ID, for the sort by plays.
func viewTracks(tracks []media.Track, sort, query string, plays map[string]int) trackView {
	return viewTracksOf(tracks, sort, query, plays, false)
}

// viewTracksOf is viewTracks, turned the other way if reverse. For the
// sort by Date added, counts ranks the tracks, newest first, by their IDs;
// for the sort by plays, it counts their plays.
func viewTracksOf(tracks []media.Track, sort, query string, counts map[string]int, reverse bool) trackView {
	plays := counts
	words := strings.Fields(fold(query))
	type row struct {
		track media.Track
		index int
	}
	var rows []row
	for i, t := range tracks {
		if len(words) > 0 {
			album := ""
			if t.Album != nil {
				album = t.Album.Name
			}
			text := fold(t.Title + " " + names(t.Artists) + " " + album)
			if !allIn(words, text) {
				continue
			}
		}
		rows = append(rows, row{t, i})
	}
	var by func(a, b media.Track) int
	switch sort {
	case "title":
		by = func(a, b media.Track) int { return compareText(a.Title, b.Title) }
	case "artist":
		by = func(a, b media.Track) int {
			return cmp.Or(compareText(names(a.Artists), names(b.Artists)), compareText(a.Title, b.Title))
		}
	case "length":
		by = func(a, b media.Track) int { return cmp.Compare(a.DurationMs, b.DurationMs) }
	case "plays":
		by = byPlays(plays)
	case addedSort:
		by = func(a, b media.Track) int { return cmp.Compare(rank(counts, a.ID), rank(counts, b.ID)) }
	}
	if by != nil {
		slices.SortStableFunc(rows, func(a, b row) int { return by(a.track, b.track) })
	}
	if reverse {
		slices.Reverse(rows)
	}
	v := trackView{tracks: make([]media.Track, len(rows)), indices: make([]int, len(rows))}
	for i, r := range rows {
		v.tracks[i], v.indices[i] = r.track, r.index
	}
	return v
}

// rank is a track's rank of ranks, by its ID: past the others for one
// they don't rank.
func rank(ranks map[string]int, id string) int {
	if r, ok := ranks[id]; ok {
		return r
	}
	return len(ranks)
}

func allIn(words []string, text string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// fold makes text compare as a reader reads it: lowercase, and without
// its accents.
func fold(s string) string { return media.Fold(s) }

// compareText compares texts as the web interface's collator does, more
// or less: regardless of case and accents, and their numbers by value, so
// that "Track 2" comes before "Track 10".
func compareText(a, b string) int { return media.CompareText(a, b) }
