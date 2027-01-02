<p align="center"><a href="README.md">English</a> · <a href="README.hi.md">हिन्दी</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.id.md">Bahasa Indonesia</a> · <strong>اردو</strong> · <a href="README.ha.md">Hausa</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.bn.md">বাংলা</a> · <a href="README.ru.md">Русский</a> · <a href="README.am.md">አማርኛ</a></p>

<p align="center">
  <img src="brand/icon.png" width="112" height="112" alt="MixMusic کا آئیکن: سیاہ پس منظر پر دو گلابی حلقے اور پلے کا بٹن" />
</p>

<h1 align="center">MixMusic</h1>

<p align="center" dir="rtl"><strong>YouTube Music اور Spotify کے لیے ایک ہی پلیئر۔</strong></p>

<p align="center" dir="rtl">macOS، Windows، Linux، Android، iPhone اور iPad کے لیے YouTube Music اور Spotify کا کلائنٹ۔ YouTube Music بغیر اکاؤنٹ کے چلتا ہے۔ ایک سرچ، ایک قطار (queue)، ملے جلے پلے لسٹس، ہم وقت بول (lyrics)، پوڈ کاسٹس، آپ کی اپنی موسیقی کی فائلیں، کاسٹنگ، تھیمز اور پلگ اِنز۔</p>

<p align="center" dir="rtl"><sub>یہ <a href="README.md">انگریزی README</a> کا ترجمہ ہے۔ کسی فرق کی صورت میں انگریزی نسخہ ہی تازہ ترین مانا جائے۔</sub></p>

<p align="center">
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml/badge.svg" alt="ویب سائٹ" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases/latest"><img src="https://img.shields.io/github/v/release/fzn0x/mixmusic" alt="تازہ ترین ریلیز" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases"><img src="https://img.shields.io/github/downloads/fzn0x/mixmusic/total" alt="ڈاؤن لوڈز" /></a>
  <a href="https://pkg.go.dev/github.com/fzn0x/mixmusic"><img src="https://pkg.go.dev/badge/github.com/fzn0x/mixmusic.svg" alt="Go Reference" /></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/fzn0x/mixmusic" alt="Go کا ورژن" /></a>
  <a href="https://awesomemygo.dev/apps/mixmusic"><img src="https://awesomemygo.dev/badge.svg" height="20" alt="Awesome MyGo میں درج" /></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20iOS-lightgrey" alt="macOS، Windows، Linux، Android، iPhone اور iPad" />
  <a href="#لائسنس"><img src="https://img.shields.io/badge/license-MIT%20or%20GPL--3.0-blue" alt="MIT یا GPL-3.0" /></a>
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/313095?utm_source=trendshift-badge&amp;utm_medium=badge&amp;utm_campaign=badge-trendshift-313095" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/trendshift/repositories/313095/daily?language=Go" alt="fzn0x%2Fmixmusic | Trendshift" width="250" height="55"/></a>
  <a href="https://mixmusic.functionx.dev/make-a-theme/"><img src="docs/make-a-theme-badge.svg" alt="اپنے براؤزر میں MixMusic کے لیے تھیم بنائیں" width="250" height="55"/></a>
</p>

<p align="center">
  <a href="https://mixmusic.functionx.dev/">ویب سائٹ</a> ·
  <a href="https://github.com/fzn0x/mixmusic/releases/latest">ڈاؤن لوڈ</a> ·
  <a href="https://mixmusic.functionx.dev/docs/">دستاویزات</a> ·
  <a href="docs/features.md">ہر خصوصیت</a> ·
  <a href="CHANGELOG.md">تبدیلیوں کی فہرست</a>
</p>

<p align="center">
  <img src="docs/banner.webp" alt="MixMusic کا Android ہوم اور ڈیسک ٹاپ اب چل رہا ہے، ساتھ ساتھ، جس میں لفظ بہ لفظ ہم وقت بول، romaji، انگریزی ترجمہ، لائیو اسپیکٹرم، اگلے ٹریکس کی قطار اور لہراتا پروگریس بار Glass لے آؤٹ میں نظر آ رہے ہیں۔" />
</p>

<p align="center" dir="rtl"><sub>Android ہوم کے ساتھ ڈیسک ٹاپ کا اب چل رہا ہے، لفظ بہ لفظ بول، romaji، ترجمے اور لہراتے پروگریس بار کے ساتھ (ڈیمو پروفائل)۔</sub></p>

<div dir="rtl">

## فہرست

- &rlm;[MixMusic کیوں](#mixmusic-کیوں)
- [موازنہ](#موازنہ)
- [ایک جھلک](#ایک-جھلک)
- [انسٹال کریں](#انسٹال-کریں)
- [کمیونٹی](#کمیونٹی)
  - [تھیم بنائیں](#تھیم-بنائیں)
  - [پلگ اِن بنائیں](#پلگ-اِن-بنائیں)
  - [شیئر کریں](#شیئر-کریں)
- [رسائی](#رسائی)
- [کریڈٹس](#کریڈٹس)
- [تعاون](#تعاون)
- [لائسنس](#لائسنس)
- [اسٹار ہسٹری](#اسٹار-ہسٹری)
- [معاونین](#معاونین)

## MixMusic کیوں

اگر آپ کی موسیقی YouTube Music اور Spotify میں بٹی ہوئی ہے تو عام طور پر آپ کو دو ایپس چاہییں، جن میں دو سرچ، دو قطاریں اور دو لائبریریاں ہوں۔ MixMusic دونوں سروسز کو ایک ہی native پلیئر میں رکھتا ہے، آپ کی مقامی فائلوں، سیلف ہوسٹڈ سرورز اور ریڈیو کے ساتھ۔

| خصوصیت | MixMusic | YouTube Music | Spotify Desktop |
|---|---|---|---|
| سروسز اور متحد قطار | YouTube Music، Spotify، مقامی فائلیں، Navidrome/Jellyfin اور ریڈیو ایک ہی قطار میں | صرف YouTube Music | صرف Spotify اور مقامی فائلیں |
| اکاؤنٹ کی ضرورت | YouTube Music کے لیے نہیں؛ Spotify اور لائبریری کے لیے اختیاری | بنیادی ویب پلے بیک کے لیے نہیں؛ لائبریری اور مکسز کے لیے Google اکاؤنٹ (مفت پلان پر اشتہارات) | ہاں (مفت میں اشتہارات؛ lossless اور آف لائن کے لیے Premium) |
| میموری اور آرکیٹیکچر | Go/MyGo کا native GPU انٹرفیس؛ ناپا گیا 84 MB* | براؤزر/Chromium PWA؛ ناپا گیا 399 MB* | Chromium/CEF ڈیسک ٹاپ ایپ؛ ناپا گیا 578 MB* |
| ہم وقت بول اور ترجمہ | ہاں: لفظ بہ لفظ، 9+ ماخذ، 47 زبانوں میں ترجمہ، romaji اور لاطینی حروف | ہم وقت بول؛ ترجمہ منتخب صارفین کے لیے آ رہا ہے (Premium) | ہم وقت بول؛ باضابطہ ترجمہ صرف موبائل پر |
| ایکولائزر اور آواز | 10-بینڈ EQ (23 پری سیٹس)، 8,800+ AutoEq، DSP، Exclusive موڈ، Windows ASIO، اسپیکٹروگرام | ڈیسک ٹاپ/PWA میں بلٹ اِن EQ نہیں | بلٹ اِن ڈیسک ٹاپ EQ (صرف مقامی پلے بیک، Connect پر نہیں) |
| لے آؤٹس / تھیمز / پلگ اِنز | 5 لے آؤٹس، 15 بلٹ اِن تھیمز، کمیونٹی تھیمز اور JS پلگ اِنز | نہیں | نہیں |
| زبانیں اور RTL | 67 (EN + 66؛ 65 مشینی ترجمہ شدہ)؛ 4 RTL (AR/HE/FA/UR) | Google اکاؤنٹ کے ذریعے درجنوں؛ مکمل RTL | درجنوں؛ RTL کی سہولت |
| کاسٹنگ اور مل کر سننا | کاسٹ (Chromecast/DLNA/FCast) اور دوستوں کے ساتھ P2P سننا | native Google Cast؛ بلٹ اِن مل کر سننا نہیں | Spotify Connect اور Jam (موبائل سے شروع، ڈیسک ٹاپ شامل ہوتا ہے) |
| پرائیویسی اور telemetry | اپنا کوئی اکاؤنٹ، سرور، analytics یا telemetry نہیں | Google اکاؤنٹ ٹریکنگ اور مفت پلان پر اشتہارات | اکاؤنٹ telemetry، سننے کے analytics اور مفت پلان پر اشتہارات |
| پلیٹ فارمز | macOS، Windows، Linux، Android، Android TV، iOS/iPadOS | ویب/PWA (ڈیسک ٹاپ/ChromeOS)، موبائل اور TV ایپس | Windows، macOS، Linux، موبائل اور TV ایپس |
| لائسنس | MIT یا GPL-3.0 (Windows بلڈز: ASIO کی وجہ سے GPL-3.0) | ملکیتی | ملکیتی |

\*میموری بینچ مارک (2026-11-12، Windows 11 Pro 32 GB): Kevin MacLeod کے ٹریک "Local Forecast - Elevator" کے 10 منٹ خاموش پلے بیک کے آخری 3 منٹ میں تمام پروسیسز کا اوسط private working set: MixMusic 0.5.10 (84 MB، 1 پروسیس، سائن آؤٹ)، YouTube Music چلاتا ہوا Chrome 147 (399 MB، 10 پروسیسز، سائن آؤٹ، ایک ٹیب)، اور Spotify 1.3.9 (578 MB، 7 پروسیسز، والیوم 0 پر سائن اِن، کیونکہ Spotify چلانے کے لیے لاگ اِن مانگتا ہے)۔

## موازنہ

[docs/features.md](docs/features.md) ہر خصوصیت کو حصہ بہ حصہ درج کرتا ہے، ساتھ اس ورژن کے جس میں ہر ایک آئی۔

| خصوصیت | MixMusic | Spotube | Pear Desktop | Feishin | Nuclear |
|---|---|---|---|---|---|
| آرکیٹیکچر / UI اسٹیک | Go + MyGo native GPU UI اور pure-Go ڈیکوڈرز | Kotlin / Compose Multiplatform + Rust + GraalVM + vlcj | Electron 45 + SolidJS (YouTube Music ویب ریپر) | Electron 43 + React 19 (MPV/Web) + Web/Docker | Tauri (Rust + React) |
| موسیقی کے ماخذ | YouTube Music، Spotify، مقامی، Navidrome/Jellyfin، ریڈیو | صرف پلگ اِن (اپنے metadata/audio پلگ اِنز لائیں) | صرف YouTube Music | صرف سیلف ہوسٹڈ (Navidrome، Jellyfin، OpenSubsonic) | صرف پلگ اِن (اپنے metadata/audio پلگ اِنز لائیں) |
| متحد سرچ اور ملی جلی قطار | ہاں (YouTube Music + Spotify + مقامی + سرور) | پلگ اِنز کے ذریعے؛ پلیئر میں ملی جلی قطار | نہیں (صرف YouTube Music) | نہیں (ایک فعال سرور) | پلگ اِنز کے ذریعے؛ ایک فعال metadata پرووائیڈر |
| بغیر اکاؤنٹ پلے بیک | ہاں (YouTube Music پہلے سے شامل) | ہاں (انسٹال شدہ پلگ اِنز پر منحصر) | ہاں (YouTube Music ویب کی طرح) | نہیں (سیلف ہوسٹڈ سرور لاگ اِن درکار) | ہاں (انسٹال شدہ پلگ اِنز پر منحصر) |
| لفظ بہ لفظ ہم وقت بول اور romaji/ترجمہ | ہاں: لفظ بہ لفظ، 9+ ماخذ، ڈیوائس پر romaji/لاطینی حروف، 47 زبانوں میں ترجمہ | LRCLIB/پلگ اِنز سے ہم وقت بول (لفظ بہ لفظ کی تصدیق نہیں) | پلگ اِن: سطر بہ سطر ہم وقت (LRCLIB/Genius/Megalobiz/YTMusic) اور لاطینی حروف | ہم وقت/سادہ (LRCLIB/Genius/NetEase وغیرہ) اور Kuroshiro furigana/romaji | پلگ اِن پر مبنی: لفظ بہ لفظ، furigana/pinyin، لاطینی حروف اور ترجمہ |
| EQ / AutoEq / اسپیکٹروگرام | 10-بینڈ (23 پری سیٹس)، 8,800+ AutoEq، اسپیکٹروگرام، Exclusive، ASIO | 10-بینڈ EQ اور پری سیٹس، کراس فیڈ، بلندی کی ہم آہنگی (v6.2.0)؛ AutoEq/اسپیکٹروگرام نہیں | پلگ اِن: Web Audio EQ (`bass-booster` پری سیٹ)؛ AutoEq/اسپیکٹروگرام نہیں | 12-بینڈ EQ (MPV/WebAudio)؛ AutoEq/اسپیکٹروگرام نہیں | Web Audio EQ پلگ اِن؛ AutoEq/اسپیکٹروگرام نہیں |
| لے آؤٹس / تھیمز / پلگ اِنز | 5 لے آؤٹس، 15 بلٹ اِن تھیمز، مارکیٹ پلیس تھیمز اور JS پلگ اِنز | 2 بلٹ اِن تھیمز (Millennium، Modern)، ZIP تھیم/آئیکن پیک اور Zipline JS پلگ اِنز | کسٹم CSS تھیمز اور بلٹ اِن پلگ اِن ٹوگلز (SponsorBlock، ڈاؤن لوڈر وغیرہ) | بلٹ اِن اور کسٹم JSON تھیمز (صرف ڈیسک ٹاپ)؛ پلگ اِن اسٹور نہیں | بنیادی اور JSON تھیمز، نیز تھیم اور پلگ اِن اسٹورز |
| کاسٹنگ / مل کر سننا / MCP | کاسٹ (Chromecast/DLNA/FCast)، دوستوں کے ساتھ سنیں، ریموٹ، stdio MCP | Jam ہم وقت رومز اور آؤٹ پٹ پِکر؛ Cast/MCP نہیں | `music-together` (PeerJS) اور HTTP `api-server`؛ Cast/MCP نہیں | DLNA کاسٹنگ اور ویب ریموٹ؛ مل کر سننا/MCP نہیں | Nuclear Jam LAN فون ریموٹ، HTTP MCP اور MPD سرورز؛ Cast نہیں |
| مقامی موسیقی کی فائلیں | ہاں (فولڈرز، نگرانی، ٹیگ ایڈٹ، ALAC/AIFF سمیت 8 فارمیٹس) | ہاں (مقامی فائل ایکسپلورر اور مقامی پلے لسٹس/البمز/فنکار) | نہیں | نہیں (صرف سرور پر رکھی فائلیں) | کسی بلٹ اِن مقامی اسکینر کی تصدیق نہیں |
| پلیٹ فارمز بشمول Android TV | macOS، Win (x64/Arm)، Linux، Android، Android TV، iOS | Win x64، macOS (Arm/Intel)، Linux، Android، iOS IPA (Android TV مینی فیسٹ نہیں) | Win، macOS، Linux (موبائل/TV نہیں) | Win، macOS، Linux، Web/Docker (موبائل/TV نہیں) | Win، macOS، Linux (موبائل/TV نہیں) |
| لائسنس | MIT یا GPL-3.0 (Windows بلڈز: GPL-3.0) | AGPL-3.0-or-later | MIT | GPL-3.0 | AGPL-3.0 |

## ایک جھلک

</div>

<p align="center">
  <img src="docs/look-glass.webp" alt="Glass لے آؤٹ میں MixMusic کی دو ونڈوز: ہوم، جس میں ملی جلی پلے لسٹس اور نئے گانوں کی قطاریں ہیں اور ساتھ والے پینل میں گانے کے تبصرے؛ اور فل اسکرین بول، جو گانے کے کور کے حرکت کرتے رنگوں پر لفظ بہ لفظ روشن ہوتے ہیں، اور کور کے نیچے پلیئر اور آواز کے معیار کا بیج۔" />
</p>

<p align="center" dir="rtl"><sub>Glass لے آؤٹ: ہوم، ساتھ میں گانے کے تبصرے، اور حرکت کرتے کور پر فل اسکرین بول۔</sub></p>

<p align="center">
  <img src="docs/look-listen.webp" alt="MixMusic کے قریبی مناظر: لفظ بہ لفظ روشن ہوتے ہم وقت بول، ہر سطر کے نیچے romaji اور انگریزی ترجمے اور ان کے کنٹرولز کے ساتھ؛ اگلے ٹریکس کی قطار؛ لہراتے پروگریس بار کے ساتھ اب چل رہا ہے کے کنٹرولز؛ اور پلیئر بار کے بول، قطار، تبصرے، رفتار، سلیپ ٹائمر، والیم اور منی پلیئر کے بٹن۔" />
</p>

<p align="center" dir="rtl"><sub>romaji اور ترجمے کے ساتھ لفظ بہ لفظ روشن ہوتے بول، آپ کی اپنی قطاریں، اور پلیئر کے بٹن۔</sub></p>

<p align="center">
  <img src="docs/look-sound.webp" alt="MixMusic کے قریبی مناظر: پری سیٹس، آٹو ہیڈ روم اور AutoEq ہیڈ فون پروفائلز والا 10-بینڈ ایکولائزر؛ Slowed + reverb، Nightcore اور 8D ساؤنڈ موڈز؛ ہمیشہ اوپر رہنے والا منی پلیئر؛ اور بول کے سات انداز۔" />
</p>

<p align="center" dir="rtl"><sub>AutoEq والا 10-بینڈ ایکولائزر، ساؤنڈ موڈز، منی پلیئر، اور بول کے سات انداز۔</sub></p>

<p align="center">
  <img src="docs/look-yours.webp" alt="MixMusic کے قریبی مناظر: 15 بلٹ اِن تھیمز؛ ٹائپ کرتے ہی سرچ کی تجاویز؛ اور ہر ایکشن اور اس کے شارٹ کٹ کے ساتھ کمانڈ پیلیٹ۔" />
</p>

<p align="center" dir="rtl"><sub>15 بلٹ اِن تھیمز، ٹائپ کرتے ہی سرچ، اور کمانڈ پیلیٹ۔</sub></p>

<div dir="rtl">

## انسٹال کریں

اپنے سسٹم کے لیے فائل [تازہ ترین ریلیز](https://github.com/fzn0x/mixmusic/releases/latest) سے ڈاؤن لوڈ کریں۔ کون سی فائل چنیں، یہ [Getting started](docs/getting-started.md) (انگریزی میں) بتاتا ہے۔ [ویب سائٹ](https://mixmusic.functionx.dev/ur/#download) پر macOS، Windows، Linux اور Android میں سے ہر ایک کے لیے ایک بٹن ہے، جو اس کی فائل ڈاؤن لوڈ کرتا ہے۔ Android پر `mixmusic-<version>-android.apk` ہر فون پر چلتی ہے۔

MixMusic کو macOS 13 یا اس سے نیا درکار ہے، اور Linux پر WebKitGTK 6.0 کے ساتھ GTK 4.14: Ubuntu 24.04، Debian 13 اور Fedora 40 یا اس سے نئے، Ubuntu 22.04، Debian 12 یا Linux Mint 21 نہیں۔ Flatpak اپنی لائبریریاں خود ساتھ لاتا ہے۔

پیکیج مینیجر بھی اسے انسٹال کر سکتا ہے اور تازہ رکھ سکتا ہے:

- &rlm;**macOS**، Apple silicon یا Intel پر، [Homebrew](https://brew.sh) کے ساتھ:

  ```sh
  brew install --cask fzn0x/tap/mixmusic
  ```

- &rlm;**Linux**، x86_64 یا arm64 پر، flakes آن کیے ہوئے [Nix](https://nixos.org) کے ساتھ۔ Nix، MixMusic کو main کے تازہ ترین سورس سے بناتا ہے، جو تازہ ترین ریلیز سے آگے ہے، اور `nix profile upgrade` main کے ساتھ چلتا ہے۔ `nix run github:fzn0x/mixmusic` اسے انسٹال کیے بغیر چلاتا ہے۔

  ```sh
  nix profile install github:fzn0x/mixmusic
  ```

- &rlm;**Android**، [Obtainium](https://github.com/ImranR98/Obtainium) کے ساتھ، جو ریلیزز کے APK اور ان کی اپ ڈیٹس انسٹال کرتا ہے۔ اپنے فون پر اس بیج پر ٹیپ کریں:

  <a href="https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%22app.mixmusic%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2Ffzn0x%2Fmixmusic%22%2C%22author%22%3A%22fzn0x%22%2C%22name%22%3A%22MixMusic%22%2C%22additionalSettings%22%3A%22%7B%5C%22includePrereleases%5C%22%3Afalse%2C%5C%22apkFilterRegEx%5C%22%3A%5C%22-android-%28arm64-v8a%7Carmeabi-v7a%7Cx86_64%29%5C%5C%5C%5C.apk%24%5C%22%2C%5C%22autoApkFilterByArch%5C%22%3Atrue%7D%22%7D"><img src="docs/obtainium.png" width="161" height="48" alt="Get it on Obtainium" /></a>

  یا **Add app** چنیں، App source URL میں `https://github.com/fzn0x/mixmusic` لکھیں، اور **Filter links by regex** میں نیچے والی سطر لکھیں۔ پھر Obtainium آپ کے فون کی چپ والا APK چنتا ہے اور TV والے APK چھوڑ دیتا ہے۔

  ```text
  -android-(arm64-v8a|armeabi-v7a|x86_64)\.apk$
  ```

- &rlm;**Android**، [F-Droid](https://f-droid.org) کے ساتھ، یا اس کی ریپوزٹریز پڑھنے والی کسی اور ایپ کے ساتھ۔ F-Droid میں ترتیبات › ریپوزٹریز کھولیں، نیچے دیے گئے پتے سے MixMusic کی اپنی ریپوزٹری شامل کریں، اور MixMusic تلاش کریں۔ اس کے بعد F-Droid ہر ریلیز پیش کرتا ہے۔ [ابتدائی رہنما](docs/getting-started.md#install) (انگریزی میں) میں اسکین کرنے کے لیے ایک کوڈ ہے۔

  ```text
  https://mixmusic.functionx.dev/fdroid/repo?fingerprint=3D6FE8C1C678DEA97A8967DFFC47359D90D133B56DF4D212D060072A1D7083A8
  ```

## کمیونٹی

کوئی بھی مارکیٹ پلیس سے، یعنی سائڈ بار میں اسٹور کے آئیکن سے، کمیونٹی تھیمز
اور پلگ اِنز انسٹال کر سکتا ہے، اور آپ اپنے بھی شامل کر سکتے ہیں۔

### تھیمز

- **[تھیمز](https://mixmusic.functionx.dev/themes/)**: ہر بلٹ اِن اور کمیونٹی تھیم، اپنی ہی شکل میں دکھائی گئی، ہر ایک کا اپنا صفحہ۔
- **[تھیم بنائیں](https://mixmusic.functionx.dev/make-a-theme/)**: کسی بھی تھیم سے شروع کریں، براؤزر میں اس کے رنگ اور فونٹ بدلیں، بدلتے ہی اس کا کنٹراسٹ جانچا جاتا ہے، پھر اسے ڈاؤن لوڈ کریں۔

### تھیم بنائیں

تھیم ایک `theme.json` فائل ہے جو رنگ، فونٹس اور کونے طے کرتی ہے، جو صارف کے
چنے ہوئے لے آؤٹ میں نظر آتے ہیں۔
[docs/themes.md](docs/themes.md) ہر ٹوکن کی فہرست دیتا ہے اور ایک مکمل تھیم
دکھاتا ہے۔ اپنا تھیم آزمانے کے لیے اس کا فولڈر تھیمز فولڈر میں رکھیں
(Settings › Appearance › open themes folder، یعنی ترتیبات › ظاہری شکل ›
تھیمز فولڈر کھولیں) اور Settings › Appearance میں اسے چنیں۔

### پلگ اِن بنائیں

پلگ اِن ایک چھوٹا ماڈیول ہے، جو TypeScript یا JavaScript میں لکھا جاتا ہے،
اور صفحات، کمانڈز، ٹریک ایکشنز اور ویجٹس شامل کرتا ہے۔
[docs/plugins.md](docs/plugins.md) API کو بیان کرتا ہے، آپ کے ایڈیٹر کے لیے
اس کی [types](sdk/index.d.ts) کے ساتھ۔ کمیونٹی کے
[sleep timer](community/plugins/sleep-timer) اور
[spectrum](community/plugins/spectrum) کام کرتی مثالیں ہیں۔

### شیئر کریں

1. اس repository کو fork کریں۔
2. ایک فولڈر شامل کریں: تھیم کے لیے `community/themes/<id>/` اس کی
   `theme.json` کے ساتھ، یا پلگ اِن کے لیے `community/plugins/<id>/` اس کی
   `plugin.json` اور اس کی `index.ts` کے ساتھ۔
3. `bun install`، `bun run build:plugins`، `go run ./tools/registry` اور
   `go run ./tools/registry -check` چلائیں۔
4. ایک pull request کھولیں، ایک اسکرین شاٹ کے ساتھ۔

جب یہ merge ہو جاتا ہے تو CI اسے
[registry branch](https://github.com/fzn0x/mixmusic/tree/registry) پر شائع کر
دیتا ہے، اور یہ سب کے مارکیٹ پلیس میں نظر آنے لگتا ہے۔
[community/README.md](community/README.md) میں تفصیل ہے۔

## رسائی

MixMusic کا ہدف WCAG 2.2 AA ہے۔ ہر کنٹرول کا اسکرین ریڈر کے لیے ایک نام ہے اور کی بورڈ
سے اس تک پہنچا جا سکتا ہے، ونڈو 200% تک بڑی ہوتی ہے، اور جب تک آپ کا سسٹم کم حرکت
مانگے، اینیمیشن رکے رہتے ہیں۔ MixMusic ابھی وہاں تک نہیں پہنچا:
[رسائی](docs/accessibility.md) بتاتا ہے کہ کیا کام کرتا ہے، کیا ابھی نہیں، اور صرف سن کر شروعات کیسے
کریں۔ اگر کوئی چیز آپ کو MixMusic استعمال کرنے سے روکتی ہے تو [ہمیں بتائیں](https://github.com/fzn0x/mixmusic/issues/new?template=accessibility.yml)۔

## کریڈٹس

MixMusic ان پروجیکٹس پر بنا ہے:

- **[MyGo](https://github.com/egoist/mygo)،** وہ ڈیسک ٹاپ فریم ورک جس سے
  MixMusic بنا ہے۔ MixMusic، MyGo کا native UI استعمال کرتا ہے: MyGo ہر ونڈو
  خود Go میں بناتا ہے، webview کے بغیر، صفحات اور پلیئر بار سے لے کر منی
  پلیئر تک۔ اس کی کمانڈ لائن ایپ کو انسٹالرز کے ساتھ پیک کرتی ہے، اور ان
  دستخط شدہ اپڈیٹس کے ساتھ جن سے وہ خود کو اپڈیٹ کرتی ہے۔
- **[Go](https://go.dev)،** ایپ کی زبان، [purego](https://github.com/ebitengine/purego)
  کے ساتھ، جو cgo کے بغیر سسٹم کی لائبریریوں کو کال کرتا ہے، اور
  [golang.org/x/image](https://pkg.go.dev/golang.org/x/image) اور
  [golang.org/x/text](https://pkg.go.dev/golang.org/x/text)۔
- **[Sobek](https://github.com/grafana/sobek)،** وہ JavaScript انجن جس میں ہر
  پلگ اِن چلتا ہے۔
- **[Nix](https://nixos.org)،** جو ریلیزز بنانے والے ٹولز کو طے کرتا ہے، اور
  MixMusic کو Linux کے لیے سورس سے بناتا ہے۔
- **[GoReleaser](https://goreleaser.com)،** جو ریلیزز شائع کرتا ہے، اور اس کا
  [nFPM](https://nfpm.goreleaser.com)، جو RPM پیکیجز بناتا ہے۔
- **[Bun](https://bun.sh)،** جو بلڈ چلاتا ہے، اور
  **[TypeScript](https://www.typescriptlang.org)،** جو پلگ اِنز کمپائل کرتا ہے
  اور پلگ اِن SDK کی types جانچتا ہے۔
- **[Zola](https://www.getzola.org)،** جو ویب سائٹ بناتا ہے۔
- **[NSIS](https://nsis.sourceforge.io)،** جو Windows انسٹالرز بناتا ہے، اور
  [appimagetool](https://github.com/AppImage/appimagetool)، AppImages۔
- **[yt-dlp](https://github.com/yt-dlp/yt-dlp)،** جو ان ٹریکس کی آواز ڈھونڈتا
  ہے جو MixMusic خود نہیں ڈھونڈ پاتا۔
- **[SponsorBlock](https://sponsor.ajay.app)،** YouTube ویڈیوز کے حصوں کا کھلا،
  عوامی تعاون سے بنا ڈیٹا بیس، Ajay Ramachandran اور اس کے شراکت داروں کی طرف
  سے، جس کے حصے MixMusic اس وقت چھوڑتا ہے جب آپ اسے کہیں۔ Uses
  SponsorBlock data licensed under
  [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/)
  from https://sponsor.ajay.app/.
- **[Better Lyrics](https://betterlyrics.org)،** ایک سروس جو بول لفظ بہ لفظ ہم وقت رکھتی ہے۔
- **[Unison](https://unison.betterlyrics.org)،** بولوں کا کھلا، عوامی تعاون سے
  بنا ڈیٹا بیس، Unison Community License کے تحت، اور **[LRCLIB](https://lrclib.net)،** ہم وقت
  بولوں کا کھلا ڈیٹا بیس۔
- **[kagome](https://github.com/ikawaha/kagome)،** جاپانی morphological
  analyser جو بولوں کے kanji کو ان کے romaji کے لیے پڑھتا ہے، اور
  [kagome-dict](https://github.com/ikawaha/kagome-dict) کی IPA ڈکشنری کے
  ساتھ، جو mecab-ipadic سے بنی ہے، اور جسے MixMusic پہلی بار romaji آن ہونے
  پر ڈاؤن لوڈ کرتا ہے۔
- **[libopus](https://opus-codec.org)،** جس کے ڈیکوڈر کا Opus ڈیکوڈر پورٹ ہے،
  اور **[SharpJaad](https://github.com/jimm98y/SharpJaad)،** [JAAD](https://sourceforge.net/projects/jaadec/)
  کا C# پورٹ جس سے AAC ڈیکوڈر اخذ کیا گیا ہے۔
- **[Chromium](https://www.chromium.org)** کا Web Audio، جس کے biquad،
  DynamicsCompressor اور AnalyserNode کے ایکولائزر کے فلٹرز، والیوم لیولنگ اور
  ویژولائزر پورٹ ہیں۔
- **[AutoEq](https://github.com/jaakkopasanen/AutoEq)،** Jaakko Pasanen اور اس
  کے شراکت داروں کی طرف سے، جس کے پروفائلز ہیڈ فونز کی آواز درست کرتے ہیں،
  [Equalizer APO](https://sourceforge.net/projects/equalizerapo/) کے فارمیٹ
  میں۔
- **[go-mp3](https://github.com/hajimehoshi/go-mp3)** اور
  **[jfreymuth/vorbis](https://github.com/jfreymuth/vorbis)،** جو آپ کے
  کمپیوٹر پر MP3 اور Vorbis فائلیں ڈیکوڈ کرتے ہیں، اور
  **[Xiph.Org](https://xiph.org)،** جس کے FLAC اور Ogg کو `flac` اور `ogg`
  پڑھتے ہیں۔
- **[FFmpeg](https://ffmpeg.org)،** جس سے ڈیکوڈرز کے ٹیسٹ موازنہ کرتے ہیں۔
- **[Selawik](https://github.com/microsoft/Selawik)،**
  **[Quicksand](https://github.com/andrew-paglinawan/QuicksandFamily)،**
  **[Roboto Flex](https://github.com/googlefonts/roboto-flex)،**
  **[Archivo](https://github.com/Omnibus-Type/Archivo)** اور
  **[Inter](https://github.com/rsms/inter)،** ونڈوز کے ٹائپ فیسز۔
- **[Material Color Utilities](https://github.com/material-foundation/material-color-utilities)،**
  جس کی HCT رنگ سائنس کا Material تھیمز کے رنگ پورٹ ہیں۔
- **[FCast](https://docs.fcast.org)،** وہ کھلا پروٹوکول جس سے MixMusic FCast
  ریسیورز پر چلاتا ہے۔ MixMusic اس کا ایک آزاد نفاذ ہے، اور FUTO سے وابستہ نہیں؛
  FCast FUTO کا رجسٹرڈ ٹریڈ مارک ہے۔
- **[Kevin MacLeod](https://incompetech.com)،** جن کی موسیقی،
  [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) کے تحت، ویب سائٹ
  پر چلتی ہے۔

[کریڈٹس](docs/credits.md) ہر اس پروجیکٹ، مقالے اور معیار کا نام لیتا ہے جن پر
MixMusic بنا ہے۔

## تعاون

اصلاحات، نئی خصوصیات، تھیمز، پلگ اِنز اور بگ رپورٹس سب کا خیر مقدم ہے۔

- **مسئلے کی رپورٹ دیں** Settings › About › report a problem
  (ترتیبات › تعارف › مسئلے کی رپورٹ) سے۔ یہ GitHub پر ایک نیا issue کھولتا ہے
  جس میں آپ کا ورژن، سسٹم، تھیم اور پلگ اِنز پہلے سے بھرے ہوتے ہیں۔ یا خود
  [issue کھولیں](https://github.com/fzn0x/mixmusic/issues/new)۔
- **تبدیلی بھیجیں** pull request کے طور پر۔ [CONTRIBUTING.md](CONTRIBUTING.md)
  بتاتی ہے کہ کون سی جانچیں چلانی ہیں، commit کا انداز کیا ہے، اور وہ changelog
  اندراج کیا ہے جو لوگوں کو نظر آنے والی تبدیلی کے لیے چاہیے۔
- **تھیم یا پلگ اِن شیئر کریں:** دیکھیں [کمیونٹی](#کمیونٹی)۔
- **سیکیورٹی کی کمزوری کی اطلاع** نجی طور پر دیں، جیسا کہ
  [SECURITY.md](SECURITY.md) بتاتی ہے۔

حصہ لینے والا ہر شخص [ضابطہ اخلاق](CODE_OF_CONDUCT.md) کی پابندی کرتا ہے۔
[CONTRIBUTORS.md](CONTRIBUTORS.md) ان لوگوں کا شکریہ ادا کرتی ہے جن کے کوڈ،
خیالات اور رپورٹس نے MixMusic کو شکل دی۔

## لائسنس

MixMusic دوہرے لائسنس کے تحت ہے: اسے [MIT لائسنس](LICENSE-MIT) یا
[GNU General Public License، ورژن 3](LICENSE-GPL) کے تحت استعمال کریں، جو آپ
کو پسند ہو۔ شراکتیں دونوں کے تحت قبول کی جاتی ہیں۔ `fonts` کے ٹائپ فیسز SIL
Open Font License کے تحت ہیں: [Selawik کا](fonts/OFL.txt)،
[Quicksand کا](fonts/quicksand-OFL.txt)،
[Roboto Flex کا](fonts/robotoflex-OFL.txt)،
[Archivo کا](fonts/archivo-OFL.txt) اور
[Inter کا](fonts/interdisplay-OFL.txt)۔ Opus ڈیکوڈر libopus کا پورٹ ہے،
[اس کے BSD لائسنس](opus/LICENSE.libopus) کے تحت، AAC ڈیکوڈر SharpJaad سے
اخذ کیا گیا ہے، [اس کے MIT لائسنس](aac/LICENSE.sharpjaad) کے تحت، اور HCT رنگ
سائنس Material Color Utilities کا پورٹ ہے،
[اس کے Apache لائسنس](internal/hct/LICENSE.material-color-utilities) کے تحت۔
دوسرے حصے ان کے لائسنس رکھتے ہیں جن سے وہ اخذ کیے گئے ہیں، جیسے Chromium کے
Web Audio کے فلٹرز، go-mp3، jfreymuth/vorbis، kagome اور Unihan کا ڈیٹا:
[لائسنس](docs/license.md) ہر ایک کی فہرست دیتا ہے۔

Windows کے لیے MixMusic کے بلڈز میں ایک ایسا پیکیج شامل ہے جو صرف GPL،
ورژن 3 کے تحت ہے، اس لیے یہ بلڈز مجموعی طور پر GPL، ورژن 3 کے تحت ہیں:
[لائسنس](docs/license.md) بتاتا ہے کہ وہ کون سا پیکیج ہے، اور اس کے بغیر بلڈ
کیسے کریں۔

MixMusic کا Spotify یا Google سے کوئی الحاق نہیں، نہ انھوں نے اسے تصدیق کیا ہے
اور نہ ہی یہ ان کا اسپانسر کردہ ہے۔ یہ وہ چلاتا ہے جو یہ سروسز اپنے صارفین کو
پیش کرتی ہیں، ان سروسز کے اپنے انٹرفیسز کے ذریعے؛ اسے ان کی شرائط کی اجازت کے
مطابق استعمال کریں۔ Spotify اور YouTube Music اپنے مالکان کے ٹریڈ مارکس ہیں۔

## اسٹار ہسٹری

</div>

<a href="https://www.star-history.com/#fzn0x/mixmusic&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
    <img alt="اسٹار ہسٹری چارٹ" src="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
  </picture>
</a>

<div dir="rtl">

## معاونین

ان تمام افراد کا شکریہ جن کے کوڈ، تھیمز، پلگ اِنز، تراجم، خیالات اور بگ رپورٹس نے MixMusic کو شکل دی۔ مکمل فہرست کے لیے [CONTRIBUTORS.md](CONTRIBUTORS.md) دیکھیں۔

</div>

<a href="https://github.com/fzn0x/mixmusic/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=fzn0x/mixmusic" alt="MixMusic کے معاونین" />
</a>
