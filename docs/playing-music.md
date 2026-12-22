# Playing music
<!-- docs: group=using order=10 -->

MixMusic plays Spotify and YouTube Music from one search and one queue, with radios, crossfade, an equalizer, speed control and offline playback.

This page covers finding music, the queue, the sound settings and the ways Spotify tracks play. Most of what it names is in [Settings › Playback](settings.md#playback); the box at the top of the Settings page [finds any setting](settings.md#find-a-setting-by-typing) as you type its name.

## Search

The search box at the top of the window, "Search Spotify and YouTube Music", searches both services at once. Ctrl+F (⌘F on macOS) puts the cursor in it. As you type, it suggests searches from YouTube Music; Enter, or a suggestion, opens the results. Below the searches, it suggests songs, albums, artists and playlists from YouTube Music: a song plays at once, with its radio after it when Autoplay is on, and the others open their page. The arrow keys move through both. With nothing typed, the Search page lists your recent searches, which its clear link forgets.

- **The pivots** at the top of the results are All, Songs, Videos, Albums, Artists, Playlists and Podcasts, each with how many it found. All shows the first ten songs, the first five videos, then shelves of artists, albums and playlists.
- **Videos** are YouTube's videos that aren't songs of YouTube Music's catalog, such as DJ sets, live recordings and fans' uploads, and they play as songs do. Only YouTube Music has them.
- **The services:** under the pivots, choose All music, Spotify, YouTube Music or YouTube. With All music, the results of Spotify and YouTube Music take turns, so that each leads. YouTube searches YouTube itself, for the videos YouTube Music's catalog doesn't have, and needs no sign-in. It hides the pivots and lists videos only, as one list with covers and view counts, or "No videos match."; Sort by applies as on the Videos pivot. It is asked apart from the music search, so a slow youtube.com never holds the music results up, and it asks as an anonymous visitor to www.youtube.com. The videos play through the same stream finder as a YouTube Music song.
- **On this computer:** with All music chosen, the [music on this
  computer](local-music.md#search) that matches shows first, in its own
  section, without the network too.
- **From plugins:** with All music chosen, each [source of
  music](plugins.md#music-sources) a plugin you enabled adds has a
  section of its own, with its name and its icon: its songs, albums,
  artists and playlists, which play and open as any service's. One that
  can't answer says why, naming it and its plugin.
- **Sort by,** beside the services, orders the results of the All, Songs, Videos, Albums and Playlists pivots, and of YouTube's own videos. Best match, the default, is the services' own order. **Most played** puts the songs, videos and playlists with the most plays or views first, as YouTube Music and YouTube say them (a playlist's views show after its owner's name in YouTube Music's results); ties keep the services' order, and results with no count come after those with one, in their own order. On All it orders before the cut to ten songs and five videos, so the most played version shows. Spotify gives apps no counts, so with All music chosen its results come after YouTube Music's, as a line under the select says, and with only Spotify chosen Most played isn't offered. On the Albums pivot the select offers **Newest** instead: the newest year first, and albums with no year last; an album of several versions is placed by the year of the version its tile shows. The Albums pivot keeps its own choice, the others share one, and each new search goes back to Best match. It orders what MixMusic loaded, the first page of each kind. It isn't the Plays sort of your [library's](library.md) track lists, which counts your own listening.
- **Each result** has a mark of its service. YouTube Music's songs say how many times they played, or how many views a video has, as "1.2B plays" or "905M views", so that the original stands out from covers. Spotify gives apps no such count.
- **Without Spotify,** the page says it searches YouTube Music only, with a link to [sign in](spotify.md#sign-in). Spotify gives an app in [development mode](spotify.md#what-spotify-allows-apps), as your Spotify app is, ten results of each kind.

![The search page for YOASOBI: the All, Songs, Videos, Albums, Artists, Playlists and Podcasts pivots with how many each found, the Both, Spotify and YouTube Music choice, a note that it searches YouTube Music only until you sign in to Spotify, and the songs found, each with its plays and the mark of its service](shots/search.webp)

The [command palette](settings.md#the-command-palette) (Ctrl+K) searches too: type anything, and its first item is "Search for" what you typed.

### Open a link

Paste a link of YouTube, YouTube Music or Spotify in the search box, and Enter opens what it names rather than search its text. The box suggests that item alone, with its cover; in the command palette, **Open link** takes the place of "Search for". A link is never kept among your recent searches. These links open:

- **YouTube and YouTube Music,** on music.youtube.com, youtube.com, www.youtube.com, m.youtube.com and youtu.be:
  - a song or a video: `watch?v=`, `youtu.be/` and `shorts/` links. It plays at once, as a suggested song does, with its radio after it when Autoplay is on.
  - a playlist, or an album by its playlist: `list=` with an ID that starts with PL, OLAK5uy_ or RDCLAK5uy_, beside `v=` too. Its page opens, the album's for the playlist of an album's tracks. From a YouTube Music playlist's page, **Copy into a mix you can extend**, in its More menu, copies it, up to 20,000 tracks, signed in or not.
  - a radio: `v=` beside any other `list=` that starts with RD. The song plays with that radio after it, as the radio's tracks in Up next.
  - an album, `browse/MPREb_…`, and an artist, `channel/UC…`: their pages open.
- **Spotify,** on open.spotify.com, with the page's language (`intl-de/`) or without, and as `spotify:` URIs, such as `spotify:track:…`: a track, which plays at once, an album, a playlist and an artist, whose pages open, and a show or an episode, which open the podcast's page. They need you [signed in to Spotify](spotify.md#sign-in): signed out, a toast says to sign in under Settings › Accounts, or, for a playlist, while a plugin reads the playlists others made, offers to [copy it into a mix](import-export.md#a-playlist-someone-else-made-on-spotify). A playlist made by someone else opens the page that says Spotify hides its tracks from apps.

What tracks who shared a link, as `si=`, `pp=` and `feature=`, is dropped. A link to any other site, or to another page of these, is searched as before. When what a link names can't be read, as a song YouTube doesn't have or a track Spotify won't tell apps of, a toast says why, and nothing is searched.

## Playing from anywhere

- **A track's row:** double-click it, or click its cover, to play the list from that track: the album, the playlist or the search results. Doing so on the track that plays pauses it. On phones and tablets, tap it; hold it to open its menu.
- **A track's queue button:** with the pointer over a song's or an episode's row, a button in place of its length adds the track to the queue. With the keyboard's focus in the row, Shift+Enter adds it, and Alt+Enter (⌥Enter on macOS) plays it next: see [The queue and Up next](#the-queue-and-up-next).
- **Swiping a row:** hold Shift, press on a song's row, away from its buttons, and drag it sideways. The row slides with the pointer, 128 pixels at most, and the strip it uncovers says what letting go does: to the right, Play next, to the left, Add to queue, in every list of tracks (while nothing plays, Add to queue plays the song, as the queue button does). In Up next, a swipe either way takes the track out, but the one that plays, which never slides. The action arms at 80 pixels, where the strip's colour deepens, and drag back under 64 to disarm it: letting go decides, and a row let go short of the line springs home, at once while your system asks for less motion. A plain drag still reorders Up next, a mix and your playlists: with Shift held as you press, the row slides instead and doesn't fade. Shift-click still selects a range, as a press that drags is no click. Two fingers scrolling a touchpad sideways over a row slide it the same way, where nothing under it scrolls sideways: a mouse wheel, a scroll with a modifier held, a fling's momentum and a gesture that starts mostly up or down never do, and that last stays a scroll however far it drifts sideways. The touchpad's gesture ends a quarter of a second after the scrolling stops, or as the fingers leave. The mini player's rows don't slide, as a drag anywhere in it moves its window. On phones and tablets, a finger swipes a row aside instead (see [Swipe a song](features.md#phones-tablets-and-tvs)). The menu of a row and its × do all the same for the keyboard and screen readers.
- **A track's menu,** from the … button of its row or a right click: Play, Play next, Add to queue, Start radio, Add to liked songs, Dislike, [Add to library](library.md#youtube-music-playlists-albums-and-artists) (YouTube Music, signed in), [Add to mix](library.md#mixes), [Add to YouTube Music playlist](library.md#youtube-music-playlists-albums-and-artists) (signed in), [Download](library.md#downloads), Go to the artist, Go to album, Open in Spotify or YouTube Music, [Copy](#sharing), and [Share](#sharing). A Spotify track that plays from YouTube Music also has Find another YouTube Music match, for when the recording found is the wrong one.
- **An album's or a playlist's page:** Play and Shuffle, and the More menu: Play next, Add to queue, Start radio, Save as a new mix, Save as a YouTube Music playlist (signed in), Open on its service, Copy link and [Share](#sharing). The tiles of albums, playlists and mixes have Share in their menus too.
- **An artist's page:** Play and Shuffle of all their songs (see [Play on a Spotify artist](spotify.md#play-on-an-artist)) or Play top songs, and [Follow](library.md#artists-you-follow), then Top songs (with how many times each played, where the service counts it), Albums, Singles & EPs, and Fans also like. Its More menu follows the artist or stops, starts a radio of the artist, opens the artist on its service and copies its link.
- **A tile,** on Home, Explore, the search or the library: its play button plays it, and clicking the tile opens its page. An artist's tile has a shuffle button, which shuffles all of their songs (see All of an artist's songs below), and Play and Shuffle in its menu.
- **A song's tile,** on Home, Explore and the now playing page, also shows Add to queue and Play next beside its play button while the pointer is over it, or Tab reaches it. Neither opens the tile.
- **Home's Jump back in** plays the track you played last again.
- **[Synced lyrics](lyrics.md#synced-and-plain-lyrics):** click a line to play the song from there.

A track that loads can't be paused or moved until you hear it: the play button shows that it loads, and the keys and media controls wait too. Choosing another track still leaves it.

## All of an artist's songs

On a YouTube Music or Spotify artist's page, Play and Shuffle play all of the artist's songs (on Spotify, [from all their releases](spotify.md#play-on-an-artist)); so do the artist's tile and its menu, and an AI assistant's `play_result`. On YouTube Music, they play the list of them that Show all, beside Top songs, opens. The first hundred or so start at once, and the rest join the queue as they load, scattered among the songs still to play when you shuffle. A song the list holds twice plays once, and Hide explicit content leaves its explicit songs out. When the list doesn't load, the top songs play, and a notice says so; an artist YouTube Music has no list of has Play top songs alone. An artist of the music on this computer has Play and Shuffle of all their songs too. Start radio, in an artist's More menu, starts from their first top song.

## Selecting tracks

Select several tracks of a list to act on them all at once:

- **Ctrl-click** a track's row (⌘-click on macOS) to select it, or choose **Select** in its menu. Once a track is selected, the rows show check boxes, and a click on a row, or on its box, selects it or lets it go.
- **Shift-click** a row to select every track from the one you clicked last to it.
- **The bar** above the player bar tells how many are selected, and has select all, Add to queue, Add to mix and Download, which take the tracks in the list's order. Download shows while some of them aren't downloaded yet, and [export](library.md#export-to-a-folder) while some are downloaded or on this computer.
- **Escape**, the bar's close button, or another page or search lets them go.
- **In Up next,** the entries of the queue select the same way, and the same track queued twice is two entries, selected each on its own. Select in an entry's menu works from the keyboard too: <kbd>Tab</kbd> to an entry's play button and press the menu key (or <kbd>Shift</kbd> <kbd>F10</kbd>), then <kbd>Tab</kbd> to the other entries' boxes and tick them with <kbd>Space</kbd>. On a phone or a tablet, each entry's ⋯ button opens its menu, as holding an entry drags it, and once one is selected a tap selects another. The bar shows over the foot of Up next, with select all, which takes the whole queue at once, Add to mix, Add to playlist (the playlists of YouTube Music and Spotify, while you're signed in there, as [Save the queue](#saving-the-queue) lists them), and Remove, which takes them out of the queue, but the track playing.

## Sharing

Share, in the menu of a song, an album, a playlist or a mix, has what to send to a friend. There is no server in it: the links go to the services' own pages, and the images are made on your computer.

- **Copy,** in every song's menu, copies the song's **Copy link** (its page on its service), **Copy title**, **Copy artist** (all its artists, separated by commas) and **Copy "Artist - Title"**. A toast says what was copied. A file on this computer has no link to copy.
- **Copy link** copies the page of the song, album, playlist, artist or podcast show on its service. It is in the More menu of an album's, a playlist's and an artist's page, and in the menu of their tiles. A Spotify song that MixMusic has found on YouTube Music, as it does when the song plays or downloads, has both: Copy the link on Spotify and Copy the link on YouTube Music. A mix and a file on this computer have no page, so they have no link to copy.
- **Save image…** saves a square card, for a chat or a feed, as a PNG. **Save image for a story…** saves a tall one, 1080 by 1920 pixels. The system's dialog asks where. The square card has the cover, the kind (Song, Album, Single, EP, Playlist or Mix), the title and the artist, in the colours of the theme you use now, in its typeface where MixMusic has it. The story one is a sticker, as a story carries: a rounded card in the middle, with the cover, the title (bold, up to 3 rows) and the artist (up to 2), no kind, and MixMusic's mark at its foot, on a background made from the cover's colours, blurred. The card is light for a light cover and dark for a dark one, and its text is set from the right in Arabic, Hebrew and the other languages read that way. Titles that don't fit end with an ellipsis.

Letters the typeface lacks, such as Hebrew, Arabic, Thai, Hindi, Chinese, Japanese and Korean, come from the fonts your system has. MixMusic doesn't carry them, so a computer without one shows those letters blank: on Linux, install one as [Getting started](getting-started.md#the-first-launch) says. Cards join letters as the window does, as in Hindi and the other Indian scripts, and draw emoji in colour from your system's emoji font.

With MixMusic in Urdu, share cards, [Your year](library.md#your-year) cards and [lyrics cards](lyrics.md#share-lines) set Urdu in Nastaliq, if the computer has a Nastaliq font, and in the system's other Arabic fonts, which are Naskh, if not. On Windows that is Noto Nastaliq Urdu, or Urdu Typesetting from the optional Urdu Supplemental Fonts. macOS has Noto Nastaliq. On Linux, install the distribution's Noto Nastaliq Urdu package. A Latin title keeps the card's own typeface. The window itself doesn't use Nastaliq yet.

For lyrics, see [Share lines](lyrics.md#share-lines).

## Track info

**Track info,** in a track's menu, tells what the track is and how it plays:

- where it comes from: Spotify, YouTube Music, a download, or a file on this computer, and of a Spotify track, the recording on YouTube Music that plays for it;
- its format, as Opus in WebM, AAC in MP4 or FLAC, its bitrate, sample rate, bit depth (of FLAC and WAV), channels and length;
- the file it plays from, with its size: a file on this computer, with its tags, its download, or the offline cache's copy. Show in Explorer (Show in Finder on macOS) opens the folder of a file on this computer or of a download;
- of that file, on a computer, phone or tablet, the spectrogram of its audio: time across, frequency up from 0 to half its sample rate, and loudness as colour from -120 to 0 dB, with a scale beside it. A line under it tells what the audio really holds, which a file's format, sample rate and bit depth can't: **Full band**, as a lossless recording reaches near half the sample rate; **made from a lossy file**, when a FLAC, ALAC, WAV or AIFF file's audio cuts off at a sharp edge well below that, with near silence above, as "cuts off at 16.9 kHz, as an MP3 of about 128 kbit/s does"; **upsampled**, a file of 88.2 kHz or more with nothing above about 22 or 24 kHz, as one of CD quality converted to a higher rate holds; **band-limited**, a gentle roll-off with hiss above, as old analogue recordings have, which is no sign of a lossy file; or that it can't tell, of a track too short or too quiet. Of a 24-bit file whose lowest 8 bits are always zero, it says it holds 16-bit audio. MP3, AAC, Opus and Vorbis files cut off by design, so theirs is no warning. MixMusic reads the whole file to draw it, a few seconds for a song, without holding up the dialog, and keeps what it found until the file changes; it stops when Track info closes;
- of the track playing, what MixMusic's audio engine plays: from where, its 5.1 surround audio when it plays it, and whether it converts it to 48 kHz, or, with [Exclusive mode](#exclusive-mode) on, to the rate the device plays it at;
- with [Exclusive mode](#exclusive-mode) on, the device it plays to alone, at which rate and bit depth, and whether it reaches it bit-perfect, or why MixMusic can't have the device;
- of a video with several [audio tracks](#audio-tracks-and-dubs), the one that plays, as Spanish (Dubbed);
- of a YouTube Music track that plays from a stream: how MixMusic found the stream (YouTube's player API, or yt-dlp's quick or full run), the arguments yt-dlp ran with, with your session's file, tokens and home folder hidden, whether it asked for the stream as your account ([Play audio as your account](#play-audio-as-your-account)) or signed out, and the [proxy](streams.md#proxies) its audio comes through, without its sign-in. **Copy stream URL** copies the address of the audio MixMusic plays: it stops working after a few hours and is tied to this network, and it may carry your IP address, so share it with care. It is there to put in a bug report, or to test a stream in a browser on the same network;
- how loud it plays: YouTube's measure of it, or a file's ReplayGain or R128 tags, or MixMusic's own measure of it, its album's loudness when it plays within its album, and how far [Even loudness](#even-loudness-volume-levelling-and-the-volume) turns it down or up;
- how many people like its video on YouTube, exactly, as YouTube's website counts them, or that YouTube doesn't show the count: of a Spotify track, its recording's on YouTube Music, once found;
- of a YouTube Music or Spotify track that plays a [file of your own](local-music.md#play-your-own-file-of-a-song), a **Plays your file** row with its path, and the file's facts in place of a stream's;
- with **Show dislike estimates** on, a **Dislikes** row for a YouTube track: "About 1.2K, an estimate from Return YouTube Dislike", the name linking to [returnyoutubedislike.com](https://returnyoutubedislike.com/). YouTube made dislike counts private in late 2021, so this is an estimate that [Return YouTube Dislike](https://returnyoutubedislike.com/), a service run by others, makes from the counts it scraped before and from the users of its browser extension. The switch is in Settings › Playback › Track info, and it is off at first, because it sends that service the video ID of the track whose Track info you open, and nothing else: no account, no key and nothing of what you play or search. The row loads on its own, once per video a day, and is left out for a file on this computer, a track of your music server, a Spotify track whose YouTube Music recording MixMusic hasn't found, a video the service has no count of, and when the service holds MixMusic back at its limits.
- of a song on this computer with [copies](local-music.md#copies-of-one-song), each copy, the one that plays marked.

Apart from that row and the likes, which it asks YouTube's website for, signed out, as Track info opens, once for each video, it tells what MixMusic knows without asking a service: play a track to see its format, bitrate and the rest, as MixMusic finds its stream once it plays, and Track info says so until then. A Spotify track that Spotify plays, in MixMusic or on a Connect device, plays at the quality your Spotify account and Spotify's settings choose, and Spotify tells MixMusic nothing of its audio.

## Comments

The Comments button by the player, beside Lyrics and Queue, or **Show or hide the comments** in the command palette, shows the comments of the track that plays at the right of the window. In a window too narrow for every button by the player, the Comments button gives way to the output device's, and the sleep timer's to it, while the comments are closed: the command opens them still. On a phone, and on a tablet held upright, they are the last page of the now playing sheet.

- **They are YouTube's:** those of the track's video, or, for a Spotify track, of the YouTube Music recording that plays for it, once MixMusic found it. Songs on this computer, your music server's and the episodes of a podcast's feed have none.
- **MixMusic reads comments only.** It never posts a comment, replies, or likes or dislikes one: it reads them as a visitor, signed out, with nothing of your accounts. To write one, open the video on YouTube.
- **Top or Newest,** the switch over them, orders them as YouTube's own sort menu does, beside how many there are. More comments load as you scroll near the end of those shown.
- **Each comment** shows its author, how long ago it was written, and whether it was edited since, its likes, and marks for a comment the video's creator pinned or gave a heart, and for a verified channel. A long one shows its first lines, until **Read more**. Its replies open under it, with **Show more replies** for the rest.
- **Links** in a comment open in your browser, and a time, such as 2:15, plays the track from there, when the track is that long.
- **Nothing is asked** of YouTube until the comments show. They follow the track that plays. A video whose comments are turned off, as one made for children, or a live stream with a live chat in their place, says so, and a page that couldn't load says why, with **Try again**. Refresh (F5) reads them again.

## Versions of an album

Spotify and YouTube Music list an album that came out explicit and clean twice, and its editions, as a deluxe or a remastered one, beside it. On an artist's page, in the search and in the library, MixMusic shows one tile for the album, which says how many versions it has, as "2019 · 3 versions".

- **The tile** opens the album on its explicit version, and its play button plays that one. With **Prefer clean versions** on, in Settings › Playback › Explicit content, it shows and opens the clean one. It is off at first, and kept as `cleanVersions` in `settings.json`; [Hide explicit content](#hiding-explicit-content) turns it on.
- **The album's page** has a switch of its versions under its head, named as the titles name them, as Explicit, Clean, Deluxe Edition or Remastered 2009, and Standard for the album as it first came out. The page keeps the version you chose until you open the album from its tile again.
- **On Spotify,** whose lists don't tell which version is explicit, the page reads every version first, and tells by their tracks.

Albums are versions of one when they're of the same service, the same artists and the same kind, album, single or EP, and have the same title once its last part is set aside: a part in brackets, or after a dash or a colon. It is set aside when it names a version: Clean, Explicit, Edited, Deluxe, Remastered, an anniversary or an edition, with its year, or when it has words of its own beside a word only an edition's name has, as ": Expanded Lantern Edition". A live album, a re-recording, as "(Taylor's Version)", or remixes are albums of their own. Versions of the same edition are one album only when their years, and their numbers of tracks where the service tells them, agree; and two albums of the same title from different years, as a self-titled album and a live one of that name, stay two tiles. Albums on this computer aren't grouped.

## Hiding explicit content

**Hide explicit content**, in [Settings › Playback](settings.md#playback) › Explicit content and off by default, keeps the songs, albums and videos marked explicit out of MixMusic, as for a child's computer or a shared room. It's kept as `hideExplicit` in settings.json.

- **They don't show** in the search and what the search box suggests, on Home and its shelves, in Explore, on artists' pages, in the playlists and mixes of others, as the mixes YouTube Music makes for you, among the songs suggested for a playlist, among the new releases of the artists you follow, or in radios and autoplay.
- **Your own lists keep them:** your mixes and playlists, your liked songs, the library, the songs on this computer, an album's page and the queue list them dimmed, with their "e" and "hidden by your settings".
- **They never play.** The queue passes over them as it moves on, and the play buttons of albums, playlists and mixes start at their first song that isn't explicit. One you pick doesn't play either, and a notice tells why; nor does a list of explicit songs alone.
- **Nor do they download.** A download of one fails, and says why; **retry failed**, in Library › Downloads, tries it again once the setting is off. The ones downloaded before stay, and don't play meanwhile.
- **Albums:** Prefer clean versions is on meanwhile, and can't be turned off. An album that comes explicit and clean shows its clean version, and its page's switch leaves out the explicit one; an album that comes explicit alone doesn't show.

What counts as explicit is what marks it so. Spotify marks its tracks, and YouTube Music badges its songs, music videos and albums. Videos that aren't music have no such mark, and stay, as do podcasts' episodes. Spotify's lists of albums don't tell which album is explicit: those albums show, and their pages list their explicit songs dimmed. A song on this computer is explicit when its tags' content advisory says so (see [Music on this computer](local-music.md#tags-and-covers)); an untagged one isn't. A Spotify track that plays or downloads from its recording on YouTube Music is explicit when that recording is, whatever Spotify marks it (see [Spotify playback](spotify-playback.md#in-mixmusic-from-youtube-music)): one whose recording is found explicit as it starts doesn't play, and the queue moves on from it. On a Spotify device, Spotify's own mark counts.

## Hiding music videos and Shorts playlists

**Hide music videos**, in [Settings › Playback](settings.md#playback) › Music videos and off by default, keeps YouTube Music's music videos, official ones and those someone uploaded, out of what MixMusic lists, for a listener who wants songs alone. It's kept as `hideMusicVideos` in settings.json.

- **They don't show** wherever [Hide explicit content](#hiding-explicit-content) leaves explicit songs out: in the search and what the search box suggests, on Home, in Explore and its moods and genres, on artists' pages, in the playlists and mixes of others, among the songs suggested for a playlist, and in radios and autoplay, those of plugins too. Turning it off brings them back at once.
- **Your own lists keep them:** your mixes and playlists, your liked songs and the library list them dimmed, marked "music video".
- **The queue passes over them** as it moves on, marked "music video" in Up next, as it passes over a song you dislike. One you pick still plays. Turning the setting on marks the music videos queued already, and the one that plays plays to its end.
- Songs, podcasts' episodes, Spotify's tracks and the music on your computer stay.

**Hide YouTube Shorts playlists**, beside it and off by default, keeps YouTube Music's playlists of Shorts out of Home and the search. MixMusic tells them by their ID, which starts with "SS": YouTube doesn't say so anywhere, and may change it. It's kept as `hideShortsPlaylists`.

## The queue and Up next

The Queue button by the player, or Ctrl+J (⌘J), shows Up next at the right of the window: the track playing, then what plays after it.

- **Played:** the tracks the queue played before the one playing stay in Up next, muted, under Played, above Now playing. Up next opens on Now playing, and comes back to it as the next track plays: scroll up to see them. Double-click one, or tap it on a phone, to play it again, and its menu's **Play next** plays it after the track playing. They don't drag, and stay in the queue.
- **Play next,** in a track's or a list's menu, puts it right after the track playing. **Add to queue** puts it after the tracks you added, and before those of the radio. During an album or a playlist, that is after the rest of the list too. To bring a track already in Up next forward, use **Play next** in its menu: it moves the track right after the one playing, and a radio track moved so counts as one you added.
- **In one step:** a song's or an episode's row shows a queue button in place of its length while the pointer is over it, but in Up next and while tracks are selected, whose bar has Add to queue. A song's tile shows Add to queue and Play next beside its play button. With the keyboard's focus in a row, Shift+Enter adds the track to the queue and Alt+Enter (⌥Enter) plays it next. A track goes to the end even when Up next holds it already.
- **While nothing plays,** Add to queue plays what it adds, as Play next does: from a row, a tile, a menu, the bar of the tracks selected and a list's More menu. Plugins and AI assistants only add to the queue.
- **Drag** a track in Up next to move it, and use the × on its row, its menu's Remove from the queue or a [swipe of its row](#playing-from-anywhere) to take it out. Clear takes out every track after the one playing. Double-click a track to play it. On a phone or a tablet, tap a track to play it, and hold it still for half a second to lift it, then drag it where it goes: a swipe from it scrolls the list.
- **Undo a removal:** taking a track out of Up next shows "Removed Midnight City from the queue" with **undo**, which puts the same track back right after the one it followed, in the shuffled order and in the queue's own order alike. If that track has left the queue or played since, the toast says the queue changed, and nothing moves.
- **Marks** after the artists tell what a track is: "radio" for those a radio added, "skipped" for a song the queue passes over as you dislike it, "made with AI" for one it passes over as YouTube labels it so, and "music video" for one it passes over as [your settings hide music videos](#hiding-music-videos-and-shorts-playlists). Clicking a skipped track's cover still plays it.
- **In a wide window,** the player bar shows the track that plays next under the one playing, while Up next is closed.
- **After a restart,** the queue comes back on the track that played, where it was, with up to 500 tracks around it, and so do the [other queues](#several-queues).

### Several queues

MixMusic keeps up to 10 queues, so that you can hear one album and then go back to where you were in a long shuffled playlist. Playing an album, a playlist or a mix still replaces the queue that is active, as it always did; it is the other queues that stay.

- **Queues,** in Up next's head beside Save and Clear, in the head of the mini player's queue and on the phone's queue page, opens a menu of the queues, each with its name and its place, "12 of 240", the active one checked. Choosing one switches to it. What plays pauses and stays in the queue you left; the queue you chose comes back paused on its track, at its position.
- **Each queue keeps its own** tracks, current track and position, Shuffle and the order it was shuffled from, Repeat, and which entries came from a radio, haven't played or were chosen. A new queue starts with Shuffle and Repeat off.
- **New queue,** in the same menu and in the command palette, switches to an empty queue. When MixMusic keeps 10 queues already, it says so and asks you to delete one first.
- **Names:** a queue takes the name of the album, playlist, mix or radio that filled it; one filled by a track alone, or by another way, shows the title of its current track. **Rename** and **Delete** are submenus of the menu, which list the queues. Deleting the active queue switches to the one you used last, and the last queue left can't be deleted.
- **Play in a new queue,** in the menus of tracks, albums, playlists and mixes, starts a new queue with it and keeps the one that played.
- **The command palette** has **New queue**, and **Switch queue: …** for each queue but the active one.
- **Rooms, remote control and assistants:** these see the active queue only. In a room you host, a switch is as if you paused and held another track: guests follow what your player holds, and the room goes on. While you're a guest of a room, the queues can't change; your own queue comes back when you leave. **Move to …** on [remote control](remote-control.md) moves the active queue, and a queue another computer hands over replaces the active one here. Switching also pauses a Spotify Connect device that plays a queue's track. AI assistants and plugins see and change the active queue only.
- **After a restart,** all the queues come back. A queue keeps all its tracks while MixMusic runs; a restart keeps up to 500 around its current one, as for the queue before. A [backup](data-and-privacy.md#back-up-and-restore) of the queue part holds every queue.

### Saving the queue

**Save**, beside Clear in Up next's head, and in the head of the mini player's queue, keeps a queue you built by hand, or a good radio, whole. Its menu's first line, "The whole queue: 87 tracks", says what it takes: every track of the queue in the order it plays, the tracks played too, so the shuffled order while Shuffle is on, and the radio's tracks. The tracks the queue passes over (marked skipped, made with AI, or hidden by your settings) stay out, and a track queued twice goes in once. The command palette's **Save the queue as a mix** does what New mix… does.

- **New mix…** asks for a name, "Queue, 13 November" to start with, and makes the mix; the toast says "Created Queue, 13 November with 87 tracks", with **Open**. Below it, your mixes: the tracks a mix holds already stay out, and the toast offers to add them anyway.
- **YouTube Music**, while you're signed in there: **New playlist…** makes a private playlist, and your playlists you may change take the tracks too. Spotify tracks go in as their recordings on YouTube Music, which MixMusic finds first, while a toast tells how far it is ("Finding the tracks on YouTube Music… 120 of 1,000"); files on this computer stay out.
- **Spotify**, while you're signed in there: its first line says that only the Spotify tracks go there, and how many; **New playlist…** makes a private playlist, and your playlists you may change take them too.
- **A playlist that was there** keeps out the tracks it holds already, and the toast offers **Add anyway**.
- **Choose playlists…**, at the menu's foot, lists your mixes and the playlists you may change on both services, with a box that searches them by name: tick several, and one save fills each of them.
- **The toast says** how many tracks went in, and why the others didn't, as "Created Queue, 13 November with 187 of 200 tracks: 9 not found on YouTube Music, 4 files on this computer". A new playlist opens once it's made.
- **Long queues:** a queue of thousands saves as a mix in one write, without holding the window up. YouTube Music takes 50 tracks with the call that makes a playlist and 50 with each edit after it, and Spotify 100 in each add: a write that fails is tried up to 3 times. Save as a YouTube Music playlist, in the menu of an album or a playlist, and a mix's Share go the same way, and tell the same counts.
- **After a restart,** the queue holds the 500 tracks around the one that played, so a save holds those at most.

## Shuffle and repeat

- **Shuffle** (Ctrl+S, ⌘S): the tracks after the one playing play in a random order, with the tracks before it that haven't played yet among them. Your own tracks stay ahead of the radio's. Turning it off puts the queue back in its order, and the tracks you added with Play next or Add to queue back where you added them. The Shuffle buttons of albums, playlists, mixes and liked songs start at a random song you don't dislike.
- **Repeat** (Ctrl+R, ⌘R) goes from off to Repeat: all, which plays the queue again from its start, to Repeat: one, which plays the track again, and back to off.
- **Previous** (Ctrl+←) starts the track again once it played for more than 3 seconds, and goes to the track before otherwise. **Next** (Ctrl+→) goes to the next one.

## Autoplay and radios

A radio plays tracks like one you choose, from YouTube Music.

- **Autoplay,** in Settings › Playback › Sound and on by default: when the queue runs out, a radio of what you played carries on. Its songs join Up next while the last song plays, so the radio's first song starts as that one ends, or fades in under it with Crossfade on. Turning Autoplay off, or Repeat on, before the radio plays takes its songs out again.
- **Autoplay plays,** under Autoplay, picks how many of the songs autoplay adds are by artists new to you: **Familiar** (about 1 in 6), **Balanced** (1 in 3, the default) or **Discover** (1 in 2). What you finish or skip in the last 90 minutes moves it a little within a range of its own: 12 to 24%, 22 to 46% and 40 to 64%. An artist you played, liked or follow stays familiar as its score fades. See [What autoplay learns](#what-autoplay-learns).
- **Find new music through ListenBrainz,** under Autoplay in Settings › Playback › Sound and off by default: up to 3 songs of artists like the 2 you play most join autoplay and the Picked for you shelf, so that they reach past what YouTube Music's radios suggest. It does nothing while **Autoplay plays** is Familiar: only Balanced and Discover look for new artists. The radios you start never carry them. [MusicBrainz](https://musicbrainz.org) finds each of the 2 artists, by an exact name it scores 95 or more, and [ListenBrainz](https://listenbrainz.org)'s LB Radio gives recordings of 2 similar artists, 2 each, or, when it gives none, of up to 2 of the artists' genres. MixMusic searches YouTube Music for each recording and plays it only when its title, artists and version are the same and its length is near, so a wrong version never plays; at most 3 are matched at a time. They pass your dislikes and Hide explicit content like any radio song. A search runs in the background, so the first autoplay after you turn it on doesn't have them, and what it finds is kept for a day. While it is on, the names and genres of those 2 artists go to MusicBrainz and ListenBrainz, never your history, and nothing is sent in a [private session](accounts.md#private-session). Offline, or when either service fails or asks MixMusic to wait, it stays silent and YouTube Music's radios carry on alone. [Data and privacy](data-and-privacy.md) has what each service gets.
- **Start radio,** in a track's menu or a list's More menu, plays the track, then a radio of it. The command palette's "Start a radio of what plays" does it for the track playing; [Settings › Shortcuts](settings.md#change-a-shortcut) can give it a key.
- **What a radio plays:** songs like the one it started from, leaving out the songs you dislike and, while Skip songs made with AI is on, passing over those YouTube labels as made with AI. It passes over other uploads and the music videos of songs already in the queue, and leaves out covers, mashups and other uploads unless it has nothing else. The radio of a music video starts from its song, so it carries on with songs, not more videos.
- A queue that ends on a podcast episode stops, rather than start a radio.
- After a song on this computer or on your music server, which has no radio, autoplay carries on from your own songs: the liked ones, your history, your downloads and the music on this computer, picked as below.

### What autoplay learns

MixMusic learns what you like from what you do on this computer, and re-ranks the radios of autoplay by it. It sends nothing of it to any service, and a [private session](accounts.md) teaches it nothing.

- **What it counts.** A play that counted adds 1, a full listen (80% or more heard) 2.5, an early skip (Next, or a click on another entry, before 20 seconds and 20% of the song) takes 2.5 off, a like adds 5 to the song and 4 to its artist, and an artist you follow adds 4 when songs are ranked. Scores halve every 30 days and stay between -8 and 8. A repeat within 10 minutes adds nothing, and two early skips rest a song for 20 minutes. A song that failed to load, one passed over as disliked or made with AI, and autoplay's own moves are never skips.
- **One song** is a song across its uploads and its copies on each service. The profile keeps up to 5,000 songs and 2,000 artists, the weakest let go first, in `taste.json` in the data folder. It is seeded once from the play log, goes with **Clear history**, and a backup's library part carries it.
- **What autoplay does with it.** Below 20 counted plays, the radio stays as YouTube Music makes it. After, autoplay asks the radios of two songs, the one that ended and one of the songs you play most, and picks up to 25 from both: an artist takes at most max(2, ceil(25 / artists in the pool)) of them and never plays twice in a row, a song rests 30 minutes after it counted, and an artist cools down over 6 hours. It only ranks what Hide explicit content, your dislikes and the other filters let through, and both Skip settings and the queue's de-duplication still apply. The radio request itself always sends the tuner value `AUTOMIX_SETTING_NORMAL`.
- **Hide from suggestions,** in the menu of a song autoplay added or of a shelf's song, keeps it out of autoplay and the shelves without a dislike on YouTube Music, with **Undo**. Up to 2,000 are kept. **Bring back hidden songs,** under Autoplay plays, clears them.

## Crossfade and gapless playback

- **Crossfade,** in Settings › Playback › Sound: tracks overlap by 0 to 30 seconds, in steps of half a second, the next fading in as the one before fades out, the two keeping their loudness through the fade: two unlike songs keep their full loudness halfway, where a straight fade dips 3 dB, and the [limiter](#even-loudness-volume-levelling-and-the-volume) holds back what two loud songs overlapping pass full scale by. It's off by default, and a song crossfades only when it is longer than three times the fade, so a fade of 30 seconds needs a song of more than 90.
- **Past the silence.** Once MixMusic has measured the end of the song playing and the start of the next, from their audio as it downloads, the fade ends where the song falls silent (a second or more under -50 dBFS) or has faded out, and the next song starts after the silence it opens with. A fade never passes over more than 12 seconds of music, nor starts the next song past a quarter of its length. Until both are measured, the fade starts as before, its seconds before the end.
- **Automix,** a switch in the Crossfade row and off by default, blends each song into the next on the beat. MixMusic measures the tempo, beats, downbeats and key of the last 70 seconds of the song playing and the first 45 of the next, on your computer. When both beats are clear, and the next song can reach the tempo of the one ending by playing up to 10% slower or 25% faster (or at half or double its tempo), it does, at its own pitch, its beats on the other's, and glides back to your song speed after the blend. The bass hands over from one song to the other on a beat. When only one song's beats are clear enough, or the tempos are too far apart, the next song comes in on a downbeat at its own tempo, as the one ending rides a low-pass filter down. Otherwise the songs fade as with Crossfade. **Longest blend,** beside it, sets how long the songs play together at most: 4, 8 (the default), 16 or 32 bars, in whole bars of at least 4 seconds, and 8 beats when their keys clash. The blend starts on a downbeat, or where an 8-bar phrase ends, and when both songs sing through most of it, by their synced lyrics, an exit where they don't is taken. With Automix on, the Crossfade slider sets the fade of the songs it can't blend on the beat, or 6 seconds at 0.
- **Loop mix,** part of Automix with no switch of its own: when both songs' beats are clear but their tempos are too far apart to match, such as 95 and 125 BPM, the song ending hands over to a loop of 4 bars where no one sings, found in its last minute (or 2 bars, or 1), and the next song comes in on a loop of its own from its first 45 seconds, its bass cut. Both play at one tempo, which glides from the one song's to the other's by at most 2.5 BPM a bar, over 2 to 24 bars (halving or doubling counts, so 70 into 140 BPM needs no glide), then the song ending drains away and the next plays on from its loop at your song speed. MixMusic tells where no one sings from the songs' synced lyrics, or lyrics that mark a song as instrumental: songs whose lyrics tell neither, and pairs more than 60 BPM apart, blend on the beat as before. The next song's audio arriving late holds the loop rather than the blend; a seek or **Next** ends it.
- **Match keys,** under Longest blend while Automix is on, and off by default: when the two songs' keys clash, the song ending moves its pitch by 1 or 2 semitones toward the next one's key as the blend starts, at its own tempo, and the blend keeps its length. Without it, such a blend is shortened to 8 beats. Songs playing in different sound moods blend as without it.
- **On screen:** a mark on the seek bar shows where the blend starts once both songs are measured and their lyrics have told when they sing, and the last 16 beats before it count down beside the time. **Track info** of the song playing tells its tempo and how it blends into the next, or why the blend is plainer: a loop mix names the bars of its loop and of the whole blend, and Match keys how far the pitch moves. The player bar keeps showing your song speed. Songs under 45 seconds fade as with Crossfade, a song you pick or skip to starts at once, and a seek or **Next** ends a blend.
- **Keep albums gapless,** right under Crossfade while it or Automix is on, and on by default: the songs of one album play straight on, without a crossfade, as a live album's, a concept album's or a classical work's run into each other. The step out of an album still crossfades. Two tracks join when they're of the same album, on the same service, the next comes right after the one playing in the queue's own order (with Shuffle on, the order from before it), and neither was added by Autoplay. When both tell their place on the album, the next is the following track of the same disc, or track 1 of the next disc. So a shuffled album crossfades, but between neighbours that land in order, and so does Repeat all's step back to the first track. A Spotify track that plays from YouTube Music joins only when both recordings are songs, not music videos, which often start or end otherwise. MixMusic asks again four times a second until the fade would start, so a change to the queue in a track's last seconds counts.
- **With Crossfade off,** the next track starts on the sample right after the last one of the track before, with no silence and no fade-in, so a live album or a concept album plays on as it was recorded. The same goes for the songs of an album that Keep albums gapless plays straight on, and wherever a track ends without a crossfade. MixMusic finds the next track a second into the one playing and loads it ahead, so skipping ahead is quick too; on a metered connection, it loads at its turn, unless [Fetch ahead on metered connections](library.md#the-offline-cache) is on. With Even loudness on, the next song of the same album starts at the level of the one before and glides to its own. A next track that couldn't load in time, a live stream, a podcast episode, and tracks that Spotify plays start as the one before ends, after a moment. A [cast device](casting.md#what-stays-in-mixmusic) goes on to the next track without a gap by itself, from a queue of its own.
- **A pause in a song's last seconds** holds, with Crossfade on: the next song doesn't fade in a moment later.
- **A next song that loads late** holds the fade: the song playing keeps its volume until the next one's audio comes, and the next fades in from silence then, or starts at full volume with under half a second of the one before left. A pause during the fade holds it too, however long.
- **Spotify songs that play in MixMusic itself** follow one another without a gap, as Spotify goes on to the next by itself, and a YouTube Music song after them starts without a wait.
- Podcast episodes never crossfade, and tracks don't crossfade on a [cast device](casting.md).

## Even loudness, volume levelling and the volume

- **Even loudness,** in Settings › Playback › Sound and on by default, brings YouTube Music tracks and the music on this computer to one level from their first note, -14 LKFS at first, using YouTube's own measure of each, a file's ReplayGain or R128 tags, or MixMusic's own measure of a file whose tags tell nothing, taken in the background, so none jumps out: loud tracks are turned down, and quiet ones up, by 6 dB at most. A recording at -22 LKFS plays at -16 LKFS. **Loudness level,** under it while it's on, chooses that level: -20, -14 (the default), -11 or -7 LKFS. A lower level turns more tracks down, and further. A higher one turns more tracks up, by the same 6 dB at most. Track info says how far a track is turned down or up, and names the level. Loud masters play 4 to 7 dB quieter than without it: turn up your system's volume, or turn Even loudness off, if they sound too quiet. A track keeps its level offline too, once measured. **Keep albums' dynamics,** under it and on by default, plays the songs of one album played in order at the album's loudness, so a quiet song stays quiet within its album, and **Measure files' loudness,** on by default, measures the files whose tags tell nothing, one at a time in the background. Spotify tracks that Spotify plays keep Spotify's own loudness, and live streams play at their own level, as YouTube measures none. [The audio engine](audio-engine.md#even-loudness) tells how it's done.
- **Volume levelling,** off by default, squeezes loud and quiet moments closer together as they play, and lifts quiet recordings.
- **The limiter,** always on, holds every sample just under full scale, after the equalizer, the effects and Volume levelling and before the volume, so a quiet track turned up, an equalizer boost or two songs overlapping in a crossfade never clip. It reacts at once, so it delays nothing, lets go over 80 ms, and leaves a track that needs nothing exactly as it is. [The audio engine](audio-engine.md#the-limiter) tells more.
- **The volume slider** has even steps of loudness: each tenth of it is 6 dB, and ↑ or ↓ changes it by about 3 dB. The mouse wheel over it turns it up and down, M mutes, and the speaker button beside it mutes and unmutes.
- **Volume curve,** in Settings › Playback › Volume: **Natural**, the default, gives the slider those even steps of loudness. On **Linear**, the level grows evenly along the slider: its middle plays at half the level, 6 dB down rather than 30, and the steps near the top are small, those near the foot large. The slider stays where it is when you change the curve; how loud that is changes. Spotify tracks play on the same curve, in MixMusic and on Spotify Connect, and the volume keys, the mouse wheel and the mini player's volume follow it too.

## The equalizer

Settings › Playback › Equalizer shapes the sound of what MixMusic plays itself.

![Settings › Playback scrolled to the Equalizer group: the Equalizer switch turned on, the Preset menu set to Custom, and the sliders of the preamp and the ten bands from 32 Hz to 16 kHz, each with its gain above it](shots/equalizer.webp)

- **Sound effects,** at the head of the group and on by default: off, the equalizer, the [reverb and the echo](#reverb-and-echo), crossfeed and stereo width stop at once and keep their settings, to hear a track as it is. Balance and mono still apply, as they serve how you hear.
- **Equalizer** turns the equalizer on and off.
- **Preset:** 23 built-in presets, each written for these bands: Flat, Bass boost, Bass reducer, Treble boost, Treble reducer, Vocal, Spoken word, Acoustic, Classical, Dance, Electronic, Hip-hop, Jazz, Metal, Piano, Pop, R&B, Rock, Live, Late night, Lo-fi, Small speakers and Warm. Choosing one turns the equalizer on. Your own presets follow them.
- **Presets of your own:** **Save as…**, beside the menu, keeps the bands, the preamp and Auto headroom, with balance, mono, crossfeed and stereo width, under a name of up to 48 characters; a built-in preset's name is taken. Saving under the name of one of yours, ignoring case, asks before it replaces that preset. Keep as many as you like. While one of yours plays, **Rename…**, **Delete** and **Export…** under the menu rename it, delete it, the sound staying as it is, or save it as a JSON file. **Export all…** saves all of yours in one file, and **Import…** adds those of a file, asking before it replaces presets of the same names. They're kept in `settings.json`, under `equalizer.presets`, and an edit of it shows at once.
- **Simple mode:** three sliders, **Bass**, **Mid** and **Treble**, each from -12 to +12 dB in half steps, in place of the ten bands, which they move. Bass doubles as a bass boost of the strength you choose. Turning it on sets the three from the bands, which stay as they are until one of the three moves.
- **Auto headroom,** on by default: the preamp turns down as much as the bands boost at their peak, plus half a decibel, so that the equalizer makes no note louder than it came in, and a boost can't clip. The preamp's slider shows that cut, and moving it turns Auto headroom off. A preset never touches the preamp, so presets that boost play quieter than they did before Auto headroom.
- **Bands:** a preamp, from -30 to +12 dB, and ten bands, at 32, 64, 125, 250 and 500 Hz and 1, 2, 4, 8 and 16 kHz, each from -12 to +12 dB in half steps. Moving a band makes the preset Custom.

Settings › Playback › Sound has four more, under Play 5.1 surround:

- **Balance,** from full left to full right, comes to rest at the centre as it passes. The side it leans to stays as it is, and the other plays quieter. With 5.1 surround, the left speakers weigh against the right ones, and the centre and the subwoofer stay.
- **Mono** plays both sides mixed on each, for hearing on one side or with one earbud. With 5.1 surround, each left speaker plays mixed with its right one.
- **Crossfeed,** for headphones, from 0%, off, to 100%: each ear hears a softened, slightly later copy of the other side, as from speakers, after Bauer's method. A sound in the middle stays as it is.
- **Stereo width,** from 0%, mono, through 100%, as recorded, to 200%. A wider setting turns the middle down rather than the sides up, so that nothing plays past full scale.
- Crossfeed and stereo width play on stereo. While 5.1 surround plays on six speakers, they're skipped, as a note under them says, and while Sound effects is off they wait, as another says.

Each of these, like the equalizer, glides to a new setting without a click, and does nothing at all at its neutral setting. They work on YouTube Music, on Spotify tracks played from their recording there, and on the music on this computer. They don't reach a [cast device](casting.md), and Spotify's own player takes no equalizer from apps: for Spotify tracks that Spotify plays, use your system's equalizer. [The audio engine](audio-engine.md#the-equalizer) tells how the bands and the rest are made.

### Headphones

Every model of headphones colours the sound in its own way. **Headphones**, in Settings › Playback › Equalizer, corrects yours with a profile of [AutoEq](https://github.com/jaakkopasanen/AutoEq), which turns the response measured of your model toward a neutral target, or with a ParametricEQ.txt file of your own.

- **Choose…** opens the list of AutoEq's profiles, over 8,800 of some 6,000 models. Type to find yours, by the model, or by who measured it. Each row tells who measured the model, and on what rig; the profiles of a model share its name, as do its variants, as with noise cancelling on and off. Pick one, and it plays. **None**, at the top and the default, turns the correction off.
- **Import file…** reads a ParametricEQ.txt in Equalizer APO's format, as AutoEq writes them: its preamp, and up to 20 filters, peaking, low-shelf, high-shelf, low-pass and high-pass, each with its own frequency, gain and Q. A file that doesn't read, or holds more, says which line and why, and changes nothing. [The audio engine](audio-engine.md#headphones) tells what it reads.
- The correction plays after the ten bands, as its own step, so your bands and presets stay as they are. It plays whether the equalizer and Sound effects are on or not, as it corrects your headphones, and on every speaker of 5.1 too. Changing it fades from one to the other, without a click.
- The list comes from AutoEq on GitHub, the first time you open it, and is checked for new profiles once a week at most. A profile is downloaded when you pick it. Both are kept in your data folder, and the correction chosen is kept in `settings.json`, so it plays without the network. Without it, the list says so, shows the one kept, and the profiles you picked before still play. A profile that doesn't download says why, and the correction stays as it was. No key or account is needed, and MixMusic sends nothing but the requests for those files.
- AutoEq is by Jaakko Pasanen, under the MIT license, and each profile is made from the measurements of the source it names. Like the equalizer, the correction doesn't reach Spotify played by Spotify, or a cast device.

### Reverb and echo

**Reverb** and **Echo**, in Settings › Playback under the equalizer, play the music in a room, or repeat it a moment later. Both are off by default, and both play after the equalizer.

- **Reverb:** its switch, a **Room**, and a **Mix**, from 0% to 100%, 25% at first: how much of the room plays against the music's own sound. At 100%, the room plays alone. Choosing a room turns the reverb on.
  - **Small room:** close walls, a short, warm sound of about 0.6 seconds that keeps voices up front.
  - **Hall,** the default: a concert hall, a full, smooth sound of about 2.4 seconds, after a short pause.
  - **Plate:** a studio's metal plate, dense and bright, about 1.8 seconds, as on many voices.
  - **Large space:** a vast space, as a cathedral, that rings for about 4 seconds.
- **Echo:** its switch, three presets, and three sliders. Choosing a preset turns the echo on and sets the sliders; moving a slider makes it Custom.
  - **Slapback,** the default: one quick repeat, 120 ms later.
  - **Quarter note:** repeats every 500 ms, a quarter note at 120 beats a minute, fading after a few.
  - **Long tail:** repeats every 750 ms, each feeding the next, for a long trail.
  - **Time,** from 20 to 2,000 ms in steps of 10 ms: from the music to its first repeat, and from each repeat to the next. **Feedback,** from 0%, a single repeat, to 90%: how loud each repeat plays against the one before. **Mix,** from 0% to 100%, as the reverb's.
- The echo plays first, so that its repeats sound in the room. Each change glides without a click, a new room fading in over the one before, and at a mix of 0%, or off, each does nothing at all. While Sound effects is off, they wait, as a note under them says.
- Seeking, stopping, or a pause long enough for your system's output to close, clears what still rings, so that an old tail never plays when the music starts again. The next track lets it ring out.
- With 5.1 surround on six speakers, the echo repeats every speaker on its own, and the room plays on the front and the surround speakers; the centre, where voices sit, and the subwoofer stay dry.
- Like the equalizer, they shape only what MixMusic plays itself, not Spotify played by Spotify or a cast device. [The audio engine](audio-engine.md#reverb-and-echo) tells how they're made.

## Speed

MixMusic plays songs faster or slower, from a fifth of their speed to three times it, at their own pitch, or at the [pitch](#pitch) you set.

- **The speed button,** beside the volume, shows the speed while it isn't 1×. It opens a menu of steps, 0.75×, 1× (normal), 1.1×, 1.25×, 1.5×, 1.75× and 2×, with a slider below them for every speed from 0.2× to 3×, by 0.01. The pitch of songs and the sound moods follow in the same menu.
- **Settings › Playback › Speed** has a slider for Songs and one for Podcasts, each with a normal link while it isn't 1×. Podcast episodes play at their own speed, apart from songs' (see [Podcasts](podcasts.md#speed)); the button, the commands and the media controls change the speed of the kind that plays.
- **The commands** Speed up and Slow down move the speed to the next quarter (1.1× goes up to 1.25×), and Normal speed sets 1×. Slow down stops at 0.25×, then 0.2×. They have no keys until you give them some in Settings › Shortcuts.
- **The [mini player](desktop.md#the-mini-player)** has the speed in its menu, on a right click.

The player bar shows the speed after the artists while it isn't 1×. The clock, the seek bar and synced lyrics keep the track's own time, a crossfade lasts the seconds you hear, and Last.fm counts how much of a song you heard. The system's media controls move on at the speed, and setting the rate over MPRIS on Linux sets it.

Spotify plays its own tracks and episodes at their own speed, in MixMusic or on Spotify Connect: for those, the speed button is dimmed, and its tip tells why. Live streams play as they're broadcast: their speed button opens with the speed dimmed, as they take a pitch. Spotify tracks played from YouTube Music take the speed. A [cast device](casting.md) takes the speed as a rate; one that turns a speed down, as some may under 0.5×, keeps the speed it had, and MixMusic says so.

### Pitch

Songs play higher or lower than their own pitch, at any speed: from 24 semitones down to 12 up, by 0.05 of a semitone (5 cents), 0 at first.

- **Settings › Playback › Speed › Pitch,** under Songs, tells the pitch in semitones and as a ratio, as "+2 semitones, 1.122×". The minus and plus buttons move it a semitone, the slider goes from 12 semitones down to 12 up by half a semitone, as do its arrow keys. A pitch set before in finer steps, or beyond the slider (down to 24 semitones), stays until you move the slider. **normal** puts back the songs' own pitch.
- **The speed button's menu** has a pitch slider under the speed, with a semitone down and up beside it, and the presets -12, -7, -5, 0, +5, +7 and +12. The [mini player](desktop.md#the-mini-player)'s menu has them too.
- **The commands** Pitch up and Pitch down move it a semitone, and Normal pitch sets 0. They have no keys until you give them some in Settings › Shortcuts. Settings' search finds the row by pitch, key, transpose and semitone.
- **Keep the pitch,** a switch under it and on at first, keeps songs at their own pitch at any speed. Off, a song's speed moves its pitch too, as a record's does: 0.5× plays an octave lower, 2× an octave higher, and the pitch you set adds to that. The speed of songs then says their pitch moves with it, and so does the player bar.

The player bar shows the pitch after the speed while it isn't 0, and plugins read it in `api.player.state()`. The pitch is one setting for every song: podcast episodes keep their own pitch, as do the tracks Spotify's players and a cast device play; for those, the pitch is dimmed, and its tip tells why. A live stream takes it, at its own speed, and so do a [listening room](listen-with-friends.md)'s songs, each listener's at their own pitch, as it doesn't move their tempo. While a [sound mood](#sound-moods) plays, the mood sets the pitch: Pitch and Keep the pitch are dimmed until it's off. A change while a song plays fades over 5 ms, without a click, and the clock and synced lyrics stay where they are. [The audio engine](audio-engine.md#pitch) tells how it's made.

## A-B loop

MixMusic plays a part of a song over and over, to learn a solo, a dance step or the words of a fast verse.

- **Set loop start (A)** and **Set loop end (B)** are in the More menu of the now playing page (the button with three dots beside the full-screen buttons) and in the command palette, and are commands with no keys until you give them some in Settings › Shortcuts. A marks the song's time now. B marks where the part ends, and plays the part from A at once; with no A, the song's start is A. B has to come after A.
- **The seek bars** shade the part, with a handle at each end. On the player bar and the now playing page, drag a handle to move it; the part plays from its start when you let go. The pointer over the part tells its times.
- **Clear loop,** in the same places, and Esc on the now playing page, play the song on from where it is. A seek outside the part, Next, Previous or another song clear it too; a seek inside it keeps it.
- **The jump from B to A** is made by the audio engine on the sample, with a crossfade of 10 ms, so that it doesn't click or wait for the player's clock. A part longer than 3 minutes, or one that reaches the song's very end, is repeated by seeking instead, which leaves a short gap at each jump.
- **Speed** applies inside the loop, so a part can be slowed down to learn it. The loop is not a new play: the play counts once as before, and the loop adds no scrobble or history entry. While a loop is set the song never reaches its end, so Crossfade, gapless joins, Automix and the sleep timer's end of track wait for you to clear it.
- **Where it works:** songs and episodes MixMusic plays itself, from YouTube Music, files on this computer, and Spotify tracks played from their YouTube Music recording. A live stream, a Spotify device and a cast device play their sound elsewhere: the items are dimmed, with the reason.

## Skip silence

**Skip silence,** in Settings › Playback › Speed below Songs and Podcasts and off at first, passes over the long silences in what MixMusic plays itself: a silent intro or ending, the minutes before a hidden track, dead air in an episode.

- **What is silence:** a stretch where every channel stays under -50 dBFS, the level under which [Automix](#crossfade-and-gapless-playback) takes a song's ends for silence, though tested on each sample's peak, in the audio as it was recorded: before the speed, Even loudness, the equalizer and the volume, so none of them changes it. Nothing louder is ever passed over.
- **How much passes:** only a silence of a second or more of the track's own time, so rests and breaths play as recorded. Of a longer one, a quarter of a second plays at each side, joined by a fade of 10 ms so that it can't click: a silence of any length sounds as half a second. MixMusic crosses what it passes over as fast as it decodes the audio, 40 times as fast as it plays or more, and shows no buffering meanwhile.
- **Everywhere, or only at the start and end:** the choice under the switch. **Everywhere,** the default, passes over long silences wherever they are. **Only at the start and end** passes over only the silence before a track's first sound and the one after its last, so a song with silent beats keeps its rhythm and the gap before a hidden track plays out. MixMusic finds that a silence lasts to the end by reading ahead in the file, or in the audio it downloaded already, never further; where that audio hasn't come yet, the silence plays as recorded.
- **The track's own time:** the clock, the seek bar, synced lyrics and where an episode resumes keep the track's own time, and jump forward over what was passed over. Last.fm and the minutes of Stats count the time heard, so the silence passed over isn't counted.
- **With Crossfade:** once MixMusic has measured where a song falls silent, the fade starts there, before its silence. Until then the fade is planned by the song's full length, so a silence passed over at its end can bring its end sooner: the next track then starts at once, at full volume, as without a crossfade.

While [exclusive mode](#exclusive-mode) is on, Skip silence is set aside, as it changes the audio that reaches the device. It reaches YouTube Music, Spotify tracks played from YouTube Music, the music on this computer, your music server, downloads and episodes, on Windows, macOS, Linux and phones alike. Live streams play as they're broadcast, what Spotify's players and a [cast device](casting.md) play keeps every silence, and so does a [listening room](listen-with-friends.md) you join as a guest, in step with its host; the row says so. [The audio engine](audio-engine.md#skipping-silence) tells how it's done.

## Sound moods

A sound mood changes how songs sound, beside their speed: as a fan's upload of a song slowed down, sped up or turning around your head would, while the plays and the likes count for the song itself.

- **Off,** the default: songs play as they are, sample for sample.
- **Slowed + reverb** plays at 0.85×, 2.81 semitones lower, in the concert hall of [the reverb](#reverb-and-echo), its room at 50% and the song's own sound at 80%.
- **Nightcore** plays at 1.25×, 3.86 semitones higher, with no reverb.
- **8D** plays at 1×, turning around your head in the same hall, at 22% and the song's sound at 91%. The ear turned from the sound hears it up to 0.66 ms later, with fewer highs, as a head shades it; each ear keeps its own side of the song, and the level stays within 1 dB all the way around. It's best heard in headphones; on [5.1 speakers](audio-engine.md#surround-sound), the sound turns around the five of them. **8D period,** from 3 to 30 seconds by 0.5 (8 at first), is how long a turn takes, and **8D direction** which way it passes in front of you, left to right or right to left. Turning 8D on or off fades over 50 ms. One turn carries on through a crossfade, into the next track and across a seek, and stands still while the music is paused.

Choose one in **Settings › Playback › Sound mood**, under the speed, in the speed button's menu, in the [mini player](desktop.md#the-mini-player)'s menu on a right click, or with the commands Sound mood: Off, Slowed + reverb, Nightcore and 8D. While one plays, the player bar names it after the artists; a click on its name turns it off. While a mood plays, its reverb takes the place of the room you set.

The speed you set plays on top of the mood and moves only the tempo: 1.5× in Slowed + reverb plays at 1.275×, 2.81 semitones lower. The rate you hear goes no faster than 3×, so it runs from 0.17× to 2.55× in Slowed + reverb and from 0.25× to 3× in Nightcore. The speed button and Settings show the speed you set; the clock, synced lyrics, crossfade, Last.fm, Discord, plugins, the system's media controls and the picture of music videos follow the rate you hear, and a rate set over MPRIS on Linux is a rate to hear: MixMusic keeps it over the mood's shift as the speed.

Moods play the songs MixMusic plays itself. Podcast episodes play as they are, and so does what Spotify's players and a [cast device](casting.md) play, which takes only a speed: there, the moods are dimmed in the menus, and their tips tell why. A live stream plays as it's broadcast, and a [listening room](listen-with-friends.md) in step with its guests: they play no Nightcore, and only the reverb of Slowed + reverb. The moods sound the same on Windows, macOS and Linux, and [the audio engine](audio-engine.md#sound-moods) tells how they're made.

## Dislikes and skipping

Dislike a song you never want to hear again:

- with the thumbs-down beside the heart, in the player bar, on the now playing page and in the mini player;
- with Dislike in any track's menu;
- with Ctrl+D (⌘D on macOS) for the song playing, or from any app with a [global shortcut](desktop.md#global-shortcuts) of your own.

A disliked song that plays moves on at once, and a toast's undo takes the dislike back and goes back to the song where it was. From then on, the queue passes over the song as it moves on, forward and back, radios leave it out, and the play buttons of albums, playlists, mixes and artists start at their first song you don't dislike. A song you pick yourself still plays, and Up next shows the songs it skips. To keep out all of an artist's songs, [block the artist](#blocking-an-artist).

A song is liked or disliked, not both: disliking a liked song unlikes it, on Spotify too. Signed in to YouTube Music, your dislikes of its songs go there too; Spotify takes none from apps, so those of its tracks stay in MixMusic. Library › Disliked lists them all (see [Your library](library.md#disliked-songs)), and "Skip songs you dislike" in Settings › Playback › Sound turns the skipping off.

## Blocking an artist

Block an artist whose songs you never want to hear, rather than disliking them one by one:

- **Block artist** in the menu of an artist's page and of their tile, beside Follow;
- **Block artist** in the menu of any track, beside Dislike, which lists each artist credited on it. The same menu opens on the queue's rows and on the player bar's cover.

Once blocked, the item reads **Unblock artist**. A toast says "Blocked" and the artist's name, and its undo takes the block back, goes back to the song that was playing, and follows the artist again if the block unfollowed them.

- **A song is the artist's** when any credited artist matches, featured ones too. Within one service the match is by the artist's ID; across services, or where a credit has no ID, by name, with case, accents and punctuation set aside. Placeholders such as "Various artists" and "Unknown artist" can't be blocked.
- **The queue** passes over every entry of their songs at once, whatever "Skip songs you dislike" says, those you picked by hand too, and a song of theirs that plays moves on, as after a dislike. Queues you start later pass over them too, and Up next marks them "blocked artist". A song of theirs that you pick by hand later still plays. Radios and autoplay leave the artist out, and the notice of autoplay stopping, after three radios in a row of passed-over songs, names blocked artists too.
- **Lists** leave their songs and albums out, as [Hide explicit content](#hiding-explicit-content) does: search results and suggestions, the shelves of Home, Explore, moods, genres and the now playing page, an artist's page, playlists and mixes that aren't your own, new releases, Jump back in, the songs suggested for a playlist, album versions, and what an AI assistant searches. Their tile leaves these lists too, but not the search: there it stays, and their page opens with Unblock artist. Your own lists, such as liked songs and your mixes, still show their songs, dimmed and noted "blocked artist". History and stats keep past plays.
- **Blocked artists**, in Settings › Playback › Sound under "Skip songs you dislike", lists them, the last blocked first, with their service and an Unblock button. There is no limit on how many you block.

`library.json` keeps the list, and no service is told: blocking an artist you follow in MixMusic stops following them there only, and a subscription on YouTube Music or a follow on Spotify stays. Nothing differs between Windows, macOS and Linux.

## Skipping songs made with AI

"Skip songs made with AI", in Settings › Playback › Sound and off by default, passes over the songs YouTube labels as made with AI, as the queue moves on by itself: at the end of a song, on Next and Previous, in autoplay's radios, and from the play and shuffle buttons of a list.

- YouTube labels only some of them, so others still play.
- A song you pick by name plays anyway.
- Skipped songs stay in the queue, dimmed and marked "made with AI", and one notice tells of them.
- MixMusic asks YouTube about each song once, signed out. That can add up to half a second before a song you skip to starts; a song YouTube doesn't answer for within 10 seconds plays.
- What MixMusic keeps of YouTube's answer: a song found labeled is kept for 30 days, on disk, the latest 5,000 of them at most, so it's known after a restart. A song found not labeled is kept for 24 hours, in memory only, so it's asked again after a day or a restart.
- **Lists leave out the songs whose label MixMusic knows.** While the setting is on, a YouTube Music song found labeled doesn't show in the search and what the search box suggests, on Home, in Explore and its moods and genres, on artists' pages, in the playlists and mixes of others, or among the songs suggested for a playlist, as [explicit songs don't](#hiding-explicit-content) while you hide them. Showing a list asks YouTube nothing, so a song whose label isn't known yet shows. A label learned while a page is open, as the queue checks songs, takes effect when the page loads again, so rows don't move under the pointer.
- **Your own lists keep them,** and so do the library, an album's page and the queue: dimmed, marked "made with AI". A song you pick still plays.
- Spotify songs are checked by their recording on YouTube Music, when they play from there.

## Skipping parts of videos

"Skip the parts SponsorBlock marks", in Settings › Playback › Skip parts of videos and off by default, passes over the parts of videos that [SponsorBlock](https://sponsor.ajay.app)'s community marks: music videos that open with a spoken scene, uploads and episodes with sponsor reads. Plain songs seldom have any.

- Once it's on, a box for each kind says what it skips: **Non-music parts**, **Sponsor** and **Self-promotion**, ticked at first, and **Reminders to like or subscribe**, **Intro**, **Outro**, **Preview or recap**, **Hook or greeting** and **Filler**, which skips a lot, so it's off at first.
- A part at the start of a track is passed over with no gap as the track starts, also when it's preloaded or crossfaded into. One in the middle is jumped over as it comes, on screen, minimized or in the tray. One that reaches the end ends the track there, and a crossfade takes its start for the track's end.
- A toast tells of each, such as "Skipped the intro", with **undo**, which goes back to it. Each part is skipped once a play, so seeking back into one plays it.
- The seek bar marks each part it skips, in a colour of the theme for its kind, in the player bar, on the now playing page, in the mini player and around the notch; the pointer over one tells its kind and times. A computer that [controls this one](remote-control.md#control-it) marks them on its page too, with Jump to the highlight.
- **Highlight**, ticked at first, marks the moment SponsorBlock calls a video's best with a dot; **Jump to the highlight**, on the now playing page and in the command palette, plays from there.
- **Leave marked parts out of exports**, off at first, leaves the parts skipped out of the copies [Export…](library.md#export-to-a-folder) writes of downloads too, as the player skips them, without changing their sound. Copies in M4A keep them: MixMusic can't cut those yet.
- Skipped parts count for nothing: a play counts at 30 seconds, or half the track, of what played without them, Last.fm's and ListenBrainz's scrobbles take half of the track without them, and Previous's first 3 seconds leave them out.
- MixMusic asks SponsorBlock of the YouTube recording that plays, a Spotify track's too, as its stream is found, the next track's before it plays, and playback never waits for the answer: one that comes late applies from then on. It never asks of songs on this computer, of tracks Spotify plays, or of live streams, and nothing while it's off. It sends only the first 4 characters of the hash of the video's ID ([what each feature sends](data-and-privacy.md#what-each-feature-sends-where)), and never sends parts or votes.
- A part marked on a video since cut, whose length is more than 2 seconds off the audio's, is left out, as are parts under a second. Answers are kept, those of downloads first, so downloads skip their parts offline too. **Server** takes the https address of a mirror of SponsorBlock.
- A cast device plays the parts: only MixMusic's own player skips them.
- SponsorBlock's data is under [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/): "Uses SponsorBlock data licensed under CC BY-NC-SA 4.0 from https://sponsor.ajay.app/" ([Credits](credits.md)).

## Live streams

YouTube's live streams play, such as its 24/7 radio channels, from about 15 seconds behind the broadcast, for as long as it goes on. [Where the audio streams come from](streams.md#live-streams) tells how they play.

- The player bar and the mini player say "live" in place of the time and the length, and you can't seek. Previous goes to the track before.
- A live stream ends only when its broadcast does.
- After a pause of up to about an hour, it goes on from where it was; after a longer one, from near the live edge.
- It plays at its own level, as YouTube measures none for Even loudness, and at its own speed. Data saver plays its 22 kHz stream.
- It isn't kept in the [offline cache](library.md#the-offline-cache), doesn't download, and isn't scrobbled to Last.fm or ListenBrainz, which hear only that it plays. [Discord](desktop.md#discord) shows how long it played. Live streams don't [cast](casting.md) yet.

## The picture of music videos

Music videos can show their picture on the now playing page, in place of the cover. Turn on "Show the video of music videos" in Settings › Playback › Music videos, press the video button beside the play and next buttons of the now playing page while a music video plays, or use the command "Show or hide the video of music videos".

- The picture is muted and follows MixMusic's own sound, pausing and seeking with it.
- It shows only for official music videos and other uploads, never for live streams. A song shows its own music video only as [Music videos of songs](#music-videos-of-songs) below says.
- It needs the system's web view, WebView2 on Windows and WebKitGTK on Linux: without one, the cover stays, and the setting says why. [Where the audio streams come from](streams.md#the-picture-of-music-videos) tells how the picture keeps in time.
- It's fetched as it plays, at the cost of its height below. Nothing is fetched while it's paused or not shown: on another page, or with the window hidden or minimized. With the mini player open, the main window shows no picture and fetches none; the mini player's own video, once [turned on](desktop.md#the-video-in-the-mini-player), is fetched while it shows the picture, in its cover or as its [video window](desktop.md#the-video-window), and nothing while it is a strip.
- While your system asks for less motion, a button on the cover plays the picture.
- A web view runs beside MixMusic while pictures show, which takes memory until a minute after the last one.
- On a phone, the picture shows in the now playing sheet, in place of its cover; on a tablet in two panes or wider, on the now playing page, as on a computer.
- On a computer, a double click on the picture opens the [full-screen player](desktop.md#the-full-screen-player), where it fills the screen, and closes it there.

### Music videos of songs

A song of YouTube Music, a recording of audio, can have an official music video. Turn on "Show the music video of songs" in Settings › Playback › Music videos, and while such a song plays, its video's picture shows on the now playing page in place of its cover, muted, over the song's own sound. The recording you hear never changes: the song keeps its sound, its equalizer and its speed, and the picture follows the song's clock, pausing, seeking and changing speed with it. It is off at first.

- **Finding the video.** MixMusic first asks YouTube Music which video it pairs with the song, then, failing that, searches its videos for the song's title and artist. A video counts when YouTube Music calls it official, an artist of the song made it, its title is the song's once the artists' names and words like official, video, HD and 4K are set aside, and its length is from 5 seconds shorter to 20 seconds longer than the song's. A lyric video, a karaoke, cover, live, remix, slowed, sped-up, nightcore, 8D or loop upload, or one of hours, has other words in its title or another length, so it doesn't count, unless the song is one itself.
- **Not documented.** Both ways use YouTube Music's own app interface, which Google doesn't document. If that changes or holds nothing for a song, the song keeps its cover, with no error.
- **In time.** A video often opens with a scene the song lacks. The first time a song's picture is wanted, MixMusic finds where the song starts in the video, on your computer, by comparing stretches of both recordings' sound, as it does to [time lyrics to a music video](lyrics.md#music-videos), and keeps it. The cover stays until that is done, and for a video where the song has no clear match.
- **The cover or the picture, per song.** The video button beside the play and next buttons, "Show the cover" and "Show the video", picks one for the song that plays, and the choice stays for that song.
- **Remembered.** The videos found, and that a song has none, are kept in `song-videos.json` in the [cache folder](data-and-privacy.md#the-cache-folder): a video for 180 days, none for 7, 1000 songs at most. A lookup that fails keeps nothing, and the song isn't asked about again for 10 minutes.
- **What it costs.** Nothing is looked up, and no sound read, while the setting is off. The picture costs what any [picture](#the-picture-of-music-videos) does, and the measurement reads a few stretches of both recordings. It uses Video quality and plays the smallest picture with data saver, shows only where the other pictures do, and holds still while your system asks for less motion until you press the button on the cover.

While the picture shows, three more buttons sit beside the video button:

- **Larger view** widens the picture to the width of the page, at its own shape and no taller than the window, with the title, the controls and the lyrics under it. Press it again for the square beside them. The command "Larger view" does the same, and the choice stays for later videos. A phone's now playing sheet has no larger view.
- **Video quality** opens a menu of the heights the video comes in, from 144p up to 2160p, in a codec your system's web view plays, and **Auto**, which names the height it plays. Settings › Playback › Music videos has the same choice as **Video quality**. The menu hides for a video of one height, and with data saver, which always plays the smallest picture.
- **Lyrics on the video**, on at first, lays the line sung now over the picture's foot, lit word by word where the lyrics have the words' times, with its translation or its Latin letters under it while the lyrics show them, and, for each song's first 5 seconds, the credit of the lyrics, as the lyrics panel writes it. Songs whose lyrics aren't synced show none there. The choice stays for later videos, and applies wherever the picture shows, a phone's sheet too.

How Video quality picks:

- **Auto**, the default, picks for the frame the picture shows in: the smallest picture of at least 1.5 times the frame at your zoom, or more on a display that has more pixels, up to 1080p. The square's frame takes 360p at 100%; the larger view, as wide as your display allows, takes up to 1080p, and so does the [full-screen player](desktop.md#the-full-screen-player), which picks for the whole of your screen. Resizing the window keeps the picture that plays; changing the view or the quality fetches another, and the one before plays on until it comes.
- **A height you choose** stays for later videos. A video without it plays the nearest lower height it has. A picture that doesn't play at a height, as one the system can't decode, steps down to the next lower one once, and a toast says so; if that doesn't play either, the cover stays.

What a minute of the picture costs, about, as YouTube serves it in VP9, beside the sound. A picture of 60 frames a second, as many are at 720p and up, costs two to three times as much:

| Height | A minute |
|---|---|
| 144p | 0.5 MB |
| 240p | 1 MB |
| 360p | 2 to 3 MB |
| 480p | 3 to 5 MB |
| 720p | 5 MB |
| 1080p | 9 MB |
| 1440p | 40 MB |
| 2160p | 100 MB |

## Moving covers

A cover that's a GIF can move. Turn on "Show moving covers" in Settings › Playback › Moving covers, or use the command "Show or hide moving covers". It's off at first.

- **Which covers move:** a mix's cover you chose as a GIF, with [Change cover…](library.md#mixes), and the GIF of music on this computer: inside its file, or beside it as `cover.gif`, `folder.gif`, `front.gif` or `album.gif`, when no still of that name is there.
- **Where they move:** in the now playing page's sleeve, where the GIF pauses with the music, and in the head of the mix's page. Everywhere else, as on tiles, the first frame shows.
- **When they stay still:** while your system asks for less motion, until the GIF has been read, and for a GIF that takes more than 24 MB decoded, as one of hundreds of large frames. Nothing moves, and nothing is drawn, while the window is hidden or minimized, or the page doesn't show the cover.
- **What it costs:** a GIF is read once, and its frames are drawn as they come due, with no web view. A GIF of 60 frames of 600 pixels square, the largest a mix keeps, takes about 22 MB while its page shows, and about half a millisecond of the processor a frame. A GIF no page showed for half a minute is let go.
- **The picture of music videos** shows in place of the cover, moving or not, while it plays.

Albums' own moving covers, the short clips that loop in place of their cover, come from [plugins](plugins.md#albums-clips) alone: MixMusic ships no source of them, and with no plugin that gives them, nothing changes. When one does, they loop muted in the sleeve, or in a phone's now playing sheet, in a loop mode of the picture of music videos, and keep in **Moving covers kept**, in Settings › Playback › Offline cache. See [Albums' own clips](#albums-own-clips).

### Songs' own clips

A song can have a short clip of its own, as Spotify's Canvas, which loops muted in the sleeve in place of its cover, cut to fill the square, as albums' clips do. MixMusic finds none itself: [plugins](plugins.md#songs-clips) give them, from a service of their choice or their own folder. With such a plugin enabled and Show moving covers on, **Show songs' and albums' clips**, under it in Settings › Playback › Moving covers, lets them loop. It's on at first, and shows only while a plugin gives clips.

- **What the plugin gets:** the song that plays, its title, artists, album, length, cover and ID, as plugins see what plays. MixMusic then fetches the clip whole from the address the plugin gives, or copies it from the plugin's folder. The row names the plugins that give clips.
- **Once a song:** a clip, or a song with none, is kept, in **Moving covers kept**, and asked for again only with **Find the moving cover again** in the track's menu, or after the plugin updates. With data saver on, on a metered connection or offline, only the clips kept play.
- **Which wins:** the picture of a music video, then the song's clip, then its album's, then the cover, moving or not.
- **When it fails:** the cover stays. A plugin that fails three times in a row, as when its service changed its addresses, isn't asked again until it starts again, or MixMusic does, and the row says why. A clip that doesn't play is asked for once more, then the song keeps its cover until MixMusic starts again.

### Albums' own clips

A plugin can give an album a clip of its own, which loops muted in the sleeve in place of its cover, after the song's own clip. **Show songs' and albums' clips**, under Show moving covers in Settings › Playback › Moving covers, lets the plugins' clips loop, songs' and albums' alike: on at first, and shown only while a plugin gives clips.

- **What the plugin gets:** the title, artists, album and length of the song that plays, to look the album's clip up by, and no more. MixMusic then picks one rendition of those the plugin gives, an MP4 in H.264, or HEVC where there is no H.264, of 3 Mbps at most and as wide as the sleeve, and fetches it whole from its https address. The row names the plugins that give clips.
- **Once an album:** a clip, or an album with none, is kept as a song's is, and asked for again only with **Find the moving cover again** or after the plugin updates. A clip that can't play, is gone from its host (404 or 410) or is too large, with no other rendition to try, is kept as the album's having none, the same way; a busy or failing host (429, 5xx) is asked again. A plugin is never asked while Show moving covers is off, nor with data saver on, on a metered connection or offline: only the clips kept play.
- **Motion and battery:** while your system asks for less motion or the battery saver is on, the sleeve shows its cover and a button that plays the clip.
- **When it fails:** the cover stays, as for songs' clips.

## The output device

MixMusic plays on the system's default output device, and moves to the new one when you change it in your system's sound settings. To play music on headphones or a DAC while calls and the system's sounds stay on the speakers, choose the device MixMusic plays on: **Output device**, at the top of Settings › Playback › Sound.

- **The choices** are **System default**, which names the device it is now, and each output device of your computer by the name your system gives it. Two of one name, as two monitors of one model, are told apart by a number. The refresh button beside it looks for devices again.
- **The speaker button** beside the volume chooses too, where the window is wide enough for it beside the player bar's other buttons, and while there's a choice to make: more than one device, or one chosen. It turns to the accent while a device is chosen, and its tip names it.
- **When the device goes away,** as headphones you unplug, MixMusic plays on the system's default device and says so, and goes back to the device a second after it's back, saying so too. A device that's there but can't play, as one another app holds, gives way to the default for 10 seconds before MixMusic tries it again. Settings and the menu still show the device chosen, as not connected.
- **To itself:** on Windows, macOS and Linux, [Exclusive mode](#exclusive-mode), under it, has MixMusic take the device chosen to itself, with nothing mixed in and nothing converted.
- **On an Android phone:** Android routes the music to the speaker, headphones or Bluetooth itself, so the row shows only while a USB DAC is plugged in, on Android 14 and later: it lists **System default** (the phone) and the DAC, for [Exclusive mode](#exclusive-mode) to play to it bit-perfect. The list follows as you plug the DAC in or out. An iPhone or iPad routes its audio itself, and has no row.
- **Where it doesn't apply:** a [cast device](casting.md) plays what you cast on itself, and Spotify tracks that Spotify plays, in MixMusic itself or on Spotify Connect, play where Spotify plays them: in MixMusic, on the system's default device. The menu says so while one plays.
- **What each system lists:** on Windows, its playback devices that are enabled; on macOS, its devices with outputs, as Sound settings shows them; on Linux, PulseAudio's or PipeWire's sinks, or, without either, ALSA's devices, and, while [Exclusive mode](#exclusive-mode) is on, each sound card's raw devices too. [The audio engine](audio-engine.md#the-output-on-each-system) tells more.

5.1 surround, the visualizer and Even loudness work on any device.

### Drivers of audio interfaces

<img src="trademarks/ASIO-compatible-logo-Steinberg-TM-BW.svg" width="150" class="trademark" alt="The ASIO Compatible logo. ASIO is a registered trademark of Steinberg Media Technologies GmbH.">

On Windows, MixMusic also plays through ASIO® drivers, which many audio interfaces and DACs come with and which hand the samples to the device as they are. **Output device** lists those installed after the system's devices, as "ASIO4ALL v2 · ASIO® driver", beside Steinberg's ASIO Compatible logo.

- **Alone, bit-perfect:** a driver chosen plays to its device alone, as [Exclusive mode](#exclusive-mode) does, whose switch steps aside while it's chosen: the track's own rate where the driver takes it, else a higher one of its family, or the driver's own, in the format the driver asks for, 16, 24 or 32-bit integers or floats, with the effects set aside and shown faded. Track info's **Output device** row names the driver, through ASIO, the rate and the bit depth, and says "bit-perfect" while nothing changes the samples, beside the logo.
- **The volume:** a driver has no volume MixMusic can move, so MixMusic's own volume below 100% changes the samples, and Track info says so. For bit-perfect sound, leave it at 100% and turn the device's own knob.
- **Outputs:** a driver of four outputs or more gets an **Outputs** row under **Output device**, once MixMusic has played through it, to pick the pair that plays, left and right: 1 and 2, 3 and 4, and so on, as an interface may have its headphones on 3 and 4. The pair stays with the driver chosen: another device chosen, then the driver again, plays its first two.
- **The driver's own settings:** while a driver is chosen, **Driver settings** under **Output device**, and the speaker button's menu after the driver's name, open the settings its maker made, as its buffer size, in a window of the driver's. With nothing playing, MixMusic loads the driver for them, and a track you play meanwhile plays through that same driver, as most drivers load once in an app; it lets the driver go once their window closes and nothing plays. A buffer size chosen there takes effect as the driver asks to start again, which MixMusic does at once; a rate chosen there gives way to the track's own again, as MixMusic picks each track's rate. Settings that hold the driver until you close them, as a dialog does, let it play on as it was, and MixMusic does what the driver asked for once they close. A track that has to open the driver anew meanwhile plays on the system's default device, saying why, and goes back to the driver once they close. A driver with no settings of its own says so.
- **Drivers that can't play** show greyed under the list, with why: one installed for 32-bit apps only, as some older interfaces' are, which MixMusic, a 64-bit app, can't load, and one whose file is gone.
- **On Arm:** MixMusic for Arm plays through drivers built for Arm, as many interfaces' makers and ASIO4ALL 2.22 ship. One built for x64 apps only shows greyed with why; its maker may have one for Arm, and MixMusic for x64, which Windows on Arm runs too, plays through it. Where a maker installs both under one name, the list shows the one for Arm alone.
- **When it can't play:** a driver that fails, takes no format MixMusic plays, hasn't the outputs chosen, stops playing or stops answering gives way to the system's default device, and the row under **Output device**, the speaker button's menu and Track info say why. MixMusic tries the driver again as it opens the device next, as after a pause.
- **One app at a time:** a driver plays for one app at a time, and some, as ASIO4ALL, take the device from every other app while MixMusic plays.
- **Chosen in Settings:** the speaker button's menu and the mini player's panel name the driver chosen, and go back to a device, but offer no other driver: Settings, beside the logo, is where one is chosen. The menu opens the driver's own settings too, by its name.
- **Where there are none:** a build made with the `noasio` tag and the other systems list no drivers and show none of this. A backup restored on another computer keeps that computer's device and outputs.

ASIO is a registered trademark of Steinberg Media Technologies GmbH.

## Exclusive mode

On Windows, macOS and Linux, and on Android 14 and later with a USB DAC, MixMusic can take the output device chosen to itself, so that the system neither mixes it with other apps nor converts it to the device's format, rate and volume: the music reaches a DAC as MixMusic plays it. Turn on **Exclusive mode**, under **Output device** in Settings › Playback › Sound. It's off by default.

- **A device chosen:** it takes the device chosen in **Output device**. With **System default**, the switch is greyed out and says why.
- **It asks first,** and says what changes: while MixMusic plays, other apps and the system's sounds go silent on that device, and so does Spotify played in MixMusic when the device is also the system's default. On Linux, a card's raw device is the one had alone, other apps can't play on it, and a device of PipeWire or PulseAudio stays shared, as the row then says. Apps that record what the computer plays don't hear MixMusic.
- **The effects are set aside:** the equalizer and the stages after it, the correction of your headphones, the reverb and the echo, **Volume levelling**, **Even loudness**, the speed, the [pitch](#pitch) of songs with **Keep the pitch**, **Skip silence**, the sound mood and **Crossfade**, which show faded in the settings, with why. Tracks follow each other as with Crossfade off. Turn exclusive mode off and they're back as you left them.
- **The format:** MixMusic plays each track at its own sample rate wherever the device takes it, any of 44.1, 48, 88.2, 96, 176.4, 192, 352.8, 384, 705.6 and 768 kHz, so a CD rip reaches the device at 44.1 kHz and a 96 kHz file at 96 kHz, unconverted, and an HE-AAC file at the rate its SBR doubles its core's to. YouTube's Opus plays at 48 kHz and its AAC at 44.1 kHz. A device that doesn't take a track's rate gets a higher one of the same family, 88.2 or 176.4 kHz for 44.1, 96 or 192 kHz for 48, else the nearest it takes, and MixMusic converts the track to it as cleanly as it converts 44.1 to 48 kHz. It plays in stereo, or in 5.1 where 5.1 plays today, in the narrowest bit depth the device takes that holds the track: 16 bits for a CD's, 24 for a 24-bit file, and 32-bit floats, or else the device's widest, for a stream. Integers come first, then floats, on Windows, macOS and Linux alike: a device that takes none of those integers plays the track in 32-bit floats. Only samples cut to 16 bits are dithered.
- **From one track to the next:** the next track at the same rate and bit depth follows on its very next sample, as with Crossfade off. One at another rate or bit depth has the device open again for it, after what played before has played out: a short gap. Without exclusive mode, everything plays at 48 kHz, as before.
- **The volume:** the system's own volume doesn't reach a device MixMusic has to itself. Where the device has a volume of its own (in its hardware on Windows, Core Audio's on macOS, the card's mixer on Linux), MixMusic's volume bar and keys move it, never louder than it was as MixMusic opens it, and MixMusic gives it back as it was once it lets the device go, as you quit, and, after a crash, as MixMusic starts next. A device without one plays MixMusic's own volume, as before.
- **When MixMusic can't have it:** a device that doesn't take the format, one whose **Allow applications to take exclusive control of this device** box is cleared in its properties in Windows' Sound settings, and one another app has to itself: MixMusic plays through the system's mixer instead, on the same device where it can, with no error. The reason shows under the switch and in the speaker button's menu, until the device or the format changes.
- **Letting go:** as always, MixMusic lets the device go after a second of silence, as when you pause, and before Spotify plays in MixMusic.
- **On macOS:** MixMusic takes the device in hog mode, and sets its sample rate and format, as Audio MIDI Setup shows them, to the track's, among those the device lists. It gives the device back its rate, its format and its volume as it lets it go, as you quit, and, after a crash, as MixMusic starts next. A device another app has in hog mode plays through Core Audio's mixer. A device that takes only floats, as a Mac's built-in speakers may, MixMusic has alone in floats.
- **On Linux:** choose one of the sound card's raw devices, which **Output device** lists while Exclusive mode is on, named after the card and "Direct hardware device without any conversions". MixMusic opens it with no conversion by ALSA, at the track's rate, in the narrowest integers the card takes that hold the track, and the card's mixer plays the volume. While PipeWire or PulseAudio holds the card, as while another app plays on it, MixMusic plays through the sound server on the same card instead, and says so: the server lets the card go a few seconds after nothing plays on it, or for good once the card's profile is Off, as in pavucontrol's Configuration tab. One of the sound server's own devices can't be had alone: MixMusic plays to it at the track's rate, and says the rate the card plays at. PipeWire switches the card to a track's rate where its `default.clock.allowed-rates` setting lists it, and PulseAudio where `avoid-resampling` is on.
- **On Android:** from Android 14, with a USB DAC plugged in and chosen in **Output device**, MixMusic asks Android to play to the DAC bit-perfect, in the format the DAC lists that holds the track best, at the track's own rate where the DAC takes it, as on computers. Android then sends the samples to the DAC as they are: no mixing, no conversion, and none of the phone's own effects or sound enhancements. MixMusic's volume stays at full, and the phone's volume buttons set the DAC's own volume; a DAC without a volume of its own plays at full volume, which the switch's description and its question say before it turns on, so turn it down on the DAC first. Bit-perfect is optional for phone makers: a phone or a DAC with no bit-perfect format gets the track's rate, or the nearest one it lists, through Android's mixer, which at least avoids converting it, and Track info says why it isn't bit-perfect. During a call, an alarm or a ringtone, Android may decline bit-perfect, or mute the music while they sound: MixMusic plays on through Android's mixer, and asks for the DAC again a little later. Unplug the DAC and MixMusic plays on the phone, at once; plug it in again and MixMusic goes back to it. MixMusic gives the DAC's format back to Android as Exclusive mode turns off, and as it quits. Before Android 14, and on iPhones and iPads, MixMusic plays as it always has.
- **Bit-perfect:** Track info's **Output device** row names the device and the rate and bit depth that really play, and says "bit-perfect" while nothing changes the samples: the effects set aside, the volume on the device or at 100%, no mix down from 5.1, a bit depth that holds the track's, and the track at its own rate. Otherwise it names what does, such as "converted to 88.2 kHz" for a 44.1 kHz track on a device without 44.1 kHz, or "volume at 80%".

## When another app plays sound

On Windows, macOS and Linux, MixMusic can pause the music, or lower it, while another app plays sound, as a video, a game or a call does, and play it again once that app goes quiet. Turn on **Pause when another app plays sound**, in Settings › Playback › Sound. It's off by default, and the rows don't show where MixMusic can't tell: on macOS before 14.2, and on Linux with ALSA alone, without PulseAudio or PipeWire.

- **What it watches:** on Windows, the apps that play on the device MixMusic plays on and on the system's default communications device, so a call on a headset counts while the music plays on speakers. On macOS, the apps that play on any device. On Linux, the apps that play on the sound server's device MixMusic plays on, and a stream that says it's a call's on any device. It looks at least once a second, and again as either device changes, and on Linux it hears a stream start or stop at once. It watches only while the switch is on and the music plays on this computer.
- **Sound, not open streams, on Windows:** an app counts while its stream runs, it isn't muted, and its sound, at the app's own volume, rises above about -36.5 dBFS. A video that is paused, or a tab that plays nothing, doesn't count.
- **Open streams, not sound, on macOS and Linux:** an app counts while it holds a sound stream open, however loud or quiet it plays, so an app that keeps a silent or muted stream open pauses the music too. Telling how loud another app plays would mean recording it: MixMusic records nothing for this, and macOS asks for no permission. On Linux, a stream the app has paused, or corked, doesn't count.
- **Not MixMusic's own sound:** the system's sounds, and everything MixMusic runs, its web view and the process that plays its sound among them, never count. While Spotify Connect plays on the Spotify app of this computer, that app counts as MixMusic's too. On macOS, its own services, such as Siri, the alert sounds and Background Sounds, never count, but a FaceTime call, or a call taken from an iPhone, does. On Linux, neither do event sounds, such as a notification's, nor what the sound server's own modules play, and MixMusic knows its own streams by their name.
- **Timing:** the music gives way after about a second of other sound, so a notification's ding doesn't stop it. The other app counts as quiet after 3 seconds without sound, and not while a call holds a communications stream open.
- **What it does:** under the switch, **While another app plays sound** chooses **Pause**, the default, or **Lower to 20%**. A pause comes with a toast that says why. A track that loads stays paused once loaded. Lowering fades the music to a fifth of its volume's level over half a second, and back up over half a second once the other app is quiet; the volume you set doesn't move, and a volume you set while it's lowered is the level it comes back to. Spotify tracks are lowered through Spotify's volume, and paused where Spotify refuses.
- **Play again when it goes quiet** turns on only while the first switch is. It plays again only what MixMusic paused, and lowered music always comes back up.
- **Your say wins:** a Pause, a seek or a skip of yours, or playing it yourself, cancels the wait to play again. Music you start, or that plays when the other app already does, plays on until that sound has stopped for 3 seconds, and starts anew.
- **Where it doesn't apply:** music that plays elsewhere, on a [cast device](casting.md) or a Spotify Connect device that isn't this computer's, plays on. So does a [room](listen-with-friends.md)'s music, while you follow a host or guests listen to yours, as a pause would stop it for all of them.
- **Exclusive mode:** with [Exclusive mode](#exclusive-mode) on, no other app can play on the device chosen, so only the communications device is read there on Windows, and the sound server's default device on Linux; lowering moves the volume as the volume bar does, on the device where it has a volume of its own.

## 5.1 surround

Some YouTube Music tracks have a 5.1 surround mix beside their stereo one. While one plays, a 5.1 button shows by the player: pressing it plays the surround mix from where the stereo one was, and pressing it again goes back to stereo. The choice stays for later tracks, as "Play 5.1 surround when a track has it" in Settings › Playback › Sound, which the button turns on and off. It's off by default.

- A track doesn't wait to learn whether it has a 5.1 mix: it starts at once, and the 5.1 button may show a moment later, once YouTube has said so. With 5.1 on, the track then plays its surround mix from where it is.
- Nor does it wait for its surround mix: with 5.1 on, or as you press 5.1, it plays in stereo while the mix is found and YouTube starts serving it, a few seconds the first time, and goes on in 5.1 from where it is then. A mix found before, or in the offline cache, plays at once. A mix that can't be had leaves the track in stereo, and MixMusic says why. Before 0.5.11, the track was silent meanwhile.
- On a 5.1 output device, the six channels play as they are. On headphones or two speakers, they're mixed down to stereo, as the track's own downmix levels say.
- While it's on, stereo tracks play on the front left and right speakers of a 5.1 system.
- The surround mix [needs yt-dlp and a JavaScript runtime](streams.md#surround-mixes-and-what-they-need), which find it in a few seconds the first time the track plays.
- The surround mix goes to the offline cache beside the stereo audio. Downloads keep the stereo audio, which plays while you're offline, and a surround mix that can't play gives way to the stereo one.

## Audio tracks and dubs

Some videos, podcasts and long ones more often than songs, carry several audio tracks: the original, dubs, some made by YouTube itself, and audio descriptions. **Audio language,** in Settings › Playback › Sound, chooses the one each video plays in: **Original,** the default, plays its original audio, as MixMusic always did, and a language, picked by name, plays a video's track in it, whatever its region, as English plays en-US or en-GB. A video without one plays its original, and an audio description never counts as a language's track.

- While a video with more than one track plays, an **Audio track** button shows by the player, and the menu of the track that plays has an Audio track submenu. They list every track by its language, marked Original, Dubbed, Auto-dubbed or Audio description, the one that plays checked. A track chosen plays from where the video is, playing or paused as it was, as the 5.1 button switches. The choice holds for that video while it plays; the next one follows Audio language. Changing Audio language switches the video that plays too, unless you chose its track.
- Tracks show once YouTube told them, as the video's stream was found. A video that plays from the offline cache or a download shows them only if MixMusic found its stream since it started.
- Each track is a stream of its own: [Data saver](#data-saver) takes the smallest of the track chosen, best its best, and each dub has its own loudness, which [Even loudness](#even-loudness-volume-levelling-and-the-volume) reads. A video's 5.1 mix plays only of the track it is of, so a dub without one plays in stereo.
- The offline cache keeps each track apart, and plays one it holds without the network. With a language set, a video the cache holds only in its original asks YouTube which tracks it has, for up to 3 seconds, while the network answers, and plays what is held if the answer is slower; offline, it plays what is held.
- Downloads take the Audio language set as each was added, as they take [Download quality](streams.md#downloads-and-the-cache).
- [Track info](#track-info) names the track that plays.
- Through yt-dlp, which finds the stream when YouTube's player API doesn't, a dub YouTube made itself is marked Auto-dubbed only after yt-dlp's full run; its quick run marks it Dubbed.

## How Spotify tracks play

"How Spotify tracks play", in Settings › Playback › Spotify tracks, has three choices. Signing in to Spotify comes first: see [Spotify](spotify.md). [How Spotify tracks play](spotify-playback.md), under How it works, tells what each way does inside.

- **In MixMusic, from Spotify,** the default on Windows and macOS. MixMusic plays the track itself, at Spotify's own quality, with no Spotify app open, and shows among your Spotify devices while it plays. It needs Spotify Premium, and Windows or macOS, whose web views can play Spotify's protected audio; on Linux the choice is greyed out and says why. A sign-in made before MixMusic played Spotify itself doesn't allow it: Settings › Playback then asks you to sign in again, and until you do, Spotify tracks play from YouTube Music.
- **On Spotify Connect,** the default on Linux. A Spotify device plays the track: your Spotify app on this computer, your phone or a speaker. It needs Spotify Premium and a device with Spotify open. The Device row under the choice, or the devices button by the player, picks the device; by default, the active one. The player bar says "on Spotify".
- **In MixMusic, from YouTube Music.** MixMusic plays the track's recording on YouTube Music, with the equalizer, crossfade and the visualizer. It works without Premium. The player bar says "via YouTube Music", and Find another YouTube Music match in the track's menu looks again when the recording is wrong. In `settings.json`, this is `"spotifyPlayback": "match"`.

When Spotify can't play a track the way you chose, MixMusic plays it from YouTube Music instead, and says why once. Spotify's [podcast episodes](podcasts.md) play only from Spotify, in the first two ways.

While Spotify plays a track, in MixMusic or on Spotify Connect, its sound is Spotify's: the equalizer, Even loudness, the speed and crossfade leave it as it is.

## Data saver

Quality, in Settings › Playback › Sound, chooses between best and data saver.

- **Data saver** plays the smallest audio YouTube offers for each track, and a live stream's 22 kHz stream. For the few videos that also come in YouTube's stable-volume version, which is no smaller and squeezes the sound, it plays the original.
- The picture of music videos takes its lowest quality, whatever Video quality says.
- [Downloads](library.md#how-they-download) take the quality chosen here.
- **Data saver on mobile data**, on a phone or a tablet, plays at data saver's quality over mobile data, or a metered Wi-Fi, whatever Quality says, and at Quality's again on Wi-Fi. It is off at first.

## Play audio as your account

YouTube serves YouTube Music Premium's audio of a higher bitrate, near 256 kbit/s rather than near 130, only to a request made as a Premium account, and plays some tracks only to signed-in viewers. MixMusic asks for each track's audio signed out, so a Premium member hears what everyone hears, unless they choose otherwise in **Play audio as your account**, in Settings › Playback › Sound, beside Quality:

- **Off**, as at first. Every track is asked for signed out. A track YouTube asks to sign in to play doesn't play, and its toast offers **play as your account**, which plays that track as your account, once.
- **Only when YouTube asks to sign in.** Every track is asked for signed out, and starts as fast as with Off. Only a track that won't play signed out, as YouTube asks to sign in to play it, is asked for as your account, once, after that: a track YouTube plays only to signed-in viewers, signed-in adults, a channel's members or YouTube Music Premium's members, or one YouTube's check of bots stops. It plays when your account can play it, such as a members-only track of a channel you're a member of.
- **Every track.** Every track is asked for as your account first, for Premium's higher bitrate. Settings from before 0.5.14 whose switch was on choose it.

- **What it risks.** YouTube may flag an account used this way, as it's asked through [yt-dlp](streams.md#as-your-account), which takes a few seconds where YouTube's player API takes a moment. Only when YouTube asks to sign in asks as your account for those few tracks alone.
- **A track you play starts at once.** With Every track, while yt-dlp asks as your account, the track starts with the audio found signed out, if that comes first, and plays it to its end. Its next play is as your account, and so are the tracks after it in the queue, which MixMusic finds while the one before plays. Track info says which audio plays.
- **When it asks as your account.** While you're [signed in to YouTube Music](accounts.md#youtube-music), with the best quality: data saver never asks as your account. yt-dlp needs a JavaScript runtime for it, which Settings › Playback › Tools shows. It asks as the Google account of your session that MixMusic uses, and as the brand channel you chose under Settings › Accounts › Account and channel, when that account is the session's first. yt-dlp can't be told which Google account to ask as, only its channel, so while MixMusic uses [another Google account](accounts.md#several-google-accounts-and-brand-channels) of the session, tracks are asked for signed out, and the switch's row in Settings says so. The toast offers play as your account only when all of that is so.
- **With Every track, a track never fails for it.** When YouTube gives nothing that plays as your account, or turns the request down, or refuses the audio it gave, the track is found signed out, as with Off. After YouTube refused the audio found as your account, that track is found signed out for 10 minutes at most, or until you change the choice, sign in or out, or use another Google account or channel. A track YouTube plays only to signed-in viewers, or only to YouTube Music Premium members, is asked for as your account once more meanwhile, so it plays without a restart when your account can play it.
- **When YouTube refuses your account too.** With Only when YouTube asks to sign in, or after play as your account, a track YouTube doesn't give your account either says so, and isn't asked for as your account again for 10 minutes, or until you change the choice, sign in or out, or use another Google account or channel: it fails at once meanwhile. Audio that YouTube gave your account and refused later, as after a move to another network, is asked for again at its next play.
- **Tracks only signed-in viewers can play.** When one doesn't play, it says whether your account was asked, and when it wasn't, what to change, such as Quality or a JavaScript runtime, with **settings** in its toast, or **play as your account** while the choice is Off: see [When a track needs an account](streams.md#when-a-track-needs-an-account).
- **The offer.** When MixMusic sees that your YouTube Music account has Premium, it offers once to choose Every track, saying what it risks. It never chooses it by itself, and doesn't offer it while you chose Only when YouTube asks to sign in.
- Tracks played before, and kept in the [offline cache](library.md#the-offline-cache), play as they were kept. [Downloads](library.md#how-they-download) are asked for as your account as tracks are.

## Without the network

- **The [offline cache](library.md#the-offline-cache)** keeps the tracks you played, as much as Settings › Playback › Offline cache allows, and they play again without the network, and with Fetch ahead, up to 10 tracks coming up. Downloads play without it too: see [Your library](library.md#downloads).
- **While you're offline,** the queue skips the tracks that aren't downloaded or cached, without an error for each, and waits for the network only once none is left. A toast says that your downloads still play, and Home offers to open them.
- **When the network drops** partway through a song, the song waits for it, and plays on from where it stopped once it's back. The player bar says that it waits for the network, and the play button chooses whether the song plays then. Songs whose audio MixMusic holds still play meanwhile.
- **A downloaded song, or one on this computer, that can't be read,** as a damaged file or one on a drive unplugged, doesn't wait for the network, which wouldn't help: MixMusic tries it again at once, and then moves on, saying why, as File not found or Can't read the file.
- **A song whose audio stops arriving,** as on a slow connection, loads again where it was, up to three times. When three songs in a row can't play, MixMusic stops, rather than step through the rest of the queue.
- **When the computer goes to sleep,** MixMusic pauses, and stays paused when it wakes, ready where it was. A Spotify Connect device elsewhere plays on.

## A sleep timer

The moon button by the player, beside the speed button, pauses the music for you later, fading it out first. In a narrow window it gives its room to the output device button while no timer runs; the timer is then in the command palette, the mini player's menu and the tray, and the moon shows again with the time left once one runs.

- **After a time:** 5, 10, 15, 30, 45, 60 or 90 minutes, or any whole number of minutes from 1 to 9999, typed in its menu's field. Its last length stays from one start of MixMusic to the next.
- **At an end:** **End of this track**, **End of the queue**, or **After 2 tracks** up to 20, with the buttons beside it. A track that ends counts, a song on Repeat: one or queued twice once each time, and the last plays to its real end, with no crossfade. At the end of the queue, Repeat: all doesn't go round, and the songs Autoplay adds don't start. A live stream, which never ends, offers minutes only.
- **Let the track finish,** a switch of the same menu, remembered: when the time runs out, the music stops at the end of the track that plays.
- **While it runs,** the button shows the time it has left, to the second, and its menu says what it does, with **+5 min**, **+15 min** and **Cancel**. A toast says when it starts and when it stops. After a time, the track pauses where it is; at the end of a track, the next one waits at its start, and at the end of the queue, the queue stops as it does there. The next play is at your volume.
- **The fade,** in **Sleep timer** in Settings › Playback: off, 10, 30, 60 or 120 seconds, 30 at first. The music fades out on a curve that sounds even, with half a second of silence before the pause; your volume slider and `settings.json` never move. When the timer ends with a track, the fade falls inside that track's last seconds. On a Spotify Connect device, MixMusic's own Spotify player and a cast speaker, the device's own volume steps down once a second instead, and goes back once the music paused.
- **Elsewhere:** the same lengths, ends, +5 min, +15 min and Cancel are a submenu of the mini player's right-click menu and of the tray icon's menu. The command palette has "Sleep timer: 30 minutes" and the other lengths, "Sleep timer: end of this track", "Sleep timer: end of the queue", "Sleep timer: last length" and "Sleep timer: cancel", which [Settings › Shortcuts](settings.md#change-a-shortcut) can give keys; the last two can be [global shortcuts](desktop.md#global-shortcuts) too. [AI assistants](ai-assistants.md) have a `sleep_timer` tool.
- **Pausing** pauses a track that still loads too, as the computer's sleep does, and a Spotify Connect device elsewhere, which the computer's sleep leaves playing. While the timer ends with a track, Spotify isn't handed the tracks after it ahead of time, so it can't go on by itself. The computer going to sleep ends the timer.
- **At bedtime:** **Start the sleep timer by itself**, in the same group, off at first, starts the timer at its last length, with the fade and Let the track finish as they're set, when music starts playing inside a window of the night: 22:00 to 06:00 at first, the same every day, or one for each day of the week, each with its own switch. A window that ends before it starts ends the next morning, and a window counts from anywhere, MixMusic closed to the tray too. Music that plays on into the window doesn't start it. Cancel the timer inside a window, and it stays off until the window ends.

The community's Sleep Timer plugin, in the [marketplace](marketplace.md#install-and-enable-a-plugin), stays as it was, beside it.
