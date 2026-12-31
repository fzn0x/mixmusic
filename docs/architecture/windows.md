# The windows

The Go package in `client/` draws the main window and the mini player. Pages fetch
what they show beside the main thread (`fetch`), and a window's state
belongs to its main thread: what finishes elsewhere comes back through
`update`.

- **Refresh** (F5, ⇧⌘R on macOS, `refresh.go`) asks again for the keys
  the page shown and the side panel fetched in the frame before, as
  `fetch` collects them, and renders the plugins' views again
  (`View.Remount`). The page keeps its answers until the new ones come,
  and keeps them when a refresh fails, which one toast tells. Home's own
  tile and shelves read the library as it is, and need no refresh.
- **Tiles** (`artTileOf`, `tiles.go`) are a box that holds the tile's
  button, which opens it, and over that one's cover, beside it in the box,
  the play circle, a song's Add to queue and Play next (`tileButtons`).
  MyGo tells screen readers a button alone, never what it holds, so they
  can't be inside it. The box takes the hover, the menu and the drag of a
  tile that moves.
- **Rows** (`rowname.go`). A row of songs, episodes or the queue has one name
  for screen readers, which read it once on phones, tablets and TVs: `nameRow`
  names MyGo's item of the list with the words the row shows and those its
  colours and marks tell (`rowState`), and what the row shows of them is hidden (`AccessHidden`), but for its buttons and
  links. What is added to a row goes in its name too, or stays an element
  with a name of its own. On phones and tablets the artists' links are
  hidden as well, and no stop of Tab (`linksInRows`), as a screen reader
  there meets each part of a row after the row itself (egoist/mygo#4578):
  the row's menu goes to each of them, and a double tap on the row does what
  a finger's tap does (`pressRow`).
  On a computer a row reads as a button, named by the title and the artists
  alone (`rowButton`, #1821). MyGo tells of a button and never of what it
  holds, so the row can't be one itself: it keeps the keyboard's focus and its
  full name, and gives assistive technology's focus to a button in it
  (`ActiveDescendant`), which lies over the row and lets the pointer through.
  The name stays the same as the song plays, as NVDA says each change of the
  focused element's name; what changes goes in the description, whose changes
  it doesn't say. The cover that plays the row is the pointer's alone there
  (`rowPlay`). A row of the mini player's queue is a button that holds none, so
  it takes the focus itself.
- **Messages** (`messages.go`). MixMusic draws the toasts itself, in MyGo's
  look, to keep their buttons (`messageButtons`): Go to the last message
  gives the focus to the newest, the lowest on the window.
- **Whether a screen reader runs** (`readerOn`, `messages.go`). MyGo tells no
  app, but it asks an element for its parts (`AccessChildren`) only while
  one reads the window: the play button of a computer's window and a
  phone's tabs, which always show, answer nothing and note it. Tiles then
  build all their buttons, unseen, and messages with one stay longer. It
  holds until MixMusic quits. Other programs that read windows set it too, as
  some password managers do on Android.
- **The seek bar's place** (`voiceoverplace.go`). A screen reader speaks each
  change of the element that has the focus, so a seek bar with the keyboard's
  focus doesn't follow the song to one (`tellsPlace`, #1822): it tells its place
  as the focus or the window comes to it, as the user moves it or seeks, as the
  song pauses, and as another plays. Without the focus it follows the song, for
  a reader's own navigation. It stays on as a song loads while it has the focus
  (`offAsItLoads`), which MyGo takes from what is turned off.
- **Home's arrangement** (`homelayout.go`, `homeshelves.go`,
  `homeedit.go`). Home's shelves come in groups: the user's own, at once,
  then Spotify's and YouTube Music's, each as its fetch answers, then
  each shelf the user added, on its own. Picked for you, of the user's
  own, comes as its fetch answers: when Home opens, once the taste
  profile is ready, its place shows until the first answer
  (`pickedPlace`), its shelf drawn by the same code with tiles of no song,
  which take no input and read as loading, so that nothing after it moves
  as it comes; an answer with no songs, or one that failed, gives the
  place up. An ask again, by a refresh or as the profile got ready, keeps
  the answer before and holds no place. A shelf's key stays the same in
  every language and from day to day (`shelfKeys`): its source and
  `media.Shelf.Key`, which YouTube Music's parser takes from the browse
  ID its header opens, with the parameters of a page of its own (`FE…`),
  and Spotify's and the library's give by kind; else its title.
  `homeShelves` in settings.json lists keys in the user's order, hidden
  or not, and `homePlaces` shows those first, then each group's others in
  the group's order, so that a service's new shelves come after them; a
  group that still loads holds back what comes after it, as before. Edit
  home starts from the whole order (`arranged`): each shelf shown goes in
  at its place, and one placed that its service no longer has leaves,
  once the service answered with others. A move, a hide or an add saves
  that whole order. Rows drag as the queue's entries do (`Element.Drag`),
  and Alt+Up and Alt+Down are their own shortcuts (`OnShortcut`), which
  keep the focus on the row moved. A playlist and an artist added are
  fetched by their pages' keys; a mix, the month's most played and the
  downloads are made of the library or the downloads, and kept until
  they change (`memo`); Picked for you's songs once for each answer, and
  kept until the taste profile, which hides songs, or the language
  changes (`pickedItems`).
- **Pull to refresh** (`pullrefresh.go`): the scroll container of the
  page shown (`pageScroll`) takes its scrolling first, with
  `HandleInput`, before MyGo scrolls anything. A pull starts only on a
  page at rest at its top: scrolling that came up to the top goes on to
  its gesture's end without pulling, as Windows and Linux send a fling's
  momentum as any scrolling, and macOS's, which MyGo marks (`Momentum`),
  never pulls. A touchpad pulls by its distance (`Precise`), a wheel by
  its notches, three of which go far enough. A gesture ends once no
  scrolling came for a quarter of a second, or as the fingers leave,
  which macOS and Linux tell with an event that scrolls nothing; let go
  past the threshold, the pull runs Refresh. A strip above the page's
  content, which is keyed so that it keeps its state, opens with the
  pull. Scrolling sideways, or with a modifier, as Shift+wheel, never
  pulls, nor does scrolling a scroller inside the page, whose own
  handler marks it (`scrollsInside`), as the lyrics of the now playing
  page do.
- **Swiped rows** (`rowswipe.go`, #672): a song's row in a list of tracks
  and an entry of Up next slide sideways, 128 DIPs at most, and run an
  action on letting go: Play next to the right and Add to queue to the left
  in a list, Remove either way in Up next. The row itself is translated
  (`Translate`) by `row.Jump` while a gesture holds it and by `AnimateTo`'s
  spring home after, at once under reduced motion; the strip it uncovers
  is an absolute child at the side it left, sized to the slide. Only the
  row the pointer is over, pressed or still sliding is built to swipe
  (`swipes`), so the others cost nothing. Two gestures slide it, both
  decided by the angle of what moved in their first 4 DIPs, as pull to
  refresh decides: more sideways than up or down starts a slide, anything
  else refuses the gesture until it ends, so a vertical scroll that drifts
  sideways stays a scroll. A press with Shift held as it began is read with
  `PressedButton` and `Dragged` (not `Pressed`, which a pointer that leaves
  the row ends); it is no click, so Shift-click's range, a double click's
  play and a plain click's pick wait for `swiped`. A drag of the row's
  `Drag` value (the queue's and a mix's reorder) is not set while Shift is
  held, and a drag already under way stays. A touchpad's gesture (`Precise`,
  no modifier, not `Momentum`) is taken by the row's `HandleInput`, with
  the same ends as the pull: a quarter of a second of rest, which a frame
  of the row notices, or the event that scrolls nothing, which the page's
  handler and Up next's forward (`fingersLeft`); what follows an end is the
  same gesture and slides nothing, as Windows and Linux send a fling as
  plain scrolling. Arming is hysteresis, on at 80 DIPs and off under 64,
  and letting go runs the side's action only while armed. Phone rows
  have their own (`phoneRow`).
- **Taking an entry out of Up next** (`queueundo.go`,
  `internal/player/queue_putback.go`): `TakeEntry` removes it by UID, from
  the queue shown and its own order while shuffled, and reports it with the
  entries it followed in each; the toast's undo calls `PutBack`, which puts
  it after them again, or reports that the queue moved on, when the entry
  it followed left or played, or the entry is back.

- **A playlist's suggestions** (`playlistsuggestions.go`): below the
  tracks of a playlist of the user's on YouTube Music, once they're all
  read, the songs YouTube Music suggests adding to it, from the token
  the playlist's page gave (`Playlist.Suggest`), and a refresh's token
  for the next ones. The loads keep them beside the playlist's fetch, so
  that the playlist read again keeps them. Each is a list of one, which
  plays it alone; one added leaves them, joins the end of the tracks as
  read at once, and the playlist is read again for its place there,
  which taking it out needs.
- **Long playlists** (`playlistread.go`): a playlist's page, and the
  songs liked on YouTube Music in the library, show their first page of
  tracks at once and read the rest beside it, telling how many came, how
  many could be read when a page failed for good, with a way to try
  again, and where a list longer than 20,000 was cut. Play and Shuffle
  take the whole list: pressed while it's read, they wait for it, unless
  another track started meanwhile. The items of the page's menu that
  take its tracks, and its download, show once the list is whole. The
  queue builds only its entries near the view, as it may hold thousands.
- **Tracks that couldn't play** (`playbackerrors.go`,
  `failurereport.go`): the toast of the player's notice of one has
  Details, which opens a dialog of the failure the notice names.
  `failureDetails` builds what it shows, wherever it's built: the track,
  where it comes from, when, the steps tried, and Copy, which puts
  `failureReport`'s text on the clipboard. Both leave out what `privacy`
  holds, the names of the accounts signed in and the home folder, and
  URLs' queries, cookies, tokens and addresses. Settings › About lists
  the failures the player keeps.

- **Menus** are the system's: MyGo builds one as it opens, and again for
  the item chosen, never while it shows, so what a menu lists is fetched
  before it opens. Signed in to YouTube Music, the main window reads the
  user's playlists there at once (`keepYouTubePlaylists`), which a
  track's "Add to YouTube Music playlist" lists, and keeps them: one made
  goes in first, and one deleted leaves, without reading the list again
  (`keepPlaylist`, `dropPlaylist`); signing in or out, or choosing
  another channel, reads it again. An add from those menus to a
  playlist, or to a mix, that holds the track already says so in a
  toast, with Add anyway (`alreadyin.go`): YouTube Music refuses it, and
  a mix leaves it out (`AddNewToPlaylist`); Add anyway adds it a second
  time.
- **Keep on top** (`keepontop.go`): the main window opens above the
  others while `keepOnTop` is on (`WindowOptions.AlwaysOnTop`), and each
  frame of it compares the setting with what the window was told last,
  so that the switch, the command palette, macOS's Window › Keep on Top
  and settings.json all reach it, and tells the window once
  (`Window.SetAlwaysOnTop`, through `keepAbove`, which tests replace).
  The Window menu's item is a checkbox whose label is fixed, as MyGo
  builds the menu as it opens; the frame checks it as the setting
  changes. The mini player has its own, `miniOnTop`, which its pin
  (`miniPinButton`, `minivideo.go`) sets and `followMiniOnTop` tells the
  window, once the frame is drawn (#37): its window opens above the
  others by it (`WindowOptions.AlwaysOnTop`), on at first.

- **The top bar and the rows pinned under it** (`compacthead.go`). The
  page shown keeps where it scrolled in a `ui.ScrollState`
  (`pageScroll`), which the top bar, built before the page, reads in the
  same frame. The heads of playlists, albums, artists
  (`collectionHead`) and the liked songs (`likedHead`) tell how far down
  the page their buttons end, as the frame before laid them out; past
  there, the top bar shows the head small, from the same data: artwork,
  title, play, shuffle and download, fading in with `AnimateTo`, at once
  while the computer asks for less motion. Where the bar is narrow, the
  download goes into its menu. The search and the sort of a list of
  tracks (`trackTools`) stay pinned under the top bar once the page
  scrolls past them (`pinRow`): the same element, made absolute at the
  page's offset over the ground repainted (`groundOn`), so that the box
  typed in keeps the focus. A search or a sort there shows the list from
  its start under them, and the page keeps the room for it. Nothing
  scans a list for this in a frame.

- **Pages of sections** (`sectionview.go`, #1063). Settings, the Library,
  Explore and the Marketplace switch their sections with their pivots,
  each section at a path of its own, as `/settings/playback`. Each page is
  a layout (MyGo's `Route.View`), matched with a rest, as
  `/settings/{tab...}`: its header, the pivots and the search of the
  settings stay as the sections change, where they were and with their
  state, as the focus of the pivot pressed, and the section alone fades
  in. The router slides a page in that goes deeper, as from `/settings` to
  `/settings/playback`, so the view of the sections builds with the
  router's `Transition` at fade. A page that slides lies on the theme's
  flat background, which hides the window's ground: with one that shows,
  as a picture, the window's router fades pages on a computer
  (`pagesFade`), and on a phone each paints the ground itself while the
  router moves pages, by itself or with a gesture going back
  (`carryGround`). The page scrolls as one, its header with the section:
  a section shown anew keeps the page where it was while it showed where
  the sections start, as for a pivot pressed, or shows it from its top,
  as a link far down another section opens it; one that Back shows again
  goes back to where it was, which its page keeps.

- **From heading to heading** (`headings.go`, #1825). `heading` notes each
  heading in its window (`headsMade`), and H and Shift+H go through them
  (`toHeading`): by where they lie, as MyGo tells no order of its elements,
  the song first, then the page's, then the side panel's. A heading takes the
  focus only as a key goes to it (`TabStop(false)`), so that a click on a title
  leaves it. The router's hidden pages keep their headings, which refuse the
  focus: the keys go past those. A heading made again, as the player bar's for
  the next song, takes the focus from the one before it (`headsHeld`). From a
  control, they go by its place, which `notesPlace` notes, as MyGo doesn't tell
  what has the focus. From a heading of a list, Tab goes on to the row under it
  (`fromHeading`), where MyGo would leave the list.

- **The keys of a list of rows** (`rowkeys.go`, #1603). A list of songs or
  episodes, Up next and the mini player's queue are each one stop of Tab
  (`rowStops`). MyGo's lists make the rows near what shows only, so
  the list keeps the row that has the focus made (`List.Keep`), and has one
  far off made before it goes there (`goTo`). It scrolls to it after the
  frame that laid it out (`laidOut`), clear of the top bar, what is pinned
  under it, the player bar and the bar of the tracks selected. Tab comes back
  to the row it left, or to the first that shows. The rows are known by their
  keys, a track's ID or an entry's (`place`): a page made again takes up where
  the list of the same name was (`shell.rowsLast`), at the track that had the
  focus wherever it is now, or at the one that took its place (`near`). So does
  an entry of the queue made as another row, which has the focus given back
  (`regain`). In a row, Left and Right go through
  its buttons, which Tab passes by (`TabIndex`), and the ring is drawn inside
  the row, as the list clips it (`rowRing`).
- **From the search box to what was found** (`searchfound.go`, #1823). On a
  computer, while a screen reader runs, Enter in the box notes the search the
  focus goes on to (`goes.to`). The search page notes, each time it is made, its
  first list of songs, its first tile, and whether something it asked has yet to
  answer (`searchFound`, kept by the page's visit, as the router keeps the pages
  of others): the focus goes to the first song as soon as there is one, and to a
  video or a tile, or nowhere, only once all have answered. The first shelf is
  built with the page for it, wherever the search before had it (`nearBuilds`).
  The box losing the
  focus, another page, other words in the box or its suggestions opened end it.
  Someone who sees would notice the focus go, so `readerOn` alone, which other
  programs set too, isn't enough: the system tells whether a screen reader runs
  (`systemReader`), by a flag that NVDA and JAWS set and by Narrator's note in the
  registry on Windows, and by `NSWorkspace` on macOS.
- **Sorting by plays and putting a mix in order.** A list of tracks
  sorted by plays (`trackplays.go`) counts them from the play log
  (`Collection.PlayCounts`), and sorts again once the library's version
  changes. A mix, and a playlist of the user's on YouTube Music read
  whole, move their tracks while they show in their own order
  (`mixorder.go`): a row drags its place (`Element.Drag`), as the queue's
  entries do, and the row it's dropped on takes it; Alt+Up and Alt+Down,
  from the focus on a row (`OnShortcut`), move it a place, and it keeps
  the focus at its new place. The page shows the new
  order at once, in the playlist as read (`playlistRead`). A mix is saved
  with `MoveInPlaylist`; YouTube Music hears of each move after the one
  before, as `ACTION_MOVE_VIDEO_BEFORE`, by the entries' places in the
  playlist (`setVideoId`), and when it refuses one the page reads the
  playlist again. Spotify's playlists don't move: its API moves items by
  their positions, which the list of a playlist doesn't keep, as it
  leaves out what isn't a track.

- **Selecting tracks** (`trackselect.go`). One list of tracks at a time,
  on the page shown, has tracks selected (`trackPicks`): a click on a row
  with Cmd or Ctrl (`ClickModifiers`, `ui.Cmd`), or with Shift, which
  selects from the row clicked last, or Select in a row's menu, starts
  it; then each click selects or lets go, a double click plays nothing,
  and the rows show check boxes. The list hands over the tracks its frame
  built (`pickList`), whose order the actions follow, made again only
  once the selection or the list changed. The bar above the player bar
  (`picksBar`) acts on them; its buttons register from `init()` with
  `addPickAction(order, build)`, each in its feature's file, as the
  settings' rows do. Escape, the bar's close button, or another page or
  search, lets the tracks go.
- **Selecting entries of Up next** (`queueselect.go`). The queue can hold
  a track twice, so its selection holds entries, by their UIDs, in
  MyGo's `ui.Selection[string]` (`queuePicks`), and follows an entry the
  queue moves. The clicks, the check boxes (`pickFace`) and the menu's
  Select are the track lists'; a phone's or a tablet's entry has a menu
  button, as holding it drags it. The bar (`queuePickBar`, the track
  lists' `pickBarRow`) sits over the foot of the side panel, or of the
  now playing sheet's queue, and Remove takes the entries out at once
  (`Player.RemoveEntries`), but the current one.
- **Saving the queue** (`savequeue.go`, `savechoose.go`). Save's menu
  takes the queue as `queueToSave` reads it: each entry's track in the
  queue's order, but those it passes over and a track's second entry. A
  new mix is one library write (`CreatePlaylist`), beside the window; a
  playlist of a service goes through `Collection.SaveTo…`
  (`internal/app/savetracks.go`), which returns `app.Saved`: how many
  went in, and why the others didn't, which the toast tells. YouTube
  Music's Spotify tracks are looked for four at a time, as
  `SaveOptions.Finding` tells a toast with an ID (`keyedToasts`), which
  what the save came to replaces; the save waits two minutes and three
  seconds a track. The YouTube Music client writes 50 videos to a write,
  the first with `playlist/create` and the rest with
  `browse/edit_playlist` (`internal/youtube/batch.go`), waiting for a new
  playlist and trying a write up to 3 times; a write refused for a video
  the playlist holds goes again one video at a time. The Spotify client
  makes a playlist with `POST /me/playlists` and adds 100 items to a
  request (`internal/spotify/playlistwrite.go`). An album's or a
  playlist's Save as a YouTube Music playlist and a mix's Share take the
  same path.

- **Artwork** downloads only for what shows in the window, scaled to the
  size it shows at, a few of its rows at a time (`artwork.Scale`). The
  cache (`artwork.go`) keeps an image for a minute after what showed it
  went, up to three times the window's pixels, 16 to 48 MB (`budgetFor`); past
  either, it keeps a weak pointer, and what shows the image keeps the
  image. An image that couldn't load tries
  again after 1 to 2 seconds, then less often, up to every 2 minutes, and
  at once when another of its host loads; one whose address gives no image
  waits half an hour. Both windows, the accent, Terminal's tint and the
  system's media controls read the images through `artwork.Store`
  (`internal/artwork`), which downloads each once, keeps it on disk as it
  came, up to 256 MB, and logs a host's failures at most once a minute,
  without the addresses.
- **Themes** give their tokens: colours, fonts, radius (`theme.go`), and
  the accent follows the artwork of what plays. A colour file's colours
  replace the theme's, kept readable (`colorfile.go`). The layout design
  the user chose, Blend, Expressive, Crate or Tiles, sets the shapes, the
  density and the styles of the parts in whatever theme (`layout.go`).
  The windows draw the effects of the built-in themes, as their options
  say (`effects.go`): Mix's textures, Aurora's drifting lights and frosted
  dialogs, Sakura's petals, Terminal's scanlines, glow and phosphor
  artwork. The Material themes make their colours of a seed in HCT
  (`material.go`, `internal/hct`, a port of Material Color Utilities),
  unless a colour file gives them.
- **High contrast** (`strongcontrast.go`): `worn` resolves the setting
  Contrast, which can follow the system (`mygo.Theme.Preferences`), before
  `newLook` makes the look, whose `strong` says it has the high contrast
  form. `palette.strengthen` moves the theme's colours until every ink reads
  at 7:1 on every surface, `strengthenLayout` lays out the Glass layout with
  solid panes, and `wholeGround` and `nowGroundPaint` paint nothing. What
  draws a border takes its width from `look.line`, and what floats without
  one gets it from `look.outlined`, or `look.fieldEdge`, which rings a text
  field inside its edge as well. The full-screen lyrics are black in every
  theme, so their controls are ringed in their own ink (`stageRing`). A change
  of the system's setting comes by `mygo.Theme.OnUpdated`, which phones send
  for others of their settings only.
- **The now playing ground** (`nowground.go`), in every theme: on the now
  playing page, `groundPaint` paints the ground of the cover the settings
  choose for the layout (`LayoutGround`: the Glass layout has one of its own)
  in place of the theme's, and the player bar takes it too while
  `groundUnderBar` asks, clipped from the window's ground as `groundOn`
  clips. The cover's colour, the one the accent follows (`artColor`), is
  toned as Greenroom's and Glasshouse's are, then `groundReadable` moves it
  toward the theme's ground until the text and the muted text read at
  4.5:1; the blurred cover is the art cache's 96-pixel blur
  (`artworks.blurredOn`), each pixel so moved once as it loads
  (`readableGround`), stretched by `ImageRegion`. A new cover fades in over
  `tintFade`, in frames that only paint (`tint.follow`, `blurFade`). The
  lights are one `groundLights` bitmap of their colours, as Aurora's
  (#325); the drifting ones move it a step every `auroraFrame`, and hold
  still under Reduce Motion.
- **The glass** of the Glass layout (`glass.go`, #1479, #1716). Its panes,
  the player bar and what opens over the window (`menuFace`, `pane`), are a
  `lens`: MyGo's `glass.Effect`, which blurs what is under the pane, bends
  it along the edge and lights the rim. The lens brings every colour under it
  between two lights, `low` and `high`, that `lensOf` narrows for each theme
  until the text and the muted text read at 4.5:1 over all of them. The other
  surfaces lie on the ground, which is soft already: they are clear sheets
  that blur nothing, as light as `glassFill` finds that text reads on over
  the lightest ground (`glassGround`), and the accent, the errors' colour and
  the services' marks come nearer the text as far as they must
  (`TestGlassReadsOnAnyCover`, `TestGlassLensReads`). Without a GPU and on
  phones a pane is its tint, nearly solid, and with Reduce transparency or
  while `saving` it is solid.
- **The see-through sidebar** (`seethrough.go`). The Glass layout asks the
  system for a material behind the main window (`windowMaterial`), as the
  window opens and as the layout changes (`setLook`): Acrylic on Windows,
  where only a window made with one can show it, and the sidebar's on macOS.
  While
  `Context.Vibrancy` says that it shows, `seeThrough` is true, the ground and
  the moving cover paint `beside` the rail alone, and the player bar starts
  beside it (`railSide`). Where it doesn't, or a picture of the user's own
  lies behind the whole window, the rail is a sheet over the ground.
- **The typeface** (`typeface.go`): the text's and the titles' families
  in Settings replace the theme's, or MixMusic's own on phones, tablets
  and TVs (`themeFaces`), in `newLook` (`chosenFace`), where the
  computer has them; the layouts' weights stay. The lyrics have a family
  of their own (`look.lyrics`): `lyricsFace` gives it, or the text's, and
  `lyricStyle` a style of the full-screen lyrics set in it, whose weight
  and size stay. A font file the user adds
  is read and copied into the data folder's `fonts` by
  `System.AddFont` (`internal/app/fonts.go`), which reads its family from
  its name table (`golang.org/x/image/font/sfnt`), and registered with
  `ui.RegisterFont` under that family; the files there register as the
  shell starts (`registerUserFonts`), after MixMusic's own faces, whose
  families they leave alone.
- **The wavy progress bar** (`wavy.go`), while Settings asks for it, is a
  `SliderBase` drawn as the theme draws its sliders, but for the played
  part: a wave whose points its `Draw` works out from `p.Now()`, so that
  it moves in frames that only paint, at 30 a second. How high it rises
  is an `Animate` of whether the track plays, which eases it flat as it
  pauses, and goes at once under Reduce Motion, where the wave holds
  still. Flat, it is the theme's slider to the pixel, which
  `TestWavyProgress` checks.
- **The effects on battery** (`battery.go`, `internal/app/power.go`,
  #675). MyGo has no event for a change of power, so the app reads
  `mygo.Power.IsOnBattery()` as it starts, on waking and every 30 seconds
  (`watchPower`, `CheckPower`), keeps it in `App.onBattery`, and tells the
  windows with `notify` when it changes: they read the settings again and
  repaint, with no restart. `Options.OnBattery` stands in for the system,
  as tests set it. A computer without a battery, or whose system doesn't
  tell, reads as plugged in. The shell's `saving` is that and Settings'
  `LighterOnBattery`; `still` is `saving` or Reduce Motion, and takes the
  place of Reduce Motion where an effect moves on its own: the grounds
  (`groundPaint`, `nowGroundPaint`, `tint.follow`, `burstAt`), the wavy
  bars, the notch's bars, the words' fill, the break's dots, the video, the
  clip and the GIF, and the sleeve's card in the rail. What moves only as
  touched asks `Preferences().ReduceMotion` alone, and the visualizer's
  hiding too. `frosted` paints the theme's solid surface in place of the
  glass while `saving`, and `animate` asks for frames at 15 a second at
  most (`batteryFrames`) for the visualizer and the plugins' canvases.
  A page on which nothing moves asks for no frames, which
  `TestStillPagesRest` checks. While the full-screen lyrics cover the
  window, its parts and a phone's now playing sheet have an opacity of 0
  (`restsUnderStage`), which MyGo doesn't paint, so no drawing in them asks
  for any either; a music video plays on, unseen. The
  visualizer listens 4 times a second while it hears nothing
  (`visualizerRest`) (#1481).
- **Lyrics** light the line sung now, and its words as they are sung when
  they have times (`lyricswords.go`); in Latin letters made on the
  computer, under the line or in its place, each word's romanization
  lights at its word's times (`lyricsromanize.go`, `sungTextWith`), and so
  does each word's romaji (`timedRomaji`, of `romaji.Lines.Words`), where
  Unison's, which has no words, lights whole, as below.
  Lines of TTML synced word by word
  keep their words' times (`lyrics.Line.Words`): each span with a begin
  time is a word, or a syllable, and a line with sung text outside of them
  has none. The line's text element is clear, and its Draw paints the
  glyphs of a layout of its own, the same, cut where the song is, the part
  sung in the accent. The song's time moves on from the position the
  player last told, at the track's speed, for 1.5 s at most, so the words
  fill in frames that only paint again. How far a word is lit, how high a
  letter rises and how a held note grows and glows are pure functions of
  the song's time in `internal/wordlight`, so a seek or a late frame needs
  nothing of its own. On a GPU, `lyricsletters.go` cuts the layout in
  letters, by glyph clusters, and paints each where its pose puts it;
  under Reduce Motion, and without a GPU, the line's glyphs stay where they
  are (`sungLayout.paint`). Either way the light's soft edge is a few clips
  (`stretches`) of the same glyphs, each a little less lit, not a shader:
  MyGo draws most frames that hold a shader's fill whole, which took about
  twice the GPU. Saving the battery lights each word whole as it starts.
  Lines shown in Unison's Latin letters in their place light whole.
- **The lyrics' look** (`lyricslook.go`, #604) is Settings' (`Lyrics`'s
  `LyricsTextSize`, `LyricsFont`, `LyricsAlign`, `LyricsSpacing`,
  `LyricsOthers` and `LyricsDuets`, in rows of `settings_lyricslook.go`,
  with `LyricsQuality`, the switch of the quality's badge in the full-screen
  and the floating lyrics).
  `lyricsWith` scales the text of the panel's and the page's lines, and the
  mini player's, by the size, and the room around each line by the spacing;
  the stage keeps its own size and takes the spacing too. Each line lines
  up on the side `lineSide` gives: its singer's, in a duet that tells them
  (`lyrics.Lyrics.Singers`, `duetSide`: the first on the start side, the
  second on the end side, a group in the middle), else Settings', which a
  line that reads right to left in a view that reads left to right
  mirrors (`alignedSide`). Its text takes the side (`TextAlign`), and so
  does the layout of its words lit as they're sung (`sungLook.align`),
  which would else drift from the clear text it paints over. Other lines
  draws the lines away from the line sung as `lineLook.draw` says, by
  their distance (`othersAt`): faded and scaled, or blurred and kept in
  the layer they blurred (`Cache`), moved there with `Animate`, and drawn
  whole while the system asks for less motion, the find box holds words,
  lines are chosen to share, or the user reads; in the phone's sheet, the
  line sung stands out by its size as it did (`rankAt`, #1057). All the
  views but the stage, whose lines ripple (`lyricsripple.go`), glide to the
  line sung from a line within four (`glides`, `glideTo`), and jump from
  further, at first, and while the system asks for less motion. A break in the singing (`lyricsbreaks.go`)
  is a gap of more than 4 s between the end of a line's words, the last of
  their ends, and the next line, or before the first: `breakNow` tells it
  in the frame, and asks to be built again as it starts, a second after
  the words end; the line sung goes out, but on the stage, where the ball
  waits on it, and `breakDots` fill under it, or over the first line, in
  8 steps each, in frames that only paint. Background vocals
  (`lyricsvocals.go`) show under their line in a row of their own:
  `leadOf` takes the line's text and words without them (`Line.Lead`),
  where it shows its own words, and `vocalRow` lights theirs. The mini
  player, the notch player and the cards keep them in the line.
- **The lyrics' time** (`lyricsoffset.go`, #610) is the song's, moved by
  the timing of the track's lyrics (`Catalog.LyricsOffset`, kept by
  `internal/app`'s `lyricsoffset.go` in `lyrics-offsets/`, for the lyrics
  of one source) and by Settings' `LyricsOffset`, a delay of the output
  that grows with the speed: `lyricsShift`. Every view of the line sung
  now (the panel, the page, the stage, the mini player and the notch)
  takes it from `lyricsAt`, which adds `lyricsLead`, and the words lit
  from `sungOptions.shift`, which moves the song's clock and not the
  lines, so that the romanization's and translation's keys stay. A line
  clicked seeks to its time less the shift (`seekLine`). The timing
  above the lyrics (`songTiming`) sits in `lyricsSwitches`, beside synced
  and plain text, without a label, so that the choices above the lyrics
  keep to one line on the now playing page; its field shows words
  without the focus and milliseconds with it (`timingField`).
- **The full-screen lyrics** (`lyricsstage.go`) are a `DialogBase` whose
  panel fills the window, so that no click falls on its backdrop, and that
  shows the lyrics of the panel and of the now playing page, which
  `lyricsWith` builds for `lyricsOptions{stage: &style}`: the same fetch,
  states, translation and romanization (`lyricsChoicesWith` with `quiet`,
  which draws no switches) and scroll (`lyricsState.stage`), each line
  drawn by `stageLine` in the style of `lyricsstyles.go`, a table that
  `settings.LyricStyles` and a test keep the same, then those of the themes
  installed whose `theme.json` has a `lyrics` part (`lyricsthemes.go`,
  #1626): Spotlight with what the part sets, kept in its bounds, named
  `theme:<id>` in the settings. Their ink is white, not the app's theme's, but
  in a theme's style, which may set the inks sung, those of each voice of a
  duet (`lineVoice`) and the unsung one, each read on its ground at 4.5:1,
  which darkens as far as they need (`addons.Ground`), over the track's cover
  (`stageGround`), read at 96 pixels
  through `artworks.blurred`, which blurs it once as it loads, then
  stretched over the window by `paintStageGround` under a dark layer of the
  style's scrim and a gradient darkening the foot, so no blur of the window
  is drawn in a frame. A clear style (`lyricStyle.clear`, Glass) has next
  to no scrim: the cover is baked with its light parts darkened as far as
  the ink needs (`inks`), and the buttons lie on glass (`stageGlass`).
  Without a cover, the accent at 40% stands in. Covers in the windows are
  fetched at the window's device pixels, its size in DIPs times the
  display's scale (`artAt`, `artPixels`), so they are sharp on Retina and
  other high-density screens, and fetched again when the window moves to a
  display of another scale (`notePixels`). A line away from the one sung
  shrinks (`Scale`), fades (`Opacity`) and blurs (`Blur`) by its distance
  (`lyricStyle.depthAt`). It is kept as it shows (`Cache`), around the
  element that blurs: on one element, the two keep the line sharp, and the
  GPU blurs it again for each frame the line sung asks for. All three move
  with `Animate`. On phones, and where the painter has no GPU
  (`stageState.seeGPU`), no line blurs. The list's padding leaves its own
  view a strip at 37% of the column (`stageRoom`), where it puts the line
  sung, and it makes enough rows past the strip on each side to fill the
  window (`stageRows`). As the song goes on to a line within four of the
  one before, the list scrolls there at once, and each row, by a
  `LivePose`, is painted from where it was and goes to its place on a
  spring (`stageRipple`, `lyricsripple.go`): `internal/ripple` has the
  spring, a pure function of the time since the move, and how much later
  each line starts, and adds up the moves under way, so one that cuts into
  another keeps the speed. The rows move by whole pixels, so a line kept
  moves as it is. Nothing is made again or laid out in the frames between.
  From further, at first, under Reduce Motion, and when a style or a size
  changes the height of the lines (`stageLook`), the list jumps
  (`ScrollTo`), as the panel's does. A mask fades the column out at its top
  and foot (`stageEdges`). A line is built by `stageLineView`
  (`lyricsstageline.go`), which takes a scale, so that the preview in
  Settings (`lyricspreview.go`) draws the same lines, small, on a made-up
  song's clock (`sungOptions.state`, rebuilt every 250 ms while it shows).
  The style, the size of the text (`Lyrics.LyricsSize`) and the ball
  (`Lyrics.LyricsBall`) are Settings' alone: the stage has no keys of its
  own. Its glow is the shadow of the glyphs that are lit, alone, under the
  line's text (`sungGlow`, `lyricsletters.go`), and a text shadow on a line
  without words' times. The ball is not painted by the line it is on: a
  line blurs and fades as it becomes the line sung, which is when the ball
  lands on it, and the list clips what flies past its edges. The line's
  `Draw` only tells a rig (`ballRig`, `lyricsballrig.go`) where the words
  lie (`sungLayout.spots`: the middle of each word, at the top of its
  letters over the row's baseline, `glyphRise`), in the window's DIPs from
  `Element.Bounds`, and where and when the first word of the next line
  lands; one overlay over the lyrics (`ballOverlay`, absolute and
  `PassThrough`) paints the ball from it. `ballPlan.pose` (`lyricsball.go`)
  is a pure function of the song's time and the plan: the ball rests on a
  word, hops to the next in the last 460 ms before it starts, squashes and
  rings as it lands, and, from the last word, flies to the next line along
  the legs of a motion (`lyricsballmotion.go`: hop, boomerang, loop, dive
  and ricochet, or the mix, which takes them in turn by the line's place
  among those whose least time fits the pause; `Lyrics.LyricsBallMotion`).
  The trail is the poses a moment before. The rig keeps the plan of the
  line before for as long as its flight lasts, moved by how far the lyrics
  glided, as the next line is sung 250 ms early (`lyricsLead`). The overlay
  asks for its frames itself (`ballRig.wakeIn`), as a frame that only
  paints again runs the drawings that asked for it. While the ball is on
  and the lyrics have words timed, every line keeps room above it for the
  ball, so that the lines don't change height as the song goes on; the ball
  switch is in `stageLook`, so that the line sung is centered again when it
  changes. In a window taller than it is wide, or narrower than a phone's,
  the cover is over the lyrics (`stageUpright`, #1483), with the title and,
  but on a phone, the player's buttons beside it. Else, the cover and its
  player are at the left (`stageplayer.go`, #1730): the names, a line that
  seeks, which shares what a press does with the player bar's (`seekBar`,
  `holdBar`) and its marks (`paintMarks`), and the buttons, sized by the
  window's height (`stageCoverSize`). At the right are the covers of the
  queue's next entries, but in a clear style (`lyricsstageside.go`, the
  entries of `s.st.Queue` after `s.st.Index`, played with `PlayAt` by their
  place in the whole queue), whose strip keeps its width when it is empty,
  so that the lyrics don't wrap anew as the queue runs out. The panel runs
  the window's shortcuts itself, `c.Shortcut` being false behind a dialog.
  It is built before the command palette, which therefore shows over it.
- **Full screen** (`fullscreen.go`, #605) is the main window's
  (`Window.SetFullScreen`): View's command "Full screen, or leave it"
  (`view.fullScreen`, F11, `Ctrl+Mod+F` on macOS and an iPad, where F11
  shows the desktop) asks for it once the frame is built (`s.update`), and
  the shell follows the window's own events (`OnEnterFullScreen`,
  `OnLeaveFullScreen`) in `fullScreen.on`, so that leaving by any way is
  seen. macOS's View menu has items of MixMusic's own in place of MyGo's
  full-screen role, which kept ⌃⌘F for itself: they have no keys, so that a
  key changed in Settings › Shortcuts reaches the window, and Enter Full
  Screen becomes Exit Full Screen as the events tell. On Windows and
  Linux, Escape leaves (`fullScreenEscape`), registered after the bar of
  the tracks selected, whose Escape, as a dialog's or a menu's, comes
  first. The window's state keeps full screen (`WindowOptions.StateKey`),
  through a store of MixMusic's own (`windowstates.go`,
  `App.SetWindowStateStore`), the same window-state.json, which saves the
  main window out of full screen while its full-screen player shows
  (`fullPlayerShows`): quit from the player, MixMusic starts windowed.
- **The full-screen player** (`fullplayer.go`, #605) is built by the
  window's view in place of `computerShell`, so that the rail, the top
  bar, the side panel and the player bar aren't built while it shows; the
  toasts, the palette and the dialogs are built after it, and show over
  it. Opening it asks for full screen where the window isn't in it
  (`fullPlayer.asked`), and closing it leaves what it asked for; the
  window leaving full screen closes it (`fullPlayerLeft`), but for a leave
  the player asked for as it closed, which a player opened since doesn't
  see. Where the system refuses, it fills the window. It closes too as
  the page under it changes (a link of it), and as nothing plays. Its
  parts reuse the now playing page's: `sleeve` for the cover, its moving
  cover or its album's clip, `videoSleeveIn` for the picture of a music
  video, whose stream `videoPixels` picks for the whole display
  (`videoAsk.full`, `fullRoom`, `fullScreenDisplay`), as the larger view
  picks for its own largest frame, `transport`, `progress`,
  `videoViewButtons` and `volumeControl`; its column is `lyricsWith` for
  `lyricsOptions{full: true}` (`lyricsState.full`, quiet, at the size of
  `fullLyricsSize`: 36, 40 or 48 points by the window's width, moved by
  `Lyrics.FullPlayerLyricsMove`) or `queueEntries`. The ground is the now
  playing page's (`groundPaint`), whose drifting moves only while music
  plays (`groundMoves`). The player's box takes the focus (`AutoFocus`,
  and a click on what is nothing to press), so that `ObserveInput` sees
  keys and presses, and `PointerPosition`, which asks for a frame as the
  pointer moves, sees moves; after `fullIdle` of neither while music
  plays, the controls `Animate` to `fullDim`, and a box over the whole
  player (`fullHidePointer`) takes the pointer away, over the buttons and
  the picture too, whose cursors would win, and wakes the controls at the
  wheel. A control with the focus from a key (`held`) keeps them. Over a
  picture that fills the screen, the names and the controls lie on a band
  of the ground at its foot, and the lyrics on the video rise above them
  (`fullPlayer.lift`). The display stays awake (`Power.KeepAwake`, through
  `keepDisplayAwake`, which tests replace) while it shows, music plays
  and the window shows (`Context.WindowHidden`). Phones leave it out
  (`computerCommands`): their window and now playing sheet fill the
  screen.
- **The mini player's volume** (`minivolume.go`) is a button that mutes,
  and the player bar's slider above it, in a popover that shows while the
  pointer is over either, a drag holds it or the keyboard's focus is on
  either, and for 0.4 s after. The wheel over it, as over the player
  bar's volume, steps the volume (`wheelVolume`, `volume.go`). Escape
  gives the focus back to the button itself: MyGo gives an overlay's
  focus back to what had it as the overlay opened, which it may take
  from a tip that showed in its place before. `miniRoom` keeps the
  button's room beside the artwork.
- **The mini player's panel** (`minipanel.go`, `miniwindow.go`) shows
  the queue, the lyrics, the output devices or the details of the latest
  track that couldn't play, one at a time, which `settings.MiniPanel`
  keeps for the next start, but the error's. The window grows for it by
  `miniPanelHeight`: as a panel opens, after the frame (`miniWindow.later`,
  `App.WhenReady` in the app), the window's content and the work area of
  its display (`Screen.DisplayMatching`) choose the side, below unless
  there's more room above, and frames move the window a step at a time
  for 200 ms (`moveMini`), at once under Reduce Motion, the player keeping
  its height and place while the panel takes the rest. The window's
  limits lift while it moves and hold the panel's height once it's open;
  closing shrinks it back, and closing the window with the panel open
  takes it out at once (`compactMini`), so that the window's state keeps
  the player's size. Tests fake the window and the screen (`fakeMini`).
  The panel builds after the player for Tab, and `Reverse` puts it above.
  The queue is a `ui.List` of the entries from the one playing, whose
  menus are the main window's: a page one goes to opens in the main
  window (`miniPages`), and the dialogs they open, as Track info, show
  in the mini player. The lyrics show the line sung now with
  `lyricsTextWith`, at the lyrics' size, side and spacing.
  The error's button shows for a failure newer than the latest when the
  mini player opened, or when its panel last closed. The transport row
  (`minirow.go`) fits its buttons in the room the artwork leaves
  (`miniRowOf`), its gaps growing with it; where a button doesn't fit,
  the mini player's menu holds it. The progress along the foot is a
  `SliderBase` drawn as a 2 DIP line at rest (`miniseek.go`).
- **The mini player's shapes** (`minishape.go`, `ministrip.go`,
  `minicard.go`) are a strip, a bar and a card, which `settings.MiniShape`
  keeps. A shape is a size: `miniShapeOf` tells the shape of a player's
  size, at 100%, by the height of the player's part of the window, never
  the panel's, `miniFits` whether a size fits a shape (the borders of
  Windows' frameless window take 16 by 8 DIPs of the least), and
  `miniSnap` the nearest size of a shape. The window's own limits are the
  strip's least and no largest height, so that a drag of its edge reaches
  every shape. While it is dragged, `miniShape` lays the player out in the
  shape its size is, and once the size has stayed the same 300 ms
  (`settleMini`) the window snaps to that shape, which the settings keep;
  with a panel open, only the width snaps and the shape stays. A shape
  picked from the menu, the palette or Settings is taken on by the next
  frame (`followMiniShape`, `reshapeMini`): the window keeps its place and
  takes the size that shape was given last. `miniplaces.go` keeps those
  sizes, at 100%, as `mini-strip`, `mini-bar` and `mini-card` in the
  windows' states beside the window's own `mini`, through
  `windowStates`, so that a change of the zoom leaves them right; the
  window's state itself is what it was before, its place and its size in
  the shape it closed in, and a size that doesn't fit the shape is
  `fitShape`'s nearest. The bar's picture is `miniPicture`, which the
  card's cover shares and which shows the artwork, or the picture of the
  music video that plays (below). The card fetches the lyrics of the track with
  the key the Lyrics panel uses and lights the line with
  `lyricsTextWith`. A phone has no mini player and none of this: the
  setting's row and the palette's commands are left out where
  `hasMini()` is false.
- **The mini player's video** (`minivideo.go`, `video.go`) is off at first
  (`miniVideo`). The mini player's shell is told apart by its window
  (`isMini`): with `miniVideo` and the music videos' own setting on,
  `videoTrack` gives it the picture, while the main window, with the mini
  player open, gets none. `miniPicture` then lays `videoSleeveIn` in the
  cover, in a black box, letterboxed, with no line sung over it (the card
  has its own); each frame ends with `followVideo`, which has the page
  play the picture as the main window's frames do, and which, as the
  picture shows again, gives the stream scheme this window's page
  (`App.SetVideoPage`): `internal/app/video.go` serves one page, and a
  window's closing releases its page only while it is still the app's
  (`ReleaseVideoPage`), so that the main window's web view, which lives a
  minute past its last picture, doesn't take the mini player's away.
  The Video button, the mini player's menu or `miniVideoWindow` in the
  settings (`toggleMiniVideo`) turn the window into the video window, a
  mode beside the shapes, kept as `miniVideoWindow`: `followMiniVideo`
  compares it with the window's mode (`miniState.video`) each frame, and
  `switchMiniVideo` places the window once the frame is drawn, from the
  place the other mode kept. `miniplaces.go` keeps those places, the
  player's as `mini-place` and the video window's as `mini-video` in the
  windows' states, sizes at 100%, beside the window's own `mini`, which is
  the mode it closed in; so a window opens in its mode with its own size
  (`miniVideoSize` for its default and least, `fitMiniVideo` for a change
  of zoom). The video window has no shape and no panel: `miniVideoWindow`
  lays the picture, or the cover whole, across the window, with the
  controls in a layer over it that fades in while the pointer is over the
  window or a control has the focus (`root.Hovered`, `FocusWithin`), which
  nothing but the buttons takes the pointer from, as the web view takes
  the pointer where nothing painted over it does. Its stream is picked for
  a frame of `videoWindowFrame`, whatever the window's size.
- **Deep links** and second launches open their pages in the main window
  (`App.OnNavigate`).
