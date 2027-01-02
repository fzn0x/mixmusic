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
  <a href="https://mixmusic.functionx.dev/make-a-theme/"><img src="docs/make-a-theme-badge.svg" alt="Make a theme for MixMusic, in your browser" width="250" height="55"/></a>
</p>

<p align="center">
  <a href="https://mixmusic.functionx.dev/">Website</a> ·
  <a href="https://github.com/fzn0x/mixmusic/releases/latest">Download</a> ·
  <a href="https://mixmusic.functionx.dev/docs/">Docs</a> ·
  <a href="docs/features.md">Every feature</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

<p align="center">
  <img src="docs/banner.webp" alt="MixMusic on Android and desktop showing Android Home alongside Desktop Now Playing with word-by-word synced lyrics, romaji, English translation, live spectrum, Up next queue, and wavy progress bar in the Glass layout." />
</p>

<p align="center"><sub>Android Home alongside Desktop Now Playing with word-by-word lyrics, romaji, translation, and a wavy progress bar (demo profile).</sub></p>

## Contents

- [Why MixMusic](#why-mixmusic)
- [Comparison](#comparison)
- [A look around](#a-look-around)
- [Install](#install)
- [Community](#community)
  - [Make a theme](#make-a-theme)
  - [Make a plugin](#make-a-plugin)
  - [Share it](#share-it)
- [Accessibility](#accessibility)
- [Credits](#credits)
- [Contributing](#contributing)
- [License](#license)
- [Star History](#star-history)
- [Contributors](#contributors)

## Why MixMusic

If your music is split between YouTube Music and Spotify, you usually need
two apps, with two searches, two queues, and two libraries. MixMusic puts
both services in one native player, alongside your local files,
self-hosted servers, and radio.

| Feature | MixMusic | YouTube Music | Spotify Desktop |
|---|---|---|---|
| Services & unified queue | YouTube Music, Spotify, local files, Navidrome/Jellyfin/Emby, radio in one queue | YouTube Music only | Spotify + local files only |
| Account required | No for YouTube Music; optional for Spotify & library | No for basic web playback; Google account for library/mixes (ads on Free) | Yes (Free w/ ads; Premium for lossless, offline) |
| Memory & architecture | Native Go/MyGo GPU UI; 84 MB measured* | Browser/Chromium PWA; 399 MB measured* | Chromium/CEF desktop app; 578 MB measured* |
| Synced lyrics & translation | Yes: word-by-word, 9+ sources, 47-lang translation, romaji/romanization | Synced lyrics; translation rolling out selectively (Premium) | Synced lyrics; official translation is mobile-only |
| Equalizer & sound | 10-band EQ (23 presets), 8,800+ AutoEq, DSP, Exclusive mode, Windows ASIO, spectrogram | No built-in desktop/PWA EQ | Built-in desktop EQ (local playback only, not Connect) |
| Layouts / themes / plugins | 5 layouts, 15 built-in themes, community themes & JS plugins | No | No |
| Languages & RTL | 67 (EN + 66; 65 machine-translated); 4 RTL (AR/HE/FA/UR) | Dozens via Google account; full RTL | Dozens; RTL supported |
| Casting & Listen together | Cast (Chromecast/DLNA/FCast) + P2P Listen with friends | Native Google Cast; no native Listen together | Spotify Connect + Jam (mobile-started, desktop joins) |
| Privacy & telemetry | No own account, server, analytics, or telemetry | Google account tracking & ads on Free | Account telemetry, listening analytics, ads on Free |
| Platforms | macOS, Windows, Linux, Android, Android TV, iOS/iPadOS | Web/PWA (desktop/ChromeOS), mobile & TV apps | Windows, macOS, Linux, mobile & TV apps |
| License | MIT or GPL-3.0 (Windows builds: GPL-3.0 due to ASIO) | Proprietary | Proprietary |

\*Memory benchmark (2026-11-12, Windows 11 Pro 32 GB): mean private working
set across all processes over the last 3 minutes of 10-minute muted
playback of Kevin MacLeod's "Local Forecast - Elevator": MixMusic 0.5.10
(84 MB, 1 process, signed out), Chrome 147 playing YouTube Music (399 MB,
10 processes, signed out, single tab), and Spotify 1.3.9 (578 MB, 7
processes, signed in at volume 0, since Spotify requires login to play).

## Comparison

[docs/features.md](docs/features.md) lists every feature area by area,
with the version each came in.

| Feature | MixMusic | Spotube | Pear Desktop | Feishin | Nuclear |
|---|---|---|---|---|---|
| Architecture / UI stack | Go + MyGo native GPU UI + pure-Go decoders | Kotlin / Compose Multiplatform + Rust + GraalVM + vlcj | Electron 45 + SolidJS (YT Music web wrapper) | Electron 43 + React 19 (MPV/Web) + Web/Docker | Tauri (Rust + React) |
| Music sources | YouTube Music, Spotify, local, Navidrome/Jellyfin/Emby, radio | Plugin-only (bring your own metadata/audio plugins) | YouTube Music only | Self-hosted only (Navidrome, Jellyfin, OpenSubsonic) | Plugin-only (bring your own metadata/audio plugins) |
| Unified search & mixed queue | Yes (YT Music + Spotify + local + server) | Via plugins; mixed queue in player | No (YT Music only) | No (single active server) | Via plugins; single active metadata provider |
| No-account playback | Yes (YouTube Music built in) | Yes (depends on installed plugins) | Yes (same as YT Music web) | No (needs self-hosted server login) | Yes (depends on installed plugins) |
| Synced word-by-word lyrics & romaji/translation | Yes: word-by-word, 9+ sources, on-device romaji/romanization, 47-lang translation | Synced lyrics via LRCLIB/plugins (no word-sync confirmed) | Plugin: line-synced (LRCLIB/Genius/Megalobiz/YTMusic) + romanization | Synced/plain (LRCLIB/Genius/NetEase/etc.) + Kuroshiro furigana/romaji | Plugin-driven: word-by-word, furigana/pinyin, romanization & translation |
| EQ / AutoEq / spectrogram | 10-band (23 presets), 8,800+ AutoEq, spectrogram, Exclusive, ASIO | 10-band EQ + presets, crossfade, loudness norm (v6.2.0); no AutoEq/spectrogram | Plugin: Web Audio EQ (`bass-booster` preset); no AutoEq/spectrogram | 12-band EQ (MPV/WebAudio); no AutoEq/spectrogram | Web Audio EQ plugin; no AutoEq/spectrogram |
| Layouts / themes / plugins | 5 layouts, 15 built-in themes, marketplace themes & JS plugins | 2 built-in themes (Millennium, Modern) + ZIP theme/icon packs + Zipline JS plugins | Custom CSS themes + built-in plugin toggles (SponsorBlock, downloader, etc.) | Built-in + custom JSON themes (desktop only); no plugin store | Basic + JSON themes + Theme & Plugin stores |
| Casting / Listen together / MCP | Cast (Chromecast/DLNA/FCast), Listen with friends, remote, stdio MCP | Jam synced rooms + output picker; no Cast/MCP | `music-together` (PeerJS) + HTTP `api-server`; no Cast/MCP | DLNA casting + web remote; no Listen together/MCP | Nuclear Jam LAN phone remote + HTTP MCP + MPD servers; no Cast |
| Local music files | Yes (folders, watch, tag edit, 8 formats incl. ALAC/AIFF) | Yes (local file explorer + local playlists/albums/artists) | No | No (server-hosted files only) | No built-in local scanner confirmed |
| Platforms incl. Android TV | macOS, Win (x64/Arm), Linux, Android, Android TV, iOS | Win x64, macOS (Arm/Intel), Linux, Android, iOS IPA (no Android TV manifest) | Win, macOS, Linux (no mobile/TV) | Win, macOS, Linux, Web/Docker (no mobile/TV) | Win, macOS, Linux (no mobile/TV) |
| License | MIT or GPL-3.0 (Windows builds: GPL-3.0) | AGPL-3.0-or-later | MIT | GPL-3.0 | AGPL-3.0 |

## A look around

<p align="center">
  <img src="docs/look-glass.webp" alt="Two windows of MixMusic in the Glass layout: Home, with rows of mixed playlists and of songs to discover, and a song's comments in the panel beside them; and the full-screen lyrics, lit word by word over the moving colours of the song's cover, with a player and a badge of the sound's quality under the cover." />
</p>

<p align="center"><sub>The Glass layout: Home with the song's comments beside it, and full-screen lyrics over the moving cover.</sub></p>

<p align="center">
  <img src="docs/look-listen.webp" alt="Close-ups of MixMusic: synced lyrics lit word by word, with romaji and an English translation under each line and their controls; the Up next queue; the Now playing controls with a wavy progress bar; and the player bar's buttons for lyrics, queue, comments, speed, the sleep timer, volume and the mini player." />
</p>

<p align="center"><sub>Lyrics lit word by word with romaji and translation, queues of your own, and the buttons of the player.</sub></p>

<p align="center">
  <img src="docs/look-sound.webp" alt="Close-ups of MixMusic: the 10-band equalizer with presets, Auto headroom and AutoEq headphone profiles; the sound moods Slowed + reverb, Nightcore and 8D; the always-on-top mini player; and the seven lyrics styles." />
</p>

<p align="center"><sub>A 10-band equalizer with AutoEq, sound moods, the mini player, and seven lyrics styles.</sub></p>

<p align="center">
  <img src="docs/look-yours.webp" alt="Close-ups of MixMusic: the 15 built-in themes; search suggestions as you type; and the command palette, with every action and its shortcut." />
</p>

<p align="center"><sub>15 built-in themes, search as you type, and the command palette.</sub></p>

## Install

Download the file for your system from the [latest release](https://github.com/fzn0x/mixmusic/releases/latest). [Getting started](docs/getting-started.md) says which file to pick. The [website](https://mixmusic.functionx.dev/#download) has a button that downloads the file for macOS, Windows, Linux and Android. On Android, `mixmusic-<version>-android.apk` works on every phone.

MixMusic needs macOS 13 or later, and on Linux GTK 4.14 with WebKitGTK 6.0: Ubuntu 24.04, Debian 13 and Fedora 40 or newer, not Ubuntu 22.04, Debian 12 or Linux Mint 21. The Flatpak brings its own libraries.

A package manager can install it too, and keep it up to date:

- **macOS**, Apple silicon or Intel, with [Homebrew](https://brew.sh):

  ```sh
  brew install --cask fzn0x/tap/mixmusic
  ```

- **Linux**, x86_64 or arm64, with [Nix](https://nixos.org) and its flakes turned on. Nix builds MixMusic from the newest source on main, which is ahead of the latest release, and `nix profile upgrade` follows main. `nix run github:fzn0x/mixmusic` starts it without installing it.

  ```sh
  nix profile install github:fzn0x/mixmusic
  ```

- **Android**, with [Obtainium](https://github.com/ImranR98/Obtainium), which installs the releases' APKs and their updates. On your phone, tap the badge:

  <a href="https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%22app.mixmusic%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2Ffzn0x%2Fmixmusic%22%2C%22author%22%3A%22fzn0x%22%2C%22name%22%3A%22MixMusic%22%2C%22additionalSettings%22%3A%22%7B%5C%22includePrereleases%5C%22%3Afalse%2C%5C%22apkFilterRegEx%5C%22%3A%5C%22-android-%28arm64-v8a%7Carmeabi-v7a%7Cx86_64%29%5C%5C%5C%5C.apk%24%5C%22%2C%5C%22autoApkFilterByArch%5C%22%3Atrue%7D%22%7D"><img src="docs/obtainium.png" width="161" height="48" alt="Get it on Obtainium" /></a>

  Or choose **Add app**, enter `https://github.com/fzn0x/mixmusic` as the App source URL, and set **Filter links by regex** to the line below. Obtainium then picks the APK of your phone's chip, and leaves the TV's out.

  ```text
  -android-(arm64-v8a|armeabi-v7a|x86_64)\.apk$
  ```

- **Android**, with [F-Droid](https://f-droid.org), or another app that reads its repositories. In F-Droid, open Settings › Repositories, add MixMusic's own repository, the address below, and search for MixMusic. F-Droid then offers each release. [Getting started](docs/getting-started.md#install) has a code to scan.

  ```text
  https://mixmusic.functionx.dev/fdroid/repo?fingerprint=3D6FE8C1C678DEA97A8967DFFC47359D90D133B56DF4D212D060072A1D7083A8
  ```

- **iPhone and iPad**, from MixMusic 0.5.15, with [AltStore Classic](https://faq.altstore.io) or [SideStore](https://docs.sidestore.io), which sign it with your own Apple ID, a free one too. Add the source below, and install MixMusic from it. [Getting started](docs/getting-started.md#install) tells what they need, and how Sideloadly installs the release's IPA.

  ```text
  https://github.com/fzn0x/mixmusic/releases/latest/download/mixmusic-altstore.json
  ```

## Community

Anyone can install community themes and plugins from the marketplace, the
store icon in the sidebar, and you can add yours.

### Themes

- **[Themes](https://mixmusic.functionx.dev/themes/)**: every built-in and community theme, drawn in its own look, with a page for each.
- **[Make a theme](https://mixmusic.functionx.dev/make-a-theme/)**: start from any theme, change its colors and fonts in your browser, see its contrast checked as you go, then download it.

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

## Accessibility

MixMusic aims for WCAG 2.2 AA. Each control has a name for screen readers and
is within the keyboard's reach, the window zooms to 200%, and animations stop
while your system asks for less motion. It isn't there yet:
[docs/accessibility.md](docs/accessibility.md) tells what works, what doesn't
yet, and how to begin by ear. If something keeps you from using MixMusic,
[tell us](https://github.com/fzn0x/mixmusic/issues/new?template=accessibility.yml).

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
  **[Roboto Flex](https://github.com/googlefonts/roboto-flex)**,
  **[Archivo](https://github.com/Omnibus-Type/Archivo)** and
  **[Inter](https://github.com/rsms/inter)**, the typefaces of the
  windows.
- **[Material Color Utilities](https://github.com/material-foundation/material-color-utilities)**,
  whose HCT color science the Material themes' colors are a port of.
- **[Simple Icons](https://simpleicons.org)**, whose drawings of the icons of
  Spotify and YouTube Music mark where a song comes from.
- **[FCast](https://docs.fcast.org)**, the open protocol MixMusic plays on
  FCast receivers with. MixMusic is an independent implementation of it,
  and isn't affiliated with FUTO; FCast is a registered trademark of FUTO.
- **[Phosphor](https://phosphoricons.com)** and
  **[Qlementine Icons](https://github.com/oclero/qlementine-icons)**, whose
  icons tell the quality of what plays.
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
[Roboto Flex's](fonts/robotoflex-OFL.txt),
[Archivo's](fonts/archivo-OFL.txt) and
[Inter's](fonts/interdisplay-OFL.txt). The Opus decoder is a port of
libopus, under [its BSD license](opus/LICENSE.libopus), the AAC decoder
derives from SharpJaad, under [its MIT license](aac/LICENSE.sharpjaad), and
the HCT color science is a port of Material Color Utilities, under
[its Apache license](internal/hct/LICENSE.material-color-utilities). Other
parts keep the licenses of what they derive from, such as the filters of
Chromium's Web Audio, go-mp3, jfreymuth/vorbis, kagome and the Unihan
data: [License](docs/license.md) lists each.

MixMusic's builds for Windows include a package under the GPL, version 3
only, so those builds are under the GPL, version 3, as a whole:
[License](docs/license.md) tells which package, and how to build without
it.

Android, iPhone and iPad builds made with Discord's Social SDK, which
shows what plays on Discord, include that closed library under Discord's
own terms, so those builds are under the MIT license:
[License](docs/license.md) tells more.

MixMusic is not affiliated with, endorsed by or sponsored by Spotify or
Google. It plays what these services offer their users, through the
services' own interfaces; use it as their terms allow. Spotify and YouTube
Music are trademarks of their owners.

## Star History

<a href="https://www.star-history.com/#fzn0x/mixmusic&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
    <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
  </picture>
</a>

## Contributors

Thank you to everyone whose code, themes, plugins, translations, ideas,
and bug reports shaped MixMusic. See [CONTRIBUTORS.md](CONTRIBUTORS.md)
for the full list.

<a href="https://github.com/fzn0x/mixmusic/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=fzn0x/mixmusic" alt="MixMusic contributors" />
</a>
