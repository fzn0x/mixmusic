# Settings
<!-- docs: group=using order=90 -->

MixMusic's settings page by page, finding a setting by typing, settings.json,
the command palette, refreshing a page and the keyboard shortcuts.

Open Settings with the gear in the sidebar,
<kbd>Ctrl</kbd> <kbd>,</kbd> (<kbd>⌘</kbd> <kbd>,</kbd> on macOS), or
**Settings** in the command palette. What you change applies at once:
there's nothing to save.

## The pages of Settings

Settings has seven sections, named across its top: Appearance, Playback,
Accounts, Plugins, Desktop, Shortcuts and About. Each is a list of groups,
and each group a list of rows.

![Settings on its Playback section: the seven sections across the top, the search the settings box under them, and the Spotify tracks group, with In MixMusic, from Spotify, On Spotify Connect and In MixMusic, from YouTube Music, the one chosen](shots/playback.webp)

### Appearance

How MixMusic looks; [Look and feel](look-and-feel.md) tells all of it.

#### Language

- **System**, the default, takes the first of the computer's preferred languages MixMusic has, or else English; each of its languages follows, named in itself. A choice applies at once.

Dates, times and numbers follow the computer's region format, its 12- or 24-hour clock too: English with British formats writes 17 Nov and 15:04. A language chosen here that the region doesn't speak writes them its own way. [Look and feel](look-and-feel.md#language) lists the languages, and which a machine translated. Errors MixMusic knows from Spotify, YouTube Music, Last.fm, Libre.fm, ListenBrainz, YouTube's streams, yt-dlp, the sound, the firewall, the colour file, the music folders, the tags and the add-ons show in this language too, in toasts and in the notice of a track that couldn't play; an error it has no message for keeps the service's or the system's own words, after MixMusic's lead-in in this language where there is one. The logs keep every error in English.

#### Layout

See [layouts](look-and-feel.md#layouts).

- Blend, Expressive, Crate or Tiles.

#### Theme

See [themes](look-and-feel.md#themes).

- **Follow the computer**, with **In light mode** and **In dark mode**.
- **[High contrast](look-and-feel.md#high-contrast)**: follow the computer, on or off.
- A card for each theme.
- **get more themes**, which opens the marketplace.
- **open themes folder**.
- Themes that didn't load are listed with the reason.

#### *Theme* options

See [theme options](look-and-feel.md#theme-options).

- The options of a built-in theme that has some, as Aurora's drifting lights and glass blur.

#### Background picture

See [a picture of your own](look-and-feel.md#a-picture-of-your-own).

- **Choose picture…**, **Change…** and **Remove**, for a picture or animated GIF of your own behind the app.
- **Show the picture**.
- **Blur**.
- **Contrast**.
- **Brightness**.
- **Fit**.
- **Dim**.
- **Panels**.
- **In the mini player**.

#### Lyrics style

See [full-screen lyrics](lyrics.md#full-screen-lyrics).

- The style of the full-screen lyrics: Spotlight (the default), Glow, Focus, Simple, Bold, Calm or Glass, or the style of a [theme](themes.md#lyrics) you installed, under its name.
- The size of their text.
- The bouncing ball and how it goes from a line to the next.
- A small preview of them.
- A button that shows the lyrics.

#### Colour and type

- **[Colours from a file](look-and-feel.md#colours-from-a-file)** (pywal, matugen or a file of your own), on computers only.
  - Its **Colour file**.
- **[Follow the artwork](look-and-feel.md#the-accent-and-the-artwork)**.
- **Accent colour**.
- **[Now playing ground](look-and-feel.md#the-now-playing-ground)**.
  - With **Under the player bar too**.
  - **The moving cover follows the beat**, behind the full-screen lyrics too. Off at first.
- **[Zoom](look-and-feel.md#density-text-size-and-zoom)**.
- **[Text size](look-and-feel.md#the-text-size-of-your-system)**, on top of your system's.
- **[Typeface](look-and-feel.md#typeface)**.
- **Density**.
- **Icons only in the sidebar**, which a phone leaves out.
- **[Show tag filters](library.md#tags)**.
- **Wavy progress bar**.
- **[Lighter effects on battery](look-and-feel.md#battery)**.
- **[Long titles on hover](look-and-feel.md#density-text-size-and-zoom)** (Tooltip at first, Scroll for a single pass on hover, or Off; Scroll falls back to Tooltip under Reduced motion and while easing effects on battery), which a phone leaves out.
- **[Save as a theme](look-and-feel.md#save-your-look-as-a-theme)**. The card of a look you saved has a menu, which shows its file and deletes it.

#### Player bar and sidebar

See [arranging the window](look-and-feel.md#arrange-the-window).

- Moves and hides the buttons at the end of the player bar and the sidebar's pages, with **Reset** for each list.
- **Swap the sides**.
- A phone leaves the group out.

### Playback

How MixMusic plays; [Playing music](playing-music.md) tells all of it.

#### Spotify tracks

[How Spotify tracks play](playing-music.md#how-spotify-tracks-play):

- **In MixMusic, from Spotify** (Premium, on Windows and macOS).
- **[In MixMusic, through Spotify Soloist](spotify-playback.md#in-mixmusic-through-spotify-soloist)** (Premium and a Soloist key, on Windows on x86-64, macOS on Apple silicon and Linux). Until Soloist is installed with its key under Tools, a line says so, and **set up Spotify Soloist** opens its [guide](spotify-playback.md#in-mixmusic-through-spotify-soloist) of four steps.
- **On Spotify Connect**, with the **Device** that plays them.
- **In MixMusic, from YouTube Music**.

Under them, but through Spotify Soloist, how to hear Spotify in [lossless](spotify-playback.md#lossless). See [Spotify](spotify.md).

#### Audio quality

- **[Streaming](playing-music.md#audio-quality)** (Data saver, Normal, or High, which is on computers only, at first; the best a phone has, Normal, on phones and tablets).
- **[On a metered connection](playing-music.md#audio-quality)**, or **On mobile data** on a phone or a tablet (Same as streaming at first, or one of the same choices).
- **[Format](playing-music.md#audio-quality)** (Automatic at first, which is Opus, or AAC).
- **[Play audio as your account](playing-music.md#play-audio-as-your-account)** (Off at first, Only when YouTube asks to sign in, for the tracks only signed-in viewers can play, or Every track, for High, YouTube Music Premium's higher bitrate).

#### Sound

- **[Output device](playing-music.md#the-output-device)** (System default, or a device by name; on Android, while a USB DAC is plugged in; on Windows, an [interface's own driver](playing-music.md#drivers-of-audio-interfaces) too).
- **[Outputs](playing-music.md#drivers-of-audio-interfaces)** (Windows, for an interface's own driver of four outputs or more: the pair that plays, 1 and 2 at first).
- **[Driver settings](playing-music.md#drivers-of-audio-interfaces)** (Windows, while an interface's own driver is chosen: **Open** shows the settings its maker made, as its buffer size).
- **[Exclusive mode](playing-music.md#exclusive-mode)** (Windows, macOS and Linux, and Android with a USB DAC, off at first, greyed out on System default).
- **[Crossfade](playing-music.md#crossfade-and-gapless-playback)** (off, or 0.5 to 30 seconds, in half seconds).
  - With **Automix** (off at first) in its row.
  - While Automix is on, **Longest blend** (4, 8, 16 or 32 bars, 8 at first) in its row.
  - While Automix is on, **Match keys** (off at first) in its row.
  - **Keep albums gapless** (on at first) under it while either is on.
- **[Even loudness](playing-music.md#even-loudness-volume-levelling-and-the-volume)** (on at first: loud tracks turned down, quiet ones up by 6 dB at most).
  - While it's on, **Loudness level** (-20, -14 at first, -11 or -7 LKFS).
  - While it's on, **Keep albums' dynamics** (on at first: the songs of an album played in order take the album's loudness).
  - While it's on, **Measure files' loudness** (on at first: the files whose tags tell no loudness are measured in the background).
- **Volume levelling**.
- **Play 5.1 surround when a track has it**.
- **[Audio language](playing-music.md#audio-tracks-and-dubs)** (Original at first, or a language by name).
- **Balance**.
- **Mono**.
- **Crossfeed**.
- **Stereo width**.
- **[Autoplay](playing-music.md#autoplay-and-radios)**.
  - Under it, **[Autoplay plays](playing-music.md#what-autoplay-learns)**: Familiar, Balanced (the default) or Discover, kept as `autoplayPlays`.
  - Under it, **Bring back hidden songs**.
  - Under it, **[Find new music through ListenBrainz](playing-music.md#autoplay-and-radios)** (off at first), which does nothing while Autoplay plays is Familiar.
  - Under it, **[Smart Shuffle](playing-music.md#shuffle-and-repeat)** (off at first), kept as `smartShuffle`: a shuffled queue mixes in songs like yours.
- **[Skip songs made with AI](playing-music.md#skipping-songs-made-with-ai)**.
- **[Skip songs you dislike](playing-music.md#dislikes-and-skipping)**.
  - Under it, the list of **[Blocked artists](playing-music.md#blocking-an-artist)**.
- **[Pause when another app plays sound](playing-music.md#when-another-app-plays-sound)** (Windows, macOS 14.2 and later, and Linux with PulseAudio or PipeWire; off at first).
  - While it is on, **While another app plays sound** (Pause, or Lower to 20%).
  - **Play again when it goes quiet** (off at first).

#### Speed

See [the speed of songs and podcasts](playing-music.md#speed).

- **Songs** and **Podcasts**, each from 0.2× to 3× by 0.01, at the tracks' own pitch, with **normal** to go back to 1×.
  - Under Songs, **[Pitch](playing-music.md#pitch)**, a slider from 12 semitones down to 12 up by half a semitone (a pitch set finer, down to 24 down, stays), with a semitone down and up and **normal**.
  - Under Songs, **Keep the pitch**, on at first: off, a song's speed moves its pitch too, as a record's does.
- Below them, **Skip back** and **Skip forward**, how far an episode's [skip buttons](podcasts.md#skip-back-and-forward) and arrow keys move: 5, 10, 15, 30 or 60 seconds, 15 and 30 at first.
- **[Skip silence](playing-music.md#skip-silence)**, off at first.
  - **Everywhere** (at first) or **Only at the start and end** under it while it's on.

#### Sound mood

See [sound moods](playing-music.md#sound-moods).

- **Off**, **Slowed + reverb**, **Nightcore** or **8D**, for songs.
  - With 8D, its **8D period**, from 3 to 30 seconds (8 at first).
  - With 8D, its **8D direction**, left to right or right to left.

#### Sleep timer

See [the sleep timer](playing-music.md#a-sleep-timer).

- **Fade out**: off, 10, 30, 60 or 120 seconds, 30 at first.
- **Let the track finish**.
- **Start the sleep timer by itself**, off at first.
  - Once on, its **Window**, the same **Every day**, 22:00 to 06:00 at first, or **By day of the week**, each day with its switch.

#### Identify a song

See [Identify a song](identify.md).

- The key of its service, AudD's API token or an ACRCloud project's host, access key and access secret, kept in the system's credential store, with **Remove**.
- **Play a song once it's named**, off at first.
- **Keep a history**, on at first.

#### Track info

See [track info](playing-music.md#track-info).

- **Show dislike estimates**: a Dislikes row in Track info, an estimate from Return YouTube Dislike, which gets only the video ID of a YouTube track. Off at first, and kept as `showDislikes` in `settings.json`.

#### Music videos

See [the picture of music videos](playing-music.md#the-picture-of-music-videos).

- **Show the video of music videos**, on the now playing page. Off, as at first, an official music video plays as its song; **[Song and Video](playing-music.md#song-or-video)** on that page change it too.
- **Video quality**: Auto, the default, or a height from 2160p to 144p.
- **Video quality on a metered connection**, or **on mobile data** on a phone or a tablet (Same as Video quality at first, 720p, 480p, 360p or Smallest).
- **[Hide music videos](playing-music.md#hiding-music-videos-and-shorts-playlists)**: they don't show where the services list music, and the queue passes over them; one you pick still plays. Off at first.
- **Hide YouTube Shorts playlists**, out of Home and the search. Off at first.
- **Hide comments**, on phones and tablets: Now playing shows no [comments](playing-music.md#comments). Off at first.

#### Moving covers

See [moving covers](playing-music.md#moving-covers).

- **Show moving covers**: GIF covers move on the now playing page and a mix's page. Off at first.
  - **[Show songs' and albums' clips](playing-music.md#songs-own-clips)**, under it while a plugin gives songs' or [albums' own clips](playing-music.md#albums-own-clips): they loop in place of the cover. On at first; greyed while moving covers are off.

#### Explicit content

See [hiding explicit content](playing-music.md#hiding-explicit-content).

- **[Prefer clean versions](playing-music.md#versions-of-an-album)**: an album that comes explicit and clean shows its clean version, and opens on it.
- **[Hide explicit content](playing-music.md#hiding-explicit-content)**: the songs, albums and videos marked explicit don't show where the services list music, and never play or download; Prefer clean versions stays on meanwhile.

#### Equalizer

- **Sound effects**, at the head of the group, turns the equalizer, the reverb, the echo, crossfeed and stereo width off at once, keeping their settings.
- The **Equalizer** switch.
- A **Preset**: 23 built-in presets, then yours.
  - **Save as…** beside it.
  - **Rename…**, **Delete**, **Export…**, **Export all…** and **Import…** under it.
- The preamp.
- The ten bands, which go from −12 to +12 dB.
- **Simple mode**: Bass, Mid and Treble in place of the bands.
- **Auto headroom**, on at first, sets the preamp, which goes from −30 to +12 dB.
- **[Headphones](playing-music.md#headphones)**: to correct the sound after the bands; None at first.
  - **Choose…** an AutoEq profile of your model.
  - **Import file…** a ParametricEQ.txt.

Balance, Mono, Crossfeed and Stereo width are in Sound, above.
See [the equalizer](playing-music.md#the-equalizer).

#### Reverb

See [reverb and echo](playing-music.md#reverb-and-echo).

- **Reverb**, off at first.
  - A **Room**: Small room, Hall, the default, Plate or Large space, each telling how it sounds.
  - **Mix**, from 0 to 100%, 25% at first.

#### Echo

See [reverb and echo](playing-music.md#reverb-and-echo).

- **Echo**, off at first.
  - A **Preset**: Slapback, the default, Quarter note or Long tail.
  - **Time**, from 20 to 2,000 ms.
  - **Feedback**, from 0 to 90%.
  - **Mix**, from 0 to 100%.

Moving a slider makes the preset Custom.

#### Volume

See [the volume](playing-music.md#even-loudness-volume-levelling-and-the-volume).

- **Volume curve**: Natural, even steps of loudness, or Linear, where the level grows evenly along the slider.
- **Pause at volume 0**, off at first: pauses the music as you turn the volume down to 0, and plays on from there as you turn it up. On computers: a phone's, a tablet's or a TV's own buttons set its volume.

#### Lyrics

See [translating lyrics](lyrics.md#translate).

- **Translate lyrics to**: the language the translate switch beside the lyrics shows them in, among 109.
- **[Translate with](lyrics.md#translate)**, once a [plugin](plugins.md#lyrics-translators) adds a translator: Unison, the default, or a plugin's.
- **[Lyrics sources](lyrics.md#choose-and-order-the-sources)**: Better Lyrics, Unison, lrc.red, Spotify, LRCLIB, QQ Music, YouTube Music, YouTube captions and YouTube video & comments, and the sources [plugins](plugins.md#lyrics-sources) add, each with a switch, in the order MixMusic asks them, which dragging a row or Alt+Up and Alt+Down changes.
  - With **reset to default**.
- **Prefer word-by-word lyrics**.
- **[Time lyrics to music videos](lyrics.md#music-videos)**.
- **[Lyrics timing](lyrics.md#timing)**: every song's lyrics earlier or later, 10 s either way on its slider and up to 120 s typed.
- **Caption language**: Original, or one of the languages lyrics translate to.
- [How they look](lyrics.md#how-lyrics-look):
  - **Lyrics size**, from 75% to 250%.
  - **Lyrics typeface** (The style's, MixMusic's faces, your computer's, or Font file…).
  - **Lyrics under the cover**, on phones and tablets only, on at first.
  - **Alignment** (Start, Centre or End).
  - **Line spacing**, from 1× to 4×.
  - **Other lines** (Unchanged, Dim or Blur).
  - **Show duet singers apart**, on at first.
  - **Audio quality badge** in the full-screen lyrics and the floating lyrics, on at first.
- **[Show lyrics in the notification and on the lock screen](desktop.md#on-phones-and-tablets)**, on phones and tablets only (computers have [Show lyrics in media controls](desktop.md#lyrics-in-the-media-controls) in Settings › Desktop): the line sung in place of the title on Android, and of the artist or the title, chosen with **In place of**, on an iPhone or iPad. On at first.
- **[MixMusic's mark](lyrics.md#a-video-of-the-lines)** on the cards and videos of Share lines, on at first.

#### Screen reader

See [what your screen reader says](playing-music.md#what-your-screen-reader-says).

- **Read each new track**, on at first: says the title and the artists of each song as it starts. Only a screen reader hears of it.
- **Read the lyrics as they're sung**, off at first: says each line of the lyrics as it comes.

#### Offline cache

See [the offline cache](library.md#the-offline-cache).

- **Tracks kept**, with **show** and **clear**.
- **Covers kept**, with **clear**.
- The cache's **Size** (off, 512 MB, 1 GB, 4 GB, 16 GB, Unlimited, or Custom).
- Its **Folder** (with **open**, **change**, and **use the default**). A phone, a tablet or a TV keeps the cache in MixMusic's own storage, which no file manager shows, so it has no Folder row, unless the folder can't be reached.
- **Merge with downloads**.
- **Fetch ahead** (the next track to 10 tracks).
- **Fetch ahead on metered connections**.

#### Skip parts of videos

See [skipping parts of videos](playing-music.md#skipping-parts-of-videos).

- **Skip the parts SponsorBlock marks**, off at first.
  - Once on, a box for each kind of part:
    - **Non-music parts**, ticked at first.
    - **Sponsor**, ticked at first.
    - **Self-promotion**, ticked at first.
    - **Reminders to like or subscribe**.
    - **Intro**.
    - **Outro**.
    - **Preview or recap**.
    - **Hook or greeting**.
    - **Filler**.
    - **Highlight**, ticked at first.
  - **Leave marked parts out of exports**, off at first.
  - The **Server**, SponsorBlock's own or the https address of a mirror.

#### Downloads

See [where downloads are](library.md#where-they-are).

- How many tracks are downloaded and how much room they take, with **show**.
- Their **Folder**, with **open** and **change**. A phone, a tablet or a TV has no Folder row, unless the folder can't be reached: it keeps the downloads in MixMusic's own storage.
- **Keep downloads on**: on an Android phone, tablet or TV with an SD card or a USB drive in, this device or the card, each with its free space (see [where downloads are](library.md#where-they-are)).
- **Download on metered connections**.
- **Download songs added later**.
- **Download songs as you like them**.
- **Check downloaded playlists for new songs** (off at first, every 12 hours once on, greyed out while Download songs added later is off).
- **Download quality** (same as streaming, data saver, normal or high; phones and tablets have no high). Songs already downloaded change once you [download them again](library.md#in-another-quality).
- **Export layout** (one folder, by artist, by artist and album, or by playlist).
- **Also write .lrc files**, off at first.
- **Delete once played** (episodes).

#### Music on this computer

See [adding a folder](local-music.md#add-a-folder).

- **Folders**, with **add a folder**, **add a network folder** and **rescan**.
  - Each folder of music, with how many tracks it holds, how many files were skipped and how many folders in it can't be read, and **remove**.
  - Each [network folder](local-music.md#add-a-network-folder), of WebDAV, Nextcloud or SMB, by its server and path, with how many tracks it holds or why it can't be read, **change password** (but an SMB share read as a guest's) and **remove**. Add a network folder opens a form of its address, user name and password, which **add** checks first; for an SMB address, **Sign in as a guest** reads a share of your local network that asks for no password, in their place.
  - Under the folders, each one MixMusic can't watch for changes, as one on a network drive, says why: its changes show after a **rescan**.
  - **Rescan network folders**, every 15 minutes at first, shows once a folder is on a network drive, or a network folder is added: how often MixMusic [reads what changed](local-music.md#add-a-folder) in such folders, every 5, 15 or 60 minutes, or Off, while the network is there.
- **Use my own files when a stream fails**, on at first, plays the one file of this computer that is the same song when a YouTube Music or Spotify stream [fails](local-music.md#when-a-stream-fails).

#### Tools

See [yt-dlp and the JavaScript runtime](how-it-works.md#yt-dlp-and-the-javascript-runtime).

- **yt-dlp**, which MixMusic installs and keeps up to date.
- The **JavaScript runtime** it runs with (found by itself, or Deno, Node.js, Bun or QuickJS).
- **Own yt-dlp**, the path to one of yours.
- **ffmpeg**, which makes [videos of lyrics](lyrics.md#a-video-of-the-lines): MixMusic offers to download it the first time one is made, and here.
- **Own ffmpeg**, the path to one of yours.
- **Spotify Soloist**, [Spotify's own player without a window](how-it-works.md#spotify-soloist), on the computers Spotify has one for: **install Spotify Soloist**, its version and the day it stops working, and **remove**. On phones and tablets, Tools holds this row alone, which says that Spotify has none for them.
- **Soloist API key**, once Soloist is installed: the key it needs, which you make at Spotify, and **remove**.
- **Spotify account**, once Soloist has its key: that a Spotify app signed it in, or the [three steps](spotify-playback.md#in-mixmusic-through-spotify-soloist) that do, once, with **connect**, which starts Soloist and waits for Spotify on your phone or another computer to choose MixMusic, and **cancel**.

#### Network

On phones and tablets only, the **Network** group of [Desktop](#desktop): the proxy, the IP version and DNS over HTTPS. A restore keeps the ones this device has.

### Accounts

The [Private session](accounts.md#private-session), which keeps what you
play and search out of your history and the services, then the
[Music services](accounts.md#music-services) switches, which show
Spotify and YouTube Music or leave them out, then your YouTube Music,
Spotify, Last.fm, ListenBrainz and Libre.fm accounts: signing in and out, adding another Google account, the YouTube Music account and channel you use, the
[Country](accounts.md#the-country-of-its-content) of YouTube Music's charts and Home, the switch that adds what you
play to your YouTube Music history, and for each scrobbling service the
switch that pauses scrobbling, how many scrobbles wait, and **Send likes as
loves**. On the computers Spotify has Soloist for, **Spotify Soloist** opens
its [guide](spotify-playback.md#in-mixmusic-through-spotify-soloist) with
**set up Spotify Soloist**.
[Accounts](accounts.md) tells each step.

### Plugins

**Installed plugins**: each plugin you have, with what it is, who made it,
a switch that enables it, and a button that removes it. **get plugins**
opens the marketplace, **open plugins folder** opens the folder of your
own, and **reload** finds them again. Plugins that didn't load are listed
with the reason. [Marketplace](marketplace.md) tells more.

Under a plugin that asked to connect to a port of this computer, one row for
each port tells what you answered, can connect or can't, with a button that
takes the answer back: the plugin asks again the next time it connects.
Removing a plugin forgets its answers. They are kept in `pluginPorts` of
`settings.json`, which a backup doesn't restore.

### Desktop

Phones and tablets have no Desktop section, as its rows belong to
computers: **Reset settings** is in About there, and the **Network** group
is at the foot of Playback.

The **On the desktop** group:

- [Close to the tray](desktop.md#close-to-the-tray): closing the window keeps the music playing; quit from the tray icon. Off at first. Only where a tray shows, and **Close to the menu bar** on macOS.
- Media keys: the keyboard's play, next and previous keys control MixMusic. On at first. Windows and Linux: on macOS, they reach MixMusic through Now Playing.
- [Notifications](desktop.md#notifications): tells what starts playing while neither MixMusic's window nor the mini player is in front. On at first.
- [New episodes](podcasts.md#new-episodes): tells of each show you follow that has a new episode. On at first.
- [Mini player shape](desktop.md#its-shapes): the mini player as a **Strip** with no cover, a **Bar** with the cover beside what plays, or a **Card** led by the cover. Bar at first. On an iPad it is in Appearance. Not on a phone: it has no mini player.
- [Video in the mini player](desktop.md#the-video-in-the-mini-player): The mini player's cover plays the picture of music videos, and its **Video** button turns it into a [video window](desktop.md#the-video-window). Needs **Show the video of music videos**. Off at first. On an iPad it is in Appearance. Not on a phone: it has no mini player.
- [Show what plays in the window title](desktop.md#the-window-title): the window's title names the track that plays. On at first.
- [Show what plays on Discord](desktop.md#discord): your Discord profile shows what you listen to. On at first.
  - Under it, **Discord application ID**, to show another application's name. A copy built from the source, with Nix or as Flathub builds it, has no application of MixMusic's, and shows nothing on Discord until you paste [your own](desktop.md#your-own-discord-application).
  - Under it, a preview of your status.
  - Under it, [what it shows](desktop.md#what-your-discord-status-shows): its activity, what comes after it, what the member list shows, its two lines, a large and a small picture with what each says as it is hovered, the time left, two buttons, and whether it stays while paused.
- [Player around the notch](desktop.md#the-player-around-the-notch): the player around a MacBook's notch. On at first, and shown only on Macs with a notch.
- [Floating lyrics](desktop.md#floating-lyrics): the lyrics sung, in a see-through strip above your other windows. Off at first.
  - Under it, while it's on, **Lock**, which lets clicks through it.
  - **Next line**.
  - **Text size**.
  - **Text opacity**.
  - **Backdrop opacity**.
  - **Colour**.
- [Keep on top](desktop.md#keep-the-window-on-top): MixMusic's window stays above your other windows. Off at first. The mini player has its own pin.
- [Tell me about missing fonts](troubleshooting.md): on Linux only, a toast says when the titles, artists, albums or lyrics shown have letters that no installed font draws, and names the package to install. On at first.
- [Now playing for overlays](stream-overlay.md): a server on this computer, on `127.0.0.1` only, that tells what plays to the overlay of a stream: with **Overlay port** and the addresses to copy. Off at first.
- [Programs on this computer](control-api.md): lets a Stream Deck plugin, a macro or a script play, pause, skip, seek, set the volume, shuffle, repeat, and like what plays, over HTTP on the same port, each request with a token kept in `control.json`. Off at first.
  - Under it, **Token**, with **new token** and an example to copy of each of a `curl` and a PowerShell command.
- [Start at login](desktop.md#start-at-login): starts MixMusic, hidden, when you sign in to your computer.
- Settings file: **open** opens `settings.json`, **show in folder** shows it in its folder.
- Reset settings: puts back the settings of a new install, after asking. Your accounts, library and add-ons stay.

[On the desktop](desktop.md) tells what each does.

Phones, tablets and TVs show **New episodes** in a **Notifications** group at the end of Playback instead. Turning it on asks Android or iOS to allow notifications; if they refuse, the switch turns back off. They have no switch for the other notifications: what plays shows in the media notification, and the rest come from rooms, downloads, the tray and global shortcuts, which they don't have or skip.

The **Backups** group: **Back up…** saves your library, settings and
add-ons in a file, and **Restore…** brings a backup back, after a
preview, and restarts MixMusic; **Undo the last restore**, after one,
puts back what it replaced. **Back up automatically**, off at first,
backs up daily, weekly, monthly or each time MixMusic quits, to the
**Folder for backups**, and **Keep** says how many it keeps.
[Back up and restore](data-and-privacy.md#back-up-and-restore) tells
more.

The **Remote control** group: **Allow remote control**, off at first,
lets the other computers with MixMusic on your network find this one,
pair with it by a code it shows, and control it; and the computers
paired, each with **Remove**. [Remote control](remote-control.md) tells
more.

The **Listen with friends** group: **start a room**, or open the room you
host or are in; **Your name in rooms**, what the others see you as, your
computer's name when empty; **Follow the host's volume**, off at
first, which plays a room's tracks at its host's volume; and **Show
chat**, on at first, which shows a room's chat and its reactions on the
room's page.
[Listen with friends](listen-with-friends.md) tells more.

In it too, for friends outside your network: **Join a room…**, which
opens the page that takes an invite link, or a room's address and code;
**Port for rooms**, the TCP port your rooms listen on, picked at random
as your first room opens and kept; and **Address for invites**, empty at
first, which invites carry in place of what your router tells, as an
address on a VPN you both run.
[Friends outside your network](listen-with-friends.md#friends-outside-your-network)
tells more.

The **Windows Firewall** group, on Windows: **Connections from your
network** tells whether other computers and cast devices on your network
can reach MixMusic, for remote control and casting, and why not when they
can't, with **allow** when MixMusic's own rules can let them in, and
**network settings** on a public network.
[Remote control](remote-control.md#firewalls-and-the-local-network) tells
more.

The **Network** group: **Proxy**, **System** at first, which follows
the environment's proxy, or else the system's settings; **No proxy**;
or **Manual**, whose rows come under it: **Address**, with a **Type**
list of HTTP, HTTPS, SOCKS4, SOCKS4a, SOCKS5 and SOCKS5h, **User name**
and **Password**, kept in your system's credential store, **Bypass**,
`<local>` and the private ranges at first, and **Streams connect
directly**, off at first. **Test connection** asks YouTube Music the
way MixMusic's requests go, and says what happened. **IP version**:
Automatic at first, IPv4 only or IPv6 only. **DNS over HTTPS**: Off at
first, Cloudflare, Google, Quad9, AdGuard or Custom, whose address comes
under it; the resolver you choose sees the names MixMusic looks up.
[Proxies](streams.md#proxies) and [DNS over HTTPS](streams.md#dns-over-https) tell more.

The **AI assistants** group: **Let AI assistants control MixMusic**, off
at first, lets the AI assistants of this computer that speak MCP control
MixMusic; on, it shows the command an assistant starts and its
configuration, each with **copy**, and the assistants connected.
[AI assistants](ai-assistants.md) tells more.

### Shortcuts

Every command, by group, with its keys: **From any app** first, the global
shortcuts, then playback, go to, view, add-ons and settings, then the
themes and the plugins' commands. See
[Keyboard shortcuts](#keyboard-shortcuts) below. Phones and tablets list no
**From any app**, nor the mini player, keeping the window on top,
settings.json or the backups, which belong to computers.

### About

#### MixMusic

- The **Version**, with the system and how this copy was [installed](getting-started.md#install).
- Whether a newer version is out, with **what's new** and **install** (or its download, for a copy that can't replace itself; or its page, to download it from, for a version that needs a newer system than the one before it did).
- The folder your [data](data-and-privacy.md#where-mixmusic-keeps-its-data) lives in. A phone, a tablet or a TV leaves it out: it keeps its data where no file manager shows it.
- **source code**, **contribute**, **report a problem** and **open logs folder** (see [Troubleshooting](troubleshooting.md)). A phone, a tablet or a TV has **save the log** in place of open logs folder: it asks where to save `mixmusic.log`.

#### Translation

- Only in a language a machine translated, which no speaker of it has read through yet, or whose file names its translators.
- A machine's translation says so, in the language, with **fix the translation**, which tells how to send fixes on GitHub.
- A language with translators has a **Translators** row naming them (today, Simplified Chinese's), with **fix the translation** where no machine made it.

To be named, a translator adds `"@@x-translators": ["Name"]` after `"@@locale"` in the language's file in `locales/`, as [Contributing](https://github.com/fzn0x/mixmusic/blob/main/CONTRIBUTING.md#adding-or-fixing-a-language) tells. [Look and feel](look-and-feel.md#language) lists the languages.

#### Memory use

- **Record memory use**, for a report of MixMusic taking too much memory: while it's on, MixMusic writes how it uses its memory to `memory.log` in [the logs folder](data-and-privacy.md#the-logs-folder) each minute, and saves a heap profile there once it passes 1 GB. It's off again at the next start. A phone, a tablet or a TV, which can't open the folder, saves `memory.log` with **save the memory log**, there while it records and after, under **Memory log**.
- **save a heap profile** saves one at once; on a phone it then asks where to save it, and **save the memory log** does the same for `memory.log`.

#### Updates

See [how MixMusic updates itself](how-it-works.md#mixmusic-itself).

- **Check for updates**, at start and every few hours.
- **Install updates without asking**, which downloads them in the background for the next launch.

#### Recent playback errors

See [tracks that fail to play](troubleshooting.md#tracks-that-fail-to-play).

- The last 10 tracks that couldn't play since MixMusic started, the latest first, with the time and why.
  - Each with **details**: what was tried.
  - Each with **copy**.

#### Licenses

- The licenses of the code and the typefaces MixMusic includes, each with **show**: see [License](license.md) and [Credits](credits.md).

![Settings › About: the MixMusic group, with the version, MixMusic 0.5.9 · windows amd64 · portable, "This is the newest version" with Check again, where your data lives, its folder covered here, and the Source code, Contribute, Report a problem and Open logs folder buttons; then Updates, with Check for updates on and Install updates without asking off](shots/about.webp)

Without Install updates without asking, a new version asks in a pop-up:
**install** it, **later**, which asks again at the next start, or **skip
this version**. The `.deb`, the `.rpm`, the AppImage and the Flatpak can't
replace their own files, so they offer the new version's download instead.
A build in the Nix store and the AUR package offer none: they update with
your Nix configuration or your system.

The MixMusic group's version row follows the check. It says "Looking for a newer version…", then "This is the newest version" with **check again**, or "MixMusic {version} is out" with when it came out, **check again**, **what's new**, which opens the release page, and **install {version}**. While it installs the button reads "downloading {percent}%". Once it's installed the row says "MixMusic {version} is installed" and "It runs once MixMusic restarts.", with **restart now**; the pop-up has **restart now** too. A check that fails says "Couldn't look for a newer version" and why, as "GitHub limits how often it answers: try again in an hour" or "GitHub didn't answer".

A copy that can't replace itself has a button named for it, as **download the .deb**, **download the .rpm**, **download the AppImage**, **download the Flatpak**, **download the installer**, **download the portable zip**, **download the disk image** or **download the archive**. The button opens the file's address in your browser, and the row says how to install it: for the `.deb`, open it with your software center or run `sudo apt install ./{file}`; for the `.rpm`, `sudo dnf install ./{file}`; for the AppImage, make it executable and use it in place of the old one; for the Flatpak bundle, `flatpak install ./{file}`; for the archive, put the release's `install.sh` beside it and run `sh install.sh`. Each adds that your library and settings stay. Three copies offer no download. A Nix build updates with your Nix configuration: update the flake input or channel MixMusic comes from, then rebuild. The AUR package updates with your system, with your AUR helper, as `yay -Syu`, or with `makepkg -si` in its AUR folder. On the Android TV and Google TV build there is no button, as a TV mostly has no browser: the row shows the file's address and a QR code to scan with a phone, and says to copy the file to the TV and install it with a file manager that installs apps, or with `adb install` from a computer. A button or menu item that can't open a link tells why in a toast. A Flathub build updates through your software center, as GNOME Software or KDE Discover, once Flathub has built it, or with `flatpak update`.

**report a problem** opens a new issue on GitHub with your version,
system, theme and plugins filled in.

## Find a setting by typing

The **search the settings** box, under the sections' names, finds settings
as you type: by their name, their description, their group or their
section, regardless of case, accents or spelling, so "color" finds Accent
colour. Each setting found keeps its control, so you change it right there.

- Each group found has a link to its own section, which shows the group
  there.
- The search is part of the page's location: Back returns to it.
- It finds a shortcut by its keys too, as "ctrl+k", and a theme by its name.
- Whenever you type in the command palette, its last item is **Search the
  settings for** what you typed. The command **Search the settings** opens
  the box; it has no key at first, which Settings › Shortcuts can give it.
- The box doesn't take the keyboard's focus when Settings opens.

## settings.json

MixMusic keeps your settings in `settings.json`, in its
[data folder](data-and-privacy.md#the-data-folder):

| System | settings.json |
|---|---|
| Windows | `%AppData%\MixMusic\settings.json` |
| macOS | `~/Library/Application Support/MixMusic/settings.json` |
| Linux | `~/.config/MixMusic/settings.json` |
| Linux, the Flatpak | `~/.var/app/io.github.fzn0x.mixmusic/config/MixMusic/settings.json` |

Settings › Desktop › Settings file opens it, or shows it in its folder, and
so does **Open the settings file** in the command palette. Settings › About
names the data folder on a computer. You can keep the file with your dotfiles: a
`settings.json` that is a link to another file stays a link.

### Edit it while MixMusic runs

Save the file, and what you changed applies at once, as if you had changed
it in Settings; a toast says "Applied settings.json". MixMusic reads the
file again before it saves to it, so it doesn't write over an edit it
hasn't read: [the settings' part of the architecture](architecture/settings.md)
tells how.

- **A key you take out** goes back to its default, as at a new install.
  Taking out `spotifyClientId` signs you out of Spotify, and plugins you
  add to `enabledPlugins` start without asking.
- **A key MixMusic doesn't know** stays until its next save, which drops
  it, and the toast says so. A value out of its range goes back into it,
  and the toast says that too.
- **Encodings.** Save it as UTF-8. A file with a byte order mark, or in
  UTF-16, as Windows PowerShell 5.1 writes it, reads too.
- **Names that aren't UTF-8.** A folder or a file whose name isn't valid
  UTF-8, as on some Linux drives, is written in base64 after `base64:`, as
  `"base64:L2hvbWUvYWRhL2NhZuk="`, so that it names the same folder when
  MixMusic reads the file again. Every other path is written as it is.

Its keys are short names of the settings, as `theme`, `layout`, `zoom`,
`closeToTray`, `notchPlayer`, `shortcuts` and `globalShortcuts`. Open the
file to see them all, each with its value: MixMusic writes every one.

### When it has a mistake

A file that isn't valid JSON, as one with a comma before a `}`, is told a
moment after you save it: a toast says "settings.json has a mistake" with
the line and the column, as "line 4, column 1: a comma before } has nothing
after it", and a panel at the top of Settings says it too, with **open
settings.json**. Meanwhile:

- MixMusic goes on with the settings it had, and doesn't save to the file
  until it reads again. What you change in Settings is saved once it does.
- If MixMusic quits first, it keeps your text as `settings.json.broken`
  beside it, and saves its settings in its place.
- A file that doesn't read as MixMusic starts is kept the same way, as
  `settings.json.broken`, and MixMusic starts with the settings of a new
  install; a toast says so, with **show**.

## The command palette

<kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> on macOS) opens the
command palette, which lists every command: MixMusic's, a "Theme:" command
for each [theme](look-and-feel.md#themes), and those of your
[plugins](marketplace.md#what-a-plugin-can-do), each with its group and its
keys.

- Type to keep the commands whose name or group holds what you typed.
- <kbd>↑</kbd> and <kbd>↓</kbd> move through the list, and
  <kbd>Enter</kbd> runs the command chosen.
- Once you type, the first item is **Search for** what you typed, which
  [searches](playing-music.md#search) YouTube Music and Spotify, and the
  last is **Search the settings for** it. For a link of YouTube, YouTube
  Music or Spotify, the first is **Open link**, which
  [opens what it names](playing-music.md#open-a-link).
- **Go to the last message** puts the keyboard's focus on the button of the
  newest message at the window's foot, as **undo** after you take a song out
  of the queue. The message stays while its button has the focus, and
  <kbd>Enter</kbd> presses it. A message with a button shows for 8 seconds,
  or 20 while a screen reader runs: give the command keys of your own in
  [Settings › Shortcuts](#change-a-shortcut), to get there in time.

![The command palette over the marketplace: "Type a command or a search", and the playback commands, Play or pause first, each with its group and its keys, as Space, Ctrl+→ and Ctrl+←](shots/palette.webp)

## Refresh a page

**Refresh this page** asks the services again for what the page shows,
without restarting MixMusic: press <kbd>F5</kbd> (<kbd>⇧</kbd>
<kbd>⌘</kbd> <kbd>R</kbd> on macOS), or the refresh button after the back
and forward arrows. It's in the command palette and macOS's View menu too.

- The page keeps showing what it has until the answers come, with a spinner
  in the button meanwhile. If the refresh fails, as offline, the page keeps
  what it showed, and a toast says why.
- Home, searches, albums, artists, playlists, Explore, your Spotify and
  YouTube Music libraries, the lyrics, the marketplace and Settings' checks
  refresh. Plugins' pages and widgets render again.
- A playlist, an album or a mix you downloaded downloads the
  [songs added to it since](library.md#songs-added-later), as you refresh
  it.
- The button is dimmed on pages that always show what is current, as your
  liked songs and the stats.
- <kbd>Ctrl</kbd> <kbd>R</kbd> (<kbd>⌘</kbd> <kbd>R</kbd>) stays Repeat.

### Pull to refresh

Pull a page down past its top to refresh it: with two fingers on a
touchpad, a finger on a touchscreen, or the mouse wheel turned up three
notches or more while the page is at its top. A strip above the page grows
as you pull and says when letting go refreshes.

Scrolling that carries the page up to its top never pulls, a fling's
momentum included, and neither does scrolling sideways, Shift and the
wheel over a shelf, or scrolling the lyrics on the now playing page. Pages
whose refresh button is dimmed don't pull. While your system asks for less
motion, the strip opens and closes at once.

On phones and tablets, a finger pulls the page as other apps there do:
the system's own indicator spins until the page has refreshed.

## Keyboard shortcuts

These are the keys of a new install. <kbd>Ctrl</kbd> on Windows and Linux
is <kbd>⌘</kbd> on macOS, and <kbd>Alt</kbd> is <kbd>⌥</kbd> there. Shortcuts of
a single key, as <kbd>Space</kbd>, <kbd>M</kbd> and the arrows, work
while you're not typing in a text field. Where a command has more than one,
Settings › Shortcuts shows them all, and the command palette the first. Where
your keyboard types <kbd>/</kbd> with <kbd>Shift</kbd>, as a German one does,
search with <kbd>Ctrl</kbd> <kbd>F</kbd>, or give Search other keys. The ID is
the command's name in `settings.json`.

### Playback

| Command | Windows and Linux | macOS | ID |
|---|---|---|---|
| Play or pause | <kbd>Space</kbd>, also <kbd>K</kbd> | <kbd>Space</kbd>, also <kbd>K</kbd> | `player.toggle` |
| Next track | <kbd>Ctrl</kbd> <kbd>→</kbd>, also <kbd>Shift</kbd> <kbd>N</kbd> | <kbd>⌘</kbd> <kbd>→</kbd>, also <kbd>⇧</kbd> <kbd>N</kbd> | `player.next` |
| Previous track | <kbd>Ctrl</kbd> <kbd>←</kbd> | <kbd>⌘</kbd> <kbd>←</kbd> | `player.previous` |
| Forward 10 seconds, or an episode's Skip forward | <kbd>→</kbd>, also <kbd>L</kbd> | <kbd>→</kbd>, also <kbd>L</kbd> | `player.forward` |
| Back 10 seconds, or an episode's Skip back | <kbd>←</kbd>, also <kbd>J</kbd> | <kbd>←</kbd>, also <kbd>J</kbd> | `player.back` |
| Volume up | <kbd>↑</kbd> | <kbd>↑</kbd> | `player.volumeUp` |
| Volume down | <kbd>↓</kbd> | <kbd>↓</kbd> | `player.volumeDown` |
| Mute | <kbd>M</kbd> | <kbd>M</kbd> | `player.mute` |
| Shuffle | <kbd>Ctrl</kbd> <kbd>S</kbd> | <kbd>⌘</kbd> <kbd>S</kbd> | `player.shuffle` |
| Repeat | <kbd>Ctrl</kbd> <kbd>R</kbd> | <kbd>⌘</kbd> <kbd>R</kbd> | `player.repeat` |
| Like what plays | <kbd>Ctrl</kbd> <kbd>L</kbd> | <kbd>⌘</kbd> <kbd>L</kbd> | `player.like` |
| Dislike what plays | <kbd>Ctrl</kbd> <kbd>D</kbd> | <kbd>⌘</kbd> <kbd>D</kbd> | `player.dislike` |
| Speed up | none | none | `player.faster` |
| Slow down | none | none | `player.slower` |
| Normal speed | none | none | `player.normalSpeed` |
| [Pitch](playing-music.md#pitch) up, Pitch down, Normal pitch | none | none | `player.pitchUp`, `player.pitchDown`, `player.normalPitch` |
| [Sound mood](playing-music.md#sound-moods): Off, Slowed + reverb, Nightcore or 8D | none | none | `player.mood.off`, `player.mood.slowed`, `player.mood.nightcore`, `player.mood.8d` |
| Start a radio of what plays | none | none | `player.radio` |
| [Sleep timer](playing-music.md#a-sleep-timer): 5, 10, 15, 30, 45, 60 or 90 minutes | none | none | `player.sleep5` to `player.sleep90` |
| Sleep timer: end of this track | none | none | `player.sleepTrack` |
| Sleep timer: end of the queue | none | none | `player.sleepQueue` |
| Sleep timer: last length | none | none | `player.sleepLast` |
| Sleep timer: cancel | none | none | `player.sleepCancel` |
| [Say what's playing](playing-music.md#what-your-screen-reader-says) | none | none | `player.sayPlaying` |
| [Say this line of the lyrics](playing-music.md#what-your-screen-reader-says) | none | none | `player.sayLine` |
| [Identify a song…](identify.md) | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>I</kbd> | <kbd>⌘</kbd> <kbd>Shift</kbd> <kbd>I</kbd> | `identify.song` |
| [Open music files…](local-music.md#open-files-without-a-folder) | <kbd>Ctrl</kbd> <kbd>O</kbd> | <kbd>⌘</kbd> <kbd>O</kbd> | `player.openFiles` |

### Go to

| Command | Windows and Linux | macOS | ID |
|---|---|---|---|
| Go home | <kbd>Alt</kbd> <kbd>1</kbd> | <kbd>⌥</kbd> <kbd>1</kbd> | `go.home` |
| Library | <kbd>Alt</kbd> <kbd>2</kbd> | <kbd>⌥</kbd> <kbd>2</kbd> | `go.library` |
| Liked songs | <kbd>Alt</kbd> <kbd>3</kbd> | <kbd>⌥</kbd> <kbd>3</kbd> | `go.liked` |
| Now playing | <kbd>Alt</kbd> <kbd>4</kbd> | <kbd>⌥</kbd> <kbd>4</kbd> | `go.nowPlaying` |
| Explore | <kbd>Alt</kbd> <kbd>5</kbd> | <kbd>⌥</kbd> <kbd>5</kbd> | `go.explore` |
| Search | <kbd>Ctrl</kbd> <kbd>F</kbd>, also <kbd>/</kbd> | <kbd>⌘</kbd> <kbd>F</kbd>, also <kbd>/</kbd> | `go.search` |
| Settings | <kbd>Ctrl</kbd> <kbd>,</kbd> | <kbd>⌘</kbd> <kbd>,</kbd> | `go.settings` |
| Downloads | none | none | `go.downloads` |
| On this computer | none | none | `go.computer` |
| Stats | none | none | `go.stats` |
| Marketplace | none | none | `go.marketplace` |
| Search the settings | none | none | `go.settingsSearch` |
| [Next heading](accessibility.md#keys-worth-knowing) | <kbd>H</kbd> | <kbd>H</kbd> | `go.nextHeading` |
| Previous heading | <kbd>Shift</kbd> <kbd>H</kbd> | <kbd>⇧</kbd> <kbd>H</kbd> | `go.previousHeading` |

### View

| Command | Windows and Linux | macOS | ID |
|---|---|---|---|
| Command palette | <kbd>Ctrl</kbd> <kbd>K</kbd> | <kbd>⌘</kbd> <kbd>K</kbd> | `view.palette` |
| Show or hide the queue | <kbd>Ctrl</kbd> <kbd>J</kbd> | <kbd>⌘</kbd> <kbd>J</kbd> | `view.queue` |
| Show or hide the lyrics | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>L</kbd> | <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>L</kbd> | `view.lyrics` |
| Show or hide the [comments](playing-music.md#comments) | none | none | `view.comments` |
| Show or hide the [full-screen lyrics](lyrics.md#full-screen-lyrics) | none | none | `view.lyricsStage` |
| Show or hide the [full-screen player](desktop.md#the-full-screen-player) | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>F</kbd> | <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>F</kbd> | `view.fullPlayer` |
| [Full screen, or leave it](desktop.md#full-screen) | <kbd>F11</kbd> | <kbd>⌃</kbd> <kbd>⌘</kbd> <kbd>F</kbd> | `view.fullScreen` |
| [Find in the lyrics](lyrics.md#find-in-the-lyrics) | none | none | `view.lyricsFind` |
| [Audio quality](playing-music.md#audio-quality) of the song that plays | none | none | `view.audioQuality` |
| Mini player | <kbd>Ctrl</kbd> <kbd>M</kbd> | <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>M</kbd> | `view.mini` |
| [Keep the window on top, or not](desktop.md#keep-the-window-on-top) | none | none | `view.keepOnTop` |
| Show or hide [floating lyrics](desktop.md#floating-lyrics) | none | none | `view.floatingLyrics` |
| Lock or unlock [floating lyrics](desktop.md#floating-lyrics) | none | none | `view.floatingLyricsLock` |
| Collapse or expand the sidebar | <kbd>Ctrl</kbd> <kbd>B</kbd> | <kbd>⌘</kbd> <kbd>B</kbd> | `view.sidebar` |
| Refresh this page | <kbd>F5</kbd> | <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>R</kbd> | `view.refresh` |
| Zoom in | <kbd>Ctrl</kbd> <kbd>=</kbd>, also <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>=</kbd> and <kbd>Ctrl</kbd> with the keypad's <kbd>+</kbd> | <kbd>⌘</kbd> <kbd>=</kbd>, also <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>=</kbd> and <kbd>⌘</kbd> with the keypad's <kbd>+</kbd> | `view.zoomIn` |
| Zoom out | <kbd>Ctrl</kbd> <kbd>-</kbd> | <kbd>⌘</kbd> <kbd>-</kbd> | `view.zoomOut` |
| Reset zoom | <kbd>Ctrl</kbd> <kbd>0</kbd> | <kbd>⌘</kbd> <kbd>0</kbd> | `view.zoomReset` |
| Show or hide the video of music videos | none | none | `view.video` |
| Show or hide [moving covers](playing-music.md#moving-covers) | none | none | `view.movingCovers` |
| Go to the last message | none | none | `view.lastMessage` |

### Add-ons and settings

| Command | Windows and Linux | macOS | ID |
|---|---|---|---|
| Reload add-ons | none | none | `addons.reload` |
| Open the settings file | none | none | `settings.openFile` |
| [Switch YouTube Music account](accounts.md#several-google-accounts-and-brand-channels), while signed in | none | none | `accounts.switchYouTube` |
| Back up MixMusic | none | none | `backup.now` |
| Restore a backup | none | none | `backup.restore` |
| Undo the last restore, after one | none | none | `backup.undo` |
| Theme: *name*, one for each theme | none | none | `theme.<theme id>` |
| Lyrics style: *name*, one for each [style of the full-screen lyrics](lyrics.md#full-screen-lyrics) | none | none | `lyrics.style.<style id>`, `lyrics.style.theme:<theme id>` for a theme's |

Plugins' commands follow, with the keys their plugin gives them, if any.

### Arrows, Space and the other keys

- <kbd>←</kbd> and <kbd>→</kbd> go back and forward 10 seconds, or by an
  episode's [skips](podcasts.md#skip-back-and-forward) while one plays, and
  <kbd>↑</kbd> and <kbd>↓</kbd> turn the volume up and down. The search
  box keeps the arrows for its cursor, and sliders, lists and the stats
  page's chart keep them while they have the keyboard's focus. So do the
  filters over a page and the choices of a setting, as its themes, once
  <kbd>Tab</kbd> reached them: the arrows move among them, and
  <kbd>Space</kbd> or <kbd>Enter</kbd> chooses. The arrows go through the
  lines of the lyrics too: see [By keyboard](lyrics.md#by-keyboard).
- The arrows don't scroll a page: the mouse wheel, <kbd>Page Up</kbd> and
  <kbd>Page Down</kbd>, and <kbd>Home</kbd> and <kbd>End</kbd> do.
- A list of songs or episodes, and Up next, is one stop of <kbd>Tab</kbd>,
  which comes back to the row it left. In it, <kbd>↑</kbd> and <kbd>↓</kbd>
  go from row to row, <kbd>Page Up</kbd> and <kbd>Page Down</kbd> by what
  shows, and <kbd>Home</kbd> and <kbd>End</kbd> to the first and the last.
  <kbd>Enter</kbd> plays the row, the menu key or <kbd>Shift</kbd>
  <kbd>F10</kbd> opens its menu, and <kbd>→</kbd> goes on to its artists, its
  album and its buttons, with <kbd>←</kbd> to go back.
  The focus stays with its track as others come and go around it. A TV's
  remote goes through a list the same way, and leaves it past its ends.
- In a mix and in Up next, <kbd>Alt</kbd> <kbd>↑</kbd> and <kbd>Alt</kbd>
  <kbd>↓</kbd> move the track that has the focus a place up or down: see
  [Mixes](library.md#mixes) and
  [The queue and Up next](playing-music.md#the-queue-and-up-next).
- While the focus is on a song's or an episode's row, <kbd>Shift</kbd> <kbd>Enter</kbd> adds it to the queue and
  <kbd>Alt</kbd> <kbd>Enter</kbd> plays it next: see
  [The queue and Up next](playing-music.md#the-queue-and-up-next).
- After you click a button, a tile or a switch, <kbd>Space</kbd> still plays
  or pauses. A control you reach with <kbd>Tab</kbd> takes <kbd>Space</kbd>
  and <kbd>Enter</kbd> itself.
- The [mini player](desktop.md#the-mini-player) takes no shortcuts but the
  zoom's, <kbd>Escape</kbd>, which closes its panel, and the keys that move a
  track of its queue.
- Keys that work from any app are the global shortcuts: see
  [Global shortcuts](desktop.md#global-shortcuts).

### Change a shortcut

In Settings › Shortcuts, each command's row shows its keys, or "none".

1. Choose **change** on the row (or **set**, when it has none).
2. Press the keys. <kbd>Escape</kbd> cancels, and <kbd>Backspace</kbd>
   removes the shortcut.

Keys of your own take the place of all the keys a command had. A command that
had those keys gives them up, and a toast says it has no shortcut now. One of
the keys after its first goes alone: <kbd>K</kbd> given to another command
leaves Play or pause its <kbd>Space</kbd>. **reset**, on a row you changed,
gives the command its own keys back, from the command you gave them to;
**reset all**, at the top of the page, puts back every shortcut and removes
every global shortcut.

In `settings.json`, `shortcuts` holds the keys you changed, by the
command's ID, written as `"Mod+Shift+M"`: `Mod` is <kbd>Ctrl</kbd>, or
<kbd>⌘</kbd> on macOS, the other modifiers are `Ctrl`, `Alt`, `Shift` and
`Meta`, and keys have names such as `K`, `5`, `F5`, `Space`, `Enter`,
`ArrowLeft` and `PageDown`. An empty value, `""`, takes a command's
shortcut away. `globalShortcuts` holds the global shortcuts the same way.

```json
"shortcuts": { "player.mute": "Mod+Shift+M", "view.mini": "" },
"globalShortcuts": { "player.toggle": "Mod+Alt+P" }
```
