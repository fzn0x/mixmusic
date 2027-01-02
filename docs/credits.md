# Credits
<!-- docs: group=project order=20 -->

MixMusic is built on open-source projects, open data and published standards. This page credits each, with what MixMusic uses it for.

The licences of the parts MixMusic includes are on [the license page](license.md),
and Settings › About › Licenses shows their texts in the app.

## The people

MixMusic is made by [fzn0x](https://github.com/fzn0x) with the people whose
code, ideas and reports shaped it. [CONTRIBUTORS.md](../CONTRIBUTORS.md)
thanks each of them by name, with the issues and pull requests they
helped with. Thank you all. Helped too? Add yourself, or someone you'd
like to thank, in a row there, in the pull request of your change or one
of its own.

## The framework and the language

- **[MyGo](https://github.com/egoist/mygo)**, the desktop framework
  MixMusic is built with. MyGo draws every window itself, in Go, without a
  web view, from the pages and the player bar to the mini player. It gives
  MixMusic its windows, menus, tray, web views, file watching and
  credential store, and its command line packages the app, with its
  installers and the signed updates it updates itself from.
- **[Go](https://go.dev)**, the language of the app, with
  [purego](https://github.com/ebitengine/purego), which calls the
  system's libraries without cgo, for the audio output and the media
  controls; [golang.org/x/image](https://pkg.go.dev/golang.org/x/image),
  which reads WebP covers and scales images; and
  [golang.org/x/text](https://pkg.go.dev/golang.org/x/text), whose Unicode
  normalization matches titles, searches lists regardless of accents and
  helps write lyrics in Latin letters.
- **[Sobek](https://github.com/grafana/sobek)**, Grafana's JavaScript
  engine in Go, a fork of goja with ES modules, which each plugin runs in.
  It builds on [goja](https://github.com/dop251/goja) by Dmitry Panov and
  [otto](https://github.com/robertkrimen/otto) by Robert Krimen.
- **[go-smb2](https://github.com/hirochachacha/go-smb2)**, by Hiroshi
  Ioka, in [oiweiwei's fork](https://github.com/oiweiwei/go-smb2.fork),
  the SMB 2 and 3 client in Go that reads the network folders of SMB, with
  [ber](https://github.com/geoffgarside/ber), which reads its sign-in's
  ASN.1, and [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto),
  whose MD4 its NTLM sign-in takes.
- The modules these depend on, listed in [go.mod](../go.mod), among them
  [go-text/typesetting](https://github.com/go-text/typesetting), which
  shapes MyGo's text, and [regexp2](https://github.com/dlclark/regexp2),
  which Sobek's regular expressions use.

## The audio

- **[libopus](https://opus-codec.org)**, by Xiph.Org and the other authors
  of the Opus codec: MixMusic's Opus decoder is a port of libopus 1.6.1's.
- **[SharpJaad](https://github.com/jimm98y/SharpJaad)**, the C# port of
  [JAAD](https://sourceforge.net/projects/jaadec/), which the AAC decoder
  derives from.
- **[Monkey's Audio](https://www.monkeysaudio.com)**, by Matthew T.
  Ashland, whose SDK the decoder of `.ape` files derives from.
- **[Chromium](https://www.chromium.org)**'s Web Audio, in Blink: the
  equalizer's filters, the compressor of volume levelling and the
  visualizer's analyser are ports of its biquad, DynamicsCompressor and
  AnalyserNode, so MixMusic sounds as its web player did.
- **[AutoEq](https://github.com/jaakkopasanen/AutoEq)**, by Jaakko
  Pasanen and its contributors, under the MIT license: the profiles that
  [Headphones](playing-music.md#headphones) corrects the sound of a model
  with, each made from the measurements of the source it names, which
  the list and the setting credit. MixMusic ships none of them: it downloads AutoEq's list
  and the profiles you pick from GitHub. Its files are in the format of
  **[Equalizer APO](https://sourceforge.net/projects/equalizerapo/)**,
  whose ParametricEQ.txt MixMusic reads as it does.
- **Robert Bristow-Johnson's Audio EQ Cookbook**, whose shelves of a Q
  and low-pass and high-pass filters play the corrections of headphones.
- **[go-mp3](https://github.com/hajimehoshi/go-mp3)**, by Hajime Hoshi
  and its authors, a port of PDMP3, which decodes the MP3 files on your
  computer, and **[jfreymuth/vorbis](https://github.com/jfreymuth/vorbis)**,
  by Johann Freymuth, which decodes their Vorbis.
- **[Xiph.Org](https://xiph.org)**, whose FLAC (RFC 9639) and Ogg
  (RFC 3533) MixMusic's `flac` and `ogg` read, as their specifications
  have them.
- **[FFmpeg](https://ffmpeg.org)**, which the tests of the decoders and of
  the resampler compare with.
- **Jean-Marc Jot and Antoine Chaigne**, whose feedback delay network
  plays the rooms of the reverb, its input smeared by the all-pass
  filters of **Manfred Schroeder**, at the delays **Jon Dattorro** gave
  those of his plate reverb.
- **W. Verhelst and M. Roelands**, whose WSOLA, the waveform-similarity
  overlap-add of their paper at ICASSP 1993, plays tracks faster or
  slower at their own pitch.

## The streams

- **[yt-dlp](https://github.com/yt-dlp/yt-dlp)**, which finds the audio of
  the tracks MixMusic can't find itself, and the 5.1 surround mixes, and
  reads a browser's YouTube sign-in.
- **[SponsorBlock](https://sponsor.ajay.app)**, the open, crowdsourced
  database of the parts of YouTube videos, by Ajay Ramachandran and its
  contributors, whose sponsor reads, intros, parts without music and
  highlights MixMusic skips and marks while
  [Skip the parts SponsorBlock marks](playing-music.md#skipping-parts-of-videos)
  is on. Its data is under
  [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/):
  "Uses SponsorBlock data licensed under CC BY-NC-SA 4.0 from
  https://sponsor.ajay.app/", as Settings › Playback › Skip parts of
  videos and Settings › About › Licenses say.
- **[Return YouTube Dislike](https://returnyoutubedislike.com/)**, the
  service that estimates how many dislikes a YouTube video has, which
  Track info shows, credited there, while
  [Show dislike estimates](playing-music.md#track-info) is on. MixMusic
  sends it only the video's ID, within the limits of its
  [usage rights](https://returnyoutubedislike.com/docs/usage-rights).
- **[MusicBrainz](https://musicbrainz.org)** and
  **[ListenBrainz](https://listenbrainz.org)**, the open music databases
  of the MetaBrainz Foundation, which find artists and recordings like the
  ones you play while
  [Find new music through ListenBrainz](playing-music.md#autoplay-and-radios)
  is on. MixMusic sends them only the names and genres of the 2 artists you
  play most, within MusicBrainz's
  [rate limiting](https://musicbrainz.org/doc/MusicBrainz_API/Rate_Limiting).
- **[Deno](https://deno.com)**, **[Node.js](https://nodejs.org)**,
  **[Bun](https://bun.sh)** and **[QuickJS](https://bellard.org/quickjs/)**,
  the JavaScript runtimes yt-dlp solves YouTube's challenges with.

## Lyrics and their Latin letters

- **[Better Lyrics](https://betterlyrics.org)**, whose service keeps
  lyrics timed word by word, which MixMusic asks first. The lyrics panel
  credits it under each of its lyrics: "lyrics from Better Lyrics", linked
  to its site.
- **[Unison](https://unison.betterlyrics.org)**, the open, crowdsourced
  database of lyrics, most of them timed word by word. Its data is under
  the [Unison Community License](https://github.com/better-lyrics/unison/blob/main/LICENSE-DATA.md),
  which lets a person, a non-profit or an open-source project use it, as
  MixMusic does, and asks for "Lyrics from Unison
  (https://unison.betterlyrics.org)" wherever the lyrics show. As Unison
  asks, the lyrics panel credits it and the person who submitted them under each of
  its lyrics: "lyrics from Unison · submitted by <name>", with Unison
  linked to the song's page there and the name to theirs. Unison also
  translates lyrics, and
  romanizes Arabic, while you turn those on.
- **[LRCLIB](https://lrclib.net)**, the open database of synced lyrics,
  which MixMusic asks when Unison has none, and whose words timed one by
  one light as they are sung.
- **[kagome](https://github.com/ikawaha/kagome)**, by ikawaha, the
  Japanese morphological analyser that reads the kanji of lyrics for
  their romaji, with the IPA dictionary of
  [kagome-dict](https://github.com/ikawaha/kagome-dict), made from
  mecab-ipadic 2.7.0-20070801 of the Nara Institute of Science and
  Technology, much of it from ICOT's free software. MixMusic downloads the
  dictionary the first time you turn romaji on.
- **The [Unihan database](https://www.unicode.org/charts/unihan.html)** of
  the Unicode Consortium, and mozillazg's
  [pinyin-data](https://github.com/mozillazg/pinyin-data) and
  [phrase-pinyin-data](https://github.com/mozillazg/phrase-pinyin-data),
  from which MixMusic makes the readings of Chinese it builds in.
- **The romanization standards** MixMusic writes lyrics in Latin letters
  by, on your computer:
  - Japanese: Hepburn romaji;
  - Korean: the Revised Romanization of Korean (2000);
  - Chinese: Hanyu Pinyin, with tone marks;
  - Cyrillic: BGN/PCGN for Russian, Kazakh and Kyrgyz, Ukraine's national
    system of 2010, Belarus's of 2007, Bulgaria's Streamlined System,
    Gaj's Latin alphabet for Serbian, Macedonia's official system of 2008,
    and MNS 5217:2012 for Mongolian;
  - Greek: ELOT 743, as the UN adopted it;
  - Armenian: BGN/PCGN (1981); Georgian: its national system of 2002;
  - the Brahmic scripts of India and Sri Lanka: Hunterian, India's
    national system;
  - Thai: the Royal Thai General System;
  - Lao: BGN/PCGN (1966); Khmer: the UN's system of 1972; Burmese:
    BGN/PCGN (1970);
  - Tibetan: Extended Wylie;
  - Hebrew: the rules of the Academy of the Hebrew Language (2006);
    Arabic, Persian and Urdu: the plain form of ALA-LC's;
  - Amharic: BGN/PCGN (1967).
- **[Sustain](https://github.com/better-lyrics/theme-sustain)**, a theme
  by Better Lyrics, whose springs, fade and blur the lines of the
  full-screen lyrics have, around the line sung, at the height and with
  the size of the others in their Braccato.

## The look

- **The typefaces of the windows**, under the SIL Open Font License:
  - [Selawik](https://github.com/microsoft/Selawik), by Microsoft, the
    interface's face;
  - [Quicksand](https://github.com/andrew-paglinawan/QuicksandFamily), by
    Andrew Paglinawan, the Mochi theme's;
  - [Roboto Flex](https://github.com/googlefonts/roboto-flex), the
    Material themes';
  - [Archivo](https://github.com/Omnibus-Type/Archivo), by Omnibus-Type,
    the Walnut themes' headings, in its semi-condensed extra bold;
  - [Inter](https://github.com/rsms/inter), by Rasmus Andersson, the
    full-screen lyrics' in the Glass style, in its bold for large text.
- **[Simple Icons](https://simpleicons.org)**, whose drawings of the icons
  of Spotify and YouTube Music mark where a song comes from.
- **[Braccato](https://github.com/better-lyrics/braccato)**, by Boidushya
  Bhattacharya and Better Lyrics, whose timing the words of lyrics light by
  as they are sung.
- **[Material Color Utilities](https://github.com/material-foundation/material-color-utilities)**,
  by Google, whose HCT colour science the Material themes' colours are a
  port of.
- **[Phosphor](https://phosphoricons.com)** and
  **[Qlementine Icons](https://github.com/oclero/qlementine-icons)**, by
  Olivier Cléro, whose icons are on the badges of the quality of what plays,
  with the symbol of [Opus](https://opus-codec.org)'s logo.
- **[Kawarp](https://github.com/better-lyrics/kawarp)**, by Better Lyrics,
  which the moving cover ground is a port of, with the blur and the colour
  of the theme
  [Lyric Glow](https://github.com/better-lyrics/themes), by MatiuxXcd.
- **The Glass layout and the Glass Dark theme** are after two themes: the
  shapes, the theme's surfaces and hairlines and the top bar's blur are Lyric
  Glow's, whose first layout came from
  [Lucid](https://github.com/drago-oo/lucid-theme), by drago-oo, and the
  player bar's shadow is
  [Clarity](https://github.com/alfzcore/Clarity-Theme)'s, by Al Farrizi.
- **The marketplace's Lyric Glow and Dynamic Background themes** are
  unofficial ports, each with its licence in its folder, of
  [Lyric Glow](https://github.com/LMatiuxXcd/lyric-glow), by MatiuxXcd, and
  [Dynamic Background](https://github.com/chengggit/YouTube-Music-Dynamic-Theme),
  by chengggit: the look of their full-screen lyrics, their moving ground and
  their colours.
- **[pywal](https://github.com/dylanaraps/pywal)** and
  **[matugen](https://github.com/InioX/matugen)**, whose colour files
  MixMusic follows.

## Standards MixMusic is written from

- Opus: RFC 6716, with RFC 8251, and the OpusHead of RFC 7845.
- AAC: ISO/IEC 14496-3, and the ADTS of ISO/IEC 13818-7.
- AC-3 and E-AC-3: ATSC A/52, and its Annex E.
- WebM: Matroska's EBML. MP4: ISO/IEC 14496-12.
- Live streams: HLS, RFC 8216.
- Loudness: ITU-R BS.1770-4, which YouTube measures with and MixMusic
  measures files by, its true peak by its Annex 2, EBU R128 and the test
  signals of EBU Tech 3341, ReplayGain 2.0's tags, and the R128 tags of
  RFC 7845. The K-weighting at any sample rate comes from the analog
  filters libebur128 (MIT) works BS.1770's out of.
- Casting: multicast DNS, RFC 6762, and the Cast v2 protocol, from its
  public descriptions.
- DLNA and UPnP renderers: SSDP and the UPnP Device Architecture, the
  AVTransport, RenderingControl and ConnectionManager services and the
  DIDL-Lite of the UPnP AV specifications, and DLNA's HTTP headers.
- FCast receivers: the [FCast protocol](https://docs.fcast.org), versions 3
  and 4. FCast is a registered trademark of FUTO: MixMusic implements the
  protocol on its own, and isn't affiliated with FUTO.

## Building and publishing

- **[Nix](https://nixos.org)**, which pins the tools releases are built
  with, and builds MixMusic for Linux from source.
- **[GoReleaser](https://goreleaser.com)**, which publishes the releases,
  and its [nFPM](https://nfpm.goreleaser.com), which makes the RPM
  packages.
- **[Bun](https://bun.sh)**, which runs the build, and
  **[TypeScript](https://www.typescriptlang.org)**, which compiles the
  plugins and checks the plugin SDK's types.
- **[NSIS](https://nsis.sourceforge.io)**, which makes the Windows
  installers, and [appimagetool](https://github.com/AppImage/appimagetool),
  the AppImages.
- **[Flatpak](https://flatpak.org)** and flatpak-builder, with
  [Flathub](https://flathub.org)'s GNOME runtime and its shared modules,
  which make the Flatpak.
- **[Zola](https://www.getzola.org)**, which builds this website.

## The music on this website

The songs of the website's player and of the README's walkthrough are by
**[Kevin MacLeod](https://incompetech.com)**, licensed under
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/):
"Local Forecast - Elevator", "Carefree", "Wallpaper", "Inspired",
"Fluffing a Duck" and "Monkeys Spinning Monkeys", converted to AAC for the
website. They are
royalty-free, because we can't use copyrighted songs on our website or in
our README. None of them is part of the app.
