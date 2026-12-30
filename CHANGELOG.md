# Changelog

All notable changes to MixMusic are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.5.17] - 2026-12-30

MixMusic works by ear and by keyboard on every system: screen readers read
songs, buttons, sliders, errors and the lyrics as they are, and move through
long pages and lists (#1602, #1665, #1666, #1820). You choose the audio
quality for Wi-Fi, for mobile data and for downloads, and a badge tells what
plays (#1604, #1607, #1618). Song or Video goes from a song to its music
video and back (#1836), Track info shows who made a song (#1815), and songs
on your own music server cast to other devices (#1819). Every theme has a
high contrast form (#1615), and text follows the system's size (#1614).

### Added

- A track of the queue moves without dragging it: with Alt+Up and Alt+Down
  (Option on macOS), in the mini player's queue too, and with Move up, Move
  down and Move to the top in its menu. A track of a mix, or of a playlist you
  can put in order, has them in its menu too, on phones and TVs as well.
  Screen readers hear its new place (#1599).
- In a long mix, the page scrolls with a track that Alt+Up or Alt+Down moves
  (#1599).
- Screen readers can jump through a page by its headings: its title, its
  sections, Home's shelves, the side panel and the dialogs. On Windows and
  Macs they also go straight to the sidebar, the search, the page, the panel
  or the player bar (#1600).
- Settings › Playback has a new group, Audio quality: Streaming chooses
  between Data saver, Normal and High, each with its kbit/s, and the row
  under it can choose another for a metered connection, or for mobile
  data on phones and tablets, where it takes the place of the switch Data
  saver on mobile data. High is YouTube Music Premium's audio, on
  computers: a line says when it waits for Play audio as your account, or
  for you to sign in. In Normal, Every track of that setting asks as your
  account only when YouTube asks to sign in. Data saver plays tracks in
  stereo with 5.1 surround on too, as a surround mix takes 384 kbit/s
  (#1604).
- The now playing page, and a phone's now playing sheet, show the quality
  of the song that plays in a small badge, such as Opus or Lossless.
  Clicking it opens a sheet, Audio quality, that tells the format, the
  bitrate, the sample rate and where the sound comes from, the output
  device and what changes the sound on its way, and lets you choose
  another quality for the connection you're on. Audio quality in the
  command palette opens it too, and the player bar can show the badge:
  turn it on in Settings › Appearance › Player bar and sidebar (#1607).
- The badge of the song's quality, such as Opus or Lossless, opens the
  Audio quality sheet from the full-screen lyrics too, where it only
  showed before, and is in the toolbar of the floating lyrics now, which
  opens the sheet in the main window. Audio quality badge, in Settings ›
  Playback › Lyrics, hides it in both (#1608).
- For screen readers: Say what's playing and Say this line of the lyrics, in
  the command palette and Settings › Shortcuts, as global shortcuts too. In
  Settings › Playback, Read each new track, on at first, and Read the
  lyrics as they're sung, off at first (#1612).
- The lyrics by keyboard and screen reader: Tab reaches them, the arrows go from
  line to line, Enter plays from the line, and Backspace goes back to the line
  sung now, which screen readers point out. While you read, they don't scroll
  away (#1613).
- Every theme and layout has a high contrast form, the Glass layout and the
  full-screen lyrics too: solid colours, borders 2 pixels wide, a wide ring
  around what has the focus, text at 7:1 or more, and nothing behind the
  words. It shows while the system asks for more contrast, or as High
  contrast in Settings › Appearance › Theme says (#1615).
- With a screen reader or the keyboard, a tile now offers to open it and to
  play it, and on phones and tablets a More button for its menu while a
  screen reader runs. Go to the last message, a command with a key of your
  choice, puts the focus on a message's button, such as undo, and those
  messages stay longer while a screen reader runs (#1616).
- Download quality, in Settings › Playback › Downloads, has every quality
  streaming has: Same as streaming, Data saver, Normal and High, each with
  its kbit/s. A song already downloaded comes again in the one you choose:
  Download again, in its menu, or a link in Library › Downloads for all of
  them, which tells how many songs and about how much space first. Each song
  plays from the copy it has until the new one is whole, and keeps it if the
  download fails. The downloads' list and Track info say each song's quality
  (#1618).
- Music videos and your music server take a quality of their own on mobile
  data, or on a metered connection on a computer: Video quality on mobile
  data, 720p, 480p, 360p or Smallest, under Settings › Playback › Music
  videos, and Server quality on mobile data, 320, 192 or 128 kbit/s, under
  Settings › Accounts › Music server. At first each stays the same as
  elsewhere. A height chosen there plays with Data saver on too. With a quality
  chosen for the server, its songs that the offline cache keeps play from
  there, at whatever quality they were kept (#1620).
- An accessibility page in the docs: what a person has tried on each system,
  the first steps by ear, the keys worth knowing, and how to report a barrier.
  The README and the website link to it (#1621).
- YouTube Music in AAC instead of Opus, if you like: Format, in Settings ›
  Playback › Audio quality, chooses it for what streams and downloads. AAC is
  at 44.1 kHz for most songs, for a DAC of that rate in Exclusive mode. A song
  without AAC plays in Opus, and so does Data saver (#1622).
- Track info tells who made a song: its release date, its label, who
  produced and wrote it, and the others the label credits, with a link to
  each artist's page. It lists the artist's upcoming concerts too, where
  YouTube has any, with links to the tickets (#1815).
- Songs on your own music server, Jellyfin, Navidrome or another Subsonic
  server, cast to Google Cast devices, DLNA renderers and FCast receivers,
  with their cover, and queue there one after another. A device that can't
  play a file gets an MP3 your server makes. The device never learns your
  server's address or your sign-in (#1819).
- The headings' levels tell screen readers what is under what: the song that
  plays is the main heading, alone, then come the titles of pages, panels and
  dialogs, their sections, and the parts of those (#1824).
- H goes to the next heading in the window, and Shift+H to the one before: on a
  computer, the song that plays, then the page's title and sections, then the
  side panel's. A screen reader reads each as the focus reaches it, and Tab goes
  on from there. YouTube's keys work too, / to search, K to play or pause,
  Shift+N for the next track, and L and J to go forward and back. Settings ›
  Shortcuts shows them all, and changes them (#1825).
- Song or Video: a switch on the now playing page, in the full-screen player
  and in a phone's now playing sheet goes from a song to its official music
  video and back, from where you are (#1836).

### Changed

- With a screen reader, a list of songs has a name, and its buttons are
  named with the song. On a phone, a tablet or a TV, each song is read once:
  its title, artists and length, whether it plays or is paused, is liked or
  is downloaded, and its place in the list. Up next, search, podcasts and
  downloads read the same way (#1602).
- With the keyboard, a list of songs is one stop of Tab, however long it is.
  Up and Down go from song to song, Page Up and Page Down by what shows, and
  Home and End to the first and the last. Enter plays the song, the menu key
  or Shift+F10 opens its menu, and Right goes on to its buttons. A TV's
  remote goes through a list the same way. Episodes, Up next and the mini
  player's queue do too (#1603).
- Choosing a better quality under Streaming is heard on the songs the offline
  cache keeps, too: each plays in it, and that audio takes the place of the
  copy kept before. Until now, a song kept at data saver stayed so for as
  long as it was kept. Offline, on mobile data, on a metered connection or on
  a cast device the copy plays, a lower quality leaves the copies as they are,
  and a song still counts once in the cache's size (#1606).
- The marketplace takes a theme only if its words read: the registry's
  check measures the contrast of its colours, and names the nearest colour
  that reads for each that falls short (#1609).
- The website's home page shows what came with the latest releases: a choice
  of audio quality, the Glass layout, song credits, MixMusic by ear and by
  keyboard, floating lyrics, Listen with friends, phones and TVs, and Private
  session. The best of the older tiles moved to its Features, and "See every
  feature" stands at the top of both parts. The Glass layout and the Glass
  Dark theme are among the looks to try, and its facts are current, in all
  ten languages (#1610). The features page lists what came up to 0.5.17.
- Text starts at the text size set for your phone or computer, and follows it.
  Settings › Appearance › Text size goes on top, and up to 200% now. With large
  text, rows and buttons grow, titles go on over a second line, and what no
  longer fits side by side goes one under another. macOS has no text size of
  its own (#1614).
- Choosing another audio quality, or AAC, changes the song that plays too, on
  YouTube Music: it plays on while that is found, then goes on in it from
  where it is. Until now, a choice started with the next song. A song plays on
  as it is when it's downloaded, when the offline cache keeps it in a quality
  as good, or while guests listen in your room. One that can't be found in the
  quality you chose does too, as a notice tells (#1619).
- On phones and tablets, the music's notification and the lock screen show
  the line of the lyrics being sung, without turning it on first. On Android
  it shows in place of the title, and headphones, cars and scrobbler apps
  still get the song's title and artist, not the line: so **In place of**,
  which chose one of the two for the line, is gone there. Songs whose lyrics
  ask for a linked credit, which a notification can't show, get the line from
  another source that has it.
  Settings › Playback › Lyrics turns it off (#1814).
- With a screen reader on a computer, each song in a list is a button named
  by its title and artists alone, so going down a long list is quick. What
  matters comes after: that it plays or is paused, why it doesn't play, and
  its place in the list. An episode tells its day and what is left of it.
  Enter plays it, and Right goes on to its artists, its heart and its menu.
  The length, the download and the service are in the song's row, one step
  out of the button. Up next and the mini player's queue, whose songs have
  the menu key alone, search, downloads and podcasts read the same way
  (#1821).
- With a screen reader on a computer, the seek bar tells its place as you
  come to it and as you move it, and no longer each second. Mute is a button
  that is on or off, and is named Mute both ways. Each new song's title and
  artists are read as it starts: Read each new track, in Settings › Playback
  › Screen reader, turns that off (#1822).
- While a screen reader runs on a computer, Enter in the search box goes on
  to the first song found, as the results come, or to the first album or
  artist when no song matches. The arrows go on from there, and Enter plays
  the song. When nothing matches, the screen reader says so, and the focus
  stays in the box. Without a screen reader, nothing changes (#1823).
- A search for albums, artists or playlists that finds none says so, where
  the page was empty (#1823).
- An official music video of YouTube Music plays as its song, in the song's
  own audio, with its title and cover. Choose Video, or turn on "Show the
  video of music videos", to hear and see the video itself (#1836).
- The website's download buttons take the file itself, not a page of 49
  files: on Android, the one that works on every phone. The files for one
  chip, for Arm and for a TV are linked beside it (#1841).
- On Android, Settings › Accounts › Last.fm tells of the way that needs no
  API key and no Last.fm Pro: an app that scrobbles what the device plays
  (#1842).
- The app's Go files are in a folder of their own, `client/`. To build
  MixMusic with Go alone, name the folder and the program:
  `go build -o mixmusic ./client`, or `-o mixmusic.exe` on Windows. The
  downloads and `bun run build` stay as they were (#1850).
- The packages, the software centers and the Android store listing tell what
  MixMusic is today: your own music, podcasts and radio beside Spotify and
  YouTube Music, a choice of audio quality, casting, five layouts and 15
  themes, and high contrast.

### Fixed

- In a dialog that fits the window, Tab goes from one button or field to the
  next. It also stopped on the dialog's text, which has nothing to press and
  no name for a screen reader to read. A dialog that opens with nothing
  chosen, as Manage tags, now reads by its title (#1596).
- Screen readers read whether a button is on: shuffle, repeat, like, the
  queue, lyrics and comments panels, 5.1 surround, floating lyrics, and the
  same in the mini player, the now playing sheet, the full-screen player,
  the full-screen lyrics and the page of another computer. For most, only
  the colour told. Such a button has a dot at its foot while it is on, and
  a like is a filled heart as before (#1597).
- The Floating lyrics button of the lyrics panel shows whether they are on as
  soon as you click it. It waited for the next song (#1597).
- Screen readers read the choices of Settings, the themes and the albums a
  song can move to as radio buttons, with which is chosen and what each does;
  the filters over a page as tabs, on computers; the sidebar's current page;
  and what is written under a switch. Only their look told (#1598).
- On computers, the choices of a setting, the filters over a page, and the
  tabs at the foot of a narrow window are each one stop of Tab, where the
  arrows move and Space or Enter chooses (#1598).
- Screen readers read each slider in words: "1:20 of 3:45" for the seek bar,
  "60%" for the volume, and what each slider of the settings shows beside
  it. On computers they read bare numbers, as 80 or 0.6. A phone's player
  bar reads the song that plays, and that a press opens it (#1601).
- In the light themes, the page titles not chosen, such as mixes and
  artists in the Library of the Tiles layout, are dark enough to read, and
  so are Sakura's muted text and Mochi's errors. The counts beside those
  titles read in every theme. Some colours of Sakura, Mochi, Anime, Daylight
  and Aurora changed a little for it (#1609).
- The words in the website's pictures of AI assistants and Your year can
  be read in the light theme, where they were dark on black (#1610).
- Screen readers read out why a page, a panel or a dialog failed, as it
  shows (#1611).
- In the command palette, screen readers read the command the arrows reach,
  with its shortcut, and how many commands were found as you type (#1611).
- The page that controls a computer from a phone's browser no longer loses
  your place in the queue as music plays, with a screen reader or the
  keyboard. Its buttons name their track, as "Move Late Nights up", quick
  presses of them each count, and its seek slider says "1:20 of 3:45"
  (#1617).
- An A-B loop goes on as you turn 5.1 surround on or off, change the audio
  track, or as the song's stream breaks off and loads again at once. The loop
  stopped until now, while the seek bar still showed it (#1619).
- A song that ended, with nothing after it, no longer starts by itself as you
  turn 5.1 surround on or off, or change the audio track. Nor does one that
  Android paused, as when you unplug a USB DAC (#1619).
- A song cast to a speaker or a TV no longer gets parts of two files, which
  could play noise, skip or stop, once its quality changes or its download
  finishes as it plays: it goes on in the one it started with. Nor does it
  get stuck when you cast it again after such a change (#1662).
- On phones, tablets and TVs, a screen reader says why a song wasn't
  identified, as it does on computers (#1664).
- With TalkBack on Android, swiping goes through a whole page, list, dialog,
  shelf or select: it scrolls as you get near what's out of view, where a
  swipe past the last song on the screen went on to the player bar.
  TalkBack's own gestures to scroll work too, each line of the lyrics is
  read once, and on phones, tablets and TVs a song tells its place in the
  list, as "3 of 40" (#1665).
- With VoiceOver on an iPhone or an iPad, swiping goes through a whole page,
  list, dialog or shelf: it scrolls along, where VoiceOver read songs out of
  sight, behind the player bar and the tabs. A swipe with three fingers
  scrolls too, and VoiceOver goes on from there. On iOS 18 and later a touch
  reads the song, button or tab under the finger, where it read only the
  page's name (#1666).
- On iPhones and iPads, VoiceOver says when a switch or a check box is
  off, and whether a table or a list on Stats, or on an iPad a folder in
  the sidebar, is open or closed (#1667).
- On iPhones and iPads, a song that plays no longer gives VoiceOver the
  whole screen again four times a second, at which it could lose its place.
  The seek bar tells where the song is every ten seconds, and at once as
  you seek or pause, or as another song plays, and a sleep timer tells its
  minutes (#1668).
- On Windows, screen readers say what a control is in the language of
  MixMusic, as a switch, a heading, a dialog or a menu button, and no
  longer in English (#1669).
- The fonts MixMusic comes with no longer take a megabyte of memory, as a
  second copy (#1705).
- A song takes about 5 MB as it loads, not up to 20: MixMusic copied what
  had come of it over and over as more came (#1705).
- With an Audio language set, a DLNA renderer that goes on to the next song
  plays on. A song with no track in the language, or with one of a region
  of it, no longer starts over (#1747).
- A DLNA renderer that couldn't fetch the next song gets it again, or the
  song after it plays. It stayed silent, and MixMusic showed the song
  playing (#1747).
- An update of the macOS app, or of the Linux archive, downloads only what
  changed since the release before, as it does on Windows. Since 0.5.15 it
  took the whole app each time (#1759).
- Spotify's songs, and those of an imported playlist, are looked for on
  YouTube Music in the country you connect from. A phone or computer whose
  region is another country, as the United States', was told of no matching
  recording for songs that aren't offered there, though they play where you
  are, or got another recording of them: Find another YouTube Music match in
  the track's menu looks again (#1760).
- A playlist or chart that leaves out songs says which setting hides them, as
  "96 hidden by “Hide music videos” in Settings". It called them all explicit
  songs, also those hidden as music videos, as made with AI or as a blocked
  artist's (#1761).
- Android: MixMusic no longer runs on for hours after you swipe it away while
  music plays and pause it later. It ends after about ten minutes, unless you
  play on or open it, or Android froze it, which uses no battery. In the
  background it no longer looks for cast devices, computers and rooms either
  (#1776).
- On phones and tablets, a message at the foot of the screen, as when the
  sleep timer starts, shows above the system's navigation bar and the
  keyboard. The bar covered it on phones with three buttons (#1781).
- Phones and tablets: a song's row you swipe aside rests where you leave it.
  It no longer springs back as you let go, and swiping an open row back
  closes it, where it could jump to the buttons of its other side (#1782).
- Android: music videos and the clips of moving covers show their picture on
  the now playing page. The cover stayed before (#1784).
- On a Mac, an app you build yourself with `bun run build` installs new
  versions again. It found and downloaded them, then refused them, as they are
  signed for the app that runs on both chips (#1805).
- A new version that needs a newer system than yours did, and so can't
  install itself, says so in Settings › About and opens its page for you to
  download it. MixMusic showed "install" and then "404 Not Found", as
  0.5.14 does on macOS and Linux: there, download the new version from its
  page once (#1810).
- Phones, tablets and TVs play songs 3.9 dB louder, as loud as MixMusic can,
  and the device's buttons turn them down. MixMusic's own volume started a
  little below full there too, where a phone has no slider to turn it up;
  one that restored a computer's backup was as quiet as the computer
  (#1811).
- Even loudness says what turning it off does, playing every song at its
  original volume, and a search of the settings for "normalization" finds
  it (#1811).
- A music video's lyrics move to where its song starts in the video even
  when they were first looked up while MixMusic was still timing them, or
  when it couldn't time them at first: they were kept with the song's times,
  and showed so on every later play (#1814).
- On phones, Now playing and the bar above it look like one screen: the page
  behind showed, dimmed, at the round corners between them. The bar says Now
  playing meanwhile, and its back arrow closes it, rather than leave the page
  under it (#1816).
- On phones, the keyboard stays open while you search a playlist, the liked
  songs or another list: it closed after each letter. How many songs match
  shows whole, on the next line where the screen has no room beside (#1817).
- The search box keeps what you typed as you choose an artist, an album, a
  playlist or a song it suggests, or a link's: it held the item's ID, as
  "artist:yt:UC…". A song of Your library chosen there plays, rather than
  search for its ID. A link to a search, and Search in Identify a song, put
  their words in the box too (#1818).
- The seek bar keeps the keyboard's focus as the next song plays: it lost it
  while that loaded (#1822).
- A plugin's shortcut works as soon as the plugin runs, where it waited for the
  next song, pause or setting (#1825).
- A YouTube Music album plays its songs. Some albums played the songs' music
  videos instead, so that a song lasted longer than its row said, and could
  sound different. An album you downloaded with those keeps them: remove the
  album's download and download it again for the songs (#1833).
- The switch between Song and Video stays where you put it while MixMusic
  looks for the other recording. Its other side, the command that shows or
  hides the videos, and the setting call that off. A video that the settings
  hide no longer turns the setting on (#1836).
- ListenBrainz refuses the listens of an account whose email address isn't
  verified. MixMusic took that for a bad token and asked for a new one,
  which changed nothing. It now says what is missing and where to verify
  it, keeps your listens, and sends them once you choose try again. It
  tells a paused account the same way (#1840).
- A song finds its official music video on YouTube Music though the video
  is longer by its scenes, as many are, where MixMusic said there was none
  (#1855).
- Song, in the switch between Song and Video, gives the song its cover back
  with "Show the music video of songs" on too, where the picture of the
  video stayed, and so does the command "Show or hide the video of music
  videos". A phone's now playing sheet has the button that shows or hides
  the picture, as the page and the full-screen player do (#1856).
- On a narrow phone, the now playing page while you search the lyrics, and
  the sleep timer's times by day of the week, no longer run past the screen's
  edge. Nor does "Save the memory log", in Settings › About on a phone or a
  small tablet, while memory use is recorded (#1857).
- On Linux, a music video fills its frame in the full-screen player when
  you choose Video there after it showed on the now playing page, rather
  than staying small in a corner (#1859). So it does when you scroll it out
  of the page, resize the window and scroll back.
- On a Mac, a music video plays smoothly, in time with its song, where it
  stood still and jumped about once a second (#1864).
- On Linux, a music video plays smoothly with "Speed of songs" at another
  speed than 1, where it jumped once or twice a second (#1864).
- On Android, the window no longer turns grey with a TV's remote or a
  keyboard.
- A keyboard's Tab reaches the tabs at the foot of a phone's window.
- Screen readers read the name of a button once. They read it twice where
  its tip says the same.
- On a Mac, MixMusic opens again after every update. Now and then macOS
  started nothing once the update was in.
- On Windows, bold text in a font that has no bold of its own is no longer
  smudged, and an accent on a letter from another font, as in "(๑･̀ㅂ･́)", no
  longer stands on a dotted circle.
- A title that starts with an Arabic digit or mark but has no Arabic letter,
  as "٩(•‿•)۶", reads from left to right.
- With a finger, a slider stays where it is as a second finger, a call or a
  gesture of the system takes the finger off it. It went to its end, and that
  was saved: the equalizer's to +12 dB, the volume to 0. The seek bar of a
  paused song goes back to where the song is.

## [0.5.16] - 2026-12-26

A Glass layout has clear panes that bend what lies under them
(#1479, #1716), over a cover whose colours flow with the music (#1475). The
full-screen lyrics have a player of their own under a large cover (#1730),
words that light up behind a soft edge (#1476), a Glass style (#1478) and
badges of the song's quality (#1605). Phones get MixMusic from its own
F-Droid repository (#1465), and on Android, music plays on by itself after
the network went for a moment (#1590). A TV's remote no longer gets stuck
(#1739), and the Flatpak no longer crashes with Flatpak 1.16 or newer
(#1726).

### Added

- MixMusic has its own F-Droid repository. Add it from
  [its page](https://mixmusic.functionx.dev/fdroid/), by its address or its
  code, and F-Droid, or another app that reads its repositories, installs
  MixMusic on phones and tablets and offers each release (#1465).
- A Get it on Obtainium badge, in the README, on the website and in the
  docs, adds MixMusic to Obtainium with its settings filled in. Tap Install
  there, and Obtainium picks the APK of your phone's chip, and offers each
  release after it. A second badge, at mixmusic.functionx.dev/beta, has it
  offer each nightly instead (#1466).
- The colours of the cover flow behind the full-screen lyrics while
  music plays, and behind the now playing page with **Moving cover**, a new
  choice of Settings › Appearance › Now playing ground. They fade to a new
  song's over a second and a half, ease to a stop as you pause, and hold
  still while your system asks for less motion or your computer saves its
  battery (#1475).
- A lyrics style, Glass, in Settings › Appearance › Lyrics style: large,
  clear letters in widely spaced lines, where the words to come and the
  other lines stay faint until they are sung, less so while your system
  asks for more contrast. In every style, the next line's words no longer
  blink darker as the song goes on to it (#1478).
- **Glass**, a new layout in Settings › Appearance › Layout: frosted glass
  over the cover's colours, which flow behind every page. Pages run under
  the top bar and a floating player bar, which blur them, and so do menus,
  messages and dialogs. Its Now playing ground starts as **Moving cover**,
  and the one you choose in Glass stays there: another layout goes back to
  its own. It works with every theme, and a new one, **Glass Dark**, is made
  for it (#1479, #1732).
- The moving cover behind the full-screen lyrics and the now playing page can
  follow the beat: it quickens and swells a little on the strong beats of
  what plays. Turn on **The moving cover follows the beat**, under Settings ›
  Appearance › Now playing ground (#1480).
- Right-click a line of the lyrics, or hold a finger on it, to copy that
  line or all of the lyrics: in the lyrics panel, in Now playing, and in
  the full-screen player and lyrics. Lyrics from a source that asks to be
  credited, as Unison does, are copied with their credit (#1482).
- **Lyrics typeface**, in Settings › Playback › Lyrics, sets the lyrics alone
  in a face of MixMusic's, of your computer's or of a font file: in the
  panel, the full-screen lyrics, the mini player and wherever else they show.
  A style keeps its weight and size (#1484).
- Pause at volume 0, in Settings › Playback › Volume and off at first: the
  music pauses as you turn the volume down to 0, and plays on from there as
  you turn it up. Muting doesn't pause it (#1568).
- On Android, each folder in **Settings › Playback › Music on this device**
  has a switch, which leaves it out of your library: turn off Recordings to
  keep calls and voice notes away from your music (#1585).
- On phones and tablets, the search box has an **X** that clears what you
  typed, and leaves the keyboard open (#1588).
- On phones and tablets, **Hide comments** in **Settings › Playback › Music
  videos** leaves the Comments tab out of Now playing (#1589).
- The full-screen lyrics and the full-screen player tell the quality of the
  song in small badges: "Lossless" beside FLAC's name, or Opus's symbol. Rest
  the pointer on them, or tap them on a phone, for the bitrate and the rest
  (#1605, #1731).
- Explore › Charts has a Country list over the charts, so you can switch to
  another country's without opening Settings. It's the setting of Settings
  › Accounts › YouTube Music (#1703).
- The **Glass** layout's player bar, menus, messages and dialogs are clear
  glass: they bend the page along their edges, as a lens does, and light
  catches their rim. On Windows 11 22H2 and later and on macOS, what is
  behind the window shows through the sidebar, blurred: on Windows from the
  next start after you choose the layout (#1716).

### Changed

- Lyrics timed word by word light each word behind a soft edge as it is
  sung. Each letter rises a little as the light reaches it, and a note held
  for more than a second and a half grows and glows while it lasts. While
  your system asks for less motion, the words still fill, and nothing else
  moves; they lit whole before (#1476).
- The full-screen lyrics hold the line sung a third of the way down, so that
  more of what comes shows. As the song goes on, each line moves up on a
  spring of its own, the farther ones a little later, and the lines away from
  the one sung are a little smaller, and fade and blur more the farther they
  lie. While your system asks for less motion, they jump, as before (#1477).
- The full-screen lyrics take less of the processor and the battery: the
  page they cover isn't drawn until they close, with its visualizer, its
  wavy progress bar and its moving ground. The visualizer also rests while
  MixMusic hears nothing, as when Spotify plays on another device (#1481).
- In a window taller than it is wide, as on a portrait monitor or a tablet
  held upright, the full-screen lyrics put the cover, the title and the
  buttons above the lines, which get the whole width (#1483).
- `{quality}` in the Discord status is shorter, as "Opus 130 kbit/s" or
  "Lossless 24/96", follows the track as it goes to 5.1 surround or to
  another copy, and tells the quality of a plugin's source of music too
  (#1605).
- Track info shows the average bitrate of a file played from a network
  share, and what plays of a song in 5.1 surround while its stereo audio
  does (#1605).
- Songs are marked with the icons of Spotify and YouTube Music themselves,
  a little larger, in place of a green dot and a red square (#1728).
- The full-screen lyrics have a player of their own in a wide window: a large
  cover, and under it the album beside the artist, a line of the song that
  seeks, with the time played and the time left, and mute and like beside the
  other buttons. In the Glass style, the cover's own colours show behind the
  lyrics, darker only where the text needs it, and the buttons lie on glass
  (#1730).
- Discord's member list shows the second line of your status beside your
  name, which is the artist unless you changed it, where it said MixMusic:
  on phones, tablets and computers, after an update too. A line you had
  chosen there stays, and so does a name you wrote after "Listening to".
  The line takes `{title}`, `{artist}`, `{album}`, `{service}`, `{speed}`
  and `{quality}`, and **Member list shows** brings MixMusic's name back
  (#1697).

### Fixed

- **Font file…** in the typeface menus can be picked again after its dialog is
  cancelled, or after a file that isn't a font, and the menu goes on showing
  the face set (#1484).
- On a phone, a tablet or a TV, another theme changes the colours, and the
  buttons and the text keep their places: every theme shows in the same
  typeface, which Typeface in Settings › Appearance still changes. Buttons went
  to the next line in one theme and not in another, and titles were cut at
  other letters. Home's filters keep to one line, which you swipe across where
  the screen is too narrow for them all (#1572).
- On a phone or a tablet, a slow swipe works on the tracks of a playlist
  or a mix you can reorder: the row follows your finger and rests over its
  buttons or back in its place. It could stay stuck halfway, with the
  buttons cut off, or do nothing. Swiping from a song in the player's
  queue turns the page again too (#1573).
- In search and every list of tracks, a tap on a row swiped open closes
  it. It played the song and left the row open (#1573).
- On a phone, the search suggestions line up with the search box and are
  as wide as it. They were cut off at the left edge of the screen and
  ended before the box did (#1574).
- On a phone or a tablet, a slider follows your finger until you lift it,
  as you drag it back and forth: every slider of the settings, the speed,
  the pitch, the equalizer and the volume. As your finger came back past
  where it landed, or after a few seconds, the slider jumped back or
  stopped, and the page could start to scroll (#1575).
- A Spotify track you pick plays its own recording from YouTube Music.
  Picked while MixMusic was already looking it up to play later, it could
  fail with "no matching recording found on YouTube Music", and the next
  song played instead. A lookup that failed for want of the network no
  longer counts as a song YouTube Music hasn't got, and another song by
  the same artist with half the title in common no longer plays in its
  place. If you downloaded a track with the wrong song, choose Find
  another YouTube Music match in its menu (#1576).
- Spotify's songs say how many times they played, in search and among an
  artist's top songs, once you signed in to Spotify with a web session, and
  a YouTube Music artist's songs still do after **Show all** (#1579).
- On the page of a computer you control, the seek bar and the volume stay
  under your finger or the mouse while that computer plays, a swipe that
  scrolls the page from the seek bar seeks nothing, and the volume ends
  where you left it. On an iPad, the mini player's seek line follows your
  finger as it comes back past where it landed. In Settings, a like, or a
  song counted as played, no longer takes a slider from under your finger
  (#1584).
- On phones and tablets, no row of a menu stays lit after you scroll it, and
  a track's menu keeps the track at its top (#1586).
- On phones, the name's field of New mix fits its dialog and says what it
  is for. The fields of the other dialogs, as Rename and Edit info, fit too
  (#1587).
- On Android, music no longer stops for good while you use another app: when
  the network goes for a moment, the song waits for it and plays on by
  itself, for up to ten minutes. It used to wait until you opened MixMusic
  again (#1590).
- A song that still loads no longer turns to noise, or stops, when you seek
  far ahead after its quality changed, as **Data saver on mobile data** does
  when a phone leaves the Wi-Fi, or after you downloaded it in another
  quality (#1593).
- Switching back to a queue left past the middle of a song no longer counts
  that song as played before it plays on (#1605).
- On a phone, the choice of what to search shows its words whole, on one
  line you swipe across. It broke them in two, as "Spoti" and "fy". Other
  choices of four or more, in Settings, do the same (#1651).
- On a phone, a link of the settings search, such as "Show in Playback",
  puts the keyboard away. It stayed over half of what the link opened
  (#1652).
- MixMusic lets go of covers a minute after they last showed. It kept up to
  48 MB of them, so its memory grew as you opened pages. Scaling the large
  cover of a new song no longer takes about 18 MB for a moment, either
  (#1671).
- On Android, your Discord status follows the music when you swipe
  MixMusic away from the recent apps. It stayed on the song that played
  then until you opened MixMusic again (#1698).
- On Android, a quick swipe down closes Now playing, and a quick swipe
  across turns its pages: both often sprang back (#1700).
- The command palette's searches of the settings, **Search the settings** and
  the one for what was typed, give the search box the focus each time. Once
  Settings had been opened, they could leave it without, and typing went
  nowhere (#1701).
- Back on a page scrolled down, the row pinned at its top, such as a
  playlist's search, has the right colours from the first moment, rather
  than ones shifted sideways as the page fades in (#1707).
- MixMusic's Flatpak no longer crashes on systems with Flatpak 1.16 or
  newer as it shows the picture of a music video or a moving cover, or
  opens the window to sign in to YouTube Music or Spotify (#1726).
- On Linux, typing in Settings' search holds the window up far less at each
  letter, which took seconds on slower computers. Screen readers on
  computers now read each group of the settings as a group of its name
  (#1726).
- The window no longer goes dark for a moment as you open a page or go back,
  with a picture of your own, a theme's lights or the moving cover behind
  the pages: they fade in over it on a computer, and carry it with them as
  they slide on Android (#1729).
- On a TV, the remote no longer gets stuck: its arrows move in dialogs, on the
  full-screen lyrics and in the now playing sheet too, scroll a long dialog,
  and leave the search box, text boxes, the taste map, sliders and choices.
  Down no longer changes a choice of the settings on its way past it (#1739).
- The scroll bars show in every theme, and over a bright moving cover too,
  where they hardly did (#1743).
- In Settings › Playback, the steps to get a key for **Identify a song** have
  room around them, with their link right under them. Lines ran tight above,
  below and between the two.
- On an Android phone, TalkBack says which of the tabs along the foot is
  chosen: Home, Search, Library or More. It read all four alike. On
  iPhones, VoiceOver no longer stops at the bar itself, which has no name.
- With YouTube Music Premium, MixMusic offers once to play audio as your
  account, for its higher bitrate, as it was meant to: the offer never
  came up. Settings also says so when that isn't possible, as you use
  another account than the first of your Google session.
- A guest the host muted in a room's chat, and who comes back to the room
  or moves with it to another host, no longer stays shown as free to
  write, and the chat's messages keep their order, when the host's word
  comes in as the chat is read.
- The slider of the speed button's menu moves with your finger on phones.
  It saved the settings at every step it passed, which held MixMusic still
  for seconds after a drag (#1749).
- The number beside the pitch slider of the speed button's menu changes as
  you drag the slider, not once you let go (#1750).
- A Spotify track that plays from YouTube Music no longer plays a cover by
  another singer, or a song that shares only "give" and the end of "Don't"
  with its title, in its place. A wrong match kept from before is looked up
  again. If you downloaded a track with the wrong song, choose Find another
  YouTube Music match in its menu (#1751).
- When a room of Listen with friends ends just as your router is asked to
  let friends outside your network in, the router no longer keeps the port
  forwarded for up to half an hour.

## [0.5.15] - 2026-12-24

Your Discord status shows on Android, iPhone and iPad (#1151), ASIO drivers
play bit-perfect on Windows (#928), and MixMusic's own driver plays to a
USB DAC on Android 8 and later (#1209). Play internet radio (#924), and
music from a NAS over SMB, WebDAV or Nextcloud (#925). Phones sign in to
YouTube Music and Spotify by themselves (#1398, #1251), cast (#1303), back
up (#1229) and keep downloads on an SD card (#1440), and iPhones and iPads
have a download to sideload (#1463). Repeat a part of a song (#921), search
only your library (#922), edit playlists (#920), and share lyrics as a
video (#1378). MixMusic's windows run on MyGo 1.0's interface, which needs
macOS 13, or GTK 4.14 with WebKitGTK 6.0 on Linux: older systems keep
0.5.14 (#1248).

### Added

- Plugins can now stream VOD HLS music-source playlists (`.m3u8` of fragmented MP4 or MP3 segments; encrypted playlists don't play), opt tracks out of the offline cache with `noCache: true` for services whose terms forbid offline copies, and mask secrets in page inputs with `password: true` (drafts clear on submit and when removed or leaving the page).
- Plugins can add a source of music, a service MixMusic's own code
  leaves out, with each listener's own account and keys: its songs,
  albums, artists and playlists show in a section of search and open as
  pages, and its tracks join the queue, mixes, likes and the history,
  and play in MixMusic's engine from the address the plugin gives, with
  the equalizer, crossfades, Even loudness, the visualizer and the
  offline cache; a track it gives no audio of plays from its recording on
  YouTube Music. `api.secrets` keeps a plugin's sign-in in the system's
  credential store, and removing the plugin deletes it (#918).
- Rename a playlist of yours on Spotify or YouTube Music, change its
  description, and delete a Spotify one, from its More menu or its tile
  in the library: Rename…, Edit details… and Delete from Spotify… (#920).
- A-B loop: Set loop start (A) and Set loop end (B), in the now playing
  page's More menu and the command palette, play the part between them
  over and over, the jump from B back to A landing on A's sample, until
  Clear loop or Esc on the now playing page. The seek bars shade the part,
  and the player bar's and the now playing page's have a handle at each
  end to drag (#921).
- Search has a fifth choice, Your library, that finds only what you keep:
  liked songs, mixes and their tracks, downloads, files on this computer,
  the lists of your services that were read, and the artists and shows you
  follow. It searches an index in memory, says where each song is kept,
  sorts by Best match, Recently added or Most played, and leads the search
  box's suggestions (#922).
- Even loudness levels the music on this computer too: from a file's
  ReplayGain or R128 tags, else from MixMusic's own measure of it by EBU
  R128, taken in the background after each scan and kept, so only a
  changed file is measured again. Keep albums' dynamics plays the songs
  of an album played in order at the album's loudness, Track info says
  where a file's loudness comes from, and a folder's or an
  album's menu writes ReplayGain tags of the measures into its songs. (#923)
- Internet radio: play Icecast and Shoutcast streams from an address, a .pls
  or an .m3u file (**Open a stream address…** in the command palette), find
  stations in Radio Browser's free directory, and see what's on air as the
  title. Save stations to Library › Radio, pin them in the sidebar, and
  carry them in backups and exports. MixMusic reconnects when a station
  drops, and says so. Scrobble radio, off at first, sends the songs a
  station says are on air (#924).
- Music folders on a network drive, which can't be watched for changes,
  are read again every 15 minutes while the network is there, reading only
  what changed, so new files show without a rescan. Rescan network folders,
  under the folders once one is on a network drive, sets every 5, 15 or 60
  minutes, or Off. A folder on a network drive that wasn't there as
  MixMusic started, as when its server was off, is read within 30 seconds
  of its return (#925).
- Add an SMB folder of music, as a NAS's or a computer's shared folder, by
  `smb://nas/music` or `\\nas\music`, read over the network without
  mounting it, in Settings › Playback › Music on this computer. MixMusic
  reads it with its own SMB 2 and 3 client, signed, and encrypted where
  the server can; off your local network only over SMB 3.1.1 that
  encrypts. A share that asks for no password can be read as a guest on
  your local network alone. Songs play and join the offline cache as a
  WebDAV folder's do, and the password stays in the system's credential
  store. Computers only (#925).
- Add a network folder: a folder of music on a WebDAV server, as a NAS's,
  or your files on Nextcloud, read over the network without mounting it,
  in Settings › Playback › Music on this computer. MixMusic reads only the
  head and tail of each file for its tags, plays it from the server, and
  keeps a song played whole in the offline cache, if it's an MP3, FLAC,
  WAV, M4A, Ogg or Opus file under 96 MB, so it plays while the server is
  away; a server of your own network plays while the internet is gone.
  The password stays in the system's credential store; plain http works
  only on your own network. Computers only (#925).
- Import a playlist reads the files Apple's Music app and iTunes export: the
  Plain Text and Unicode Text lists, the XML of one playlist or a whole
  library, whose playlists you pick from, and M3U. Songs whose file is on
  this computer play from it, the others are searched for (#926).
  A whole library's XML is read up to 200 MB on a computer, and 50 MB on a
  phone or a tablet.
- A plugin can give an album its own short clip, which loops muted in
  the sleeve in place of its cover after the song's own clip. MixMusic
  ships no source of them: plugins add an `album` function to a clip
  source and answer with the renditions of the clip. Show songs' and
  albums' clips, under Show moving covers, names the plugins and turns
  them off (#927).
- <img src="docs/trademarks/ASIO-compatible-logo-Steinberg-TM-BW.png" width="96" alt="The ASIO Compatible logo. ASIO is a registered trademark of Steinberg Media Technologies GmbH.">
  MixMusic for Windows plays through ASIO® drivers, which many
  audio interfaces and DACs come with, bit-perfect: Settings › Playback ›
  Sound › Output device lists the drivers installed after the devices,
  beside Steinberg's ASIO Compatible logo, and those that can't play with
  why, plays a driver chosen alone, at the track's rate where it can, on
  the pair of its outputs you pick, and gives way to the system's default
  device, saying why, when it can't. Track info names the driver. Settings
  and the speaker button's menu open the driver's own settings, as its
  buffer size, loading it for them while nothing plays, and a track
  played meanwhile plays through that same driver. On Arm, it plays
  through drivers built for Arm, and tells why one built for x64 apps
  only can't play (#928).
  ASIO is a registered trademark of Steinberg Media Technologies GmbH.
- An Android phone or tablet shows what plays on your Discord profile
  through the Discord app, as the release's APKs are built with Discord's
  Social SDK: its rows are in Settings › Accounts, on at first as on a
  computer, and say why the status may not reach Discord while it
  doesn't. While music plays, MixMusic tries again within seconds,
  then less often. MixMusic leaves out the SDK's Bluetooth
  permissions and microphone service, which are for voice chat; the
  microphone permission stays, for Identify a song. The TV's APK leaves
  the SDK out (#1151).
- An iPhone or iPad shows what plays on your Discord profile, once you
  link your Discord account in Settings › Accounts: link Discord
  opens Discord's page in the Discord app, or on Discord's site, where you
  approve it once, and cancel ends a link that waits. The account's tokens
  stay in the device's Keychain, renewed before they end, and unlink asks
  first, forgets the account and asks Discord to revoke MixMusic's
  access. A copy built from the source needs Discord's Social SDK and an
  application of its builder's, which CONTRIBUTING.md tells how to set up
  (#1151).
- Exclusive mode on Android plays to a USB DAC bit-perfect through
  MixMusic's own driver where Android itself can't, as before Android 14
  or on a phone with no bit-perfect format for the DAC: Android asks you
  to allow MixMusic to use the DAC each time it's plugged in, and
  MixMusic plays through Android's mixer until you do. It plays DACs of
  USB Audio Class 2 and 1, as many cheap USB-C dongles and headsets are,
  asynchronous, adaptive or synchronous, in 16, 24 or 32-bit samples at
  the track's own rate where the DAC takes it, at MixMusic's volume
  times the media volume, so the volume buttons work. A DAC with a
  volume of its own plays both itself, bit-perfect at any volume, never
  louder than MixMusic found it, and gets its level back after. On one
  without, Track info says "bit-perfect at full volume" with both at
  full. Unplugged, the music pauses; a call or another app's music has
  MixMusic let the DAC go at once, and so does the screen going off, or
  leaving or swiping MixMusic away, while paused. MixMusic checks that
  Android takes the DAC back, and says to plug it in again where it
  didn't; after a crash, the next start gives it back. Where the driver
  fails to play to a DAC, it tries again a few times, then Track info
  says why, until the DAC is plugged in again. A DAC it can't play at
  all, as one that tells its rate only through what it records, plays
  through Android's mixer, and Android doesn't ask for it again until
  MixMusic restarts, or Exclusive mode is turned off and on (#1209).
- An artist's page shows how many times each of their top songs played,
  as YouTube Music counts it ("1.2B plays"), in a column on a computer
  and after the artists on a phone, as search results do (#1227).
- Back up and restore on phones and tablets: Settings › About › Backups
  saves the backup file through the system's picker of places, such as
  Google Drive or iCloud Drive, and restores one from it, with no sign-in
  of MixMusic's own (#1229).
- On a phone, Now playing shows the line of the lyrics sung now and the
  next one between the cover and the title, and a tap on them opens the
  lyrics. Settings › Playback › Lyrics › Lyrics under the cover turns them
  off (#1236).
- MixMusic records when you like a song or download it, so Recently added in
  Your library sorts by it, the last first, with the songs that are files on
  this device by the day they were first found. Spotify's own time of a
  save is read when you sign in with a Client ID. Songs liked before, and
  those of YouTube Music, of Spotify's web session and of a music server,
  come after, in their lists' order. Backups carry the times, and an older
  backup without them still opens (#1249).
- A phone, a tablet or an Android TV signs in to Spotify at Spotify's own
  page inside MixMusic, as a computer does: no computer and no Client ID
  needed. MixMusic keeps the web session encrypted, and the page forgets
  its own copy (#1251).
- Up next keeps the tracks played before the one playing, muted under
  Played, above Now playing: it opens on Now playing, and a scroll up
  shows them, to play one again (#1256).
- Phones and tablets cast to Chromecast, DLNA and FCast devices: the now
  playing sheet has a cast button, and the lock screen's controls steer
  the cast. iPhones and iPads find no DLNA renderers. (#1303)
- Phones and tablets have the notification switches in Settings ›
  Playback › Notifications, and tell of new episodes of the shows you
  follow while MixMusic runs. Turning one on asks Android or iOS to allow
  notifications and says when they refuse; the track that starts keeps
  to the media notification (#1304).
- Identify a song on phones and tablets: its button in the search box
  hears the phone's microphone, asking for the permission the first
  time and saying so when it is refused, with Open settings to the
  app's page there. The take ends as the sheet closes and as the app
  goes to the background (#1305).
- Phones and tablets get a switch for the line being sung on the lock
  screen and in the notification, in Settings › Playback › Lyrics, in
  place of the artist or the title (#1306).
- Home's notice that yt-dlp is missing now has a Not now button to keep it
  hidden across restarts. Settings › Playback › Tools still offers to
  install yt-dlp, and once yt-dlp is installed or found, the notice comes
  back if it later goes missing (#1361).
- Track rows and the player bar now show a muted cached mark when a
  track's chosen version is kept in the offline cache, distinct from
  downloads even while Merge with downloads is on. Without downloads,
  track and episode lists reserve the mark's column only when any row of
  the list is cached, so rows stay aligned as the list scrolls without
  adding a blank column to uncached lists (#1363).
- Truncated song titles and artist names in the queue now reveal their
  full text on hover on desktop: showing a tooltip by default, scrolling
  once across and back, or staying clipped, chosen in Settings ›
  Appearance › Colour and type. Scrolling falls back to a tooltip under
  Reduced motion and while Lighter effects on battery is active (#1364).
- The Add Spotify tile on Home now shows only on the Everything and
  Spotify pivots and can be dismissed with its close button; Edit home
  adds rows to hide or bring back the top tiles together or Add Spotify
  on its own without resetting your shelf order (#1365).
- Recently played (when more plays are available) and YouTube Music
  shelves on Home, Explore, mood pages, and Now playing's related
  shelves now show a More button that expands them in place with Show
  all, Less, and Open (for artist shelves), while playlist-backed
  shelves open their playlist page directly (#1366).
- Pressing less under a shelf opened in place scrolls back up to the shelf,
  instead of leaving you among the shelves below it (#1372).
- Pressing More, Show all or less from the keyboard or a TV remote moves
  the focus to the button that takes its place, so Tab, or a TV remote's
  arrows, go on from the shelf, not from the top of the window. Show all
  keeps the view where the new albums start (#1372).
- Share lines makes a video too, on computers: the lines chosen over the
  song's own sound, each lit as it's sung, as a 1080 by 1920 MP4 for a
  story, over the song's cover or your theme, with MixMusic's mark or
  without it. MixMusic makes it with your ffmpeg, or downloads one the
  first time (#1378).
- A phone, a tablet or an Android TV signs in to YouTube Music on Google's
  own page, in a window of MixMusic, as a computer does: no computer
  needed. A phone, a tablet or a TV no longer offers to paste a cookie
  header, which its browser can't copy (#1398).
- An Android phone, tablet or TV can keep its downloads on an SD card or
  a USB drive, in Settings › Playback › Downloads › Keep downloads on,
  which shows each place's free space. They move there, with the offline
  cache while it's merged with them, and back again. A card taken out or
  ejected holds the downloads, with nothing deleted, and they come back
  as it's put back in (#1440).
- Nightly builds for Android: main's APKs every day it changes, signed
  like the release so they install over MixMusic and keep its data, at
  download links that never change, shown above the newest beta at
  mixmusic.functionx.dev/beta (#1462).
- A download for iPhone and iPad: each release has an unsigned IPA for iOS
  and iPadOS 17 and later, which AltStore Classic, SideStore or Sideloadly
  installs with your own Apple ID, a free one too, with no Mac and no
  build. AltStore Classic and SideStore also update it, once you add
  MixMusic's source, `releases/latest/download/mixmusic-altstore.json` on
  GitHub, and the nightly and the betas have an IPA too. Its icon fills
  the Home Screen's square, with no white frame (#1463).
- Test builds for Windows, macOS and Linux: the nightly and the betas at
  mixmusic.functionx.dev/beta hold the installer, the portable zip, the
  disk image, the .deb, the .rpm, the AppImage and the archive beside the
  APKs, and the page opens the downloads of your own system (#1526).

### Changed

- MixMusic for Windows, on x64 and on Arm, is under the GNU GPL, version 3,
  as a whole, as it now includes code under that license only; Settings ›
  About says so, and Licenses shows that code's license. Its other code
  stays under the MIT license or the GPL, version 3 (#928).
- On Windows, MixMusic's own Spotify player rests after your last Spotify
  track. A moment after that track ends, or once other music takes its
  place, its memory is lowered. Five minutes later it leaves your Spotify
  devices and is suspended, as a browser puts a tab to sleep: it then holds
  about a fifth of the memory it did. The next Spotify track wakes it, and
  it joins your devices again as the track starts. A paused Spotify track
  keeps it awake (#930).
- MixMusic's source no longer holds the ID of its Discord application:
  the release's downloads get it as they're built, and show what plays
  on Discord as before. A copy built from the source, with Nix or as
  Flathub builds it, shows nothing on Discord until you paste the ID of
  an application of your own in Settings › Desktop, whose row now says
  how to make one (#1151).
- On a phone or a tablet, the Spotify section of Settings › Accounts now
  says at its top why it signs in from a computer paired in Remote
  control, or by a Client ID of your own (#1212).
- On a phone or a tablet, a swipe down from the cover, or anywhere else on
  Now playing, closes it, as one from its top does. A list or lyrics
  scrolled down scroll to their top first (#1230).
- On a phone, Search shows your recent searches right under its box, then
  New, Charts, and the moods and genres to browse, in place of Find
  anything (#1233).
- On a phone, a tablet or a TV, menus open as a sheet at the foot of the
  screen. Add to mix, Share, Copy and the like open in its place, with a way
  back, rather than fill it with every mix, and what a song's menu is asked
  for less is under More (#1235).
- MixMusic's windows run on MyGo 1.0's interface, which makes a window once
  and then changes only what changed, where the one before built every
  window again for each frame: a window at rest draws nothing, which saves
  power, most of all on phones and laptops. On Linux it needs GTK 4.14 and
  WebKitGTK 6.0 (Ubuntu 24.04, Debian 13, Fedora 40 or newer), and on a Mac
  macOS 13 or newer: Ubuntu 22.04, Debian 12, Linux Mint 21 and macOS 12
  keep MixMusic 0.5.14, whose updater doesn't install this version there.
  The downloads for Linux and macOS have new names, which 0.5.14 doesn't
  look for: on a newer system, download this version from its page once
  (#1248).
- The image you share for a story is now a sticker: a rounded card in
  the middle with the cover, the title and the artist, and MixMusic's
  mark at its foot, on a background made from the cover's colours, as
  stories carry. It has no kind label, and the square image for a chat
  is as it was. (#1280)
- Betas and nightlies for Android carry the version of the release they
  come before, such as 0.5.15-beta.202612221530 or 0.5.15-nightly.202612221945:
  that release installs over them and keeps your data, and the one before
  it installs only after uninstalling them (#1281).
- Home shows Picked for you of its own, after Recently played and Your
  mixes, once MixMusic counted enough of your plays to choose songs for
  you: you no longer add it under Edit home first. Hide it as any shelf,
  and it isn't asked for while hidden. It hides during a private session
  that covers your plays, as Recently played does (#1283).
- A YouTube bot-check alert now tells computer users to sign in to
  YouTube Music, turn on Play audio as your account for sign-in prompts,
  update yt-dlp, or wait, change network or turn off a VPN, and Details
  lists those steps under What to try. Phones, tablets and TVs show only
  waiting, changing network or turning off a VPN (#1415).
- MixMusic holds less memory: on Windows, about 58 MB in Task Manager
  while a song plays, where it held about 100, and about 42 MB on Home.
  Once all of a song came, it plays from its download or the cache's
  copy on this computer rather than from memory, covers scale down
  without a new buffer each time, and Go collects what's no longer used
  sooner (#1511).
- The alert of a track that couldn't play now says where to report it
  from: Settings › About › Recent playback errors, which keeps its
  details to copy until MixMusic closes (#1520).

### Fixed

- A folder of music added just after MixMusic starts, or right after
  another change to the folders, shows its music. The scan of the folders
  before the change could run last, and the new folder stayed out until
  the next scan (#348).
- With the device button moved before the comments' button in the player
  bar, they no longer flicker in a window with room for one of them alone,
  and the comments' button no longer goes away for good as a second output
  device is found (#588).
- An FCast receiver that answers late, and in part, now shows among the
  devices to cast to: MixMusic asks it for the rest at once, as it does
  Chromecast devices since #1184 (#1208).
- On Windows, macOS and Linux, a device Exclusive mode plays to again, as
  a DAC plugged back in, opens at the volume set by then, rather than at
  the one playback started with, which could be much louder (#1209).
- On phones and tablets, Spotify's web session no longer offers to import
  it from a browser, which a phone can't read (#1210).
- On a phone or a tablet, Spotify's web session no longer offers to paste
  an `sp_dc`, which a phone's browser can't copy: it comes from
  MixMusic on your computer, and without one, Spotify signs in by its
  Client ID (#1217).
- On 32-bit Arm Android phones (the armeabi-v7a APK), MixMusic's audio
  engine is available again: it said it couldn't play on this computer.
  The message now says "device" on phones (#1218).
- On a phone or a tablet, holding a song's more button opens one menu,
  rather than two, one over the other (#1221).
- On a phone or a tablet, a swipe down or up that starts on the seek bar
  of Now playing closes the sheet or scrolls the page again, and leaves
  the song where it was, and a drag of the bar goes on while the song
  loads again, and seeks once it plays. A drag of a seek bar the next
  song starts in the middle of seeks nothing, and where two seek bars
  show, as on Now playing above the player bar, dragging one no longer
  moves the song until it's let go (#1222).
- Dragging the seek bar back and forth in the phone Now Playing sheet no longer cancels mid-drag or snaps back when your finger drifts vertically (#1222).
- The pitch slider goes from 12 semitones down to 12 up by half a
  semitone, like the presets under it, so dragging it shows clean
  numbers instead of jumping decimals (#1223).
- On a phone, Home's cards, Jump back in and Add Spotify among them, are
  as tall as what they hold, with no empty room inside them (#1224).
- On a phone, the chips of Settings and the box that searches them reach as
  far as the settings under them, and the search of a podcast's episodes,
  of your mixes and of a library's playlists takes its whole line (#1225).
- On an Android phone, Now playing reaches the bar at the top of the screen,
  with no strip of the page behind it between them (#1226).
- Choosing a search suggestion or a recent search puts the caret after
  its text, and on phones hides the keyboard so it no longer covers the
  results. (#1228)
- On phones, a dialog with a text field now lays out above the keyboard and
  the system's bars, so its Cancel and Save buttons stay in reach. (#1231)
- A song liked or put in a mix from a shelf, which lists no length, now
  takes its length once it plays, in the liked songs and every mix that
  holds it, and a mix with a song of no length yet no longer shows a
  total that leaves it out (#1232).
- On a phone or a tablet, the drop-downs, colours, fields and links of
  Settings, the constellations, star map and chart of Stats, and the mixes in a
  tablet's sidebar no longer light up under a finger that scrolls (#1234).
- On Android, editing the info of a song other apps put on the phone asks
  Android once to let MixMusic change it, instead of failing with "the
  file is read-only" (#1237).
- On Android, Library › On this device reads the songs of the shared
  storage's other folders too, as Download, not only Music (#1238).
- On phones and tablets, the images shared from Stats and lyrics draw
  Chinese, Japanese and Korean letters, and the other scripts the bundled
  fonts lack, in the phone's own fonts (#1239).
- Manage, under On this device in the library, opens Settings with the
  group of your music folders in view, not at the top of Playback
  (#1240).
- On an Android phone, going from one tab to another always fades its page in,
  where Home's slid over the others' (#1241).
- On Android phones, swiping MixMusic away from Recent Apps while it is
  paused or stopped now ends the app, so the next start is a fresh one,
  not the last screen; while music plays it keeps playing (#1242).
- On phones and tablets, a download YouTube refuses no longer says to
  update yt-dlp either, and says it in your language. (#1243)
- On phones and tablets, a track YouTube refuses to send no longer says
  to update yt-dlp in Settings: phones run none. It says to try again in
  a while, and a track with no audio says so plainly. (#1243)
- Edit home and Edit tabs now pin their action buttons under the header while scrolling, add top spacing under the phone system bar, and drag by the grip handle on phones, tablets and TVs so swiping cards scrolls (#1244).
- Synced lyrics now dim unsung words, secondary lines, and inactive lines below the active accent ink so sung lyrics stand out on light and dark themes (#1245).
- On phones and tablets, a YouTube Music track on a slow network is asked
  for again, up to three times and with more time each, before it is
  given up, and when it is, the message says the connection was too slow,
  not that yt-dlp can't play it (#1246).
- On a phone or a tablet, a swipe from a track in Up next scrolls the list
  instead of dragging the track: hold it still to lift it and reorder it,
  and tap it to play it (#1253).
- On a phone or a tablet, a row's ⋯ button opens its menu on a tap, as
  the finger lifts, so a swipe that starts on it scrolls the list instead
  of opening the menu (#1254).
- A track dragged in Up next to reorder it has a ground of its own, so the
  titles of the tracks it passes over no longer show through its own
  (#1255).
- On a phone or a tablet, a swipe that starts on a track of a mix ordered
  by hand, a mix's tile or a tag in the library, a source of lyrics in
  Settings or a track of a computer's queue scrolls the list instead of
  moving it: hold it still to lift it and reorder it (#1257).
- On phones and tablets, a song from the device's own storage says it
  comes from "this device", in its row, in Track info and in a failure's
  details, not from "this computer" (#1267).
- On phones and tablets, exported lists, equalizer presets and the songs
  an import didn't find go where you choose, through the system's save
  picker, and lists offer CSV, M3U8 and JSON. They stayed in MixMusic's
  own temporary folder before (#1285).
- On phones, tablets and TVs, Export… sends each file through the system's save
  picker, as the backup does, instead of asking for a folder, which
  Android turned into an error (#1286). Each copy is named "Artist - Title",
  as the picker saves no folders, so Export layout shows on computers only;
  each song's .lrc file follows it when Also write .lrc files is on, and a
  toast tells how far the export is, with stop (#1379).
- On a phone, the memory log, the heap profile and the crash report go to
  the system's save picker, since its logs folder can't be opened, and the
  crash dialog's words say so (#1287).
- On tablets and the TV build, Remote control opens from the sidebar, as
  phones open it from More (#1288).
- On a phone, the rows of another computer's queue have a more button
  with Remove from the queue, as a finger has no right click and holding
  a row drags it (#1289).
- Phones and tablets show Network (the proxy, the IP version and DNS over
  HTTPS) at the foot of Playback, and offer it when a proxy fails. A
  restore keeps each device's own network settings, so a computer's proxy
  never lands on a phone; the proxy password's words no longer promise a
  credential store where there is none (#1290).
- Rows that didn't fit their device now do. A button or menu item that can't
  open a link, as on a TV with no browser, says why in a toast, in the
  device's words, instead of doing nothing. On the TV build, a new version
  shows its download address and a QR code, with words for sideloading it,
  in place of a button that opens a browser. Close to the tray hides where
  the desktop shows no tray or MixMusic couldn't add its icon, and says menu
  bar on macOS, as the floating lyrics row does. A Nix build says updates
  come with your Nix configuration, and a tarball's copy says to put
  install.sh beside the file and run it, not the file. Proxy settings on
  Windows now open Windows' proxy page (#1291).
- The mini player opens with Cmd+Shift+M on macOS, which leaves Cmd+M to
  the system's Minimize. Keep on top is left out on Wayland, which keeps
  no window above the others, a phone's palette has no sidebar command and
  says "On this device", and a recorded Windows key reads Win or Super
  (#1292).
- Floating lyrics float above other windows in the Flatpak too, where
  the desktop has the layer shell, and say in Settings › Desktop that
  other windows can cover them on GNOME under Wayland. The Discord
  switch says that the Flatpak reaches a Discord installed any other way
  only if it was running before MixMusic started (#1293).
- On Linux desktops that show no tray icons, such as GNOME without its
  AppIndicator extension, closing the window quits MixMusic instead of
  hiding it with no way back, and a start at login opens the window. The
  Close to the tray row says so. On Wayland the media keys come through
  your desktop's media controls with no shortcut to confirm, and the
  shortcuts group says what they need. In the Flatpak, a desktop that
  refuses to let MixMusic run in the background is told in a notice, and
  Close to the tray goes off (#1294).
- The texts that say where a sign-in, token or key is kept now name the
  place of your system: the Credential Manager, the Keychain, the keyring,
  or, on Linux without a keyring, a file only you can read. The note about
  macOS's password shows on macOS only (#1295).
- A tablet's player bar editor lists only the buttons a tablet shows,
  without Cast, Output device or 5.1 surround, and tells of keys only
  where there is a keyboard. (#1296)
- The now playing sheet of a phone has the Spotify Connect devices button
  while Spotify plays on Connect, so the device is chosen by the player,
  not only in Settings (#1297).
- On an iPad, the mini player's shape and video rows are in Settings ›
  Appearance, where Settings has no On the desktop, and on Linux under
  Wayland the mini player no longer shows a pin that cannot keep it on top
  (#1298).
- The hints of the editors and the lyrics tips fit the input: a TV's
  remote reads of OK instead of drags and taps, and macOS names Alt
  Option. On a TV the rows of the editors you drag have Move up and
  Move down buttons (#1299).
- On phones and tablets, settings, the welcome page, the lyrics tips and
  the battery row say "this device" or "the device", not "this computer",
  and the phone sign-in rows say "this device", not "this phone", on
  tablets too (#1300).
- Only a Mac's Lighter effects on battery row names the notch's bars
  (#1300).
- The empty Liked songs page says "Press the heart", which fits a mouse
  and a finger (#1300).
- Exclusive mode and the other-apps switch say what their system does:
  a tablet or a TV is no "phone", Linux's dialog no longer names Spotify
  played in MixMusic or says every app goes silent, and on macOS and Linux
  an open sound stream counts, even a silent one (#1301).
- The programs' control examples fit the system: PowerShell's shows on
  Windows only, and Windows gets a curl.exe example in double quotes.
  Linux shows the Spotify choice it plays, from YouTube Music, when a
  settings file from Windows or macOS says "In MixMusic". (#1302)
- A version of a song (acoustic, live, a remix, an edit) no longer gets
  the synced lyrics of another version, whose times fit the original
  and not it: synced lyrics of a recording more than 3 seconds longer or
  shorter than the track show without their times, with a note, and the
  version's words in its title are asked for too (#1307).
- A computer the host turns away from a room, as its user declines it, is
  told so on Windows too, rather than that the host stopped answering
  (#1318).
- Cancelling the sleep timer no longer hides its moon button for a
  moment (#1321).
- YouTube Music tracks play again where every one failed with "YouTube
  refused to send its audio", for hours: YouTube sends some visitors only
  the first minute of a track, and MixMusic now checks the whole track
  before it plays and asks again as a new visitor when it is refused
  (#1323).
- Lyrics sung word by word no longer crash MixMusic when a line comes
  back split into fewer words, as from another source of the same song
  (#1324).
- A podcast episode's details, or a song's lyrics, no longer stay behind
  in the downloads folder when its download is removed as they load
  (#1352).
- A part repeated with the A-B loop up to the track's end plays again,
  rather than now and then ending the track as its last moments run out
  (#1353).
- A paused track whose audio expires or fails to load stays paused rather
  than skipping to the next track and playing on its own. If a paused
  track ends, it still counts toward the sleep timer and leaves the next
  track (or itself on repeat one) paused at its start, or stops at the end
  of the queue (#1360).
- Refreshing Now playing now loads a track's related shelves from YouTube
  Music again instead of reusing the ones loaded earlier in the session.
  Signing in or out of YouTube Music, switching sessions, accounts or
  channels, or renewing or removing the active session clears previously
  loaded related shelves and stops MixMusic from continuing as the same
  visitor on YouTube Music (#1362).
- Related on Now playing no longer shows the shelves loaded as the YouTube
  Music account or visitor used before, when they were still loading as you
  switched, or after turning YouTube Music off or on in Settings (#1369).
- Restoring a backup made on another computer no longer brings over whether
  you dismissed Home's offer to install a missing yt-dlp: this computer's
  choice stays, as its yt-dlp does (#1371).
- An import of songs that mixes ones found without searching, such as
  Spotify tracks with their titles, with ones it searches for, halts
  after 3 failed searches in a row again, and says why, rather than
  ending with the songs it couldn't look for shown as missing (#1377).
- A computer's export of several tracks counts them, as it starts and
  once done, in words that agree with the count in every language, not
  as in the Spanish "2 pistas exportado" since 0.5.12 (#1384).
- The toast once a list is exported to a file names a playlist, Liked
  songs or the library in words that don't agree with the name, where
  in 20 languages they read wrong since 0.5.12, as the Spanish
  "Canciones que te gustan exportado a …" (#1386).
- The note of the proxy's password, and the toast once one is kept, say
  where it's kept, as the other sign-ins do: in Android's keystore or
  the iOS Keychain on a phone, and in the Windows Credential Manager,
  the macOS Keychain or a keyring on a computer. On phones, tablets and
  TVs, an export or a tag edit of a song that isn't there says "this
  device", not "this computer" (#1400).
- Casting from a phone, a tablet or a TV says this device, not this
  computer: the cast menu's first choice, the notice of a cast device that
  didn't answer, and the error of a song on the device, which can't be
  cast. A cast device that can't reach a phone points at the Wi-Fi network
  instead of a firewall (#1401).
- Song recognition on a phone, a tablet or a TV says this device, not this
  computer or this phone: Keep a history keeps its songs on this device,
  a take with no microphone no longer offers another source, as these
  devices have none to choose, and the microphone texts name this
  device (#1401).
- A phone, a tablet or a TV no longer says "computer" or "window" in the
  lyrics' settings and tips, or in Autoplay plays: Translate lyrics to,
  the Latin-letters tip of a language Unison romanizes first, Other lines
  (also dropping "in the panel and on the now playing page"), the
  full-screen row and Autoplay plays now say this device and the
  screen (#1401).
- A phone, a tablet or a TV says this device, not this computer, in the
  dialog Play my own file…, in the dialog of a song's copies when no
  other song matches, in the row Use my own files when a stream fails
  and in the notice that a file plays in place of a stream (#1401).
- On phones, tablets and TVs, Track info no longer says a stream was
  found "with no yt-dlp", which they never have, and Settings no longer
  shows the Alerts switch, which told of room requests and turned on
  nothing there (#1401).
- A phone, a tablet or a TV no longer shows the paths of its own app
  folders that it can't open: About drops "Your data lives in ...",
  Settings › Playback hides the Offline cache and Downloads Folder rows
  unless one has a problem or a move, and the licenses of the MP3 and
  Vorbis decoders no longer say "this computer" (#1401).
- A phone, a tablet or a TV no longer reads of "this computer", yt-dlp,
  folders or a logs folder in the Back up, Restore and Undo dialogs and
  the Memory use rows; a restore and an undo there say to close MixMusic
  and open it again instead of promising a restart, and the Settings part
  lists the output device, Spotify device and network settings (#1401).
- Move to album on a phone, a tablet or a TV speaks of albums of this
  device, not of this computer, and its error for an album whose files
  went is now worded in your language (#1401).
- On a phone, a tablet or a TV, the Network settings no longer talk of
  yt-dlp, Windows' way of writing addresses or the `HTTPS_PROXY`
  variable, which those devices don't have (#1401).
- A phone, a tablet or a TV no longer says "this computer" on another
  computer's remote control page, in the notes of moving music there and
  here, in the older-MixMusic note, in the caption over its own track
  and in the notice that a computer removed it: all say this device
  (#1401).
- On a phone, a tablet or a TV, signing in to YouTube Music and Spotify
  speaks of MixMusic's own page, not a window or the browser: the hint
  under YouTube Music's button, the waiting buttons (Spotify's Client ID
  button included, without the finish-in-your-browser notice), and the
  errors of a page closed early, including YouTube Music's fallback window
  on iPhone and iPad. Spotify's hint in Settings › Accounts says this
  device, not a phone, on tablets and TVs too (#1401).
- On phones, tablets and TVs, remote control's errors about the device's
  own key and about nothing playing to move say "this device", not "this
  computer". Settings › About gets a save the log button, Memory use
  saves the memory log after recording stops too, and a report of a
  problem tells how to save both from there, not where a folder is
  (#1418).
- On phones, tablets and TVs, when Spotify refuses the session of its
  sign-in page inside MixMusic, Settings › Accounts says to open the
  sign-in again or sign in from a computer, and when it refuses the one a
  paired computer handed over, to sign in to Spotify again on that
  computer, rather than to copy a fresh sp_dc cookie, which a phone has
  no way to do. Opening the sign-in again waits for a new session, even
  when the page couldn't forget the refused one. Account alerts in Arabic
  and Greek no longer open with a broken letter (#1420).
- Undo on the toast of a dislike now always likes a liked song again.
  Now and then it took only the dislike back, and the song was left out
  of your liked songs. (#1437)
- Turning off Settings › Desktop › Show what plays on Discord, or changing
  its application ID, right as what plays changes now ends the old Discord
  status. Before, the song could stay on your profile, for friends to see,
  with the switch off. (#1444)
- Making a guest the host of a listening room no longer moves the room
  when another guest has just said it can't reach that computer, or has
  just left: the move stops, and no seat is kept for a guest that left.
  (#1446)
- On Android, a page that stretches at its end and springs back no longer
  moves in steps: MyGo 1.0.0-beta.15 draws the stretched page with a
  leaner shader, which older phones' graphics chips keep up with (#1471).
- Signed in to Spotify with a web session, MixMusic no longer switches
  Spotify tracks to YouTube Music for good: your choice stays for when you
  sign in with your Client ID. While In MixMusic is chosen, MixMusic says
  once, as you sign in or as the first Spotify track plays from YouTube
  Music, why it plays from there and how to play it from Spotify. If an
  earlier sign-in switched your choice, choose In MixMusic again in
  Settings › Playback (#1513).
- Signed in to Spotify with a web session, a Spotify podcast's page and the
  notice when one of its episodes is played say that a sign-in with a
  Client ID plays them, rather than a choice in Settings › Playback, which
  can't. With In MixMusic, from Spotify chosen, while Spotify tracks play
  from YouTube Music, with a web session or signed out, Even loudness and
  Skip silence no longer say they don't reach those tracks, and a track's
  speed and pitch aren't locked as it loads (#1516).
- Signed in to Spotify with a web session, with On Spotify Connect chosen
  (the default on Linux, Android and iOS), Spotify tracks play from YouTube
  Music at once: before, each one first tried Spotify Connect, which
  refuses a web session, and started late with a "too many requests"
  notice. MixMusic says once why they play from YouTube Music, and
  Settings › Playback shows it in place of Spotify Connect's devices,
  which the player no longer offers. The choice stays for a sign-in with
  a Client ID (#1518).
- When YouTube refuses to send a track's audio again after a new address,
  MixMusic finds it another way, through yt-dlp's full run, rather than
  the same way, which YouTube kept refusing, so the queue no longer stops
  after three such tracks in a row. The message asks you to update yt-dlp
  only while a newer one is out; with the newest, it says to try again in
  a while. The log tells which way found each refused stream (#1520).
- The romaji of Japanese lyrics come once the readings of kanji have
  downloaded, for every song whose lyrics showed meanwhile, not only the
  first, and for long lyrics too, which asked for their romaji again and
  again and never showed them (#1524).
- A playlist's or album's search and sort, and the edit bars of Home and
  of the library's tabs, no longer push what's under them down a point as
  they pin under the top bar.
- On Android, MixMusic's media session no longer keeps the song before as
  playing once Spotify's app plays the next (#1559).
- Arabic and Hebrew lyrics start on the right in a window that reads left
  to right, as they read, where they were on the left, and a translation
  under a line is on its side. The singers of a duet in two languages
  that read opposite ways are set apart (#1562).
- In the full-screen lyrics, the ball lands on the next line's first word
  with Alignment at Centre or End too (#1562).
- On Windows, a mix's old cover file no longer stays on disk when a window
  read it as the cover was changed or the mix deleted (#1563).
- On Windows and Linux, a DAC unplugged while it plays in Exclusive mode
  gets its own volume back once it's plugged in again, as MixMusic next
  plays to it in Exclusive mode or starts next, rather than staying as
  quiet as MixMusic had turned it. There and on macOS, if its volume
  changed in between, as you set it, that level stays.

## [0.5.14] - 2026-12-11

Exclusive mode plays a track to your DAC alone, at its own sample rate
and bit-perfect, on Windows, macOS and Linux (#657, #658, #659), and to
a USB DAC on Android 14 and later (#1198). Track info shows a file's
spectrogram, and warns of a lossless file made from a lossy one or
upsampled (#1199). Autoplay learns what you like (#593) and finds new
music through ListenBrainz (#669); Automix blends songs on the beat
(#551, #653), and sound moods are a click away (#547). Play your own
music server (#641), keep up to 10 queues (#674), arrange the window
(#588), set a picture or GIF of your own behind it (#667), and float the
lyrics over other apps (#607). Rooms have a chat (#651), Stats steps
through past weeks, months and years (#544), Identify a song names what
plays (#637, #638), and you can block an artist (#649), add another
Google account (#684) and download YouTube Music episodes (#683). With
Play audio as your account on, a track you click starts at once again
(#1127). MixMusic 0.3.0 and later offer this version in Settings ›
About, except the Linux x64 copies of 0.5.6, which don't start: install
it from the release page.

### Added

- Stats steps through past weeks, Monday to Sunday, months and years,
  with arrows from your first play to the current one; a year's chart
  has a column for each month. This week and This month became Last 7
  days and Last 30 days, whose sentence and chart count the same whole
  days (#544).
- Stats' minutes are the time each play really sounded, written as the
  track ends, is skipped or replaced, or MixMusic quits: a song skipped
  after 31 seconds adds 31 seconds, a live stream the time it played,
  and pauses, stalls, seeks and a crossfade's overlap add nothing, on a
  cast device and through Spotify Connect too. Plays counted before keep
  their listed length (#544).
- Every range and period of Stats shows its different songs, artists
  and albums, each total's change from the span before, the top 10
  albums, Show all with the plays and minutes of each, a filter by
  artist, the minutes by hour, weekday and the decade of the albums,
  and Remove from stats in a top song's menu (#544).
- Stats and Your year rank the top 5 genres, from the genres MusicBrainz
  gives each artist, looked up once in the background with no account
  (#544).
- Save image, Save image for a story and Save as mix, the top 50 or
  every song, under every range and period of Stats; Save as mix in
  Your year too (#544).
- Sound moods, one click from the player: Slowed + reverb plays songs at
  0.85×, lower, in a hall; Nightcore at 1.25×, higher; and 8D turns them
  around your head, every 3 to 30 seconds, either way. Choose one in
  Settings › Playback, the speed button's menu, the mini player's menu
  or the command palette; the player bar names it after the artists, and
  a click on its name turns it off. The speed you set plays on top of it
  (#547).
- More of your music offline: each song you download keeps its lyrics
  beside it, synced and with their credit, so they show offline and
  after a restart, and the songs downloaded before get theirs once.
  Library › Downloads lists the tracks of the offline cache under In the
  offline cache, with Play, Shuffle, search and Sort, which Tracks kept
  shows. Fetch ahead keeps up to 10 tracks coming up whole in the cache,
  with their lyrics; on a metered connection nothing is fetched ahead,
  the next track neither, unless you allow it. Download quality chooses
  best or data saver for downloads, apart from playback. Exports show
  their progress with Stop, leave the copies made before as they are,
  and lay the copies out by artist, by artist and album or by playlist
  (#550).
- Automix, a switch in the Crossfade row of Settings › Playback › Sound,
  blends each song into the next on the beat: where it can, the next song
  plays at the tempo of the one ending, at its own pitch, the bass handed
  over on a beat, and glides back to your speed after; else it comes in
  on a downbeat. Longest blend sets 4 to 32 bars. A mark on the seek bar
  shows where the blend starts, its last 16 beats count down beside the
  time, and Track info tells the song's tempo and the plan. Every
  crossfade now ends where the song falls silent or has faded out, and
  starts the next past its silence, once MixMusic has measured both on
  your computer (#551).
- Skip silence, a switch in Settings › Playback › Speed, passes over the
  long silences in what MixMusic plays itself: a silence of a second or
  more, as a silent intro or ending, the gap before a hidden track or the
  dead air of an episode, sounds as half a second, and nothing louder
  than -50 dBFS is ever dropped. Only at the start and end, beside
  Everywhere, plays the silences within a song as recorded. The clock,
  the seek bar, synced lyrics and an episode's resume keep the track's
  own time, and Last.fm counts what you heard (#552).
- A cast device plays the next track without a gap: a Google Cast device,
  or an FCast receiver of version 4, holds the track that plays and up to
  99 after it in a queue of its own, which follows MixMusic's queue a
  moment after it changes, and MixMusic follows the device as it goes on
  by itself, without loading the track again. A DLNA renderer gets the
  next track ahead as it changes too. A device that turns its queue down
  plays one track at a time, as before (#553).
- Music on this computer plays Apple Lossless (ALAC) in `.m4a` files,
  AIFF and AIFF-C, `.aac` files with their length and seeking, Opus in
  `.webm`, `.weba` and `.mka` files with their tags and lyrics, and AAC
  in `.m4b`, `.3gp` and `.3ga`: the library takes 19 kinds of files,
  where it took 9, and the Open dialog offers them all. ALAC and AIFF
  count as lossless, so a song's best copy picks them before an MP3 or
  an AAC one (#555).
- The line being sung can show in the system's media controls, and on
  car and headset screens that read them: **Show lyrics in media
  controls** in Settings › Desktop, off at first, with **In place of**
  Artist or Title. Windows' flyout, macOS's Now Playing, MPRIS (with the
  lyrics in `xesam:asText`) and phones' sessions get it as each line
  starts, at most one a second (two on Linux). Lyrics whose source asks
  for a linked credit, as Better Lyrics and Unison do, stay out, and
  those tracks keep their plain title and artist (#557).
- Control MixMusic from a phone's browser, with nothing to install: turn
  on Control from a phone in Settings › Desktop › Remote control, scan
  its QR code or type its address, and allow the phone. It plays, pauses,
  skips, seeks, sets the volume, shuffle and repeat, plays, moves and
  removes the next tracks, and searches, in MixMusic's colors and
  language. The page isn't encrypted, as the setting says: turn it on at
  home (#560).
- A Comments button beside Lyrics and Queue, and Show or hide the
  comments, open the YouTube comments of the track that plays in a side
  panel, or the now playing sheet's last page on a phone: Top or Newest,
  their replies, likes and the creator's pins and hearts, more as you
  scroll; links open in the browser and times play the track from there.
  A Spotify track shows its recording's. Track info tells how many like
  the track's video on YouTube. MixMusic reads comments only, signed out:
  it posts nothing (#585).
- Settings › Appearance › Player bar and sidebar arranges the window: the
  buttons at the end of the player bar and the sidebar's pages, those
  plugins add too, move and hide as Home's shelves do, each row saying
  how else to reach what you hid, and Reset asks first. Like and
  Dislike, Your mixes and the card of what plays hide too. Swap the
  sides, also in the command palette, puts the sidebar and the queue and
  lyrics panel at each other's side of the window in every layout. The
  panel's edge drags from 220 to 480 px and the sidebar's from 190 to 340
  px, or moves 16 px by the arrow keys, and a double click puts it back;
  the main pane keeps 560 px where it can. Arrange… in the right-click
  menu of the player bar and the sidebar opens it. Edit home and Edit tabs
  now read out each move, hide and reset to screen readers (#588).
- Autoplay learns what you like on this computer, from the plays that
  count, the songs you hear in full, those you skip early and your
  likes, and re-ranks YouTube Music's radios by it. Autoplay plays, in
  Settings › Playback › Sound, leans familiar, balanced or new. After a
  song on this computer autoplay goes on from your own songs. Home can
  add the shelves Picked for you, with a line on each card that says why
  it is there, and Not played lately, and a song's menu can Hide from
  suggestions. All of it stays on this computer and goes with Clear
  history, and a backup carries it (#593).
- Music videos have a Larger view, as wide as the now playing page, a
  Video quality menu, Auto or a height from 144p to 2160p that later
  videos keep, and Lyrics on the video, the line sung over the picture.
  Auto picks up to 1080p for the frame, and a picture that doesn't play
  steps down a height. In Settings › Appearance, the now playing page
  can lie on its cover's colour, a gradient, a blur or its lights, in
  any theme and under the player bar too, and the text and the titles
  can each take a typeface of your own (#602).
- Lyrics have a look of their own in Settings › Playback › Lyrics: a
  size from 75% to 250% for the panel, the now playing page and the mini
  player, lines lined up at the start, the centre or the end, more room
  between them, and the other lines dimmed or blurred around the line
  sung. The view glides to the line sung, a break in the singing shows
  three dots that fill, a duet's singers sit on sides of their own,
  background vocals get a row of their own, romaji lights word by word,
  and lyrics translate into 109 languages, up from 47 (#604).
- Full screen on Windows and Linux too, with F11 (Control-Command-F on
  macOS) or the command palette, and Escape out; and a full-screen
  player, where the song fills the screen with its cover or music video,
  its controls, and a column of its lyrics at a size of their own or of
  what plays next. Open it from the now playing page, the player bar's
  cover, Ctrl+Shift+F (Shift-Command-F), the tray or a double click on a
  music video; its controls fade as you watch, and the display stays
  awake while music plays. The full-screen lyrics have no keys of their
  own now (#605).
- Floating lyrics: the line sung, lit word by word, and the next line,
  in a see-through strip above your other windows, also while MixMusic
  is in the tray. Turn them on in Settings › Desktop, with their text
  size, text and backdrop opacity, and colour. Unlocked, the strip drags
  from anywhere and shows a toolbar under the pointer; locked, clicks
  pass through it. Show, hide and lock it from the command palette,
  global shortcuts, the tray, the mini player's menu and the lyrics
  panel (#607).
- The mini player has three shapes: a slim Strip with no cover, the Bar
  it always was, and a Card led by the cover that also shows the line
  sung now. Pick one in its right-click menu, in the command palette or
  in Settings › On the desktop, or drag its edge into another size; each
  shape keeps its own size, and it opens in the shape you closed it in
  (#608).
- A song can loop a short clip of its own in place of its cover on the
  now playing page, as Spotify's Canvas does, from a plugin that gives
  songs' clips: plugins add a source with `api.clips.addSource`, and
  answer with an https address or a file of their folder. MixMusic keeps
  each clip with the moving covers, and Show songs' clips, in Settings ›
  Playback › Moving covers, names the plugins and what they get (#635).
- Plugins can add sources of lyrics, with `api.lyrics.addSource`: each
  joins Settings › Playback › Lyrics sources after MixMusic's own, as
  "name (plugin name)", where you move it or switch it off, and keeps its
  place while its plugin is off. MixMusic asks it as it asks its own,
  waits 3 seconds at most for it, holds its lyrics to the same checks, and
  credits them as the plugin asks (#636).
- Identify a song… names the song another app, MixMusic or a file plays,
  through AudD or ACRCloud with a key of yours, which Settings › Playback
  keeps in the system's credential store. Open it from the command
  palette, Ctrl+Shift+I, the search box, the tray or a global shortcut:
  it hears this computer, pausing what MixMusic plays meanwhile, the last
  12 seconds MixMusic played, or a file. The song's card plays, queues,
  likes and shares its closest track, and fills the tags of a file;
  Library › Identified keeps the songs named. Only a take you start
  sends sound: up to 12 seconds of it, to the service of your key (#637).
- Identify a song… hears the room through the microphone too, as a song
  in a shop, a car or on another device: Microphone, in the sheet's
  source picker, which is now a drop-down. MixMusic opens the microphone
  only while a take you start runs, and asks for it then: macOS asks
  once, and the sheet's Open settings leads to the system's microphone
  privacy page when it's refused or heard nothing (#638).
- On macOS and Linux, MixMusic connects through the proxy set in the
  system's settings, as on Windows: the proxies and setup script of
  System Settings › Network on macOS, GNOME's or KDE's proxy settings on
  Linux. A change applies within 5 seconds, and yt-dlp and updates go the
  same way. `ALL_PROXY` and `NO_PROXY` now hand the choice to the
  environment too, as `HTTPS_PROXY` and `HTTP_PROXY` do (#639).
- Save, beside Clear in Up next and in the mini player's queue, keeps the
  whole queue, in the order it plays: as a new mix, named from today's
  date, or in one of yours; or as a new or an existing playlist on
  YouTube Music or Spotify, or in several at once with Choose
  playlists…. The toast tells how many tracks went in and why the others
  didn't. The command palette has Save the queue as a mix (#640).
- Entries of Up next can be selected, with Ctrl or Shift and a click,
  Select in an entry's menu, the keyboard, or a finger: the bar adds them
  to a mix or a playlist, or takes them out of the queue (#640).
- Playlists made on YouTube Music, and those saved from an album or
  shared from a mix, take their tracks 50 at a time, and Spotify's 100,
  trying a write again when it fails, and say how many went in (#640).
- Play your own music server: Navidrome or another Subsonic server, or
  Jellyfin. Sign in in Settings › Accounts › Music server, with a
  password or an OpenSubsonic API key, and Library gets a Music server
  pivot of its playlists, albums, artists and shelves, with Shuffle all
  and the songs you starred there. Search shows its songs, albums and
  artists, its tracks play in MixMusic's engine and join the offline
  cache, a like stars the song on the server, and your plays reach it.
  Server quality streams the files as they are, or a smaller transcode
  (#641).
- A mix can keep a YouTube Music playlist in step with it: Keep it in
  step, under the name Share and Save as a YouTube Music playlist ask
  for, or Keep in step with YouTube Music in its More menu. Its adds,
  removals, moves and renames go to the playlist a few seconds later,
  songs added there by you or collaborators come back to the mix as its
  page opens, and Delete can delete the playlist too (#642).
- Play audio as your account, in Settings › Playback › Sound, is now a
  choice: Off, as at first, Only when YouTube asks to sign in, and Every
  track, as the switch was when on. Only when YouTube asks to sign in
  finds each track signed out, as fast as Off, and asks as your account
  once for a track that won't play signed out: one YouTube plays only to
  signed-in viewers or adults, or to a channel's members, or one its
  check of bots stops. While the choice is Off, the toast of such a track
  offers play as your account, which plays that track so once (#644).
- Library › On this computer has Folders, a tile of each folder that
  holds music, whose page lists the folders in it, then its tracks, to
  play together. Your file manager's Open with offers MixMusic for music
  files, without taking any default; files opened so, dropped on the
  Dock icon or given on the command line play as one queue, also in the
  MixMusic that runs. Settings › Playback › Music on this computer leaves
  out folders inside a music folder, the files shorter than a length,
  and songs hidden from their menu with Hide from library. Songs sort by
  Date added, and Reverse order turns any sort the other way (#645).
- Connecting Last.fm walks you through its API account: Settings ›
  Accounts › Last.fm says that making a key needs Last.fm Pro, and points
  to ListenBrainz and Libre.fm when you have none, then has four steps, a
  button that opens Last.fm's page for making a key and what to fill in
  on its form, and where to find the key and shared secret again. The
  block Last.fm shows can be pasted whole, in the API key box. A key or
  secret that isn't 32 letters and digits is refused with a message, and
  a key Last.fm doesn't know, or a secret that doesn't belong to it, is
  told before the browser opens (#646).
- Podcasts: while an episode plays, skip buttons that show their seconds
  sit beside Previous and Next, in the player bar, the mini player and
  the notch, and the arrow keys and Back and Forward move by the same,
  15 and 30 seconds at first, set in Settings › Playback › Speed; Back
  and Forward can be global shortcuts, and macOS's Now Playing skips too.
  Library › Podcasts lists the new episodes of the shows you follow,
  checked every 6 hours, with a count on each show's tile and a
  notification; signed in to YouTube Music, your Episodes for later, and
  an episode's menu saves one there. A show's page lists its episodes
  oldest first, hides those played and searches them, and Remove takes
  an episode out of Keep listening, keeping its place (#647).
- While Skip songs made with AI is on, the songs YouTube labels as made
  with AI, once MixMusic knows it, no longer show in search, Home,
  Explore, artists' pages, other people's playlists and the songs
  suggested for a playlist. Your own lists, the library, albums and the
  queue keep them, dimmed and marked "made with AI", and one you pick
  still plays. The docs now say how long MixMusic keeps YouTube's answer:
  30 days for a labeled song, 24 hours for one that isn't (#648).
- Block an artist from the menu of their page or tile, or from the Block
  artist submenu of any track's menu, so that their songs stay out of the
  queue, radios, autoplay, search, Home and the other lists, as explicit
  songs do with Hide explicit content. The queue passes over them at
  once, whatever "Skip songs you dislike" says, and a song of theirs you
  pick yourself still plays. Blocked artists, in Settings > Playback >
  Sound, lists them with an Unblock button (#649).
- Choose the country of YouTube Music's charts and Home suggestions in
  Settings › Accounts › YouTube Music, signed in or out: your computer's
  region at first. Settings › Playback › Music videos can hide music
  videos, which the queue then passes over though one you pick plays,
  and YouTube Shorts playlists. Plugins' reads leave out what the
  settings hide, explicit songs too (#650).
- Rooms of Listen with friends have a chat: everyone in the room, the
  host too, writes to the others in messages of 500 characters at most,
  replies to one, and reacts with emoji that rise over the song that
  plays on every member's page. The host mutes a guest in the chat,
  beside its Remove and Block, and Show chat hides it all for someone who
  only wants to listen. The chat stays in memory, and goes as the room
  ends (#651).
- Songs play up to 24 semitones lower or 12 higher, by a twentieth of a
  semitone, at any speed, live streams too: Pitch, in Settings ›
  Playback › Speed, the speed button's menu, the mini player's menu and
  the palette's Pitch up, Pitch down and Normal pitch. Keep the pitch
  off lets a song's speed move its pitch too, as a record's does.
  Episodes keep their own pitch, as do Spotify's and cast devices'
  tracks; a sound mood sets its own. Speeds now go from 0.2× to 3× by
  0.01, Slow down stops at 0.2×, and a cast device that turns a speed
  down says so (#652).
- Automix bridges songs too far apart in tempo to match, such as 95 and
  125 BPM, with a loop mix: the song ending loops 4 bars where no one
  sings, the next comes in on a loop of its own with its bass cut, and
  both play at one tempo that glides from the one song's to the other's,
  then the next plays on at your speed. The songs' synced lyrics, or
  lyrics that mark a song instrumental, tell where no one sings. Match
  keys, under Automix, moves the pitch of the song ending a semitone or
  two toward the next one's key when their keys clash, rather than
  shorten the blend. Track info names the loop mix and its bars (#653).
- A Spotify playlist someone else made, whose tracks Spotify shows apps
  none of, can be copied into a mix through a plugin that reads it:
  plugins add a source with `api.playlists.addSource`, and Copy into a
  mix you can extend, on the playlist's page, in its More menu, or in the
  toast of its link pasted signed out, has them read it. Its songs come
  in as an import to review, those of a Spotify ID without a search, and
  the review says how many weren't read. Without such a plugin, the page
  says one is needed, with a way to the marketplace (#654).
- Crossfade runs from 0 to 30 seconds in steps of half a second, where
  it ran to 12 whole seconds: "Tracks overlap by 2.5 seconds." In
  settings.json, `crossfade` keeps the whole seconds and the new
  `crossfadeExact` the exact value, so an older MixMusic still reads the
  file (#655).
- Loudness level, under Even loudness while it is on, chooses the level
  tracks are brought to: -20, -14 (as before), -11 or -7 LKFS. Track
  info names the level (#655).
- Exclusive mode plays each track at its own sample rate wherever the
  device takes it, so 44.1, 96 and 192 kHz files reach a DAC unconverted
  and bit-perfect. A device without the rate gets a higher one of the
  same family, else the nearest, and Track info says what really plays.
  The next track at the same rate follows gaplessly; another rate opens
  the device again after a short gap (#657).
- Exclusive mode on Windows, under Output device in Settings › Playback ›
  Sound: MixMusic takes the device chosen, as a DAC, to itself, so
  Windows doesn't mix or convert the sound, sets its effects aside, and
  plays at the device's own volume where it has one. Track info says
  when a track reaches the device bit-perfect, or what changes it, and a
  device MixMusic can't have alone plays shared, saying why (#658).
- Exclusive mode on macOS and Linux, as on Windows: a Mac's device in
  hog mode, at the track's rate and format, given back as MixMusic lets
  it go, quits, or starts after a crash; on Linux, a sound card's raw
  device, listed while it's on, else the sound server on the same card,
  saying why, and the rate PipeWire plays a card at. The device's own
  volume follows the volume bar (#659).
- Settings › Desktop › Network chooses the proxy: the system's, none, or
  one of your own, HTTP, HTTPS, SOCKS4, SOCKS4a, SOCKS5 or SOCKS5h, which
  comes before HTTPS_PROXY and the system's settings, with a sign-in
  whose password stays in your system's credential store, a bypass list,
  and streams that may connect directly. Test connection says what
  happened, errors that come from the proxy name it, with a way to its
  settings, Track info names it, and IP version keeps to IPv4 or IPv6
  only. Web pages take it from the next start on Windows (#660).
- Settings › Desktop › Network › DNS over HTTPS looks up the names
  MixMusic connects to through Cloudflare, Google, Quad9, AdGuard's
  resolver that filters nothing, or one of your own, where a network
  blocks YouTube or Spotify by DNS. It covers every request, keeps each
  answer for its time to live, and applies from the next connection. A
  resolver that fails fails the request, naming it, with no fallback to
  the system's DNS; yt-dlp and web pages keep the system's DNS (#661).
- A private session, at the top of Settings › Accounts, in the command
  palette and in the tray: while it's on, what you play stays out of your
  history and Stats, YouTube Music, Last.fm, ListenBrainz, Libre.fm, your
  music server and Discord, and what you search stays out of your recent
  searches and Identified, with YouTube Music searched signed out. It ends
  when MixMusic quits, unless you keep it on after a restart; Spotify
  still keeps its own history. Remove from history, in a play's menu in
  Library › History, takes one play out of your history and Stats, and
  plugins read whether the session keeps the plays (#662).
- Audio language, in Settings › Playback › Sound, plays a video that has
  several audio tracks, as dubs, in a language you choose, whatever its
  region, else its original, as before; an audio description never
  counts as a language's. While one plays, an Audio track button by the
  player and the menu of the track that plays list its tracks, marked
  Original, Dubbed, Auto-dubbed or Audio description, and play the one
  chosen from where it is. Track info names it. The offline cache keeps
  each track apart, and downloads take the language set (#663).
- Track info can show an estimate of a YouTube track's dislikes, beside
  its other facts, credited to Return YouTube Dislike, whose numbers they
  are: YouTube no longer gives them out. Show dislike estimates, in
  Settings › Playback › Track info, is off at first, and while it is on
  Track info sends that service the video ID of a YouTube track, and
  nothing else, when it opens (#664).
- Stats and Your year draw a taste map of the artists you played, up to
  60 stars sized by their plays, joined when they are credited on the
  same track or play in one sitting, grouped into coloured
  constellations beside a list you can hover, click and read as text,
  with names, a tip with plays, minutes and links, and arrow-key
  navigation (#665).
- Plugins can open a TCP socket to a port of an app on this computer, and
  to no other computer (`api.net.connect`, with the `localnetwork`
  permission), once you allowed that plugin and that port in a question;
  Settings › Plugins lists the answers and takes them back. A new example
  plugin, OpenRGB lighting, uses it with the theme's accent and the
  analyser's bass to light the keyboards, mice and LED strips OpenRGB
  drives in the cover's colour, beating with the music. MixMusic itself
  sends nothing to OpenRGB (#666).
- A picture or animated GIF of your own behind the app: Settings ›
  Appearance › Background picture takes a PNG, JPEG, WebP or GIF, keeps a
  copy in the data folder (a backup of the settings carries it), and lays
  it under every theme with blur, contrast, brightness, a dim that keeps
  muted text readable, and see-through panels. A GIF loops while the
  window shows (#667).
- Autoplay and Picked for you can carry up to 3 songs of artists like the
  2 you play most, found through MusicBrainz and ListenBrainz and matched
  on YouTube Music by title, artists, version and length, so that a wrong
  version never plays. Find new music through ListenBrainz, in Settings
  › Playback › Sound, is off at first and does nothing while Autoplay
  plays is Familiar: while it is on, those 2 artists' names and genres go
  to the two services, never your history, and nothing is sent in a
  private session (#669).
- Pause or lower the music while another app plays sound, on Windows:
  Pause when another app plays sound, in Settings › Playback › Sound,
  watches the apps that play on the device MixMusic plays on and on the
  communications device, pauses the music after a second of their sound,
  or lowers it to 20% as you choose, with a toast, and Play again when it
  goes quiet plays it again after 3 seconds without sound and no call.
  Your own Pause, seek, skip and play win (#670).
- Pause or lower the music while another app plays sound on macOS 14.2
  and later and on Linux with PulseAudio or PipeWire too: there an app
  counts while it holds a sound stream open, however quiet, as telling
  how loud it plays would mean recording it, so nothing is recorded and
  macOS asks for no permission. MixMusic's own sound, macOS's services,
  Linux's event sounds and the Spotify app while Spotify Connect plays on
  it never count (#671).
- Swipe a song's row sideways, with Shift held or two fingers on a
  touchpad: to the right plays it next, to the left adds it to the
  queue, and in Up next either way takes it out. Taking a song out of
  Up next, by a swipe, the × or the menu, now says so with an undo that
  puts it back (#672).
- On Linux, a toast says when titles, artists, albums or lyrics have
  letters that no installed font draws, for Chinese, Japanese, Korean,
  Thai, Devanagari, Bengali, Hebrew, Arabic, Ethiopic and emoji. It names
  the package for your system (Debian, Ubuntu, Fedora, Arch or openSUSE),
  has a How to fix button that opens Troubleshooting, shows once for each
  kind of letters in a run, and Settings › Desktop › Tell me about missing
  fonts turns it off (#673).
- Keep up to 10 queues and switch between them without losing your place.
  Queues, in Up next's head, the mini player's queue and the phone's
  queue page, lists them with their names and places; each keeps its
  tracks, position, shuffle and repeat. New queue, Rename and Delete,
  Play in a new queue in the menus of tracks, albums, playlists and
  mixes, and New queue and Switch queue in the command palette. All the
  queues come back after a restart, and a backup holds them (#674).
- Lighter effects on battery, a switch in Settings › Appearance › Colour
  and type, on at first: while the computer runs on battery, what moves
  on its own holds still as under Reduced motion (Aurora's lights, Mochi's
  sparkles, Anime's speed lines, the wavy bar, the notch's bars and the
  word-by-word fill), music videos and moving covers wait for their play
  button, dialogs in Aurora and Glasshouse are solid in place of frosted
  glass, and the visualizer and plugin drawings take 15 frames a second at
  most. MixMusic checks the power at start, on waking and every 30
  seconds, and everything comes back when you plug in (#675).
- A song you like, or add to a mix, joins the download of your liked
  songs or of that mix at once, from a heart, a menu, a shortcut or a
  plugin, with no page to open. New **Download songs as you like them**,
  off at first, downloads every song you like from then on (#676).
- Check downloaded playlists for new songs, in Settings › Playback ›
  Downloads, off at first, has MixMusic read each downloaded playlist and
  album every 12 hours while it runs, and at start, once the network is
  up, when the last full check is 6 hours old or more,
  to download the songs added to it on a phone or in a browser before the
  network goes. It reads one at a time, whole, with the requests of the
  playlist's page, about one YouTube Music request for every 100 songs,
  waits while you're offline, on a metered connection, in a private
  session or when YouTube turns requests down, and leaves over a hundred
  new songs, or a gigabyte, for you to ask for, as songs added later does
  (#677).
- Plugins can translate lyrics, with `api.lyrics.addTranslator`, for
  DeepL or an AI with your own key. Once a plugin adds a translator,
  Settings › Playback › Lyrics has a Translate with row: Unison, as
  before, or the plugin's translator, named with its plugin. Only then,
  while Translate is on, do the lines of the lyrics go to the plugin, in
  batches and once for each song; a failure names the plugin. MixMusic
  sends the lyrics nowhere itself. The new Pseudo Translator plugin shows
  the hook (#678).
- Exported songs carry their lyrics: a download's copy holds the lyrics
  kept with it, synced with each line's time where its format has a place
  for them (an MP3's SYLT frame, LRC text in an M4A, Opus, Ogg Vorbis or
  FLAC file) and plain as unsynced lyrics. Lyrics of a source that asks
  for a credit, as Unison's do, stay out. Also write .lrc files, off at
  first, in Settings › Playback › Downloads, writes beside each copy a
  .lrc file of it, with the words' times where the lyrics have them
  (#679).
- A YouTube Music or Spotify track can play a file of your own: Play my
  own file…, in its menu, searches the music on this computer, and the
  file plays for that track wherever it shows, in MixMusic's own engine.
  The track keeps its service ID, so its likes, plays and scrobbles stay
  with it, and a file that changed or is gone gives way to the stream.
  When a stream fails, or the network is gone and the track isn't
  downloaded, the one file of this computer that is the same song plays
  by itself: Use my own files when a stream fails, in Settings ›
  Playback › Music on this computer, is on at first. Your choices are in
  `local-copies.json`, which a backup's Library part carries (#680).
- Your year opens the current year once it has 30 days with plays,
  before December too, and says it is the year so far: "So far in
  2027 you played...", the chip "2027 so far", and its cards, with the
  days they cover (#681).
- Settings › Desktop lets you choose how the Discord status looks: its
  activity (Listening, Playing, Watching or Competing), what the member
  list shows beside your name, two buttons that lead to the track, the
  artist, the album or a link of your own, the large and the small
  picture (the cover, the artist's picture, the service's badge or an
  image of your own) with what each says as it is hovered, and the
  `{speed}` and `{quality}` placeholders. On Linux, more packaged Discord
  clients are found. In Settings › Accounts, **Show what plays now on
  Last.fm** turns off the now-playing update and keeps scrobbling, and
  scrobbles older than the 13 days Last.fm takes are dropped, with the
  ignored ones logged (#682).
- YouTube Music episodes download, to hear them offline: Download in an
  episode's menu, and Download episodes in a show's More menu, on the
  queue songs use. Library › Podcasts lists them under Downloaded,
  sorted by the day released, the title or the length, and they play
  offline from where you left them, with their chapters. Delete once
  played, in Settings › Playback › Downloads, removes one once it counts
  as played, and is off at first. Episodes of hours play and download
  with memory bounded, and stay out of the offline cache (#683).
- Add another Google account to YouTube Music without signing out:
  **add account** in Settings › Accounts keeps each session beside the
  others, the Account and channel row lists all their accounts and
  channels, grouped by email, and the picture of the one in use, in the
  top bar, or **Switch YouTube Music account** in the palette, switches
  at once. Each session signs out on its own, or **sign out of all**; a
  session YouTube ends is marked on its rows, and one imported from a
  browser is read again from it, once, when it's the same account
  (#684).
- The mini player can show the music video. With Video in the mini player
  on in Settings › On the desktop, the cover of its bar and card plays the
  picture, muted and in time with the sound, and a Video button turns it
  into a small video window you can resize, with its controls on hover and
  Lyrics on the video over the picture. It is off at first. A pin beside
  its close button, Keep on top, lets the mini player go behind other
  windows, and Settings › On the desktop's Keep on top now says so (#685).
- A song with an official music video can show its picture, muted, over
  the song's own sound, in place of its cover: turn on Show the music
  video of songs in Settings › Playback › Music videos, off at first. The
  video comes from YouTube Music data Google doesn't document, so where
  that changes or is missing the song keeps its cover. The video button
  picks the cover or the picture for each song (#686).
- On a phone or a tablet, the line of synced lyrics sung now stands out
  by its size too: the other lines are a little smaller, those still to
  come fainter, and each line grows smoothly as the song reaches it
  (#1057).
- HE-AAC files on this computer play: the spectral band replication of
  HE-AAC v1 and the parametric stereo of v2, in `.m4a` and other MP4
  files and in `.aac` files, signalled in their config or only in their
  frames, at twice the rate of their core. They no longer count as
  skipped, and Track info names them HE-AAC or HE-AAC v2 (#1090).
- Exclusive mode on Android 14 and later: with a USB DAC plugged in,
  Settings › Playback offers it in Output device, and MixMusic plays to
  it bit-perfect, each track at its own rate and bit depth where the DAC
  takes them, with no mixing, no conversion and none of the phone's own
  effects. The phone's volume buttons set the DAC's own volume. Track
  info says "bit-perfect", or why not, as on computers. Unplugging the
  DAC goes back to the phone; Android before 14 plays as before (#1198).
- Track info draws the spectrogram of a file's audio, on a computer and
  on a phone, and says in a line under it what the audio really holds:
  all of its band, or a sharp edge well below half its sample rate, as a
  FLAC, ALAC, WAV or AIFF file made from an MP3 or AAC file has ("cuts off
  at 16.9 kHz, as an MP3 of about 128 kbit/s does"), or nothing above 22
  kHz in an upsampled hi-res file, or a gentle roll-off, as old analogue
  recordings have. A 24-bit file whose lowest 8 bits are always zero is
  told to hold 16-bit audio (#1199).

### Changed

- Play audio as your account asks as the brand channel you chose under
  Account and channel, by telling yt-dlp its data sync ID, and drops the
  streams found as the former account or channel when you switch. yt-dlp
  can't be told which Google account of the session to ask as, so while
  you use another one than the first, tracks are asked for signed out,
  the switch's row in Settings says so, and the one-time offer is made
  only for the first account (#643).
- Crossfades keep their loudness: the track fading out follows a cosine
  and the one fading in a sine, so the middle of a fade no longer sags
  about 3 dB for two unlike songs. Every crossfade sounds a little fuller
  in the middle, on purpose (#655).
- Even loudness turns quiet tracks up too, by 6 dB at most, where it
  only turned loud ones down: at the default level of -14 LKFS, a
  recording at -22 LKFS now plays at -16 LKFS. Quiet tracks get louder
  after the update, on purpose; Track info says how far a track is
  turned up, and a higher Loudness level turns more tracks up (#656).
- A peak limiter after the equalizer, the effects and Volume levelling,
  and before the volume, holds every sample just under full scale, so a
  track turned up, an equalizer boost or two loud songs overlapping
  never clip. It reacts at once and lets go over 80 ms, delays nothing,
  and leaves a track that needs nothing as it is. So a crossfade no
  longer turns both songs down halfway: two unrelated songs keep their
  full loudness through it (#656).
- The install steps for Android lead with the APK of your device's chip,
  `-arm64-v8a.apk` for nearly every phone: about 70 MB, where the APK for
  every chip, which holds all three chips' code, is larger (#1078).
- The Android APK for every chip, `mixmusic-<version>-android.apk`, is a
  third of its size to download, about 70 MB rather than 206 MB: its
  libraries are compressed, and the installer keeps its own chip's alone
  (#1078).
- MixMusic takes about 7 MB less space once installed, and each chip's
  Android APK is about 7 MB smaller: the translations into 20 of its
  languages are compressed in the app (#1078).

### Fixed

- On a phone, a search's songs and videos show their titles and artists,
  not only their "e": a row leaves out the album's and the plays'
  columns, and its plays follow the artists (#1027).
- On a phone, More, Library, Search and Settings no longer draw a frame at
  every refresh of the screen while nothing on them changes, up to 120 a
  second, which kept the phone busy and warm and slowed it down (#1028).
- On a phone held upright, the full-screen lyrics fill the screen: the
  cover shows small at the top beside the title and the artist, and the
  lyrics take the whole width under them, in lines sized to fit, rather
  than a narrow column beside the cover that broke words apart. The
  system's bar goes while they show (#1031).
- On a phone, a page's title shows once, in the system's bar at the top,
  rather than again as the page's own heading just under it, which also
  cut the welcome page's title short. Pages keep their chips (#1032).
- While a song plays from the Spotify app, its lyrics lit word by word no
  longer jump back near the end of each line, and each line starts from
  its first word: a line comes at its time rather than with the device's
  next report, once a second (#1034).
- On a phone, a search typed after clearing the box searches what was
  typed, rather than putting the last search back: the keyboard's search
  key chose the recent search the box suggested while it looked empty
  (#1035).
- On a tall phone, the now playing sheet fills the screen: the title, the
  seek bar and the buttons sit at its foot and the cover in the middle of
  the room above them, rather than all at the top over an empty foot
  (#1036).
- On a phone or a tablet, dragging the now playing sheet's seek bar seeks
  where the finger goes, rather than sliding the sheet toward the lyrics
  (#1038).
- On a phone or a tablet, the rows and tiles under a finger scrolling a
  list no longer light up one after another and show their buttons, as
  under a computer's pointer (#1040).
- On a phone or a tablet, Spotify signs in with the web session of
  MixMusic on your computer, paired by remote control, once you allow it
  there, as YouTube Music does. The phone's own sign-in window showed
  Spotify signed in but never signed MixMusic in, as a phone reads no web
  view's cookies; it no longer shows there, nor a browser's sign-in
  (#1041).
- On a phone, Settings › Playback offers Spotify tracks the two ways a
  phone plays them, on Spotify Connect and from YouTube Music, without a
  computer's third, turned off with a computer's reason that named
  WebKitGTK on Android (#1048).
- The speed menu holds still while its slider changes the speed: the
  speed button under it kept changing width with each speed, 3× or 1.65×,
  and the menu, which hangs from it, jittered across (#1051).
- On a phone or a tablet, synced lyrics scrolled ahead to read the lines
  to come stay there for ten seconds, not four, before they follow the
  song again: they went back to the line sung while still read (#1053).
- On a phone, the equalizer's Preset, the colour file's and the
  headphones' rows put their controls under their words, as the other
  settings do: their descriptions showed one letter a line, squeezed
  beside the controls (#1062).
- Switching the tabs of Settings, the Library, Explore or the Marketplace
  keeps the page's title and its tabs still, on a phone and a computer:
  only the tab's content fades in, where the whole page slid or faded in
  before (#1063).
- The parts SponsorBlock marks are skipped again, as the settings ask:
  since 0.5.12 they played, though the seek bar marked them, as the
  player never handed them to the audio engine (#1064).
- On Android, the playback notification's small icon is MixMusic's mark
  in one colour, which the status bar and the notification tint as they
  do other apps': the coloured app icon there showed washed out, and
  didn't follow a light or dark status bar (#1073).
- A song that started on the stream found signed out casts: a cast device
  was told its audio couldn't play there (#1083).
- Last.fm takes loves only from an API key whose account has Last.fm Pro
  since 1 December 2026. When it refuses one, MixMusic now says so once
  and sends no more, where it failed each like silently; scrobbles go on
  (#1091).
- On a phone, Colour and type's rows stay inside the screen: a colour
  file of your own shows its path and Choose side by side in the row,
  rather than Choose past its edge, and the typeface's Titles menu goes
  under its Text menu, rather than off the screen (#1104).
- Phones no longer show Colours from a file, whose pywal, matugen and
  file of your own work on computers alone, with paths in MixMusic's own
  folders that nothing there writes: a phone wears the theme's colours,
  though one set a file before (#1105).
- On a phone, or a tablet without a keyboard, texts name no keys: Edit
  home, Edit tabs, Lyrics sources and Manage tags tell to drag a row,
  with no Alt+Up or Alt+Down, the zoom names no Ctrl+=, the skips of
  episodes no arrow keys and the timing of the lyrics no Shift. They show
  again once a keyboard is attached. The import of playlists no longer
  asks to drop files on a phone's window, and a phone's Settings ›
  Appearance has no Icons only in the sidebar, as its tabs along the foot
  take the sidebar's place (#1106). Lyrics size tells of the now playing
  sheet, where a phone shows the lyrics, rather than the panel and the
  mini player, which it has none of (#1118).
- An MP3 whose tags hold a cover of over a megabyte, as some downloaders
  embed, lists in the library and plays, rather than being skipped as
  holding no audio. Settings › Playback › Music on this device tells how
  many files it skipped, as a computer's folders do (#1107).
- An MP3 with something between its ID3 tag and its first frame, as zero
  padding outside the tag or a second tag, lists in the library and
  plays, rather than being taken for AAC and skipped (#1116).
- On a phone, and in a window as narrow, every row of the settings stays
  inside the screen: Lyrics timing's slider shortens beside its field,
  the equalizer's Preset menu beside Save as… and the output device's
  menu beside its button, the equalizer's ten bands share the row, a
  segmented choice's long labels wrap, as the Spotify sign-in method's
  do, and the Discord status's preview fits the row, rather than run
  past its edge (#1117).
- A track played as your account that starts on the stream found signed
  out, as 0.5.13 made it start at once, opens in the player: its address
  wasn't one the player could open, so it couldn't start from it (#1127).
- Exclusive mode on Windows gives a device with a volume of its own its
  level and mute back as MixMusic quits, and after a crash as MixMusic
  starts next, rather than leaving it at MixMusic's volume (#1152).
- Leaving a room while MixMusic comes back to it, after its host
  stopped answering, no longer crashes MixMusic (#1171).
- A MixMusic that starts, such as a second copy, no longer deletes the
  file of cookies another one is using to find a stream as your YouTube
  Music account, which made that track play signed out (#1172).
- A cast device that answers late, and only in part, shows among the
  devices to cast to: MixMusic asks it for the rest at once, rather than
  only halfway through its look for devices, and missed one that
  answered after that.
- A cast device that goes on to the next song by itself just as MixMusic
  adds songs to its queue plays it on: MixMusic took the end of the song
  before for the end of the queue and loaded the next one again, or
  missed that the device couldn't play it.
- A phone's page of the computers to control looks for them again every
  few seconds while it shows: a computer that turned remote control on
  after the page opened, or one a look missed, showed only once the page
  was opened again.
- Make host works for a guest who just joined the room, or came back to
  it: the host's ask that they host it, or that they try the computer it
  moves to, could be lost then, and the room stayed where it was after a
  while.
- A song of your music server that came whole joins the offline cache
  even when it stops just as its last bytes come: now and then it
  didn't, and played from the server again next time.

## [0.5.13] - 2026-12-06

MixMusic for iPhone, iPad, and Android phones and tablets, on MyGo
0.11.0 (#882): its pages laid out for a phone, a sheet of what plays,
and two panes on a tablet (#889, #890, #892), music that plays on with
the screen locked (#888), touch, swipes and haptics (#891, #912, #910),
the music on the phone (#902), downloads (#905), and remote control of a
computer (#900, #982). Each release has Android APKs, one for every chip
and one for each (#894, #1012), which Settings › About updates (#906).
MixMusic runs on Android TV and Google TV, from its home screen, with
the remote (#1013, #1014). Choose which music services MixMusic shows
(#951), control it over HTTP from a Stream Deck or a script (#591),
play a show's episodes forward in time (#589), and get lyrics from more
sources (#636). With Play audio as your account on, a track you play
starts at once (#955). MixMusic 0.3.0 and later offer this version in
Settings › About, except the Linux x64 copies of 0.5.6, which don't
start: install it from the release page.

### Added

- A show's episodes play forward in time: starting one from its show's page
  or its tile queues the episodes that came out after it, leaving out those
  you heard. A queue that ends on an episode adds the show's next newer
  episode you haven't heard, with Autoplay on, and plays it, rather than
  stopping (#589).
- Programs on this computer can control MixMusic over HTTP: a Stream Deck
  plugin, a macro or a script plays, pauses, skips, seeks, sets the volume,
  shuffles, repeats, likes and plays a track of the queue, with a token in
  `control.json`, and streams the whole state as it changes (#591).
- Added lrc.red, Spotify (with a Spotify web session), QQ Music, and
  YouTube description/comment lyrics providers, multi-result lyrics
  search with source filters and line previews, and Under/Above/Only
  display modes for embedded bilingual translations (#636).
- On phones and tablets, MixMusic saves the queue, where episodes were
  left and the settings as it goes to the background, and comes back to
  the page it showed, scrolled as far, if the system ended it there
  (#886).
- On phones and tablets, YouTube Music's tracks play through YouTube's
  player API, with no yt-dlp. A track only yt-dlp finds, as one made for
  children, says it can't play there yet, and Settings shows no yt-dlp,
  5.1 surround or audio as your account (#887).
- On phones and tablets, music plays on with the screen locked and in other
  apps, and the lock screen, the notification, headphones and Bluetooth
  control it. A phone call pauses it, and it plays again after; unplugged
  headphones pause it (#888).
- On phones, and in windows as narrow, MixMusic shows its pages across the
  whole screen, with tabs along the foot for Home, Search, Library and
  More, and a player bar of one row above them, which opens now playing.
  Pages slide in under the system's bar, which leads back (#889).
- On phones, the player bar opens a sheet of what plays: the cover, the
  seek bar and the controls, then the lyrics and the queue a swipe away.
  The full-screen lyrics open from it, and a swipe down closes it (#890).
- On phones and tablets, a tap plays a track and holding it opens its
  menu, each row shows its menu button, tiles show their play button,
  and a finger pulls a page to refresh it with the system's own spinner
  (#891).
- On tablets in portrait, and in an iPad's Split View, MixMusic shows two
  panes: the rail folded to its icons and the page, over a player bar that
  fits them. The lyrics and the queue open as the now playing sheet. In
  landscape, a tablet shows the computer's layout, and a turn keeps the
  page and its place (#892).
- The now playing sheet of phones and tablets sets the speed and the
  sleep timer (#892).
- On phones and tablets, Settings and the command palette leave out what
  belongs to computers: the On the desktop section, global shortcuts, the
  mini player, keeping the window on top, the backups, casting and
  Listen with friends, and the buttons that open MixMusic's folders.
  Reset settings is in About, and a file is shared where a computer shows
  it in its folder (#893).
- MixMusic for Android phones and tablets: each release has APKs for
  Android 8 and later, signed with MixMusic's own key, so that the next one
  installs over it (#894).
- On phones, MixMusic stays upright, as a music player is held. Tablets,
  and foldables once open, turn every way (#895).
- On an iPad, Split View, Slide Over and Stage Manager resize MixMusic
  without losing its place: the page, the field being typed in, an open
  dialog and the now playing sheet stay as they were (#896).
- On Android tablets, MixMusic follows split screen and free-form windows
  as they are resized, a change of the screen's density, and a move to a
  connected display, laying the window out again without starting over
  (#897).
- A keyboard attached to an iPad or an Android tablet runs MixMusic's
  shortcuts, with Command on an iPad, where they read as ⌘K. Their keys
  show once a keyboard is attached, and stay out of a screen that only
  fingers touch (#898).
- On phones and tablets, signing in to Spotify with your Client ID opens
  Spotify's page in a window of MixMusic, which closes once you agree,
  rather than in the browser (#899).
- On phones and tablets, More › Remote control lists the computers with
  remote control on, to pair with and control. A computer the phone
  doesn't find, as from an iPhone, is added by the address its Settings ›
  Desktop › Remote control now shows, which stays the same from start to
  start (#900).
- A phone or a tablet signs in to YouTube Music with the sign-in of
  MixMusic on your computer, paired by remote control: the computer asks
  you first, and hands it over once you allow it there (#901).
- MixMusic plays the songs on a phone or a tablet: on Android those of the
  device's Music folder, once you allow it, and on iPhone and iPad those of
  MixMusic's folder in the Files app, where Add songs copies more. Library
  › On this device shows them (#902).
- On phones and tablets, each text field brings the right keyboard: the
  search box a Search key, addresses the keyboard of addresses, codes of
  digits the digits, and keys and tokens no corrections or capitals (#903).
- On phones and tablets, the picture of music videos and albums' moving
  covers play: on a phone in the now playing sheet, in place of the cover
  (#904).
- On phones and tablets, downloads wait for Wi-Fi unless Download on
  mobile data lets them go on, and on iPhone and iPad they stay out of
  iCloud's backup (#905).
- On Android, Settings › About says a new version is out, and offers its
  APK, which installs over this copy (#906).
- On Android, MixMusic's icon is its rings, which launchers fit to their
  shape, and Android and iPhone show the rings on black while it starts
  (#908).
- The README, Getting started and the website tell how to install
  MixMusic on Android phones and tablets, and how to build it for an
  iPhone or iPad on a Mac with a free Apple ID (#909).
- On phones, a small tick plays under the finger as a track is liked, a
  row of the queue moves or the sleep timer is set (#910).
- On phones and tablets, Share opens the system's share sheet with the
  link, or with the image of a song, an album, a playlist, the lyrics'
  lines or a recap (#911).
- On phones and tablets, a finger swipes a song's row to like it, or to
  play it next or add it to the queue (#912).
- On iPad, the mini player opens in a window of its own, beside
  MixMusic and other apps in Split View, Slide Over or Stage Manager
  (#913).
- On phones and tablets, Data saver on mobile data, in Settings ›
  Playback, plays songs and music videos at data saver's quality over
  mobile data, whatever Quality says (#914).
- VoiceOver and TalkBack read the name of an album's, an artist's or a
  playlist's page as it shows, and every control of a phone's and a
  tablet's pages has a name (#915).
- On phones, the full-screen lyrics turn with the phone on its side, for
  longer lines across the screen; closed, MixMusic is upright again
  (#916).
- A music video's or an upload's cover shows in the largest picture
  YouTube keeps of it, on the now playing page, the video page, the lyrics
  stage, the mini player, notifications, the system's media controls and
  the covers downloads and exports keep, where lists and tiles keep the
  small one, so scrolling asks YouTube for nothing more. A still with
  black bars is cropped to its picture before its centre square is cut
  (#919).
- You can move the offline audio cache to another folder, merge it with
  the downloads folder, and set its size to any custom limit up to 1 TB
  or to Unlimited in Settings › Playback › Offline cache (#946).
- Settings › Accounts › Music services turns Spotify or YouTube Music
  off, and a new install asks which to show at its first start (#951). A
  service that's off leaves Home, search, the library and its sign-in.
  With Spotify off, MixMusic sets up neither its player nor its DRM, and
  the Spotify songs you saved play from YouTube Music.
- iPhone and iPad find the computers with remote control on by themselves,
  by Bonjour, once you let MixMusic use the local network, as Android and
  the computers do (#982).
- An APK for every chip: `mixmusic-<version>-android.apk` holds them all,
  and `-arm64-v8a.apk`, `-armeabi-v7a.apk` and `-x86_64.apk` one each, so
  MixMusic installs on phones with a 32-bit Arm chip and on Chromebooks
  too. Settings › About offers the APK of the phone's own chip (#1012).
- MixMusic on Android TV and Google TV: each release has TV APKs,
  `mixmusic-<version>-android-tv.apk` for every chip and one for each, and
  MixMusic shows on the TV's home screen, with its banner (#1013).
- On Android TV and Google TV, the remote's arrows move the focus from
  one control to the next, and its OK presses what has it. The focus shows
  wider there, to see from across the room (#1014).
- Settings › Desktop › Show what plays on Discord has a **Listening to**
  template that overrides what Discord shows after "Listening to", using
  the same placeholders as the status lines (such as `{title}` for the
  song's title), or custom text. Empty at first, so Discord keeps showing
  MixMusic's or your own application's name.
- Spotify sign-in with a web session (`sp_dc`) in Settings › Accounts ›
  Spotify, via an in-app sign-in window, an isolated Firefox or Zen
  profile, browser cookie import, or a pasted `sp_dc` cookie, with a
  Sign-in method switcher alongside Client ID (Developer API). Uses
  Spotify's Pathfinder GraphQL API for full search, Home shelves, artist
  pages, library and playlists, played via YouTube Music.

### Changed

- MixMusic is built on MyGo 0.11.0, which lets it run on phones and
  tablets later. On the desktop, a menu longer than the window scrolls
  inside it, as the sleep timer's and the speed's do in a short or zoomed
  window, a finger scrolls on Windows touchscreens, and Arabic and
  Persian marks sit where their letters place them. On KDE Plasma, show
  or hide MixMusic's tray icon once more, as it now keeps its name across
  launches. The Windows installer puts MixMusic in a folder of its own
  when the folder you choose holds other files (#882).
- On phones and tablets, MixMusic lets go of the artwork and moving covers
  it doesn't show as the system runs short of memory, and draws no blur
  or glow, which cost the battery (#907).

### Fixed

- With Play audio as your account on, a track you play starts at once, as
  it does signed out, rather than after yt-dlp's few seconds: it plays the
  audio found signed out, if that comes first, and plays as your account
  from its next play, as the tracks after it in the queue do. yt-dlp also
  asks YouTube less as your account, so that audio comes sooner (#955).
- On macOS, MixMusic starts without four errors about the media keys, and
  Settings › Desktop no longer shows a Media keys switch that did nothing
  there: the media keys reach MixMusic through Now Playing, as the buttons
  of headphones do.
- On a phone, a row of the settings puts its control under its title and
  description, which take the row's width, rather than squeezing them
  into a narrow column; a switch stays beside its title (#978).
- A click on a button of the mini player's panels, such as Queue or Why
  it couldn't play, no longer goes nowhere when a track shows as it's
  pressed.
- A guest whose room got a new code, whose preview ended, who was
  removed, or whose room ended, as it still sent the host something, is
  told why, rather than that the host stopped answering.
- A room that many guests join at once, as one that moved to another
  host, keeps them all: a busy host told each the guests that joined, one
  list after another, and dropped those it fell behind with, as if their
  connection were slow.
- Scrobbles and listens waiting since the network went now go as soon as
  it comes back, even when it comes back while a send is failing; they
  waited for the next try, up to a few minutes later.

## [0.5.12] - 2026-11-19

Listen with friends: rooms on your network play the host's music in
step, joined by a code or a link, and friends anywhere join from an
invite link (#561, #562, #734). MixMusic comes in 66 languages besides
English, Arabic, Hebrew, Persian and Urdu laid out right to left, and
you choose its language (#559, #564, #800). Choose and order the lyrics
sources (#566), pick another source or edit the lyrics (#598), move them
earlier or later (#610), and find words in them (#603). Skip what
SponsorBlock marks (#548), play and shuffle all of an artist's songs
(#543, #572), and scrobble to ListenBrainz and Libre.fm (#568, #599).
The equalizer gets presets of your own, sound effects, reverb and echo,
and a correction of your headphones from AutoEq (#615, #546, #616).
Albums play without gaps, and with Crossfade off the next song starts on
the next sample (#601, #600). Cast to DLNA and FCast devices and speaker
groups, the songs on this computer too (#617, #556). Import and export
playlists (#613), keep your mixes in folders, your own order and tags
(#611, #587, #612), set a sleep timer (#594), and back up the library
(#592). Stats keep every play (#545). MixMusic 0.3.0 and later offer
this version in Settings › About, except the Linux x64 copies of 0.5.6,
which don't start: install it from the release page.

### Added

- Reverb and Echo, in Settings › Playback beside the equalizer. Reverb
  plays the music in a room: a small room, a hall, a plate or a large
  space, from about 0.6 to 4 seconds, each with its own pre-delay and
  its own fall of the high notes, at a Mix from 0 to 100%. Echo repeats
  the music, with three presets, a slapback, a quarter note and a long
  tail, and a Time from 20 to 2,000 ms, a Feedback up to 90% and a Mix of
  its own. Both play after the equalizer, glide without a click, do
  nothing at all when off, stop with Sound effects, and work on 5.1. A
  seek, or playback stopping, clears what still rings; the next track
  lets it ring out (#546).
- Skip the parts SponsorBlock marks, in Settings › Playback › Skip parts
  of videos, off at first, passes over the intros, sponsor reads and
  parts without music of music videos, uploads and episodes, as
  SponsorBlock's community marks them, with a box for each of its 9
  kinds: Non-music parts, Sponsor and Self-promotion are ticked at
  first. A part at the start is passed over with no gap, a toast tells
  of each one skipped, with undo, and every seek bar marks them, in a
  colour for each kind, with the highlight, which Jump to the highlight
  plays from. Skipped parts count for nothing in plays and Last.fm
  scrobbles. Only the first 4 characters of a hash of each video's ID go
  to SponsorBlock, whose data is under CC BY-NC-SA 4.0 (#548).
- Songs on this computer cast to Google Cast devices, in every kind the
  library plays, with their cover on the device's screen: a FLAC file
  beyond 96 kHz and 24 bits, or a WAV file of floating-point samples,
  says why it doesn't play there. Renderers and FCast receivers show the
  covers of these songs too, and the device fetches a song's file only
  while it plays there or comes next. Groups of Google Cast speakers show
  in the cast menu and the mini player's Cast section as one device, with
  "Speaker group" in place of a model. A paired computer's page has
  **move here**, which brings its queue, track, position, shuffle and
  repeat to this computer and pauses it there, its files matched to this
  computer's as **Move to …** does; and Shuffle, Repeat, Mute, Like and
  Output device, which picks one of its sound outputs or a cast device it
  found, with its next 40 tracks in place of 20 (#556).
- The words of the interface are messages of a catalog,
  `locales/en.json`, ready for translations, with **Language** first in
  Settings › Appearance: **System**, the default, takes the first of the
  computer's preferred languages MixMusic has, or else English, which is
  all it has so far. CI checks the catalog, and a test shows the pages in
  MyGo's pseudo-language to catch English left in the code (#559).
- Listen with friends: start a room in the cast button's menu, or in
  Settings › Desktop, and friends on the same network join it with its
  6-character code or its invite link, see who hosts, what plays and
  how many listen, and hear what you play, in step, on their own
  computers, within about 50 ms. The code is never sent; 5 wrong ones
  make a computer wait a minute, and 30 in a minute the whole room. The
  host removes or blocks a guest, and New code shuts out one that comes
  back under a new name; a guest that drops off comes back by itself,
  and gets its own queue back as it leaves. Your audio is never sent:
  each computer plays the same track from where it can (#561).
- Friends outside your network join your room: turn on Let friends
  outside this network join on its page, and MixMusic asks your router
  to forward the room's port by UPnP, NAT-PMP or PCP, and the invite
  link carries your router's address, your IPv6 address, or one you type
  for invites, as a VPN's. There is no server: friends reach your
  computer directly. The page says what was set up, or why it can't be,
  as behind your provider's router; a web link opens the room for chat
  apps that don't open mixmusic:// links. Join a room takes a link, or
  an address and a code, and a guest that drops off tries to come back
  for 15 minutes (#562).
- Settings › About names the people who translated the language it shows,
  or fixed its translation, as Simplified Chinese's translator; a
  translator adds their name to the language's file (#564).
- With MixMusic in Urdu, share, recap and lyrics cards set Urdu in
  Nastaliq, the hand Urdu is read in, when the computer has a Nastaliq
  font: Noto Nastaliq Urdu, which macOS has and Linux distributions
  package, or Windows' Urdu Typesetting, from its Urdu supplemental
  fonts (#564).
- The Windows installer speaks 46 of MixMusic's languages, as German,
  Arabic, Japanese and Brazilian Portuguese, and picks the one Windows
  shows; macOS lists them for the app in System Settings, and asks for
  the local network and Spotify's audio in them. Japanese and Chinese
  also take MyGo's own words for menus and controls (#564).
- MixMusic in Hindi, Bengali, Indonesian, Portuguese (Brazil), Russian,
  Urdu, Hausa and Amharic: choose one in Settings › Appearance › Language,
  or keep **System** on a computer that prefers it. A machine translated
  them, so some words may be wrong: Settings › About says so in each and
  asks speakers to help fix it (#564).
- MixMusic in Spanish, French, German, Italian, Portuguese (Portugal),
  Korean, Turkish and Vietnamese: choose one in Settings › Appearance ›
  Language, or keep **System** on a computer that prefers it. A machine
  translated them, so some words may be wrong: Settings › About says so in
  each and asks speakers to help fix it (#564).
- MixMusic in Thai, Polish, Czech, Hungarian, Romanian, Galician, Arabic,
  Hebrew and Persian: choose one in Settings › Appearance › Language, or
  keep **System** on a computer that prefers it. A machine translated
  them, so some words may be wrong: Settings › About says so in each and
  asks speakers to help fix it (#564).
- MixMusic in Chinese (Traditional), Japanese, Swedish, Dutch, Danish,
  Norwegian Bokmål, Finnish and Greek: choose one in Settings › Appearance
  › Language, or keep **System** on a computer that prefers it. A machine
  translated them, so some words may be wrong: Settings › About says so in
  each and asks speakers to help fix it (#564).
- MixMusic in Bulgarian, Ukrainian, Croatian, Lithuanian, Slovak, Serbian,
  Slovenian and Latvian: choose one in Settings › Appearance › Language,
  or keep **System** on a computer that prefers it. A machine translated
  them, so some words may be wrong: Settings › About says so in each and
  asks speakers to help fix it (#564).
- MixMusic in Estonian, Malay, Catalan, Filipino, Basque, Swahili, Marathi
  and Gujarati: choose one in Settings › Appearance › Language, or keep
  **System** on a computer that prefers it. A machine translated them, so
  some words may be wrong: Settings › About says so in each and asks
  speakers to help fix it (#564).
- MixMusic in Telugu, Tamil, Nepali, Malayalam, Sinhala, Khmer, Kannada
  and Azerbaijani: choose one in Settings › Appearance › Language, or keep
  **System** on a computer that prefers it. A machine translated them, so
  some words may be wrong: Settings › About says so in each and asks
  speakers to help fix it (#564).
- MixMusic in Kazakh, Georgian, Punjabi, Uzbek, Albanian, Armenian,
  Macedonian and Burmese: choose one in Settings › Appearance › Language,
  or keep **System** on a computer that prefers it. A machine translated
  them, so some words may be wrong: Settings › About says so in each and
  asks speakers to help fix it (#564).
- A music video's lyrics that are its song's, from LRCLIB, keep time with
  the video: MixMusic compares the two recordings' audio on your
  computer, finds where the song starts in the video, and moves the
  lines there, so a video that opens with a scene gets its lyrics in
  time, and one longer only by its outro keeps them synced. The first
  play says "Timing these lyrics to the video…" for a few seconds, then
  the lyrics switch in place, with a note such as "Timed to this video
  (+29.1 s)", remembered for 180 days. Settings › Playback › Lyrics
  turns Time lyrics to music videos off (#565).
- Settings › Playback › Lyrics lists the lyrics sources, a row each with
  a switch and what the source gets. Drag a row, or press Alt+Up and
  Alt+Down on it, to change the order MixMusic asks them in, switch off
  a source it should never ask, and reset to default to put them back.
  Prefer word-by-word lyrics has lyrics timed word by word from a lower
  source win over lyrics timed line by line from a higher one. Of two
  sources with plain lyrics, the longer now wins, and No lyrics found
  offers try again whenever a source couldn't be reached (#566).
- YouTube captions, a new lyrics source, last by default, shows the
  timed captions of the video that plays, for live versions and uploads
  no lyrics service has, never those YouTube makes from speech. Caption
  language chooses their language. A podcast episode of YouTube Music
  shows its captions under its details as a timed transcript (#566).
- LRCLIB's lyrics light word by word where LRCLIB has their words timed
  (#566).
- Scrobble to ListenBrainz, or to a server of your own that speaks its
  API, such as Maloja, beside Last.fm or without it: Settings › Accounts
  › ListenBrainz takes your user token and, optionally, the server, whose
  plain http address works on your local network alone, with a warning
  that the token travels unencrypted. Listens count by Last.fm's rules,
  wait while the server can't be reached or refuses the token, and go up
  to 1,000 at a time. Send likes as loves, off at first, sends your likes
  to Last.fm and to ListenBrainz as loves (#568).
- Moving covers: with Show moving covers on, in Settings › Playback or
  the command palette, a GIF cover moves in the now playing page's
  sleeve, pausing with the music, and in the head of a mix's page.
  Change cover… takes a GIF, kept as its centre square of at most 600
  pixels beside a still of its first frame, which tiles show. A GIF a
  music file holds, or a cover.gif beside it, moves too. Elsewhere, while
  your system asks for less motion, and for a GIF over 24 MB decoded,
  the still shows. Albums' own looping clips wait for a source of them
  (#569).
- Your mixes keep the order you put them in: drag one onto another in
  Library › Mixes or the sidebar's Your mixes, or press Alt with the
  arrows on it, while they show in Your order, searched or not. Changing
  a mix no longer moves it first, and a new mix goes first. They start
  in today's order, so nothing moves as you update (#587).
- Library › Mixes has a search and a Sort: Your order, Recently changed,
  Recently added, Title and Track count, each way, kept in
  settings.json. The sidebar, Add to mix, Home, Edit home, the
  assistants and plugins list the mixes in that order; the sidebar has
  the search too (#587).
- The playlists of Library › Spotify and Library › YouTube Music have a
  search and a Sort: the service's order, Title and Track count (#587).
- Pin to top, in the menu of a mix, a playlist or album of your library
  on Spotify or YouTube Music, or an artist you follow, and in its
  page's More menu, puts it first in every list it's in, with a pin
  mark. The pinned playlists, albums and artists show in the sidebar
  under Liked songs and Downloads, which you can drag among them or
  hide (#587).
- Hide from library takes a playlist or a saved album out of Library ›
  Spotify or Library › YouTube Music without changing it on the
  service; Hidden, at the foot of the page, shows it again (#587).
- Edit tabs, at the end of the Library's tabs, moves and hides them, as
  Edit home does Home's shelves (#587).
- Play, pause and skip from a Stream Deck key, a keyboard macro or a
  script, with no window coming forward: the links mixmusic://toggle,
  play, pause, next, previous, mute, shuffle, repeat, volume-up and
  volume-down, or the flags of the same names given to MixMusic's
  program, as `MixMusic --next`. The volume turns by 5%, as the global
  shortcuts turn it. With no MixMusic running, a flag says "MixMusic
  isn't running" and ends with status 1, rather than start it. Starting
  MixMusic again with no flag, or with the link of a page or a track,
  still shows its window (#590).
- Back up and restore, in Settings › Desktop › Backups and the command
  palette: Back up… saves your library, settings, add-ons, queue and
  episode positions, and a list of your downloads, as you tick them, in
  a zip whose manifest tells where it came from and checks each file.
  Restore… checks the file, previews what it holds, and swaps in what you
  tick as MixMusic restarts, every file going back should one fail;
  Undo the last restore puts back what it replaced. The library replaces
  yours, or adds to it. On another computer, your songs are found in the
  folder that matches theirs, the songs downloaded download again, the
  settings of that computer stay, and plugins come back switched off.
  Sign-ins, pairings, scrobble queues, the index of your music, yt-dlp,
  the cache, logs and audio are never in a backup. Back up automatically
  makes one daily, weekly, monthly or each time MixMusic quits, to
  "MixMusic backups" in Documents or a folder you choose, none while
  nothing changed, and keeps the last 3 to 30, all, or one (#592).
- A sleep timer of MixMusic's own: the moon button by the player, beside
  the speed button, pauses the music after 5 to 90 minutes, or any whole
  number from 1 to 9999, at the end of this track, of the queue or of 2
  to 20 tracks, fading it out first, 30 seconds by default, without
  moving your volume. A track on repeat counts, the last plays to its
  real end, and the end of the queue doesn't go round or start
  Autoplay's songs. Let the track finish stops at the end of the track
  that plays as the time runs out. The button shows the time left, to
  the second, with +5 min, +15 min and Cancel. It pauses a track that
  loads and a Spotify Connect device elsewhere too, stepping a device's
  or a cast speaker's own volume down and putting it back, and the
  computer's sleep ends it. It is in the mini player's and the tray's
  menus, the command palette, two global shortcuts and the AI
  assistants' tools, and Start the sleep timer by itself, in Settings ›
  Playback › Sleep timer, starts it at its last length as music starts
  playing inside a window of the night, the same every day or one for
  each day of the week (#594).
- Pick where the lyrics of the song that plays come from. Above the
  lyrics, in the lyrics panel and on the now playing page, beside synced
  and plain text, and under "No lyrics found for this track.", source
  opens a menu of every lyrics source that is on, each with what it
  answered: showing, found (timed word by word, by line or not timed,
  with its number of lines), not found, can't be reached, or not asked
  yet. A video lists each caption track its uploader wrote by its
  language. A source that found lyrics shows them at once, and one not
  asked yet is asked only when you pick it. The pick is kept for the
  track, for 10,000 tracks, and Automatic goes back to MixMusic's own
  choice. The mini player, the notch, shared cards, translation and
  romanization follow it (#598).
- Search by title and artist…, in the same menu, asks every source that
  is on for a title and artist you can change, and lists each one's
  answer with its credit, how it's timed, its number of lines and its
  first lines, or that it can't be reached. The one you show is asked
  again the next time the track plays (#598).
- Edit lyrics…, in the same menu, opens the lyrics shown as text with
  their LRC times, to correct a word or a line. Your edit keeps the
  credit of the lyrics it started from, and shows before a file's lyrics
  and every source until you pick another (#598).
- Scrobble to Libre.fm, or to another server that runs GNU FM, beside
  Last.fm and ListenBrainz or without them: Settings › Accounts ›
  Libre.fm connects as Last.fm does, in your browser on the server's own
  page, with no API account to create, and takes your own API account
  for a server that wants one. A server's plain http address works on
  your local network alone. Scrobbles count by Last.fm's rules, wait
  while the server can't be reached or refuses the connection, and Send
  likes as loves sends your likes there too (#599).
- Keep albums gapless, right under Crossfade in Settings › Playback ›
  Sound while Crossfade is on, and on by default, in new installs and in
  older settings: the songs of one album play straight on, without a
  crossfade, as a live album's or a concept album's run into each other.
  The step out of an album, Repeat all's step back to its first track,
  the step into a radio and the songs of a shuffled album that don't land
  in order still crossfade. Tracks now keep their track and disc numbers,
  from Spotify, a YouTube Music album's page and a file's tags, so only
  the next track of the album joins. A Spotify track played from YouTube
  Music joins only when both recordings are songs, not music videos
  (#601).
- Find in the lyrics: a search button in the lyrics panel's head, and
  beside Share lines on the now playing page, opens a box that finds the
  lines holding the words you type, from the first letter, regardless of
  case, quotes, and accents on Latin, Greek and Cyrillic letters, by their
  words as written and by their Latin letters and translation while those
  show. The lines found show tinted, "2 of 5" says which is current, ↑ and
  ↓ step through them, and Enter plays the song from the line found, as a
  click on it does, with its timing. While the box holds words, no line
  dims and synced lyrics stay on the line found. Escape empties the box,
  then closes it. The command palette's Find in the lyrics opens it, with
  no keys of its own: Ctrl+F stays the music search (#603).
- Lyrics timing: above synced lyrics, in the lyrics panel and on the now
  playing page, beside synced and plain text, Earlier and Later move the
  song's lyrics 0.05 s, or 1 s with Shift, and the line sung now changes
  at once. Between them, the timing shows in words, as "0.35 s earlier",
  and takes one typed in milliseconds, with reset while the lyrics are
  moved. It is kept for the track, for the lyrics of the source it was
  set for, 10,000 tracks at most. Lyrics timing in Settings › Playback ›
  Lyrics moves every song's lyrics, for an output that sounds late, as
  Bluetooth headphones may: 10 s either way on its slider, and up to
  120 s typed. The full-screen lyrics, the mini player, the notch player,
  the words lit one by one and a line clicked follow both, and plugins
  get them with the lyrics (#610).
- Folders in the sidebar's Your mixes group your mixes and the
  playlists of Spotify and YouTube Music in your library, one level
  deep. Move to folder, in the menu of a mix or a playlist, of its page
  and of its entry in the sidebar, puts it in one, or in a New folder…;
  so does a drag onto a folder's header. Remove from folder, or a drag
  out, takes it out, and a folder with nothing left goes (#611).
- A folder's header shows its name and how many playlists it holds, and
  closes or opens with a click, which settings.json keeps. A closed
  folder opens while the sidebar's search finds what it holds, and for
  the page of one of its playlists. Folders list by name until you drag
  one, or move it with Alt and the arrows; its menu has Play folder,
  Rename folder… and Ungroup folder (#611).
- Folders stay in MixMusic, by the playlists' IDs: a playlist of a
  service keeps its folder until its service listed your whole library
  without it (#611).
- Tag your mixes, the playlists and saved albums of Spotify and YouTube
  Music in your library, and the albums on this computer: Tags…, in the
  menu of a tile or of a page's More menu, puts your tags on it, takes
  them off and makes a new one. An item takes any number of tags, and an
  album's tags hold for all its versions (#612).
- Manage tags makes, renames, recolours, orders and deletes your tags,
  of 25 colours that read on every theme, light and dark; its Choose
  items… tags many playlists and albums at once (#612).
- A row of chips above Library › Mixes, and in a new Library › Tags,
  which shows your mixes, playlists and albums of everywhere together,
  chooses the tags they show: any of them, or all. settings.json keeps
  the choice, and Show tag filters, in Settings › Appearance, hides the
  row above Library › Mixes (#612).
- Tags stay in MixMusic, by the items' IDs: a playlist or an album of a
  service keeps its tags until its service listed your whole library
  without it (#612).
- Import a playlist…, a tile beside New mix in Library › Mixes and a
  command of the palette, brings in playlists from CSV and TSV files,
  M3U and M3U8 lists, JSON, text of links or "Artist - Title" lines, and
  the archives of Spotify's and Google's data downloads; dropping them on
  the window does too. Up to 100 files and 20,000 songs at once. Links,
  IDs and files become their tracks without a search; the rest are found
  in your library, then on YouTube Music, 4 searches at once, and marked
  Found, To check or Not found for you to review, tick, replace or save
  as a CSV file. They go to a new mix, a mix of yours or Liked songs; an
  import goes on after a restart, and importing a list again adds only
  what's new. Export the list…, in the More menu of mixes, playlists and
  albums and on Liked songs, and Export the library… in the palette,
  write CSV, M3U8 or JSON, which MixMusic reads back as they were (#613).
- Paste a link of YouTube, YouTube Music or Spotify in the search box,
  and Enter opens what it names rather than search its text: a song or a
  Spotify track plays at once, a YouTube radio plays its song with that
  radio after it, and an album, a playlist, an artist, a Spotify show or
  episode opens its page. The box suggests the linked item alone, with
  its cover, and the command palette offers Open link in place of Search
  for. Links aren't kept among the recent searches; a link that can't be
  read says why in a toast, and a Spotify link signed out says to sign in
  under Settings › Accounts (#614).
- The equalizer keeps presets of your own: Save as… beside the Preset
  menu keeps the bands, the preamp, balance, mono, crossfeed and stereo
  width under a name of up to 48 characters, asking before it replaces
  one of the same name, and the menu lists them after the built-in ones,
  with Rename…, Delete, Export…, Export all… and Import… under it, to
  move one or all as a JSON file. The built-in presets go from 9 to 23,
  with Bass and Treble reducers, Spoken word, Classical, Dance, Hip-hop,
  Jazz, Metal, Piano, Pop, R&B, Live, Small speakers and Warm. Simple
  mode moves the ten bands with three sliders, Bass, Mid and Treble.
  Auto headroom, on by default, turns the preamp down by as much as the
  bands boost, so no note comes out louder than it went in: presets that
  boost play quieter than before. The preamp goes down to -30 dB. Sound
  effects, at the head of the group, turns the equalizer, crossfeed and
  width off at once. Settings › Playback › Sound gains Balance, with a
  rest at the centre, Mono, for one ear or one earbud, Crossfeed for
  headphones, and Stereo width from mono to twice as wide; on 5.1,
  crossfeed and width are skipped. Each glides without a click (#615).
- Headphones, in Settings › Playback › Equalizer, corrects the sound of
  your headphones. Choose… lists AutoEq's profiles, over 8,800 of some
  6,000 models, each with who measured it and on what rig, to search by
  model or source; Import file… reads a ParametricEQ.txt in Equalizer
  APO's format, with its preamp and up to 20 peaking, shelf, low-pass
  and high-pass filters, each of its own frequency, gain and Q, and says
  which line doesn't read, and why, changing nothing. The correction
  plays after the bands, whether the equalizer is on or not, on 5.1's
  six speakers too, and fades in without a click; None turns it off. The
  list downloads from AutoEq on GitHub as it first opens, and is checked
  once a week at most; a profile downloads as you pick it. Both are kept
  in the data folder, and the correction in the settings, so it plays
  offline. AutoEq is under the MIT license (#616).
- Play on DLNA and UPnP renderers, such as smart TVs, AV receivers and
  network speakers without Chromecast, and on FCast receivers, from the
  cast menu and the mini player's Cast section, beside Google Cast
  devices, listed by name and model. A renderer gets Opus in WebM only
  where it lists it, else the track's AAC, and the songs on this computer
  in their own format where it plays it; its screen shows the cover,
  title, artist, album and length, and the next track goes to it ahead,
  so it plays without a gap. FCast receivers that speak version 4
  connect over TLS 1.3, their key checked against the one they
  announced, and older ones over version 3. The music comes back to this
  computer, paused, when either stops answering, and the cast ends when
  another app takes it over (#617).
- Add to queue in one step: with the pointer over a song's or an
  episode's row, a queue button takes the place of its length, and with
  the keyboard's focus in a row, Shift+Enter adds it to the queue and
  Alt+Enter (⌥Enter on macOS) plays it next. Song tiles on Home, Explore
  and the now playing page show Add to queue and Play next beside their
  play button. While nothing plays, every Add to queue of the window, of
  a row, a tile, a menu, the bar of the tracks selected or a list's More
  menu, plays what it adds; plugins and AI assistants only queue (#618).
- A shelf of songs on Home, Explore and the now playing page has Play
  and Shuffle buttons in its title row, before its scroll arrows. Play
  queues the songs of the shelf in the order shown, and Shuffle queues
  them with shuffle on, as a playlist page's buttons do. A shelf that
  mixes in albums or playlists plays only its songs (#629).
- The search page has a Sort by select beside the services. Most played
  puts the songs, videos and playlists with the most plays or views
  first, with Spotify's results, which have no counts, after YouTube
  Music's, and Newest puts the newest albums first on the Albums pivot
  (#630).
- A track in Up next has Play next in its menu, which moves it right after
the track playing, in the queue and in the mini player's panel. A radio
track moved so counts as one you added. The docs now say where Add to
queue puts a track during an album or a playlist (#631).
- Full-screen lyrics: the lyrics of what plays over its cover, blurred and
  darkened, with the buttons of the player at the left of the cover and the
  covers of the next tracks in the queue at the right, which a click plays.
  A style (Spotlight, Glow, Focus, Simple, Bold or Calm), the size of the
  text and a ball that hops from word to word over the line sung, touching
  its letters, and flies to the next line in a motion of your choice (a
  mix, hop, boomerang, loop, dive or ricochet), for lyrics timed word by
  word, are set in Settings › Appearance › Lyrics
  style, with a small preview. The lyrics glide up to each line as it is
  sung. Open them with the full-screen button of the lyrics panel or of
  the now playing page, with Ctrl+Shift+F (⇧⌘F on macOS), or from
  Settings (#688).
- The search page offers YouTube itself as a scope, beside Spotify and
  YouTube Music: what the music catalog doesn't have, as tutorials,
  vlogs and live streams. Its results are videos, and their audio plays
  through the same stream finder as a song's, so nothing more is needed
  to hear them (#690).
- Listen with friends: guests add songs to the room from a song's menu,
  which the host adds at once, accepts first, as at first, or takes none
  of, as YouTube Music or Spotify tell them; the host lets guests play,
  pause and skip, and lets in each friend who joins, if they choose; and
  Make host moves the room to a guest's computer, once its user agrees,
  if the others can reach it. The host checks each of these itself. A
  crossfade on the host waits for the guests as a track change does, a
  guest's SponsorBlock skips rest in a room as its crossfade does, and a
  room started before macOS lets MixMusic use the local network is found
  once it may (#734).
- Leave marked parts out of exports, in Settings › Playback › Skip parts
  of videos, off at first, leaves the parts SponsorBlock marks that the
  player skips out of the Opus copies Export… writes, without changing
  their sound: a part at the start or the end to the sample, one between
  to the nearest 10 ms. M4A copies keep their parts (#735).
- The page of a computer you control by remote control marks on its
  seek bar the parts SponsorBlock marks that the other computer skips,
  as that computer's own seek bars do, with their kinds and times under
  the pointer, and offers Jump to the highlight. A computer with an
  older MixMusic tells no parts, and is controlled as before (#735).
- A music video that plays its song a fraction of a percent slower or
  faster than the song's recording gets its lyrics timed too: MixMusic
  finds the video's speed as well as where the song starts, and moves
  each line there, so late lines land as well as early ones. The note
  then names the speed, as in "Timed to this video (+2.9 s, 0.26%
  slower)" (#748).

### Changed

- Installing or updating yt-dlp tries again when GitHub fails the
  download for a while, with a 502, a 504 or a download broken off: a
  second later, then twice as long after each failure, for up to two
  minutes, rather than failing at once. The progress starts again from
  zero with each try (#538).
- A song file that holds several lyrics now shows the same ones whatever
order its tags are in. An MP3 or WAV with several synced SYLT frames
shows the one of lyrics, else the transcription, else other text, and
never chords, events or links. Plain lyrics come from the format's own
place first (USLT, the LYRICS comment, the M4A lyrics item), then the
other tags in a fixed order (#554).
- Clearer words in a few places translators found unclear: the note on a
  Spotify show's page names its two settings in quotes, the shortcut
  button's screen-reader label says "stop changing" while keys are being
  pressed, and the notices for a song made with AI and for a list where
  nothing can play read as whole sentences (#564).
- Waiting Last.fm scrobbles go out once the network comes back, and
  after a failed send on a timer of 15 seconds that doubles up to every
  5 minutes, not only when a track starts. A batch Last.fm rejects goes
  again in halves, so that only the scrobble at fault is dropped, a line
  under Scrobbling as says how many wait, and Last.fm hears MixMusic's
  version (#568).
- An artist's tile has a shuffle button like the playlists' play button,
  and its menu has Play and Shuffle, which play all of the artist's
  songs. AI assistants that play an artist now play all their songs, not
  only their top tracks, and Spotify's artist page has Shuffle too
  (#572).
- With Crossfade off, the next track starts on the sample right after the
  last one of the track before, with no silence and no fade-in, at any
  speed, so a live album or a concept album plays on as it was recorded.
  The same goes for the songs of an album that Keep albums gapless plays
  straight on, and wherever a track ends without a crossfade, and the
  app, the media controls and Discord see one track change. With Even
  loudness on, the next song of the same album starts at the level of the
  one before and glides to its own. At a speed other than 1×, a track no
  longer fades into a moment of silence at its end (#600).
- The mini player's progress line waves too with Wavy progress bar on: it
moves while the track plays, lies flat when it pauses, and holds still
when the computer asks for less motion, as the seek bar does (#632).
- The search's first services choice is named All music, not both: with
YouTube beside Spotify and YouTube Music, it covers the two services and
the music on this computer (#690).
- Library › YouTube Music shows its playlists, albums, artists, songs
  and podcasts as their pages come, with "Loading more…" under a list
  until it ends, rather than all at once at the end, and so do Library
  › Artists, Library › Podcasts and Add to YouTube Music playlist. A
  large library can be browsed while the rest is read (#722).
- Clearer words in more places translators found unclear: a failed pairing
  of remote control says why once, YouTube Music's errors name what they
  are about, a guest who adds too many songs to a room is told what to
  wait for, and a room's page says when MixMusic doesn't ask the router
  to open a port. Bit depths and an artist's partly loaded songs take each
  language's forms for their numbers (#800).
- Dates, times and numbers follow the computer's region format, not the
  interface's language: English on a computer set to the United Kingdom,
  Australia or Ireland, or with another country's formats, writes "17
  Nov" and "15:04" where it wrote "Nov 17" and "3:04 PM", and the system
  settings' 12- or 24-hour clock shows as set. The words stay those of
  the language shown (#801).

### Fixed

- A search lists only the Spotify playlists MixMusic can open: Spotify
  shows apps the tracks of the playlists you own or collaborate on only,
  and those of others failed with an error. One you follow shows its
  name, cover and owner, with Save and a way to play it on Spotify; its
  tile no longer offers Play or Download, nor Home a shelf of it, which
  failed the same way. Spotify's own playlists, as a Daily Mix, which
  Spotify shows apps nothing of, open the same way rather than with
  "Resource not found" (#530).
- On macOS, an update no longer has the Keychain ask again whether
  MixMusic may use your sign-ins, as Spotify's: every release is signed
  with the same certificate, by which the Keychain knows an update for
  the app it replaces. The update to this version asks one last time
  (#532).
- Saving a Spotify playlist to your library, or taking it out, works with
  a Client ID made since February 2026, which Spotify gives no route for
  it but the library's own. One made before still works (#536).
- Pairing for remote control ends the same way on both computers. When
  the computer controlled took more than 6 seconds to keep the pairing,
  as on a slow or busy disk, it said Paired while the other said it
  stopped answering and kept nothing. The other now waits 30 seconds
  more, and a pairing that doesn't finish is dropped on both: the
  computer controlled says it didn't finish, and the other that it
  couldn't keep the pairing, rather than that it may be asleep (#537).
- With 5.1 surround on, a track whose stream yt-dlp's quick run found
  offers its 5.1 mix, as tracks found the other ways do: the quick run
  lists no 5.1 audio, so such a track played in stereo alone. It still
  starts in stereo at once, while yt-dlp's full run looks for the mix
  behind it; the 5.1 button shows once it is found, and the track goes
  on in 5.1 from where it is. With 5.1 off, nothing more runs (#540).
- A YouTube Music artist's Play plays all their songs, the list that
  Top songs links to, rather than the five or so on the page, and a new
  Shuffle shuffles them, in the head and the top bar. The first hundred
  start at once and the rest join the queue as they load. Show all,
  beside Top songs, opens the list. An artist of the music on this
  computer gets Shuffle too (#543).
- Stats, Your year and the Plays sort count every play, rather than your
  last 1,000: All time said "You played 1,000 tracks" and never more, and
  a year's recap held only its last months. MixMusic keeps each play in
  `plays.jsonl` in your data folder, about 1 MB a year at 10 plays a
  day, and fills it once from the last 1,000 plays of the history. Clear
  history empties it too (#545).
- With Crossfade on, a next track whose audio comes late no longer jumps
  in loud: the one playing keeps its volume until that audio is there,
  and the next fades in from silence then, or starts at full volume with
  under half a second of the one before left. A pause during a fade,
  however long, no longer drops the track fading out (#549).
- A song on this computer shows the lyrics its file holds, or a .lrc
  file of its name beside it, rather than "No lyrics found for this
  track.": at once, offline too, and when its file names no artist.
  MixMusic reads the lyrics tags of MP3, WAV, FLAC, Ogg, Opus and M4A
  files, timed ones too, and lights word by word the LRC whose words
  are timed. Synced lyrics of the file show without asking the
  sources; plain ones give way only to synced lyrics from them, and
  stay offline. The line under the lyrics names the file (#554).
- On Linux, the .deb and the .rpm ask for a font with Chinese, Japanese and
  Korean letters, and the AUR package lists one as optional, so those
  letters no longer show as blank space. Getting started and
  Troubleshooting name the font to install for the other ways to install
  (#558).
- Share, recap and lyrics cards draw the letters of Hindi, Bengali, Thai,
  Amharic and the other scripts the window shows, from the fonts the
  system has, on Windows, macOS and Linux, fonts in your own folders
  included. They were blank before (#563).
- Scrobbles are no longer lost when Last.fm stops accepting MixMusic's
  connection. Plays heard meanwhile wait with the earlier ones, Settings
  › Accounts › Last.fm offers "connect again" in place, which sends them
  all, and, if another Last.fm user approves, asks whether to send them
  to that profile or drop them. Disconnecting says how many scrobbles it
  drops (#567).
- A long Spotify playlist goes on loading when Spotify asks MixMusic to
  wait: the page waits as long as Spotify asks, up to a minute, says
  "Spotify asked MixMusic to wait" with how many tracks came, and reads
  the rest by itself, rather than stopping partway with Try again (#570).
- Play on a Spotify artist's page plays all of their songs, read from
  every album and single, not the ten of their top songs. Sound starts
  with the first release and the others join the queue as they are read
  (#571).
- The Material themes no longer turn the whole window cyan or pink for a
  black, white or grey cover: a cover without a colour of its own makes a
  grey window, and a nearly grey one a calm tint of its hue (#573).
- Library › Spotify shows all of your Spotify playlists, saved albums,
  followed artists and saved podcasts, rather than the first 200, or 50
  albums, and so do Library › Artists, Library › Podcasts, Add to
  Spotify playlist and Add a shelf. A page that fails is tried again; a
  list that still came in part shows what came, says "Showing 200 of 250
  playlists" with Try again, and no longer has new releases forget the
  artists it missed. Home's Spotify playlists shelf shows the first 50,
  so that Home doesn't wait (#574).
- A podcast episode's now playing page shows its related shelves, as a
  song's does: its Related tab is found by its kind, not by the start of
  its ID, which an episode's does not share with a song's (#575).
- The now playing page no longer draws the visualizer over the cover while
  the system asks for less motion: the cover shows whole, and the page asks
  for no animation frames for it (#576).
- A track YouTube plays only to signed-in viewers no longer says to turn
  on Play audio as your account while it is on. It says what to change
  for your account to be asked: sign in to YouTube Music, or again, the
  first Google account of your session, the best Quality, or yt-dlp and a
  JavaScript runtime; or that YouTube didn't give it to your account
  either. Tracks for signed-in adults, a channel's members or YouTube
  Music Premium's say whether your account was asked too. The toast
  offers settings while there is something to change, and the details
  start with how asking as your account went (#577).
- With Play audio as your account on, a track YouTube plays only to
  signed-in viewers no longer fails on every play until a restart once
  YouTube refuses the audio found as your account, as after a move to
  another network: MixMusic asks as your account once more. The track is
  found signed out for 10 minutes at most after such a refusal, and
  turning the switch off or on, signing in or out, or another Google
  account ends that sooner (#578).
- With Play audio as your account on, a track YouTube plays only to
  YouTube Music Premium members plays again with Premium once YouTube
  refuses its audio found as your account: MixMusic asks as your account
  once more, as it does for a track only signed-in viewers can play.
  Signing in, or choosing another Google account or channel, asks as
  your account again at once for the tracks found signed out after such
  a refusal, rather than at the next track (#578).
- Start radio keeps the radio apart from the songs you add: Add to queue
  after it puts a track ahead of the radio, as it does after autoplay's
  radio, rather than behind all of it (#579).
- A music folder that is a link, a symbolic link or on Windows a
  directory junction, lists the music of the folder it points to rather
  than 0 tracks, plays when dropped on the window, and on Linux is
  watched for changes. A folder listed twice, by its path and by a link
  to it, counts once (#580).
- A song started from a shelf that lists no lengths, such as Quick picks
  on Home or Trending on Explore, adds its minutes to Stats, its day chart
  and Your year: the play is recorded with the length its stream told
  (#581).
- Importing or pasting a browser session signed in to several Google
  accounts works when the first of them was signed out of, as from
  another device: MixMusic signs in as the first account still signed
  in, keeps it, and the Account and channel list leaves out the ones
  signed out. It fails only when none is still signed in (#582).
- With Hide explicit content on, a clean Spotify song no longer plays
  the explicit version of its recording on YouTube Music. The match now
  prefers the recording marked explicit or clean as Spotify marks the
  track, and looks among the videos for a clean one when the songs have
  only the explicit one. A Spotify track whose recording is explicit
  counts as explicit while it would play from that recording: the queue
  passes over it, picking it tells why, and it doesn't download. Hidden
  explicit songs no longer download either (#583).
- The Sleep Timer plugin's "at the end of this track" pauses the music as
  the track ends, before a crossfade or the next track starts, instead
  of letting the next track play on. It also stops on Repeat: one, and
  at the end of the queue, and a press of Next no longer counts as the
  end. A timed pause that falls while a track loads is sent again until
  the music stops, and the volume comes back after it. The page has its
  45-minute tile, and "The sleep timer stops in 30:00." reads right
  (#584).
- Library › YouTube Music shows all of your YouTube Music playlists,
  albums, artists, songs and saved podcasts, up to some 24,000 of each,
  rather than about the first 1,000, and so do Library › Artists,
  Library › Podcasts, Add to YouTube Music playlist and Add a shelf. A
  page that fails is tried again; a list that still came in part shows
  what came, says "Showing the first 1,200 songs" with Try again, and
  no longer has new releases forget the artists it missed. The menu of
  a song a partial Songs list lacks asks YouTube Music whether you keep
  it, so a song saved long ago offers Remove from library (#586).
- When an album or a playlist ends, Autoplay's radio carries on as
  smoothly as any next song: MixMusic finds the radio while the last
  song plays, so its first song starts as that one ends, or fades in
  under it with Crossfade on, rather than after a pause and without a
  fade. Each new batch of the radio comes the same way. The radio's
  songs show in Up next from then, marked radio, and turning Autoplay
  off, or Repeat on, before they play takes them out (#595).
- The player around the notch names where its lyrics come from, and who
  submitted them: under the lines, a muted "lyrics from Unison ·
  submitted by <name>", linked as in the lyrics panel, which Unison's
  licence asks for wherever its lyrics show. Lyrics from Better Lyrics
  and the other sources name their source the same way (#597).
- After LRCLIB, Better Lyrics or Unison answers "Too Many Requests",
  MixMusic leaves it alone for as long as it asks (with a little more),
  instead of asking again at once for the next track or on try again; the
  other sources answer meanwhile. LRCLIB's cached lookup is tried only
  after a server error (#619).
- The number above an equalizer band or the preamp shows its half
  decibels: +0.5, -0.5, +1.5 and +2.5 dB, where +1.5 and +2.5 both read
  +2 and a half step near zero read +0. Whole values read as before
  (#620).
- Data saver and the 5.1 mix play a video's original audio when yt-dlp
  finds the stream, as they do on the other routes: yt-dlp ranked the
  tracks of a dubbed video by quality alone, so data saver could play a
  dub, or an audio description (#621).
- Searching the settings for "phone" no longer finds Remote control,
  which phones can't use (#622).
- Quitting MixMusic stops its plugins: the function a plugin returns to
  run when it stops runs at every quit too, as it does when the plugin is
  turned off, and what it keeps with `api.storage` then is saved. MixMusic
  waits 3 seconds at most for all of them, so a plugin can't hold up the
  quit (#623).
- A small bright mark on a black or grey cover no longer sets the
  accent: a colour has to cover more than 1% of the cover, and the
  cover's own grey stays otherwise. Pure colours such as `#ff0000` now
  count, where they used to be skipped as near white (#624).
- A playlist says why its count is above its rows: once all of it is
  read, a muted line under the header tells how many of its items can't
  play here, as Spotify's local files, podcast episodes and removed
  tracks, and how many explicit songs Hide explicit content leaves out,
  so the count and the list agree. The Long playlists section of the
  library page says what the line means (#625).
- A YouTube Music playlist sorted by Top voted loads all its songs, up
  to 20,000, rather than stopping at its first 100 or so under a header
  that counted them all: Play, Shuffle, the download and a copy into a
  mix take every one (#626).
- A YouTube Music playlist that loads far fewer songs than its header
  counts says so under the header, with Try again, rather than looking
  complete: "Only 100 of this playlist's 1,527 tracks came from YouTube
  Music." A small gap stays quiet (#627).
- A downloaded song keeps its cover in the system's media controls,
  notifications and Now playing for overlays when you are offline, even
  after Clear covers emptied the artwork store: they read the cover the
  download keeps (#628).
- The hint of Settings › Accounts › YouTube Music no longer says your
session never goes to yt-dlp: with Play audio as your account on, yt-dlp
asks as your account first (#634).
- The mini player opens at its size at the zoom: at 125% the first time,
  it opened at its 100% size, and its cover became a narrow strip. With
  the zoom changed while it was closed, it opens scaled to the new one
  (#717).
- A YouTube Music song that plays shows the same length in the player
  bar and the mini player as in its row of the queue, 3:34 rather than
  3:33. Lengths are now rounded up to the whole second, as YouTube Music
  lists them (#718).
- On macOS, a computer whose remote control started before you let
  MixMusic use the local network is found by the others within a minute
  of allowing it, rather than only after MixMusic restarted (#725).
- While remote control is on, a computer on the network that isn't paired
  can no longer make MixMusic hold a megabyte of memory for each
  connection it opens. Until a computer is paired, its messages are held
  to 4 KiB, and MixMusic keeps only a few of its connections at once;
  pairing, and the computers paired, work as before (#736).
- A Spotify song MixMusic plays itself stops as the next song starts, as
  one picked from YouTube Music. It sometimes played on beside it: when
  Spotify told of it under another name, when its play failed after
  Spotify took it and MixMusic played it from YouTube Music instead, or
  when Spotify went on by itself past MixMusic's queue (#745).
- Covers are sharp on Retina and other high-density screens: they are
  fetched at the display's pixels, not half of them, most visibly on the
  full-screen lyrics. Music videos are asked for at the display's scale
  too. The full-screen lyrics' background is the cover blurred, rather
  than a small cover stretched to show its pixels (#759).
- Share, recap and lyrics cards join letters as the window does: the
  conjuncts of Hindi, Bengali, Tamil and the other scripts of India form,
  Thai marks stack, and emoji show in colour from the system's emoji font.
  On Linux, cards draw Chinese, Japanese and Korean from the variable Noto
  Sans CJK too, where they were blank (#760).
- More of the interface is ready for translations: Home's own shelves,
  the tray's menu, the taskbar's buttons, the file dialogs, the player's
  notices, the lyrics' notes and more were English in every language.
  Stats' and Your year's headlines, a line of a room's activity and the
  notes around a link are one sentence each, which a language can put in
  its own order; dates and counts are written in the language's way, so
  English shows "Nov 17" and "3:04 PM" where it showed "17 Nov" and
  "15:04"; and macOS's menu bar follows a new language without a restart
  (#775).
- Why Spotify's or YouTube Music's profile couldn't be read, in Settings ›
  Accounts, why an episode's details are missing, the notices of a
  Spotify podcast that plays only from Spotify or needs a sign-in, and a
  missing webview in the player's notice are in the interface's language
  (#800).
- Why an update couldn't be found or installed, why a song's tags or a
  mix's cover didn't change, why a YouTube Music sign-in, a browser's
  sign-in or a ListenBrainz token failed, a music folder that can't be
  read or watched, why AI assistants can't connect, remote control's and
  rooms' remaining errors, a partly read playlist, the library's and
  collaborators' errors, and lyrics credited to YouTube's captions are in
  the interface's language. Errors of the services met while signing in
  are too (#800).
- The downloads' statuses (why they wait, why a track failed, what a
  Spotify track's download does and why a move didn't start), the ways
  tried in the details of a track that couldn't play, the notes and
  errors of the rooms and of remote control, and the toasts of what an
  AI assistant did show in the interface's language. An error MixMusic
  doesn't know keeps the service's or the system's own words, after a
  lead in the language (#800).
- Errors of the services and of the system that MixMusic knows, from
  Spotify, YouTube Music, Last.fm, ListenBrainz, YouTube's streams,
  yt-dlp, the sound, the firewall, the colour file, the music folders,
  the tags and the add-ons, show in the interface's language, in toasts
  and in the notice of a track that couldn't play. Another error keeps
  the service's own words (#800).
- The errors of signing in to YouTube Music, of a browser's cookies, of
  Last.fm and ListenBrainz, of a missing WebView2 or WebKitGTK and of
  starting at login, the notices of playing an artist, track info's
  problems, the reason the desktop shows for running in the background,
  the explicit badge, the units of sizes and of audio, and the page
  Spotify's sign-in shows in the browser are in the interface's
  language (#800).
- Why a track couldn't play, from a cast device, the audio engine,
  YouTube's audio servers or a file on this computer, why a Spotify track
  plays from YouTube Music instead, why its 5.1 audio plays in stereo,
  the note of another app taking the cast device, and why each step
  failed in a failure's details and in Settings › About's recent
  playback errors are in the interface's language. The details' Copy
  and the logs keep the English (#800).
- Covers and moving covers load once, at the window's real pixels, rather
  than first at a guessed size and again at the real one; on a display of
  another scale, the moving cover or music video that plays goes on, or
  holds its last frame, while the stream for the new size loads, rather
  than giving way to the cover (#764).

## [0.5.11] - 2026-11-13

Control MixMusic on another computer of your network, and let AI
assistants control it over MCP (#353, #477). Edit the tags of the music
on this computer, export tracks to a folder, and select several tracks
at once (#339, #341). Choose the output device (#343), see what a track
is and how it plays in Track info (#342), and share songs, albums and
lyrics as image cards (#356). Collaborate on playlists on YouTube Music
and Spotify (#355), arrange Home (#346), and look back at your year in
Stats (#354). The mini player has a panel for the queue, the lyrics and
the devices (#371). Sign in to YouTube Music through Firefox or Zen
where Google refuses the window (#472), and install MixMusic on a Mac
with Homebrew (#476). Remote control no longer freezes MixMusic as it
starts (#464), and YouTube Music tracks start sooner
(#377, #378, #379). MixMusic 0.3.0 and later offer this version in
Settings › About, except the Linux x64 copies of 0.5.6, which don't
start: install it from the release page.

### Added

- Edit the tags of the music on this computer: Edit info…, in a song's
  menu, changes its title, artists, album, album artist, track and disc
  numbers, year, genre and cover; Edit album…, in an album's menu, what
  its songs share; and Move to album… files a song under another album
  of your library, or a new one. MixMusic writes ID3v2 to MP3, Vorbis
  comments to FLAC, Opus and Vorbis, and the tags of M4A files, leaving
  the audio as it was: it writes the new file beside the old one and
  renames it over it, so that a failure leaves the file as it was, and
  says why. A read-only file or folder, or a WAV file, says so first.
  The library and the queue show the new tags at once (#339).
- Copies of one song on this computer, as an MP3 and a FLAC of it, or a
  single and the album's copy, show once in Library › On this computer
  and in the search, and play the best: lossless before lossy, then the
  higher bitrate, then the higher sample rate. Files of the same title
  and artists, three seconds apart at most, are copies; Play this copy,
  in the song's menu, plays one, and "2 copies…" shows them side by
  side, to unlink one or link another by hand. Plays, likes and mixes
  follow the song, those of before too, and stay when a copy goes. The
  links are kept in the data folder, never in the files (#340).
- Export tracks to a folder, to take them to a phone or another player:
  Export…, in the menu of a track downloaded or on this computer, or
  export in the bar of the tracks selected, writes a copy of each, named
  "Artist - Title", with its title, artists, album, track number, year,
  ISRC where Spotify gives one, and cover. Downloads keep their format,
  their Opus becoming Ogg Opus, which carries tags; songs on this
  computer go as they are. A taken name gets a number, and the downloads
  stay as they were (#341).
- Select several tracks of a list: Ctrl-click (⌘-click on macOS) their
  rows, Shift-click to select a range, or Select in a track's menu, after
  which the rows show check boxes. A bar above the player bar tells how
  many are selected, selects all, and adds them to the queue or a mix, or
  downloads them, in the list's order. Escape lets them go (#341).
- Track info, in every track's menu, tells what a track is and how it
  plays: where it comes from (Spotify, YouTube Music, a download or a
  file on this computer), its format, bitrate, sample rate, bit depth,
  channels and length, the file it plays from with its size, and of a
  file on this computer its tags, with Show in Explorer or Finder. Of the
  track playing, it tells what MixMusic's audio engine plays, and how
  far Even loudness turns it down. A Spotify track that Spotify plays
  tells only that: Spotify tells MixMusic nothing of its audio (#342).
- Choose the output device MixMusic plays on, to play music on
  headphones or a DAC while calls and the system's sounds stay on the
  speakers: Output device in Settings › Playback › Sound, or the speaker
  button beside the volume, where the window has room for it. System
  default, as before, follows the device your system plays on. A device
  that goes away, as headphones you unplug, gives way to the system's
  default with a note, and MixMusic goes back to it once it's back. 5.1
  surround, the visualizer and Even loudness work on any device. Spotify
  tracks that Spotify plays itself, in MixMusic or on Spotify Connect,
  play where Spotify plays them, and a cast on the cast device (#343).
- Show what plays in the overlay of a stream: turn on Now playing for
  overlays in Settings › Desktop, and add the address it shows as a
  browser source in OBS, for a card with the cover, the title and a
  progress bar. It listens on this computer only, at a port you can
  change, takes no commands, and also tells what plays as JSON, the cover
  and Server-Sent Events, for an overlay of your own (#344).
- One tile for each album, however many versions of it Spotify or YouTube
  Music lists: an album that came out explicit and clean, and its deluxe
  or remastered editions, show as one tile on an artist's page, in the
  search and in the library, which says how many versions it has. Its
  page opens on the explicit version, and a switch under its head goes to
  the others, named as their titles name them: Explicit, Clean, Deluxe
  Edition and so on. Prefer clean versions, in Settings › Playback ›
  Explicit content, opens the clean one instead; it's kept as
  `cleanVersions` in settings.json (#345).
- Arrange Home: Edit home, at its top, lists its shelves, which you drag
  into the order you like, or move with Alt+Up and Alt+Down (⌥↑ and ⌥↓
  on macOS). Hide the ones you don't want, and bring them back from the
  hidden ones' list. Add a shelf adds one of your mixes, a playlist of
  your library on YouTube Music or Spotify, an artist's new releases,
  Most played this month or your downloads. Your shelves keep their
  places as YouTube Music and Spotify change theirs, whose new shelves
  come after yours; Reset home puts Home back as it comes. settings.json
  keeps it, as `homeShelves` (#346).
- Choose a cover for a mix: Change cover…, in the More menu of its page
  or the menu of its tile, takes a PNG, JPEG or WebP image of yours, or
  the cover of one of its songs, and Use the songs' covers goes back.
  MixMusic keeps a copy, cut to a square, in `mix-covers` in the data
  folder, and shows it wherever the mix shows its cover (#347).
- MixMusic watches your folders of music while it runs: a file you add,
  change, rename or remove in them shows in the library within a few
  seconds, without a rescan, and a folder you copy in is read once, as
  the copy settles. It hears of them as Windows, macOS and Linux tell of
  changes. A folder it can't watch, as one on a network drive, says why
  in Settings › Playback › Music on this computer, and shows what changed
  after a rescan, as before (#348).
- Sort a list of songs by Plays, the songs you played most in MixMusic
  first, as your history counts them: liked and disliked songs, mixes,
  playlists, downloads and the music on this computer. And put a mix in
  order: drag a song onto another, or press Alt+Up and Alt+Down on its
  play button (⌥↑ and ⌥↓ on macOS), and the mix keeps the new order at
  once. A playlist of yours on YouTube Music moves its songs there too
  (#349).
- Keep MixMusic's main window above your other windows: Keep on top in
  Settings › Desktop, Keep the window on top, or not in the command
  palette, and Keep on Top in macOS's Window menu. MixMusic remembers it
  between starts, as `keepOnTop` in settings.json. The mini player stays
  on top either way (#350).
- The toast of a track that couldn't play has Details: what MixMusic
  tried, in turn, and why each try failed, such as YouTube's player API,
  yt-dlp, the stream, a download or the file, with the time. Copy puts
  them on the clipboard as text ready for an issue, without your
  accounts' names, cookies, tokens or your home folder's name. Settings ›
  About › Recent playback errors keeps the last 10 until MixMusic closes
  (#351).
- Choose what your Discord status shows, in Settings › Desktop under Show
  what plays on Discord: its two lines, from placeholders such as
  `{title}`, `{artist} · {album}` and `{service}`, the cover, a badge of
  YouTube Music, Spotify or a file on your computer at the cover's corner,
  the time left, and a Listen button that opens the track on its service.
  Keep while paused keeps a paused track, marked as paused, where a pause
  cleared it. A preview, as Discord's card has it, follows what you choose
  and type. At first it shows what it always did (#352).
- Control MixMusic on another computer of the same network: turn on
  Settings › Desktop › Remote control there, and it shows in the devices
  menu of the cast button here. Choose it, pair once with the code of 6
  digits it shows, and its page here shows what plays there, with play,
  pause, next, previous, seeking, the volume and the tracks after it.
  Settings › Desktop › Remote control lists the computers paired, each
  with Remove. There is no server and no account: the two computers find
  each other on the network and talk directly, encrypted, each sure of
  the other's key since the pairing (#353).
- On the page of another computer that MixMusic controls, its queue works
  as this computer's does: play a track of it, drag one onto another to
  move it, take one out, or clear it. The page's Move to button moves
  what plays here to that computer: the queue, the track and where it is,
  with shuffle and repeat, and pauses it here. Its tracks of YouTube Music
  and Spotify play there as that computer plays them; a music file of
  this computer plays from that computer's own file of the same song, by
  its tags, or is left out, which this computer tells (#353).
- Stats has a Your year tab, which looks back at a year of your own
  history: the minutes you listened, your top five songs, artists and
  albums, the month you listened most, the song the year began with, the
  song you played most often in a day, and the new artists you found.
  It shows for past years that have plays, and for the current year from
  December. Save image makes a card of it in your theme's colours, as a
  square or, with your top artists and albums too, as a tall one for a
  story (#354).
- Collaborate on playlists through YouTube Music and Spotify: Invite
  collaborators, in the More menu of a playlist of yours on YouTube
  Music, turns its collaboration on and copies the invite link, asking
  first to make a private playlist unlisted, which collaborators need,
  and Stop collaboration turns it off; Make collaborative does the same
  for a playlist of yours on Spotify, as Spotify's own apps do. Library ›
  YouTube Music and Library › Spotify list the playlists of others you
  collaborate on, with who made them, apart from yours. Add to YouTube
  Music playlist and Add to Spotify playlist, in a track's menu, add it
  to one of yours or one you collaborate on, and both are put in order by
  dragging, as a mix is; of a YouTube Music playlist you collaborate on,
  you take out the tracks you added. A mix's Share › As a YouTube
  Music playlist… makes it an unlisted playlist there, and copies its
  link (#355).
- Share, in the menu of a song, an album, a playlist or a mix, copies the
  link to its page, or to both its pages for a Spotify song MixMusic
  found on YouTube Music, and saves an image card of its cover, title
  and artist in your theme's colours, as a square for a chat or a tall one
  for a story. On the lyrics, Share lines saves the lines you choose as a
  card, with the song's cover, title and artist at its foot, and
  MixMusic's logo and name at its bottom right (#356).
- The mini player has a panel, one at a time, which its window grows to
  show, under it or above it at the foot of the screen, and opens with
  the next time: the queue, with your place in it, where a click plays a
  track and a right click opens its menu; the line of the lyrics sung
  now, word by word, and the next; the output devices, with the cast and
  Spotify Connect devices; and, after a track couldn't play, why, with
  Copy. It has shuffle and repeat too, and its progress seeks: click or
  drag it, or use its arrow keys, with the time under the pointer. Tab
  reaches every control, and Escape closes the panel (#371).
- Below the songs of a YouTube Music playlist of yours, Suggestions has
  five songs YouTube Music suggests adding to it, each with Add, and
  Refresh for five more. A song added joins the playlist at once, and
  the suggestions never play with the playlist (#380).
- A wavy progress bar: with Wavy progress bar on in Settings ›
  Appearance › Colour and type, the played part of the seek bar, in the
  player bar and on the now playing page, is a gentle wave that moves
  along while music plays and eases flat when you pause. It holds still
  while your system asks for less motion, and seeking works as before.
  It's off at first, and kept as `wavyProgress` in settings.json (#382).
- Choose the volume's curve: Volume curve in Settings › Playback ›
  Volume. Natural, the default, gives the slider even steps of loudness,
  each tenth of it 6 dB, as before; on Linear, the level grows evenly
  along the slider, so that its middle is 6 dB down rather than 30. The
  slider stays where it was when the curve changes. Spotify tracks play
  on the same curve, in MixMusic and on Spotify Connect, and so do the
  volume keys and the mini player's volume. It's kept as `volumeCurve`
  in settings.json (#383).
- Record memory use, in Settings › About, for a report of MixMusic taking
  too much memory: while it's on, MixMusic writes how it uses its memory
  to `memory.log` in the logs folder each minute, its Go heap's and the
  whole app's as the system tells it, and saves a heap profile there once
  it passes 1 GB, or when you press save a heap profile. They hold only
  how MixMusic uses its memory, nothing of your music or accounts, and
  Report a problem tells of them. It's off again at the next start
  (#384).
- Hide explicit content, beside Prefer clean versions in Settings ›
  Playback › Explicit content, and off at first: the songs, albums and
  videos Spotify or YouTube Music mark explicit don't show in the search
  and its suggestions, on Home, in Explore, on artists' pages, in the
  playlists and mixes of others, or in radios and autoplay, and never
  play, not even one you pick. Your own playlists, liked songs, library
  and queue list them dimmed, with a note, and Prefer clean versions
  stays on meanwhile, its albums' switch without the explicit version.
  Songs on this computer are explicit when their tags' content advisory
  says so. It's kept as `hideExplicit` in settings.json (#427).
- Play audio as your account, in Settings › Playback › Sound beside
  Quality, and off at first: while you're signed in to YouTube Music,
  MixMusic asks yt-dlp for each track's audio as your account, so a
  YouTube Music Premium account hears Premium's higher bitrate, Opus of
  format 774 or AAC-LC of 141, near 256 kbit/s. YouTube may flag an
  account used this way, and tracks may start more slowly, as the switch
  says. A track it can't get this way, or whose audio YouTube refuses,
  plays as before, found signed out. When MixMusic sees your account has
  Premium, it offers the switch once, and never turns it on by itself.
  It's kept as `audioAsAccount` in settings.json (#471).
- Sign in to YouTube Music with your own browser, where Google refuses
  the sign-in window: Settings › Accounts › YouTube Music lists the
  browsers found, of Firefox and Zen. The one you choose opens with a
  new, empty profile of its own at YouTube Music's sign-in; once you
  signed in there, MixMusic takes the session, closes the browser and
  deletes the profile, and keeps the session encrypted, as the window
  does. Closing the browser, cancel, or 10 minutes end it, and the
  profile goes too. Your own profiles are never read (#472).
- Lyrics are asked first of Better Lyrics, for lyrics timed word by word,
  which it has for some songs Unison doesn't; Unison and LRCLIB follow
  when it has none, is busy or can't be reached, and the line under the
  lyrics says which one they came from. It's asked only for tracks that
  have an album and a length (#473).
- A song's menu has a Copy submenu: Copy link (moved there), Copy title,
  Copy artist, which copies all of its artists separated by commas, and
  Copy "Artist - Title" (#474).
- Track info of a YouTube Music track tells how its stream was found:
  through YouTube's player API, or yt-dlp's quick or full run, with the
  arguments yt-dlp ran with, your session's file, tokens and home folder
  hidden, and whether it was asked for as your account or signed out.
  Copy stream URL copies the address of the audio MixMusic plays, which
  stops working after a few hours and is tied to this network (#475).
- Homebrew installs MixMusic on a Mac, and `brew upgrade` updates it:
  `brew install --cask fzn0x/tap/mixmusic` (#476).
- Let AI assistants control MixMusic over MCP, the Model Context
  Protocol: turn on Let AI assistants control MixMusic in Settings ›
  Desktop, and add the command it shows, MixMusic with --mcp, to an
  assistant such as Claude Desktop. It can tell what plays and what comes
  next, play, pause, skip, go back, seek, set the volume, search and play
  or queue what it finds, and play your liked songs, mixes and
  playlists. Each thing it does shows a toast. Only the assistants of this
  computer reach it, with a key MixMusic keeps in its data folder, and
  turning it off ends every session at once (#477).
- On Windows, Settings › Desktop › Windows Firewall tells whether other
  computers and cast devices on your network can reach MixMusic, for
  remote control and casting, and why not when they can't: Cancel on
  Windows' question, a public network, "Block all incoming connections"
  or an organization's firewall. **Allow** lets MixMusic in on private
  networks with one approval from Windows, an administrator's, which a
  user who isn't one can get too; **network settings** opens the page that
  makes a network private. Remote control's group says so while it's on,
  and a cast device that can't reach MixMusic points there (#496).
- Settings › Playback › Spotify tracks tells how to hear Spotify in
  lossless: Spotify streams it only to its own apps and some Spotify
  Connect devices, so it plays with On Spotify Connect alone, once it's on
  in the Spotify app (profile picture › Settings and privacy › Media
  quality › Lossless), or, for another Spotify device, from the phone's
  devices menu › Change quality settings › Lossless. It needs Premium, or
  Premium Platinum where Spotify sells Lite, Standard and Platinum plans
  (#498).

### Changed

- When YouTube's player API gives MixMusic no stream, as while it rests,
  yt-dlp first finds the track's audio a quick way: as YouTube's app for
  visionOS alone, which needs no JavaScript challenge solved, rather than
  the several seconds of the computer's time the full way takes. The full
  way runs when the quick one finds no audio, and for 5.1 surround mixes.
  The log tells which way found the stream, and how long each took (#378).
- When YouTube's player API refuses three tracks in a row, MixMusic asks
  for the third once more with a new visitor ID, then leaves it alone for
  2 minutes rather than 30, and twice as long each time it's refused
  again, up to 30 minutes: tracks found by the slower yt-dlp meanwhile
  were a delay that lasted half an hour. A track the player API doesn't
  answer for in time counts as a refusal, and the next waits 2 seconds
  for it rather than 4. The log says how long it rests (#379).
- Adding a song to a YouTube Music playlist or a mix that holds it
  already says "Already in" the playlist, with Add anyway, which adds it
  a second time, as YouTube Music does. Other refusals say what they
  are, rather than that the song may be in the playlist already (#381).
- Unison's lyrics now credit the person who submitted them, as Unison
  asks of apps from 7 February 2027: "lyrics from Unison · submitted by
  <name>", with Unison linked to the song's page there and the name to
  their page. A lyrics card made from them names both too. Other sources'
  credits link their names rather than print their addresses, and
  MixMusic asks Unison at its new address, unison.betterlyrics.org (#494).

### Fixed

- A song or a folder of music whose name isn't valid UTF-8, as on some
  Linux drives, plays and stays in the library after a restart. Such a
  song no longer fails as File not found until the scan ends, nor reads
  again in every scan, and such a folder no longer shows as not there:
  settings.json and the index of the music on this computer keep their
  paths in base64. So do the downloads folder, the color file and the
  yt-dlp of your own (#367).
- A folder of music whose subfolder can't be read, as one MixMusic isn't
  allowed to read, or whose drive is unplugged partway through a scan,
  keeps its songs in the library until a scan reads it again: a song
  leaves only once its file is truly gone. Settings › Playback › Music on
  this computer tells how many folders in it can't be read (#368).
- A downloaded song, or one on this computer, whose file can't be read
  no longer waits for the network while you're offline, which wouldn't
  help: it's tried again at once, and then skipped, saying why, as File
  not found or Can't read the file, rather than that the network failed
  (#369).
- An MP3 on this computer of a variable bitrate, whose Xing or VBRI
  header counts its frames but which has no LAME tag, shows its real
  length in the library and as it starts to play: MixMusic took its first
  frame's bitrate for the whole file, which can be far off. A header that
  counts more frames than the file could hold no longer makes a track
  hours long. The music on this computer is read once more after the
  update, so the songs already there get their real length too (#370).
- A Spotify track played in MixMusic no longer runs on past its end when
  a YouTube Music song comes after it in the queue: its time counted on
  past the track's length, and the next song never played. Now the next
  song plays, and the time stops at the track's end (#373).
- YouTube Music tracks no longer start up to half a second late while
  MixMusic waits to learn whether they have a 5.1 surround mix, which on
  a slow connection often came late or not at all. A track starts as
  soon as its stereo audio is found, whether 5.1 surround is on or off,
  and the 5.1 button shows a moment later, once YouTube says the track
  has a mix; with 5.1 on, the track then plays it from where it is (#377).
- Installing an update no longer fails when GitHub's address of the
  newest release's files times out (504 Gateway Timeout) while the
  release itself answers: MixMusic reads the update from the release's
  own address instead (#412).
- Installing or updating yt-dlp no longer fails when GitHub's address of
  the newest release's files fails while the release itself answers:
  MixMusic downloads it from the release's own address instead (#431).
- A song on this computer whose file is cut short while it plays now
  says "Can't read the file" and moves on, instead of ending at the cut
  as if the song were over. Seen with FLAC and MP3 files
  (#456, #466).
- With "Play 5.1 surround when a track has it" on, a YouTube Music track
  with a 5.1 surround mix no longer sits silent for some 5 seconds while
  yt-dlp finds its mix and YouTube starts serving it, and turning 5.1 on
  mid-track no longer silences it either. The track plays in stereo
  meanwhile and goes on in 5.1 from where it is once the mix is ready; a
  mix that can't be had leaves it in stereo, saying why. A mix found
  before, or in the offline cache, still plays at once (#457).
- Stats › Your year's story card starts with a file name of its own,
  "MixMusic 2025 story.png", so that saving it beside the square card
  no longer offers to replace that one (#458).
- An album's edition named after a colon, as "…: Deluxe Edition", or with
  words of its own beside a word such as Deluxe, Expanded, Anniversary or
  Edition, now joins its album's tile, as other editions do (#459).
- MixMusic with remote control on no longer freezes as it starts, and
  turning remote control on or pairing for the first time no longer can
  either (#464).
- A track YouTube plays only to signed-in viewers, as M83's "Midnight City"
  signed out, says so in plain words, and that Play audio as your account
  can play it, rather than yt-dlp's advice on cookies; and the log keeps
  each track that couldn't play, with why, for a report of the problem
  (#511).
- An MP3 of a variable bitrate cut short, as the start of a longer file,
  lists as long as it plays, rather than less than half of it (#514).

## [0.5.10] - 2026-11-08

Play the music files on your computer beside Spotify and YouTube Music
(#317). On macOS, MixMusic plays Spotify itself, as on Windows, and the
visualizer hears it (#295, #304). Follow artists without an account,
and see their new releases on Home (#310). The search finds YouTube's
videos, such as DJ sets (#331), its suggestions play songs and open
albums, artists and playlists (#327), and a YouTube Music song can join
your library without a like (#328). Notifications show the track's
cover (#102), and a Flatpak comes for Linux on Arm64 (#294). MixMusic
takes about half the memory it took (#309), Aurora no longer makes the
app lag (#325), and a second start no longer crashes it (#305).
MixMusic 0.3.0 and later offer this version in Settings › About, except
the Linux x64 copies of 0.5.6, which don't start: install it from the
release page.

### Added

- The notification of a track that starts shows its cover, a track on
  this computer's too, cut to its centre square as the player bar shows
  it: in place of the tray icon on Windows, attached on macOS, where it
  grows as the notification expands, and as the notification's image on
  Linux. A cover that hasn't downloaded within 2 seconds leaves the
  notification without one, as before (#102).
- MixMusic builds from source as Flathub builds apps, and CI checks that
  build with every change. MixMusic isn't on Flathub for now. A copy
  built this way calls itself Flathub in Settings › About, offers no
  `.flatpak`, and runs the yt-dlp that comes with it rather than
  downloading one (#293).
- A Flatpak for Linux on Arm64, `mixmusic-<version>-linux-arm64.flatpak`,
  beside the x64 one, for the Raspberry Pi 5, Asahi Linux and Snapdragon
  laptops: `flatpak install ./mixmusic-<version>-linux-arm64.flatpak`.
  In an Arm64 Flatpak, Settings › About offers each new version's Arm64
  bundle (#294).
- On macOS, MixMusic plays Spotify tracks itself, with no Spotify app
  open, as on Windows: In MixMusic, from Spotify in Settings › Playback,
  the default of a new install. Spotify's own player plays them, at
  Spotify's quality, with FairPlay, macOS's own protection for Spotify's
  audio, and MixMusic shows among your Spotify devices. It needs Spotify
  Premium. An install that chose a way before keeps it (#295).
- On macOS 14.2 and later, the visualizer and the plugins' analyser hear
  the Spotify tracks MixMusic plays itself, as on Windows. macOS asks
  once, the first time the visualizer would hear one, whether MixMusic may
  record what other apps play; MixMusic only analyzes that audio, and
  never records or sends it. It hears Spotify only while the visualizer or
  a plugin shows it (#304).
- Follow artists without an account: signed out of their service,
  Follow on an artist's page keeps them in MixMusic, and signed in, it
  follows them on YouTube Music or Spotify, as before. Follow and
  Unfollow are in the page's More menu and in the menus of artists'
  tiles too. Library › Artists lists the artists you follow, in MixMusic
  and on each service, and Home's "New from artists you follow" shows
  their albums and singles of the last eight weeks, or of this year where
  YouTube Music tells only the year. MixMusic asks for an artist's
  releases at most every 12 hours, and never follows on a service on its
  own (#310).
- The system's media controls, Windows' media flyout, Now Playing on
  macOS and MPRIS on Linux, show the cover of a track on this computer,
  as they show an online track's (#317).
- Play the music files on your computer beside Spotify and YouTube Music.
  Add folders of music in Settings › Playback › Music on this computer,
  and Library › On this computer lists their songs, albums and artists,
  with the tags and covers your files hold; the search finds them too, in
  a section of their own. Open files with Open music files… (Ctrl+O, ⌘O
  on macOS), or drop them on the window, and they play at once. MixMusic
  plays MP3, without gaps, FLAC, WAV, M4A, and Opus and Vorbis in Ogg,
  reads a folder again only where files changed, and uploads nothing.
  Tracks on this computer join the queue, your mixes and your liked songs;
  one whose file is gone shows greyed, as File not found, and is passed
  over (#317).
- The search box suggests songs, albums, artists and playlists from
  YouTube Music below the searches it suggests, each with its cover and
  what it is and by whom. A song plays at once, with its radio after it
  in the queue when Autoplay is on; an album, artist or playlist opens
  its page. The arrow keys move through them all, and in a short window
  the suggestions scroll (#327).
- Keep a YouTube Music song without liking it: Add to library in a
  song's menu saves it to your library on YouTube Music, as its own Save
  to library does, so it stays out of your likes, which shape what
  YouTube Music recommends. Library › YouTube Music lists them in Songs
  in your library, whose menus take them out again (#328).
- The search finds YouTube's videos too, such as DJ sets, live
  recordings and fans' uploads, which aren't songs of YouTube Music's
  catalog: All shows the first five under the songs, and a new Videos
  pivot lists every one (#331).

### Changed

- On Windows 11, the tray icon's menu opens above the taskbar, centred on
  the icon, as the system's own menus do. On Windows and Linux, the
  sidebar's labels are in Selawik Semilight, as on macOS, rather than in
  Light (#102).

### Fixed

- No notification repeats what the mini player shows while it is in
  front, as none does for the main window: neither the track that starts
  nor a like or a dislike, as from a global shortcut. On a MacBook, the
  track's notification doesn't show either while the player around the
  notch is open (#289).
- The synced lyrics of a music video longer than its song, as one that
  opens with a scene before the song, no longer light up each line too
  early: LRCLIB's lyrics, timed for the song, show without their times,
  with a note saying so. Lyrics Unison has of the video itself stay
  synced (#290).
- The downloads no longer ship `resources.go`, a file of MixMusic's
  source code, nor copies of its icons that it never reads beside the
  app: the Linux archive holds `mixmusic`, `mixmusic.desktop` and
  `mixmusic.png` alone, and the `.deb`, the `.rpm`, the AppImage, the
  macOS app, the Windows installer and the portable zip lose them too
  (#303).
- MixMusic no longer crashes when it's started again while it's still
  starting, as by a second double-click, or by opening it while it starts
  at login. It finishes starting, then shows its window. A click on its
  Dock icon on macOS during the start no longer crashes it either (#305).
- MixMusic takes about half the memory it took while it plays: on a Mac,
  about 200 MB rather than about 400 MB. The artwork in the sidebar, which
  turns over now and then to show what plays next, left behind what it
  drew for each turn (#309).
- A Spotify artist's page asks for their albums and singles ten at a
  time, the most Spotify now allows, so they show again where Spotify
  refused the larger page (#319).
- Aurora no longer makes the whole app lag. Its northern lights had the
  graphics card paint the window over and over in every frame: on a Mac,
  pages scrolled at about 16 frames a second, and the lights alone kept
  the graphics card 80% busy. They look the same, pages scroll at 60
  frames a second as in the other themes, and the drifting lights take
  about 6% of it. Glasshouse's lights, drawn the same way, scroll
  smoothly again too (#325).
- On a MacBook, the black of the player around the notch is square
  against the top of the screen, as meant: its rounded corners reached a
  few pixels down into it, which left its top corners slightly
  see-through (#335).

## [0.5.9] - 2026-11-06

Podcasts from YouTube Music and Spotify, which start where you left them
on another device (#10, #231). Layouts apart from the theme: MixMusic
opens in Blend, the new default, after the update, and Tiles keeps the
look you had (#68); four new themes come with them, and the colours of
pywal, matugen or a file of your own (#68, #74). New too: downloads
that play without the network (#78), dislikes (#77), global shortcuts
(#80), signing in to YouTube Music from a browser (#96), skipping songs
made with AI (#97), speed (#99, #198), the picture of music videos
(#103), live streams (#123), 5.1 surround (#124), casting (#201) and a
player around a MacBook's notch (#46). Lyrics come from Unison first,
can be translated, show in Latin letters, and light word by word
(#135, #136, #137, #197, #238, #243). MixMusic connects through
Windows' proxy (#228), reads playlists of up to 20,000 tracks (#195),
reaches your YouTube Music history again (#261), and plays from another
YouTube server when one doesn't answer (#262). MixMusic 0.3.0 and later
offer this version in Settings › About, except the Linux x64 copies of
0.5.6, which don't start: install it from the release page.

### Added

- Podcasts from YouTube Music and Spotify: a podcasts pivot in the search
  finds shows and episodes, a show's page lists its episodes newest first,
  with their days and lengths, and Library › Podcasts keeps the episodes
  you're listening to and the shows you follow, which are saved on their
  service too when you're signed in. An episode plays from where you left
  it, without a crossfade, and the queue that ends on one stops rather than
  start a radio; episodes don't scrobble, and the stats leave them out.
  Spotify's episodes play only from Spotify, in MixMusic or on Spotify
  Connect, and signing in to Spotify again lets MixMusic start them where
  you left them on another device (#10).
- A player around the notch of a MacBook's screen. While a track is
  loaded, the black around the camera widens with its cover, and bars
  that move while it plays. Click either side for a panel with the
  player, the progress and the line of the lyrics sung now; Escape, a
  click on either side or moving the pointer away for two seconds closes
  it, and its cover opens MixMusic on the now playing page. It shows over
  every app and on every Space, full screen too, leaves the keyboard in
  the app you were using until it opens, and stays while MixMusic is in
  the tray. Turn it off in Settings › On the desktop, which shows the
  switch only on Macs with a notch, or with `notchPlayer` in
  settings.json. Other Macs, external displays, Windows and Linux show
  nothing new (#46).
- Layouts, in Settings › Appearance, apart from the theme: Blend, now the
  default, has rounded shapes and springy motion on dense rows of big
  covers in cards, under bold headings; Expressive, after Material 3
  Expressive, has tonal fills, pill buttons and chips, large rounded
  cards, a floating player bar and springs; Crate is dense and
  restrained, so that the covers do the work; and Tiles is MixMusic's
  look so far, with flat tiles and giant lowercase words. Every theme
  shows in every layout. MixMusic opens in Blend after the update: to
  keep the look you had, choose Tiles. It's `layout` in settings.json
  too (#68).
- Four themes: Material and Material Dark, whose every colour is made
  of the cover that plays (with Follow the artwork, on by default), in
  Roboto Flex, and Walnut and Walnut Light, walnut and warm paper lit by
  tangerine, with heavy condensed headings. MixMusic grows by about
  0.5 MB with the two new typefaces (#68).
- Colours from a file, in Settings › Appearance: MixMusic wears the
  colours pywal or matugen make of your wallpaper, or those of a file of
  your own, and changes colour as the file does, with no reload. The theme
  keeps its type, corners and effects. MixMusic changes the file's colours
  that wouldn't read, keeping their hue; a file with one set of colours,
  as pywal's, decides whether MixMusic is light or dark, title bar
  included; and while Follow the artwork is on, as it is by default, the
  cover playing still sets the accent (#74).
- Dislike songs you never want to hear again: with the thumbs-down beside
  the heart in the player bar, on the now playing page and in the mini
  player, with Dislike in every track's menu, with Ctrl+D (⌘D on macOS),
  or from any app with a global shortcut of your own. MixMusic then passes
  over them as the queue moves on, forward and back, moves on at once from
  the song you disliked as it plays, and leaves them out of radios; a
  toast's undo takes a dislike back and goes back to the song where it
  was. A song you pick yourself still plays, and the play buttons of
  albums, playlists, mixes and artists start at their first song you don't
  dislike. A song is liked or disliked, not both: disliking a liked song
  unlikes it, on Spotify too. Signed in to YouTube Music, dislikes of its
  songs go there too; Spotify takes none, so those stay in MixMusic. The
  library lists them in a new disliked pivot, the queue shows the songs it
  skips, and Settings › Playback turns the skipping off. The mini player's
  artwork is narrower, to make room for the button. Plugins get
  `api.library.isDisliked` and `setDisliked` (#77).
- Downloads: download tracks, albums, playlists, mixes and your liked
  songs from their menus and pages, and they play without the network.
  They stay until you remove them, apart from the offline cache, and
  gather in Library › Downloads, where you see what downloads and why one
  failed. Spotify tracks download as their recording on YouTube Music.
  Track rows show a mark for each download. Two download at a time, in the
  quality of Settings › Playback, and they wait while you're offline, on a
  metered connection unless you allow it, and when YouTube turns requests
  down, going on where they stopped, after a restart too. Settings ›
  Playback shows them, the folder they're in, which you can change, and
  the switch for metered connections. A live stream doesn't download: a
  playlist holding one downloads the rest, and once MixMusic has found it
  live its menu offers no Download. While you're offline, the queue now
  skips tracks that aren't downloaded or cached, without an error for
  each, and waits for the network only once none is left (#78).
- Global shortcuts: keys of your own that play or pause, skip, turn the
  volume up or down, mute, like what plays or show MixMusic whichever
  window is in front, with its window closed to the tray too. Record them
  in the new "from any app" group at the top of Settings › Shortcuts.
  None are set on a new install. They need Ctrl, Alt or the Windows key
  (Super on Linux, ⌘ or ⌃ on macOS); F1 to F12 may stand alone, but F12
  on Windows. While MixMusic runs, those keys do nothing else, in its own
  window too, so a window shortcut of another command gives them up.
  Keys the system refuses, being in use already, stay yours, with the
  reason on the row and try again; MixMusic tries again at each start.
  Liking from another window shows a notification when notifications are
  on. The media keys stay as they are (#80).
- Sign in to YouTube Music without the sign-in window, in Settings ›
  Accounts: import the session of a browser you signed in with (Firefox,
  Chrome, Chromium, Edge, Brave, Opera, Vivaldi, Helium, Zen, and Safari
  on macOS), which MixMusic reads with its yt-dlp, keeping YouTube's
  cookies alone, or paste the Cookie header of a signed-in tab. A session
  signed in to several Google accounts, or with brand channels, asks
  which to use, and keeps it beside the session. Close the browser before
  you import; recent Chrome on Windows seals its cookies, so use Firefox
  or paste a header there (#96).
- Skip songs made with AI, in Settings › Playback and off by default: as
  the queue moves on by itself, at the end of a song, on Next and
  Previous, into autoplay's radios, and from the play and shuffle buttons
  of a list, MixMusic passes over the songs YouTube labels as made with
  AI. YouTube labels only some of them, so others still play. A song you
  pick by name plays anyway. Skipped songs stay in the queue, dimmed, and
  one notice tells of them. MixMusic asks YouTube about each song once,
  signed out, which can add up to half a second before a song you skip
  to starts; a song YouTube doesn't answer for within 10 seconds plays.
  Spotify songs are checked by their recording on YouTube Music when they
  play from there (#97).
- Play songs faster or slower, from half speed to three times, at their
  own pitch: Settings › Playback › Speed, or Speed up, Slow down and
  Normal speed in the command palette, which have no keys until you give
  them some in Settings › Shortcuts. The player bar shows the speed after
  the artists while it isn't 1×. The clock, the seek bar and synced lyrics
  keep the track's own time, a crossfade lasts the seconds you hear, and
  Last.fm counts how much of a song you heard. The system's media
  controls move on at the speed, and setting the rate over MPRIS sets it.
  Spotify plays its own tracks at their own speed, and live streams play
  as they're broadcast (#99).
- Music videos can show their picture on the now playing page, in place of
  the cover: turn on "Show the video of music videos" in Settings ›
  Playback, or press the video button beside the transport while one
  plays. The picture is muted and follows MixMusic's own sound, pausing
  and seeking with it. It shows only for official music videos and
  uploads, never for songs or live streams, and keeps the cover where the
  system has no web view (WebView2 on Windows, WebKitGTK on Linux). The
  picture is fetched as it plays, about 3 MB a minute at 360p, the lowest
  quality with data saver, and nothing while it's paused or not shown: on
  another page, with the window hidden or minimized, or with the mini
  player open. While the system asks for less motion, a button on the
  cover plays it. A web view then runs beside MixMusic, which takes memory
  until a minute after the last picture (#103).
- Live streams play, such as YouTube's 24/7 radio channels: from about 15
  seconds behind the broadcast, for as long as it goes on. The player bar
  and the mini player say "live" in place of a time and a length, with no
  seeking, and Previous goes to the track before. A live stream ends only
  when its broadcast does, isn't kept in the offline cache, and isn't
  scrobbled to Last.fm, which hears only that it plays; Discord shows how
  long it played. It plays at its own level, as YouTube measures none for
  Even loudness. After a pause of up to about an hour it goes on from
  where it was, after a longer one from near the live edge. Data saver
  plays its 22 kHz stream (#123).
- For developers: an AC-3 decoder in Go (`ac3`), written from the ATSC
  A/52 standard: every channel layout up to 5.1 and every tool of the
  standard, decoded into six channels, with the stereo downmix each
  stream's own mix levels ask for, and the `dac3` box of MP4 files (#124).
- For developers: the `ac3` package decodes E-AC-3 too, of ATSC A/52's
  Annex E: frames of 1 to 6 blocks, spectral extension and the adaptive
  hybrid transform among its tools, and the 5.1 of a stream of more
  channels or of objects; and reads the `dec3` box of MP4 files (#124).
- 5.1 surround: a track YouTube Music has a 5.1 surround mix of, beside
  its stereo one, shows a 5.1 button by the player, which plays the
  surround mix from where the stereo one was. On a 5.1 output device the
  six channels play as they are; on headphones or two speakers they are
  mixed down to stereo, as the track's own downmix levels say. The choice
  stays for later tracks: "Play 5.1 surround when a track has it" in
  Settings › Playback, off by default. While it is on, stereo tracks play
  on the front left and right speakers of a 5.1 system, the surround mix
  of a track goes to the offline cache beside its stereo audio, and a
  surround mix that can't play gives way to the stereo one. The surround
  mix plays at the speed you set, as the stereo one does; downloads keep
  the stereo audio, which plays while you're offline (#124).
- Lyrics come from Unison first, an open, crowdsourced database of
  lyrics, then from LRCLIB, then from YouTube Music, so more tracks have
  synced lyrics. Unison is asked by the track's video ID, or by its
  title, artist, album and length, and the lyrics panel ends its lyrics
  with "lyrics from Unison (https://unison.boidu.dev)", as their licence
  asks. While Unison is out of reach, lyrics come from LRCLIB as before,
  after a wait of 3 seconds at most (#135).
- Lyrics in another language can be translated: turn on "translate"
  beside the lyrics, in the lyrics panel or on the now playing page, and
  each line shows its translation under it, smaller, moving with it in
  synced lyrics. The switch shows for lyrics in another language than
  the one they translate to, the system's by default, which "Translate
  lyrics to" in Settings › Playback changes, and is remembered for the
  next song in the same language. While it's on, the lyrics of the track
  playing and its video ID go to Unison, which has Google translate them;
  nothing is sent while it's off, as it is by default. Each translation
  is kept on disk, so a song is translated once. When the service is
  busy, the lyrics show untranslated with "Translation isn't available
  right now." and try again (#136).
- Japanese lyrics can show in romaji: turn on "romaji" beside them, in
  the lyrics panel or on the now playing page, then choose "romaji
  under" or "romaji only", as "kyō wa ii tenki" for 今日はいい天気. With
  translate on too, a line shows the Japanese, its romaji, then its
  translation. The romaji is made on your computer, and the lyrics
  aren't sent anywhere for it. The first time, MixMusic downloads the
  dictionary of the readings of kanji, 11.7 MB, from GitHub, and keeps
  it in its cache: until it's there, or while it can't be downloaded,
  kana show in romaji and kanji as they are. While Japanese lyrics show
  in romaji, MixMusic uses some 90 MB more memory, which it gives back a
  few minutes after (#137).
- Lyrics in Korean, Chinese, Russian or Arabic can show in Latin letters:
  turn on "romanize" beside the lyrics, then choose "romanized under",
  each line with its romanization under it, or "romanized only", in
  place of the line. With translate on too, a line shows the original,
  its romanization, then its translation. The choice is remembered for
  the next song in the same language. Arabic's romanization comes with
  the translation from Unison: while it's on, Arabic lyrics go to Unison
  with the track's video ID (#137).
- Lyrics timed word by word, as Unison has many, light each word of the
  line sung now as it's sung, in the lyrics panel and on the now playing
  page: the word fills with the accent from its start to its end, words
  sung stay lit, and words to come keep the colour of the lines to come.
  Background vocals light the same way. Lyrics timed line by line show as
  before, and so do lines shown in Latin letters in their place, which
  light whole. While the system asks for less motion, each word lights
  whole as it starts. Plugins reading lyrics get the words and their
  times too (#197).
- A speed button by the player, beside the volume, shows the speed while
  it isn't 1× and opens a menu of steps, from 0.75× to 2×, with a slider
  for the rest. The mini player has the steps in its menu, on a right
  click. Podcasts get a speed of their own, Podcasts in Settings ›
  Playback › Speed, 1× at first: episodes play at it, songs at theirs, and
  the button, the command palette's Speed up, Slow down and Normal speed,
  and the rate the media controls set change the speed of the kind that
  plays. While Spotify plays its own tracks or episodes, or a live stream
  plays, the button is dimmed, and its tip tells why (#198).
- On Linux, Settings › Accounts imports a YouTube Music sign-in from
  Firefox, Chrome, Chromium, Edge and Brave installed from Flathub too:
  each shows in the list of browsers as "Chrome (Flatpak)" and so on,
  apart from the same browser installed otherwise. MixMusic's Flatpak may
  read their profiles, read-only, to do so (#199).
- Scrolled down a playlist, an album, an artist or your liked songs, the
  top bar shows what you're in: its cover, its name, and Play, Shuffle
  and Download, which fade in as the page's head scrolls away, and show
  at once when your system asks for less motion. In a narrow window the
  name shortens, and Download moves into the bar's menu. The search and
  Sort of a playlist's tracks, and of your liked and disliked songs, stay
  pinned under the top bar while the list scrolls, and what you search
  or sort there shows from the list's start. Liked songs get Play and
  Shuffle buttons of their own (#200).
- Casting: a cast button by the player, shown while a Chromecast, a
  Google Home or Nest speaker, or a TV with Chromecast built in is on your
  network, lists them by name and model, and moves what plays there from
  where it was; "This computer" brings it back. The device plays YouTube
  Music tracks, and Spotify tracks in "Match" mode as their YouTube Music
  recording, with their cover, title and artist on its screen; Spotify
  tracks that play on Spotify Connect, or in MixMusic itself, stay where
  they play. Play, pause, seek, next, previous and the volume act on the
  device, and its own buttons and remote show in MixMusic. The queue stays
  in MixMusic, which sends each track as the one before ends, so tracks
  don't crossfade on a device. The device fetches the audio from MixMusic
  while casting, which may ask the first time whether MixMusic may take
  connections from your network: Windows' firewall does, and macOS asks
  for the local network. Live streams don't cast yet (#201).
- An episode shows its details where a song shows its lyrics: the side
  panel says Details, and it and the now playing page show the show, the
  views, the day it came out and its length, then the whole description.
  The show's name opens its page, times in the description, as 12:34 or
  1:02:03, play the episode from there, and links open in the browser.
  The chapter that plays lights up, and the notch player shows it with
  those before and after it. The details come from YouTube Music's
  Details tab, or from Spotify, when an episode plays, and are kept
  (#226).
- A playlist, an album, a mix or your liked songs that you downloaded
  download the songs added to them since on their own, as you open their
  page or refresh it. Over a hundred songs at once, or a gigabyte, wait
  for you to choose Download more, as a notice tells. A song that failed
  isn't tried again, and one whose download you removed isn't downloaded
  again: Download more still offers them. Songs taken out of a playlist
  stay downloaded with it until you remove its download. Download songs
  added later, in Settings › Playback, turns it off (#227).
- Pull a page down past its top to refresh it, with two fingers on a
  touchpad, a finger on a touchscreen, or the mouse wheel turned up there
  three notches or more. A strip above the page grows with the pull and
  says when letting go refreshes; the refresh is Refresh this page's,
  with its spinner and its toast when it fails. Scrolling that carries
  the page up to its top, a fling's momentum among it, never pulls, nor
  does Shift+scroll on a shelf, scrolling sideways, or scrolling the
  lyrics on the now playing page. Pages Refresh is dimmed on don't pull,
  and while your system asks for less motion the strip opens and closes
  at once (#229).
- The mini player has a volume button, after the heart and the
  thumbs-down: a click mutes and unmutes, the wheel over it turns the
  volume up and down a step a notch, as Volume up and Volume down do, and
  a small slider shows above it while the pointer is over either. Tab
  reaches the button, and goes on into the slider, whose arrows set the
  volume; Escape closes it. The wheel turns the player bar's volume too.
  The mini player's artwork is narrower in its narrowest window, to make
  room for the button (#230).
- Signed in to YouTube Music, an episode starts where you left it on
  another device, when that's newer than where you left it in MixMusic,
  and one you finished there starts from its start. While an episode
  plays, MixMusic tells YouTube Music how far you got, as its own player
  does, so that YouTube Music on your phone goes on from there. The switch
  that adds what you play to your history, in Settings › Accounts,
  governs it too (#231).
- Lyrics in every major script show in Latin letters made on your
  computer, nothing of them sent, and the "romanize" switch shows for
  them at once: Korean by the Revised Romanization, with its sound
  changes ("한국어" is "hangugeo"); Chinese in pinyin with tone marks, a
  character of several readings read by its word ("银行" is "yín háng"),
  simplified and traditional; Russian, Ukrainian, Belarusian, Bulgarian,
  Serbian, Macedonian, Kazakh, Kyrgyz and Mongolian, each by its own
  system; Greek, Armenian and Georgian; Hindi, Bengali, Punjabi,
  Gujarati, Odia, Tamil, Telugu, Kannada, Malayalam, Sinhala and the
  other languages of their scripts; Thai, a syllable apart; Tibetan;
  Hebrew and Persian; and Amharic. The English of a line, as in K-pop,
  stays as it is. Lines timed word by word light each word in Latin
  letters too, and the notch player shows the lyrics in Latin letters as
  the panel does. Arabic still comes from Unison, whose romanization has
  the vowels Arabic doesn't write: until it comes, and when it can't,
  Arabic shows in Latin letters made on your computer (#238).
- Lyrics in Lao, Khmer and Burmese show in Latin letters made on your
  computer too, nothing of them sent, and the "romanize" switch shows for
  them at once: Lao by BGN/PCGN ("ຫຼວງພະບາງ" is "louang pha bang"), Khmer
  by the UN's system, its vowels read by their consonants ("ភ្នំពេញ" is
  "phnum pénh"), and Burmese by BGN/PCGN, its sounds voiced as said
  ("မင်္ဂလာပါ" is "min ga la ba"), each a syllable apart. Lines timed word
  by word light each word in Latin letters too (#243).

### Changed

- The system's media controls (the Windows media flyout, macOS's Now
  Playing, and the desktop's controls on Linux) take each cover from the
  covers MixMusic keeps on disk, so a cover already shown in the window
  shows there at once, isn't downloaded again, and shows offline too. On
  Linux, the desktop reads it from a file in MixMusic's cache folder
  (`now-playing/`) rather than downloading it itself (#196).
- On macOS, the yt-dlp MixMusic installs starts in 0.2 seconds instead of
  8: MixMusic installs yt-dlp's unpacked build, which doesn't unpack Python
  again at every start. A track that only yt-dlp can play starts that much
  sooner, and so does Settings › Playback › Tools. The yt-dlp installed
  before is replaced a minute after MixMusic starts, at its update check,
  whatever its version. It takes about 120 MB on disk instead of 37 (#245).

### Fixed

- The notification of a new track shows again, once you hear it, while
  MixMusic is in the background. It never showed: the track changed while
  it loaded, and played only after. Between two tracks, Discord's status no
  longer goes away and comes back, the system's media controls no longer
  show the next track as paused for a moment, and the taskbar's play
  button no longer turns to Play and back (#145).
- While a track loads, it can't be paused or moved: the play button, the
  position and the lines of timed lyrics take no click until you hear it,
  and the keys, the media keys and the system's media controls do nothing
  either. A track counted as playing before its sound came, as YouTube held
  its audio back or Spotify's player still loaded it, and a move started
  its load over from there (#184).
- Spotify songs that play in MixMusic itself follow one another without a
  gap: Spotify goes on to the next by itself, where 1 to 2 seconds of
  silence came between them. MixMusic hears at once that a Spotify song
  ended, so a YouTube Music song after it starts without a wait too. When
  the queue changed meanwhile, as a song was played next, what Spotify
  went on to is silenced and the chosen song plays (#187).
- The sidebar shows MixMusic's name whole beside the logo. It showed cut
  short, as "mixmu…", in the Sakura theme, and in every theme with the
  compact density; it now shrinks a little where the theme's face is too
  wide for the sidebar (#191).
- With Crossfade on, a pause made in the last seconds of a song holds:
  the next song no longer fades in a moment later. Played again, the song
  fades into the next one while there's time, or the next one starts as
  it ends (#193).
- Choosing a YouTube brand channel never quietly uses the account itself.
  A brand channel YouTube lists without the ID MixMusic needs shows in the
  list, but can't be chosen, and says why. If YouTube Music still answers
  as the account itself after a switch to a brand channel, MixMusic goes
  back to the one used before and says so (#194).
- Playlists longer than about 1,000 tracks, and the songs liked on
  YouTube Music, are no longer cut short: up to 20,000 tracks are read.
  The first hundred or so show at once and the rest load beside them;
  Play and Shuffle, pressed meanwhile, wait for all of them, and the
  menu's queue items and the download show once they're read. A page
  that fails is tried again a few times, then the playlist says how many
  of its tracks loaded, with Try again; one past 20,000 tracks says where
  it was cut. Playing a long playlist from its tile, downloading it or
  copying it into a mix reads all of it first, which can take a while
  (#195).
- With the colours of pywal, matugen or a file of your own, the theme no
  longer goes back to the file's colours from before it changed, when
  Reload add-ons and the file's watch read it at the same time (#220).
- Removing the download of a playlist removes the songs taken out of it
  before you downloaded more of it, which used to stay downloaded for
  good (#227).
- On Windows, MixMusic connects through the proxy set in Windows'
  settings, as browsers do: a setup script, automatic detection or a
  proxy server, with its bypass list. It follows the setting as VPN and
  proxy apps turn it on and off. Before, it connected directly, so on a
  network that lets traffic out only through a proxy, songs were found
  but didn't play: "MixMusic could not reach YouTube's audio servers"
  (#228).
- Page titles and pivots are set in Selawik Light at every launch. In
  about half of them they were Selawik Semilight, heavier and wider, as
  the two faces both say they weigh 300 and the first registered won
  (#241).
- On macOS, Settings › Playback › Tools shows a JavaScript runtime you
  choose at once. It loaded for 8 seconds or more at each choice, as yt-dlp
  was asked its version again, and after a few choices in a row yt-dlp
  showed without it (#246).
- On macOS, MixMusic's name beside the logo shows whole: the window's
  buttons keep the top of the sidebar, with the button that folds it, and
  the logo and name go under them. The name was cut to "mix…", and the
  folded sidebar's button to unfold it was out of sight (#247).
- Ctrl and the keypad's + zoom in on Windows and Linux, and ⌘ and the
  keypad's + on macOS, where View › Zoom In now shows ⌘+. They did nothing,
  though the keypad's − zoomed out. As Ctrl+Shift+= does, they follow Zoom
  in while it keeps its own shortcut in Settings › Shortcuts (#251).
- A track YouTube Music has a 5.1 surround mix of shows the 5.1 button by
  the player, and plays the mix while "Play 5.1 surround when a track has
  it" is on. No track did: YouTube didn't list the mix where MixMusic
  asked for the stereo audio. The mix takes yt-dlp and a JavaScript
  runtime, which find it in a few seconds when it first plays (#257).
- In the Expressive layout, the sidebar's card of what plays shows whole
  above the floating player bar. In a window under about 800 px tall, as
  macOS's default one, it ran on under the bar, half of its title hidden;
  the sidebar's pages now sit a little closer there to keep the card's
  room, and in a window too short for it the card goes, in every layout
  (#258).
- A zoom chosen in the mini player is read out once, by the mini player.
  The main window, open behind it, showed it in a toast too, which screen
  readers read out as well. A zoom chosen in settings.json still shows
  its toast in the main window (#259).
- A track's "Add to YouTube Music playlist" lists your playlists the first
  time it opens. It said "Loading your playlists…" for as long as it was
  open, and listed them only once opened again. MixMusic now reads them
  once you're signed in, before any menu opens, and a playlist you make
  shows there at once. When YouTube couldn't answer, it says "Couldn't
  load your playlists", where it said "No playlists of yours", and asks
  again for the next time it opens (#260).
- Songs you play from YouTube Music reach your history there again, with
  "Add what you play to your YouTube Music history" on, so YouTube Music's
  home and radios learn from what you play in MixMusic. YouTube had begun
  answering MixMusic's request as if every video were unavailable, and no
  play reached the history. When YouTube gives no way to report a play,
  the log now says why (#261).
- A track whose audio is on a YouTube server that the network doesn't
  reach plays from another of YouTube's servers that hold it, as
  YouTube's own player does. It failed with "MixMusic could not reach
  YouTube's audio servers" after waiting on that one server for about 10
  seconds, while other tracks played fine; the next server is now asked
  within 3 seconds, and the tracks after it start with the servers that
  answered (#262).
- A song played from a shelf of the home page or Explore, such as Quick
  picks, counts as a play once it played 30 seconds, or half of a shorter
  one, as other songs do. It counted as soon as it started: skipped a
  second later, or failing to load, it still joined the history and
  Recently played, and went to the YouTube Music history (#264).
- A show saved on YouTube Music or Spotify, as when you followed it in
  another profile or on your phone, says Following on its page, and
  Following stops following it there. It said Follow, though Library ›
  Podcasts listed it under the shows saved there, and Follow followed it
  again (#271).
- A cover downloads once, however many windows and the system's media
  controls ask for it. Now and then, one that asked just as its download
  for another ended downloaded it a second time (#272).
- Spotify songs that play in MixMusic itself follow one another without a
  gap also after a seek into a song's last seconds. More than a second of
  silence came before the next song then, or a song of the queue was
  skipped: Spotify stops on the song a moment while it loads the next, and
  MixMusic took that for the end and told it to play the next song itself.
  A Spotify song sought into its last second no longer starts over instead
  of moving on (#273).
- An episode played from a show's page starts where you left it, in
  MixMusic or on another device, whatever played before. It started from
  its start when what played before was at the same place in its queue,
  as the first episode played while the first track of the queue before
  was current (#275).
- Lyrics are offered "synced" only when their lines can be followed in
  time. Lyrics of one timed line, or of lines all at one time, as LRCLIB's
  "probe" for Never Gonna Give You Up, offered it, and never moved; they
  are plain now, and another source's lyrics take their place when it has
  more of them (#277).

## [0.5.8] - 2026-11-02

Delete the playlists you made on YouTube Music, and take saved ones out of
your library (#75). F5 (⇧⌘R on macOS) refreshes a page without restarting
MixMusic (#92). A box on the Settings page finds a setting as you type its
name (#93), and what you save to `settings.json` applies while MixMusic
runs (#81). "Add to YouTube Music playlist" lists your playlists again
(#75), and "use it" on a marketplace theme works while the themes follow
the system (#174). MixMusic 0.3.0 and later offer this version in
Settings › About, except the Linux x64 copies of 0.5.6, which don't start:
install it from the release page.

### Added

- Signed in to YouTube Music, delete a playlist you made there from the
  More menu of its page, or from its tile in Library › youtube music:
  "Delete from YouTube Music…" asks first, since it goes from YouTube too
  and can't be undone. The tile of a playlist you saved has "Remove from
  library" instead. Either leaves the library at once; mixes copied from
  the playlist, and the queue, keep their tracks (#75).
- What you save to `settings.json` applies while MixMusic runs, as if
  changed in Settings, and MixMusic reads the file again before it saves,
  so it doesn't write over an edit it hasn't read. A key you take out goes
  back to its default, as at start: taking out `spotifyClientId` signs you
  out of Spotify, and plugins enabled in the file start without asking. A
  mistake is told with its line and column, and the file stays as you
  saved it until you fix it; if MixMusic quits first, it keeps your text
  as `settings.json.broken`. A file with a byte order mark, or in UTF-16 as
  Windows PowerShell 5.1 writes it, reads now, a `settings.json` that links
  to your dotfiles stays a link, and a file that didn't read at start is
  told of. Settings › Desktop and the command palette open the file (#81).
- Refresh this page asks the services again for what the page shows,
  without restarting MixMusic: press F5 (⇧⌘R on macOS), or the new
  button after the back and forward arrows. The page keeps showing what
  it has until the answers come, with a spinner in the button meanwhile;
  if the refresh fails, as offline, it keeps what it showed and one
  toast says why. Home, searches, albums, artists, playlists, Explore,
  your Spotify and YouTube Music libraries, the lyrics, the marketplace
  (past the ten minutes MixMusic keeps the registry) and Settings' checks
  refresh; plugin pages and widgets render again, running their cleanup
  first. Ctrl+R (⌘R on macOS) stays Repeat. The command is in the
  command palette, Settings › Shortcuts and macOS's View menu; if you
  gave F5 or ⇧⌘R to another command, it keeps it and Refresh starts with
  no key. The button is dimmed on pages that always show what is
  current, as liked songs and stats (#92).
- Search the settings: a box on the Settings page finds a setting by its
  name, its description, its group or its section, regardless of case,
  accents or spelling ("color" finds Accent colour), and keeps its
  control, so it can be changed right there. The search is part of the
  page's location, so Back returns to it, and each group found links to
  its section. Whenever something is typed, the command palette ends its
  list with "Search the settings for …", and a new command, "Search the
  settings", opens the box; Settings › Shortcuts can give it a key. The
  box sits under the sections' names, and doesn't take the focus when
  Settings opens. Settings › Appearance draws faster too: its theme
  cards no longer remake every theme's look in every frame (#93).

### Fixed

- A track's "Add to YouTube Music playlist" lists your playlists again,
  where it said "No playlists of yours" since 0.5.0. When YouTube Music
  won't let a track into a playlist, the toast says so, and you stay
  signed in: a refused edit no longer asks you to sign in again (#75).
- The save button of an album or a playlist you saved on YouTube Music
  says "saved" again, and pressing it takes it out of your library.
  YouTube Music draws that button with new icons now: MixMusic said
  "save", and pressing it saved it again (#75).
- Home's jump back in tile, recently played and your mixes follow what
  you play and the mixes you make or delete, rather than keep what they
  held when Home first showed. When Spotify or YouTube Music can't load
  its shelves, Home now says so under the others, with try again, rather
  than leaving them out unsaid (#92).
- After try again, signing in to another Spotify account or a refresh,
  your liked songs on Spotify start again at the first page, rather than
  keep the pages load more brought before (#92).
- Resetting a shortcut in Settings › Shortcuts gives the command its own
  keys back, from the command you gave them to, rather than leave it
  with none (#92).
- "use it" on a theme's card in the marketplace works while the themes
  follow the computer's light or dark mode: the theme becomes the one of
  the mode the computer is in, as the "use it" of the toast after an
  install already did. It changed a setting that nothing showed, then
  went away as if the theme were in use (#174).

## [0.5.7] - 2026-11-02

MixMusic starts again on Linux x64: 0.5.6's x64 downloads asked for a
system loader only NixOS has, so they didn't start elsewhere (#166). If
yours updated itself to 0.5.6, it can't update on its own: install 0.5.7
from the release page, or run install.sh again. After a music video,
Autoplay and Start radio carry on with songs (#90). Linux on x64 also gets
a Flatpak (#79). MixMusic 0.3.0 and later offer this version in
Settings › About, except the Linux x64 copies of 0.5.6.

### Added

- A Flatpak for Linux on x64, `mixmusic-<version>-linux-amd64.flatpak`,
  which brings GTK, WebKitGTK, the tray's library and Node.js for yt-dlp
  with it: `flatpak install ./mixmusic-<version>-linux-amd64.flatpak`
  installs it, and fetches the GNOME runtime from Flathub the first time.
  Settings › About calls it a Flatpak and offers each new version's
  file. Inside it, MixMusic shows in the desktop's media controls under
  its Flatpak's name, starts at login through the desktop's Background
  portal, and asks that portal to play on with close to the tray on. Its
  settings and library are its own, in
  `~/.var/app/io.github.fzn0x.mixmusic`, apart from a .deb or AppImage
  copy's: the README tells how to bring them over. Report a problem now
  says how MixMusic was installed (#79).

### Fixed

- After a music video, Autoplay and Start radio carry on with songs.
  YouTube Music makes the radio of a video out of videos, so Autoplay
  queued 25 more music videos, Start radio 49, and Autoplay kept to videos
  from then on. A video's radio now starts from its song, and a cover or
  other upload without one from a song its radio suggests, or else the
  song of one of its videos. That takes about half a second longer, and a
  second for an upload. A radio of songs no longer adds the covers,
  mashups and other uploads it suggests beside them, unless it has
  nothing else left (#90).
- MixMusic starts again on Linux x64. 0.5.6's x64 downloads, the .deb, the
  .rpm, the AppImage and the archive, asked for a system loader that only
  NixOS has, so they didn't start on other systems. A copy that updated
  itself to 0.5.6 can't update on its own: install 0.5.7 from the release
  page, or run install.sh again. Your settings and library are kept (#166).

## [0.5.6] - 2026-11-02

Zoom makes the whole interface larger or smaller, from 80% to 200%
(#106). YouTube Music tracks start in a moment (#69), play at an even
loudness (#83), and play when YouTube has them only in AAC (#120). When
the network drops, a song waits for it rather than MixMusic skipping
songs (#91). MixMusic has a new icon, shows what plays on Discord with
nothing to set up, and is under the MIT license or the GPL 3.0.
MixMusic 0.3.0 and later offer this version in Settings › About.

### Added

- The main window's title names the track that plays, for the taskbar,
  the window switcher and screen readers, and starts with "Paused:" while
  it's paused. Turn off "Show what plays in the window title" in
  Settings › Desktop to keep it to MixMusic's name (#105).
- Covers you saw are kept on disk, up to 256 MB, so they show at once at
  the next start, even offline. Settings › Playback says how many are
  kept, under the offline cache, and clears them (#73).
- Even loudness, in Settings › Playback and on by default: loud YouTube
  Music tracks are turned down to one level from their first note, from
  YouTube's own measure of each, so none jumps out. Quiet recordings keep
  their level. Loud masters are common, and play 4 to 7 dB quieter than
  before: turn up your system's volume, or turn Even loudness off, if they
  sound too quiet now. Once measured, tracks keep their level offline too,
  from the cache. Spotify tracks that Spotify plays keep Spotify's own
  loudness (#83).
- Zoom makes everything in MixMusic larger or smaller at once, from 80% to
  200%: text, icons, buttons, rows and artwork, drawn sharp at the new size.
  Ctrl+= (or Ctrl+Shift+=) zooms in, Ctrl+- zooms out and Ctrl+0 goes back
  to 100%, or ⌘ on macOS. The keys are in the command palette and Settings ›
  Shortcuts, where you can change them, and macOS's View menu has Zoom In,
  Zoom Out and Actual Size. Settings › Appearance has a Zoom select above
  Text size. Each change shows a toast with a reset button. The mini player
  zooms too, and its window grows and shrinks with it. A window too small
  for the zoom you chose zooms only as far as it has room for, and says so
  (#106).
- For developers: MixMusic's audio code is in Go packages anyone can
  import, documented on pkg.go.dev: an Opus decoder (`opus`), an AAC-LC
  decoder (`aac`), the audio of WebM and MP4 files (`webm`, `mp4`),
  sample rate conversion (`resample`), synced lyrics from LRCLIB
  (`lyrics`) and MixMusic's logo (`resources`).
- For developers: with Nix, `nix build` builds MixMusic for Linux from
  source, and `nix develop` gives the tools releases are built with, at
  the versions `flake.lock` pins. Releases are built that way and
  published with GoReleaser.

### Changed

- A new icon: two pink rings and a play button on black, in the app, the
  tray, the website and the README.
- MixMusic is dual-licensed: use it under the MIT license, as before, or
  under the GNU General Public License, version 3, whichever you prefer.
  Settings › About says so.
- Your Discord profile shows what plays without setting anything up:
  MixMusic has its own Discord application now, so you no longer create
  one and paste its ID. It is on unless you turn off Show what plays on
  Discord in Settings › Desktop, where you can still paste the ID of an
  application of yours to show its name. If you had set up your own
  application and turned it off, it stays off.
- Discord's member list says "Listening to MixMusic" rather than the
  artists, for Spotify and YouTube Music tracks alike; your profile still
  shows the title, the artists and the artwork. Discord's own Spotify
  status comes from your Discord account's link to Spotify: to show only
  MixMusic, turn off Display Spotify as your status in Discord's
  Connections.
- The Windows installer offers to close a running MixMusic before it
  upgrades it, and stops one that keeps running in the tray.
- When the network drops, a song waits for it and plays on from where it
  stopped once it's back, rather than MixMusic skipping songs until three
  in a row failed. The player bar says that it waits for the network,
  and the play button chooses whether the song plays then. Songs whose
  audio MixMusic holds, in the offline cache or found shortly before,
  still play meanwhile, and at the end of the queue the radio waits too
  (#91).
- MixMusic pauses as the computer goes to sleep, and stays paused when it
  wakes, ready where it was; a Spotify Connect device elsewhere plays on
  (#91).
- The volume slider has even steps of loudness: each tenth of it is 6 dB,
  and one press of up or down is about 3 dB at every level down to -40 dB,
  where it used to jump 6 dB or more near the quiet end. Your volume sounds
  as before; the slider shows it further right. Spotify played in MixMusic
  follows the same curve, and Spotify Connect devices get the same
  percentage as before for the same loudness. A plugin that sets a fixed
  volume with `api.player.setVolume()` gets that position's new loudness
  (#82).
- Data saver plays the original audio of the few videos that also come in
  YouTube's stable-volume version, which is no smaller and squeezes the
  sound (#83).
- Plugins are written in TypeScript: the community's sleep timer and
  spectrum, and the plugin API itself, which the type checker now holds to
  the types of `sdk/index.d.ts`. MixMusic still runs the JavaScript they
  compile to, so every plugin, and every installed version, works as
  before. The plugin docs show how to write and compile one.

### Fixed

- On macOS 26 and 27, macOS no longer runs an AutoFill helper for
  MixMusic's windows, which took CPU and could stall scrolling (#85).
- On macOS, Cmd+Q, the Dock's Quit and the tray menu's Quit end MixMusic
  even when a restart, as after an update, left it running without a
  window (#86). The restart that installs this version still runs the old
  version's code.
- On Windows, a frame the screen never takes no longer holds up MixMusic
  for a second (#87).
- On macOS, closing the window in full screen with "Close to the tray"
  on no longer leaves an empty, black Space: the window leaves full
  screen, then hides in the tray, and comes back in full screen (#84).
- After a restart, a queue of more than 500 tracks comes back on the
  track that was playing, where it was, with what comes up after it.
  MixMusic kept the queue's first 500 tracks, and when the track playing
  was past them it came back on the 500th, at the other track's place;
  it now keeps the 500 tracks around the one playing (#88).
- Changes to the queue made while a song is paused, or before anything
  plays after a start, are kept when MixMusic quits, as are the changes
  made right before quitting: the queue, where the song was, the volume
  and the colours of Settings › Appearance. This holds when Windows
  shuts down, restarts or signs out too (#89).
- Shuffle mixes in the tracks before the one playing that haven't played
  yet, as when you start an album or a playlist from one of its tracks:
  it left them out, and with Repeat all they played in the list's order.
  The track playing then comes first, so Previous starts it again. Your
  own tracks stay ahead of the radio's when you shuffle, and turning
  shuffle off puts the tracks you added with Play next or Add to queue
  back where you added them, after a restart too (#95).
- After a restart, the radio's tracks keep their "radio" mark in up
  next, and Add to queue still puts tracks before them (#95).
- YouTube Music tracks start in a moment, rather than several seconds
  after you press play: MixMusic asks YouTube for a track's audio itself,
  and runs yt-dlp only for the tracks YouTube won't give it that way, such
  as those made for children. The next track is found a second into the
  one playing, so skipping ahead is quick too (#69).
- A song whose audio stops arriving partway through, as when the
  connection drops or is slow, loads again where it was up to three
  times, waiting a little longer each time, rather than skipping to the
  next song the second time it happens. The play button shows that it
  loads meanwhile, a song paused stays paused, and the song has all its
  tries again once it plays on for ten seconds, or when it plays again
  with Repeat: one or Previous (#101).
- When three songs in a row can't play, MixMusic stops again rather than
  stepping through the rest of the queue (#101).
- A song whose audio stops coming, as when the connection drops, connects
  again after 15 seconds without a byte rather than two minutes, and
  keeps trying for two minutes, playing on as soon as the network
  answers. A slow connection no longer cuts off a long song's download
  every two minutes (#100).
- A song whose audio stops coming in its last second ends there, rather
  than pausing to load that moment again, or showing an error for a song
  that had all but finished, and Repeat: one plays it again (#94).
- A cover that fails to load on a flaky connection tries again within
  seconds, rather than staying grey for a minute, and the others of its
  service follow as soon as one loads. A connection that went silent is
  dropped in about half a minute. The log now says which service's
  covers failed and why (#73).
- Dialogs fit a window shorter than they are, as on a small screen at a
  large scale or with a tiling window manager: their title and buttons
  stay in view, and what lies between them scrolls. This covers the
  command palette, the update offer, and the questions MixMusic asks
  before an action, which now look like its other dialogs. The palette's
  list follows Up and Down, and the update offer opens with the focus on
  later, so a Space pressed while it shows puts it off rather than
  skipping that version (#76).
- A volume that isn't a number, from a plugin or MPRIS, is ignored. It
  used to silence MixMusic's own player until a restart, and break every
  plugin's `api.player.state()` (#82).
- Space plays or pauses after you click a tile, a switch, a chip, a link,
  the player's buttons or a track's buttons. It no longer presses what you
  clicked again, and after a search it no longer types a space into the
  search box: a one-key shortcut such as M for mute runs instead. A
  control you reach with Tab still takes Space and Enter (#98).
- On Windows, a sign-in the Credential Manager can't keep is kept
  encrypted for your Windows account, so you stay signed in after a
  restart. Sign-in files in plain text found in MixMusic's data folder,
  such as from a copy made on Linux, move into the system's credential
  store and are deleted, on Linux too once a keyring is there (#104).
- On macOS, ⌘R reaches Repeat. The View menu's Reload and Force Reload,
  which did nothing in MixMusic's windows, held the key; MixMusic's own
  View menu leaves them out (#106).
- Tracks YouTube Music has only in AAC play now. They used to load for a
  few seconds and fail, saying the audio format is not supported; the
  audio engine plays AAC itself now, as it plays every other track. Other
  tracks play as before (#120).
- The lyrics panel says "No lyrics found for this track." when a track has
  none, even while the lyrics service is too busy to look beyond its own
  database, when trying again may still find some. It says lyrics can't be
  loaded right now, with a button to try again, only when the service is
  down or out of reach, rather than an error such as "lyrics: LRCLIB
  answered HTTP 503".
- A video that also comes in 5.1 surround plays its stereo audio: MixMusic
  never picks a surround version, which it can't play yet, before it.

## [0.5.5] - 2026-10-28

Pages scroll smoothly on every system, even with thousands of liked songs
(#59). A song that loads plays rather than pausing, and Exit in the tray
menu quits MixMusic with "Close to the tray" on. MixMusic 0.3.0 and later
offer this version in Settings › About.

### Fixed

- Pages scroll smoothly (#59): liked songs, playlists, the history and
  the libraries of Spotify and YouTube Music, and the shelves of Home,
  Explore and the artists' pages. Every frame built every row and tile of
  the page, so that a list of a thousand songs scrolled at a few frames a
  second; MixMusic now builds only what is near the window, as fast for
  five thousand songs as for a hundred, and sorts and searches a list
  when it changes, not in every frame.
- A song that loads can no longer be paused, from the play button, the
  media keys or the tray: it plays once it loaded. Choosing another song
  still leaves it. The play button shows that the song loads.
- Exit, in the tray icon's menu, quits MixMusic again with "Close to the
  tray" on: it closed the window to the tray instead, and MixMusic kept
  running. Quit (Cmd+Q) on macOS did the same.

## [0.5.4] - 2026-10-24

On Linux, signing in to YouTube Music no longer closes MixMusic (#51).
MixMusic 0.3.0 and later offer this version in Settings › About.

### Fixed

- On Linux, signing in to YouTube Music no longer closes MixMusic as the
  sign-in window opens (#51). MixMusic now asks whether WebKitGTK is
  there on the thread that opens windows, where WebKit has to start.

## [0.5.3] - 2026-10-23

Signed in to Spotify, MixMusic no longer flickers between signed in and
signed out, and when Spotify refuses the sign-in, MixMusic says why
rather than that you signed in. On Linux, MixMusic no longer damages its
own memory as its first window opens. Signing in to YouTube Music can
still close MixMusic on Linux (#51): that fix is planned for 0.5.4.
MixMusic 0.3.0 and later offer this version in Settings › About.

### Fixed

- After signing in to Spotify, the library, Settings › Accounts and
  Settings › Playback no longer flicker between signed in and signed out
  (#50). When Spotify refuses the sign-in, Settings › Accounts now says
  why and offers to sign out, and MixMusic asks Spotify again a minute
  later, not several times a second.
- A Spotify sign-in that Spotify refuses, as it refuses every app whose
  owner has no Premium, no longer says "Signed in to Spotify": it tells
  Spotify's reason instead.
- On Linux, on computers with a GPU, MixMusic no longer damages its own
  memory as its first window opens, which could crash it later: it now
  uses MyGo 0.6.2.

## [0.5.2] - 2026-10-22

The arrow keys seek and change the volume with nothing to set first. On
Windows the music no longer stutters while a game or a browser keeps the
computer busy, and on Linux closing the mini player no longer crashes
MixMusic. MixMusic 0.3.0 and later offer this version in Settings › About.

### Changed

- The arrow keys seek and change the volume with no shortcut to set first:
  left and right go back and forward 10 seconds, up and down turn the
  volume up and down. They took Shift and Ctrl (⌘ on macOS) before, and a
  shortcut you set in Settings › Shortcuts stays yours. The search box
  keeps the arrows for its cursor, and sliders, lists and the stats page's
  chart keep them while they have the focus. Up and down no longer scroll
  a page line by line: the mouse wheel, Page Up and Page Down, and Home
  and End do. The mini player takes no shortcuts (#38).

### Fixed

- On Linux, closing the mini player, with its close button or with Open
  MixMusic, no longer crashes MixMusic (#37).
- The settings icon in the sidebar is a gear again, centred and as large as
  the icons beside it, where it looked like a light bulb (#40).
- On Windows, the music no longer stutters while a game or a browser keeps
  the computer busy: MixMusic's audio now goes ahead of other programs, as
  the audio of browsers and other players does.

## [0.5.1] - 2026-10-22

A track no longer fails now and then with "YouTube refused to send its
audio", only to play when you try it again, and a copy built on a Mac for
its own processor installs new versions again. MixMusic 0.3.0 and later
offer this version in Settings › About.

### Fixed

- A track no longer fails now and then with "YouTube refused to send its
  audio". YouTube sends a track's audio only a few seconds after it gave
  out its address, and MixMusic asked at once, then again at a new
  address, refused as well. It now waits until the moment yt-dlp tells, so
  a track MixMusic hadn't looked up ahead starts a few seconds later
  instead.
- A copy of MixMusic built on a Mac for that Mac's processor, as
  `bun run build` makes it there, installs new versions again: it asked for
  an update file that releases did not publish, and failed with a 404.
  Releases publish it now, and check before they publish that every app
  finds its update (#33, #34).

## [0.5.0] - 2026-10-22

MixMusic draws its own interface, and plays through an audio engine of its
own, without the webview it ran in: it takes far less memory. Spotify plays
in MixMusic itself on Windows, with no Spotify app open, plugins move to a
new API, and a new version asks to install in a pop-up. Spotify Connect no
longer shows a track paused while your device plays it, and goes on to the
next track.

Four new themes join the others, a search says how many times each song
played, and on Windows the media flyout and the taskbar's thumbnail control
what plays. MixMusic 0.3.0 and later offer this version in Settings ›
About. The queue of 0.4.0, which its webview kept, doesn't come along: the
player starts on an empty queue once, and your library, mixes and settings
stay.

### Added

- MixMusic draws its interface itself, on the GPU: every page, the player
  bar, the queue and lyrics, the mini player and the command palette, in
  every theme. The built-in themes' effects come along: Mix's tile
  textures, Aurora's drifting lights and frosted glass, Sakura's petals,
  and Terminal's scanlines, glow and phosphor-green artwork (#4).
- MixMusic's own audio engine: it decodes the audio of YouTube Music itself
  and plays it on your audio device, with the sound the webview gave it:
  the equalizer, crossfades, volume levelling and the visualizer work as
  before. It shows what plays in the system's media controls, which the
  media keys and headphones reach as before: Windows' media flyout, with
  the artwork, the buttons and the seek bar, Now Playing on macOS, and the
  desktop's player controls on Linux.
- On Windows, the thumbnail of MixMusic's taskbar button has previous, play
  or pause, and next buttons, as other music players have (#13).
- Spotify plays in MixMusic itself, on Windows: choose in mixmusic, from
  spotify in Settings › Playback. MixMusic plays at Spotify's own quality,
  with no Spotify app open, and shows among your Spotify devices while it
  plays. It needs Spotify Premium; new installs on Windows play Spotify
  tracks this way. Sign in to Spotify again once, for Spotify to let
  MixMusic play.
- Plugins of a new API, 2: each runs in a JavaScript engine of MixMusic's
  own, and adds pages, widgets, sidebar items, track actions and commands,
  made of elements MixMusic draws in your theme and of canvases the plugin
  draws on. The community's sleep timer and spectrum are updated for it,
  and docs/plugins.md tells how to move a plugin.
- Settings › About shows the licenses of the code and the faces MixMusic
  includes: libopus, Chromium, Selawik and Quicksand.
- A new version asks to install in a pop-up, unless MixMusic installs
  updates without asking. Later asks again at the next start, skip this
  version at the next version. Copies that cannot replace themselves, the
  .deb, the .rpm and the AppImage, offer the new version's download there.
- Copy link in the menus of albums, playlists and artists, on their pages
  and their tiles, as tracks have it.
- Four new themes. Greenroom: charcoal and one jade light, its ground
  washed down from the top in the colour of the cover playing (#8).
  Glasshouse: white glass and a rose-red accent, the cover's colours
  glowing under translucent panels (#7). Anime: summer-sky blues and cel
  colours, speed lines that burst as each track starts, and manga
  screentone (#7). Mochi: kawaii candy pastels in a round face, with
  sparkles drifting up (#7).
- A search's songs say how many times each played on YouTube Music, or
  how many views a video has: "1.2B plays", "905M views", so that the
  original stands out of the covers. Spotify gives apps no such count.

### Changed

- Themes set the colors, fonts and corners MixMusic draws everything with.
  Themes made for the web interface still load, without their stylesheet
  and options, which nothing draws now. The labels of the sidebar take a
  theme's own face too, as Terminal's monospaced one.
- On Linux, MixMusic plays through PulseAudio, which PipeWire serves too,
  or ALSA, and no longer needs GStreamer; WebKitGTK is needed only to sign
  in to YouTube Music.
- MixMusic looks for a new version at start and every few hours, no longer
  once a day. Copies that cannot replace themselves look too, and Settings ›
  About turns that off.
- A Spotify track that plays from YouTube Music instead says why once, not
  at every track.
- On Windows and Linux, the main window has the system's own title bar and
  buttons, as asked in #6. On macOS, the traffic lights stay over the
  window.

### Removed

- The web interface. MixMusic opens a webview only for Google's sign-in to
  YouTube Music and, on Windows, for Spotify's player.
- Your own CSS, in Settings › Appearance.
- Plugins made for the web interface: they no longer run, as Settings ›
  Plugins says, until their authors move them to the new API.
- A track YouTube serves without Opus audio, which is rare, no longer plays:
  the webview played those.

### Fixed

- MixMusic no longer opens on a black window for up to 40 seconds when
  Spotify or YouTube Music is slow to answer: it shows at once, and the
  names of your accounts follow.
- On Spotify Connect, a track no longer shows paused while your device plays
  it: MixMusic took Spotify's late reports, and the copy of a track Spotify
  plays in your country, for someone else playing on the device.
- On Spotify Connect, the next track plays when one ends, where MixMusic
  waited on the track that ended.
- A Spotify device that takes a track but waits, paused, is told once more to
  play it.
- Skipping a track in its last seconds on Spotify Connect no longer skips the
  next one too.
- Moving through a Spotify track before it plays, as after a restart, no
  longer starts it on your device behind MixMusic's back.
- The title bar and its buttons are light or dark as the theme you wear
  is: on a light theme while the computer was dark, the buttons showed
  white on white.
- On a screen smaller than the window, as a laptop's, the window opens
  fitting it, where its title bar and buttons were above the screen, out
  of reach (#6). A window the last run left there comes back within it.
- A link you copy is no longer MixMusic's own address, as
  mygo://localhost/…, which opens nothing: Copy link copies the link on
  YouTube Music or Spotify, which anyone can open (#15).
- Choosing another track stops the one that plays at once. It played on
  under the new track's title, artwork and lyrics while MixMusic found the
  new track's audio, which can take a while on macOS, and for good when
  that failed.
- When Spotify refuses the account after you sign in, Settings › Accounts
  says why and what to do, where it showed only "spotify: HTTP 403": the
  account isn't one of your app's users, to add under Users Management in
  its settings, or the app's owner has no Spotify Premium, which Spotify
  asks of apps in development mode since February 2026. The steps to
  connect Spotify ask for both beforehand, and a refused sign-in can be
  signed out of.
- The visualizer of the now playing page, and the analyser plugins read,
  as the spectrum, move for Spotify tracks too, on Windows: MixMusic hears
  Spotify where it plays on this computer, in MixMusic or in the Spotify
  app on Spotify Connect, through Windows' process loopback, which hears
  one app's audio and never records it. Where MixMusic can't hear the
  track, as on another device, the visualizer shows nothing, not a flat
  line.

## [0.4.0] - 2026-10-20

MixMusic tells you when a yt-dlp you installed yourself is out of date,
how to update it, and offers its own, which stays up to date. MixMusic
0.3.0 and later offer this version in Settings › About.

### Added

- When the yt-dlp MixMusic runs is your own, as from winget, Homebrew or
  pip, and older than the latest release, Home and Settings › Playback say
  so. They give the command that updates it, when its folder tells how you
  installed it, and offer MixMusic's own yt-dlp, which stays up to date.
  A report of a problem says when yt-dlp is out of date.

## [0.3.2] - 2026-10-20

A track whose audio fails to load says why, and stops the queue only when
three in a row cannot play. MixMusic 0.3.0 and 0.3.1 offer this version in
Settings › About.

### Fixed

- A track whose audio fails to load says why, such as YouTube refusing it
  or its servers out of reach, instead of "the audio format is not
  supported", and the log keeps the reason. It counts as one track that
  could not play, not two or three, so the queue no longer stops at the
  first.

## [0.3.1] - 2026-10-20

Discord shows what you play on Windows, which it never did. MixMusic 0.3.0
offers this version in Settings › About.

### Fixed

- On Windows, your Discord profile shows what plays once you turn it on and
  paste your application ID: MixMusic looked for Discord in the wrong place,
  found it not running, and said nothing.

## [0.3.0] - 2026-10-20

Playlists of your own and a brand channel on YouTube Music, an About page
that shows the newest version and installs it, and downloads for more
systems. Signing in to YouTube Music no longer freezes MixMusic, and the
name of every page fits the window, with all of its sections. Copies of
0.2.0 from an installer or install.sh offer to update to this version;
install the .deb by hand.

### Added

- Make playlists on YouTube Music, from the library or from a track's or a
  list's menu, add tracks of either service to them, and take tracks out of
  your own playlists.
- Use YouTube Music as a brand channel of your account, with its own home
  feed, library and likes, chosen in Settings › Accounts.
- What you play joins your YouTube Music history, which its home and its
  radios are made from; a switch in Settings › Accounts turns it off.
- A log of what goes wrong, without your sign-ins, and the report of a
  crash, which the next start offers to send. Settings › About opens the
  logs folder, and reports a problem with the version and setup filled in.
- Going back or forward returns to where the page was scrolled.
- Downloads for more systems: a portable zip for Windows, an RPM package
  for Fedora and openSUSE, and an AppImage for any Linux.
- Settings › About shows the newest version. A copy that updates itself
  installs it there, with its progress, and restarts into it; the `.deb`,
  the `.rpm` and the AppImage download their own file of it.

### Changed

- The name of a page and its sections shrink to fit the window, and a long
  name, such as a search, an album or a playlist, wraps, instead of running
  off the edge: every section of Settings shows, About included. Tiles,
  empty pages and settings follow the room the side panels leave too.
- Tracks play signed out also when you signed in to YouTube Music: with your
  session, yt-dlp found fewer streams, often none it could play. No file
  keeps a copy of the session for it any more, and the audio quality of
  your account no longer applies.
- MixMusic updates the yt-dlp it installed, once a day.
- Discord's member list shows the artists you listen to, instead of
  MixMusic.
- The Debian package installs the libraries of the tray icon and of the
  keyring.

### Fixed

- Signing in to YouTube Music no longer leaves a blank window and freezes
  MixMusic, its search included, once Google sends the window back to
  YouTube Music, which it does at once when it remembers you.
- Home shows all of its shelves, not only those YouTube sends first.
- Your saved playlists, albums and artists of YouTube Music show in full,
  not only their first page.
- Opened from the Finder, the Dock or a desktop menu, MixMusic finds yt-dlp
  and Deno, Node.js or Bun installed with Homebrew, or by Deno's and Bun's
  own installers.
- When YouTube Music ends your session, MixMusic says so and asks you to
  sign in again, instead of showing an empty library.
- A track that cannot play says why in plain words, such as being not
  available in your country, instead of yt-dlp's message.
- The radio skips other uploads, and the music videos, of songs already in
  the queue.
- After three tracks in a row that cannot play, the queue stops instead of
  skipping through all of it, and a last track that cannot play still
  starts the radio.
- On macOS, a click on the Dock icon shows the window closed to the tray.
- Discord shows what plays from its Canary build, and from Vesktop,
  installed with Flatpak.

## [0.2.0] - 2026-10-19

Your own YouTube Music in MixMusic, an explore page, Last.fm and Discord, and
updates that install themselves. MixMusic 0.1.0 cannot update itself, so
install this version by hand once; the versions after it come to the app.

### Added

- Sign in to YouTube Music, in a window showing Google's own page: your home
  feed and library (liked songs, playlists, albums, artists), likes that reach
  YouTube Music, and the audio quality of your account.
- Save albums and playlists, and follow artists, on their service, YouTube
  Music or Spotify, from their pages.
- Explore: new albums and singles, trending songs, the charts, and moods and
  genres, each with its playlists.
- Related songs, playlists and artists at the foot of the now playing page.
- Scrobbling to Last.fm, with your own API account; plays sent later when
  offline, and a switch to pause it.
- What plays on your Discord profile, with the artwork and the time left.
- Updates: MixMusic checks the latest release once a day and installs it when
  you agree, or by itself if you choose.
- Change the keys of every command, plugins' too, in Settings › Shortcuts.
- Follow the computer's light or dark mode with a theme for each.
- The minutes listened day by day on the stats page, also as a table.
- Search inside a playlist, a mix or the liked songs, and sort them by title,
  artist or length.
- Show synced lyrics as plain text.

### Changed

- Home shows YouTube Music's home feed; what was its explore page moved to
  Explore.

## [0.1.0] - 2026-10-19

The first release of **MixMusic**: Spotify and YouTube Music in one desktop
player, for macOS, Windows and Linux.

### Added

- Search YouTube Music and Spotify at once, with search suggestions.
- One queue for tracks of both services: shuffle, repeat, crossfade, and a
  radio carrying on when the queue runs out.
- Spotify tracks on Spotify Connect, or from their recording on YouTube
  Music, without Premium.
- Home shelves of both services and of your own listening; album, artist and
  playlist pages.
- Liked songs and mixes holding tracks of every service; import of a
  playlist into a mix; history and listening stats.
- Synced lyrics, a visualizer, a 10-band equalizer, volume levelling and an
  offline cache of played tracks.
- The tray, media keys, notifications, a mini player, start at login and
  `mixmusic://` links.
- Six themes, theme options, an accent following the artwork, your own CSS,
  and plugins with a typed API.
- A marketplace of community themes and plugins.
- Apps for macOS 12 and later (Apple silicon and Intel), Windows 10 and 11,
  and Linux, on x64 and Arm64.

[Unreleased]: https://github.com/fzn0x/mixmusic/compare/v0.5.17...HEAD
[0.5.17]: https://github.com/fzn0x/mixmusic/compare/v0.5.16...v0.5.17
[0.5.16]: https://github.com/fzn0x/mixmusic/compare/v0.5.15...v0.5.16
[0.5.15]: https://github.com/fzn0x/mixmusic/compare/v0.5.14...v0.5.15
[0.5.14]: https://github.com/fzn0x/mixmusic/compare/v0.5.13...v0.5.14
[0.5.13]: https://github.com/fzn0x/mixmusic/compare/v0.5.12...v0.5.13
[0.5.12]: https://github.com/fzn0x/mixmusic/compare/v0.5.11...v0.5.12
[0.5.11]: https://github.com/fzn0x/mixmusic/compare/v0.5.10...v0.5.11
[0.5.10]: https://github.com/fzn0x/mixmusic/compare/v0.5.9...v0.5.10
[0.5.9]: https://github.com/fzn0x/mixmusic/compare/v0.5.8...v0.5.9
[0.5.8]: https://github.com/fzn0x/mixmusic/compare/v0.5.7...v0.5.8
[0.5.7]: https://github.com/fzn0x/mixmusic/compare/v0.5.6...v0.5.7
[0.5.6]: https://github.com/fzn0x/mixmusic/compare/v0.5.5...v0.5.6
[0.5.5]: https://github.com/fzn0x/mixmusic/compare/v0.5.4...v0.5.5
[0.5.4]: https://github.com/fzn0x/mixmusic/compare/v0.5.3...v0.5.4
[0.5.3]: https://github.com/fzn0x/mixmusic/compare/v0.5.2...v0.5.3
[0.5.2]: https://github.com/fzn0x/mixmusic/compare/v0.5.1...v0.5.2
[0.5.1]: https://github.com/fzn0x/mixmusic/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/fzn0x/mixmusic/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/fzn0x/mixmusic/compare/v0.3.2...v0.4.0
[0.3.2]: https://github.com/fzn0x/mixmusic/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/fzn0x/mixmusic/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/fzn0x/mixmusic/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/fzn0x/mixmusic/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/fzn0x/mixmusic/releases/tag/v0.1.0
