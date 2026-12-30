# Add-ons

- **`internal/addons`** validates theme and plugin manifests, lists the
  built-in and installed add-ons, and installs add-ons from the community
  registry. `Theme.CheckContrast` measures the colours a theme's words are
  read in, for `tools/registry` and the built-in themes' test. `Facts` is
  what a theme tells of itself, its tags, license, origin and page
  (`facts.go`): `tools/registry` checks them (`ParseFacts`) and copies them
  to the registry, with the theme's `scheme`. The app never refuses a theme
  for them, and leaves out of the registry's those it doesn't know.
  A new field of a theme goes at the top level of `theme.json`, never inside
  `colors`, where older versions refuse a key they don't know
  (`TestOlderVersionsInstallThem`).
- **`internal/colors`** reads colours as themes write them, and measures
  how they read on one another, as WCAG does: for that check, and for the
  interface, whose short names for it are in the main package's `color.go`.
- **`internal/colorfile`** reads the colours of pywal's `colors.json`,
  matugen's JSON, MixMusic's matugen template and a `theme.json`, telling
  them apart by what they hold; `internal/app/colorfile.go` follows the
  file the settings name with MyGo's file watch, and keeps the colours it
  read last while the file is half written.
- **Songs' and albums' clips from plugins** (#635, #927): the sources of
  clips plugins add (`internal/plugins/clips.go`) are the app's `SongClips`,
  which `plugins.New` hands it (`internal/app/songclips.go`): the app asks
  a plugin's `clip` function on its loop, or its `album` function for an
  album's renditions (`internal/app/albumclips.go`), awaits the promise it
  returns, 30 seconds at most, checks the answer, an https address, or a
  file of the plugin's folder for a song's, and keeps the clip in the
  store of moving covers; a source that fails three times in a row, in
  either function, isn't asked again by it until its plugin starts again.
- **Playlists from plugins** (#654): the sources of playlists plugins
  add (`internal/plugins/playlists.go`) join the app's
  (`internal/app/playlistplugins.go`) as they start and leave as they
  stop. `Imports.CopyPlaylist` asks them in the order they came, each on
  its plugin's loop, 2 minutes at most, until one reads the playlist;
  `playlistio.Checked` holds its songs to what a list's file gives, and
  they start an import of #613, remembered by the playlist's ID, so the
  same playlist copied again goes to the same mix.
- **Music sources from plugins** (#918): the sources of music plugins
  add (`internal/plugins/music.go`) are the app's
  `PluginMusicSource`s (`internal/app/musicplugins.go`), which join and
  leave as their plugins start and stop. Each is a `sources.Source`, as
  the music server is ([sources.md](sources.md)): its items carry IDs of
  its own prefix, `<plugin>.<source>:` (`media.PluginSource`), which the
  app routes back to it, its search, album, artist and playlist posted
  to its plugin's loop and awaited, 30 seconds at most, 2 minutes for a
  playlist, their answers read through JSON into `media`'s shapes, the
  service's IDs prefixed, links kept only to the kinds the source reads,
  artwork and links at https only. Its stream answers an https address
  with headers, a `sources.Stream` whose `Authorize` sets them but those
  the engine's requests set; `null` is `app.ErrNoStream`.
  `internal/app/pluginplay.go` plays it: the offline cache first, by
  `stream.TrackKey("plg", …)`, else the stream found as the track was
  prepared, while under a minute old, else one asked anew, read by a
  `sources.Reader` that gives the cache the whole audio; a track of no
  stream plays from its recording on YouTube Music (`errPlaysRecording`
  falls through to `PrepareStream`'s match). While its plugin is off, a
  track the cache doesn't hold fails with a `player.SourceDown`.
  `api.secrets` keeps a plugin's secrets as MixMusic keeps its own
  (`internal/app/pluginsecrets.go`): each a `secretStore` of its own,
  "plugin <plugin> <key>" in the credential store, or a file of
  `plugin-secrets/` where there is none. The store can't list keys, so a
  secret "plugin <plugin>" lists the ones a plugin kept; `Uninstall`
  deletes each and the list (`SecretsForget`), as it takes back the
  plugin's port answers. Its `api.storage` stays; turning it off keeps
  both.
- **`internal/plugins`** runs the plugins the user enabled, each in a
  JavaScript runtime of its own, [sobek](https://github.com/grafana/sobek)
  (a fork of goja with ES modules), on a goroutine of its own: their
  modules, `console`, timers and `fetch`, and the API of
  [plugins.md](../plugins.md), built in `api.js` over Go natives. The host
  stops them as MixMusic quits, with what the app saves then (`pluginui.go`
  hands `Host.Close` to `App.OnFlush`), and waits for their stop functions
  and what they keep in storage, 3 seconds at most. `api.net.connect`
  (`socket.go`) dials a TCP socket for a plugin, to loopback only (the host
  is checked before anything is resolved: `localhost`, 127.0.0.1 or ::1), after
  the user answered, once for each plugin and port, a question the window asks
  through `plugins.PortAsker` (`pluginUI.AskPort`, which queues it behind other
  questions) and `Addons.SetPluginPort` keeps in `pluginPorts` of the
  settings, 8 open at most, each closed as the plugin's context ends, with 10 seconds
  on every read and write. What they add
  to the interface the windows show: pages and widgets as views of
  elements, which the windows draw in their own styles, and canvases, whose
  drawing calls the plugin records and the window paints. The sources of
  lyrics they add (`lyrics.go`) go to the app (`App.AddLyricsSource`),
  which asks them as its own: a lookup posts the plugin's `get` to its
  loop and waits for what it settles to, a promise's value too, read as
  lyrics or as their text (`lyrics.FromText`), until the lookup's context
  ends; a source goes as its plugin stops (`context.AfterFunc` of the
  plugin's context). The translators they add (`translate.go`) go to
  `App.AddLyricsTranslator` the same way: `Catalog.TranslateLyricsBy`
  posts the plugin's `translate` to its loop, 40 lines at a time, each
  call for 20 seconds at most, checks that it answered a line for each, and
  keeps the translation on disk with Unison's, by translator. Only the
  lyrics view asks, while the user chose the translator and Translate is
  on.
