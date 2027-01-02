<p align="center"><a href="README.md">English</a> · <a href="README.hi.md">हिन्दी</a> · <a href="README.zh-CN.md">简体中文</a> · <strong>Bahasa Indonesia</strong> · <a href="README.ur.md">اردو</a> · <a href="README.ha.md">Hausa</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.bn.md">বাংলা</a> · <a href="README.ru.md">Русский</a> · <a href="README.am.md">አማርኛ</a></p>

<p align="center">
  <img src="brand/icon.png" width="112" height="112" alt="Ikon MixMusic: dua cincin merah muda dan tombol putar di atas latar hitam" />
</p>

<h1 align="center">MixMusic</h1>

<p align="center"><strong>Satu pemutar untuk YouTube Music dan Spotify.</strong></p>

<p align="center">Klien YouTube Music dan Spotify untuk macOS, Windows, Linux, Android, iPhone, dan iPad. YouTube Music bisa dipakai tanpa akun. Satu pencarian, satu antrean, playlist campuran, lirik tersinkron, podcast, file musik Anda sendiri, casting, tema, dan plugin.</p>

<p align="center"><sub>Ini terjemahan dari <a href="README.md">README berbahasa Inggris</a>. Jika ada perbedaan, yang terbaru adalah versi bahasa Inggris.</sub></p>

<p align="center">
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml/badge.svg" alt="Situs web" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases/latest"><img src="https://img.shields.io/github/v/release/fzn0x/mixmusic" alt="Rilis terbaru" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases"><img src="https://img.shields.io/github/downloads/fzn0x/mixmusic/total" alt="Unduhan" /></a>
  <a href="https://pkg.go.dev/github.com/fzn0x/mixmusic"><img src="https://pkg.go.dev/badge/github.com/fzn0x/mixmusic.svg" alt="Referensi Go" /></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/fzn0x/mixmusic" alt="Versi Go" /></a>
  <a href="https://awesomemygo.dev/apps/mixmusic"><img src="https://awesomemygo.dev/badge.svg" height="20" alt="Terdaftar di Awesome MyGo" /></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20iOS-lightgrey" alt="macOS, Windows, Linux, Android, iPhone, dan iPad" />
  <a href="#lisensi"><img src="https://img.shields.io/badge/license-MIT%20or%20GPL--3.0-blue" alt="MIT atau GPL-3.0" /></a>
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/313095?utm_source=trendshift-badge&amp;utm_medium=badge&amp;utm_campaign=badge-trendshift-313095" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/trendshift/repositories/313095/daily?language=Go" alt="fzn0x%2Fmixmusic | Trendshift" width="250" height="55"/></a>
  <a href="https://mixmusic.functionx.dev/make-a-theme/"><img src="docs/make-a-theme-badge.svg" alt="Buat tema untuk MixMusic di browser Anda" width="250" height="55"/></a>
</p>

<p align="center">
  <a href="https://mixmusic.functionx.dev/">Situs web</a> ·
  <a href="https://github.com/fzn0x/mixmusic/releases/latest">Unduh</a> ·
  <a href="https://mixmusic.functionx.dev/docs/">Dokumentasi</a> ·
  <a href="docs/features.md">Semua fitur</a> ·
  <a href="CHANGELOG.md">Catatan perubahan</a>
</p>

<p align="center">
  <img src="docs/banner.webp" alt="MixMusic di Android dan desktop yang menampilkan Beranda Android berdampingan dengan Sedang Diputar desktop, dengan lirik tersinkron kata demi kata, romaji, terjemahan bahasa Inggris, spektrum langsung, antrean Berikutnya, dan bilah progres bergelombang dalam tata letak Glass." />
</p>

<p align="center"><sub>Beranda Android berdampingan dengan Sedang Diputar desktop, dengan lirik kata demi kata, romaji, terjemahan, dan bilah progres bergelombang (profil demo).</sub></p>

## Daftar isi

- [Mengapa MixMusic](#mengapa-mixmusic)
- [Perbandingan](#perbandingan)
- [Sekilas tampilan](#sekilas-tampilan)
- [Pemasangan](#pemasangan)
- [Komunitas](#komunitas)
  - [Membuat tema](#membuat-tema)
  - [Membuat plugin](#membuat-plugin)
  - [Bagikan](#bagikan)
- [Aksesibilitas](#aksesibilitas)
- [Kredit](#kredit)
- [Berkontribusi](#berkontribusi)
- [Lisensi](#lisensi)
- [Riwayat Bintang](#riwayat-bintang)
- [Kontributor](#kontributor)

## Mengapa MixMusic

Jika musik Anda terbagi antara YouTube Music dan Spotify, biasanya Anda perlu dua aplikasi, dengan dua pencarian, dua antrean, dan dua pustaka. MixMusic menyatukan kedua layanan itu dalam satu pemutar native, bersama file lokal, server self-hosted, dan radio Anda.

| Fitur | MixMusic | YouTube Music | Spotify Desktop |
|---|---|---|---|
| Layanan & antrean terpadu | YouTube Music, Spotify, file lokal, Navidrome/Jellyfin, dan radio dalam satu antrean | Hanya YouTube Music | Hanya Spotify + file lokal |
| Perlu akun | Tidak untuk YouTube Music; opsional untuk Spotify & pustaka | Tidak untuk pemutaran web dasar; akun Google untuk pustaka/mix (iklan di Free) | Ya (Free dengan iklan; Premium untuk lossless dan offline) |
| Memori & arsitektur | UI GPU native Go/MyGo; terukur 84 MB* | PWA browser/Chromium; terukur 399 MB* | Aplikasi desktop Chromium/CEF; terukur 578 MB* |
| Lirik tersinkron & terjemahan | Ya: kata demi kata, 9+ sumber, terjemahan 47 bahasa, romaji/romanisasi | Lirik tersinkron; terjemahan bertahap secara selektif (Premium) | Lirik tersinkron; terjemahan resmi hanya di ponsel |
| Equalizer & suara | EQ 10-band (23 preset), 8.800+ AutoEq, DSP, mode Exclusive, ASIO Windows, spektrogram | Tidak ada EQ bawaan di desktop/PWA | EQ bawaan di desktop (hanya pemutaran lokal, bukan Connect) |
| Tata letak / tema / plugin | 5 tata letak, 15 tema bawaan, tema komunitas & plugin JS | Tidak ada | Tidak ada |
| Bahasa & RTL | 67 (EN + 66; 65 terjemahan mesin); 4 RTL (AR/HE/FA/UR) | Puluhan lewat akun Google; RTL penuh | Puluhan; mendukung RTL |
| Casting & Dengarkan bersama | Cast (Chromecast/DLNA/FCast) + Dengarkan bersama teman P2P | Google Cast native; tidak ada fitur Dengarkan bersama native | Spotify Connect + Jam (dimulai dari ponsel, desktop bergabung) |
| Privasi & telemetri | Tidak ada akun, server, analitik, atau telemetri sendiri | Pelacakan akun Google & iklan di Free | Telemetri akun, analitik mendengarkan, iklan di Free |
| Platform | macOS, Windows, Linux, Android, Android TV, iOS/iPadOS | Web/PWA (desktop/ChromeOS), aplikasi ponsel & TV | Windows, macOS, Linux, aplikasi ponsel & TV |
| Lisensi | MIT atau GPL-3.0 (build Windows: GPL-3.0 karena ASIO) | Proprietary | Proprietary |

\*Tolok ukur memori (2026-11-12, Windows 11 Pro 32 GB): rata-rata private working set di semua proses selama 3 menit terakhir dari pemutaran bisu selama 10 menit lagu "Local Forecast - Elevator" karya Kevin MacLeod: MixMusic 0.5.10 (84 MB, 1 proses, tanpa masuk), Chrome 147 yang memutar YouTube Music (399 MB, 10 proses, tanpa masuk, satu tab), dan Spotify 1.3.9 (578 MB, 7 proses, sudah masuk dengan volume 0, karena Spotify mewajibkan login untuk memutar).

## Perbandingan

[docs/features.md](docs/features.md) mencantumkan setiap fitur per bagian, beserta versi saat fitur itu hadir.

| Fitur | MixMusic | Spotube | Pear Desktop | Feishin | Nuclear |
|---|---|---|---|---|---|
| Arsitektur / tumpukan UI | Go + UI GPU native MyGo + decoder pure-Go | Kotlin / Compose Multiplatform + Rust + GraalVM + vlcj | Electron 45 + SolidJS (pembungkus web YT Music) | Electron 43 + React 19 (MPV/Web) + Web/Docker | Tauri (Rust + React) |
| Sumber musik | YouTube Music, Spotify, lokal, Navidrome/Jellyfin, radio | Khusus plugin (bawa plugin metadata/audio sendiri) | Hanya YouTube Music | Khusus self-hosted (Navidrome, Jellyfin, OpenSubsonic) | Khusus plugin (bawa plugin metadata/audio sendiri) |
| Pencarian terpadu & antrean campuran | Ya (YT Music + Spotify + lokal + server) | Lewat plugin; antrean campuran di pemutar | Tidak (hanya YT Music) | Tidak (satu server aktif) | Lewat plugin; satu penyedia metadata aktif |
| Pemutaran tanpa akun | Ya (YouTube Music bawaan) | Ya (bergantung pada plugin terpasang) | Ya (sama seperti web YT Music) | Tidak (perlu login server self-hosted) | Ya (bergantung pada plugin terpasang) |
| Lirik tersinkron kata demi kata & romaji/terjemahan | Ya: kata demi kata, 9+ sumber, romaji/romanisasi di perangkat, terjemahan 47 bahasa | Lirik tersinkron lewat LRCLIB/plugin (sinkron kata belum terkonfirmasi) | Plugin: sinkron baris (LRCLIB/Genius/Megalobiz/YTMusic) + romanisasi | Tersinkron/biasa (LRCLIB/Genius/NetEase/dll.) + furigana/romaji Kuroshiro | Berbasis plugin: kata demi kata, furigana/pinyin, romanisasi & terjemahan |
| EQ / AutoEq / spektrogram | 10-band (23 preset), 8.800+ AutoEq, spektrogram, Exclusive, ASIO | EQ 10-band + preset, crossfade, normalisasi kenyaringan (v6.2.0); tanpa AutoEq/spektrogram | Plugin: Web Audio EQ (preset `bass-booster`); tanpa AutoEq/spektrogram | EQ 12-band (MPV/WebAudio); tanpa AutoEq/spektrogram | Plugin Web Audio EQ; tanpa AutoEq/spektrogram |
| Tata letak / tema / plugin | 5 tata letak, 15 tema bawaan, tema marketplace & plugin JS | 2 tema bawaan (Millennium, Modern) + paket tema/ikon ZIP + plugin JS Zipline | Tema CSS kustom + sakelar plugin bawaan (SponsorBlock, pengunduh, dll.) | Tema bawaan + JSON kustom (hanya desktop); tanpa toko plugin | Tema dasar + JSON + toko Tema & Plugin |
| Casting / Dengarkan bersama / MCP | Cast (Chromecast/DLNA/FCast), Dengarkan bersama teman, remote, stdio MCP | Ruang sinkron Jam + pemilih keluaran; tanpa Cast/MCP | `music-together` (PeerJS) + HTTP `api-server`; tanpa Cast/MCP | Casting DLNA + remote web; tanpa Dengarkan bersama/MCP | Remote ponsel LAN Nuclear Jam + HTTP MCP + server MPD; tanpa Cast |
| File musik lokal | Ya (folder, pantau otomatis, edit tag, 9 format termasuk ALAC/AIFF) | Ya (penjelajah file lokal + playlist/album/artis lokal) | Tidak | Tidak (hanya file di server) | Pemindai lokal bawaan belum terkonfirmasi |
| Platform termasuk Android TV | macOS, Win (x64/Arm), Linux, Android, Android TV, iOS | Win x64, macOS (Arm/Intel), Linux, Android, iOS IPA (tanpa manifes Android TV) | Win, macOS, Linux (tanpa ponsel/TV) | Win, macOS, Linux, Web/Docker (tanpa ponsel/TV) | Win, macOS, Linux (tanpa ponsel/TV) |
| Lisensi | MIT atau GPL-3.0 (build Windows: GPL-3.0) | AGPL-3.0-or-later | MIT | GPL-3.0 | AGPL-3.0 |

## Sekilas tampilan

<p align="center">
  <img src="docs/look-glass.webp" alt="Dua jendela MixMusic dalam tata letak Glass: Beranda dengan deretan mix dan lagu baru, serta komentar lagu di panel sampingnya; dan lirik layar penuh yang menyala kata demi kata di atas warna sampul lagu yang bergerak, dengan pemutar dan lencana kualitas suara di bawah sampulnya." />
</p>

<p align="center"><sub>Tata letak Glass: Beranda dengan komentar lagu di sampingnya, dan lirik layar penuh di atas sampul yang bergerak.</sub></p>

<p align="center">
  <img src="docs/look-listen.webp" alt="Tampilan dekat MixMusic: lirik tersinkron yang menyala kata demi kata, dengan romaji dan terjemahan bahasa Inggris di bawah setiap baris beserta kontrolnya; antrean Berikutnya; kontrol Sedang Diputar dengan bilah progres bergelombang; dan tombol bilah pemutar untuk lirik, antrean, komentar, kecepatan, pengatur waktu tidur, volume, dan pemutar mini." />
</p>

<p align="center"><sub>Lirik yang menyala kata demi kata dengan romaji dan terjemahan, antrean milik Anda sendiri, dan tombol-tombol pemutar.</sub></p>

<p align="center">
  <img src="docs/look-sound.webp" alt="Tampilan dekat MixMusic: Equalizer 10-band dengan preset, Auto headroom dan profil headphone AutoEq; mode suara Slowed + reverb, Nightcore, dan 8D; pemutar mini yang selalu di atas; dan tujuh gaya lirik." />
</p>

<p align="center"><sub>Equalizer 10-band dengan AutoEq, mode suara, pemutar mini, dan tujuh gaya lirik.</sub></p>

<p align="center">
  <img src="docs/look-yours.webp" alt="Tampilan dekat MixMusic: 15 tema bawaan; saran pencarian saat Anda mengetik; dan palet perintah, dengan setiap aksi beserta pintasannya." />
</p>

<p align="center"><sub>15 tema bawaan, pencarian saat mengetik, dan palet perintah.</sub></p>

## Pemasangan

Unduh file untuk sistem Anda dari [rilis terbaru](https://github.com/fzn0x/mixmusic/releases/latest). [Getting started](docs/getting-started.md) (dalam bahasa Inggris) menjelaskan file mana yang dipilih. [Situs webnya](https://mixmusic.functionx.dev/id/#download) punya tombol yang mengunduh file untuk macOS, Windows, Linux, dan Android. Di Android, `mixmusic-<version>-android.apk` berfungsi di semua ponsel.

MixMusic membutuhkan macOS 13 atau lebih baru, dan di Linux GTK 4.14 dengan WebKitGTK 6.0: Ubuntu 24.04, Debian 13, dan Fedora 40 atau lebih baru, bukan Ubuntu 22.04, Debian 12, atau Linux Mint 21. Flatpak membawa pustakanya sendiri.

Pengelola paket juga bisa memasangnya dan menjaganya tetap terbaru:

- **macOS**, Apple silicon atau Intel, dengan [Homebrew](https://brew.sh):

  ```sh
  brew install --cask fzn0x/tap/mixmusic
  ```

- **Linux**, x86_64 atau arm64, dengan [Nix](https://nixos.org) yang flakes-nya aktif. Nix membangun MixMusic dari kode sumber terbaru di main, yang lebih baru dari rilis terbaru, dan `nix profile upgrade` mengikuti main. `nix run github:fzn0x/mixmusic` menjalankannya tanpa memasangnya.

  ```sh
  nix profile install github:fzn0x/mixmusic
  ```

- **Android**, dengan [Obtainium](https://github.com/ImranR98/Obtainium), yang memasang APK dari rilis beserta pembaruannya. Di ponsel Anda, ketuk lencana ini:

  <a href="https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%22app.mixmusic%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2Ffzn0x%2Fmixmusic%22%2C%22author%22%3A%22fzn0x%22%2C%22name%22%3A%22MixMusic%22%2C%22additionalSettings%22%3A%22%7B%5C%22includePrereleases%5C%22%3Afalse%2C%5C%22apkFilterRegEx%5C%22%3A%5C%22-android-%28arm64-v8a%7Carmeabi-v7a%7Cx86_64%29%5C%5C%5C%5C.apk%24%5C%22%2C%5C%22autoApkFilterByArch%5C%22%3Atrue%7D%22%7D"><img src="docs/obtainium.png" width="161" height="48" alt="Get it on Obtainium" /></a>

  Atau pilih **Add app**, isi App source URL dengan `https://github.com/fzn0x/mixmusic`, lalu isi **Filter links by regex** dengan baris di bawah. Obtainium lalu memilih APK untuk chip ponsel Anda dan melewatkan APK untuk TV.

  ```text
  -android-(arm64-v8a|armeabi-v7a|x86_64)\.apk$
  ```

- **Android**, dengan [F-Droid](https://f-droid.org), atau aplikasi lain yang membaca repositorinya. Di F-Droid, buka Pengaturan › Repositori, tambahkan repositori milik MixMusic sendiri dengan alamat di bawah, lalu cari MixMusic. Setelah itu F-Droid menawarkan setiap rilis. [Panduan memulai](docs/getting-started.md#install) (dalam bahasa Inggris) punya kode untuk dipindai.

  ```text
  https://mixmusic.functionx.dev/fdroid/repo?fingerprint=3D6FE8C1C678DEA97A8967DFFC47359D90D133B56DF4D212D060072A1D7083A8
  ```

## Komunitas

Siapa pun bisa memasang tema dan plugin komunitas dari marketplace (ikon
toko di sidebar), dan Anda juga bisa menambahkan karya Anda sendiri.

### Tema

- **[Tema](https://mixmusic.functionx.dev/themes/)**: setiap tema bawaan dan komunitas, digambar dengan tampilannya sendiri, dengan satu halaman untuk masing-masing.
- **[Membuat tema](https://mixmusic.functionx.dev/make-a-theme/)**: mulai dari tema mana pun, ubah warna dan fontnya di browser, lihat kontrasnya diperiksa selagi Anda mengubahnya, lalu unduh.

### Membuat tema

Tema adalah file `theme.json` yang mengatur warna, font, dan bentuk sudut,
yang tampil dalam tata letak pilihan pengguna.
[docs/themes.md](docs/themes.md) mencantumkan setiap token dan memberi
contoh tema yang lengkap. Untuk mencoba tema Anda, letakkan foldernya di
folder tema (Settings › Appearance › open themes folder, atau Pengaturan ›
Tampilan › buka folder tema), lalu pilih tema itu di Settings › Appearance.

### Membuat plugin

Plugin adalah modul kecil, ditulis dalam TypeScript atau JavaScript, yang
menambahkan halaman, perintah, aksi lagu, dan widget.
[docs/plugins.md](docs/plugins.md) mendokumentasikan API-nya, beserta
[definisi tipenya](sdk/index.d.ts) untuk editor Anda. Plugin komunitas
[sleep timer](community/plugins/sleep-timer) dan
[spectrum](community/plugins/spectrum) adalah contoh yang benar-benar
berfungsi.

### Bagikan

1. Fork repositori ini.
2. Tambahkan satu folder: `community/themes/<id>/` dengan `theme.json` untuk
   tema, atau `community/plugins/<id>/` dengan `plugin.json` dan `index.ts`
   untuk plugin.
3. Jalankan `bun install`, `bun run build:plugins`,
   `go run ./tools/registry`, dan `go run ./tools/registry -check`.
4. Buka pull request, beserta tangkapan layar.

Setelah digabungkan, CI akan menerbitkannya ke
[branch registry](https://github.com/fzn0x/mixmusic/tree/registry), dan
karya Anda akan muncul di marketplace semua orang. Detailnya ada di
[community/README.md](community/README.md).

## Aksesibilitas

MixMusic ditujukan untuk memenuhi WCAG 2.2 AA. Setiap kontrol punya nama untuk
pembaca layar dan bisa dicapai dengan papan ketik, jendelanya bisa diperbesar
sampai 200%, dan animasi berhenti selama sistem Anda meminta gerakan
yang lebih sedikit. MixMusic belum sepenuhnya sampai ke sana:
[Aksesibilitas](docs/accessibility.md) menjelaskan apa yang sudah berfungsi, apa yang belum, dan
cara memulai dengan mendengarkan. Kalau ada yang menghalangi Anda memakai
MixMusic, [beri tahu kami](https://github.com/fzn0x/mixmusic/issues/new?template=accessibility.yml).

## Kredit

MixMusic dibangun di atas proyek-proyek berikut:

- **[MyGo](https://github.com/egoist/mygo)**, framework desktop yang dipakai
  untuk membangun MixMusic. MixMusic memakai UI native MyGo: MyGo menggambar
  sendiri setiap jendela, dengan Go, tanpa webview, mulai dari halaman dan
  bilah pemutar hingga pemutar mini. CLI MyGo mengemas aplikasi ini,
  lengkap dengan installer dan pembaruan bertanda tangan yang dipakai
  aplikasi untuk memperbarui dirinya.
- **[Go](https://go.dev)**, bahasa pemrograman aplikasi ini, bersama
  [purego](https://github.com/ebitengine/purego), yang memanggil library
  sistem tanpa cgo, serta [golang.org/x/image](https://pkg.go.dev/golang.org/x/image)
  dan [golang.org/x/text](https://pkg.go.dev/golang.org/x/text).
- **[Sobek](https://github.com/grafana/sobek)**, mesin JavaScript tempat
  setiap plugin berjalan.
- **[Nix](https://nixos.org)**, yang mengunci versi alat-alat untuk
  membangun rilis, dan membangun MixMusic untuk Linux dari kode sumber.
- **[GoReleaser](https://goreleaser.com)**, yang menerbitkan rilis, dan
  [nFPM](https://nfpm.goreleaser.com) miliknya, yang membuat paket RPM.
- **[Bun](https://bun.sh)**, yang menjalankan proses build, dan
  **[TypeScript](https://www.typescriptlang.org)**, yang mengompilasi plugin
  dan memeriksa tipe pada SDK plugin.
- **[Zola](https://www.getzola.org)**, yang membangun situs web.
- **[NSIS](https://nsis.sourceforge.io)**, yang membuat installer Windows,
  dan [appimagetool](https://github.com/AppImage/appimagetool), yang membuat
  AppImage.
- **[yt-dlp](https://github.com/yt-dlp/yt-dlp)**, yang menemukan audio
  lagu-lagu yang tidak bisa ditemukan MixMusic sendiri.
- **[SponsorBlock](https://sponsor.ajay.app)**, database terbuka hasil
  urunan banyak orang tentang bagian-bagian video YouTube, oleh Ajay
  Ramachandran dan para kontributornya, yang bagian-bagiannya dilewati
  MixMusic saat Anda memintanya. Uses SponsorBlock data licensed under
  [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/)
  from https://sponsor.ajay.app/.
- **[Better Lyrics](https://betterlyrics.org)**, layanan yang menyimpan lirik dengan waktu per kata.
- **[Unison](https://unison.betterlyrics.org)**, database lirik terbuka
  hasil urunan banyak orang, di bawah Unison Community License, dan
  **[LRCLIB](https://lrclib.net)**, database terbuka berisi lirik
  tersinkron.
- **[kagome](https://github.com/ikawaha/kagome)**, penganalisis morfologi
  bahasa Jepang yang membaca kanji pada lirik untuk menghasilkan romajinya,
  dengan kamus IPA dari
  [kagome-dict](https://github.com/ikawaha/kagome-dict), yang dibuat dari
  mecab-ipadic, dan diunduh MixMusic saat pertama kali romaji dinyalakan.
- **[libopus](https://opus-codec.org)**, karena decoder Opus MixMusic adalah
  port dari decodernya, dan **[SharpJaad](https://github.com/jimm98y/SharpJaad)**,
  port C# dari [JAAD](https://sourceforge.net/projects/jaadec/) yang
  menjadi dasar decoder AAC.
- **[Chromium](https://www.chromium.org)**, yaitu Web Audio-nya, yang biquad,
  DynamicsCompressor, dan AnalyserNode-nya menjadi sumber port untuk filter
  equalizer, perataan volume, dan visualizer.
- **[AutoEq](https://github.com/jaakkopasanen/AutoEq)**, oleh Jaakko Pasanen
  dan para kontributornya, yang profilnya mengoreksi suara headphone, dalam
  format [Equalizer APO](https://sourceforge.net/projects/equalizerapo/).
- **[go-mp3](https://github.com/hajimehoshi/go-mp3)** dan
  **[jfreymuth/vorbis](https://github.com/jfreymuth/vorbis)**, yang
  mendekode file MP3 dan Vorbis di komputer Anda, serta
  **[Xiph.Org](https://xiph.org)**, yang FLAC dan Ogg-nya dibaca oleh `flac`
  dan `ogg`.
- **[FFmpeg](https://ffmpeg.org)**, yang menjadi pembanding dalam pengujian
  decoder.
- **[Selawik](https://github.com/microsoft/Selawik)**,
  **[Quicksand](https://github.com/andrew-paglinawan/QuicksandFamily)**,
  **[Roboto Flex](https://github.com/googlefonts/roboto-flex)**,
  **[Archivo](https://github.com/Omnibus-Type/Archivo)**, dan
  **[Inter](https://github.com/rsms/inter)**, jenis huruf yang
  dipakai di jendela aplikasi.
- **[Material Color Utilities](https://github.com/material-foundation/material-color-utilities)**,
  yang ilmu warna HCT-nya diportkan menjadi warna-warna tema Material.
- **[FCast](https://docs.fcast.org)**, protokol terbuka yang dipakai MixMusic
  untuk memutar lagu di penerima FCast. MixMusic adalah implementasi
  independennya, dan tidak berafiliasi dengan FUTO; FCast adalah merek dagang
  terdaftar milik FUTO.
- **[Kevin MacLeod](https://incompetech.com)**, yang musiknya, di bawah
  lisensi [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/),
  diputar di situs web.

[Kredit](docs/credits.md) menyebut setiap proyek, makalah, dan standar yang
menjadi dasar MixMusic.

## Berkontribusi

Perbaikan, fitur, tema, plugin, dan laporan bug, semuanya diterima dengan
senang hati.

- **Laporkan masalah** dari Settings › About › report a problem
  (Pengaturan › Tentang › laporkan masalah). Ini akan membuka issue GitHub baru yang
  sudah terisi versi, sistem, tema, dan plugin Anda. Atau
  [buka issue](https://github.com/fzn0x/mixmusic/issues/new) sendiri.
- **Kirim perubahan** sebagai pull request.
  [CONTRIBUTING.md](CONTRIBUTING.md) menjelaskan pemeriksaan yang perlu
  dijalankan, gaya commit, dan entri changelog yang diperlukan untuk
  perubahan yang akan disadari pengguna.
- **Bagikan tema atau plugin:** lihat [Komunitas](#komunitas).
- **Laporkan kerentanan** secara privat, seperti yang dijelaskan
  [SECURITY.md](SECURITY.md).

Semua yang ikut serta mengikuti [kode etik](CODE_OF_CONDUCT.md).
[CONTRIBUTORS.md](CONTRIBUTORS.md) berterima kasih kepada orang-orang yang
kode, ide, dan laporannya ikut membentuk MixMusic.

## Lisensi

MixMusic memiliki lisensi ganda: gunakan di bawah [lisensi MIT](LICENSE-MIT)
atau [GNU General Public License, versi 3](LICENSE-GPL), mana pun yang Anda
pilih. Kontribusi diterima di bawah kedua lisensi tersebut. Jenis huruf di
`fonts` berada di bawah SIL Open Font License:
[lisensi Selawik](fonts/OFL.txt),
[lisensi Quicksand](fonts/quicksand-OFL.txt),
[lisensi Roboto Flex](fonts/robotoflex-OFL.txt),
[lisensi Archivo](fonts/archivo-OFL.txt), dan
[lisensi Inter](fonts/interdisplay-OFL.txt). Decoder Opus adalah port dari
libopus, di bawah [lisensi BSD-nya](opus/LICENSE.libopus), decoder AAC
berasal dari SharpJaad, di bawah [lisensi MIT-nya](aac/LICENSE.sharpjaad),
dan ilmu warna HCT adalah port dari Material Color Utilities, di bawah
[lisensi Apache-nya](internal/hct/LICENSE.material-color-utilities). Bagian
lain mengikuti lisensi dari sumber turunannya, seperti filter Web Audio
Chromium, go-mp3, jfreymuth/vorbis, kagome, dan data Unihan:
[Lisensi](docs/license.md) mencantumkan masing-masing.

Build MixMusic untuk Windows menyertakan sebuah paket yang berada di
bawah GPL, versi 3 saja, sehingga build tersebut secara keseluruhan berada di
bawah GPL, versi 3: [Lisensi](docs/license.md) menjelaskan paket mana, dan
cara membangun tanpanya.

MixMusic tidak berafiliasi dengan, tidak didukung secara resmi oleh, dan
tidak disponsori oleh Spotify maupun Google. MixMusic memutar apa yang
disediakan layanan-layanan ini untuk penggunanya, melalui antarmuka milik
layanan itu sendiri; gunakan MixMusic sesuai dengan yang diizinkan oleh
ketentuan layanan tersebut. Spotify dan YouTube Music adalah merek dagang
milik pemiliknya masing-masing.

## Riwayat Bintang

<a href="https://www.star-history.com/#fzn0x/mixmusic&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
    <img alt="Grafik Riwayat Bintang" src="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
  </picture>
</a>

## Kontributor

Terima kasih kepada semua orang yang kode, tema, plugin, terjemahan, ide, dan laporan bug-nya ikut membentuk MixMusic. Lihat [CONTRIBUTORS.md](CONTRIBUTORS.md) untuk daftar lengkapnya.

<a href="https://github.com/fzn0x/mixmusic/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=fzn0x/mixmusic" alt="Kontributor MixMusic" />
</a>
