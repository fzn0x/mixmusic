# Explicit content

Hide explicit content, in Settings › Playback › Explicit content
(`hideExplicit`, #427), keeps the songs, videos and albums marked explicit
out of the lists the services make, and from playing. The user's own lists
keep them, dimmed.

- **One filter** (`internal/media/hide.go`, #650). What the settings hide
  is a `media.Filter` of reasons, each a `media.Reason` telling what it
  hides of tracks, albums and playlists, and its name: `HideExplicit`,
  `HideMusicVideos` (YouTube Music's music videos, official or uploaded:
  `Track.HiddenVideo`) and `HideShortsPlaylists` (its playlists of Shorts,
  whose ID starts with "SS": `Playlist.Shorts`). `settings.Playback.Hiding`
  makes the filter of the three switches, once for each choice of them;
  `App.hidden` is the app's, where a reason of the app's own plugs in, as
  blocked artists (#649) do. The labels of AI (#648) are one: `HideMadeWithAI`,
  made by `Catalog.MadeWithAI` from the label cache (`internal/app/labels.go`,
  `LabeledBefore`) and added by the windows' `shell.filter` alone, while
  Skip songs made with AI is on, so radios, assistants and plugins don't use
  it: the player passes over the songs of a radio itself. It asks YouTube
  nothing, so a song whose label isn't known shows; it hides a YouTube Music
  song found labeled as of when the page loaded (`aiView`: the time moves
  when the page changes, a refresh or a search starts), so a label learned
  meanwhile moves no row. The user's own lists, the library, an album's page
  and the queue keep the songs, dimmed, with "made with AI" (`hiddenNote`). Every list below
  goes through it, and `Catalog.Hidden` gives it to the plugins, whose
  reads of a search, an album, an artist and a playlist leave out what it
  hides (`internal/plugins/natives.go`). `WithoutExplicit` and its kin are
  the filter of explicit content alone.
- **Blocked artists** (#649) are one more reason, made of the library's
  blocklist (`media.Blocklist`, `internal/media/blocked.go`; kept in
  `library.json` as `blockedArtists`, `internal/library/blocked.go`):
  `Filter.Blocking` plugs it in, in `App.hidden` and the window's filter
  (`blockartist.go`), so every list above and the radios leave the artist
  out, and the shelves leave out their tile too (`Reason.Artist`). A
  credit matches by ID within a source and by folded name across sources
  or without an ID (`media.SameArtist`); placeholders never match.
  The player passes over their entries as `SkipBlocked`, whatever
  `skipDisliked` says, through `Services.Skip`; `Player.BlocksChanged`
  marks the queue again at once, clearing `Chosen` and moving on from the
  current entry as a dislike does. A song picked by hand later plays.
- **Music videos** differ from explicit songs in the player alone: the
  queue passes over them as `SkipMusicVideo` (`internal/player/videos.go`),
  as over a disliked song, and one the user chooses plays. Turning the
  setting on marks the queue again (`reflag`), and the current entry plays
  to its end. The user's own lists mark them "music video" (`hiddenNote`),
  and the queue "· music video".

- **What's explicit** (`internal/media/explicit.go`). `Track.Explicit`
  comes from Spotify's tracks, YouTube Music's badge on its rows and cards
  (`isExplicit`), and the content advisory of a file's tags:
  `internal/tags` reads MP4's `rtng` item, and `ITUNESADVISORY` or
  `EXPLICIT` as an ID3v2 TXXX frame, a Vorbis comment or an MP4 item
  (`advisory.go`), and `internal/localfiles` keeps it in `Entry.Explicit`;
  the index's version 3 reads every file again for it. `ExplicitSong`
  leaves podcasts' episodes out, which the setting leaves alone.
  `ExplicitAlbum` is an album its service badges, or whose title marks it
  explicit; `ExplicitVersions` tells, of an album's versions, the
  explicit ones as `versionRatings` does. `WithoutExplicit` and its kin
  give a list, a search's results or an artist's page without them, the
  list itself when it holds none.
- **The lists** (`explicit.go`, in the root package). One filter for each
  kind of list, where the pages read it, while a reason is on, so that
  turning it on or off shows at once, without asking the services again:
  `shownResults` for a search, `shownItems` for what the search box
  suggests and `shownShelf` in `itemShelf`, which Home, Explore, the moods
  and the now playing page's shelves go through, `shownArtist` for an
  artist's page, and `shownPlaylist` for a playlist that isn't the user's
  own (not a mix, nor one they may edit), kept in the loads beside the
  page's so that its track tools' view stays. Home's tile of what played
  last, the new releases and the songs suggested for a playlist check
  each with `hides` and `hidesAlbum`. An album's page leaves the explicit
  versions out of its switch, and its tile out of its count
  (`shownVersions`); `PrefersClean` has its tile and its page open the
  clean version. Rows of a track the setting hides, in the user's own
  lists, the library and on an album's page, are dimmed, with their "e"
  and "hidden by your settings" under their title (`explicitMark`,
  `artistLine`), and so are the entries of the queue (`queueTitle`).
- **Radios** (`internal/app/catalog.go`). `Catalog.Radio`, which autoplay,
  Start radio and the plugins' radios read, leaves out what the filter
  hides, as it leaves out disliked songs. So do an artist's songs played
  (`songsKept`) and what the assistants find.
- **The player** (`internal/player/explicit.go`). An entry of a track the
  setting hides is passed over as `SkipExplicit`, from the moment it's
  made (`skipOf`), and unlike the other reasons, the user choosing it
  doesn't lift it (`keptSkip`): a move passes over it without a notice,
  and `playAt`, `playTracks` and `PlayWithRadio` refuse it with a notice
  that says why (`refuses`), leaving the queue as it was. `PlayAll` of
  explicit songs alone tells so (`explicitPassedOver`). Turning the
  setting on marks the queue again (`hideChanged`), and moves on from the
  current entry when it's one of them, as a dislike does.
