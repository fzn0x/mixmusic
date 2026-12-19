# Import and export playlists
<!-- docs: group=using order=22 -->

MixMusic brings in playlists from files and text, and from the data Spotify and Google let you download, so you can bring your playlists without signing in to the service they came from. It saves any list of yours to a file other players read, too.

## Import a playlist

Open **Import a playlist** with its tile beside New mix in Library › Mixes, or with Import a playlist… in the [command palette](settings.md#the-command-palette). Then:

- **Choose files…** opens up to 100 files at once: CSV and TSV, M3U and M3U8, JSON, XML, text, and the ZIP archives of [data downloads](#data-downloads). Dropping them on the window does the same, wherever you are; music files dropped with them play as before.
- **Paste** links, or "Artist - Title" lines, one a line, into the box, then **Import the text**.

An import reads 20,000 songs and 50 MB of text at most, or a library's XML of the Music app or iTunes up to 200 MB on a computer; past that, the page says only the first 20,000 were read. Starting an import while one is under way asks first, since the new one replaces it.

### CSV and TSV

- **Separators:** commas, semicolons or tabs, whichever the first line has most of.
- **Encodings:** UTF-8, with a byte order mark or without; UTF-16; or, as spreadsheets save CSV files on Windows, the code page of Windows your computer uses (Windows-1252 off Windows).
- **Columns by name:** the title (Title, Track, Track name, Name, Song, Song title), the artists (Artist, Artists, Artist name, Artist names, Performer, Creator), the album, the length (Duration, Length, Time, in seconds, milliseconds, or as 3:45), the ISRC, a YouTube video ID, a link, a Spotify URI, a file's location (Location, Path), and the playlist each song is in, which makes a list of each. Several artist columns, as Artist name 1 and Artist name 2, are all read.
- **Columns by hand:** when no column has a name MixMusic knows, the page shows the first 5 rows, however many columns there are, with a menu above each to say what it holds, and **The first row names the columns**. Continue once one holds the titles, links or IDs; **Skip this file** leaves it out.

### Apple's Music app and iTunes

Playlists you keep in Apple's Music app, or in iTunes, come over as the files it exports. MixMusic reads no Apple account and plays nothing from Apple: each song is found as any import's, on your computer and on YouTube Music.

- **On a Mac:** select the playlist, then File › Library › Export Playlist…. **On Windows**, in iTunes: File › Library › Export Playlist…, with Text files, M3U or XML as the type. To bring several playlists at once, File › Library › Export Library… saves them all as one XML file.
- **Plain Text and Unicode Text** (`.txt`) are tables of tabs, one song a row, whose lines end with a carriage return on a Mac. Unicode Text is UTF-16; Plain Text is 8 bits, in Mac OS Roman on a Mac, which MixMusic reads as such when its lines end with a carriage return alone. MixMusic reads the name, artist, album, time and location of each song. A system in another language names the columns in its own words: a table of tabs whose names are common words for them in a few languages is read, and so is one of Apple's whole 27 columns or more, by where Apple puts them. Others come to the page where you name the columns.
- **XML** (`.xml`) holds the playlist's songs and, of a whole library, all its playlists: MixMusic asks which to bring, and leaves out the library's own (Music, Downloaded, Podcasts and the like), its folders and the songs that are movies, shows and podcasts. A library file is read up to 200 MB on a computer, and 50 MB on a phone or a tablet, whose memory a bigger one would fill; past that, export the playlists you want one at a time.
- **M3U and M3U8** are read as any M3U.
- **A song's file:** its location, a path of the computer that made the file, a `file://` link or, in the oldest exports of a Mac, `Macintosh HD:Users:…`, becomes the song on this computer when the file is there, or in your [music on this computer](local-music.md) by its name. Else the song is searched for.
- **What doesn't come over:** a song only in Apple's catalogue has no file, so it is searched for by its title, artist, album and length, and may be not found or to check. Play counts, ratings, dates and the other columns are left out.

### M3U, M3U8 and text

- **M3U and M3U8** lists read their `#EXTINF` lines, "Artist - Title" and the length, `#EXTALB` and `#PLAYLIST`, then each song's link or file.
- **Files** may be relative to the list's folder, absolute, or `file://` URLs. Windows' paths read on every system: their backslashes part the folders, and a path of another computer is found by its file's name among your [music on this computer](local-music.md), once Unicode normalizes it, as macOS keeps names decomposed. A file MixMusic can't reach, as one outside the folders the Flatpak may read, is found by its words instead.
- **Text** holds a song a line: a link, or "Artist - Title". Empty lines, and lines that start with `#` or `//`, are skipped.

### Which track each song becomes

- **Links and IDs first:** a YouTube video's ID or link, a Spotify track's URI or link, and a file that's there become that track without a search. A Spotify track named only by its link needs you [signed in](accounts.md) to Spotify, to read its title.
- **Then your library,** liked songs, mixes and the music on this computer, by the title, or the ISRC; **then YouTube Music,** its songs, then its videos, searched by the title and the artists, and again by the title and the first artist alone when that found nothing sure.
- **Found** means the titles, the credited artists and the version agree, and the lengths are within 3 seconds or 2%, whichever is more, or one is unknown. The version is told by words as live, remix, acoustic, instrumental, karaoke, cover, demo, extended, unplugged, orchestral, piano, slowed, sped, nightcore, a cappella, reprise, rework, bootleg and symphonic: a live take is never found for the studio song.
- **To check** is the closest candidate when none is found for sure, which you check; **Not found** when nothing is close.

### Pace

MixMusic searches 4 songs at once at most, each starting 100 ms after the one before at least, so that playback, which asks the same services, isn't held back. The page shows "Matching 120 of 480…", with **Stop and review**, which shows what was found so far, and Cancel.

- **It stops** when YouTube Music asks it to slow down, or after 3 searches in a row fail (a song it finds without searching, by its ID or in your library, doesn't count), and says why, with Try again and Review what was found.
- **What searches found** is kept 90 days, 20,000 songs at most, in `import-matches.json` in your [cache folder](data-and-privacy.md#the-cache-folder): importing the same songs again asks nothing.
- **An import under way** is kept in `import.json` in your [data folder](data-and-privacy.md#the-data-folder), and goes on after a restart.

### Review and where the songs go

The page counts the songs found, to check, in your library already and not found, and lists them, each with what its file says and what was found of it. All, Found, To check and Not found show those alone.

- **Ticks:** the songs found are ticked, those to check aren't. **Tick all found** and **Untick all** do every song at once.
- **Replace…** on any song searches your library and YouTube Music for another track, by its title and artists at first, and the one you choose replaces it.
- **Save the songs not found…** saves them as a CSV file, which you can fix and import again.
- **A new mix** of the list, named as the file or its `#PLAYLIST` line, which you can change, in the list's order; of several lists, a new mix of each. **A mix of yours** gets the songs it doesn't hold already. **Liked songs** likes them, first, in their order, and on their service too where you're [signed in](accounts.md), as any like is.
- **Importing a list again** adds only what's new, to the mix it went to the first time, while that mix is there.

## A playlist someone else made on Spotify

Spotify shows apps the tracks of the playlists you own or collaborate on only, so the page of a playlist a friend made [opens without its tracks](library.md#spotify-playlists-albums-and-artists). MixMusic reads nothing more of it itself: a [plugin](plugins.md#playlists-someone-else-made) that reads such playlists, from the marketplace or your own, brings them in.

- **With such a plugin enabled,** the playlist's page has **Copy into a mix you can extend**, under the line that says why its tracks don't show, and in its More menu. Its page names the plugins that read playlists. Signed out of Spotify, pasting the playlist's link in the search box or the command palette shows a toast that offers **copy into a mix** in place of the one that asks you to sign in.
- **Without one,** the page says copying a playlist someone else made needs a plugin, with **get plugins**, which opens the marketplace's plugins.
- **What the plugin gets:** the playlist's ID and link, and its name, owner and number of tracks where MixMusic knows them, nothing of your account. What it asks its own service is up to it.
- **Its songs come in as an import:** the button reads "Reading its tracks…" while the plugin reads them, then the import's page opens. Songs that carry their Spotify IDs need no search, the others are [found as any import's](#which-track-each-song-becomes), and you [review them](#review-and-where-the-songs-go) before they go to a new mix named as the playlist. Copying it again adds only its new songs to that mix.
- **When the plugin read fewer tracks** than the playlist has, as when some aren't available, the review says so: "Read 480 of 500 tracks, 20 unavailable."
- **When it fails,** a toast says why, naming the plugin, and the page stays as it was. Several plugins are asked in turn until one reads the playlist.

## Data downloads

MixMusic reads the ZIP archive of each service's data download, up to 100 MB and 1,000 files, and lists what it holds for you to pick.

### Spotify

1. Open your [account's privacy settings](https://www.spotify.com/account/privacy/), and, under Download your data, ask for your **Account data**, and your **Extended streaming history** if you want it. Spotify's [Data rights and privacy settings](https://support.spotify.com/us/article/data-rights-and-privacy-settings/) tell more.
2. Spotify emails a link once the data is ready, which takes days.
3. Import the ZIP it gives, `my_spotify_data.zip`, as it is.

Its playlists come with their songs, files of your own among them, Your Library with its songs, and **Most played on Spotify**: the songs your streaming history heard for 30 seconds or more, the most played first. Spotify's data names each song's Spotify URI, title and artist, so its songs need no search.

### YouTube Music

1. Open [Google Takeout](https://takeout.google.com/), choose **Deselect all**, then tick **YouTube and YouTube Music**.
2. Under All YouTube data included, keep **playlists** and **music-library-songs**, and leave out videos, which make the archive far bigger than 100 MB.
3. Export once, as a ZIP, and import it as it is.

Its playlists, and the songs of your YouTube Music library as Your Library, name each song by its video's ID, which needs no search. The archive's folders are named in your account's language: MixMusic finds the files by what they hold.

## Export a list

**Export the list…**, in the More menu of a mix, a playlist or an album, and on Liked songs, saves its songs to a file; **Export the library…**, in the command palette, saves every mix and Liked songs in one. The dialog chooses the format:

- **CSV, for spreadsheets:** UTF-8 with a byte order mark and Windows' line ends, in 9 columns: Playlist, Title, Artists, Album, Duration, ISRC, Service, MixMusic ID and URL. A cell a spreadsheet would take for a formula, which starts with `=`, `+`, `-`, `@`, a tab or a carriage return, starts with an apostrophe.
- **M3U8:** `#EXTM3U`, then each list's `#PLAYLIST` and its songs, an `#EXTINF` line each, then the song's file, or its link on its service.
- **JSON:** the same 9 fields for each song.

On a phone or a tablet, **Export the list…** opens these formats to choose from, and the library goes as CSV. The system's save picker then asks where the file goes: Files on an iPhone or an iPad, or any folder or cloud drive the phone has on Android. The equalizer's presets and the songs an import didn't find go the same way.

**Export the library…** adds a list of the [radio stations](radio.md#your-stations) you saved, each with its stream's address as its link, with Radio as its service, and Library › Radio exports that list alone. Other players read the M3U8 of stations as a list of streams. An import leaves stations out of MixMusic's own files, whose streams are no songs: a backup, not an import, brings them back as saved stations in Library › Radio.

MixMusic imports its own files back as they were, every song in its list and its order, without a search.
