# Sources reached by an API

A source of music beside YouTube Music, Spotify and the music on this
computer, which MixMusic reaches through its API with a sign-in of its
own: the user's own music server (#641), Navidrome or another Subsonic
server, or Jellyfin; SoundCloud (#316) is to take the same way. The
sources of music plugins add (#918) take it too, as
[the add-ons' part](addons.md) tells: their items' source is
`<plugin>.<source>`, which `apiSource` takes as one of these.

- **`internal/media`**: the server's items are of `SourceServer`, their
  IDs `srv:` and the server's own ID. `media.Owned` tells the user's own
  music, a file's or the server's, which starts no radio, as no service
  is asked of it: the player's Autoplay (`queue.go`, `radioahead.go`,
  `skip.go`) and the menus' Start radio ask it.
- **`internal/sources`** is what the app asks of such a source:
  `Source` searches, reads an album, an artist and a playlist, the
  library (playlists, albums, artists, the songs liked there), likes, and
  finds a track's `Stream` at a `Quality`, all by the source's own IDs.
  A source may add `Shelves` (the albums added last, played last and
  most, at random, by their keys, which the app titles), `Shuffler`
  (Shuffle all), `Plays` (now playing, and the plays that counted) and
  `Authorizer`, which adds the sign-in to a request of its covers and
  audio: their addresses carry none, so that they can be kept with the
  tracks in `library.json` and the artwork store. `ParseAddress` reads an
  address as the user writes it or copies it from the server's pages.
  `Reader` reads a `Stream` for the engine, as `stream.Source` reads
  YouTube's: from its start in the background, in memory, so that
  reading back costs nothing; an original file, which answers byte
  ranges, starts another download where a read goes more than 512 KB
  ahead, as a decoder that reads a file's end first does, and connects
  again from the byte it reached when the connection drops or stalls for
  20 s, three times. A transcode comes as the server makes it, with no
  size and no ranges: a read past what came waits for it, and its end,
  which `Seek` from the end waits for, is where it stopped. Once the
  audio came whole from its start, `Options.Keep` is given it, with the
  type its first bytes tell, for the offline cache. With `Options.Once` it
  downloads the audio once, from its start, wherever its views read.
- **`internal/subsonic`** is a client of the Subsonic API, version
  1.16.1, and OpenSubsonic's additions, in JSON. Each call signs in with
  a salted token, `t` the MD5 of the password and `s`, a salt of 12 hex
  digits new for each call; after a server's error 41, which refuses
  tokens, the password goes hex-encoded (`p=enc:…`) from then on. An API
  key goes alone (`apiKey`, never `u`), once `getOpenSubsonicExtensions`
  lists `apiKeyAuthentication`, and `tokenInfo` names its user. `Check`
  is `ping`. It reads `search3`, `getAlbum`, `getArtist`, `getArtists`,
  `getAlbumList2` (by name, a page of 500 at a time up to 20,000 albums;
  `newest`, `recent`, `frequent` and `random` for the shelves),
  `getPlaylists`, `getPlaylist`, `getStarred2`, `getRandomSongs`,
  `getSong`; it writes `star`, `unstar` and `scrobble` (`submission`
  false for now playing; the plays together, each `id` with its `time`).
  A song plays as `stream?format=raw` when the engine plays its suffix
  (`sources.Playable`), but MP4 of a bit depth, Apple Lossless, else as
  a transcode, `format=mp3` at 320 kbit/s and `opus` below, with
  `maxBitRate`. The JSON older servers make of their XML gives a list of
  one item as the item, and IDs as numbers: `list` and `id` read both.
  `subsonictest` answers as the documentation's examples do, and checks
  each call's token.
- **`internal/jellyfin`** is a client of Jellyfin's API, and of Emby's
  (#1928), whose calls are mostly the same. `PublicInfo`
  (`System/Info/Public`, no sign-in) tells a Jellyfin server by its
  product name, and an Emby one by an answer with an ID and a version but
  no product name, or an Emby one; `SignIn`
  posts the user's name and password to `Users/AuthenticateByName`, and
  keeps the token it gives, which every call sends in the `Authorization`
  header of the MediaBrowser scheme, with the client, the device, a
  device ID new for each sign-in and the version, never in an address.
  It reads `Items` (songs, albums and playlists of the user, `recursive`,
  `searchTerm`, `parentId` for an album's songs, `albumArtistIds` for an
  artist's albums, `filters=IsFavorite` for the liked songs, `Random`
  for Shuffle all), `Artists` and `Artists/AlbumArtists`, and
  `Playlists/{id}/Items` a page at a time; it writes
  `UserFavoriteItems/{id}`, `Sessions/Playing` for now playing,
  `UserPlayedItems/{id}` with `datePlayed` for a play, and
  `Sessions/Logout` as the user signs out. A song plays as
  `Audio/{id}/stream?static=true` when the engine plays its container and
  codec, else as a transcode to MP3 or to Opus in Ogg at `audioBitRate`.
  Lengths are in ticks of 100 ns. For an Emby server,
  `Credentials.Emby` switches to Emby's forms: `Users/{userId}/Items` and
  `Users/{userId}/Items/{id}`, `Users/{userId}/FavoriteItems/{id}`,
  `Users/{userId}/PlayedItems/{id}` with `DatePlayed` as `yyyyMMddHHmmss`
  in UTC, covers by `maxWidth` and `maxHeight`, and an artist's albums by
  `ArtistIds`. `jellyfintest` answers as the API documents. Its
  `NewEmby` is an Emby server, which answers 404 to the calls only
  Jellyfin has, and 400 to a sign-in without the client header; the
  client's tests and the app's `TestServerJellyfin` run on both.
- **`internal/app/sources.go`** routes an item of a source by its ID:
  `apiSource` tells the sources of this kind, `sourceOf` the one the user
  signed in to, or the plugin's source that runs, and `fromSource` asks
  it, wording its errors: one of the network's marks the server down, as
  "Can't reach your music server"; a plugin's names the source and its
  plugin, and a source whose plugin is off asks to turn it on.
  `Catalog.Album`, `Artist`, `Playlist` and `ArtistSongs` (album after
  album, for an artist's Play) fall to it; `Catalog.SourceSearch` and the
  `Collection.Source…` lists are its own, and `Collection.SetLiked` stars
  the song there (`syncSourceLike`).
- **`internal/app/server.go`** is the music server's sign-in:
  `ServerTest` and `ServerLogin` read the address, refuse plain http
  outside the local network (`listenbrainz.Local`), try the Subsonic API,
  then Jellyfin, and word what failed: no answer, a refused sign-in, no
  API keys, not a server. The sign-in, kind, address, user, and password,
  API key or Jellyfin's token, is a `jsonSecret` in the credential store
  (`music-server`). Its plays go through a `scrobble.Scrobbler` of its
  own (`serverPlays`, the queue in `server-queue.json`), which every play
  feeds beside the scrobbling services and which tells the server only of
  its own tracks: a refusal of the server's that isn't of the sign-in
  drops the plays, as a rejected scrobble.
- **`internal/app/serverplay.go`** plays a track of the server:
  `prepareSourced` gives the address `/src/server/<id in base64>`, which
  `openNative` opens with `openSourced`. The offline cache keeps the
  audio by `stream.TrackKey`, a hash of the server, the user, the track
  and the quality, in FLAC, Ogg, WAV, MP4 or MP3 (`Cache.Put`); a copy of
  another quality plays while the network is gone or the server didn't
  answer in the last minute. A track that can't play for a server that
  doesn't answer, or that the user signed out of, fails with a
  `player.SourceDown`: the player (`sourcedown.go`) passes over the
  entries it tells can't play either, the server's tracks the cache
  doesn't hold, to the next that plays, saying so once in 10 minutes.
  Track info tells the server and the stream found last of the track
  (`TrackServer`). The artwork store adds the sign-in to the requests of
  its covers (`Store.Authorize`), and Discord shows none of them.
- **The windows** (`settings_server.go`, `librarysources.go`): Settings ›
  Accounts › Music server, between YouTube Music and Last.fm, with Test,
  sign in, sign out and Server quality (`settings.Accounts.ServerQuality`,
  0 for the original, or 320, 192 or 128), and the same over a metered
  connection (`ServerQualityOnMetered`, 0 for Server quality's); Library › Music server, which
  `serviceLibrary` draws as a service's library, with Shuffle all, the
  shelves and the starred songs; and the server's section of search.

Not yet: seeking within a transcode by `timeOffset`, where OpenSubsonic's
`transcodeOffset` extension offers it, which would have the engine open
a track again at a time; the engine's decoders read a file's length from
its end, so a transcode plays once it came whole. Listen with friends, and
the server's own playlists edited from MixMusic. Casting is told in
[Casting](cast.md).

## Radio

Internet radio (#924) is a source that asks no service and needs no
sign-in, so it isn't one of the sources above: its items are of
`media.SourceRadio`, their IDs `radio:` and a station's UUID in Radio
Browser's directory, or `u.` and the address of a stream in base64
(`media.StationOf`), and `media.Owned` counts them, so autoplay, taste
and matching leave them alone.

- **`internal/radio`** reads a station's stream. `Open` follows a .pls or
  M3U file to its stream, asks with `Icy-MetaData: 1` and a User-Agent
  naming MixMusic, and reads an answer that starts "ICY 200 OK", which
  net/http can't, over a connection of its own. `icy.go` takes the blocks
  of metadata out of the audio, every `icy-metaint` bytes, and reads their
  `StreamTitle`; each title is told once the reader reaches the audio it
  came with. A `Stream` keeps a few seconds ahead of the engine and a
  window behind it, so that the engine can read the headers again, and
  after a drop connects again with a back-off of 1 s doubling to 30 s,
  10 tries, telling its state; a 401, 403, 404 or 410 ends it at once. It
  records where each connection's bytes start (`Restarts`), and no read
  crosses one.
- **`internal/audio/radio.go`** makes a track of it (`audio.Radio`): Ogg,
  or the first MP3 or ADTS frame past bytes that are none. Each
  connection is a `segment` the decoder reads as a stream of its own, and
  the `chained` track opens the next one at its end.
- **`internal/radiobrowser`** is a client of the directory: its servers by
  DNS (`all.api.radio-browser.info`, then a reverse lookup, only names of
  `.api.radio-browser.info`), `stations/search`, `url/{uuid}` as a station
  starts, and the lists of countries, languages, tags and codecs. It keeps
  none of its data: its documentation states no licence for it.
- **`internal/app/radio.go`** prepares a station (`prepareRadio`: the
  directory's address, else the saved one), opens it for the engine at
  `/radio/<native in base64>` (`openRadio`), turns what is on air into the
  title of the track the player shows (`media.Station.OnAir`, through
  `Player.Retagged`), and tells the user of a drop and its return. Radio's
  tracks are never recorded as plays, liked, or downloaded, and
  `scrobbles.go` sends a song on air only while Scrobble radio is on.
- **The library** keeps the saved stations (`library.Data.Stations`), pins
  them as marks of kind `station`, merges them in a restore, and the
  backup's Library part carries them.
