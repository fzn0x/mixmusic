# The floating lyrics

The floating lyrics show the line sung in a see-through strip above the
other windows (#607). They are a window of their own, as the mini player
is, since a window's transparency is fixed as it's made:
`floatinglyrics.go` opens it with a `shell` of its own, and keeps its state
in a `floating`.

- **When it shows** (`internal/app/floatinglyrics.go`): while
  `floatingLyrics` is on, the main window is open, in the tray too, and a
  track is loaded. `Options.FloatingLyrics` opens it; the app follows the
  player's events and the settings, from settings.json too, as the notch's
  player does. It closes with the main window, so it alone never keeps
  MixMusic running. Closed by anything else than the app, as the keys the
  system closes windows with, it turns the setting off, else it would open
  again at the player's next event; as MixMusic quits, it stays on.
- **The window**: `Frameless`, `Transparent`, `AlwaysOnTop`, `SkipTaskbar`,
  without a shadow or a minimize, maximize or full screen, resizable from
  its edges, at least 352 by 96 at 100%. Its place and size are MyGo's
  window state (`StateKey` `floating-lyrics`); the first time,
  `floatingPlace` centres it 40 DIPs above the foot of the work area of the
  main window's display, 880 by 144 at the zoom. On macOS it is a `Panel`,
  which shows on every Space and over apps in full screen and never
  activates MixMusic. Elsewhere MyGo makes such a window, on top and out of
  the taskbar, a surface of the layer shell's overlay layer under Wayland,
  where the compositor speaks it; Windows' panels would take Windows 11's
  rounded corners and border.
- **The keyboard** (`keepKeyboardAway`, a file per system): on macOS the
  panel becomes the key window only if a control needs the keys
  (`becomesKeyOnlyIfNeeded`), and an always-on tracking area, the notch's
  (`trackAlways`), lets the view hear the pointer while another app is
  active, for the toolbar; on Windows the window is `WS_EX_NOACTIVATE`, as
  MyGo's flyouts that don't take the keyboard. Notifications never count
  it as in front (`internal/app/infront.go`). Escape is taken and does
  nothing, which would close a panel on macOS.
- **The lock** (`floatingclicks.go`): `letClicksThrough` gives the window
  `SetIgnoreMouseEvents`, which MyGo does with a layered window and
  `WS_EX_TRANSPARENT` on Windows, `ignoresMouseEvents` on macOS, and an
  empty input shape on Linux, X11's SHAPE and Wayland's input region
  alike. The view gives the window the lock after the frame, as it
  changes; the window starts with it, before it shows. Locked, the view
  neither drags the window nor shows the toolbar.
- **Drawing**: the theme's background is transparent, and the root draws
  the backdrop, black at the setting's opacity, or at least 40% under the
  pointer, moving there with `Animate`. The lines are texts with a
  `TextShadow`; the line sung, where its words have times, is painted by
  the word fill of `lyricswords.go`, whose `sungLook` gives its layout's
  span the same shadow and centres its rows, so the lit and the unlit
  parts both cast it. It paints again only while a word fills
  or its letters move, as the lyrics panel's line does, and under Reduce
  Motion only fills.
  The lines' column takes the setting's text opacity; no setting fades the
  whole window.
- **What it shows**: the lyrics from `Catalog.Lyrics` through `fetch`,
  with Latin letters and the translation as the lyrics panel chooses them
  (`lyricsChoicesWith`, quietly, as the full-screen lyrics do), the next
  line while `floatingLyricsNext` is on, and the credit (`creditParts`)
  for the first 5 seconds of the song, which the toolbar shows too. An
  episode shows its chapter, from its details; a track without timed
  lyrics, its title and artists, with the lyrics panel's note.
- **The quality's badge** (#1608) is in the toolbar, after its buttons, while
  `LyricsQuality` is on: the player bar's (`barBadgeButton`), which shows
  where the strip has room for it beside the credit, whole. The toolbar starts
  at a place that only the strip's width sets, not in the middle of what it
  holds: its buttons stay under the pointer as the badge and the credit change
  with the song. The strip's shell follows the quality for it
  (`followQuality`). A click has the main
  window show the Audio quality sheet: the strip is too low for it, and never
  has the keyboard.
- **The places that switch it** (`settings_floatinglyrics.go`,
  `floatinglyricsplaces.go`): its rows in Settings › On the desktop, the
  commands `view.floatingLyrics` and `view.floatingLyricsLock`, which are
  global shortcuts' too (`app.GlobalCommands`), the mini player's menu,
  the lyrics panel's button and the tray's menu, which is the app's: checks
  on Windows and macOS, which make it at each right click, and commands on
  Linux, which makes it once.

The tests draw it in a Tester (`floatinglyrics_test.go`) and fake the lock.
What only a desktop shows, its transparency, the clicks going through, the
layer shell and the keyboard staying in the app in front, is checked by
hand.
