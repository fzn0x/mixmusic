# Lyrics
<!-- docs: group=using order=30 -->

MixMusic shows synced and word-by-word lyrics for Spotify and YouTube Music tracks, and can translate them or show them in Latin letters.

Lyrics come from Better Lyrics, Unison, lrc.red, Spotify, LRCLIB, QQ Music, YouTube Music, the video's captions on YouTube, and YouTube video descriptions and comments, for the track that plays, whichever service it's from, and from [the file of a song on this computer](#songs-on-this-computer) or a .lrc file beside it. A [plugin](plugins.md#lyrics-sources) can add sources of its own, and [a translator](#translate) you can choose in Unison's place. Nothing needs setting up (Spotify's own lyrics ask only when you're signed in with a Spotify web session), and Settings › Playback › Lyrics chooses and orders the sources. The lyrics themselves go to Unison, for their translation or for the romanization of Arabic, only while you turn those on.

## Where lyrics show

The line sung now can show in the [system's media controls](desktop.md#lyrics-in-the-media-controls) too, with **Show lyrics in media controls** in Settings › Desktop, but not lyrics whose source asks for a linked credit. A phone's [music notification and lock screen](desktop.md#on-phones-and-tablets) show it at first, from another source where the credit needs a link.

- **The lyrics panel** opens at the right of the window, beside the page you're on, from the Lyrics button by the player (beside Queue), or with Ctrl+Shift+L (⇧⌘L on macOS). The same keys or button close it.
- **The now playing page** shows them larger, under the player: open it from the cover in the player bar, the card at the foot of the sidebar, or Alt+4 (⌥4).
- **The [full-screen lyrics](#full-screen-lyrics)** cover the window with the lyrics over the cover of the track, blurred, in a style you choose: from the full-screen button of the lyrics panel, or of the now playing page.
- **The [full-screen player](desktop.md#the-full-screen-player)** fills the screen with the song, its cover and its controls, and its lyrics in a column at their own size: Ctrl+Shift+F (⇧⌘F on macOS).
- **The [notch player](desktop.md#the-player-around-the-notch),** on a MacBook with a notch, shows the line sung now, with the line before and the line after, in Latin letters when you show the lyrics so.
- **The [mini player's](desktop.md#its-panel) Lyrics panel** shows the line sung now, lighting up word by word, and the line after it, under the mini player or above it.
- **Under the cover of the now playing sheet**, on a phone or a tablet, the line sung now lights up word by word over the line after it, and the credit of the lyrics shows for the song's first 5 seconds. A tap on them opens the sheet's lyrics.
- **Over the [picture of a music video](playing-music.md#the-picture-of-music-videos)**, with **Lyrics on the video** on, the line sung now lights up word by word at the picture's foot, with its translation or its Latin letters under it, and the credit of the lyrics for the song's first 5 seconds.
- **The [floating lyrics](desktop.md#floating-lyrics)** show the line sung now, lighting up word by word, and the next line at half its size, in a see-through strip above your other windows, over a game, a video or your work. Turn them on in Settings › Desktop.

![The lyrics panel at the right of the window, beside Library › Liked: its Synced and Plain text choice, the Translate and Romaji switches, and the lyrics of アイドル by YOASOBI, the line sung now lighting up in the accent colour](shots/lyrics.webp)

The panel and the page show the same lyrics, with the same switches above them, and each keeps where it was scrolled. Synced lyrics follow the song; scroll them to read back or ahead, and they stay where you put them for a few seconds, ten on a phone or a tablet, before they follow again. On a phone or a tablet, the line sung is a little larger than the others, the lines still to come are fainter, and each line grows as the song reaches it. Click a line of synced lyrics to play the song from there, once it plays: a song you paused stays paused. To find a line by its words, use [Find in the lyrics](#find-in-the-lyrics).

The panel says what it found:

- "Looking for the lyrics…" while it looks;
- "No lyrics found for this track." when none of the sources has any, with try again when some of them couldn't be reached, and the [source](#pick-another-source) to pick another;
- "Lyrics can't be loaded right now. Check your connection, or try again in a moment.", with try again, when no source could be reached;
- "This track is instrumental." for a track whose lyrics source says so.

Refresh this page (F5, or ⇧⌘R on macOS) asks again. For a podcast episode, the panel says Details, and shows the episode's description and chapters in place of lyrics: see [Podcasts](podcasts.md#episode-details-and-chapters).

## Where they come from

MixMusic asks the sources one at a time, in this order unless you [change it](#choose-and-order-the-sources), and stops at the first that has synced lyrics (or word-by-word lyrics while **Prefer word-by-word lyrics** is on):

1. **[Better Lyrics](https://betterlyrics.org),** whose service keeps lyrics timed word by word, by the track's title, artists, album and length: only for lyrics timed word by word, and only for tracks that have an album and a length, which it needs to find a song. It keeps the songs people have played with Better Lyrics, so it has some that Unison doesn't. When it has none, is busy or can't be reached, MixMusic goes on after a wait of 3 seconds at most.
2. **[Unison](https://unison.betterlyrics.org),** an open, crowdsourced database of lyrics, by the track's video ID, or by its title, artists, album and length. Unison has many lyrics timed word by word. While it's out of reach, MixMusic goes on after a wait of 3 seconds at most.
3. **[lrc.red](https://lrc.red),** serving word- and line-synced TTML lyrics by the track's ISRC when known, or by its title and first artist. When it has none, is busy or can't be reached, MixMusic goes on after a wait of 3 seconds at most.
4. **Spotify,** Spotify's own synced and plain lyrics by the track's Spotify ID, only while you're signed in with a [Spotify web session (`sp_dc`)](accounts.md#spotify). While it's out of reach, MixMusic goes on after a wait of 3 seconds at most.
5. **[LRCLIB](https://lrclib.net),** the open database of synced lyrics, by the track's title, artists, album and length; for a music video, by its song's, [timed to the video](#music-videos). Where LRCLIB has the words of a song timed, they light one by one, as Unison's do.
6. **QQ Music,** synced lyrics and embedded translations by the track's title and first artist. While it's out of reach, MixMusic goes on after a wait of 3 seconds at most.
7. **YouTube Music:** its own lyrics, as plain text.
8. **YouTube captions:** the timed captions of the video that plays, for live versions and uploads no lyrics service has. Captions YouTube makes from speech are left out. A Spotify track takes those of its recording on YouTube Music only when the two are as long, give or take 3 seconds, and a file on your computer never asks. MixMusic waits 3 seconds at most for them.
9. **YouTube video & comments:** plain lyrics extracted from the description or top comments of the track's video on YouTube, signed out, waiting 5 seconds at most. Search by title and artist also searches YouTube for up to 3 matching uploads and reads their descriptions and top comments.

**Versions of a song.** A title that names a version, as *(Acoustic Version)* or *- Live*, is asked for with those words, and synced lyrics are kept synced only when the recording they're timed for is as long as the track, give or take 3 seconds (LRCLIB, QQ Music and lrc.red tell its length; for the others, when no line starts after the track ends). Synced lyrics of another version show without their times, with a note, and a later source's synced lyrics take their place.

**Sources plugins add** come after these, named "name (plugin name)", until you move them: a [plugin](plugins.md#lyrics-sources) you trust adds one for a catalogue MixMusic doesn't ask itself. MixMusic asks it as it asks its own and waits 3 seconds at most for it: one that takes longer, or fails, counts as out of reach. Its lyrics are held to the same checks: lyrics of one timed line count as plain here too. It learns every track it's asked about, as plugins see it. Its lyrics end with the credit the plugin gives them, as the catalogue's terms ask.

Synced lyrics beat plain ones, whichever source has them. Of two sources with plain lyrics, the longer lyrics win, and the source higher in the list wins otherwise. Lyrics of one timed line count as plain.

A Spotify track is looked up by the video ID of its [recording on YouTube Music](playing-music.md#how-spotify-tracks-play) once MixMusic has matched one, and by its title, artists, album and length before. The line at the end of the lyrics names where they came from: "lyrics from Better Lyrics", "lyrics from Unison", "lyrics from YouTube captions" and so on, and "lyrics from Unison · submitted by <name>" for Unison's lyrics that name who submitted them. No address is printed: where the source has a page, its name is the link, Better Lyrics to its site and lrc.red and Unison to the song's page there, and the submitter's name to theirs. Spotify, LRCLIB, QQ Music, YouTube Music, YouTube captions and a file's lyrics have no link.

**A source that answers "Too Many Requests"** (HTTP 429), LRCLIB, Better Lyrics, Unison, lrc.red, Spotify or QQ Music, is left alone: MixMusic doesn't ask it again until the wait it names has passed, an hour at most, with up to 30% more at random, or for a minute when it names none. Meanwhile that source counts as out of reach, for a refresh or try again too, and the others answer as usual. A restart of MixMusic ends the wait. LRCLIB's cached lookup, which asks only its own database, is tried when its usual lookup fails in any other way, as with the 503 it answers when busy, never after a 429.

### Songs on this computer

A song of [the music on this computer](local-music.md) shows the lyrics its file holds at once, offline too, and when its file names no artist. MixMusic looks, in this order:

1. **A .lrc file beside it,** of its name, as `Quiet Field.lrc` beside `Quiet Field.flac`, in any case: LRC, with its offset and lines of several times, or plain text, in UTF-8, UTF-16 or ISO-8859-1, up to 1 MB. Where enhanced LRC times the words of a line, as `<00:12.50>`, they light one by one.
2. **The synced lyrics of its tags:** an MP3's or WAV's SYLT frame, its syllables joined into lines and lit one by one, or a SYNCEDLYRICS or SYNCLYRICS tag. A file with several SYLT frames shows the one of lyrics, else of a transcription, else of other text; frames of chords, events or links are never lyrics.
3. **The plain lyrics of its tags:** an MP3's or WAV's USLT frame or LYRICS tag, the LYRICS, UNSYNCEDLYRICS or UNSYNCED LYRICS comment of a FLAC, Ogg or Opus file, or an M4A's lyrics. A file with several keeps to the format's own place first (USLT, the LYRICS comment, the M4A's lyrics item), then the tags in the order named here, not the order in the file. Timed LRC or TTML written there counts as synced.

The first synced lyrics found show, else the first plain ones. Of a song with [copies](local-music.md#copies-of-one-song), the copy that plays comes first, then the others.

- **Synced lyrics of the file** are final: no source is asked.
- **Plain lyrics of the file** give way only to synced lyrics from the sources, which are asked as for any track. They stay when the sources have none, or only plain ones, or can't be reached.
- **The line at the end** names the file: "lyrics from Quiet Field.lrc".
- **A .lrc added, or tags changed,** show the next time the lyrics are looked up, as when you refresh the page (F5, or ⇧⌘R on macOS).
- **Lyrics from a file go nowhere,** but to Unison while you turn on Translate, or Romanize for Arabic, as any lyrics do.

### Downloads and the offline cache

The lyrics of your [downloads](library.md#how-they-download) are kept beside them in the downloads folder, and those of the tracks of the [offline cache](library.md#the-offline-cache) in its records, as they came: synced, word by word, and with the line that credits their source. They're read before the sources are asked, so they show offline, after a restart too. Lyrics you [picked](#pick-another-source) show as they load, and those kept while they can't.

[Exporting](library.md#export-to-a-folder) a download writes its kept lyrics into the copy's tags, synced or plain, and, with Also write .lrc files on, into a .lrc file beside it. Only lyrics whose source asks for no credit go: Unison's, whose licence asks for the source and the person who submitted them, stay out of exported files, and no other source's stand in.

### Choose and order the sources

Settings › Playback › Lyrics lists the sources under **Lyrics sources**, in the order MixMusic asks them, a row each with a switch and what MixMusic sends that source.

- **Switch a source off,** and MixMusic never asks it, nor sends it anything. YouTube Music and the captions switch off too. The last source on can't be switched off.
- **Move a source** by dragging its row onto another, or with Alt+Up and Alt+Down while its row has the focus.
- **Reset to default** puts them back in their own order, every one on.
- **A plugin's source** shows while its plugin runs, after MixMusic's own until you move it, as "name (plugin name)", with what it gets: every track it's asked about. Its place and its switch stay while the plugin is off, and it takes its place again once the plugin is on.
- **A change** looks the lyrics of the track that plays up again.
- **Prefer word-by-word lyrics,** off by default: while it's on, lyrics timed word by word from a source lower in the list beat lyrics timed line by line from one above it, so MixMusic asks more sources for the track.
- **Time lyrics to music videos,** on by default: a music video's lyrics that are its song's move to where the song starts in the video, as [Music videos](#music-videos) tells. Off, they keep the song's times.
- **Caption language:** the language of the lyrics from YouTube captions. **Original**, the default, is the video's own captions; any language [Translate lyrics to](#translate) offers takes the video's captions in it when it has them, and its own else.

## Pick another source

When the lyrics are wrong, belong to another version of the song, or are plain while another source has them timed, pick another. Above the lyrics, in the panel and on the now playing page, beside Synced and Plain text, **source** names where they come from (shown as **Automatic (LRCLIB)** and the like while Automatic is chosen), and opens a menu of every source that is on in [Lyrics sources](#choose-and-order-the-sources), in their order. It shows under "No lyrics found for this track." too.

- **What each source answered** shows under its name: Showing, for the lyrics that show; Found, with how they're timed (word by word, by line, or not timed) and their number of lines; Not found; Can't be reached; or Not asked yet, for a source MixMusic didn't need, as one before it had synced lyrics. On a phone, some after it may have answered too, for the line of the [music's notification](desktop.md#on-phones-and-tablets).
- **A video** lists each caption track its uploader wrote, by its language, in place of YouTube captions, once the captions were asked.
- **Pick a source that found lyrics,** and they show at once. **Pick one not asked yet,** and MixMusic asks it then: no source gets the track unless the lookup or you ask it. One that couldn't be reached is asked again.
- **The pick is kept** for the track in `lyrics-picks/`, in the [data folder](data-and-privacy.md#the-data-folder), for 10,000 tracks, the least used going past that. A source you switch off since shows MixMusic's own choice until you switch it on again.
- **Automatic,** first in the menu, goes back to MixMusic's own choice.
- **The mini player, the notch player, shared cards, translation and romanization** follow the pick.

**Search by title and artist…,** in the same menu, opens a dialog with the track's title and artist, which you can change, and asks every source that is on for them at once. Providers that return multiple results (such as lrc.red, LRCLIB, QQ Music and YouTube video & comments) show a scrollable list of all matching versions with their title, artist, album and length. Filter pills at the top let you view all results or focus on a single provider, **preview** loads or expands lines before choosing, and **show these** picks that exact version and keeps it for the track. Spotify, YouTube Music and YouTube captions look up the track that plays, not a typed title; a plugin's source gets the title and artist you typed.

**Edit lyrics…,** in the same menu, opens the lyrics shown as text, with their times as LRC has them: `[01:02.50]` before a line, and `<01:02.50>` before a word timed word by word. Correct a word or a line, and Save keeps your edit for the track, with the credit of the lyrics it started from. It shows before a file's lyrics and every source, and nothing is sent for it, until you pick another source or Automatic. An edit with no times shows as plain lyrics.

## Music videos

A music video often opens with a scene before its song, or ends with one after it, so lyrics timed for the song would run early in the video. Unison may have lyrics of the video itself, by its video ID, timed for it. When the sources before LRCLIB have none, MixMusic looks for the video's song on YouTube Music, and asks LRCLIB for the song's lyrics, by its title, artists, album and length. Those are timed for the song, so MixMusic times them to the video:

- **It compares the two recordings' audio** on your computer: three stretches of the song, each up to 10 seconds, at a fifth, half and four fifths of it, against the video's audio, at every shift to within 10 ms, up to 2 minutes either way of the shifts that start the song at the video's start and end it at the video's end. Both come from YouTube, signed out, a block at a time as they're read: of the song, only the stretches, and nothing goes to another service. Reading them reports no play and adds nothing to your history.
- **It takes a shift** only when the song matches clearly: two stretches or more each match the video at a correlation of 0.4 or more, standing clear of their next best match and not at the edge of the shifts searched.
  - **When all three match,** they fit a line, of where the song starts in the video and how fast the video plays it, each within 100 ms, and that speed is the song's own within 1%. Some videos play their song a fraction of a percent slower or faster than the song's own recording.
  - **When only two match,** they agree within 100 ms, and the song plays at its own speed: a line would fit any two.
- **The lines move to where the video plays them:** the shift, plus each line's time in the song at the video's speed, so lines late in the song land as well as early ones. A line it moves before 0:00 starts at 0:00. Every view of the lyrics follows, and so does clicking a line, and the plugins, which get the same lyrics.
- **The first play.** While MixMusic times them, in a few seconds, the lyrics show as below, with the note "Timing these lyrics to the video…", and once it has, they switch in place, with a note such as "Timed to this video (+29.1 s)", or "Timed to this video (+2.9 s, 0.26% slower)" when the video plays the song off its speed. It times one video at a time, and gives up after 30 seconds.
- **It remembers** each video and song in `lyrics-timing.json`, in the [cache folder](data-and-privacy.md#the-cache-folder): a shift and a speed for 180 days, and that the song has no clear match for 7, 400 videos at most. A download that fails, or a timing that takes too long, keeps nothing: the lyrics show as below for 10 minutes, and the next time they're looked up after that, MixMusic tries again.

When the song has no clear match, as for a live take, a video that cuts a verse or plays the song 1% faster or slower or more, or a song of one loop over and over, the song's synced lyrics show with their times while the video is as long as the song, give or take 3 seconds, and without them, with the note "Not synced: the song's synced lyrics don't match this video.", when it's longer or shorter. So do they while Time lyrics to music videos is off. An upload YouTube Music has no song of, and a Spotify track that plays through a video, are looked up as any track is, with nothing to time against.

## Synced and plain lyrics

Synced lyrics have a time for each line. The line sung now lights in the accent colour, the lines sung before it dim, and the view keeps it in the middle: as the song goes on to the next line, the view glides up to it, and jumps to a line further away. While your system asks for [less motion](look-and-feel.md#reduced-motion), it jumps.

- **Synced or Plain text:** above synced lyrics, this choice shows them as plain text instead, without following the song. MixMusic remembers it for every track.
- **When "synced" is offered:** only for lyrics whose lines can be followed in time. Lyrics of one timed line, or whose lines all have one time, count as plain, and another source's lyrics take their place when it has more of them.
- **At another [speed](playing-music.md#speed),** synced lyrics keep the track's own time, so they still light as the words are sung.
- **A break in the singing:** where more than 4 seconds pass between the end of a line's words and the next line, the line goes out a second after its words end, and three dots under it fill one after another until the next line starts. Before the first line, the dots show over it from the song's start. A line's words end as lyrics timed word by word say: lyrics timed only line by line keep a line lit until the next starts, as before. While your system asks for less motion, each dot lights whole as its third of the break starts.

Plain lyrics show as they are, with only their source above them.

## Word by word

Lyrics timed word by word, as Unison has many, light each word of the line sung now as it's sung, in the panel and on the now playing page:

- each word fills with the accent from its start to its end, behind a soft edge;
- each letter rises a little as the light reaches it, and settles just above where it was. Words whose letters join, stack or read right to left, as Arabic's, Hindi's and Hebrew's, rise whole, and stay where they are if they join the next word sung;
- a note held for more than a second and a half grows a little and glows while it lasts;
- words sung stay lit, and words to come keep the colour of the lines to come;
- background vocals, in a smaller row of their own under their line, light the same way, at their own times.

Lines shown in Latin letters made on your computer light word by word too, romaji with them: under the line, or in its place. A word of the line that's part of a word in romaji, as 名 of 名前 (namae), lights its share of it, "na"; a line whose words aren't found in its romaji lights whole. Arabic's romanization from Unison doesn't: shown in place of the line, it lights a whole line at a time, as lyrics timed line by line do. While your system asks for [less motion](look-and-feel.md#reduced-motion), the words fill and nothing else moves. While MixMusic [saves your battery](look-and-feel.md#battery), each word lights whole as it starts. On a computer that draws without a graphics card, the words fill and their letters stay where they are.

## How lyrics look

Settings › Playback › Lyrics sets how the lyrics look:

- **Lyrics size**, from 75% to 250% in steps of 5%, 100% at first: the size of the lyrics in the panel, on the now playing page and in the mini player, or on a phone in the now playing sheet, on top of [Text size and Zoom](look-and-feel.md#density-text-size-and-zoom). At 100% Text size and Zoom, the now playing page's lines run from 24 to 80 pixels, 32 at first, and the panel's from about 11 to 37.5, 15 at first. The full-screen lyrics keep their own size, Lyrics text size, the [full-screen player](desktop.md#the-full-screen-player) its own, and the notch player and the cards of Share lines theirs.
- **Lyrics typeface**: the face of the lyrics alone, wherever their lines show: the panel, the now playing page, the full-screen lyrics and player, the mini player, the floating lyrics, a music video's picture and a phone's now playing sheet, with their translations, Latin letters and background vocals. **The style's**, the default, leaves each style of the [full-screen lyrics](#full-screen-lyrics) its own face, and the others the face of [the text](look-and-feel.md#typeface). The rest are the faces MixMusic brings, those of your computer, and **Font file…**, for one of your own. Only the face changes: a style keeps its weight, its size and its spacing. The notch player and the cards of Share lines keep the text's.
- **Lyrics under the cover**, on phones and tablets only, on at first: on the now playing sheet, the line sung and the next one show between the cover and the title, and a tap on them opens the lyrics. They take synced lyrics, not shown as plain text, and a screen tall enough, more so with larger text: the cover gives up a little of its size for them, and on a shorter screen they stay away. So they do while a music video shows them on its picture. A tablet held wide has the now playing page in place of the sheet, with the lyrics beside the cover.
- **Alignment**: Start, the default, Centre or End: where the lines line up in the panel, on the now playing page, in the mini player, in the full-screen lyrics and in the full-screen player, the words lit as they're sung with them. A line written right to left, as one in Arabic or Hebrew, takes the other side: at Start, it lines up on the right.
- **Line spacing**, from 1× to 4× in steps of 0.1, 1× at first: the room between the lines, there too.
- **Other lines**: Unchanged, the default, Dim or Blur: how the lines of synced lyrics away from the line sung show in the panel and on the now playing page. Dim fades them the farther they lie, to 60%, 40%, then 20%, and shrinks them, to 90%, 80%, and down to 60%; Blur blurs them, 1, 2, then 3 pixels. A blur is drawn apart from the window, and can cost a computer that draws without the help of its graphics card some smoothness. While your system asks for [less motion](look-and-feel.md#reduced-motion), nothing shrinks or blurs. In [high contrast](look-and-feel.md#high-contrast), nothing fades or blurs. While [Find in the lyrics](#find-in-the-lyrics) holds words, or you choose lines to [share](#share-lines), no line dims, shrinks or blurs, and lines you scroll to read show whole. On a phone or a tablet, Unchanged keeps the line sung a little larger than the others, as before.
- **Show duet singers apart**, on at first: in lyrics that say who sings each line, as many timed word by word do for a duet, the first singer's lines line up at the start, the second's at the end, and a group's in the middle, whatever Alignment says. A third singer's go to the start again, and a fourth's to the end.
- **Audio quality badge**, on at first: a small badge in the [full-screen lyrics](#full-screen-lyrics), and in the toolbar of the [floating lyrics](desktop.md#floating-lyrics), shows the quality of the song that plays, such as Opus or Lossless, and opens the [Audio quality](playing-music.md#audio-quality) sheet. Off, neither has it. The badges of the now playing page and the player bar are apart from it.
- **Background vocals**, which lyrics timed word by word mark, show in a smaller, muted row of their own under their line in the panel, on the now playing page and in the full-screen lyrics, and light word by word as they're sung. The mini player, the notch player and the cards of Share lines keep them in their line, in parentheses.
- **[Plugins](plugins.md)** get each line's singer, the singers, and the background vocals with the lyrics.

## Timing

Some lyrics are timed a little early or late for the song that plays, and some headphones, as Bluetooth ones, sound late in ways your system doesn't tell MixMusic. Move the lyrics earlier or later, and keep it.

- **This song:** above synced lyrics, in the panel and on the now playing page, beside Synced and Plain text, two arrows move them: ← (Earlier) shows the lyrics 0.05 s earlier, and → (Later) 0.05 s later, or 1 s with Shift. The line sung now changes at once. Between the arrows, the timing shows in words, as "0.35 s earlier" or "as timed"; click it, and type it in milliseconds: above 0 is earlier, below 0 later, and Enter or leaving it keeps it. **Reset** shows while the lyrics are moved. The arrows show only while the lyrics show synced.
- **Kept for these lyrics:** the timing is kept for the track, for the lyrics of the source it was set for. When another source's lyrics show, as when one can't be reached, they show as timed. Each caption language of a video is lyrics of its own. MixMusic keeps the timings of 10,000 tracks in `lyrics-offsets/`, in the [data folder](data-and-privacy.md#the-data-folder), the least used going past that, and writes a change a few seconds after the last press, or as it quits.
- **Every song:** **Lyrics timing**, in Settings › Playback › Lyrics, moves the lyrics of every song, for an output that sounds late: the slider goes 10 s either way, earlier to the left and later to the right, in steps of 0.05 s, and its field takes one typed in milliseconds as far as 120 s, which the slider then shows at its end. **Reset** shows while it isn't 0. It adds to each song's timing. As it is a delay of the sound, it grows with the [speed](playing-music.md#speed): 0.2 s later is 0.3 s of the song at 1.5×. A song's own timing doesn't.
- **As far as 120 s,** earlier or later, every control stops. A timing typed stays as it is, between the steps too.
- **Everywhere the line sung shows:** the panel, the now playing page, the [full-screen lyrics](#full-screen-lyrics), the mini player and the [notch player](desktop.md#the-player-around-the-notch) follow the timing, and so do the words lit [word by word](#word-by-word). Clicking a line plays the song from its time less the timing, never before the start, so that it is the line sung then.
- **Under the timing:** an LRC file's own `[offset:]` still applies, and the timing adds to how far MixMusic times a [music video's lyrics](#music-videos) to it. Lyrics that show without their times, as plain lyrics, have no timing.
- **Plugins** get the timing with the lyrics, as `offsetMs`.

## Full-screen lyrics

The full-screen lyrics cover the window with the lyrics of the track playing. Its cover, blurred and darkened, is the ground, and its colours flow while music plays, still while your system asks for less motion. At the left is a large cover, and under it the title, the artist and the album, a line of the song with the time played and the time left, and the buttons of the player: mute, the previous track, play or pause, the next track and like. Press or drag the line to seek; it marks the parts MixMusic passes over and [the part you loop](playing-music.md#a-b-loop), as the player bar does. In the middle are the lyrics: the line sung now large, lit word by word where its words have times, with a ball hopping over its words, and the lines away from it dimmer and, in most styles, blurrier the farther they lie. At the right are the covers of the tracks next in the queue, but in the Glass style in a wide window, which leaves that room to the lyrics. The ink is white whatever the theme you wear, as the ground is dark, but in a theme's own style of the lyrics, which may set its colours. In the Glass style the cover's colours show as they are, darker only where the text needs it.

- **Open them** with the full-screen button of the lyrics panel's head, beside its search and close buttons, or of the now playing page, with "Show or hide the full-screen lyrics" in the [command palette](settings.md#the-command-palette), or with **show** in Settings › Appearance › Lyrics style. They have no keys of their own: Ctrl+Shift+F (⇧⌘F on macOS), theirs before 0.5.14, opens the [full-screen player](desktop.md#the-full-screen-player) now, and [Settings › Shortcuts](settings.md#change-a-shortcut) gives the command keys, as it does any command. Escape, the close button at the top right, or the keys you gave them close them. Opening the full-screen player closes them, and shows the lyrics in its column. A podcast episode has no lyrics, so they don't open for one, and close when one starts.
- **On a phone**, the full-screen button of the now playing sheet, and of its lyrics, opens them. While they show, the phone turns on its side as you hold it, for longer lines across the screen; closed, MixMusic is upright again.
- **In a window taller than it is wide**, as on a portrait monitor or a tablet held upright, the cover, the title and the buttons go above the lyrics, which then have the whole width.
- **The quality** of what plays is under the artist, in a small badge: "Lossless" beside the name of FLAC, the symbol of Opus with "Opus", "5.1" beside its codec, or "On Kitchen" while a cast device plays. Click or tap it for the [Audio quality](playing-music.md#audio-quality) sheet, which tells more over the lyrics, and changes it. Rest the pointer on it for a card with the bitrate and all else that is known, such as "151 kbit/s" over "Opus, 48 kHz, stereo". It goes while a track loads. Spotify tells MixMusic nothing of its audio, so a track that plays on Spotify says only that. [Track info](playing-music.md#track-info) has the rest. [Audio quality badge](#how-lyrics-look), in the settings, hides it.
- **The queue.** The covers at the right are those of the tracks after the one playing, as the queue panel lists them: click one to play it. In a window narrower than 760 pixels they give way to the lyrics, and, narrower than 600, so do the buttons. In a window wider than it is tall, the Glass style has none.
- **The style, the size and the ball** are Settings', and the full-screen lyrics have no controls for them. They line up, and keep the room between their lines, as [Alignment and Line spacing](#how-lyrics-look) say. Settings › Appearance › Lyrics style has the styles (Spotlight, the default, and six others, below, and those of the [themes](themes.md#lyrics) you installed), **Lyrics text size**, from 60% to 180% in steps of 10%, the **Bouncing ball** switch, **Ball between lines** (below), and a small preview that moves as you change them, so that you see what each does. "Lyrics style: …" in the [command palette](settings.md#the-command-palette) chooses a style too.
- **The bouncing ball.** For lyrics timed word by word, a ball hops from word to word over the line sung. It waits on a word until the last moments before the next one starts, hops, and lands as it starts, with a squash and a ring that spreads over the word: it touches the tops of the letters, as high as the tall ones or as low as the small ones of the word. Lines timed only line by line have no ball. The switch is on at first. While your system asks for [less motion](look-and-feel.md#reduced-motion) the ball doesn't hop: it sits on the word being sung.
- **Ball between lines.** From the last word of a line the ball goes to the first word of the next, landing on it as it starts, in a motion Settings › Appearance › Lyrics style chooses while the ball is on: **Mix** (the default), a different one for each line, in turn, and the next that fits where the pause is short; **Hop**, one arc; **Boomerang**, thrown out past the end of the line and curved back to the next; **Loop**, a loop over the last word and a swoop down; **Dive**, a small rise and a drop; or **Ricochet**, off the right edge of the lyrics and their floor and up to the next line. A motion needs time, which the pause between two lines gives: where it is too short for the one chosen, the ball hops, and where there is no time for a hop it waits for the next line. The fast motions leave a short trail. The ball flies over the lyrics, past their edges, and is the same in the preview.
- **The lines and their motion.** The line sung lies a third of the way down, so that more of what comes shows: four lines after it, and three before, each a little smaller and fainter the farther it is. Scroll them to read back, and every line comes in reading. As the song goes on to the next line, each line moves up on a spring of its own, the farther ones a little later, a little too far and back, and grows, fades and blurs to where its distance puts it, rather than jump. A new style or size puts the line sung in its place again at once. On a phone, and on a computer that draws without its graphics card, no line blurs: they only fade. While your system asks for [less motion](look-and-feel.md#reduced-motion), they jump.
- **What they show** is what you chose in the lyrics panel: synced or plain, translated, in Latin letters. The switches are in the panel, not here. A click on a line of synced lyrics plays the song from there. Scroll them to read back, and they stay where you put them for a few seconds, with nothing blurred, before they follow again.
- **The keys.** The full-screen lyrics have none of their own: Space, the arrows, the volume, <kbd>Ctrl</kbd> <kbd>K</kbd> and the other shortcuts work as they do elsewhere. Reduce Motion has the words fill without moving, as it does in the panel.

| Style | Set in | What it looks like |
|---|---|---|
| **Spotlight**, the default | Selawik Bold | Very big letters. Only the line sung is sharp: the others blur. |
| **Glow** | Quicksand Bold | Round, bold letters with a soft glow on the words as they are sung. The other lines blur. |
| **Focus** | Roboto Flex Bold | Bold, even letters. The farther a line is from the one sung, the more it fades and blurs. |
| **Simple** | Selawik Semibold | Plain letters, as in the rest of MixMusic. No blur: the other lines only fade. |
| **Bold** | Archivo SemiCondensed ExtraBold | Big, heavy, tight letters, like a poster. |
| **Calm** | Roboto Flex Medium | Small, quiet letters, with a light fade and almost no blur, for a relaxed mood. |
| **Glass** | Inter Display Bold | Large, clear letters in widely spaced lines. The words to come, and the other lines, stay faint until they are sung. |

The styles use the faces MixMusic brings, so they look the same on every computer. [Lyrics typeface](#how-lyrics-look) sets every style in one face you choose, in the style's weight and size. They set the type and the blur; the theme and the [layout](look-and-feel.md#layouts) don't change them. In [high contrast](look-and-feel.md#high-contrast), every style is on black, with its other lines clear to read and none of them blurred.

## Translate

Lyrics in another language can show their translation: turn on Translate above them, in the panel or on the now playing page. Each line then shows its translation under it, smaller, moving with it in synced lyrics.

- **When the switch shows:** for lyrics in another language than the one they translate to, or when the lyrics themselves already carry an embedded translation (such as QQ Music, bilingual TTML or LRC, YouTube video descriptions and top comments, or an edit). That's your system's language by default; "Translate lyrics to", in [Settings › Playback](settings.md#playback) › Lyrics, chooses another, among 109: those of Google's translation that Unison translates to.
- **Embedded translations:** when the lyrics carry an embedded translation into your target language, it shows at once without sending anything to Unison. Turning Translate off hides it for that track until MixMusic restarts.
- **Placement:** while Translate is on (for Unison's translations or embedded ones), choose **under** (each translated line under the original), **above** (above the original), or **only** (in place of the original). The choice is remembered for every song.
- **It's remembered** for the next song in the same language: turned on for Korean lyrics, it stays on for Korean lyrics.
- **What is sent:** while Translate is on, the lyrics of the track playing and its video ID go to Unison, which has Google translate them. Nothing is sent while it's off, as it is by default. [Your data and privacy](data-and-privacy.md#what-each-feature-sends-where) lists what every feature sends.
- **Once per song:** each translation is kept on disk, by track and language, so a song is translated once.
- **Translate with:** a [plugin](plugins.md#lyrics-translators) can add a translator, for DeepL or an AI with your own key. Once one has, Settings › Playback › Lyrics has a **Translate with** row, Unison by default, where you choose it, named "name (plugin name)". Only then, while Translate is on, the lines of the lyrics go to that plugin, with their language, the language they go into, and the track's title and first artist, instead of to Unison. MixMusic sends them nowhere itself: a plugin that translates sees them. If it fails, the lyrics show as they are, and the note names the plugin and says why, with try again. Its translation is kept on disk apart from Unison's.
- **While it comes,** the panel says "Translation is on its way…". When the service is busy, the lyrics show untranslated, with "Translation isn't available right now." and try again.

With romaji or Latin letters on too, each line shows the original, then its Latin letters, then its translation, as screen readers read them:

```
今日はいい天気
kyō wa ii tenki
The weather is nice today.
```

![The now playing page of アイドル with Translate and Romaji on, and Romaji under chosen: each line of its lyrics with its romaji under it, then its English translation](shots/lyrics-translate.webp)

## Japanese lyrics in romaji

Japanese lyrics can show in romaji, Japanese in Latin letters by the Hepburn system: turn on Romaji above them, then choose:

- **Romaji under:** each line with its romaji under it;
- **Romaji only:** the romaji in place of the line.

For 今日はいい天気, the romaji is "kyō wa ii tenki".

- **Made on your computer.** MixMusic reads the kanji with kagome, a Japanese morphological analyser, and its IPA dictionary. The lyrics aren't sent anywhere for it.
- **The dictionary.** The first time you turn romaji on, MixMusic downloads the dictionary of the readings of kanji, 11.7 MB, from GitHub, and keeps it in its cache folder. Until it's there, or while it can't be downloaded, kana show in romaji and kanji as they are: the panel says "The readings of kanji are downloading: kanji show as they are until then.", or that they couldn't be downloaded, with try again.
- **Memory.** While Japanese lyrics show in romaji, MixMusic uses some 90 MB more memory, which it gives back a few minutes after.
- **It's remembered** for the next Japanese song.

## Other scripts in Latin letters

Lyrics in the other scripts can show in Latin letters too: turn on Romanize above them, then choose Romanized under, each line with its romanization under it, or Romanized only, in place of the line. The switch shows as soon as the lyrics show, and the choice is remembered for the next song in the same language.

These are romanized on your computer, and nothing of them is sent, each by the official or the most used standard of its language:

| Language or script | How it's written in Latin letters |
|---|---|
| Korean | The Revised Romanization of Korean (2000), with its sound changes within a word: 한국어 is "hangugeo" |
| Chinese, simplified and traditional | Hanyu Pinyin with tone marks, a character of several readings read by its word: 银行 is "yín háng" |
| Russian | BGN/PCGN |
| Ukrainian | Ukraine's national system of 2010 |
| Belarusian | Belarus's national system of 2007 |
| Bulgarian | The Streamlined System |
| Serbian | Gaj's Latin alphabet |
| Macedonian | The official system of 2008 |
| Kazakh and Kyrgyz | BGN/PCGN (1979) |
| Mongolian | MNS 5217:2012 |
| Greek | ELOT 743, as the UN adopted it |
| Armenian | BGN/PCGN (1981) |
| Georgian | Georgia's national system of 2002 |
| Hindi, Bengali, Punjabi, Gujarati, Odia, Tamil, Telugu, Kannada, Malayalam, Sinhala, and the other languages of their scripts | Hunterian, India's national system, with its long vowels marked |
| Thai | The Royal Thai General System, a syllable apart |
| Lao | BGN/PCGN (1966), a syllable apart: ຫຼວງພະບາງ is "louang pha bang" |
| Khmer | The UN's system of 1972, its vowels read by their consonants, a syllable apart: ភ្នំពេញ is "phnum pénh" |
| Burmese | BGN/PCGN (1970), its sounds voiced as said, a syllable apart: မင်္ဂလာပါ is "min ga la ba" |
| Tibetan and Dzongkha | Extended Wylie |
| Hebrew | The rules of the Academy of the Hebrew Language (2006) |
| Yiddish | YIVO's rules |
| Persian and Urdu | The plain form of ALA-LC's romanization |
| Amharic and Tigrinya | BGN/PCGN (1967), for their Ethiopic script |

- **The Latin letters of a line,** as the English in a K-pop song, stay as they are.
- **Lyrics said to be in another language,** as English lyrics with lines in Hangul, are romanized as the language of their script.

### Arabic

Arabic doesn't write its short vowels, which no rule can tell, so Arabic's romanization comes from Unison, which has Google romanize the lyrics with them. While Romanize is on, the lyrics of the track playing and its video ID go to Unison. Until its romanization comes, and when it can't, Arabic shows in Latin letters made on your computer, by ALA-LC's plain form.

For lyrics in another script that MixMusic doesn't romanize itself, the Romanize switch shows once you turn on Translate and their translation from Unison comes with Latin letters.

## Share lines

Share lines, above the lyrics, saves lines you choose as an image card. Click Share lines, then click each line to choose it: it shows tinted, and a second click lets it go. Up to 12 lines fit a card. While you choose, a click on a line doesn't play the song from there. Save image saves a square card and Save for a story a tall one, as a PNG, where the system's dialog says. The card sets the lines large, with the song's cover, title and artist at its foot, in the colours of your theme, and ends with where the lyrics come from, as their licence asks. MixMusic's logo and name sit at its bottom right. Done stops choosing. What a line shows, in Latin letters or translated, is what the card holds: the line as the lyrics show it, with no line under it.

### A video of the lines

On a computer, with lyrics synced and shown with their times, **Make a video** turns the lines chosen into a video of 1080 by 1920 pixels for a story: the stretches of the song they're sung in, back to back, under their card, each line lit as it's sung and the others dim, with a short fade from one to the next. Lines that follow one another make one stretch, a line sung for less than 0.3 s goes to the line before it, and a video lasts 3 minutes at most. The panel shows the card lit as the song plays, and lets you choose what's behind the lines: the song's **cover**, blurred, under a panel as the story card has it, or your **theme**'s colours. **Save video** saves an MP4 (H.264 and AAC) where the system's dialog says, and its toast shows it in its folder. Nothing is posted for you: upload the file where you like.

The sound is the song as MixMusic plays it: a file of this computer, or the YouTube Music song, a Spotify song's match too (looked for when there is none yet), from its download when there is one, else reading only its stretches from YouTube. The video keeps the song's own timing of its lyrics; Settings' timing of every song, a delay of this computer's sound, moves only the preview. A song MixMusic has no sound of, such as a plugin's, makes no video.

MixMusic makes the video with **ffmpeg**: the one **Own ffmpeg** in [Settings › Playback › Tools](settings.md#tools) names, else the one MixMusic downloaded, else one on the PATH. With none, or with one that can't make H.264, it offers to download a build of 30 to 55 MB into its own folder, from the shaka project's releases on GitHub for Windows and Linux, and Martin Riedl's site for macOS, checked against a hash MixMusic holds. FFmpeg is free software under the GNU GPL: a README beside it says where its source is. Phones and tablets keep the image cards.

**MixMusic's mark**, in Settings › Playback › Lyrics, on at first, leaves MixMusic's logo and name off the cards and the videos when switched off.

## Copy the lyrics

Right-click a line, or hold a finger on it on a phone or a tablet, wherever the lyrics show in full: the lyrics panel, the now playing page, a phone's now playing sheet, the full-screen player and the full-screen lyrics.

- **Copy line** copies the words of that line.
- **Copy lyrics** copies the words of all lines, a line each, with an empty line where the song pauses between them, or has notes in place of words.

You get the words as the lines show them: in Latin letters or translated, where these take the line's place, and with the background vocals. What shows small under a line isn't copied. Lyrics whose source asks to be credited, as Unison and Better Lyrics do, end with where they come from and its address, and Unison's with who submitted them.

## By keyboard

The lyrics are one stop of <kbd>Tab</kbd>, in the lyrics panel, on the now playing page, in the full-screen lyrics and in the full-screen player. The focus shows on the line sung now.

- **<kbd>↑</kbd> and <kbd>↓</kbd>** go from line to line, **<kbd>Page Up</kbd> and <kbd>Page Down</kbd>** by as many as show, and **<kbd>Home</kbd> and <kbd>End</kbd>** to the first line and the end.
- **<kbd>Enter</kbd>** plays the song from the line, as a click on it does.
- **<kbd>Backspace</kbd>** goes back to the line sung now.

Once a key went to another line, the lyrics stay there however long you read: they follow the song again after <kbd>Enter</kbd> or <kbd>Backspace</kbd>, or as <kbd>Tab</kbd> leaves them. In plain lyrics, which have no times to play from, <kbd>Enter</kbd> and <kbd>Backspace</kbd> do nothing. While [Find in the lyrics](#find-in-the-lyrics) holds words, the keys start from the line found, and the lyrics go back to it as <kbd>Tab</kbd> leaves them. After a click on a line, the arrows still seek and turn the volume.

A screen reader reads each line as you reach it, its Latin letters and its translation after it, and the line sung now as the current one, or on a phone or a tablet as the selected one. It says nothing by itself as the song goes on: **Read the lyrics as they're sung**, in Settings › Playback, does that. On a TV, the remote's up and down go through the lyrics, and left and right leave them. [Copying a line](#copy-the-lyrics) takes a pointer or a finger.

## Find in the lyrics

Find a line by its words, and play the song from it.

- **Open the box** with the search button of the lyrics panel's head, beside its close button, or beside Share lines on the now playing page; the box takes the keyboard's focus. **Find in the lyrics**, in the [command palette](settings.md#the-command-palette), opens the box of the now playing page while it shows, and else the lyrics panel with its box. It has no keys of its own: Ctrl+F (⌘F on macOS) stays the music search, and [Settings › Shortcuts](settings.md#change-a-shortcut) can give it some. The mini player, the notch player and the full-screen lyrics have no box, and the palette's command closes the full-screen lyrics.
- **Type,** and the lines that hold what you typed show tinted, from the first letter: one kanji or one Hangul syllable finds its lines. Case doesn't count, curly and straight quotes are the same, and so are Latin, Greek and Cyrillic letters with and without accents: "cafe" finds "café", and "ежик" finds "ёжик". In other scripts a mark makes another letter, so か doesn't find が, and Cyrillic й stays apart from и. Arabic and Hebrew lines are found without their vowel signs, and Arabic's alef without its hamza. A line is found by its words as written, and by its [Latin letters](#other-scripts-in-latin-letters) and its [translation](#translate) while they show.
- **The line found** is tinted more than the others: at first, the first at or after the line sung now, and the first line of plain lyrics. Beside the box, "2 of 5" says which it is, or "No line holds these words". Screen readers hear how many lines hold the words once you stop typing, and the line each arrow goes to. No line dims while the box holds words, and synced lyrics stop following the song, so the line found stays in view. Once the box is empty, they follow it again.
- **↑ and ↓** in the box go to the line found before and after, and wrap around.
- **Enter** plays the song from the line found, as a click on it does: at its time less the [timing](#timing), not while the track loads, and a song you paused stays paused. While you choose lines to [share](#share-lines), Enter chooses it. Plain lyrics, and synced ones shown as Plain text, are found line by line too, but there Enter only scrolls to the line, as the box says.
- **Escape** empties the box, and a second Escape closes it, leaving the panel open. The search button closes it too.
- **Another track,** other lyrics, their translation or their Latin letters coming find the lines again, with the same words.

## The notch player's line

On a MacBook with a notch, the [notch player's](desktop.md#the-player-around-the-notch) panel shows the lyrics beside the player: the line sung now, larger, the line before and the line after it, following the music. It shows them in Latin letters as you chose for their language in the panel, with the line in Latin letters under the line sung now when you show them under. Plain lyrics say "No timed lyrics.", and a podcast episode shows its chapter instead, with those before and after it. Under the lines of timed lyrics, a muted credit line names the source as the lyrics panel does, "lyrics from <source>", or "lyrics from Unison · submitted by <name>", with the names linked where the source has a page; plain lyrics show none.

## Credits

Lyrics from [Better Lyrics](https://betterlyrics.org), whose service keeps lyrics timed word by word, and from [Unison](https://unison.betterlyrics.org), an open, crowdsourced database of lyrics, whose data is under the [Unison Community License](https://github.com/better-lyrics/unison/blob/main/LICENSE-DATA.md): MixMusic, an open-source project, may use it, and credits Unison and the person who submitted the lyrics wherever they show, as the licence asks: [the line at the end of the lyrics](#where-they-come-from) and the notch player's link both, and a lyrics card names both, without links. Synced lyrics also come from [LRCLIB](https://lrclib.net), the open database of synced lyrics, and from the captions of the videos on YouTube. Romaji reads kanji with [kagome](https://github.com/ikawaha/kagome) and the IPA dictionary of [kagome-dict](https://github.com/ikawaha/kagome-dict), made from mecab-ipadic.
