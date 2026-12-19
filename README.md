<p align="center"><strong>English</strong> · <a href="README.hi.md">हिन्दी</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.id.md">Bahasa Indonesia</a> · <a href="README.ur.md">اردو</a> · <a href="README.ha.md">Hausa</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.bn.md">বাংলা</a> · <a href="README.ru.md">Русский</a> · <a href="README.am.md">አማርኛ</a></p>

<p align="center">
  <img src="brand/icon.png" width="112" height="112" alt="MixMusic's icon: two pink rings and a play button on black" />
</p>

<h1 align="center">MixMusic</h1>

<p align="center"><strong>One player for YouTube Music and Spotify.</strong></p>

<p align="center">YouTube Music and Spotify client for macOS, Windows, Linux, Android, iPhone and iPad. YouTube Music works with no account. One search, one queue, mixed playlists, synced lyrics, podcasts, your own music files, casting, themes and plugins.</p>

<p align="center">
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml/badge.svg" alt="Website" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases/latest"><img src="https://img.shields.io/github/v/release/fzn0x/mixmusic" alt="Latest release" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases"><img src="https://img.shields.io/github/downloads/fzn0x/mixmusic/total" alt="Downloads" /></a>
  <a href="https://pkg.go.dev/github.com/fzn0x/mixmusic"><img src="https://pkg.go.dev/badge/github.com/fzn0x/mixmusic.svg" alt="Go Reference" /></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/fzn0x/mixmusic" alt="Go version" /></a>
  <a href="https://awesomemygo.dev/apps/mixmusic"><img src="https://awesomemygo.dev/badge.svg" height="20" alt="Listed on Awesome MyGo" /></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20iOS-lightgrey" alt="macOS, Windows, Linux, Android, iPhone and iPad" />
  <a href="#license"><img src="https://img.shields.io/badge/license-MIT%20or%20GPL--3.0-blue" alt="MIT or GPL-3.0" /></a>
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/313095?utm_source=trendshift-badge&amp;utm_medium=badge&amp;utm_campaign=badge-trendshift-313095" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/trendshift/repositories/313095/daily?language=Go" alt="fzn0x%2Fmixmusic | Trendshift" width="250" height="55"/></a>
</p>

<p align="center">
  <a href="https://mixmusic.functionx.dev/">Website</a> ·
  <a href="https://github.com/fzn0x/mixmusic/releases/latest">Download</a> ·
  <a href="https://mixmusic.functionx.dev/docs/">Docs</a> ·
  <a href="docs/features.md">Every feature</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

<p align="center">
  <img src="docs/banner.webp" alt="MixMusic in its default look, the Blend layout with the Mix theme, standing upright on a dark stage and facing you: now playing アイドル by YOASOBI in the middle, outlined in pink, with romaji under each line of its lyrics and the mini player in front of it; a search on the left and the library's mixes on the right" />
</p>

## Why MixMusic

If your music is split between YouTube Music and Spotify, you usually need
two apps, with two searches, two queues and two libraries. MixMusic puts
both services in one player:

- **One search.** It looks through YouTube Music and Spotify at once, and
  marks each result with the service it comes from.
- **One queue and one library.** A Spotify track can play right after a
  YouTube Music one, and a playlist can hold tracks from both, and from
  the music files on your computer.
- **No account needed.** YouTube Music plays as soon as you open the app.
  Sign in only if you want your own library. Spotify is optional.
- **A small program.** MixMusic is one Go program that draws its own
  windows on the GPU. There is no browser inside it to download or keep in
  memory.
- **Yours to change.** Four layouts and fourteen themes come with it, the
  community adds more themes and plugins, and any command can have a key
  of your own.
- **In your language.** The window comes in 66 languages besides English,
  laid out right to left for Arabic, Hebrew, Persian and Urdu.
- **Private.** MixMusic has no account, server, analytics or telemetry of
  its own.
- **Free and open source,** under the MIT license or the GPL 3.0.

## Features

What MixMusic does, area by area, and where you find it in the app.
**Built in** means it works by itself. [Features](docs/features.md) lists
all 397 features from 0.1.0 to 0.5.13, one line each, with the version
each came in.

### Search and play

- **One search for both services.** Results from YouTube Music and Spotify
  side by side, each marked with its service, and your own music files
  with them. YouTube Music results show how many times each track was
  played, so the original stands out from covers. *Top bar*
- **Every kind of result.** Songs, videos, albums, artists, playlists and
  podcasts, sorted by best match, most played or newest, and YouTube itself
  for the live sets and uploads the music catalog lacks. A YouTube or
  Spotify link pasted in the search box plays at once. *Search*
- **One queue.** Mix tracks of both services, shuffle and repeat across
  them, move a track to play next, and let a radio carry on when the queue
  runs out. It comes back as you left it after a restart. *Player bar,
  Queue*
- **A page for everything.** Albums, artists and playlists with Play and
  Shuffle, all of an artist's songs, and related music for what plays.
  *Search, Home*
- **Skip what you don't want.** Dislike songs so radios pass over them, skip
  songs made with AI and the parts of videos SponsorBlock marks, and hide
  explicit content or prefer clean versions. *Player bar, Settings ›
  Playback*
- **A sleep timer and speed.** Stop after a time, a track or the queue,
  fading out, or by itself at night, and play songs and podcasts faster or
  slower at their own pitch. *Player bar*
- **Music videos and moving covers.** A song's music video in place of its
  cover, and the short videos some albums loop. *Now playing, Settings ›
  Playback*
- **Select, share and look closer.** Select several tracks to queue, add or
  download at once, share a song or an album as an image card, and see
  where a track comes from and why it couldn't play. *A track's menu*

### Home and Explore

- **Home** with your shelves, Jump back in and the new releases of the
  artists you follow, arranged as you like. *Home*
- **Explore:** new releases, the charts, moods and genres. *Explore*

### Lyrics

- **Synced lyrics** that follow the song, word by word where the source has
  it, full screen too, or plain text if you prefer. *Lyrics panel, Now
  playing*
- **Translation and Latin letters:** a translation under each line, romaji
  for Japanese, and Latin letters for Korean, Chinese, Russian, Arabic and
  many other scripts. *Lyrics panel*
- **Your choice of sources:** Better Lyrics, Unison, LRCLIB, YouTube Music
  and YouTube's captions, in the order you set, with another source, a
  search, your own edits and timing a click away. *Settings › Playback ›
  Lyrics, Lyrics panel*
- **Find in the lyrics,** share lines of them as a card, and read the
  lyrics your own song files hold. *Lyrics panel*

### Podcasts

- **Podcasts of YouTube Music and Spotify.** Find and follow shows, start
  each episode where you left off, mark episodes played, read their
  chapters and transcripts, and give them a speed apart from songs'.
  *Search, A show's page, Library › Podcasts*

### Your library

- **Mixes:** playlists that hold tracks from every service, in an order of
  your own, searched and sorted, with covers of your own. *Library › Mixes,
  Sidebar*
- **Liked songs** from both services in one list, and your YouTube Music
  and Spotify playlists, albums and artists, which you can save, make,
  share and collaborate on. Likes and saves reach the service too.
  *Library*
- **Pins, folders and tags** keep a large library in order, and what you
  don't want there can hide. *Sidebar, A tile's menu*
- **Follow artists,** with or without an account, and see their new
  releases. *An artist's page, Library › Artists*
- **History, Stats and Your year:** minutes per day, your top songs and
  artists, and cards of them to share. *Library › History, Stats*
- **Identify a song** another app, MixMusic or a file plays, or one in
  the room through the microphone, through AudD or ACRCloud with a key of
  yours, then play it, and find it again later.
  *Search box, Ctrl+Shift+I, Tray, Library › Identified*
- **Downloads** to play without the network, and an offline cache of the
  tracks you played. *A track's menu, Library › Downloads*

### Music on this computer

- **Your own music files** in the library and in search, from folders
  MixMusic watches: MP3, FLAC, WAV, M4A, Opus and Vorbis, with their tags
  and covers. *Settings › Playback › Music on this computer*
- **Edit their tags,** gather the copies of one song, and open or drop
  files to play them. *A track's menu, Drop on the window*

### Accounts and services

- **YouTube Music.** Sign in on Google's own page, through your browser or
  with a browser's session, as your account or one of its brand channels,
  for your home feed, liked songs, playlists, albums and artists. What you
  play joins your YouTube Music history, which its recommendations come
  from. *Settings › Accounts*
- **Last.fm:** each track you play to its half, or for four minutes, joins
  your profile, and scrobbles made offline are sent once you are back
  online. *Settings › Accounts*
- **ListenBrainz:** the same, beside Last.fm or without it, to ListenBrainz
  or a server of your own, such as Maloja. Likes can go to either as
  loves. *Settings › Accounts*
- **Libre.fm:** the same, to Libre.fm or another GNU FM server, with no API
  account to create. *Settings › Accounts*
- **Discord:** your profile shows what plays, with its artwork and the time
  left, as you choose. *Settings › Desktop*

### Spotify, three ways

- **In MixMusic itself,** at Spotify's quality, with no Spotify app open
  (Premium, on Windows and macOS).
- **On Spotify Connect:** your Spotify app, your phone or a speaker, in
  lossless when the Spotify app has it on.
- **From YouTube Music:** MixMusic plays the Spotify track's recording on
  YouTube Music, which needs no Premium to play.

Choose in Settings › Playback › Spotify tracks.

### Sound

- **A ten-band equalizer** with 23 presets and your own, a simple mode of
  Bass, Mid and Treble, and the correction of over 8,800 headphones from
  AutoEq. *Settings › Playback › Equalizer*
- **Crossfade, gapless albums, even loudness and volume levelling.**
  *Settings › Playback › Sound*
- **Reverb, echo, crossfeed, balance and stereo width.** *Settings ›
  Playback*
- **5.1 surround** where a track has it, and the output device of your
  choice. *Player bar, Settings › Playback › Sound*
- **A visualizer,** drawn from MixMusic's own audio engine. *Now playing*

### Casting, friends and other computers

- **Cast** to Chromecasts, Google Home and Nest speakers and their groups,
  DLNA and UPnP renderers and FCast receivers, your own music files too.
  *Player bar, Mini player*
- **Listen with friends:** host a room that plays in step on your friends'
  computers, on your network or anywhere with an invite link. *Player bar's
  cast menu*
- **Remote control:** control MixMusic on another computer of your network,
  and move what plays between them. *Player bar's cast menu, Settings ›
  Desktop*
- **AI assistants** on your computer can tell what plays, search, play and
  set the sleep timer, over the Model Context Protocol. *Settings › Desktop
  › AI assistants*

### On your desktop

- **A mini player** that stays on top of your other windows, with the queue
  and the lyrics in its panel. *Player bar, <kbd>Ctrl</kbd> <kbd>M</kbd>*
- **Media keys** and the system's media controls on Windows, macOS and
  Linux. *Built in*
- **Global shortcuts** of your own to play, pause, skip, change the volume,
  mute, like or dislike what plays or show MixMusic, whichever window is in
  front. *Settings › Shortcuts*
- **The player's buttons** on the taskbar thumbnail on Windows, and a
  player around the notch of a MacBook. *Built in, Settings › Desktop*
- **Tray controls,** notifications of new tracks, keep on top and start at
  login. *Settings › Desktop*
- **`mixmusic://` links** and flags such as `--next`, for a Stream Deck key
  or a script. *Command line*
- **Now playing for overlays:** a card of what plays for an OBS browser
  source, and its data for a page of your own. *Settings › Desktop*

### Make it yours

- **Layouts.** Blend, the default, has rounded shapes and springy motion
  on dense rows of big covers. Expressive, after Material 3 Expressive, is
  playful, with tonal fills, pill buttons and a floating player bar. Crate
  is restrained, so that the covers do the work, and Tiles is MixMusic's
  first look, with flat tiles and giant lowercase words. *Settings ›
  Appearance*
- **Themes.** Fourteen built in, each in any layout, with effects you can
  tune, one theme for light mode and one for dark mode, and an accent
  color of your own or taken from the artwork that plays. Material and
  Material Dark make every color of the cover's. *Settings › Appearance*
- **Community themes and plugins,** one click away in the marketplace.
  *Marketplace*
- **Plugins** add pages, commands, track actions and widgets through a
  typed API, drawn in your theme. *Settings › Plugins*
- **Keyboard first.** Shortcuts for everything common, a key of your own for
  any command, plugins' commands included, keys that control the music
  from any app, and a command palette (<kbd>Ctrl</kbd> <kbd>K</kbd>) for
  the rest.
- **Your language.** 66 languages besides English, right to left where the
  language reads so, with dates and numbers as your region writes them.
  *Settings › Appearance › Language*
- **For screen readers and the keyboard.** Names and announcements for
  screen readers, every control within reach of the keyboard, text size,
  zoom and reduced motion. *Built in, Settings › Appearance*
- **A settings file.** Your settings are `settings.json` in your data folder
  (`%AppData%\MixMusic` on Windows, `~/Library/Application Support/MixMusic`
  on macOS, `~/.config/MixMusic` on Linux), which you can keep with your
  dotfiles. Save it while MixMusic runs, and it applies at once. *Settings ›
  Desktop › Settings file*

### Backups, import and export

- **Back up and restore** your library, settings and add-ons, by hand or
  automatically, on this computer or another. *Settings › Desktop ›
  Backups*
- **Import playlists** from files and from your Spotify and Google data,
  and export lists and your library to files other players read.
  *Library › Mixes, A page's More menu*

### Updates

- MixMusic checks for a new release at start and every few hours, checks
  its signature, and installs it when you say so, or by itself if you
  choose. *Settings › About*

## A look around

<p align="center">
  <img src="docs/look-listen.webp" alt="MixMusic's pages in the Blend layout, standing upright on a dark stage and facing you: now playing アイドル by YOASOBI in the middle, outlined in pink, each line of its lyrics with romaji and an English translation under it; the album THE BOOK 3 on the left and a followed podcast's page on the right" />
</p>

<p align="center"><sub><b>Listen.</b> In the middle, now playing アイドル by YOASOBI: each line lights up as it's sung, with romaji and a translation under it. On the left, an album; on the right, a podcast you follow.</sub></p>

<p align="center">
  <img src="docs/look-yours.webp" alt="More of MixMusic, standing upright on a dark stage and facing you: Settings › Appearance with the four layouts in the middle, outlined in pink; a Material theme coloured by the cover that plays on the left, and the marketplace's community themes on the right" />
</p>

<p align="center"><sub><b>Make it yours.</b> In the middle, the four layouts: Blend, the default, Expressive, Crate and Tiles, under the themes. On the left, a Material theme that takes its colours from the cover that plays. On the right, community themes in the marketplace.</sub></p>

## Docs

The guides are on the website, at
[mixmusic.functionx.dev/docs](https://mixmusic.functionx.dev/docs/), also
at [fzn0x.github.io/mixmusic/docs](https://fzn0x.github.io/mixmusic/docs/),
where a search finds any of them, and in [`docs/`](docs) here.

- **Getting started:** [Getting started](docs/getting-started.md),
  [Features](docs/features.md), [Accounts](docs/accounts.md),
  [Spotify](docs/spotify.md), [Troubleshooting](docs/troubleshooting.md)
- **Using MixMusic:** [Playing music](docs/playing-music.md),
  [Home](docs/home.md), [Your library](docs/library.md),
  [Import and export playlists](docs/import-export.md),
  [Music on this computer](docs/local-music.md), [Lyrics](docs/lyrics.md),
  [Podcasts](docs/podcasts.md), [Look and feel](docs/look-and-feel.md),
  [On the desktop](docs/desktop.md),
  [Overlays for streams](docs/stream-overlay.md),
  [Casting](docs/casting.md), [Remote control](docs/remote-control.md),
  [Listen with friends](docs/listen-with-friends.md),
  [AI assistants](docs/ai-assistants.md),
  [Marketplace](docs/marketplace.md), [Settings](docs/settings.md)
- **How it works:** [How MixMusic works](docs/how-it-works.md),
  [The audio engine](docs/audio-engine.md),
  [Where the audio streams come from](docs/streams.md),
  [How Spotify tracks play](docs/spotify-playback.md),
  [Your data and privacy](docs/data-and-privacy.md)
- **Make your own:** [Themes](docs/themes.md), [Plugins](docs/plugins.md)
- **The project:** [Credits](docs/credits.md), [License](docs/license.md),
  [Architecture](docs/architecture/README.md),
  [Contributing](CONTRIBUTING.md), [Code of conduct](CODE_OF_CONDUCT.md),
  [Security](SECURITY.md)

## Install

Download the file for your system from the
[latest release](https://github.com/fzn0x/mixmusic/releases/latest):

| System | Download |
|---|---|
| macOS 12 and later (Apple silicon and Intel) | [`mixmusic-<version>-macos-universal.dmg`](https://github.com/fzn0x/mixmusic/releases/latest) |
| Windows 10 and 11 (x64, Arm), installer | [`mixmusic-<version>-windows-<arch>-setup.exe`](https://github.com/fzn0x/mixmusic/releases/latest) |
| Windows, portable, no installation | [`mixmusic-<version>-windows-<arch>-portable.zip`](https://github.com/fzn0x/mixmusic/releases/latest) |
| Debian, Ubuntu and derivatives | [`mixmusic-<version>-linux-<arch>.deb`](https://github.com/fzn0x/mixmusic/releases/latest) |
| Fedora, openSUSE and derivatives | [`mixmusic-<version>-linux-<arch>.rpm`](https://github.com/fzn0x/mixmusic/releases/latest) |
| Arch Linux and derivatives (coming soon) | [`mixmusic-bin`](https://aur.archlinux.org/packages/mixmusic-bin) on the AUR: `yay -S mixmusic-bin` |
| Any Linux, one file | [`mixmusic-<version>-linux-<arch>.AppImage`](https://github.com/fzn0x/mixmusic/releases/latest) |
| Any Linux, sandboxed (Flatpak) | [`mixmusic-<version>-linux-<arch>.flatpak`](https://github.com/fzn0x/mixmusic/releases/latest) |
| Any Linux, in your home folder | [`mixmusic-<version>-linux-<arch>.tar.gz`](https://github.com/fzn0x/mixmusic/releases/latest), with `install.sh` |
| Android 8 and later, phones and tablets | [`mixmusic-<version>-android-arm64-v8a.apk`](https://github.com/fzn0x/mixmusic/releases/latest) for nearly every one, or the APK of your device's chip |
| Android TV and Google TV | [`mixmusic-<version>-android-tv.apk`](https://github.com/fzn0x/mixmusic/releases/latest), or the APK of your TV's chip |
| iPhone and iPad, iOS and iPadOS 17 and later | No download yet: [build it](#phones-and-tablets) on a Mac, with a free Apple ID |

`<arch>` is `amd64` for x64 and `arm64` for Arm. Each release lists
`SHA256SUMS` to check the downloads with. You don't need the files named
`update-…`, `….delta`, `mixmusic-<version>-darwin-universal.tar.gz` or
`-windows-<arch>.tar.gz`: installed apps update from them.

The installers, the portable zip and the Linux archive update themselves.
The `.deb`, the `.rpm`, the AppImage and the Flatpak can't replace their
own files, so MixMusic tells you when a new version is out and downloads
it for you. The AUR's `mixmusic-bin` updates with the rest of your
system. For the portable zip, unpack it anywhere and open
`MixMusic.exe`. For the AppImage, make it executable (`chmod +x`) and open
it. For the Flatpak, open it with your software center, or run
`flatpak install ./mixmusic-<version>-linux-<arch>.flatpak`; the first time,
Flatpak fetches the GNOME runtime from Flathub.

On a Mac, [Homebrew](https://brew.sh) installs MixMusic too, and
`brew upgrade` updates it:

```sh
brew install --cask fzn0x/tap/mixmusic
```

On Android, take the APK of your device's chip:
`mixmusic-<version>-android-arm64-v8a.apk` for nearly every phone and
tablet since 2017, `-armeabi-v7a.apk` for older and low-cost ones,
`-x86_64.apk` for Chromebooks. `mixmusic-<version>-android.apk` works on
every one, but is larger, as it holds all three chips' code. Open the APK
on the phone or tablet,
and let your browser install apps when Android asks. A new version
installs over it: Settings
› About says when one is out and offers its APK. iPhone and iPad have no
download yet: you [build MixMusic](#phones-and-tablets) for your own
device on a Mac.

On a TV with Android TV or Google TV, take
`mixmusic-<version>-android-tv.apk`, or the smaller APK of the TV's chip,
named the same way: `-armeabi-v7a.apk` for most TV boxes and sticks.
Install it with a file manager that installs apps, and MixMusic shows on
the TV's home screen. The remote's arrows move through MixMusic, and its
OK presses what they reach.

[Getting started](docs/getting-started.md) walks through the install and
the first launch on each system.

### The first launch

- **macOS:** the app isn't notarized by Apple yet, so the first time you
  open it, macOS says it can't check it. Open it anyway from System
  Settings › Privacy & Security › Open Anyway, or run this once in
  Terminal:

  ```sh
  xattr -dr com.apple.quarantine /Applications/MixMusic.app
  ```
- **Windows:** the installer isn't signed yet, so SmartScreen may warn
  about it: choose More info, then Run anyway. Signing in to YouTube Music
  and playing Spotify in MixMusic need the WebView2 Runtime, which Windows
  11 includes.
- **Linux:** MixMusic needs GTK 3, and PulseAudio (PipeWire serves it too)
  or ALSA. Signing in to YouTube Music needs WebKitGTK 4.1, the tray icon
  needs `libayatana-appindicator3`, and keeping your sign-ins in the
  system's keyring needs `libsecret`. The `.deb` and the `.rpm` install
  them, and the Flatpak brings them with it; for the AppImage and the
  archive:

  ```sh
  # Debian and Ubuntu
  sudo apt install libgtk-3-0 libpulse0 libwebkit2gtk-4.1-0 libayatana-appindicator3-1 libsecret-1-0
  # Fedora
  sudo dnf install gtk3 pulseaudio-libs webkit2gtk4.1 libayatana-appindicator-gtk3 libsecret
  ```

  MixMusic carries no font for Chinese, Japanese and Korean letters, and on
  Linux a letter that no installed font has shows as blank space. The
  `.deb` and the `.rpm` ask for one; with the others, install one yourself
  and restart MixMusic:

  ```sh
  # Debian and Ubuntu
  sudo apt install fonts-noto-cjk
  # Fedora
  sudo dnf install google-noto-sans-cjk-vf-fonts
  # Arch
  sudo pacman -S noto-fonts-cjk
  ```
- **Every system:** MixMusic finds the audio of most YouTube Music tracks
  itself. For the rest, such as tracks made for children, it uses
  [yt-dlp](https://github.com/yt-dlp/yt-dlp), which it installs for you
  from Settings › Playback and keeps up to date. yt-dlp needs a JavaScript
  runtime: [Deno](https://deno.com), Node.js, Bun or QuickJS. The Flatpak
  has Node.js.

### The Flatpak

The Flatpak runs MixMusic in a sandbox, which sees the network, the sound
server, the display and the GPU, and none of your home folder but the
profiles of browsers installed from Flathub, read only, which a YouTube
Music sign-in can be imported from. It comes for x64 and for Arm64, such
as the Raspberry Pi 5, Asahi Linux and Snapdragon laptops. MixMusic isn't
on Flathub for now: install the release's `.flatpak`.

The Flatpak keeps its settings and library in
`~/.var/app/io.github.fzn0x.mixmusic`, apart from a `.deb`, `.rpm`,
AppImage or archive copy, and both can run at once. To bring a copy's
settings and library over, back it up in Settings › Desktop › Backups and
restore the file in the Flatpak. To copy the files by hand instead, quit
both, then copy `settings.json`, `library.json`, `plays.jsonl`,
`local-copies.json`, `queue.json`, `positions.json` and the `addons` and
`mix-covers` folders from `~/.config/MixMusic` into
`~/.var/app/io.github.fzn0x.mixmusic/config/MixMusic`. Quit both first:
a running MixMusic keeps `library.json` and most other files in memory
and writes over a copied one at its next save. Then sign in to your
accounts again: sign-ins stay in the other copy's keyring. The
[data and privacy page](docs/data-and-privacy.md#the-data-folder) says
what each file holds.

In the Flatpak, start at login goes through your desktop, which may ask
you first, and a yt-dlp of your own must be in
`~/.var/app/io.github.fzn0x.mixmusic`, as the sandbox sees no other
folder. A Discord app that isn't a Flatpak shows what plays only if it
was running when MixMusic started, until it restarts; Discord as a
Flatpak works either way. The Flatpak is new: tell us in an
[issue](https://github.com/fzn0x/mixmusic/issues) how it runs on your
desktop.

### Accounts (all optional)

- **YouTube Music:** choose Sign in to YouTube Music in Settings › Accounts
  and sign in to Google in the window that opens. What you type goes to
  Google only. MixMusic keeps the session encrypted, with a key in your
  system's keyring where there is one. Where that window can't open, or
  Google refuses it, sign in with your own browser, which MixMusic opens
  with a new profile of its own and deletes once you're in; import the
  session of a browser you signed in with (MixMusic reads it with its
  yt-dlp, and keeps YouTube's cookies alone); or paste the Cookie header
  of a signed-in music.youtube.com tab.
- **Spotify:** choose Web session (`sp_dc`) in Settings › Accounts, and
  sign in to Spotify in the window that opens, in a browser MixMusic opens
  with a new profile of its own, or by importing or pasting the `sp_dc`
  cookie. It needs no developer app and no Premium, and Spotify tracks
  play from their recording on YouTube Music. To play Spotify's own audio,
  sign in with a Spotify app of your own instead, which Spotify lets serve
  up to five users while its owner has Premium.
  [docs/spotify.md](docs/spotify.md) walks you through both.
- **Last.fm:** create an API account at
  [last.fm/api/account/create](https://www.last.fm/api/account/create)
  (any name, no callback URL), paste its API key and shared secret in
  Settings › Accounts, which has the steps, and approve MixMusic in
  your browser.
- **ListenBrainz:** paste the user token of your
  [ListenBrainz settings](https://listenbrainz.org/settings/), or of your
  own server, in Settings › Accounts.
- **Libre.fm:** connect in Settings › Accounts, and approve MixMusic on
  Libre.fm's page in your browser, or another GNU FM server's.
- **Discord:** while the Discord app runs, your profile shows what you
  listen to. Turn it off in Settings › Desktop.

[Accounts](docs/accounts.md) tells each sign-in step by step.

### Known limits

- **Windows on Arm** is less tested than x64, and the portable zip doesn't
  register `mixmusic://` links.
- **Spotify apps in development mode,** as the one you sign in with is,
  get ten search results of each kind, and the tracks of playlists you
  don't own stay hidden.
- **On Linux,** Spotify plays through Spotify Connect by default, as
  WebKitGTK can't play Spotify's protected audio.
- **YouTube** can change its interfaces and break search, playback or the
  sign-in until MixMusic or yt-dlp catches up.

Something not working? [Troubleshooting](docs/troubleshooting.md) covers
the common problems and the known issues.

## Build from source

You need [Go](https://go.dev/dl/) 1.27.3 or later, [Bun](https://bun.sh)
1.4 or later, which runs MyGo's command line, and Git. MyGo needs no C
compiler, so any system builds MixMusic for every system.

### Windows

```powershell
winget install GoLang.Go
winget install Oven-sh.Bun
winget install Git.Git
```

Open a new terminal, then:

```powershell
git clone https://github.com/fzn0x/mixmusic
cd mixmusic
bun install
bun run dev
```

Signing in and Spotify playback need the WebView2 Runtime, which Windows 11
includes. On Windows 10, install it from
[Microsoft](https://developer.microsoft.com/microsoft-edge/webview2/).

### macOS

With [Homebrew](https://brew.sh):

```sh
brew install go oven-sh/bun/bun
git clone https://github.com/fzn0x/mixmusic
cd mixmusic
bun install
bun run dev
```

### Linux

Install Go from [go.dev/dl](https://go.dev/dl/) (distribution packages are
often older than 1.27.3), then Bun and the libraries MixMusic runs with:

```sh
curl -fsSL https://bun.sh/install | bash
# Debian and Ubuntu
sudo apt install git libgtk-3-0 libpulse0 libwebkit2gtk-4.1-0 libayatana-appindicator3-1 libsecret-1-0
# Fedora
sudo dnf install git gtk3 pulseaudio-libs webkit2gtk4.1 libayatana-appindicator-gtk3 libsecret
```

Then:

```sh
git clone https://github.com/fzn0x/mixmusic
cd mixmusic
bun install
bun run dev
```

### Nix

With [Nix](https://nixos.org), `nix develop` gives you the tools releases
are built with, at the versions `flake.lock` pins: Go 1.27, Bun,
GoReleaser, jq, zip and Zola, and on Linux NSIS, osslsigncode and
binutils. `nix build` builds MixMusic for Linux from source, into
`result/`, and `nix run github:fzn0x/mixmusic` runs it.

### Phones and tablets

For Android, any system with the Android SDK, its NDK and a JDK from 17
on: `bun run build -- -platform android/arm64` builds an APK for phones
and tablets, in `build/android/`. It is signed with the debug key, so
uninstall it before you install a release's APK, which MixMusic's own key
signs.

For an iPhone or iPad, a Mac with Xcode:

1. In Xcode, add your Apple ID under Settings › Accounts. A free one does.
2. On the device, turn on Developer Mode (Settings › Privacy & Security),
   and connect it to the Mac.
3. Run `bunx mygo devices` for its name, then
   `bun run dev -- -platform ios -device "<its name>"`, which builds
   MixMusic for it, signs it for your Apple ID and installs it.

A free Apple ID's apps stop opening after 7 days, until you build them
again, and Apple lets a free account sign for only a few devices and
apps ([Apple's comparison of memberships](https://developer.apple.com/support/compare-memberships/)).
MixMusic hasn't been installed on an iPhone this way yet: tell us how it
goes in an [issue](https://github.com/fzn0x/mixmusic/issues).

`bunx mygo doctor` says which of these tools a computer has, and how to
get those it lacks. [Phones and tablets](docs/architecture/phones.md)
tells how MixMusic builds for them.

### Develop

`bun run dev` builds the app, starts it, and rebuilds it as you edit. Its
data stays apart from an installed MixMusic, under the name
`MixMusic Dev`.

```sh
bun run build:plugins          # the plugins' JavaScript, from their TypeScript
go test ./...                  # the app's tests
bun run typecheck              # the plugin SDK and the community's plugins
go run ./tools/registry -check # the community registry
bun run build                  # the packaged app for this system, in build/
bun run build -- -platform windows/amd64,linux/amd64,linux/arm64
```

In the Nix shell, build Linux downloads with
`.github/scripts/build.sh linux/amd64,linux/arm64`, as releases do. A plain
`bun run build` there makes a Linux program that asks for Nix's own loader,
and it starts only on NixOS. `go run ./tools/elfloader build/linux-amd64`
checks a build.

The [website](https://mixmusic.functionx.dev/) is in `site/`, built with
[Zola](https://www.getzola.org), and the guides in `docs/` are its
`/docs/` pages. `go run ./tools/sitedocs && zola --root site serve`
previews it. Releases are built in the Nix shell and published by
[GoReleaser](https://goreleaser.com) (`.goreleaser.yaml`).

[CONTRIBUTING.md](CONTRIBUTING.md) has the checks to run before a pull
request, and [docs/architecture](docs/architecture/README.md) explains how
the parts fit together, a page for each.

### Layout

The app is the root package, with the packages of `internal/` under it. The
packages outside `internal/` are for anyone to import, and documented on
[pkg.go.dev](https://pkg.go.dev/github.com/fzn0x/mixmusic).

```
*.go                 the app and its windows: the pages, the player bar, the
                     mini player, the tray, media keys, deep links
fonts/               the typefaces the windows draw with
locales/             the app's words, in English and 66 other languages
internal/app         the services the windows call, and the desktop integration
internal/player      the queue, played by the audio engine or on Spotify's devices
internal/audio       MixMusic's audio engine, and the system's audio output
internal/stream      audio streams, from YouTube or yt-dlp, opened for the engine
internal/youtube     YouTube Music's catalog, and your account there
internal/spotify     the Spotify Web API, its sign-in and Spotify Connect
internal/match       Spotify tracks matched to their YouTube Music recordings
internal/library     liked and disliked songs, mixes, history and stats
internal/localfiles  the music on this computer; tags and tagwrite, its tags
internal/romaji      Japanese lyrics in romaji, kanji read by kagome;
                     romanize, the Latin letters of other scripts
internal/cast        casting to Chromecasts; upnp, to DLNA renderers; fcast,
                     to FCast receivers; dnssd finds them on the network
internal/room        Listen with friends; remote, remote control; portmap,
                     the router's forwarded port
internal/mcp         AI assistants, over the Model Context Protocol
internal/lastfm      scrobbling to Last.fm; listenbrainz and librefm, to
                     theirs; scrobble, which plays count
internal/discord     what plays, on your Discord profile
internal/plugins     plugins, each in a JavaScript engine of its own
internal/addons      themes and plugins, and the community registry
internal/backup      backups and restores; playlistio and export, the files
                     of lists and tracks in and out
internal/diag        the log, without secrets, and the reports of crashes
internal/settings    your preferences and their defaults
builtin/themes       the themes MixMusic ships with
public/              the pages MyGo embeds: Spotify's player, on Windows and
                     macOS, and the picture of music videos
sdk/                 the types of the plugin API
community/           community themes and plugins, and their registry
docs/                the guides, the website's /docs/ pages
site/                the website, built with Zola
tools/               the commands that build and check the repository's parts
packaging/, nix/     the Flatpak, Flathub, AUR and Homebrew packages, and Nix
changelog.d/         the changelog entries of what isn't released yet
```

[docs/architecture](docs/architecture/README.md) tells of the other
packages of `internal/`, a page for each part of the app.

The packages you can import:

```
opus/                an Opus decoder in pure Go, a port of libopus's
aac/                 an AAC-LC decoder in pure Go
ac3/                 an AC-3 and E-AC-3 decoder in pure Go, written from ATSC A/52
flac/                a FLAC decoder in pure Go, as RFC 9639 has it
ogg/                 the packets of Ogg files, as RFC 3533 has them
webm/                the audio of WebM files: packets, times and seeking
mp4/                 the audio of MP4 files: packets, times and seeking
resample/            sample rate conversion, with Kaiser-windowed sincs
lyrics/              synced lyrics from Better Lyrics, Unison and LRCLIB, and translations
brand/               MixMusic's logo, for code that draws it
```

## Community

Anyone can install community themes and plugins from the marketplace, the
store icon in the sidebar, and you can add yours.

### Make a theme

A theme is a `theme.json` file that sets colors, fonts and corners, which
show in the layout the user chose.
[docs/themes.md](docs/themes.md) lists every token and shows a complete
theme. To try yours, put its folder in the themes folder (Settings ›
Appearance › open themes folder) and choose it in Settings › Appearance.

### Make a plugin

A plugin is a small module, written in TypeScript or JavaScript, that adds
pages, commands, track actions and widgets.
[docs/plugins.md](docs/plugins.md) documents the API, with its
[types](sdk/index.d.ts) for your editor. The community's
[sleep timer](community/plugins/sleep-timer) and
[spectrum](community/plugins/spectrum) are working examples.

### Share it

1. Fork this repository.
2. Add one folder: `community/themes/<id>/` with its `theme.json` for a
   theme, or `community/plugins/<id>/` with its `plugin.json` and its
   `index.ts` for a plugin.
3. Run `bun install`, `bun run build:plugins`, `go run ./tools/registry`
   and `go run ./tools/registry -check`.
4. Open a pull request, with a screenshot.

Once it is merged, CI publishes it to the
[registry branch](https://github.com/fzn0x/mixmusic/tree/registry), and it
shows up in everyone's marketplace. [community/README.md](community/README.md)
has the details.

## Privacy

MixMusic has no account, server, analytics or telemetry of its own. It
talks to:

- **YouTube and Google:** YouTube Music's catalog, its streams and how loud
  each track is, asked for while signed out, and the artwork; some streams
  through yt-dlp. Signed in, your library there, and, unless you turn it
  off in Settings › Accounts, the tracks you play, which join your YouTube
  Music history. YouTube itself, signed out and with no cookies, for the
  YouTube choice of search, the check for songs made with AI, captions as
  lyrics and transcripts, and lyrics timed to music videos.
- **Spotify,** once you sign in: your library, your Spotify Connect devices,
  and Spotify's player, loaded from `sdk.scdn.co`, when Spotify plays in
  MixMusic.
- **Better Lyrics:** the title, first artist, album and length of the track
  that plays, to find its lyrics, once it has an album and a length.
- **Unison:** the video ID of the track that plays, or, without one, its
  title, artists, album and length, to find its lyrics. Only while you
  turn on translate, or romanize Arabic, beside the lyrics, the lyrics of
  the track that plays, with its video ID, which Unison has Google
  translate or romanize.
- **LRCLIB:** the title, artists, album and length of the track that plays,
  to find its lyrics.
- **SponsorBlock,** while you turn on Skip the parts SponsorBlock marks:
  the first 4 characters of the hash of each video's ID, never the ID, to
  find the parts it marks.
- **GitHub:** a check for a new version at start and every few hours,
  which you can turn off in Settings › About; the community registry when
  you open the marketplace; the downloads of yt-dlp; AutoEq's list of
  headphones and the profile you pick; and, the first time you turn on
  romaji beside Japanese lyrics, the dictionary of the readings of kanji
  (11.7 MB). Romaji, and the Latin letters of other scripts but Arabic,
  are made on your computer: the lyrics aren't sent.
- **Last.fm,** once you connect it: what you play.
- **ListenBrainz,** or your own server of its API, once you connect it:
  what you play.
- **Libre.fm,** or another GNU FM server, once you connect it: what you
  play.
- **Discord,** unless you turn it off: what plays, sent to the Discord app
  on your computer, which shows it on your profile.
- **The devices you cast to,** on your network: the title, artist and cover
  of what plays. They fetch the audio from MixMusic.
- **Other computers with MixMusic,** for remote control and Listen with
  friends, encrypted, on your network or, while you let friends outside it
  join, over the internet. Then your router is asked to forward one port,
  and your invite link carries your internet address.
- **AI assistants** on your computer, while you let them: what plays, the
  queue, the results of their searches and the names of your playlists,
  which an assistant may pass on to the AI model it uses.
- **YouTube and Spotify,** to learn whether the network answers: a request
  over HTTPS for an empty answer.
- **AudD or ACRCloud,** with a key of yours, only once you start a take of
  Identify a song: up to 12 seconds of the sound the take heard, as a WAV
  file of 16 kHz mono, and your key. Of the microphone, that's the room
  around your computer during the take.

Plugins can send what they like: a plugin's permissions are shown to you,
not enforced, which is why MixMusic asks you to trust a plugin before it
enables it. [Your data and privacy](docs/data-and-privacy.md#what-each-feature-sends-where)
has a table of what each feature sends where.

What it keeps on your computer:

- Your settings and library (liked and disliked songs, mixes, every play
  your stats count, followed artists and shows, pins, folders and tags,
  history, recent searches, and the index of your music files), in the
  folder Settings › About names.
- The tracks you played, in the cache, as much as you allow in Settings ›
  Playback, and how loud YouTube measured them. The songs you download, in
  the downloads folder.
- The covers you saw, up to 256 MB.
- The translations of lyrics you turned on, by track and language, and
  the dictionary romaji reads kanji with, once you turned it on.
- The songs you identified, while Keep a history is on.
- Your sign-ins, the YouTube Music session and the key of Identify a
  song's service included, in the system's keyring. On Windows, when the
  Credential Manager can't keep one, it goes in a file encrypted for your
  Windows account; on Linux without a keyring, in files only your user
  can read.
- The log, without your sign-ins.

The library's history page clears what you played, Settings › Playback
clears the cache and the covers, and signing out of a service deletes its
sign-in. [Clear, move or reset](docs/data-and-privacy.md#clear-move-or-reset)
tells how to move your data, keep a portable copy with
`MIXMUSIC_DATA_DIR`, or start afresh.

On Windows, the visualizer hears the audio of Spotify playing on this
computer, in MixMusic or in the Spotify app, through Windows' process
loopback, which hears only that app. On macOS 14.2 and later, it hears
Spotify playing in MixMusic through a process tap, once you allow it, as
macOS asks. It analyzes the audio in memory and never records or sends
it. Identify a song is the one feature that sends sound: only during a
take you start, it hears this computer, the microphone, the last 12
seconds MixMusic played, or a file, and sends that sound to AudD or
ACRCloud, the service of your key. It's the one feature that opens the
microphone too: only for a take of the microphone you start, and only
until that take ends.

## Credits

MixMusic is built on these projects:

- **[MyGo](https://github.com/egoist/mygo)**, the desktop framework MixMusic
  is built with. MixMusic uses MyGo's native UI: MyGo draws every window
  itself, in Go, without a webview, from the pages and the player bar to the
  mini player. Its command line packages the app, with its installers and
  the signed updates it updates itself from.
- **[Go](https://go.dev)**, the language of the app, with
  [purego](https://github.com/ebitengine/purego), which calls the system's
  libraries without cgo, and [golang.org/x/image](https://pkg.go.dev/golang.org/x/image)
  and [golang.org/x/text](https://pkg.go.dev/golang.org/x/text).
- **[Sobek](https://github.com/grafana/sobek)**, the JavaScript engine each
  plugin runs in.
- **[Nix](https://nixos.org)**, which pins the tools releases are built
  with, and builds MixMusic for Linux from source.
- **[GoReleaser](https://goreleaser.com)**, which publishes the releases, and
  its [nFPM](https://nfpm.goreleaser.com), which makes the RPM packages.
- **[Bun](https://bun.sh)**, which runs the build, and
  **[TypeScript](https://www.typescriptlang.org)**, which compiles the
  plugins and checks the plugin SDK's types.
- **[Zola](https://www.getzola.org)**, which builds the website.
- **[NSIS](https://nsis.sourceforge.io)**, which makes the Windows
  installers, and [appimagetool](https://github.com/AppImage/appimagetool),
  the AppImages.
- **[yt-dlp](https://github.com/yt-dlp/yt-dlp)**, which finds the audio of
  the tracks MixMusic can't find itself.
- **[SponsorBlock](https://sponsor.ajay.app)**, the open, crowdsourced
  database of the parts of YouTube videos, by Ajay Ramachandran and its
  contributors, whose parts MixMusic skips while you ask it to. Uses
  SponsorBlock data licensed under
  [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/)
  from https://sponsor.ajay.app/.
- **[Better Lyrics](https://betterlyrics.org)**, whose service keeps lyrics
  timed word by word.
- **[Unison](https://unison.betterlyrics.org)**, the open, crowdsourced database of
  lyrics, under the Unison Community License, and **[LRCLIB](https://lrclib.net)**, the open
  database of synced lyrics.
- **[kagome](https://github.com/ikawaha/kagome)**, the Japanese
  morphological analyser that reads the kanji of lyrics for their romaji,
  with the IPA dictionary of
  [kagome-dict](https://github.com/ikawaha/kagome-dict), made from
  mecab-ipadic, which MixMusic downloads the first time romaji is turned
  on.
- **[libopus](https://opus-codec.org)**, whose decoder the Opus decoder is a
  port of, and **[SharpJaad](https://github.com/jimm98y/SharpJaad)**, the C#
  port of [JAAD](https://sourceforge.net/projects/jaadec/) the AAC decoder
  derives from.
- **[Chromium](https://www.chromium.org)**'s Web Audio, whose biquad,
  DynamicsCompressor and AnalyserNode the equalizer's filters, volume
  levelling and the visualizer are ports of.
- **[AutoEq](https://github.com/jaakkopasanen/AutoEq)**, by Jaakko Pasanen
  and its contributors, whose profiles correct the sound of headphones, in
  the format of [Equalizer APO](https://sourceforge.net/projects/equalizerapo/).
- **[go-mp3](https://github.com/hajimehoshi/go-mp3)** and
  **[jfreymuth/vorbis](https://github.com/jfreymuth/vorbis)**, which decode
  the MP3 and Vorbis files on your computer, and
  **[Xiph.Org](https://xiph.org)**, whose FLAC and Ogg `flac` and `ogg`
  read.
- **[FFmpeg](https://ffmpeg.org)**, which the decoders' tests compare with.
- **[Selawik](https://github.com/microsoft/Selawik)**,
  **[Quicksand](https://github.com/andrew-paglinawan/QuicksandFamily)**,
  **[Roboto Flex](https://github.com/googlefonts/roboto-flex)** and
  **[Archivo](https://github.com/Omnibus-Type/Archivo)**, the typefaces of
  the windows.
- **[Material Color Utilities](https://github.com/material-foundation/material-color-utilities)**,
  whose HCT color science the Material themes' colors are a port of.
- **[FCast](https://docs.fcast.org)**, the open protocol MixMusic plays on
  FCast receivers with. MixMusic is an independent implementation of it,
  and isn't affiliated with FUTO; FCast is a registered trademark of FUTO.
- **[Kevin MacLeod](https://incompetech.com)**, whose music, under
  [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), plays on the
  website.

[Credits](docs/credits.md) names every project, paper and standard
MixMusic builds on.

## Contributing

Fixes, features, themes, plugins and bug reports are all welcome.

- **Report a problem** from Settings › About › report a problem. It opens a
  new GitHub issue with your version, system, theme and plugins filled in.
  Or [open an issue](https://github.com/fzn0x/mixmusic/issues/new) yourself.
- **Send a change** as a pull request. [CONTRIBUTING.md](CONTRIBUTING.md)
  explains the checks to run, the commit style, and the changelog entry
  that a change people will notice needs.
- **Share a theme or a plugin:** see [Community](#community).
- **Report a vulnerability** privately, as [SECURITY.md](SECURITY.md)
  says.

Everyone taking part follows the [code of conduct](CODE_OF_CONDUCT.md).
[CONTRIBUTORS.md](CONTRIBUTORS.md) thanks the people whose code, ideas and
reports shaped MixMusic.

## License

MixMusic is dual-licensed: use it under the [MIT license](LICENSE-MIT) or
the [GNU General Public License, version 3](LICENSE-GPL), whichever you
prefer. Contributions are accepted under both. The typefaces in `fonts` are
under the SIL Open Font License: [Selawik's](fonts/OFL.txt),
[Quicksand's](fonts/quicksand-OFL.txt),
[Roboto Flex's](fonts/robotoflex-OFL.txt) and
[Archivo's](fonts/archivo-OFL.txt). The Opus decoder is a port of
libopus, under [its BSD license](opus/LICENSE.libopus), the AAC decoder
derives from SharpJaad, under [its MIT license](aac/LICENSE.sharpjaad), and
the HCT color science is a port of Material Color Utilities, under
[its Apache license](internal/hct/LICENSE.material-color-utilities). Other
parts keep the licenses of what they derive from, such as the filters of
Chromium's Web Audio, go-mp3, jfreymuth/vorbis, kagome and the Unihan
data: [License](docs/license.md) lists each.

MixMusic's builds for Windows on x64 include `internal/audio/asio`, which
translates definitions of Steinberg's ASIO® SDK into Go, to play through
ASIO drivers, and which is under the GPL, version 3 only, as Steinberg
licenses the SDK: [its notice](internal/audio/asio/LICENSE). So those builds
are under the GPL, version 3, as a whole. The `noasio` build tag leaves the
package out.

MixMusic is not affiliated with, endorsed by or sponsored by Spotify or
Google. It plays what these services offer their users, through the
services' own interfaces; use it as their terms allow. Spotify and YouTube
Music are trademarks of their owners. ASIO is a registered trademark of
Steinberg Media Technologies GmbH.
