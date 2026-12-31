# Data

Everything lives in the user's data folder (`%AppData%\MixMusic` on
Windows, `~/Library/Application Support/MixMusic` on macOS,
`~/.config/MixMusic` on Linux): `settings.json`, `library.json`,
`plays.jsonl` (every play, for the stats, [library.md](library.md)),
`mix-covers/` (the covers the user chose for mixes),
`background/` (the copy of the picture behind the app, [ownbackground.md](ownbackground.md)),
`lyrics-picks/` (the lyrics source picked, searched or edited for a
track, a file each, 10,000 at most),
`queue.json`, `queues.json` (the other queues), `positions.json` (where the user left podcasts' episodes),
`local-files.json` (the index of the music on the computer),
`local-loudness.json` (how loud MixMusic measured its files, beside it),
`local-copies.json` (the copies of one song among its files, [copies.md](copies.md)),
`lyrics-offsets/` (how far the user moved a track's lyrics, a file each,
10,000 at most),
`spotify-web-session-told` (empty, there once the player told that a web
session's Spotify tracks play from YouTube Music, gone at the next
sign-in or sign-out of Spotify, #1513),
`addons/`, `bin/` (yt-dlp), `soloist/` (Spotify Soloist's builds, and its
own data, `internal/soloist`), the YouTube sessions
(`youtube-session.bin`, encrypted with a key of the system's credential
store, which also keeps the Spotify token and the Last.fm connection), the
scrobbles still to send, and `updater.json`, the update preferences. On
Windows, a secret the Credential Manager can't keep, as in a logon session
without credentials, is sealed for the user with DPAPI in
`spotify-token.dpapi`, `lastfm.dpapi` or `youtube-session-key.dpapi`; on
Linux without a Secret Service, the secrets and the session are in plain
files only the user can read (`spotify-token.json`, `lastfm.json`,
`youtube-session.json`). `secretStore` (`internal/app/secrets.go`) moves a
secret found in a file into the credential store once it can keep it.
The YouTube file holds every session kept (#684,
`internal/app/youtube_sessions.go`): each with its cookies, the Google
account and brand channel it uses, their name and email, and the browser
and profile of an imported one, which reads it again once YouTube ends it
(`youtube_renew.go`), with the one in use. The client signs in with that
one alone; another session's accounts are asked on a client of their
own. A file of before #684 held one session, read once as the first, with
the brand channel settings.json kept as `youtubeChannel` then, which
settings.json no longer has.
A change of the settings applies at once, and is saved behind it
(`store.File.SaveBehind`), however long the disk takes: only the latest of
several, over an edit of the file it takes in first. A save that fails is told
of, and tried again with the next change, before a backup, and as MixMusic
quits. A backup or a restore of the settings fails without them. An edit of the file made after a save failed wins
over the changes it couldn't save.
`settings.json` may be edited while MixMusic runs: `App.watchSettings`
watches it (`mygo.WatchFiles`, or a look every two seconds where it can't),
and `App.ReloadSettings` applies an edit as Settings applies a change, then
tells the windows (`App.Watch`). A file with a mistake is told of after a
second, and kept as `settings.json.broken` if MixMusic quits before it is
fixed; a `settings.json` that is a link stays one. The
cache folder holds audio (`audio/` by default; the user can move it via
`cacheFolder` or merge it into the downloads folder's `audio/` subfolder
via `cacheWithDownloads` in Settings › Playback), the covers shown (`artwork/`), the clips of
albums' moving covers and each album's match (`moving-covers/`,
`internal/clips`), the covers of
the music on the computer (`local-art/`), on Linux the
cover the desktop's media controls show (`now-playing/`), matches, how loud
YouTube measured the tracks played (`loudness.json`), the videos YouTube
labels as made with AI, for 30 days, the latest 5,000 (`ai-labels.json`), where the songs
of music videos start in them (`lyrics-timing.json`), the music videos
found for songs (`song-videos.json`) and the songs found for music videos
(`video-songs.json`), where songs start
and end past their silence, and their beats and key there
(`mixpoints.json`, `internal/automix`), the releases of
the artists followed (`releases.json`), the dictionary of
the readings of kanji romaji downloads (`romaji/`), and the caches of
yt-dlp and of Spotify Soloist (`soloist/`),
and the logs folder the log and the crash reports. The downloads are in a
folder of their own, which the user can move in Settings › Playback
(`downloadsFolder` in `settings.json`): by default
`%LocalAppData%\MixMusic\downloads` on Windows,
`~/Library/Application Support/MixMusic/downloads` on macOS, and
`$XDG_DATA_HOME/MixMusic/downloads` (`~/.local/share/MixMusic/downloads`)
on Linux: never a folder the system treats as a cache (`~/Library/Caches`,
`~/.cache`), whose files cleaning tools delete, nor the Windows folder
that roams. `MIXMUSIC_DATA_DIR` moves all four into one folder,
for a portable copy or a test run.
`MIXMUSIC_YTDLP_ONLY=1` has yt-dlp find every stream, as before MixMusic
asked YouTube's player API, to time one against the other or tell which
fails: the log tells which streams took over a second to find, and which
tracks over two to start.
