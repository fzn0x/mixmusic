# Music on this computer
<!-- docs: group=using order=25 -->

MixMusic plays the music files on your computer beside Spotify and YouTube Music: in one library, one search and one queue. It plays them from their files, and uploads nothing.

Your own recordings, the albums you bought, a folder of live sets: add the
folders they're in, or open the files, and they play as any track does,
with the equalizer, crossfade, speed and the visualizer of
[the audio engine](audio-engine.md).

## Add a folder

Settings › Playback › Music on this computer, or the add a folder button of
Library › On this computer, opens your system's folder picker. MixMusic
reads the folder and the folders in it, and keeps what it finds:

- **Folders** lists each folder with how many tracks it holds, how many
  files it skipped, files of kinds it can't play or broken, how many
  folders in it can't be read, as one MixMusic isn't allowed to read, and
  how many [cue sheets](#albums-kept-as-one-file) it skipped, and why.
- **Remove** takes a folder out of the library. Its files stay where they
  are, and its tracks stay in your mixes, greyed.
- **Leave out a folder** picks folders inside one, as a folder of sound
  samples, as many as you want: see [Leave things out](#leave-things-out).
- **Rescan** reads the folders again now. MixMusic also reads them as it
  starts, quietly, and when you add or remove one.

A folder that is a link, a symbolic link or on Windows a directory
junction, is read at the folder it points to, and keeps the path you added.
Links inside a folder aren't followed, so a link to a parent folder makes
no loop. A folder added twice, by its path and by a link to it, counts
once. A link to a folder dropped on the window, or opened, plays its music
as the folder would, and on Linux a folder that is a link is watched for
changes where it points to.

A scan reads only what changed: a file new to it, or one whose size or
time of change differs from the last scan. A library of thousands of
files is read whole once, then in moments.

While MixMusic runs, it watches the folders: a file you add, change,
rename or remove in them shows in the library within a few seconds,
without a scan, and a folder you copy in is read once, as the copy
settles. Where it can't watch a folder, Settings says why, under the
folders: one on a network drive, whose server may not tell of what other
computers change; on Windows, one on a removable drive, which a watch
would keep from being ejected; on Linux, one past the system's limit on
watched folders, `fs.inotify.max_user_watches`. For such a folder,
rescan, or start MixMusic again, to see what
you added. A folder on a network drive is read again on a timer too,
every 15 minutes at first: **Rescan network folders**, which shows under
the folders once one is on a network drive, sets it to every 5, 15 or 60
minutes, or Off. Like a rescan, it reads only the files that changed,
and only in the folders on a network drive, so the drives of this
computer aren't woken. It waits while your system says it has no
network: on Linux, that's while there's no default route, as on a
network without a gateway. A folder whose server takes longer than 5
seconds to answer, as one waking up, is read once it answers, and the
library doesn't wait on one that doesn't. A folder on a network drive that
wasn't there as MixMusic started, or as you added it, as when its server
was off, is read within 30 seconds of its return; one that goes away
later is read again at its next timed scan. Hidden folders, whose names start with a dot, are passed
over. Files and folders play whatever their names hold, even names that
aren't valid UTF-8, as on some Linux drives: MixMusic keeps their paths
in base64, so that they name the same files after a restart.

## Add a network folder

A folder of music on a server, as a NAS's, can be added without your
system mounting it: **add a network folder**, beside add a folder in
Settings › Playback › Music on this computer, takes a WebDAV folder, your
files on a Nextcloud server, or a folder of an SMB share, as a NAS's or a
computer's shared folder. Type:

- **Address**: the WebDAV folder's, as `https://nas.example.com/dav/music`,
  or for Nextcloud its own address, as `https://cloud.example.com`, where
  MixMusic finds your files at `remote.php/dav/files/<user>/`, the WebDAV
  address Nextcloud documents, or, where you sign in by another name than
  your user ID, as an email, at its older `remote.php/webdav/`.
  Nextcloud's own pages, as
  `https://cloud.example.com/index.php/apps/files`, work too. For SMB, the
  share's, as `smb://nas/music`, or `smb://nas/music/Albums` for a folder
  in it, or as Windows' Explorer copies it, `\\nas\music`; a port other
  than 445 goes after the server's name, as `smb://nas:4450/music`.
- **User name** and **Password**. Nextcloud asks apps other than its own
  to sign in with an app password: make one in its Settings › Security.
  An SMB share's user may name its domain, as `WORKGROUP\alice`.

**Add** checks the folder first, and says why it can't read it: the
server doesn't answer, it refuses the user name or the password, its
certificate isn't one your computer trusts (a NAS's own, self-signed
certificate isn't: add it to your system's trusted certificates, or use
its address of plain http on your network), it sends MixMusic to another
address, or it has no WebDAV folder there. Plain http works only on your
local network, as with a [music server](music-server.md#sign-in): the
form warns that the password travels unencrypted. Over plain http,
MixMusic sends it only to a private address, of a local network, which
it checks at each connection, and never through a proxy, which could
read it. That isn't your own network alone: a device of another local
network that answers to the server's name or address, as on a hotel's or
a guest network, can still receive it. Use https where your server
offers it.

The folder then shows with the others, by its server and path, as
`nas.example.com/dav/music`, with how many tracks it holds, and is read as
a folder of this computer is: its folders listed, and of each file only
its head and tail, where its tags, cover and length are, fetched by
ranges, so that a scan doesn't download your music. A scan after reads
only the files whose size, time or version (their ETag) changed. Nothing
on the server tells MixMusic of changes, so a network folder is read again
on the timer of **Rescan network folders**, every 15 minutes at first,
while the network is there, and when you rescan.

Its tracks play from the server, streamed into the engine as a file is
read, seeking by ranges. A song played whole goes into the
[offline cache](library.md#the-offline-cache), if it's an MP3, FLAC, WAV,
M4A, Ogg or Opus file and smaller than 96 MB, as long as the server keeps
that version of it, so it plays again, and shows, while the server
doesn't answer. Other kinds, as AIFF or WebM, play without being kept.
Files of 96 MB and more, as a mix in FLAC of a quarter of an hour, and
those whose size the server doesn't tell, play a part at a time, without
being kept. A server of your local network, as a NAS, plays while the
internet is gone, once it answers; away from it, its tracks are passed
over, as streams are.

When the server doesn't answer, refuses the password, or its folder is
gone, the folder's row says why, and its tracks the cache doesn't hold
show greyed, saying so in the queue, as **Can't reach the share**, and the
queue passes over them. Playing one looks at the server again: once it
answers, the track plays and the folder is read again, without waiting
for the timer. A server that refused the password isn't asked again on
the timer, which would send the same password each time, as some servers
count tries against your account, until you type the password again or
rescan. **Change password** types the password again, and checks it
before it's kept; **remove** takes the folder out of the library and
forgets its password, as resetting the settings does, and its files stay
on the server.

A network folder's files aren't on this computer, so what works on a file
doesn't work on them: Show in Explorer, editing their tags, writing their
loudness, measuring it (their ReplayGain or R128 tags still count), casting
them, exporting them, a copy of a song standing in for another, playing in
place of a stream that fails, or the tracks of a
[cue sheet](#albums-kept-as-one-file): an album kept as one file there is
one track. A network folder is a computer's
alone: phones and tablets read their own folder of music.

### SMB shares

MixMusic reads an SMB share itself, over SMB 2 or 3: your system's own
client never opens it, so a share added here needs nothing mounted or
mapped, and MixMusic signs in with the user name and the password you
type alone, never as the account you're signed in to the computer with.
Each SMB file is read in parts, as a scan or the player asks for them,
and one played whole goes into the offline cache as a WebDAV folder's
does.

- **Signed, and encrypted where the server can.** A sign-in with a
  password is always signed, so that what the server answers can't be
  changed on the way, and MixMusic asks the server to encrypt. On your
  local network, a server that doesn't encrypt, as an older NAS of SMB 2,
  is still read, signed: anyone on the network could read the names and
  the music that pass. Off your local network, as through a VPN, MixMusic
  reads only a server that offers SMB 3.1.1 with encryption, and it checks
  that before it sends the sign-in; otherwise the folder says
  **doesn't offer SMB 3.1.1 with encryption**. It checks the address each
  connection reaches, so a laptop taken elsewhere reads no share there
  unencrypted.
- **The sign-in.** SMB signs in with NTLMv2, whose exchange isn't
  encrypted, even with a server that encrypts what follows: anyone on the
  network can watch it, as with the computer's own client, and a weak
  password could be guessed from it, so give the share a strong one. It
  goes to whatever answers to the server's name: on another network, as a
  café's or a hotel's, a device that answers to the name of your NAS, at
  an address of that network, or one that offers SMB 3.1.1 with
  encryption, could still receive your user name and that answer. The
  server's IP address in place of its name stops only a device that
  answers to the name: on a network that uses the same addresses as
  yours, as many do, a device there can take that address too. Where that
  matters, read the share as a guest, or reach it through a VPN, with
  your network on addresses the networks you join don't use.
- **A guest.** **Sign in as a guest**, shown for an SMB address, reads a
  share that asks for no password, with no user name or password typed,
  and keeps none. A guest's connection can be neither signed nor
  encrypted, so MixMusic makes one only to a server on your local network.
  A sign-in with your user name that the server turns into a guest's, as
  some servers do with a wrong password, is refused rather than read as a
  guest: check the user name and the password, or switch the guest on.
- **What it says.** Beside the problems of any network folder, **Add**
  says when the address isn't an SMB share's, when the server has no
  share or folder of its name, or doesn't answer as an SMB 2 or 3 server,
  as one of SMB 1 alone, which MixMusic doesn't read. For a guest, it
  says when the server **lets no guest in**, as the folder and a track
  that plays say too, once a server stops letting guests in: read the
  share with a user name and a password then.

## Leave things out

Settings › Playback › Music on this computer leaves out of the library
what you don't want in it, without touching the files:

- **Leave out a folder**, in a folder's row, picks folders inside it. A
  scan, and the watch of the folders, pass over them, and the folder's row
  lists each, with how many tracks it leaves out, and remove, which takes
  it back in: a scan then reads it.
- **Skip files shorter than** leaves out the tracks shorter than a length,
  from 15 seconds to 3 minutes, as voice memos and sound effects: Off
  leaves none out. It goes by the lengths MixMusic knows already, without
  reading the files again, and says how many tracks it leaves out.
- **Hide from library**, in the menu of a song on this computer, leaves
  out its file, with Undo. Settings lists the files hidden, under Hidden
  from library, each with show again.

What's left out shows nowhere in the library, Library › On this computer
and the search, but still plays where you put it, as in your mixes or the
queue. The settings keep it, as `leftOutFolders`, `skipShorter` and
`hiddenFiles` in `settings.json`.

## On phones and tablets

A phone or a tablet has folders of music you don't choose, and Library › On
this device shows their songs:

- **Android**: the device's Music folder, which you fill from a computer
  over USB or with another app, and the other folders of its shared
  storage, as Download, Notifications or a chat app's folder. Folders
  of Android's apps' data, photos and hidden folders are passed over, and a
  folder you add later is read at the next scan. MixMusic asks first: Allow shows
  Android's prompt. If you turned it down, allow it in Android's Settings
  › Apps › MixMusic › Permissions.
- **iPhone and iPad**: MixMusic's folder in the Files app, under On My
  iPhone or On My iPad. Put songs there, or use Add songs in MixMusic,
  which copies the songs you pick into it.

A song there says it comes from this device, in its row, in Track info and
in a failure's details, where a computer says this computer.

Settings › Playback › Music on this device shows each folder, with how
many tracks it holds, how many files it skipped and how many folders in
it can't be read, as on a computer, and the same ways. There is no folder
to add or remove there: the system decides where an app may read. On
Android, the switch of a folder leaves it out of the library, as
Recordings, with its calls and voice notes: MixMusic no longer reads it.
Turned on again, its songs are read anew, and count as added then.
Skip files shorter than and Hide from library work there as on a computer.

## Open files without a folder

Open music files…, in the [command palette](settings.md#the-command-palette)
or with Ctrl+O (⌘O on macOS), and open files in Library › On this
computer, choose files to play now, as a queue. Drop files on the window,
or a folder, and they play the same way, in the order of their names.
MixMusic keeps none of them in the library: they play as long as their
files are where they were, from the queue, your mixes or your liked
songs.

### Open with MixMusic

Your file manager offers MixMusic to open music files, in its Open with:
every kind [that plays](#what-plays), but `.mp4`, which mostly holds
video. MixMusic takes the place of no app that opens them now: on Windows
it's one more app of Open with, and on macOS the system's player stays
the one a double click opens. Files dropped on MixMusic's icon in the
Dock, and files given on its command line, of every kind the library
takes, open the same way.

They play as the files of Open music files do, up to 2,000, in the order
of their names, and the window shows. Files that come within half a
second of each other, as those of one Open with, play as one queue. With
MixMusic running, they go to it, rather than start it again. A Linux
package that isn't made with MyGo's build, as the Flatpak of Flathub and
the Nix package, lists the same kinds in its desktop entry.

## Library › On this computer

The [Library page](library.md#the-library-page)'s On this computer pivot
shows how many tracks your folders hold, and:

- **Songs:** every track, the [copies of one song](#copies-of-one-song)
  once, with Play, Shuffle and open files, a box that
  searches the list, and a Sort menu: the list's own order, by album and
  track number, Title, Artist, Length, Plays or Date added, newest first,
  the day MixMusic first found the file (or, for a file it knew before
  it kept that, the file's time of change). Reverse order, at the end of
  the menu, turns any of them the other way, and the menu says so.
- **Albums:** the albums your files' tags name, with their covers. An
  album is grouped by its title and its album artist, or, without an
  album artist, by the folder its files are in, as an album's files
  usually are; one of several artists without an album artist is by
  Various artists. Its page plays it.
- **Artists:** the artists of your files, whose page lists their songs
  and albums.
- **Folders:** each folder that holds tracks, as your files are kept,
  however well they're tagged: its name, its path in its music folder,
  how many tracks it holds, with those of the folders in it, and its
  first cover. A folder's page lists the folders in it, then its tracks,
  by their disc, track number and file name; Play and Shuffle take those
  of the folders in it too. A folder's name never becomes an album's:
  nothing new of a track reaches Last.fm, Discord or the lyrics.

From N folders, beside the sections, tells where they come from, and
manage opens Settings.

## Search

The search finds the music on this computer too, in its own section, On
this computer, above the results of the services, with All music
chosen. It finds tracks by their titles, artists and albums, regardless
of case and accents, and shows even without the network.

## What plays

| Kind | Files | Notes |
|---|---|---|
| MP3 | `.mp3` | MPEG-1, 2 and 2.5 Layer III; without the silence LAME's tag tells of at their start and end, so that an album's tracks follow each other without gaps; of a variable bitrate, as long as its Xing or VBRI header tells, or, for one cut short whose header counts more frames than the file holds, as long as the frames it holds, counted up to 1,048,576 frames, some 7½ hours at 44.1 kHz; after an ID3v2 tag of any size, as a large cover makes, and past what comes between the tag and the first frame, as zero padding or a second tag, up to 64 KB |
| FLAC | `.flac` | up to 8 channels and 32 bits |
| Apple Lossless (ALAC) | `.m4a`, `.mp4` | of 16, 20, 24 or 32 bits, up to 8 channels |
| WAV | `.wav`, `.wave` | PCM of 8 to 32 bits, or floats of 32 or 64 |
| AIFF | `.aif`, `.aiff`, `.aifc` | PCM of 8 to 32 bits, big-endian, or in AIFF-C little-endian (`sowt`) too, or floats of 32 or 64; AIFF-C's compressed kinds, as μ-law, aren't played |
| AAC | `.m4a`, `.m4b`, `.mp4`, `.3gp`, `.3ga` | AAC-LC and HE-AAC, of SBR (v1) and of Parametric Stereo (v2), and the AC-3 and E-AC-3 of 5.1 surround |
| AAC alone | `.aac` | AAC-LC and HE-AAC, v1 and v2, in ADTS frames, after an ID3 tag or not: MixMusic counts its frames as it reads it, for its length and to seek in it |
| Opus | `.opus`, `.ogg`, `.webm`, `.weba`, `.mka` | in Ogg, WebM or Matroska, mono or stereo |
| Vorbis | `.ogg`, `.oga` | in Ogg |

Files of more than two channels play mixed down to stereo. Files of
other kinds, as `.wma`, aren't read. A file MixMusic can't play counts as
skipped in Settings, and never stops a scan: a WebM or Matroska file of
another codec than Opus, as Vorbis or FLAC.

### Albums kept as one file

An album ripped to one FLAC or WAV file, with a cue sheet that lists its
tracks, shows as those tracks, in the library, the search and your mixes:

- **The sheet** is a `.cue` file beside the audio file, which names it, or
  the `CUESHEET` tag of a FLAC file. The `.cue` file goes first. One that
  names a file since renamed or converted, as `Album.wav` beside
  `Album.flac`, counts for the file of the same name without its kind. It
  may be in UTF-8, UTF-16 or an older encoding, as Shift JIS, GB18030,
  Big5, EUC-KR, Windows-1251 or Windows-1252.
- **On Android 11 and later**, only the tag works: Android lets MixMusic
  see the music on the device, but not a `.cue` file beside it.
- **Each track** has the title, the artist and the number the sheet tells,
  and the album, its artist, its year, its genre and its disc. What the
  sheet leaves out comes from the file's tags. The cover is the file's, or
  the image beside it.
- **Each plays from its start to its end** in the file, seeks within
  itself, and goes on to the next with no gap, as the disc does. Crossfade
  and mixing between songs take it as a song of its own. All play at the
  loudness of the file.
- **A sheet that doesn't work leaves the file one track**: one that names
  no file that's there, that can't be read, or whose times don't fit the
  file. The folder's row in Settings counts it, and says why. A sheet of an
  album with a file for each track changes nothing: those play as they are.
- **What works on a file doesn't work on a part of one.** These tracks
  don't play on cast devices, don't export, and aren't in an M3U8 list,
  though CSV and JSON lists hold them. MixMusic doesn't write cue sheets,
  so their menus have no Edit info…, Move to album…, Edit album… or Hide
  from library, an album of them alone takes no other song, and they're no
  copies of other songs.

## Tags and covers

MixMusic reads the title, artists, album, album artists, track and disc
numbers, year and genre your files' tags tell: ID3v2 and ID3v1 of MP3 and
of `.aac` files, MP4's tags, the Vorbis comments of FLAC, Opus and
Vorbis, WAV's INFO list, the ID3 chunk of AIFF and its NAME and AUTH, and
the tags of WebM and Matroska files, their LYRICS among them. The genre
shows in Edit info… and in [Track info](playing-music.md#track-info).

- **A file without tags** shows by its file's name, by Unknown artist.
- **Explicit:** a song is explicit when its tags' content advisory says
  so, as music stores and taggers write it: iTunes' `rtng` of an M4A
  file, or an `ITUNESADVISORY` tag, set to 1 (2 is clean), or an
  `EXPLICIT` tag set to 1 or yes.
  [Hide explicit content](playing-music.md#hiding-explicit-content)
  keeps those from playing.
- **Covers:** the cover a file holds, the front cover when it holds
  several, else an image beside it named cover, folder, front or album
  (`.jpg`, `.jpeg`, `.png` or `.webp`, else `.gif`). MixMusic keeps a
  copy of each in its cache folder, never beside your music. A GIF, in
  the file or beside it, moves on the now playing page while
  [Show moving covers](playing-music.md#moving-covers) is on.

MixMusic changes a file only when you edit its tags, as below.

## Edit tags

A wrong title, artist, album or year, a missing cover, or a song filed
under the wrong album can be put right in MixMusic:

- **Edit info…**, in the menu of a song on this computer, opens its
  title, artists, album, album artist, track and disc numbers, year,
  genre and cover. Separate several artists with `;`. Choose an image
  sets the cover, a JPEG or PNG of at most 10 MB, and Remove the cover
  takes it away. Save writes what you changed into the file.
- **Edit album…**, in the menu of an album on this computer and of its
  page, changes what its songs share in one go: the album's title, its
  album artist, its year and its cover.
- **Move to album…**, in the menu of a song, files it under another
  album of your library, which you find by its title, or under a new one
  you name, by writing its album's tags. An album without an album
  artist is grouped by its folder: a song from another folder joins it
  once all its songs have the album artist it shows, which the dialog
  says it writes to them too.

On an Android phone, the songs in the shared storage belong to the app
that put them there, and Android lets only that app change them. When you
save, Android asks once to let MixMusic change the songs of the edit:
choose Allow. If you don't, or the phone's version of Android can't ask,
the songs stay as they were, and MixMusic says so before the dialog opens.

The mini player's menus leave them out: its window is too small for
their dialogs. The library shows the new tags at once, and so do the queue and the
player. Your mixes and liked songs keep the title they had until you add
the song again.

MixMusic writes ID3v2 tags to MP3 files (2.3 or 2.4, as the file had,
else 2.4, and the ID3v1 tag too where the file has one) and to `.aac`
files, Vorbis comments and the cover's picture to FLAC files, and the
comment header of Opus and Vorbis files, and the tags of M4A files, of
AAC or Apple Lossless. WAV, AIFF, WebM and Matroska files can't be
edited.

- **Only the tags change.** The audio stays as it was, byte for byte, as
  do the tags you didn't change, as a comment or ReplayGain.
- **ReplayGain tags.** A folder's menu, and an album's of the music on this
  computer, has **Write ReplayGain tags**, which writes how loud MixMusic
  measured each of its songs, and the folders' in it, into the song's tags, so that other players and devices
  level them too: ReplayGain's `REPLAYGAIN_TRACK_GAIN` and peak, and the
  album's where MixMusic measured all of the album, an Opus file's
  `R128_TRACK_GAIN` and `R128_ALBUM_GAIN` instead. It asks first, and
  measures the songs it didn't yet. Songs whose tags tell their loudness
  already keep them, and WAV and AIFF files aren't written.
  [Even loudness](audio-engine.md#even-loudness) levels the music on this
  computer from these tags, or from MixMusic's measures.
- **Safe writes.** MixMusic writes the new file beside the old one,
  reads its tags back, opens it as the player would, and only then
  renames it over the old one. Whatever fails, as a full disk, leaves the
  file as it was, and the dialog says why. A song can be edited while it
  plays.
- **What can't be changed says so first:** a file that is read-only, a
  folder MixMusic can't write in, or a WAV, AIFF, WebM or Matroska file,
  before any dialog opens. On Windows, a file another program holds open
  says so on Save; close it there, and save again.
- **A new cover takes the place of the pictures** the file holds, as a
  back cover, so that it's the one every player shows.

## Copies of one song

A library often holds a song more than once: an MP3 and a FLAC of it, or
a single and the album's copy. MixMusic takes files of the same title
and the same artists, in any order and regardless of case and accents,
whose lengths are three seconds apart at most, as copies of one song:

- **It shows once** in the songs of Library › On this computer, on its
  artist's page and in the search, which finds it by the album of each
  copy. Each album's page shows its own file, which plays that copy.
- **It plays its best copy:** lossless (FLAC, Apple Lossless, WAV or
  AIFF) before lossy, then the higher bitrate, then the higher sample
  rate; a copy whose file isn't there, as on a drive unplugged, gives way
  to the next.
- **Play this copy**, in its menu, plays one of them, each named by its
  format and its album, as FLAC · 24-bit · 96 kHz · Kites.
- **2 copies…**, in its menu, shows them side by side, the one that
  plays marked, with Play, and Unlink to take one out of the song: it
  shows apart then, and isn't taken as a copy again by its tags. Below,
  find a song of this computer to link as another copy, whatever its
  title says, as a live take you count as the same song. A song without
  copies has **Link a copy…** in its menu instead.
- **Plays, likes and mixes follow the song**, not one of its files: the
  history, your liked songs and your mixes keep the song, which counts
  the plays of all its copies. A song you played, liked or mixed before
  a copy of it came keeps them. Remove a copy and the song keeps them
  all, and plays the one left; move the files elsewhere and the song is
  found again by its title, artists and length. A copy you unlink leaves
  them to the song.
- **Edit info…** of a song with copies writes what you change to each of
  them, so that they stay one song; Move to album… moves the copy that
  plays. A copy whose tags you change to another song's leaves its song,
  unless you linked it by hand.
- [Track info](playing-music.md#track-info) shows its copies too, the
  one that plays marked.

Files without a title or an artist in their tags, as voice memos, are
never taken as copies by themselves: link them by hand. MixMusic keeps
the links in `local-copies.json` in your
[data folder](data-and-privacy.md#the-data-folder), never in the files.

## Play your own file of a song

A YouTube Music or Spotify track always plays a service's audio: its
stream, a Spotify track's recording on YouTube Music, or your download of
one. A file of the same song on this computer, as a FLAC, can play in its
place:

- **Play my own file…**, in the menu of a YouTube Music or Spotify track,
  opens a search of the music on this computer. Each file shows its
  length, and a warning when it differs from the track's by more than 2
  seconds or 1%, whichever is larger. Choosing one plays it for that
  track wherever it shows: the queue, playlists, mixes, liked songs and
  search. A Spotify track plays in MixMusic's own engine then, as files
  do, and not on a Spotify device. Any number of tracks can have a file.
  The mini player's menus leave it out: its window is too small for the
  dialog.
- **The track stays the service's.** Its likes, its plays and its
  scrobbles stay with the YouTube Music or Spotify track, not the file.
- **A file that changed or is gone gives way to the stream,** and the
  notice says so once for each track. MixMusic keeps each choice with the
  file's path, size and time of change, and checks them before the file
  plays: a file you wrote to since, or moved, or on a drive that isn't
  plugged in, isn't played. The track's menu says so too, with **Your
  file changed or is gone: use the stream again**. **Use the stream
  again** takes a choice back whenever you like.
- [Track info](playing-music.md#track-info) says which file plays, in a
  **Plays your file** row.
- **Casting is unchanged:** a cast device still gets the stream, as it
  can't reach your files.

### When a stream fails

When the stream of a YouTube Music or Spotify track fails for good, once
its tries ran out, or the network is gone and the track isn't
downloaded, MixMusic plays a file of this computer by itself, from where
the stream stopped, but only when exactly one file is that song:

- the same title and artists, as the tags read, in any order and
  regardless of case and accents, as for [copies](#copies-of-one-song);
- a length within 0.5% of the track's, at least 0.5 seconds and at most
  2 seconds;
- the same album, when both name one.

Files that are copies of one song count as one, which plays its best copy
that matches. With none, or more than one, the track is skipped, or
waits for the network, as before. A notice tells that a file plays
instead.

**Use my own files when a stream fails**, in Settings › Playback › Music
on this computer, turns this on and off. It is on at first, as the match
is strict. A file you chose by hand plays whatever it says. The
match is made in the index on this computer, and nothing is sent to any
service. On a phone it is made in the phone's own folder of music.

MixMusic keeps the files you chose in `local-copies.json`, with the
links of [copies](#copies-of-one-song), and a [backup](data-and-privacy.md#back-up-and-restore)'s
Library part carries them, their paths moved as those of songs on this
computer.

## When a file is gone

A track whose file moved, was deleted, or is on a drive that isn't
plugged in shows greyed, with File not found in place of its artists.
Playing it moves on to the next track, with a short notice. So does a
track whose file goes, or can't be read, while it plays, after one more
try at once, also while you're offline.

- **A rescan** drops the files that are gone from the library. Those of a
  folder that can't be read stay until a scan reads it again: those of a
  folder of music on a drive unplugged, even partway through the scan,
  greyed until it's back, and those of a folder in it that can't be
  read, as one MixMusic isn't allowed to read, as they were, greyed only
  if their own files can't be reached.
- **Your mixes and liked songs** keep the track, greyed, and it plays
  again once its file is back where it was.

## What they do and don't do

Tracks on this computer join the queue, your [mixes](library.md#mixes)
and your liked songs, and you can dislike them, as any track. What needs
a service doesn't apply to them:

- No radio starts from them, Autoplay doesn't carry on after one, and no
  related tracks show under it.
- No YouTube Music match is looked for, and they don't go to Spotify or to
  YouTube Music playlists.
- They don't download: they're on your computer already.
- They play on [cast devices](casting.md#what-plays-on-the-device), with
  their cover: MixMusic serves the device the file while it plays there
  or comes next. A Google Cast device plays MP3, FLAC, WAV, AAC in M4A
  and MP4 files, Opus and Vorbis, but FLAC beyond 96 kHz and 24 bits and
  WAV of floating-point samples; a DLNA renderer or an FCast receiver
  plays the formats it tells it plays. Apple Lossless, AIFF, `.aac`,
  WebM and Matroska files don't play on cast devices.
- Show in Explorer, in a track's menu (Show in Finder on macOS), opens the
  folder of its file.
- [Track info](playing-music.md#track-info), in a track's menu, tells what
  its file holds, its format, bitrate, sample rate, bit depth, channels
  and length, and its path, size and tags, and draws the spectrogram of
  its audio: it warns of a lossless file made from an MP3 or AAC file, or
  upsampled, or of 16-bit audio in a 24-bit file.
- [Edit info… and Move to album…](#edit-tags), in a track's menu, change
  its file's tags, and Edit album…, in an album's, those of its songs.
- The system's [media controls](desktop.md)
  show it with its cover, as any track.

## Privacy

Nothing of your music files leaves your computer. MixMusic keeps an index
of what your folders hold, their paths and tags, and when it found each,
in `local-files.json` in
your [data folder](data-and-privacy.md#the-data-folder), the copies of
one song and the files you chose for tracks of a service in
`local-copies.json` beside it, and their covers in the cache
folder's `local-art`.

A track on this computer is treated as any other by the features that send
what plays, as their settings say:

- **[Last.fm](accounts.md)** and
  **[ListenBrainz](accounts.md#listenbrainz)**, once you connect them,
  scrobble its title, artists, album and length. A track of no artist
  isn't scrobbled.
- **Discord**, unless you turn it off in Settings › Desktop, shows its
  title and artists, or [the lines you chose](desktop.md#what-your-discord-status-shows),
  without a cover or a Listen button: with the service's badge on, a
  record's badge takes the cover's place.
- **[Lyrics](lyrics.md)**, when you show them, are first those
  [its file holds](lyrics.md#songs-on-this-computer), or a .lrc file
  beside it. Unless those are synced, they are looked for on the
  [sources](lyrics.md#choose-and-order-the-sources) that are on, by its
  title, artists, album and length, but never in YouTube's captions.

A file that names no artist, as a voice memo, shows by its file's name,
which may be anything: Last.fm, ListenBrainz and the lyrics hear nothing of it.

[Your data and privacy](data-and-privacy.md) lists every feature's.
