# Your data and privacy
<!-- docs: group=inside order=50 -->

MixMusic has no account, server, analytics or telemetry of its own. This page tells where it keeps your data and what each feature sends where.

Everything MixMusic knows of you stays in folders on your computer and in
your system's credential store, apart from what you keep on YouTube Music,
Spotify and Last.fm themselves. For the code, read
[the data's part of the architecture](architecture/data.md).

## Where MixMusic keeps its data

MixMusic keeps its data in four folders, and your sign-ins in the
system's credential store. Settings › About names the data folder on a computer, and
opens the logs folder. A development copy, run with `bun run dev`, uses
`MixMusic Dev` in place of `MixMusic` in these names, so it never touches
an installed copy's data.

### Windows

- Data (settings, library, add-ons, yt-dlp): `%AppData%\MixMusic`
- Cache: `%LocalAppData%\MixMusic`
- Logs: `%AppData%\MixMusic\logs`
- Downloads: `%LocalAppData%\MixMusic\downloads`
- Sign-ins: the Credential Manager

### macOS

- Data: `~/Library/Application Support/MixMusic`
- Cache: `~/Library/Caches/MixMusic`
- Logs: `~/Library/Logs/MixMusic`
- Downloads: `~/Library/Application Support/MixMusic/downloads`
- Sign-ins: the login Keychain

### Linux

- Data: `~/.config/MixMusic`
- Cache: `~/.cache/MixMusic`
- Logs: `~/.config/MixMusic/logs`
- Downloads: `~/.local/share/MixMusic/downloads`
- Sign-ins: the Secret Service, as GNOME Keyring, KWallet or KeePassXC

`$XDG_CONFIG_HOME`, `$XDG_CACHE_HOME` and `$XDG_DATA_HOME` take the place
of `~/.config`, `~/.cache` and `~/.local/share` when you set them. The
Flatpak keeps all of it under `~/.var/app/io.github.fzn0x.mixmusic`: the
data in `config/MixMusic`, the cache in `cache/MixMusic`, and the
downloads in `data/MixMusic/downloads`, apart from a `.deb`, `.rpm`,
AppImage or archive copy's.

### The data folder

- `settings.json`: your settings. You can edit it while MixMusic runs, and
  what you save applies at once.
- `library.json`: your liked and disliked songs, your mixes, the last
  1,000 tracks you played, which the history reads, your
  last 20 searches, the shows you follow, the [radio stations](radio.md#your-stations) you saved, the artists you follow
  in MixMusic, the [artists you blocked](playing-music.md#blocking-an-artist), what you [pinned and hid](library.md#pin-to-top), your
  [folders](library.md#folders) of mixes and playlists, and your
  [tags](library.md#tags) and what each is on, by ID.
- `plays.jsonl`: every track you played, once it counted, a line each,
  which the stats, Your year and the Plays sort read: when, how long it
  sounded, and the track's ID, service, title, artists, album, its year
  where its source tells it, and length, without covers; a short line
  after it tells how long it sounded in all, as it ended. It grows by
  about 1 MB a year at 10 plays a day. Clear history empties it, and
  [Remove from stats](library.md#stats) takes a song's lines out.
- `taste.json`: what autoplay learned of your taste, as scores by the
  song and the artist, with the songs you hid from suggestions: up to
  5,000 songs and 2,000 artists, each with its title, artists and one
  cover address. It is made on this computer, from your plays, full
  listens, early skips and likes, and sent to no service. A private
  session teaches it nothing. Clear history empties it, but for the
  songs you hid, which **Bring back hidden songs** clears. A backup's
  library part carries it.
- `mix-covers/`: the covers you chose for your mixes, cut to a square.
- `background/`: the copy of the picture you chose for
  [behind the app](look-and-feel.md#a-picture-of-your-own), scaled down to fit
  a screen, with every frame of a GIF. It never leaves this computer, and a
  backup of the settings carries it.
- `fonts/`: the font files you added for the [typeface](look-and-feel.md#typeface)
  or for the lyrics', as they came.
- A GIF in `mix-covers/`, beside the still of a mix's cover, for one that
  moves.
- `local-files.json`: the index of the [music on this computer](local-music.md):
  the path, size, time of change and tags of each music file of the
  folders you added, and when MixMusic found it; of a file of a
  [network folder](local-music.md#add-a-network-folder), its path there
  and the version its server tells, its ETag, or of SMB its time of
  change and size. The folders themselves
  are `musicFolders` in `settings.json`, the network folders
  `networkShares`, each by an ID of its own, its address and its user
  name, or for an SMB share read as a guest `guest`, never its password,
  and what the library
  [leaves out](local-music.md#leave-things-out) of them
  `leftOutFolders`, `skipShorter` and `hiddenFiles`.
- `local-loudness.json`: how loud MixMusic measured the music files whose
  tags tell no loudness, for [Even loudness](audio-engine.md#even-loudness),
  each with the size and time of change its file had then. Like
  `local-files.json`, a backup doesn't carry it: the files are measured
  again.
- `local-copies.json`: the [copies of one song](local-music.md#copies-of-one-song)
  among those files, the ones you linked or unlinked by hand, what
  each copy's audio is, and the files you chose to
  [play for a track](local-music.md#play-your-own-file-of-a-song) of YouTube
  Music or Spotify, with their path, size and time of change.
- `lyrics-offsets/`: how far you moved the lyrics of a track earlier or
  later, with [their timing](lyrics.md#timing), and their source, a file
  each, for 10,000 tracks at most.
- `spotify-web-session-told`: an empty file, there once MixMusic told you
  that Spotify tracks play from YouTube Music while you're signed in with
  your [web session](spotify-playback.md), so that it doesn't tell you
  again; it goes when you sign in to Spotify or out of it.
- `queue.json`: up to 500 tracks of the queue that is active, around the one
  playing, and where it was, and `queues.json`: the other queues, named, each
  with up to 500 tracks around its current one and its place, shuffle and
  repeat, at most 10 queues in all; while you're in a room of
  [Listen with friends](listen-with-friends.md), yours as it was as you
  joined. A room keeps nothing else: its chat stays in memory, and goes
  as the room ends.
- `plex-addresses.json`: the addresses of the Plex server you signed in to,
  as plex.tv listed them, which MixMusic reaches it at once the one it
  calls stops answering; signing out deletes it. And `plex-client-id`:
  the ID this install made up for Plex, which plex.tv lists it by in your
  account's Authorized Devices, kept so that a sign-in again isn't
  another device.
- `positions.json`: where you left the latest 500 podcast episodes.
- `identified.json`: the songs [Identify a song](identify.md) named, while
  Keep a history is on: what the service told of each, which source the
  take heard, the file's name, and when. Clear identified songs empties it.
- `lyrics-picks/`: the [lyrics source](lyrics.md#pick-another-source) you
  picked for a track, the title and artist you searched its lyrics by,
  or the lyrics you edited, a file each, for 10,000 tracks at most.
- `lastfm-queue.json`: the scrobbles still to send, as while offline.
- `listenbrainz-queue.json`: the same for ListenBrainz, and
  `listenbrainz-recordings.json` the IDs ListenBrainz gave the recordings
  of the latest 5,000 tracks that played, which likes send their loves by.
  Disconnecting deletes both.
- `librefm-queue.json`: the same for Libre.fm, or another GNU FM server.
  Disconnecting deletes it.
- `server-queue.json`: the plays still to tell [your music server](music-server.md).
  Signing out deletes it.
- `control.json`: the token and the port of
  [the programs that control MixMusic](control-api.md), which only you may
  read. [A backup](#back-up-and-restore) leaves it out, so that a
  token never travels in one.
- `updater.json`: your choices of updates.
- `window-state.json`: the size and place of the window and of the mini
  player, and whether the window was maximized or full screen, so that
  they open as you left them.
- `remote.json`: whether [remote control](remote-control.md) is on, and
  the computers paired with this one, by their names and their keys'
  fingerprints. The key of this computer is in the credential store.
- `mcp.json`, while [AI assistants](ai-assistants.md) may control
  MixMusic: the port on `127.0.0.1` the command they start connects to,
  and the key it gives, new each time it turns on.
- `addons/`: the themes and plugins you installed, and what plugins keep
  in `addons/.storage`.
- `bin/`: MixMusic's own yt-dlp.
- `soloist/`, once you install [Spotify Soloist](how-it-works.md#spotify-soloist):
  the version in use and the one before, and in `data/` what Soloist keeps
  itself once it runs, its sign-in and its own copy of your key, in a file
  that MixMusic doesn't encrypt. Removing the key deletes `data/`, and
  removing Soloist all of it. A backup leaves it out.
- `autoeq/`: for [Headphones](playing-music.md#headphones): `INDEX.md`,
  AutoEq's list of profiles, `index.json`, its ETag and when it was last
  checked, and `profiles/`, a file for each profile you picked. The list
  may be 16 MB at most, a profile 64 kB. The correction you chose is in
  `settings.json`, under `equalizer`, so that it plays offline.
- `youtube-session.bin`: your YouTube Music sessions, each with the
  account and channel it uses, their name and email, and, for a session
  imported from a browser, that browser and profile, encrypted with a key
  that the credential store keeps. A backup leaves it out.
- `matugen.json`, when you follow the colours that matugen writes there.
- `listchecks.json`: when the last [check of the downloaded playlists](library.md#checking-for-them-in-the-background)
  began, and when one stopped before the end. A backup leaves it out.
- `backups.json`: when the last [automatic backup](#back-up-and-restore)
  was made, to which file, and a fingerprint of what it holds, so that
  none is made while nothing changed.
- `restore/`: a [restore](#back-up-and-restore) waiting for MixMusic to
  restart, and what the last restore replaced, which **Undo the last
  restore** puts back.

### The cache folder

- `audio/`: the offline cache, the tracks you played, as much as
  Settings › Playback › Offline cache allows (1 GB by default).
- `offline-tracks/`: what the offline cache records of each track it
  holds, by the name it keeps its audio by: its title, artists, album, cover and length, and
  its lyrics once they loaded, for the list of them in Library ›
  Downloads. A record goes with its track.
- `artwork/`: the covers you saw, and the pictures of the authors of the
  comments you read, up to 256 MB.
- `moving-covers/`: the clips of albums' and songs' moving covers that
  played, from the plugins that give them, as much as Settings › Playback › Offline cache allows (256 MB by
  default), and which albums and songs have one.
- `local-art/`: a copy of the covers of the music on this computer, which
  a file holds or that is beside it, by its hash.
- `now-playing/`, on Linux: the cover of what plays, for the desktop's
  media controls.
- `matches.json`: the YouTube Music recordings found for Spotify tracks.
- `import.json`: the [import of playlists](import-export.md) under way, which
  goes on after a restart, and the mix each list you imported went to.
- `import-matches.json`: the songs [imports](import-export.md) found by
  searching, kept 90 days, 20,000 at most.
- `loudness.json`: how loud YouTube measured the tracks you played.
- `ai-labels.json`: the videos YouTube labels as made with AI, kept 30
  days, the latest 5,000 at most, while you skip them. A video found not
  labeled is kept in memory for 24 hours, never on disk.
- `sponsorblock.json`: the parts SponsorBlock marks of the videos you
  played, 5,000 videos at most, those you downloaded first, while you skip
  them: asked again after 7 days, and used however old offline.
- `releases.json`: the releases of the last year of the artists you
  follow, for [New from artists you follow](library.md#new-releases).
- `artist-genres.json`: the genres MusicBrainz gave the artists you
  played, and their MusicBrainz IDs, for the
  [top genres](library.md#top-genres) of Stats.
- `lyrics-translations/`: the translations of lyrics you turned on, by
  track and language, and by translator, where a
  [plugin's](plugins.md#lyrics-translators) translated them.
- `lyrics-timing.json`: where the songs of the music videos you played
  start in them, and how fast they play there, for
  [their lyrics](lyrics.md#music-videos), the picture of songs' videos and
  the switch between [Song and Video](playing-music.md#song-or-video), kept 180 days, and the videos
  whose song has no clear match, kept 7, 400 videos at most.
- `song-videos.json`: the official music video found for each song whose
  picture you asked to see, with [Show the music video of songs](playing-music.md#music-videos-of-songs),
  or that played as [the switch between Song and Video](playing-music.md#song-or-video)
  showed, and the songs that have none, your choice of the cover or the picture for
  a song, kept 180 days, and 7 for a song with none, 1000 songs at most.
- `video-songs.json`: the song found for each official music video you
  played, which [plays in its place](playing-music.md#song-or-video), kept
  180 days, and the videos that have none, kept 7, 1000 videos at most.
- `mixpoints.json`: where the songs you played start and end past their
  silence, and their tempo, beats and key there, for
  [crossfades and Automix](audio-engine.md#automix), 2,500 songs at most,
  the latest, by video ID or a file's path and modification time.
- `romaji/`: the dictionary of the readings of kanji, once you turn on
  romaji (11.7 MB).
- `yt-dlp/`: what yt-dlp keeps of YouTube's player.
- `soloist/`: what [Spotify Soloist](how-it-works.md#spotify-soloist)
  keeps of what it played.

### The logs folder

- `mixmusic.log`: what went wrong, started anew at a megabyte, with the
  three before it kept. It leaves out the cookies, hashes, keys and
  tokens a line may hold, and the addresses of streams, which carry your
  IP address.
- `crash-<time>.log`: the report of a crash, the last five kept. The next
  start offers to report it, in a new GitHub issue that you read and send
  yourself.
- `memory.log` and `heap-<time>.pprof`, only while you
  [record memory use](settings.md#about): a line each minute of how much
  memory MixMusic uses, its Go heap's and the whole app's as the system
  tells it, and profiles of the Go heap, the last five kept, which tell
  where in MixMusic's code its memory was taken, and how much. They hold
  only how MixMusic uses its memory: nothing of your music, your
  library or your accounts. Report a problem tells of them, for you to
  attach.

### Sign-ins

Your Spotify sign-in, your Last.fm, ListenBrainz and Libre.fm connections, the sign-in to
your music server, the key of your YouTube Music session, the key of
[Identify a song](identify.md)'s service, your
[Spotify Soloist](how-it-works.md#spotify-soloist) API key, the password of your
[proxy](streams.md#a-proxy-of-your-own) and those of your
[network folders](local-music.md#add-a-network-folder), each under
`network-share-<ID>` (a guest's SMB share has none), are in the system's credential store, which
encrypts them for your account. A backup carries none of them, nor the
network folders, which stay this computer's on a restore. MixMusic never
sees your passwords but your music server's, your proxy's and your network
folders': you sign in on Google's, Spotify's, Last.fm's and Libre.fm's own pages. Your
music server's password, or its API key, is kept there for a Subsonic server, which
asks a token made of it with each request; Jellyfin's token in its place, and the token plex.tv lists for a Plex server, with the server's addresses, not your Plex account's, though for a server you own it may be the same. Signing in to YouTube Music
[with your browser](accounts.md#sign-in-with-your-browser) opens it with
a profile made for that sign-in alone, which MixMusic deletes once it took
the session; it never reads your own profiles.

Where the credential store can't keep a secret:

- **On Windows**, as in a session without credentials, the secret is
  encrypted for your Windows account with DPAPI, in
  `spotify-token.dpapi`, `lastfm.dpapi`, `listenbrainz.dpapi`,
  `librefm.dpapi`, `music-server.dpapi`, `youtube-session-key.dpapi`,
  `identify-key.dpapi`, `soloist-key.dpapi`, `proxy-password.dpapi` or
  `network-share-<ID>.dpapi` in the data folder.
- **On Linux without a Secret Service**, the secrets are in files only
  your user can read: `spotify-token.json`, `lastfm.json`,
  `listenbrainz.json`, `librefm.json`, `music-server.json`,
  `youtube-session.json`, `identify-key.json`, `soloist-key.json`,
  `proxy-password.json` and
  `network-share-<ID>.json`.
- Once the store can keep them, MixMusic moves them into it, and deletes
  the files.

## What each feature sends where

| Feature | Goes to | What it sends |
|---|---|---|
| [Internet radio](radio.md): finding stations, only on the Radio page | Radio Browser's servers (`<name>.api.radio-browser.info`), found by a DNS lookup of `all.api.radio-browser.info`, or, with a proxy or DNS over HTTPS chosen, or when the lookup fails, by its page `https://all.api.radio-browser.info/json/servers` | the words you search by, with a User-Agent that names MixMusic and its version, and the station's ID when you start a station of the directory, which counts the play there. Nothing is kept of its answers, and no account or cookie goes. Showing its results also loads each station's logo from the host that station names, as covers load, which keeps them in the cache |
| [Internet radio](radio.md): playing a station | the station's own server, wherever its stream is | what any player sends: the request for the stream with MixMusic's User-Agent and `Icy-MetaData: 1`, and your IP address. A station sees you listen, as its operator's server does. Nothing of your accounts, and no cookie |
| Browsing YouTube Music: search, home, explore, pages | YouTube Music (`music.youtube.com`) | what you search and open, with a visitor ID YouTube gave (cleared when you sign in or out, switch accounts or channels, or turn YouTube Music off), and the country of [Settings › Accounts › YouTube Music](accounts.md#the-country-of-its-content), your computer's region at first; signed in, your session's cookies |
| Searching YouTube itself, with the YouTube choice of search | YouTube (`www.youtube.com`) | what you search, as a visitor with no account: no cookies and no visitor ID |
| Your YouTube Music library, once you sign in | YouTube Music | the likes, dislikes, saves, playlists and follows you make |
| New releases of the artists you follow | YouTube Music, and Spotify once you sign in | the artists' IDs, to read their pages or lists of albums, at most every 12 hours each |
| The audio of a track | YouTube's player API (`www.youtube.com`) and media servers; yt-dlp, which asks YouTube too | the video's ID, signed out |
| The audio of a track as your account: each track with "Play audio as your account" on Every track; with Only when YouTube asks to sign in, a track YouTube asks to sign in to play once the signed-out ways found nothing; with it Off, a track you choose **play as your account** for in its toast, once | yt-dlp, which asks YouTube (`www.youtube.com`, `music.youtube.com`) | the video's ID, with your YouTube Music session's cookies, in a file of yours alone that goes once yt-dlp ran |
| Your YouTube Music history, signed in, while "Add what you play to your YouTube Music history" is on | YouTube Music | the tracks you play, once they played a while, and how far you got in episodes |
| Skip songs made with AI, while it's on | YouTube (`www.youtube.com`), signed out | the video's ID, once a video |
| [Comments](playing-music.md#comments), only while they show, and the likes, credits and concerts of [Track info](playing-music.md#track-info), only while it shows | YouTube (`www.youtube.com`), signed out | the video ID of the track that plays, or of the track Track info tells of, or of its recording there, for the page of its video, once a video and again with a refresh; then, as you scroll and open replies, the tokens of the pages of comments and replies that YouTube's answers gave. MixMusic reads comments only: it posts no comment, reply or vote, and sends nothing of your accounts |
| Skip the parts SponsorBlock marks, while it's on | SponsorBlock (`sponsor.ajay.app`), or the mirror you name | only the first 4 characters of the SHA-256 hash of the video's ID, once a video, never the ID: SponsorBlock answers with the parts of all the videos whose hash starts so, some 65,000 of them, and MixMusic keeps the video's. Nothing is sent of what you skip |
| Show dislike estimates, while it's on in Settings › Playback › Track info, and only while Track info shows | Return YouTube Dislike (`returnyoutubedislikeapi.com`) | only the video's ID of a YouTube track, once a video a day, when you open its Track info: no account, key or cookie, and nothing of what you play, search or like. It is a service run by others, not YouTube, and its numbers are estimates |
| [DNS over HTTPS](streams.md#dns-over-https), while it's on in Settings › Desktop › Network | the resolver you chose: Cloudflare (`cloudflare-dns.com`), Google (`dns.google`), Quad9 (`dns.quad9.net`), AdGuard's resolver that filters nothing (`unfiltered.adguard-dns.com`), or the one whose address you gave | the name of each host MixMusic connects to, as `music.youtube.com`, `api.spotify.com` or your music server's, asking for its IPv4 and IPv6 addresses, from your IP address: that resolver sees every name, and no resolver else does, but never the pages, the songs or what you do with them. No account, key or cookie. With it Off, the system's DNS sees the names. A name of your own network (one without a dot, or ending in `.local`, `.lan`, `.home.arpa` or `.internal`), an IP address and a proxy's name go to the system's DNS; so do yt-dlp's and the web pages' |
| [Identify a song](identify.md), only once you start a take | AudD (`api.audd.io`) or ACRCloud (your project's host, as `identify-eu-west-1.acrcloud.com`): the service of your key alone | the sound the take heard, of this computer, of the microphone, of what MixMusic played or of a file, as a WAV file of 16 kHz mono: 4 seconds of it, then 8 and 12 with all of it until the service names the song, a second apart at least; of a file, 12 seconds from 30 seconds in, then 12 from its middle. Of the microphone, the room around your computer as it sounded during the take, voices included. With it, your key: AudD's API token, or ACRCloud's access key, the time, and a signature made with your access secret, which never leaves your computer. Silence is never sent, nor anything before you start a take or after it ends |
| Covers of songs [Identify a song](identify.md) named | Apple's image servers (`mzstatic.com`) and Spotify's (`i.scdn.co`), the hosts AudD names them on | the image asked for |
| Covers, and the pictures of the authors of comments | the image servers of YouTube, Google and Spotify | the image asked for |
| Spotify, once you sign in | Spotify (`accounts.spotify.com`, `api.spotify.com`, and with a web session `open.spotify.com` for the token and server time and `api-partner.spotify.com`) | what you search and open, your library's changes, and the commands of what plays |
| Spotify in MixMusic | Spotify's player, loaded from `sdk.scdn.co` | what Spotify's own player sends |
| Spotify web session (`sp_dc`), for the TOTP secret | GitHub Gist (`gist.githubusercontent.com`, with `api.github.com` as fallback) | a request for the current TOTP secret, at most every 6 hours, or once more if Spotify rejects a cached secret. Nothing else is sent |
| Spotify web session (`sp_dc`), when Spotify rotates a query hash | GitHub Pages (`francescograzioso.github.io`) | a request for the persisted-query hash list after Spotify answers `PersistedQueryNotFound`, at most every 5 minutes. Nothing else is sent |
| Lyrics, from the [sources](lyrics.md#choose-and-order-the-sources) on in Settings › Playback › Lyrics, one at a time in their order, until one has synced lyrics | Better Lyrics (`api.betterlyrics.org`) | the title, first artist, album and length of the track that plays, once it has an album and a length |
| Lyrics, the same way, for every track that plays while [Show lyrics in media controls](desktop.md#lyrics-in-the-media-controls), a phone's [Show lyrics in the notification and on the lock screen](desktop.md#on-phones-and-tablets), which is on at first, or [Read the lyrics as they're sung](playing-music.md#what-your-screen-reader-says) is on, not only while a lyrics view is open, and for the track that plays as you ask for its line with Say this line of the lyrics | the sources above; for a phone's notification also those after them, until one that asks for no linked credit has synced lyrics | what they get above |
| Lyrics, the same way | Unison (`unison.betterlyrics.org`) | the video ID of the track that plays, or, without one, its title, artists, album and length |
| Lyrics, the same way | lrc.red (`lrc.red`) | the track's ISRC when known, or its title and first artist |
| Lyrics, the same way | Spotify (`spclient.wg.spotify.com`) | the Spotify track ID, only while signed in with a Spotify web session (`sp_dc`) |
| Lyrics, the same way | LRCLIB (`lrclib.net`) | the title, artists, album and length of the track that plays; of a music video, its song's |
| Lyrics, the same way | QQ Music (`c.y.qq.com`) | the title and first artist of the track that plays |
| Lyrics, the same way | a source a [plugin](plugins.md#lyrics-sources) adds, and wherever the plugin sends it | the track that plays, as plugins see it, with its ID, title, artists, album, length and ISRC, and the title and first artist it's looked up by, with its video ID and Spotify ID where known |
| [Lyrics timed to a music video](lyrics.md#music-videos), while "Time lyrics to music videos" is on | YouTube's player API (`www.youtube.com`) and media servers, signed out | the video IDs of the music video and of its song, once a video, for stretches of their audio: of the song, only those compared. No play is reported |
| [A song's music video](playing-music.md#music-videos-of-songs), while "Show the music video of songs" is on, and as [the switch between Song and Video](playing-music.md#song-or-video) shows, on the now playing page, in the full-screen player or in a phone's now playing sheet | YouTube Music | the video ID of the song that plays, and its title and artists for searches of videos, once a song, to find its official video: up to four requests, one more for a video listed as a podcast episode, and a few more in a country the song isn't out in. What was found is kept, a video for 180 days, that there is none for 7. The picture and the stretches of audio compared come from YouTube as other pictures do. Nothing is sent while the setting is off and none of the three shows |
| [The song of an official music video](playing-music.md#song-or-video), as it plays, comes next or is [fetched ahead](library.md#the-offline-cache), while "Show the video of music videos" is off, or as you choose Song or Video | YouTube Music | the video ID of its song, where the video's row named it, or the title and first artist, for a search of songs; of a song whose video you choose, its video ID, title and artists. Once a video or a song |
| [Song or Video at the same point of the music](playing-music.md#song-or-video), as you choose one, the settings swap them, or an official video plays as its song, where the song's start in its video isn't known yet; not for a queue held aside, nor for the video a song that can't play goes back to | YouTube's player API (`www.youtube.com`) and media servers, signed out | the video IDs of the music video and of its song, once a pair, for stretches of their audio: of the song, only those compared, which you play from there already. No play is reported. Nothing offline |
| Lyrics, the same way | YouTube Music | the video ID of the track that plays, or of its recording there |
| Lyrics, the same way, and the transcript of a podcast episode | YouTube (`www.youtube.com`), signed out | the video ID of the track that plays, or of its recording there, for its captions |
| Lyrics, the same way | YouTube (`www.youtube.com`), signed out | the video ID of the track that plays, or of its recording there, for its description and top comments |
| [Search by title and artist…](lyrics.md#pick-another-source), when you search | every source on, at once | the title and artist you give, with the album and length of the track that plays (YouTube video & comments searches YouTube signed out by the title and first artist and reads the descriptions and top comments of up to 3 matching videos); Spotify, YouTube Music and YouTube captions get the track's own Spotify ID or video ID, as above; a plugin's source gets the track that plays too |
| Lyrics of a track on this computer | the sources on, but YouTube captions and YouTube video & comments | its title, artists, album and length, as its tags tell, unless they name no artist or [its file holds synced lyrics](lyrics.md#songs-on-this-computer); never its file, nor the lyrics it holds. A plugin's source gets the track as plugins see it, as above |
| [Check downloaded playlists for new songs](library.md#checking-for-them-in-the-background), while it's on (off at first) | YouTube Music (`music.youtube.com`), as when you open the playlist or album, signed in if you are; Spotify (`api.spotify.com`, or its web session's hosts) for a Spotify one, signed in | the ID of each playlist or album you downloaded, to read it whole as its page does: one request for every 100 songs of a YouTube Music playlist, and its pages, at least 400 ms apart, one playlist at a time with 20 seconds between playlists. Every 12 hours while MixMusic runs, and at start, once the network is up, when 6 hours or more passed since the last full check. Nothing is sent while a private session is on, you're offline, the connection is metered without Download on metered connections, or YouTube turns requests down. Mixes need no request |
| Lyrics of your downloads, and of the tracks fetched ahead | the sources on, as for a track that plays | what a track that plays sends, as each download is done, once for each song downloaded before, and as each track is fetched ahead: one at a time, at least 3 seconds apart |
| Translate, or romanized Arabic, while it's on beside the lyrics | Unison, which has Google translate them | the lyrics of the track that plays, with its video ID |
| Translate, while it's on beside the lyrics and you chose a [plugin's translator](plugins.md#lyrics-translators) in Settings › Playback › Lyrics › Translate with | that plugin, and wherever it sends them, in Unison's place | the lines of the lyrics of the track that plays, their language, the language they go into, and the track's title and first artist: no video ID. MixMusic sends lyrics nowhere itself and ships no translation service; a plugin that translates sees them, and what it does with them is its own, as its description says |
| Romaji, the first time you turn it on | GitHub | a download of the dictionary of kanji readings; the lyrics stay on your computer |
| [Automix](audio-engine.md#automix), while it's on | the sources of lyrics above, the same way | the same details of the song that plays next, to tell when it sings, beside the one playing. Its audio is measured on your computer, from what is downloaded to play it: nothing is sent, nor fetched for it |
| Find new music through ListenBrainz, while it's on in Settings › Playback › Sound and Autoplay plays is Balanced or Discover, and never in a [private session](accounts.md#private-session) | MusicBrainz (`musicbrainz.org`) and ListenBrainz (`api.listenbrainz.org`) | the names and genres of up to 2 artists you play most, never your history. MusicBrainz gets each artist's name, to find it, then its MusicBrainz ID, for its genres, and the IDs of the recordings ListenBrainz gave, to tell what they are; ListenBrainz gets the MusicBrainz ID of an artist, or up to 2 genres, to find recordings. No account, key or cookie, at most one request a second to each (to MusicBrainz, counting the genre lookups of Stats), with MixMusic's name, version and address, and answers kept for a day |
| [Top genres](library.md#top-genres) of Stats and Your year | MusicBrainz (`musicbrainz.org`) | the names of the artists you played, each once, the most played of what Stats shows first, to find them, and the MusicBrainz ID of each found, for its genres; at most one request a second, never while the network is gone, with MixMusic's name and version |
| Last.fm, once you connect it | Last.fm | the title, artists, album and length of what you play, and when, and, while Show what plays now on Last.fm is on, what plays now; with Send likes as loves on, the songs you like and unlike |
| ListenBrainz, once you connect it | ListenBrainz (`api.listenbrainz.org`), or the server you name | the title, first artist, album and length of what you play, and when, that MixMusic sent it, and for YouTube Music and Spotify tracks the service, the track's page, and Spotify's address and the ISRC where known; with Send likes as loves on, the songs you like and unlike, and the title, artist and album of a song looked up for its love |
| Libre.fm, once you connect it | Libre.fm (`libre.fm`), or the GNU FM server you name | the title, first artist, album and length of what you play, and when; with Send likes as loves on, the songs you like and unlike |
| Your music server, once you sign in | the address you give, alone, or the one of your Plex server that answers, through Plex's relay, and so Plex's servers, when no other does | your sign-in, what you search and open, the stars of what you like, what you play, as now playing and plays with their times (Plex's, without them), and the requests of its audio and covers |
| [Sign in with Plex](music-server.md#with-plex), as you sign in, and once none of your own server's addresses answers | plex.tv (`plex.tv`, `clients.plex.tv`) | a request for a code, then once a second whether it was typed, until it was, it ran out or you cancel; then, with your account's token, your user name and the list of the servers you reach; later, with your server's token, that list again, once none of the addresses kept of a server you own answers. Each request names the app MixMusic, its version, your system, as Windows, and an ID this install made up, which plex.tv lists in your account's Authorized Devices. Nothing of what you search, open or play |
| A [network folder](local-music.md#add-a-network-folder) of WebDAV or Nextcloud, once you add it | its server alone, at the address you give: your password goes to that host and no other, over https, or plain http to a private address, of a local network, checked at each connection and never through a proxy: a device of another local network answering to the server's name or address could still receive it, which https prevents | your user name and password with each request, the listings of its folders, and requests of parts of its files: the head and tail of each new or changed one as it's read, the whole of one you play. Nothing is written to it, and it hears nothing of what you play or like but the files you play |
| A [network folder](local-music.md#add-a-network-folder) of SMB, once you add it | its server alone, at the address you give, which MixMusic connects to itself, port 445 unless the address names another, never through your system's own SMB client nor as your computer's account: on your local network, signed, and encrypted where the server can; off it, only a server of SMB 3.1.1 that encrypts, checked before the sign-in goes and at each connection; a guest's on your local network alone. The sign-in itself isn't encrypted, and a device of another network answering to the server's name, as on a café's network, could still receive it. Its IP address in place of its name stops only a device answering to the name, as a device of another network using the same addresses can take the address too: read it as a guest, or reach it through a VPN, with your network on addresses the networks you join don't use | your user name, its domain if you typed one, and an NTLMv2 answer made of your password, which anyone watching the network could try to guess a weak password from, never the password itself nor your computer's name; or as a guest nothing of yours. Then the listings of its folders, and reads of parts of its files: the head and tail of each new or changed one as it's read, the whole of one you play. Nothing is written to it, and it hears nothing of what you play or like but the files you play |
| Discord, unless you turn it off in Settings › Desktop, or in Settings › Accounts on a phone or a tablet | the Discord app on your computer, or on your phone or tablet through Discord's Social SDK, in the builds that have it: by the Discord app on Android, and on an iPhone or an iPad by Discord's own servers, as the Discord account you linked there, whose tokens stay in the device's Keychain until you unlink it | the title, artists, album and cover address of what plays, and its times, as you choose them; with the artist's picture, its address from their page on the service, which MixMusic asks YouTube Music or Spotify for, once for each artist; with a button, its label and the link you chose: the track's, artist's or album's page on its service, or your own; with a picture of your own, its link; with `{speed}` or `{quality}`, the speed and the format and bitrate of what plays |
| Casting | the cast device you choose, on your network | the title, artist and cover of what plays; the device fetches the audio from MixMusic while you cast, that of your music server too, whose address and sign-in it never gets |
| AI assistants, while you let them control MixMusic | the assistant on your computer, and from it the AI model it uses, which may be on the internet | what plays and the queue, the results of its searches, and the names of your playlists and mixes, as it asks for them |
| Remote control, with a computer paired | that computer's MixMusic, on your network, encrypted | what plays, the volume, shuffle, repeat, whether the track is liked, the next 40 tracks, the names of your sound outputs and of the cast devices found, and the commands; when you move what plays to it, or it moves what plays here there, the queue, with the tags of your music files, never their paths; when a phone paired asks for your YouTube Music sign-in and you allow it, the cookies of that session, to that phone alone |
| Listen with friends, while you host a room | each guest's MixMusic, on your network, or over the internet while you let friends outside it join, encrypted, once it proved the code or the link | your name in rooms, what plays, where it is and its volume, and up to 1,000 tracks of the queue, with the tags of your music files, never their paths or their audio; the room's chat, the messages and reactions of each member, yours too, with their names in rooms, to the room's members alone, and the last 50 messages to a guest that joins; before a guest joins, who hosts, what plays and how many listen; the room's announcement tells your name in rooms to the whole network |
| Listen with friends, while you're in a room | the host's MixMusic, on your network, or over the internet at the address its link names, encrypted | your name in rooms, when each track is ready, and the messages you write in the room's chat and your reactions, which the host passes on to the room's members alone |
| Listen with friends, while you let friends outside your network join | your router | a request to forward one TCP port, the room's, to your computer, by UPnP, NAT-PMP or PCP, and to let it in at your IPv6 address, renewed while the room lasts and removed as it ends; your invite link, which anyone it reaches can read, carries your router's internet address and the room's port, and your computer's IPv6 address, a temporary one, never one made of its hardware address, or the address you typed for invites in their place |
| Headphones, when Choose… first opens | GitHub (`raw.githubusercontent.com`, AutoEq's `results` folder) | a request for the list of profiles, checked again with its ETag once 7 days went by; and, as you pick one, a download of its `ParametricEQ.txt`, never fetched again. Nothing else is sent |
| Checks for updates, unless you turn them off in Settings › About | GitHub | a request for the newest release, and its download when you install it; when GitHub's download address fails, a request to GitHub's API for the newest release and a download from the release's own address |
| yt-dlp, when you install or update it | GitHub | a request for the version of yt-dlp's latest release, from its page or GitHub's API, and a download of it |
| [Spotify Soloist](how-it-works.md#spotify-soloist), once you install it | Spotify (`soloist-builds.spotifycdn.com`) | a download of its build for your system, and, while it is installed, a request once a week, or once a day in its last 30 days and after a download that failed, that asks for a newer one. Nothing of you or your account |
| Spotify Soloist, while it runs | your network, and Spotify | its name there, MixMusic, for Spotify's apps to find it, and what Soloist itself sends Spotify, under Spotify's terms |
| The marketplace, when you open it | GitHub | a download of the registry, and of the add-ons you install |
| Knowing whether the network answers | YouTube and Spotify | a request over HTTPS for an empty answer |

- **A [private session](accounts.md#private-session)**, while it's on,
  sends no play to your YouTube Music history, Last.fm, ListenBrainz,
  Libre.fm, your music server or Discord, and searches YouTube Music
  signed out, as a visitor with no cookies and no visitor ID. Spotify
  still keeps its own history of what it plays. The
  [check of the downloaded playlists](library.md#checking-for-them-in-the-background)
  waits while it's on.
- **Plugins** can send what they like: a plugin's permissions are shown
  to you, not enforced, which is why MixMusic asks you to trust a plugin
  before it enables it. A plugin can also open a connection to an app on
  this computer, as OpenRGB's server, and to no other computer, but only to
  a port you allowed it, asked the first time and kept until you take it
  back in Settings › Plugins: MixMusic itself sends nothing to OpenRGB.
- **Songs' own clips**, from a plugin that gives them, with Show moving
  covers on: MixMusic hands the plugin the song that plays, its title,
  artists, album, length, cover and ID, as plugins see what plays, and
  fetches the clip once a song from the server of the https address the
  plugin gives. What the plugin sends its own service is up to it. Settings › Playback › Moving covers names the plugins, and
  Show songs' and albums' clips turns them off.
- **Albums' own clips**, from a plugin that gives them, with Show moving
  covers on: MixMusic hands the plugin the title, artists, album and
  length of the song that plays, once an album, and fetches the clip once
  from the server of the https address the plugin gives. It sends nothing
  with moving covers off, nor on data saver, a metered connection or
  offline, and ships no source of albums' clips itself. What the plugin
  sends its own service is up to it. The same row names the plugins and
  turns them off.
- **A playlist someone else made on Spotify**, when you copy it into a
  mix through a plugin that reads such playlists: MixMusic hands the
  plugin the playlist's ID and link, and its name, owner and number of
  tracks where it knows them, nothing of your account, and imports the
  songs the plugin gives. What the plugin asks its own service is up to
  it. The playlist's page names the plugins.
- **Report a problem**, in Settings › About, opens a new GitHub issue in
  your browser, with your version, system, tools, theme and plugins
  filled in. Nothing goes until you send it yourself.

## What stays on your computer

- Your settings, your library, your history and your searches.
- The [music on this computer](local-music.md#privacy): MixMusic plays it
  from its files, and sends no file anywhere. Last.fm, ListenBrainz,
  Libre.fm and Discord hear of what plays as of any track, as their
  settings say.
- Latin letters for lyrics, Japanese romaji included: MixMusic makes them
  itself, and sends no lyrics for them. Only Arabic's come from Unison,
  while romanize is on.
- The audio: the offline cache, the downloads (their folder also holds a downloaded episode's description, beside its audio), and on Windows what the
  visualizer, or a moving cover that follows the beat, hears of Spotify
  through Windows' process loopback, which hears only Spotify's app. On
  macOS it hears Spotify in MixMusic through a process tap of MixMusic's
  own web views, which macOS lets it do once you allowed it to record what
  other apps play. MixMusic analyzes that audio in memory, and never
  records or sends it. Of what MixMusic
  hears, only a take of [Identify a song](identify.md) leaves your
  computer: it hears this computer, the microphone, what MixMusic played
  last, or a file, only while a take you started runs, and sends that
  sound to the service of your key, as the table above tells. MixMusic
  keeps the last 12 seconds its own player played in memory for it, and
  never writes them to disk.
- The microphone: MixMusic opens it only for a take of Identify a song
  whose source is the microphone, which you start, and closes it as the
  take ends: on a song named, on Cancel, as the sheet closes, and as the
  app goes to the background. It asks for it then, and never before:
  macOS, iOS and Android ask you the first time, and Windows lets desktop
  apps have it while Settings › Privacy & security › Microphone does. What it hears stays in memory, at most the last 12
  seconds of it, goes to the service of your key alone, and is gone once
  the take ends: MixMusic never writes it to disk.
- The log and the crash reports, until you choose to send one.

## Clear, move or reset

- **Your history:** the library's history page clears what you played,
  and the plays the stats count. Library › Identified › Clear identified
  songs forgets the songs [Identify a song](identify.md) named, and
  Settings › Playback › Identify a song › Remove its key.
- **The cache:** Settings › Playback › Offline cache › Clear tracks and
  Clear covers. A downloaded song keeps its cover in the system's media
  controls, the notification of a track that starts and Now playing for
  overlays, even offline and after Clear covers: they read the cover from
  the music on this computer first, then from the copy a download keeps in
  the downloads folder, and only then from the covers in the cache. A
  downloads folder on a drive that isn't plugged in falls back to those.
- **A sign-in:** signing out of a service in Settings › Accounts deletes
  its sign-in.
- **Your settings:** Settings › Desktop › Reset settings puts back the
  settings of a new install. Your accounts, library and add-ons stay.
- **The downloads:** Settings › Playback › Downloads › Folder moves them
  to another folder, with what they hold.
- **Everything:** sign out of each service, quit MixMusic, then delete
  the data, cache, logs and downloads folders above.

**To bring your data to another copy**, as to another computer or into
the Flatpak, [back it up](#back-up-and-restore) there and restore the
file here. By hand, quit both copies, copy `settings.json`, `library.json`,
`plays.jsonl`, `local-copies.json`, `queue.json`, `queues.json`, `positions.json` and the
`addons`, `mix-covers` and `fonts` folders into the other copy's data folder, and sign in to your accounts again
there: sign-ins stay in the credential store of the computer they were
made on. Both must be quit, because a running MixMusic keeps
`library.json` and most other files in memory and writes over a copied
one at its next save. The cache folder is safe to leave out, as is `bin/`
(MixMusic downloads its yt-dlp again) and `soloist/`. `remote.json` is no use on the
other computer, as its key stays in the credential store, and `mcp.json`
is made anew each time the assistants' port turns on.

**To keep everything in one folder**, as for a portable copy or a test
run, start MixMusic with the environment variable
`MIXMUSIC_DATA_DIR` set to a folder: it keeps its data, cache, logs,
downloads and automatic backups in the `data`, `cache`, `logs`,
`downloads` and `backups` folders inside.

## Back up and restore

Settings › Desktop › Backups, and **Back up MixMusic** and **Restore a
backup** in the command palette. On a phone or a tablet they are in
Settings › About › Backups: **Back up…** hands the file to the system's
picker of places (Files on iPhone and iPad, the storage access framework
on Android), where you choose Google Drive, iCloud Drive or a folder of
the phone, and **Restore…** opens a backup from that picker. MixMusic
signs in nowhere for it. The same parts are ticked, and a phone has no
automatic backups to a folder. After a restore, close MixMusic in your
recent apps and open it again to swap it in.

- **Back up…** saves a file, "MixMusic backup" and the day, where you
  choose. You tick what it holds: your **library** (liked and disliked
  songs, mixes and their covers, the history and the plays Stats counts,
  searches, followed artists and podcasts, linked copies of your
  songs, and what autoplay learned), your **settings**, your **add-ons** with what plugins keep, the
  **queue and episode positions**, and a **list of downloads**, without
  their audio.
- **Never in a backup**: your sign-ins and the files that stand in for
  the credential store, remote control's pairings and key, the AI
  assistants' key, the scrobbles still to send (they would be sent
  twice), the index of your music, yt-dlp, Spotify Soloist, the cache, the logs and any
  audio. A backup holds your history: keep it where only you can read it.
- The file is a zip. Its `manifest.json` tells the version of the format
  and of MixMusic that made it, when, on which system, the folders of
  music and downloads it came from, and each file's size and SHA-256.
- **Restore…** checks the file first: one from a newer MixMusic, one that
  is damaged, larger than 512 MB or that unpacks to more than 2 GB, or
  with a file that would land outside the data folder, is refused, saying
  which. One of an older format is brought up to date.
- Its preview tells when the backup was made, by which version, on which
  system, and what each part holds, for you to tick what comes back. The
  library either replaces the one here, or, with **Add to my library**,
  joins it: likes, mixes and follows are joined, a mix both hold keeps the
  copy changed last, the history is merged by time, the plays of Stats
  are all kept, and a like or a dislike here stays as it is. The preview
  counts what that adds.
- What you tick replaces what is here once MixMusic restarts, before
  anything opens it. Should a file fail to swap, every file goes back,
  and a notice says why. **Undo the last restore** puts back what the
  last restore replaced, as it was then.
- This computer keeps its own folders of downloads, music and backups, the
  folders it leaves out of the library, if any,
  whether you dismissed Home's offer to install a missing yt-dlp,
  its yt-dlp and JavaScript runtime, its colours, its output device and
  its Spotify device, and its network settings (the proxy, the IP version
  and DNS over HTTPS), so a computer's proxy never lands on a phone.
  A phone, a tablet or a TV keeps its own volume, and a computer that
  restores one of theirs does too.
  Plugins come back switched off, for you to trust
  them again. Sign in to your accounts again on another computer: sign-ins
  stay in the credential store of the computer they were made on.
- **Music on another computer**: your songs are known by where their
  files are. When the backup's folders of music aren't this computer's,
  the restore asks which folder here holds each, filled in where their
  names match, whatever their case, and Windows' paths become those of
  macOS or Linux. Likes, mixes, the history and the queue then find the
  songs there; those without a folder show as missing.
- **Download again**: with the list of downloads, a restore offers to
  download the songs again. Albums, playlists and mixes downloaded whole
  go on taking in their new songs.

**Back up automatically** makes a backup daily, weekly, monthly or each
time MixMusic quits. Off at first. One missed while MixMusic was closed
is made a moment after it starts, and none is made while nothing
changed. They go to "MixMusic backups" in your Documents folder, or the
folder you choose: the Flatpak asks for one. **Keep** keeps the last 3,
5 (at first), 10, 15 or 30 backups, all of them, or one file written
over, and deletes only the backups it made. A folder that is missing,
read-only, full or that the Flatpak no longer reaches shows an error,
with a notice, and MixMusic tries again at its next start. A folder that
OneDrive, iCloud Drive, Dropbox or Nextcloud syncs keeps a copy of your
backups off this computer.
