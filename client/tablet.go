package main

// Tablets (#892). A window from phoneWidth to tabletWidth wide, as an
// iPad's in portrait or in Split View, or an Android tablet's in portrait,
// shows two panes: the rail, folded to its icons as in any narrow window,
// and the main pane, over a player bar that fits them. The side panel's
// lyrics and queue have no room there: they are pages of the now playing
// sheet (nowsheet.go), which the player bar's buttons open. From
// tabletWidth, a tablet shows the computer's whole layout, with touch
// (#891), and below phoneWidth the phone's (#889).
//
// The window's width decides, not the device, so a rotation or a resize
// lays the window out again, on the page it showed: Android keeps the
// activity through them, as MyGo's manifest lists their configChanges.

// tabletWidth is the width of a window from which it takes the computer's
// whole layout: below it, from phoneWidth, it shows two panes.
const tabletWidth = 940

// Panels the sheet shows in two panes, by the side panel's names.
const (
	panelLyrics   = "lyrics"
	panelQueue    = "queue"
	panelComments = "comments"
)

// widthClasses sets the layout of a window w wide: the phone's below
// phoneWidth, two panes below tabletWidth. A window that widens to the
// computer's layout shows the lyrics or the queue the sheet showed in the
// side panel, and closes the sheet: that layout's now playing is the
// player bar's and its page.
func (s *shell) widthClasses(w float32) {
	phone := w < phoneWidth
	two := !phone && w < tabletWidth
	if !phone && !two && s.phone.sheetSig().Peek() {
		s.phone.sheetSig().Set(false)
		if p := panelOfPage(s.phone.pageSig().Peek()); p != "" && s.panel.Peek() != p {
			s.showPanel(p)
		}
	}
	s.twoPanes = two
}

// panelOfPage is the side panel that shows what the sheet's page shows,
// "" for its first.
func panelOfPage(page int) string {
	switch page {
	case sheetLyrics:
		return panelLyrics
	case sheetQueue:
		return panelQueue
	case sheetComments:
		return panelComments
	}
	return ""
}

// pageOfPanel is the sheet's page that shows the side panel p.
func pageOfPanel(p string) int {
	switch p {
	case panelQueue:
		return sheetQueue
	case panelComments:
		return sheetComments
	}
	return sheetLyrics
}

// sidePanelShown reports whether the side panel shows beside the main
// pane: the one the user opened, but in the phone's layout and in two
// panes, where its lyrics and queue are the sheet's.
func (s *shell) sidePanelShown() bool {
	return s.panel.Get() != "" && !s.phone.on && !s.twoPanes
}

// sheetPanels reports whether the lyrics and the queue are the now
// playing sheet's pages, rather than the side panel's: in the phone's
// layout and in two panes.
func (s *shell) sheetPanels() bool { return s.phone.on || s.twoPanes }

// panelOpen reports whether the lyrics, the queue or the comments, p,
// show: in the side panel, or in the sheet.
func (s *shell) panelOpen(p string) bool {
	if s.sheetPanels() {
		return s.phone.sheetSig().Get() && s.phone.pageSig().Get() == pageOfPanel(p)
	}
	return s.panel.Get() == p
}

// toggleSheetPage opens the now playing sheet at the page of the side
// panel p, or closes it where it shows that page: what toggles the side
// panel where it shows. The side panel the user chose stays, for a window
// that widens.
func (s *shell) toggleSheetPage(p string) {
	page := pageOfPanel(p)
	if s.phone.sheetSig().Peek() && s.phone.pageSig().Peek() == page {
		s.phone.sheetSig().Set(false)
		return
	}
	if !s.phone.sheetSig().Peek() {
		s.openNowSheet()
	}
	s.phone.pageSig().Set(page)
}
