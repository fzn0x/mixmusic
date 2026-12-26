package app

// FullPlayerPath is what the tray's item asks the main window to show for
// the full-screen player (#605): the window opens it in place of a page.
const FullPlayerPath = "/full-screen-player"

// AudioQualityPath is what the floating lyrics ask the main window to show for
// the Audio quality sheet (#1608): the window opens it over what it shows.
const AudioQualityPath = "/audio-quality"

// showFullPlayer shows the main window, opening it again if it was closed,
// with its full-screen player, as the tray's item asks.
func (a *App) showFullPlayer() {
	a.showMain()
	a.navigateTo(FullPlayerPath)
}
