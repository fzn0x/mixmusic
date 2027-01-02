# License
<!-- docs: group=project order=30 -->

MixMusic is free and open source, under the MIT license or the GNU GPL version 3, whichever you choose; its builds for Windows are under the GPL version 3, and its Android, iPhone and iPad builds with Discord's SDK under the MIT license. Here is what that means, and what else it includes.

MixMusic's own code is dual-licensed: use it under the
[MIT license](../LICENSE-MIT) or under the
[GNU General Public License, version 3](../LICENSE-GPL), whichever you
prefer. Settings › About says so too. Some parts it includes, such as the
typefaces and the code it ports, keep licences of their own, listed below.

> [!NOTE]
> This page explains the licences in plain words. It is not legal advice:
> the licence texts decide.

## What the two licences mean

- **Using MixMusic** is free under either licence, for any purpose. You
  need to accept neither to run it.
- **The MIT license** lets you use, copy, change, merge, publish, share,
  sublicense and sell MixMusic's code, in open or closed programs, as long
  as copies keep its copyright notice and the licence's text. It comes
  without any warranty.
- **The GPL, version 3**, lets you do the same, as long as what you share,
  changed or not, comes with its source code under the GPL too, with its
  notices, so that the people you give it to have the same freedoms.
  It comes without any warranty too.
- **Choosing.** You pick the licence that suits what you do, and follow
  that one. The MIT license asks the least, as when you use one of
  MixMusic's decoders in a program of your own. The GPL fits a program
  that is under the GPL itself.
- **Contributions** are accepted under both licences, so that the whole of
  MixMusic stays under both. That includes the community's themes and
  plugins: opening a pull request for one agrees to it. Those to
  `internal/audio/asio` are the exception: that package is under the GPL,
  version 3 only, as below.

The Go packages anyone can import, `opus`, `aac`, `ac3`, `webm`, `mp4`,
`flac`, `ape`, `ogg`, `resample`, `lyrics` and `brand`, come under the same
choice, with the licences of the code they derive from, below.

## MixMusic for Windows

<img src="trademarks/ASIO-compatible-logo-Steinberg-TM-BW.svg" width="150" class="trademark" alt="The ASIO Compatible logo. ASIO is a registered trademark of Steinberg Media Technologies GmbH.">

MixMusic's builds for Windows, on x64 and on Arm, include
`internal/audio/asio`, a package that translates definitions of
Steinberg's ASIO® SDK 2.3.5 into Go, to play through ASIO drivers. Steinberg licenses the SDK under its own
ASIO License, or under the GPL, version 3. MixMusic takes the GPL, so the
package is under the GPL, version 3 only, never the MIT license, as
[its notice](../internal/audio/asio/LICENSE) says.

- **The builds for Windows** are under the GPL, version 3, as a
  whole: what you share of them comes with its source code, this
  repository at the release's tag, under the GPL too.
- **The source code** stays under both licences but for that package: you
  may take any other file under the MIT license or the GPL, version 3.
- **Without the package.** Building with the `noasio` tag, as
  `go build -tags noasio -o mixmusic.exe ./client` or `GOFLAGS=-tags=noasio bun run build` do,
  leaves it out. Such a build plays on no ASIO driver, and comes under
  either licence, as the builds for macOS, Linux, Android, iPhone and iPad
  do, which never include it.

## MixMusic for Android, with Discord's Social SDK

MixMusic's APKs for Android built with Discord's Social SDK, as the
betas' are and the release's are from 0.5.15, include it, to show what
plays on Discord (#1151).
Discord licenses the SDK under its own
[Social SDK Terms](https://support-dev.discord.com/hc/en-us/articles/30225844245271-Discord-Social-SDK-Terms),
closed source: it ships inside such an app, never in this repository nor
apart from the app, and each builder downloads it with a Discord developer
account.

- **Those APKs** come under the MIT license: the GPL, version 3, doesn't
  let a program it covers include a closed library such as the SDK. The
  source code stays under both licences.
- **Settings › About** lists the SDK's notices, of the SDK and of the code
  it includes, in the builds that include it.
- **Without the SDK**, as an APK built from this repository is unless its
  builder adds it, an APK shows nothing on Discord and comes under either
  licence. The TV's APK never includes it.

## MixMusic for iPhone and iPad, with Discord's Social SDK

MixMusic's IPA for iPhone and iPad, the release's from 0.5.15 and the
betas' and the nightly's (#1463), includes the framework of Discord's
Social SDK, to show what plays on Discord (#1151), under the same
[Social SDK Terms](https://support-dev.discord.com/hc/en-us/articles/30225844245271-Discord-Social-SDK-Terms):
it goes nowhere but inside that app. So does an app that its builder makes
with the SDK, downloaded with their own Discord developer account, and a
Discord application of their own, as [CONTRIBUTING.md](../CONTRIBUTING.md)
tells.

- **That app** comes under the MIT license, as the APKs with the SDK do.
  The source code stays under both licences.
- **Settings › About** lists the SDK's notices in that app.
- **Without the SDK**, as an iPhone or iPad app built from this repository
  is unless its builder adds it, the app shows nothing on Discord and
  comes under either licence.

## Parts with licences of their own

| Part | What it is | Licence | Its text |
|---|---|---|---|
| The Opus decoder, `opus` | a port of libopus 1.6.1's decoder, by Xiph.Org and others | libopus's BSD license | [opus/LICENSE.libopus](../opus/LICENSE.libopus) |
| The AAC decoder, `aac` | derived from SharpJaad, the C# port of JAAD, whose authors placed it in the public domain | MIT | [aac/LICENSE.sharpjaad](../aac/LICENSE.sharpjaad) |
| The Monkey's Audio decoder, `ape` | derived from Monkey's Audio's SDK, by Matthew T. Ashland | BSD 3-Clause | [ape/LICENSE.monkeysaudio](../ape/LICENSE.monkeysaudio) |
| The equalizer's filters, the compressor and the analyser, in `internal/audio` | ports of Blink's biquad, DynamicsCompressor and AnalyserNode, of Chromium | Blink's BSD licenses | [internal/audio/LICENSE.blink](../internal/audio/LICENSE.blink) |
| The definitions of ASIO, in `internal/audio/asio` | what a host needs of Steinberg's ASIO SDK 2.3.5, translated into Go | the GPL, version 3 only, under which Steinberg licenses the SDK | [LICENSE](../internal/audio/asio/LICENSE), [LICENSE.asiosdk](../internal/audio/asio/LICENSE.asiosdk) |
| The ASIO Compatible logo, in `docs/trademarks` | Steinberg's artwork, from the ASIO SDK, as it is, which these pages show, and the builds for Windows too, where ASIO is set up | none of MixMusic's: Steinberg's trademark, shown as its ASIO Usage Guidelines, in the SDK, ask | [the ASIO SDK](https://www.steinberg.net/asiosdk) |
| The icons of Spotify and YouTube Music, in `brand/services.go`, `brand/discord` and `site/static/assets` | their drawings by [Simple Icons](https://github.com/simple-icons/simple-icons), which tell in the app, in the Discord status and on the website where a song comes from | Simple Icons releases its collection under CC0 1.0, which gives no rights in the marks: they are their owners' ([Trademarks](#trademarks)) | Simple Icons' [LICENSE.md](https://github.com/simple-icons/simple-icons/blob/develop/LICENSE.md) and [DISCLAIMER.md](https://github.com/simple-icons/simple-icons/blob/develop/DISCLAIMER.md) |
| The Get it on Obtainium badge, `docs/obtainium.png` and `site/static/assets/obtainium.png` | the artwork of Obtainium, by [ImranR98](https://github.com/ImranR98), without its transparent edge, which the READMEs, these pages and the website show; no build of MixMusic holds it | the GPL, version 3, as Obtainium | [Obtainium's LICENSE.txt](https://github.com/ImranR98/Obtainium/blob/main/LICENSE.txt) |
| Discord's Social SDK, in the Android APKs built with it | Discord's library that shows what plays on Discord through the Discord app, closed source, never in this repository | Discord's Social SDK Terms | its notices, in Settings › About of the builds that include it |
| Discord's Social SDK, in the iPhone and iPad apps built with it | Discord's library that shows what plays on Discord as the account linked on the iPhone or iPad, closed source, never in this repository | Discord's Social SDK Terms | its notices, in Settings › About of the apps that include it |
| The colours of the Material themes, `internal/hct` | a port of Material Color Utilities, by Google | Apache 2.0 | [internal/hct/LICENSE.material-color-utilities](../internal/hct/LICENSE.material-color-utilities) |
| The moving cover ground, `internal/coverwash` | a port of Kawarp, by Better Lyrics, with the values of the theme Lyric Glow, by MatiuxXcd | MIT | [LICENSE.kawarp](../internal/coverwash/LICENSE.kawarp), [LICENSE.lyric-glow](../internal/coverwash/LICENSE.lyric-glow) |
| The surfaces and the player bar of the Glass layout and the Glass Dark theme, in `client/glass.go`, `client/layout.go` and `builtin/themes/glass-dark` | the values of the themes Lyric Glow, by MatiuxXcd, and Clarity, by Al Farrizi | MIT | [LICENSE.lyric-glow](../internal/coverwash/LICENSE.lyric-glow), [LICENSE.clarity](../builtin/LICENSE.clarity) |
| The readings of Chinese, built in | made from the Unihan database of Unicode, and from mozillazg's pinyin-data and phrase-pinyin-data | the Unicode License v3, and MIT | [LICENSE.unicode](../internal/romanize/LICENSE.unicode), [LICENSE.pinyin-data](../internal/romanize/LICENSE.pinyin-data), [LICENSE.phrase-pinyin-data](../internal/romanize/LICENSE.phrase-pinyin-data) |
| kagome, which reads kanji for romaji | a Go module, by ikawaha | MIT | [internal/romaji/LICENSE.kagome](../internal/romaji/LICENSE.kagome) |
| The Lyric Glow theme of the marketplace, `community/themes/lyric-glow` | an unofficial port of the theme Lyric Glow, by MatiuxXcd, and its notices | MIT | [LICENSE](../community/themes/lyric-glow/LICENSE), [NOTICE.md](../community/themes/lyric-glow/NOTICE.md) |
| The Dynamic Background theme of the marketplace, `community/themes/dynamic-background` | an unofficial port of the theme Dynamic Background, by chengggit | MIT | [LICENSE](../community/themes/dynamic-background/LICENSE) |
| The motion and the depth of the full-screen lyrics' lines, `internal/ripple` | ports of the values of the theme Sustain, and of Braccato's, by Better Lyrics and Boidushya Bhattacharya | MIT | [internal/ripple/LICENSE.sustain](../internal/ripple/LICENSE.sustain) |
| go-mp3, which decodes MP3 files | a Go module, by Hajime Hoshi and its authors | Apache 2.0 | [internal/audio/LICENSE.go-mp3](../internal/audio/LICENSE.go-mp3) |
| jfreymuth/vorbis, which decodes Vorbis files | a Go module, by Johann Freymuth | MIT | [internal/audio/LICENSE.vorbis](../internal/audio/LICENSE.vorbis) |
| go-smb2, which reads network folders over SMB | a Go module, by Hiroshi Ioka, in oiweiwei's fork, go-smb2.fork | BSD 2-Clause | [internal/smb/LICENSE.go-smb2](../internal/smb/LICENSE.go-smb2) |
| The timing of the words of lyrics as they light, `internal/wordlight` | a port of Braccato's, by Boidushya Bhattacharya and Better Lyrics | MIT | [internal/wordlight/LICENSE.braccato](../internal/wordlight/LICENSE.braccato) |
| The badges of the quality of what plays, `internal/qualityart` | icons of [Phosphor](https://github.com/phosphor-icons/core), and FLAC's name as its logo writes it, by [Qlementine Icons](https://github.com/oclero/qlementine-icons), by Olivier Cléro | MIT | [LICENSE.phosphor](../internal/qualityart/LICENSE.phosphor), [LICENSE.qlementine-icons](../internal/qualityart/LICENSE.qlementine-icons) |
| The symbol of Opus on them | the Opus project's, from its logo in libopus | libopus's BSD license | [opus/LICENSE.libopus](../opus/LICENSE.libopus) |
| The IPA dictionary, downloaded the first time you turn romaji on | kagome-dict's, made from mecab-ipadic 2.7.0-20070801 | MIT for kagome-dict, and the notice of mecab-ipadic | [LICENSE.kagome-dict](../internal/romaji/LICENSE.kagome-dict), [NOTICE.ipadic](../internal/romaji/NOTICE.ipadic) |
| Selawik, the interface's face | by Microsoft | SIL Open Font License 1.1 | [fonts/OFL.txt](../fonts/OFL.txt) |
| Quicksand, the Mochi theme's face, also on the website's Themes page, `site/static/assets/fonts` | by Andrew Paglinawan | SIL Open Font License 1.1 | [fonts/quicksand-OFL.txt](../fonts/quicksand-OFL.txt) |
| Roboto Flex, the Material themes' face, also on the website's Themes page, `site/static/assets/fonts` | by Google Fonts | SIL Open Font License 1.1 | [fonts/robotoflex-OFL.txt](../fonts/robotoflex-OFL.txt) |
| Archivo, the Walnut themes' headings, also on the website's Themes page, `site/static/assets/fonts` | by Omnibus-Type | SIL Open Font License 1.1 | [fonts/archivo-OFL.txt](../fonts/archivo-OFL.txt) |
| Inter Display, the Glass lyrics' face, also on the website's Themes page, `site/static/assets/fonts` | by Rasmus Andersson and the Inter Project Authors | SIL Open Font License 1.1 | [fonts/interdisplay-OFL.txt](../fonts/interdisplay-OFL.txt) |

The Go modules MixMusic is built with keep their own licences: MyGo and
Sobek under MIT, purego under Apache 2.0, and golang.org/x/image,
golang.org/x/text, golang.org/x/crypto and geoffgarside/ber under Go's BSD
license. [go.mod](../go.mod) lists them
all.

Copies of MixMusic must keep these notices, as the licences ask:
Settings › About › Licenses shows each of them in the app.

## What MixMusic doesn't include

- **Lyrics** come from Better Lyrics, Unison, LRCLIB, YouTube Music and
  the captions of videos on YouTube as you play, and aren't part of
  MixMusic. Unison's data is under the
  [Unison Community License](https://github.com/better-lyrics/unison/blob/main/LICENSE-DATA.md),
  which lets people, non-profits and open-source projects like MixMusic
  use it, and asks apps that show it to credit Unison. Unison asks for the
  person who submitted the lyrics too, and the lyrics panel credits both:
  "lyrics from Unison · submitted by <name>", linked to their pages on
  Unison. Better Lyrics is credited under its own lyrics too.
- **The parts of videos MixMusic skips** come from SponsorBlock as you
  play, while you turn it on, and aren't part of MixMusic. SponsorBlock's
  data is under
  [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/),
  which MixMusic credits as SponsorBlock asks, in Settings › Playback ›
  Skip parts of videos and Settings › About › Licenses: "Uses SponsorBlock
  data licensed under CC BY-NC-SA 4.0 from https://sponsor.ajay.app/".
- **yt-dlp and the JavaScript runtimes** are programs of their own, which
  MixMusic runs, under their own licences. MixMusic downloads yt-dlp from
  its releases when you install it.
- **The music on this website** is by Kevin MacLeod
  ([incompetech.com](https://incompetech.com)), under
  [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), and is not
  part of the app. [Credits](credits.md) names each song.

## Trademarks

MixMusic is not affiliated with, endorsed by or sponsored by Spotify or
Google. It plays what these services offer their users, through the
services' own interfaces; use it as their terms allow. Spotify and YouTube
Music are trademarks of their owners, and so are their icons, which
MixMusic shows only to tell which of them a song comes from.

ASIO is a registered trademark of Steinberg Media Technologies GmbH. The
ASIO Compatible logo, which these pages show beside ASIO, is Steinberg's,
used as its ASIO Usage Guidelines ask, and not under MixMusic's licences.
