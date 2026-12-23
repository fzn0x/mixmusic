package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/plugins"
)

// stateCoreB is the shell's state of the window's chrome and shared lists (core-B), which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type stateCoreB struct {
	// pluginVer counts what the plugins changed (pluginUI.Changed), which
	// their views follow; made as the first view shows (pluginSignal).
	pluginVer *ui.Signal[int]
	// pluginDrafts are the texts of the plugins' inputs, by key, which
	// outlive the views made again; viewUses counts what shows each view
	// of a plugin, which is mounted while something does.
	pluginDrafts map[string]*ui.Signal[string]
	viewUses     map[*plugins.View]int
	// installSig is how far the install of yt-dlp came (installNow).
	installSig *ui.Signal[installState]
	// edgeVer counts the moves of the edges the user drags (edgeMoved).
	edgeVer *ui.Signal[int]
	// picksVer counts the changes of what is selected (picked).
	picksVer *ui.Signal[int]
	// pickLists are the tracks of each list as it was made last, by its key
	// (pickList).
	pickLists map[string][]media.Track
	// sideQuery is what the sidebar's search holds (sideText).
	sideQuery *ui.Signal[string]
	// queryText is what the search box holds, queryTyped what it held as the
	// typing paused, which the suggestions ask for (searchText); searchCombo
	// and searchIn are its parts.
	queryText, queryTyped *ui.Signal[string]
	searchCombo           *ui.ComboboxParts
	searchIn              *ui.TextInputElement
	// fields are the text fields made last, by name (sameField).
	fields map[string]ui.Element
}
