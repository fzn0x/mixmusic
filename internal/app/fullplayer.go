package app

// FullPlayerPath is what the tray's item asks the main window to show for
// the full-screen player (#605): the window opens it in place of a page.
const FullPlayerPath = "/full-screen-player"

// showFullPlayer shows the main window, opening it again if it was closed,
// with its full-screen player, as the tray's item asks.
func (a *App) showFullPlayer() {
	a.showMain()
	a.navigateTo(FullPlayerPath)
}
