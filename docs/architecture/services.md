# The services

- **`internal/media`** defines what every service shares: tracks, albums,
  artists, playlists, shelves. IDs carry their service: `yt:<video id>`,
  `sp:<track id>`, `mx:<mix id>`. The services give a playlist with its
  first page of tracks, and `More`, the token of the next;
  `Playlist.ReadOn` reads on a page at a time, asks again after 1, 2 and
  4 seconds for a page that fails, and stops at `MaxTracks`, 20,000, past
  which the playlist is `Cut`. `Catalog.Playlist` reads one whole, for
  what takes all of it, as a download or a plugin. A service that leaves
  items out of a page, as Spotify's local files, tells how many by kind
  in `Playlist.Unplayable` (`ReadOnCounting` adds the pages up), and
  `playlistgap.go` shows them under the header with how many each setting
  hides, by its name, for a playlist of any service.
- **All of an artist's songs** (#543). YouTube Music lists them in a
  playlist, which the title of an artist's Top songs and its Show all
  open as a `VL…` browse ID of a playlist page (`songsList`):
  `media.Artist.SongsID` keeps it. The playlist reads whole without the
  link's params, with which YouTube answers not found; live, in November
  2026, it held at most 150 songs. `youtube.Client.SongList` reads it a
  page at a time, each tried again on `media.PageWaits`, and gives `each`
  the new songs of each page, a song the list holds twice once; a page
  past the first that still fails returns what came with a
  `media.ShortList`. `ArtistSongs` finds the list from the artist's ID
  first, in the shape of Spotify's, and `Catalog.YouTubeArtistSongs`
  routes to it. `Catalog.PlayArtist` (`internal/app/artistplay.go`)
  plays the first songs that come into a `player.List` and adds the rest
  as they come, none the settings hide, until the queue no longer holds
  the list. A read that came in part tells how many songs came. An
  artist without a list, or whose list's first page failed, plays their
  top songs: for an artist of the music on this computer, all of theirs.
  An artist's tile and its menu read the artist first (`Catalog.PlayArtistID`),
  then play as the page does; the assistants' `play_result` reads the songs
  whole (`Catalog.AllSongs`) and plays or queues them like an album.
- **`internal/youtube`** reads YouTube Music through the API its website uses:
  search, suggestions (searches, then songs, albums, artists and
  playlists), the home and explore pages, charts, moods and genres, albums,
  artists, playlists, related tracks, radios and plain lyrics. A page of
  a list that has more ends in an item with the token of the next: a
  playlist sorted by Top voted wraps it in a `commandExecutorCommand`,
  beside a command that refreshes the votes, and `continuationToken`
  reads either (#626). An
  album's page may have the music video of each song in its place, with
  the song's length: the song credits in the row's menu (`MPTC` and the
  song's video ID) name the song, which `Album` takes, and `Videos` has
  what it replaced; an album downloaded with those keeps them
  (`Snapshot.AlbumTracks`, #1833). A row elsewhere keeps the song its
  credits name on the video (`Track.SongID`), which `SongOf` looks up as
  the player asks for the song of an official video (`player.Songs`,
  #1836), or it searches the songs for the video's title
  (`MatchSong`). Below a
  playlist the user owns, YouTube Music suggests songs to add, five at a
  time: the playlist's `Suggest` is the token of the first, and each
  answer has the token of a refresh, for the next (`PlaylistSuggestions`).
  Signed in with the cookies of the user's session, which it signs its
  requests with as the website does, it reads and changes their library:
  liked songs, playlists, albums, subscriptions, likes, dislikes and
  saves, songs saved to the library apart from likes, by the feedback
  tokens of their menus in the queue of their "next", and it deletes the playlists the user made, which it tells from
  those they saved by the menus YouTube sends with them. The lists of
  the library, its playlists, albums, artists, songs and podcasts, are
  read a page at a time by their continuation tokens, up to 1,000 pages
  (`libraryList`, `maxLibraryPages`); a page past the first that fails
  is tried again on `media.PageWaits` (`media.TryPage`), and each item
  comes once, by its ID. A list that stops short, at a page that still
  fails, at a token that names a page read before, or at the bound
  (`Cut`), comes with what was read and a `media.ShortList` with no
  `Total`, as YouTube Music counts none of these lists; `shortlist.go`
  shows it as "Showing the first 1,200 songs", with Try again. The app
  gives these lists 20 minutes to come rather than fetch's minute
  (`wholeList`), and while Songs in your library isn't whole, a song's
  menu asks `SongSaved` of the song as it opens (`savedApart`). Each page
  read goes to the window as it comes: `libraryList` hands what it has
  read to the func a context holds (`media.WithPartial`, `media.Partial`),
  `fetchAs` sets it for these lists, and the window shows `loaded.part`
  (`loaded.shown`) with "Loading more…" under it while `coming` is set.
  What needs the whole list reads it without that func, or waits for
  `done`: new releases (`followedArtists`) and `savedApart`. An add of a
  video the playlist holds already YouTube refuses, offering in its
  answer the same add with its check skipped (`DEDUPE_OPTION_SKIP`):
  that, not the answer's words, which are in the account's language,
  tells it from other refusals (`ErrAlreadyInPlaylist`), and
  `AddToPlaylistAnyway` sends it. Collaboration on a playlist of the
  user's goes through the same `browse/edit_playlist`: an action that
  (`Library.Retitle`). The live runs of these writes are not recorded.
  turns it on answers with an invite link (`InviteCollaborators`),
  another closes the playlist to contributions (`StopCollaboration`), and
  a private playlist, which collaborators can't open, is made unlisted
  first (`SetPlaylistPrivacy`). YouTube refuses the invite with 400
  ("Precondition check failed") until that change reaches it, 18 s in a
  live run, so `InviteCollaboratorsOnceUnlisted` asks again every 3 s for
  up to 45 s.
  The name and the description of a playlist of the user's are two more
  actions of the same edit, `ACTION_SET_PLAYLIST_NAME` and
  `ACTION_SET_PLAYLIST_DESCRIPTION`, sent together in one
  (`EditPlaylistDetails`, #920): YouTube refuses both or neither. Spotify's
  are Change Playlist Details, `PUT /playlists/{id}`, with the fields
  that change (`ChangePlaylistDetails`); Spotify's apps delete a playlist
  by unfollowing it, which `FollowPlaylist` does. A rename also names the
  marks of the playlist (pin, folder, tags) in `library.json`
  (`Library.Retitle`). The live runs of these writes are not recorded.
  A playlist page's header tells who may
  open a playlist of the user's, in its tools, and whether its avatars
  are its collaborators', by the panel they open: `Mine`, `Privacy` and
  `Collaborative` of `media.Playlist`. A collaborator's page has none of
  the owner's tools, as anyone's, and their library tells a playlist they
  joined from one they saved by nothing: `PlaylistsToAddTo`, the
  playlists YouTube Music offers to save Liked Music to
  (`playlist/get_add_to_playlist`), holds those they collaborate on, so
  the app marks them `Editable` and `Collaborative`. A collaborator adds,
  moves any track, and takes out the tracks they added alone, whose menus
  offer it (`Removable` of `media.Track`). Its tests read hand-written
  answers of the shapes documented, and answers that
  `MIXMUSIC_LIVE=1 MIXMUSIC_YT_WRITE=1 go test ./internal/youtube -run LiveCollaboration`
  recorded, with a second account in `MIXMUSIC_YT_COOKIES2` that joins as
  a collaborator and tries each edit. A browser keeps a Google account
  signed out of, as from another device, in its session at its index
  (#582): a sign-in uses the first of indexes 0 to 9 whose account menu,
  asked as it, names an account (`Client.UseFirstAccount`), and such a
  probe's answer as signed out never ends the session (`callOptions.probe`);
  `go test ./internal/youtube -run LiveSessionAccounts`, signed in, tells
  which accounts a real session's list names. It lists the
  Google accounts of the session and their brand channels, from YouTube's
  website, leaving out each account but the one in use whose menu answers
  as signed out, and uses a brand channel by its page ID: one whose page ID the
  list doesn't tell is listed as `Unswitchable`, as without it the account
  itself would be used. Once the app switches to a brand channel, it goes
  back if YouTube Music answers as the Google account itself, as the list
  names it; any other answer keeps the switch. Each answer to a signed-in
  request tells whether the account has YouTube Music Premium, in its
  GFEEDBACK tracking parameters (`has_unlimited_entitlement`, else
  `premium_membership`): the client keeps what the latest that told said,
  for the session and account it was told of (`Client.Premium`,
  `premium.go`), and the app offers Premium's higher bitrate from it
  (#471). Its fixtures are hand-written from the parameters of a recorded
  answer; `go test ./internal/youtube -run LivePremium`, signed in,
  records an account's own. It also reads
  whether YouTube labels a video as made with AI, from the answer of
  YouTube's own website, asked signed out with a field mask
  (`MadeWithAI`): nothing of YouTube Music carries the label. Its parsers
  are tested against recorded responses in `testdata/`, and against the
  live service with `MIXMUSIC_LIVE=1 go test ./internal/youtube -run Live`
  (`MIXMUSIC_YT_COOKIES` adds a signed-in account, and
  `MIXMUSIC_YT_WRITE=1` lets it make and delete a playlist there, and
  dislike a song and take the dislike back).
- **`internal/spotify`** signs in with PKCE on a loopback callback, refreshes
  tokens, reads the Web API (search, albums, artists, playlists, the
  library), and controls Spotify Connect devices. `Client.ArtistSongs`
  (`artistsongs.go`) reads the songs of all of an artist's albums and
  singles: every page of the releases, then each release with `Album`, 3
  at a time, each page or release tried again on `media.PageWaits`, a
  song on two releases once by title, artists and length in seconds, and
  `each` given the new songs of each release in order. A release that
  fails leaves a `media.ShortList` of releases. `app.Catalog.ArtistSongs`
  routes by service, YouTube Music's artists to `YouTubeArtistSongs`. The
  artist's Play and Shuffle (`internal/app/artistplay.go`) play it as they
  do YouTube Music's: the first release plays at once and the later ones
  join the queue. The lists of the
  user's library are read whole (`librarylists.go`): their playlists,
  saved albums and shows by offset, the first page, then the pages its
  count tells of, 3 at a time, as a 429 is waited out once, and on while
  the last names a next, up to the offset bound of 100,000; the artists
  they follow by cursor, a page at a time. A page past the first that
  fails is tried again on `media.PageWaits` (`media.TryPage`), and each
  item comes once, by its ID. A list that stops short, at a page that
  fails, at a page of nothing or of nothing new that names a next, or at
  the bound, comes with what was read and a `media.ShortList`, which
  tells how many of how many came; `shortlist.go` shows it, as "Showing
  200 of 250 playlists" with Try again, in the library and its menus, for
  any service's list. Home reads one page of the playlists and of the
  albums, so as not to wait. It changes the
  playlists the user may: adds tracks, moves one by its place in the
  playlist, which only a playlist whose items MixMusic all shows has, and
  makes one of the user's collaborative, off their profile, as Spotify
  asks. A playlist is `Mine` when its owner is the user signed in. A 403
  of such a change that isn't one of development mode's refusals is
  `ErrPlaylistRefused`, which says who may change what. An app in
  development mode may make all these changes: on 2026-11-11
  `MIXMUSIC_LIVE=1 MIXMUSIC_SPOTIFY_WRITE=1 MIXMUSIC_SPOTIFY_TOKEN=… go test ./internal/spotify -run LiveCollaboration`
  made a private playlist (`POST /me/playlists`), added to it, moved a
  track, made it collaborative and back, and took it out of the library
  with `DELETE /playlists/{id}/followers`. Spotify lists that route as
  removed in February 2026, with `DELETE /me/library` in its place; it
  still answered for that app's Client ID, made before then.
  `FollowPlaylist` saves and removes through `PUT` and `DELETE /me/library`
  with the playlist's URI, as `Save` and `Remove` do for the other items,
  and falls back to `/playlists/{id}/followers` when the new route
  answers 403 or 404; both failing is one error naming both answers.
  `LiveCollaboration` logs which route answered.
  `internal/spotify` also supports web-session (`sp_dc`) authentication via
  `spdc.go` (RFC 6238 SHA-1 TOTP synced with `open.spotify.com/api/server-time`
  and cached `nuances.json` secrets with cache-busting on rotated versions)
  and Spotify's internal Pathfinder GraphQL API (`gql.go`, `gql_catalog.go`,
  using persisted-query hashes with verified remote sync and
  `PersistedQueryNotFound` retries) for full catalog search, Home shelves,
  artist pages, library, podcasts, and collaborative playlists. It says how
  many times a track played (`playcount`), as the Web API doesn't, but in a
  search: `TrackPlays` asks for those of the tracks a page of results shows,
  the first alone, as it may have to take new query hashes, then three at a
  time, and stops as Spotify refuses one. The window keeps the counts for
  the search's other pivots and orders (`withSpotifyPlays`, #1579).
  `internal/app/spotify_spdc.go` captures `sp_dc` from an in-app webview,
  an isolated Firefox/Zen profile, `yt-dlp` browser cookie import, or pasted
  cookie text. It leaves the stored choice of how Spotify tracks play
  alone: while the session can't stream, `spotifywebsession.go` gives the
  player and the track's details `SpotifyPlaybackMatch` in place of
  `SpotifyPlaybackHere` or `SpotifyPlaybackConnect`, whose Web API refuses
  the session's token (`PlayerSpotifyPlays`, which the windows' notes,
  locks and Connect devices read too, #1516, #1518), and the player tells
  why once a web session, a file in the data folder keeping that it did
  (#1513). Spotify's
  episodes play no way with such a session, On Spotify Connect neither,
  whose Web API refuses its token: they ask for a sign-in with a Client ID
  (`errSpotifyEpisodeWebSession`).
  A 429 waits for its Retry-After once, if it is 5 seconds or less. A
  background read of a long list (`media.WithPageWait`, as the playlist
  page does) waits up to `media.MaxPageWait`, 60 seconds, once for each
  page, tells the time left, and stops with its context. `APIError.RetryAfter`
  keeps what Spotify asked. A 403 in plain text is a refusal, never a wait.
- **`internal/sysproxy`** picks the proxy of every request MixMusic makes,
  as the `Proxy` of `http.DefaultTransport`, which the clients use or
  clone; the update check, the update's downloads and MyGo's updater
  (`SetHTTPClient`) go through it too. Loopback addresses always connect
  directly. Then the choice of Settings › Desktop › Network (#660), which
  the app hands `Choose` as it starts, before any request, and at each
  change: No proxy connects directly, and Manual through its proxy, of
  six schemes, but for its bypass list (`<local>`, wildcards, CIDR
  blocks and `host:port`, as Windows writes them) and, with Streams
  connect directly, the player API's answers and googlevideo.com's audio
  (`streamRequest`). A SOCKS4 or SOCKS4a proxy goes to Go's transport as
  a SOCKS5 one, whose dials `internal/netdial` bridges. Its sign-in is
  in the URL's `User`, which Go's transport sends as Basic to HTTP
  proxies and as SOCKS5's own; the app reads the password from the
  credential store, never `settings.json`. System, at first, keeps the
  order that follows. The environment decides alone when `HTTPS_PROXY`,
  `HTTP_PROXY`, `ALL_PROXY` or `NO_PROXY` is set, as MyGo's `netproxy`
  has it, read once (`environ`, through `golang.org/x/net/http/httpproxy`,
  with `ALL_PROXY` for the schemes without a proxy of their own). Failing
  that, the system's settings, once `Install` ran. On Windows a `Picker`
  of Windows' settings, which browsers, WebView2 and yt-dlp use too:
  automatic setup first, detection or a setup script, which WinHTTP
  answers for each site and which is remembered for 5 minutes, failures
  too; then the proxy server, unless the bypass list names the address.
  It reads the settings again when their registry key changes, as VPN
  and proxy apps turn them on and off. On macOS and Linux a `follower`
  of `netproxy`, which asks CFNetwork, with PAC files, and GIO, with
  GNOME's settings, or KDE's and PAC files through libproxy, and keeps
  each answer for 5 seconds; where the system can't answer, it connects
  directly. GIO's GNOME resolver hears of a change through GTK's main
  loop, which MyGo runs. It logs what MixMusic connects through, and
  each change, without user names or passwords, and gives yt-dlp a
  `--proxy` where yt-dlp wouldn't find that proxy itself: on macOS
  always, as yt-dlp reads the manual proxies but not a PAC file, which
  `netproxy`'s answer doesn't tell apart. The settings' proxy yt-dlp
  always gets, or an empty `--proxy`; one with a sign-in goes in its
  environment instead (`YTDLPEnv`: `http_proxy`, `https_proxy` and
  `all_proxy`), off its command line. A package that clones
  `http.DefaultTransport` as it initializes imports it, as
  `internal/online` does. `Failed` tells a request's failure at its
  proxy, from Go's transport (`proxyconnect`, SOCKS5's sign-in, the
  `ConnectError` of `OnProxyConnectResponse`) or yt-dlp's words, naming
  the proxy, for the windows' errors and their **proxy settings**;
  `Test` is Test connection's, on a transport of its own; `Local` is
  the transport of casting's DLNA requests and the router's, which
  never take a proxy.
- **`internal/netdial`** makes every connection of `http.DefaultTransport`
  and its clones (`Default`, which `internal/sysproxy` sets): IPv4 or
  IPv6 only for a name when the settings' IP version says so, an IP
  address as it is, and yt-dlp's `--force-ipv4` or `--force-ipv6`. A
  dial to the SOCKS4 proxy set (`SetSOCKS4`) returns a `bridge`, which
  answers the transport's SOCKS5 handshake, asks the SOCKS4 proxy for
  the tunnel, by name for SOCKS4a or by an IPv4 address it looks up for
  SOCKS4, and is the tunnel after. Names resolve in this one package,
  in `lookupIP` and the dial, by the system's DNS or, once `SetDoH` set
  one (#661), by a DNS-over-HTTPS resolver (`doh.go`): an RFC 8484 GET
  of an A and an AAAA query (`golang.org/x/net/dns/dnsmessage`, already
  required), by IP version, answers kept for their time to live, and
  the addresses dialed in turn, the next after 250 ms or at once when an
  attempt fails. `presets.go` has the four resolvers with the addresses
  their providers document, so that the resolver's own name needs no
  lookup; a custom one's host goes through the system's DNS. A resolver
  that fails is a `ResolverError`, which `Failed` tells, and the dial
  fails with it, never falling back to the system's. The system's DNS
  keeps IP addresses, names of the local network, and the hosts
  `sysproxy.Proxy` noted as proxies (`NoteProxy`); the proxy resolves
  the names an HTTP, SOCKS5, SOCKS5h or SOCKS4a proxy connects to, and
  the resolver SOCKS4's. yt-dlp and the web views keep the system's DNS.
- **`internal/match`** finds a Spotify track's recording on YouTube Music, by
  title, artists and duration, for playback without a Spotify device. It
  also finds the song of a music video, by its title and artists, which
  the video's radio starts from: YouTube Music makes the radio of a video
  out of videos.
- **`internal/dislikes`** asks Return YouTube Dislike for the estimate of
  the dislikes of a YouTube video (#664), for Track info, while Show
  dislike estimates is on: a GET of `returnyoutubedislikeapi.com/votes`
  with the video's ID, which is all it sends, with no key, no account and
  no cookie. Its usage rights allow it with attribution, which the row of
  Track info gives, and cap each client at 100 requests a minute and
  10,000 a day: the client makes 50 and 5,000 at most, keeps each answer
  a day (a video with no count 6 hours) in memory, and after an HTTP 429
  asks nothing for its Retry-After, else for a minute, doubling to an
  hour. A lookup reads 64 kB at most and gives up after 8 seconds.
- **`internal/discover`** finds songs beyond YouTube Music's radios through
  MusicBrainz and ListenBrainz (#669), while Find new music through
  ListenBrainz is on. A pass takes the names of the 2 artists played most:
  MusicBrainz's artist search finds each (only a name that is the same,
  scoring 95 or more, and unique at that score), LB Radio's
  `/1/lb-radio/artist/{mbid}` in easy mode gives recordings of 2 similar
  artists, 2 each, and when no artist gives any, `/1/lb-radio/tags` gives 4
  of up to 2 of the artists' genres (`inc=genres`); a lookup of each
  recording (`inc=artists`, at most 6) tells its title, artists and
  length. Each service has a gate (`internal/mbgate`): one request a second,
  and after an HTTP 429 or 503 nothing for its Retry-After (or
  `X-RateLimit-Reset-In`), else a minute, doubling to an hour.
  MusicBrainz limits by address, so musicbrainz.org has one gate, shared
  with the genres of the stats (`internal/musicbrainz`): together they
  stay at one request a second, and a 429 or 503 to either holds back
  both. Every
  request carries `MixMusic/<version> (https://github.com/fzn0x/mixmusic)`
  and nothing else: no cookie, token or referer. A request takes 8 seconds
  at most, a pass 18, an answer 1 MiB; answers are kept in memory for a
  day, empty ones 10 minutes and failures a minute, and an answer that
  isn't JSON, as a web page of a service's bot check, is a failure. The
  app (`internal/app/discover.go`) runs a pass in the background, never
  while the setting is off or a private session is on, and has
  `match.Matcher.Find` match up to 3 recordings on YouTube Music, keeping
  only a `Sure` verdict: the same title, artists and version, and a length
  within 3 seconds or 2%. Nothing is asked while Autoplay plays is
  Familiar. The songs found are candidates of autoplay only (`autoRadio`
  has them join the radio from its third place, before the profile ranks
  it) and of the Picked for you shelf (#593), once each, after the filters
  of radios (dislikes, Hide explicit content); `Catalog.Radio`, which
  Start radio and plugins use, never has them. The tokens of an account (#568) are
  not used yet.
- **`internal/sponsorblock`** asks SponsorBlock which parts of a video it
  marks, as sponsor reads, intros and the parts of music videos without
  music, and its highlight (#548): by the first 4 hex characters of the
  SHA-256 of the video's ID, keeping the video's parts of the answer, so
  that SponsorBlock never learns which video plays. A lookup reads 2 MB
  at most, gives up after 8 seconds, goes through the system's proxy, and
  asks the mirror the settings name in place of SponsorBlock's server; it
  never sends parts or votes. `internal/app/sponsorblock.go` keeps the
  answers as the labels of AI are kept: the videos with parts in
  `sponsorblock.json`, 5,000 at most, those downloaded first, for 7 days,
  and offline however old; those without, in memory for a day; a failed
  lookup not at all. It asks of the recording a stream plays, a Spotify
  track's too, never of a file on this computer.
- **`lyrics`** finds synced lyrics on Better Lyrics, Unison and LRCLIB,
  reads TTML and LRC, and LRCLIB's Lyricsfile, the YAML whose words are
  timed (`readLyricsfile`), and translates and romanizes lyrics on Unison.
  TTML's agents, declared in its head and named by each paragraph or its
  division (`ttm:agent`), are the `Singers` of lyrics sung by more than one
  and each line's `Singer` (`sungBy`: lyrics of one singer have none); its
  background vocals, spans of the role `x-bg`, stay in the line's text, in
  parentheses, and are its `Background` too, each a `Vocal` with its own
  words, which `Line.Lead` takes out of the line and `Lyrics.Shifted`
  moves with it.
  `FromText` reads lyrics kept as text, as a file's tags and a .lrc file
  hold them: LRC, its words timed by enhanced LRC's `<mm:ss.xx>` stamps
  (`parseLRC`, which `ParseLRC` reads without them), else TTML, else plain
  text; `DecodeText` decodes a .lrc of UTF-8, UTF-16 or ISO-8859-1. The
  lyrics of a track of this computer are read first, at each lookup
  (`internal/app/lyricslocal.go`, #554), of the copy that plays it, then
  its song's others: the .lrc of its name beside it, the synced lyrics
  `internal/tags` reads (SYLT written as LRC, SYNCEDLYRICS), its plain
  lyrics (USLT, LYRICS, MP4's ©lyr). Of several in one file the
  place ranks, not the file order (`lyricsKeys`, `syltRank`: SYLT of
  lyrics, then of a transcription, then of other text; USLT then the
  LYRICS tags in a fixed order). Synced, they are final; plain, they
  yield only to the sources' synced lyrics (`onlineLyrics`).
  `Catalog.Lyrics` (`internal/app/lyricssources.go`) asks the sources one
  at a time, in the order of `settings.Lyrics.SourceOrder`, those on, and
  keeps the best answer: synced over plain, word by word over line by
  line while `LyricsPreferWords` is on, the longer of two plain answers.
  Each source is a `lyricsLookup` of `lyricsLookups`, by its key in
  `settings.LyricsSourceKeys` (Better Lyrics, Unison, lrc.red, Spotify, LRCLIB,
  QQ Music, YouTube Music, YouTube captions, and YouTube video & comments); YouTube captions come through
  `stream.Direct.Captions` (`lyricscaptions.go`), as does an episode's
  transcript (`Catalog.Transcript`). A source a plugin adds
  (`lyricsplugins.go`, #636) is a `pluginLyrics` of `App.AddLyricsSource`,
  which `lookupOf` finds beside `lyricsLookups`: its key, its plugin's ID
  and its own joined by a dot, takes its place in
  `settings.Lyrics.SourceOrderWith`, where the user put it, else after
  MixMusic's own, and keeps it while its plugin is off (`Arranged`). It
  answers within `pluginLyricsWait`, 3 seconds, else counts as out of
  reach, isn't asked for a track again while it answers for it, and its
  lyrics are held to the checks of MixMusic's own (`lyrics.Checked`). One
  coming or going changes the setup (`lyricsSetup`), and has the windows
  look the track that plays up again (`OnLyricsPicked`).
  Multi-result providers also expose
  `Search` (`lyricsSearchLookups`) and `GetByID` (`lyricsByIDLookups`) so
  the search dialog can list, filter, preview, and persist an exact
  `CandidateID` in `LyricsPick`. The lyrics kept of a track are kept
  by its sources' setup (`lyricsSetup`), so that a change looks it up
  again. `lyricspick.go` (#598) keeps each source's answer of a track
  (`lyricsAsked`, by the same setup) and the caption tracks of its video,
  which `LyricsChoices` tells the lyrics panel without asking anything;
  the listener's pick (`LyricsPick`: a source, a caption track, a search's
  title and artist, or lyrics edited) is kept in `lyrics-picks/`, a file
  each, and comes first in `Catalog.Lyrics` (`pickedLyrics`): a found
  answer shows at once, and `OnLyricsPicked` tells every window to look
  the track up again. The music video's timing (`lrclibLyrics`, `keepsTime`) stays in
  `catalog.go`, apart from the sources, and `videoLyrics`
  (`lyricsvideo.go`, #565) times a video's song's lyrics to the video:
  once `internal/align` found where the song starts in it and how fast it
  plays there, each line moves to the shift plus its time at that speed
  (`Lyrics.Shifted`, #748). The first lookup starts the measurement
  (`videoTiming`), one at a time, which reads both recordings through the
  proxy a block at a time (`Proxy.OpenRanges`) and decodes their
  stretches (`audio.Stretches`); meanwhile the lyrics show as the song
  has them, with a note, and aren't kept, and as it ends the windows look
  them up again (`App.OnLyricsTimed`). A shift and a speed are kept in
  `lyrics-timing.json` in the cache folder for 180 days, a record without
  a speed reading as 1, no clear match for 7, 400 videos at most; a
  failure keeps nothing, and holds the video off for 10 minutes.
  A song's picture (`songvideo.go`, #686) reuses the measurement the other
  way round: `youtube.Client.VideoOf` finds the song's official video, by
  the `counterpart` of the "next" answer, which no recorded answer holds
  (signed out, it has none), else by a search of videos that `MatchVideo`
  filters, and `Player.SongVideo` returns it, kept in `song-videos.json`,
  once `timingFor` has the song's shift and speed; the window tells the
  page the song's clock moved by them (`videoCmd.placed`). YouTube Music's
  `segmentMap` isn't read.
- **`internal/align`** finds where a stretch of one recording's audio is
  in another's, on the computer: the envelopes of both, the level of
  each third of an octave from 100 Hz to 3.2 kHz every 10 ms (`Levels`),
  compared by normalized correlation, each band's mean taken away, at
  every shift of the plan (`NewPlan`): three windows of the song, at a
  fifth, half and four fifths of it, searched 120 s either way of the
  lengths' difference. `Plan.Shift` takes a shift when two windows or
  more match clearly. When all three do, it fits a line through where
  they land, video time = shift + song time × speed, by least squares,
  and takes it when each lands within 100 ms of it and the speed is
  within 1% of 1. When only two do, which any line fits, they agree
  within 100 ms, at a speed within 1%, and the speed is 1.
  `internal/align/aligntest` makes audio from seeds, drums, a bass and a
  tune, to test it on, and `MIXMUSIC_LIVE=1 go test ./internal/app -run
  LiveLyricsTiming -v` measures music videos on YouTube.
- **`internal/romaji`** writes Japanese lyrics in Hepburn romaji on the
  computer, as Unison gives none for Japanese: kana from a table, and kanji
  by the readings that kagome's tokenizer finds in its IPA dictionary,
  word by word. The dictionary isn't built in, which would grow the app by
  11.7 MB: `Dictionary` downloads it from kagome-dict's module on GitHub
  the first time romaji is on for Japanese lyrics, checks it against the
  SHA-256 written in the package, keeps it in the cache's `romaji/`, and
  checks it again each time it loads. A download that fails or isn't the
  dictionary goes, and is tried again after 30 seconds, twice as long
  after each failure in a row, up to 10 minutes. Until it is there, the
  lines' kana are in romaji and their kanji stay as they are. Loaded, the
  dictionary takes some 89 MB of memory: it loads in about 0.4 s when
  lines need it, and goes 5 minutes after they last did. The windows make
  each track's romaji once, with its lyrics. `Romanizer.Words` and
  `KanaWords` write the romaji of each timed word too (`RomanizeWords`):
  the pieces of a line, its dictionary's words, or a kana at a time, mark
  where their romaji ends (`mark`), and a word that is part of one takes
  its share of the romaji by its letters (`outAt`). Its tests read the
  dictionary from the Go module cache, where
  `go mod download github.com/ikawaha/kagome-dict/ipa@v1.2.6` puts it.
- **`internal/romanize`** writes lyrics in the other scripts in Latin
  letters on the computer, each run of a script of a line by the standard
  of its language, as the package's doc lists them: the Revised
  Romanization for Korean, with its sound changes; pinyin for Chinese;
  the systems of each language of Cyrillic, told by its letters when the
  lyrics' language isn't known; ELOT 743 for Greek; Hunterian for the
  Brahmic scripts, by one engine over their aligned blocks; RTGS for
  Thai, by a syllabifier of rules; BGN/PCGN for Lao and Burmese and the
  UN's system for Khmer, each parted into syllables by its script's own
  structure (`syllables.go` places them); EWTS for Tibetan; and the vowel
  points of Hebrew and Arabic where they're written. `Words` gives each
  word of a line synced word by word its part of the line in Latin
  letters. Chinese reads `pinyin.bin`, 177 KB built in, which
  `tools/pinyindata` makes from Unihan and mozillazg's pinyin-data and
  phrase-pinyin-data: each character's reading, and only the words read
  otherwise than their characters, 8,799 of 47,152. It is read the first
  time Chinese is romanized, in 4 ms, and holds 1.3 MB. The windows make
  each track's romanization once, with its lyrics (`lyricsromanize.go`),
  and ask Unison for none, but Arabic's, whose romanization by Google
  has the vowels Arabic doesn't write.
- **`internal/scrobble`** is what every scrobbling service shares (#568).
  `Scrobbler` decides from the player's reports which plays count, by
  Last.fm's rules: a track over 30 seconds, once half of it or 4 minutes
  played, each play once. It keeps those not taken yet in a queue, up to
  5000, the oldest dropped first, and sends them to a `Service` with its
  now-playing updates, `Options.Batch` at a time. `Options.MaxAge` drops
  the plays older than a service takes before each send and logs how many
  (`lastfm.MaxPlayAge`, 13 days, Last.fm's), and `SetNowPlaying(false)`
  sends no now-playing update while the scrobbles go as they do: Show
  what plays now on Last.fm (#682). A service's errors tell
  what becomes of the plays: `ErrKeyRefused` keeps them, and the plays
  heard meanwhile, until `SetSession` gives a key, a new one or the same
  to try again; `Rejected` drops them, once the batch has gone again in
  halves until the play at fault went alone; any other error keeps them.
  `Run` sends beside the app: at
  once when something waits, after a failure again after 15 seconds,
  twice as long each time up to 5 minutes, or after the service's
  `RetryAfter`, and at once on `Retry`. `internal/app/scrobbles.go` feeds
  every connected service the same `scrobbleTrack`, starts each one's
  `Run` with the first play it hears of, calls `Retry` when
  `online.Watch` tells the network came back, stops it on disconnect and
  in `App.Close` before its files go, and has the windows told how many
  plays wait only while sends fail, and once none do (`waitingTold`).
- **`internal/lastfm`** signs in to Last.fm with the user's API account,
  and is a `scrobble.Service`: now-playing updates and scrobbles, and
  loves (`track.love`, `track.unlove`); the number of plays a
  `track.scrobble` answer says it ignored is logged. The app saves its queue in
  `lastfm-queue.json`; disconnecting is the only thing that deletes the
  file.
- **`internal/librefm`** gives a `lastfm.Client` the addresses of
  Libre.fm, or of another GNU FM server: GNU FM's pages don't give them,
  so they are the paths of its code, `/2.0/` for the API and `/api/auth/`
  for the approval page. GNU FM checks only that a key is 32 characters
  long, so calls carry MixMusic's own `APIKey`, or the user's API account
  for a server that wants one. The client reads GNU FM's errors of calls
  it failed on its side, an object of the code and the message, as
  Last.fm's: 9 refuses the session, 11, 16 and 29 are temporary.
  `ParseServer` reads the address the user writes, and plain http goes to
  the local network alone, as `listenbrainz.Local` tells. The app
  (`internal/app/librefm.go`) keeps the server, the API account when it's
  the user's own, and the session in the credential store, and the queue
  in `librefm-queue.json`. `librefmtest` is a fake GNU FM server that
  answers as its code does, which the tests connect, scrobble and love
  with: a sign-in with a real Libre.fm account is still to be checked.
- **`internal/listenbrainz`** calls ListenBrainz's API, or a server that
  speaks it, as Maloja at `/apis/listenbrainz`: `validate-token`;
  `submit-listens`, `playing_now` with `return_msid`, `single` for one
  listen and `import` for more, up to 1,000 a request; recording feedback,
  and the metadata lookup. Each listen tells, in `additional_info`,
  MixMusic as its client and player, the service and the track's page,
  its length, and Spotify's address and the ISRC where known. It makes a
  call a second at most (`Client.Gap`) and holds every call after a 429
  for its `X-RateLimit-Reset-In`; a 401 is `scrobble.ErrKeyRefused`, whose
  words tell a bad token from an account without a verified email address
  (`ErrNoEmail`) or paused (`ErrPaused`), which keeps its token and waits
  for `Accounts.ListenBrainzRetry` (#1840); a 400
  rejects the listens, and any other answer keeps them, as a server of the
  user's that is down or moved. `ParseServer` reads the address the user
  writes, and `Local` allows plain http to a host of the local network
  alone: loopback, private, link-local and unique local addresses, a name
  of one label or under `.local`, `.lan`, `.home.arpa` or `.internal`,
  or a name all of whose addresses are of those. The app
  (`internal/app/listenbrainz.go`) keeps the server, the token and the
  user's name in the credential store, the queue in
  `listenbrainz-queue.json`, and the MessyBrainz IDs of the recordings of
  the latest 5,000 tracks announced in `listenbrainz-recordings.json`
  (`recordingBook`), which `loves.go` sends a like's feedback by, or else
  by the MusicBrainz ID the lookup finds.
- **`internal/discord`** shows what plays on the user's Discord profile, over
  Discord's local pipe or socket: an activity's type (Listening, Playing,
  Watching or Competing, the four its RPC takes), name, lines, which line
  the member list shows (`status_display_type`), times, picture, the small
  image at its corner and up to two buttons, fitted to Discord's limits:
  texts of 2 to 128 characters, a button label of 32 and a link of 512, an
  image link of 256. On Linux, `socketPaths` also lists every folder of
  `$XDG_RUNTIME_DIR/app/`, every `.flatpak/<id>/xdg-run` and every
  `snap.*` there. What the activity holds is the app's choice
  (`internal/app/discordstatus.go`): `DiscordActivityWith` makes it of
  what plays, the settings and `DiscordExtras` (the artist's picture and
  `{quality}`, which `presence` finds: the picture once for each artist
  from `Catalog.Artist`, the quality from `Player.NowQuality`, which tells
  `presence` as it changes, and only while a setting shows them), as a
  pure function that the settings page's
  preview draws too, and `presence` sends it again whenever the track, the
  play or pause, the position, those settings or those extras change. The
  pictures' choices (`settings.Desktop.DiscordLarge` and `DiscordSmall`)
  fall back on the old Cover and Service badge switches until chosen. On
  a phone or a tablet, the same activity goes through Discord's Social SDK
  in the builds that have it, Android's and iOS's, with the rows in
  Settings › Accounts, iOS's once a Discord account is linked; other phone
  builds, and the TV's, show no Discord row
  ([phones](phones.md)). The SDK counts a text's 128 characters in bytes
  of UTF-8 and refuses the whole activity for a longer one, where a
  computer's Discord counts UTF-16: `Activity.Fitted` cuts for the SDK, so
  a Chinese title shows about 41 characters there. The badges of
  the services and of a pause are `brand/discord`'s PNGs, drawn by
  `tools/discordbadges`, which Discord reads from GitHub by their
  addresses, whatever the application. The services' are their icons, the
  same drawings as the app's marks of their tracks (`brand`). Discord
  keeps a copy of a picture by its address, so a new drawing changes the
  end of every badge's address (`discordBadgesDrawn`, `?v=2` since the
  icons), which GitHub ignores.
