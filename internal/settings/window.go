package settings

// Window is how the user arranged the main window: the buttons at the
// right of the player bar and the pages of the sidebar, in the order they
// put them in, hidden or not; which side the sidebar is on; and how wide
// the sidebar and the side panel are (#588).
type Window struct {
	// PlayerBar are the buttons at the end of the player bar as the user
	// put them in order and hid them, by their keys, as "queue"; none
	// leaves them as they come. A button the list doesn't name, as one a
	// later version adds, shows beside the one before it in their own
	// order. Like and Dislike, by the title, can be hidden, not moved.
	PlayerBar []Arranged `json:"playerBar"`
	// SidebarPages are the sidebar's pages, those plugins add, Your mixes
	// and the card of what plays, as the user put them in order and hid
	// them, by their keys, as "home" or "plugin:<id>"; none leaves them as
	// they come. All but Settings can be hidden, and Your mixes and the
	// card only hidden. Keys of a plugin gone, or of a later version, stay.
	SidebarPages []Arranged `json:"sidebarPages"`
	// SwapSides puts the sidebar at the end of the window and the side
	// panel at its start, in place of the sidebar at the start and the
	// panel at the end, whichever way the language reads.
	SwapSides bool `json:"swapSides"`
	// SidebarWidth is the width the user dragged the sidebar to, in DIPs,
	// from MinSidebarWidth to MaxSidebarWidth; 0 leaves it at its layout's
	// width. A folded sidebar keeps its own.
	SidebarWidth int `json:"sidebarWidth"`
	// PanelWidth is the width the user dragged the side panel to, in DIPs,
	// from MinPanelWidth to MaxPanelWidth; 0 leaves it at DefaultPanelWidth.
	PanelWidth int `json:"panelWidth"`
}

// The widths the user can give the sidebar and the side panel, in DIPs,
// and the panel's width until they do.
const (
	MinSidebarWidth   = 190
	MaxSidebarWidth   = 340
	MinPanelWidth     = 220
	MaxPanelWidth     = 480
	DefaultPanelWidth = 340
)

// These bound what PlayerBar and SidebarPages hold: how many entries.
const (
	maxPlayerBar    = 64
	maxSidebarPages = 128
)

// defaultWindow is the window of a new install: the buttons and the pages
// as they come, the sidebar at the start, and the widths of the layout.
func defaultWindow() Window {
	return Window{PlayerBar: []Arranged{}, SidebarPages: []Arranged{}}
}

// clean is w with each button and page named once, by a key of its own,
// without those past their bounds, and a width outside its limits as the
// layout's.
func (w Window) clean() Window {
	w.PlayerBar = cleanArranged(w.PlayerBar, maxPlayerBar)
	w.SidebarPages = cleanArranged(w.SidebarPages, maxSidebarPages)
	if w.SidebarWidth < MinSidebarWidth || w.SidebarWidth > MaxSidebarWidth {
		w.SidebarWidth = 0
	}
	if w.PanelWidth < MinPanelWidth || w.PanelWidth > MaxPanelWidth {
		w.PanelWidth = 0
	}
	return w
}
