# Arranging the window

The user arranges the player bar's buttons and the sidebar's pages, swaps
the sides and resizes the sidebar and the side panel (#588). The root
package holds it: `windowlayout.go` what needs no window, `windowparts.go`
the parts, `windowedit.go` the editor, `windowedge.go` the edges.

- **Parts and keys.** Each button and page has a key that stays the same in
  every language: `barDefaults` (`quality`, `surround`, `audio`, `lyrics`, `queue`, `comments`, `cast`,
  `devices`, `speed`, `sleep`, `output`, `volume`, `mini`, then Like and
  Dislike, `like` and `dislike`), the sidebar's page ids (`home`, `search`,
  `explore`, `library`, `stats`, `marketplace`, `settings`), `plugin:` and
  a plugin page's ID, and `mixes` and `live`. settings.json keeps them as
  `playerBar` and `sidebarPages`, lists of `settings.Arranged` as
  `homeShelves` is, bounded by `cleanArranged`. Like, Dislike, Your mixes
  and the card of what plays are fixed parts, which only hide; Settings is
  a kept part, which never does.
- **The default order is the priority list.** `barDefaults` is the order
  the buttons come in, and `playerSide` builds them in the order
  `arrangedInDefault` gives. Where Home puts a shelf the arrangement
  doesn't name last (`arranged`), a part the list doesn't name goes after
  the part before it in the default order, wherever the user put that, or
  first, so that a button a later change adds shows beside its neighbour.
  The buttons of `barOff`, the quality's badge alone, come hidden, in their
  place (`windowPart.off`), and `atDefault` counts them so. The badge is as
  wide as its words, so it measures itself (`barQualityButton`), and the bar's
  end grows by that over what it has without it (`barBadge`): the title and
  the seek bar give it up, and no other button does. It shows only where they
  have it to give, and keeps its room until the next song's quality is known.
  A new button is a constant, a line in `barDefaults` and a case of
  `barButton`; the editor takes its title and what it says under it from
  `barParts`. The device button's room check (`outputRoom`) is still made
  first, before any button, whatever order they come in, and a hidden
  device button (`outputSlot.off`) keeps the sleep timer from waiting for
  it. Keys of a plugin gone or of a later version stay in the file
  (`windowKept`).
- **The editor** shares Edit home's rows (`arrangement`, `arrangeRow`,
  `arrangeHiddenRow`, `movedOnto`, `withHidden`), which announce a move, a
  hide, a show and a reset through `Context.Announce` (`arrangeMoved`,
  `arrangeHidden`): Edit home and Edit tabs read them out too. A list at
  its default stores nothing (`atDefault`). Right-clicking the player bar's
  end and the sidebar offers Arrange…, which opens Settings › Appearance
  with its group scrolled into view.
- **The sides.** `Settings.SwapSides` lays the window's row and the pane's
  row out reversed (`Element.Reverse`), the panel's line and margin go to
  its other side, and the bar of selected tracks, which reads the rail's
  and the panel's widths, takes them the other way round. The player bar
  doesn't follow. On macOS `windowInsets` splits the room the window's
  buttons take: the sidebar's top at the start, as it was, or the top bar's
  with the sides swapped.
- **The widths.** `paneWidths` is what the sidebar and the panel take:
  the user's, else the layout's (340 for the panel), at most 300 for the
  panel in a window under 1100 wide, 76 for a folded sidebar; `fitWidths`
  takes from what the user added, the panel's first, while the main pane
  would be under 560. `sizeEdge` is the strip inside each part that the
  pointer drags: its own element, a focusable splitter with a range for
  assistive technology, 16 px for an arrow, the limits for Home and End,
  and a double click for the layout's width. It writes `sidebarWidth` and
  `panelWidth` while it drags, and saves them as the pointer lets go.
- **The text's size** (`textScale`, `native.go`): Settings' own times the
  system's (`mygo.Theme.Preferences().TextScale`, `systemTextScale`), at most
  200%. `Theme.OnUpdated` makes the look again as the system's changes. MyGo
  scales its default themes by it too, but MixMusic's look is a theme of its
  own, so nothing grows twice. The measures that follow it are in `layout.go`:
  a height that holds lines is `tall`, a width of figures `wide`, a text box's
  `wideField`, and past 130% (`large`) names take two lines. Headings grow less
  (`heads`, `headSize`). `crowded` tells that the main pane is narrower than
  400 DIPs times the size: what stands side by side then goes one under another
  (`stacked`, `flowing`), and `followWindow` makes the pages' rows again as it
  changes. An element that holds text has no height of its own but by these.
- **Phones.** A phone's window has no sidebar and none of this
  (`phoneWindow`): its tabs keep their own order, and Settings leaves the
  group out.
