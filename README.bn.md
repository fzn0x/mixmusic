<p align="center"><a href="README.md">English</a> · <a href="README.hi.md">हिन्दी</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.id.md">Bahasa Indonesia</a> · <a href="README.ur.md">اردو</a> · <a href="README.ha.md">Hausa</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <strong>বাংলা</strong> · <a href="README.ru.md">Русский</a> · <a href="README.am.md">አማርኛ</a></p>

<p align="center">
  <img src="brand/icon.png" width="112" height="112" alt="MixMusic-এর আইকন: কালো পটভূমিতে দুটি গোলাপি বলয় ও একটি প্লে বোতাম" />
</p>

<h1 align="center">MixMusic</h1>

<p align="center"><strong>YouTube Music ও Spotify-র জন্য একটি প্লেয়ার।</strong></p>

<p align="center">macOS, Windows, Linux, Android, iPhone ও iPad-এর জন্য YouTube Music ও Spotify ক্লায়েন্ট। YouTube Music চলে কোনো অ্যাকাউন্ট ছাড়াই। একটি সার্চ, একটি কিউ, মিশ্র প্লেলিস্ট, সিঙ্ক করা লিরিক্স, পডকাস্ট, আপনার নিজের গানের ফাইল, কাস্টিং, থিম ও প্লাগইন।</p>

<p align="center"><sub>এটি <a href="README.md">ইংরেজি README</a>-এর অনুবাদ। দুটির মধ্যে পার্থক্য থাকলে ইংরেজি সংস্করণটিই সর্বশেষ ও সঠিক।</sub></p>

<p align="center">
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml/badge.svg" alt="ওয়েবসাইট" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases/latest"><img src="https://img.shields.io/github/v/release/fzn0x/mixmusic" alt="সর্বশেষ রিলিজ" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases"><img src="https://img.shields.io/github/downloads/fzn0x/mixmusic/total" alt="ডাউনলোড" /></a>
  <a href="https://pkg.go.dev/github.com/fzn0x/mixmusic"><img src="https://pkg.go.dev/badge/github.com/fzn0x/mixmusic.svg" alt="Go Reference" /></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/fzn0x/mixmusic" alt="Go সংস্করণ" /></a>
  <a href="https://awesomemygo.dev/apps/mixmusic"><img src="https://awesomemygo.dev/badge.svg" height="20" alt="Awesome MyGo-তে তালিকাভুক্ত" /></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20iOS-lightgrey" alt="macOS, Windows, Linux, Android, iPhone ও iPad" />
  <a href="#লাইসেন্স"><img src="https://img.shields.io/badge/license-MIT%20or%20GPL--3.0-blue" alt="MIT বা GPL-3.0" /></a>
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/313095?utm_source=trendshift-badge&amp;utm_medium=badge&amp;utm_campaign=badge-trendshift-313095" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/trendshift/repositories/313095/daily?language=Go" alt="fzn0x%2Fmixmusic | Trendshift" width="250" height="55"/></a>
  <a href="https://mixmusic.functionx.dev/make-a-theme/"><img src="docs/make-a-theme-badge.svg" alt="আপনার ব্রাউজারে MixMusic-এর জন্য একটি থিম বানান" width="250" height="55"/></a>
</p>

<p align="center">
  <a href="https://mixmusic.functionx.dev/">ওয়েবসাইট</a> ·
  <a href="https://github.com/fzn0x/mixmusic/releases/latest">ডাউনলোড</a> ·
  <a href="https://mixmusic.functionx.dev/docs/">ডকুমেন্টেশন</a> ·
  <a href="docs/features.md">সব ফিচার</a> ·
  <a href="CHANGELOG.md">পরিবর্তনের তালিকা</a>
</p>

<p align="center">
  <img src="docs/banner.webp" alt="ডেস্কটপ ও Android-এ MixMusic, যেখানে Glass লেআউটে শব্দে শব্দে সিঙ্ক করা লিরিক্স, romaji, ইংরেজি অনুবাদ, লাইভ স্পেকট্রাম, Up next কিউ ও ঢেউখেলানো প্রগ্রেস বারসহ ডেস্কটপ Now Playing-এর পাশে Android Home দেখা যাচ্ছে।" />
</p>

<p align="center"><sub>শব্দে শব্দে লিরিক্স, romaji, অনুবাদ ও ঢেউখেলানো প্রগ্রেস বারসহ ডেস্কটপ Now Playing, এবং এর পাশে Android Home (ডেমো প্রোফাইল)।</sub></p>

## সূচিপত্র

- [কেন MixMusic](#কেন-mixmusic)
- [তুলনা](#তুলনা)
- [এক নজরে](#এক-নজরে)
- [ইনস্টল](#ইনস্টল)
- [কমিউনিটি](#কমিউনিটি)
  - [একটি থিম বানান](#একটি-থিম-বানান)
  - [একটি প্লাগইন বানান](#একটি-প্লাগইন-বানান)
  - [শেয়ার করুন](#শেয়ার-করুন)
- [অ্যাক্সেসিবিলিটি](#অ্যাক্সেসিবিলিটি)
- [কৃতজ্ঞতা](#কৃতজ্ঞতা)
- [অবদান রাখা](#অবদান-রাখা)
- [লাইসেন্স](#লাইসেন্স)
- [স্টার ইতিহাস](#স্টার-ইতিহাস)
- [অবদানকারী](#অবদানকারী)

## কেন MixMusic

আপনার গান যদি YouTube Music ও Spotify-তে ভাগ হয়ে থাকে, তাহলে সাধারণত
দুটি অ্যাপ লাগে, দুটি সার্চ, দুটি কিউ ও দুটি লাইব্রেরিসহ। MixMusic দুটি
সার্ভিসকেই একটি নেটিভ প্লেয়ারে আনে, সঙ্গে আপনার লোকাল ফাইল, সেলফ-হোস্টেড
সার্ভার ও রেডিও।

| ফিচার | MixMusic | YouTube Music | Spotify Desktop |
|---|---|---|---|
| সার্ভিস ও একীভূত কিউ | YouTube Music, Spotify, লোকাল ফাইল, Navidrome/Jellyfin ও রেডিও এক কিউতে | কেবল YouTube Music | কেবল Spotify + লোকাল ফাইল |
| অ্যাকাউন্ট প্রয়োজন | YouTube Music-এ লাগে না; Spotify ও লাইব্রেরির জন্য ঐচ্ছিক | সাধারণ ওয়েব প্লেব্যাকে লাগে না; লাইব্রেরি/মিক্সের জন্য Google অ্যাকাউন্ট (Free-তে বিজ্ঞাপন) | হ্যাঁ (Free-তে বিজ্ঞাপন; লসলেস ও অফলাইনের জন্য Premium) |
| মেমরি ও আর্কিটেকচার | নেটিভ Go/MyGo GPU UI; মাপা হয়েছে 84 MB* | ব্রাউজার/Chromium PWA; মাপা হয়েছে 399 MB* | Chromium/CEF ডেস্কটপ অ্যাপ; মাপা হয়েছে 578 MB* |
| সিঙ্ক করা লিরিক্স ও অনুবাদ | হ্যাঁ: শব্দে শব্দে, 9+ সোর্স, 47 ভাষার অনুবাদ, romaji/রোমানাইজেশন | সিঙ্ক করা লিরিক্স; অনুবাদ বাছাইকৃতভাবে চালু হচ্ছে (Premium) | সিঙ্ক করা লিরিক্স; অফিসিয়াল অনুবাদ কেবল মোবাইলে |
| ইকুয়ালাইজার ও সাউন্ড | 10-ব্যান্ড EQ (23 প্রিসেট), 8,800+ AutoEq, DSP, Exclusive মোড, Windows ASIO, স্পেকট্রোগ্রাম | বিল্ট-ইন ডেস্কটপ/PWA EQ নেই | বিল্ট-ইন ডেস্কটপ EQ (কেবল লোকাল প্লেব্যাক, Connect নয়) |
| লেআউট / থিম / প্লাগইন | 5টি লেআউট, 15টি বিল্ট-ইন থিম, কমিউনিটি থিম ও JS প্লাগইন | নেই | নেই |
| ভাষা ও RTL | 67 (EN + 66; 65টি মেশিন-অনূদিত); 4টি RTL (AR/HE/FA/UR) | Google অ্যাকাউন্টের মাধ্যমে বহু ভাষা; পূর্ণ RTL | বহু ভাষা; RTL সমর্থিত |
| কাস্টিং ও একসঙ্গে শোনা | Cast (Chromecast/DLNA/FCast) + P2P বন্ধুদের সঙ্গে শোনা | নেটিভ Google Cast; নেটিভ একসঙ্গে শোনার সুবিধা নেই | Spotify Connect + Jam (মোবাইলে শুরু, ডেস্কটপে যোগদান) |
| গোপনীয়তা ও টেলিমেট্রি | নিজস্ব অ্যাকাউন্ট, সার্ভার, অ্যানালিটিক্স বা টেলিমেট্রি নেই | Google অ্যাকাউন্ট ট্র্যাকিং ও Free-তে বিজ্ঞাপন | অ্যাকাউন্ট টেলিমেট্রি, শোনার অ্যানালিটিক্স ও Free-তে বিজ্ঞাপন |
| প্ল্যাটফর্ম | macOS, Windows, Linux, Android, Android TV, iOS/iPadOS | ওয়েব/PWA (ডেস্কটপ/ChromeOS), মোবাইল ও টিভি অ্যাপ | Windows, macOS, Linux, মোবাইল ও টিভি অ্যাপ |
| লাইসেন্স | MIT বা GPL-3.0 (Windows বিল্ড: ASIO-র কারণে GPL-3.0) | প্রোপ্রাইটারি | প্রোপ্রাইটারি |

\*মেমরি বেঞ্চমার্ক (2026-11-12, Windows 11 Pro 32 GB): Kevin MacLeod-এর
"Local Forecast - Elevator" মিউট অবস্থায় 10 মিনিট বাজানোর শেষ 3 মিনিটে সব
প্রসেসের গড় প্রাইভেট ওয়ার্কিং সেট: MixMusic 0.5.10 (84 MB, 1টি প্রসেস,
সাইন আউট করা), YouTube Music চলা Chrome 147 (399 MB, 10টি প্রসেস, সাইন আউট
করা, একটি ট্যাব) এবং Spotify 1.3.9 (578 MB, 7টি প্রসেস, ভলিউম 0-এ সাইন ইন
করা, কারণ বাজাতে Spotify-তে লগইন লাগে)।

## তুলনা

[docs/features.md](docs/features.md) প্রতিটি এলাকা ধরে সব ফিচার তালিকাভুক্ত
করে, কোনটি কোন সংস্করণে এসেছে তা-সহ।

| ফিচার | MixMusic | Spotube | Pear Desktop | Feishin | Nuclear |
|---|---|---|---|---|---|
| আর্কিটেকচার / UI স্ট্যাক | Go + MyGo নেটিভ GPU UI + পিওর-Go ডিকোডার | Kotlin / Compose Multiplatform + Rust + GraalVM + vlcj | Electron 45 + SolidJS (YT Music ওয়েব র‍্যাপার) | Electron 43 + React 19 (MPV/Web) + Web/Docker | Tauri (Rust + React) |
| গানের সোর্স | YouTube Music, Spotify, লোকাল, Navidrome/Jellyfin, রেডিও | কেবল প্লাগইন (নিজের মেটাডেটা/অডিও প্লাগইন যোগ করুন) | কেবল YouTube Music | কেবল সেলফ-হোস্টেড (Navidrome, Jellyfin, OpenSubsonic) | কেবল প্লাগইন (নিজের মেটাডেটা/অডিও প্লাগইন যোগ করুন) |
| একীভূত সার্চ ও মিশ্র কিউ | হ্যাঁ (YT Music + Spotify + লোকাল + সার্ভার) | প্লাগইনের মাধ্যমে; প্লেয়ারে মিশ্র কিউ | না (কেবল YT Music) | না (একটি সক্রিয় সার্ভার) | প্লাগইনের মাধ্যমে; একটি সক্রিয় মেটাডেটা প্রোভাইডার |
| অ্যাকাউন্ট ছাড়া প্লেব্যাক | হ্যাঁ (YouTube Music বিল্ট-ইন) | হ্যাঁ (ইনস্টল করা প্লাগইনের ওপর নির্ভর করে) | হ্যাঁ (YT Music ওয়েবের মতোই) | না (সেলফ-হোস্টেড সার্ভারে লগইন লাগে) | হ্যাঁ (ইনস্টল করা প্লাগইনের ওপর নির্ভর করে) |
| শব্দে শব্দে সিঙ্ক করা লিরিক্স ও romaji/অনুবাদ | হ্যাঁ: শব্দে শব্দে, 9+ সোর্স, ডিভাইসেই romaji/রোমানাইজেশন, 47 ভাষার অনুবাদ | LRCLIB/প্লাগইনের মাধ্যমে সিঙ্ক করা লিরিক্স (ওয়ার্ড-সিঙ্ক নিশ্চিত নয়) | প্লাগইন: লাইন-সিঙ্ক (LRCLIB/Genius/Megalobiz/YTMusic) + রোমানাইজেশন | সিঙ্ক/সাধারণ (LRCLIB/Genius/NetEase ইত্যাদি) + Kuroshiro ফুরিগানা/romaji | প্লাগইন-চালিত: শব্দে শব্দে, ফুরিগানা/পিনয়িন, রোমানাইজেশন ও অনুবাদ |
| EQ / AutoEq / স্পেকট্রোগ্রাম | 10-ব্যান্ড (23 প্রিসেট), 8,800+ AutoEq, স্পেকট্রোগ্রাম, Exclusive, ASIO | 10-ব্যান্ড EQ + প্রিসেট, ক্রসফেড, লাউডনেস নর্ম (v6.2.0); AutoEq/স্পেকট্রোগ্রাম নেই | প্লাগইন: Web Audio EQ (`bass-booster` প্রিসেট); AutoEq/স্পেকট্রোগ্রাম নেই | 12-ব্যান্ড EQ (MPV/WebAudio); AutoEq/স্পেকট্রোগ্রাম নেই | Web Audio EQ প্লাগইন; AutoEq/স্পেকট্রোগ্রাম নেই |
| লেআউট / থিম / প্লাগইন | 5টি লেআউট, 15টি বিল্ট-ইন থিম, মার্কেটপ্লেস থিম ও JS প্লাগইন | 2টি বিল্ট-ইন থিম (Millennium, Modern) + ZIP থিম/আইকন প্যাক + Zipline JS প্লাগইন | কাস্টম CSS থিম + বিল্ট-ইন প্লাগইন টগল (SponsorBlock, ডাউনলোডার ইত্যাদি) | বিল্ট-ইন + কাস্টম JSON থিম (কেবল ডেস্কটপ); প্লাগইন স্টোর নেই | বেসিক + JSON থিম + থিম ও প্লাগইন স্টোর |
| কাস্টিং / একসঙ্গে শোনা / MCP | Cast (Chromecast/DLNA/FCast), বন্ধুদের সঙ্গে শোনা, রিমোট, stdio MCP | Jam সিঙ্কড রুম + আউটপুট পিকার; Cast/MCP নেই | `music-together` (PeerJS) + HTTP `api-server`; Cast/MCP নেই | DLNA কাস্টিং + ওয়েব রিমোট; একসঙ্গে শোনা/MCP নেই | Nuclear Jam LAN ফোন রিমোট + HTTP MCP + MPD সার্ভার; Cast নেই |
| লোকাল গানের ফাইল | হ্যাঁ (ফোল্ডার, ওয়াচ, ট্যাগ এডিট, ALAC/AIFF সহ 8টি ফরম্যাট) | হ্যাঁ (লোকাল ফাইল এক্সপ্লোরার + লোকাল প্লেলিস্ট/অ্যালবাম/শিল্পী) | না | না (কেবল সার্ভারে থাকা ফাইল) | বিল্ট-ইন লোকাল স্ক্যানার নিশ্চিত নয় |
| Android TV সহ প্ল্যাটফর্ম | macOS, Win (x64/Arm), Linux, Android, Android TV, iOS | Win x64, macOS (Arm/Intel), Linux, Android, iOS IPA (Android TV ম্যানিফেস্ট নেই) | Win, macOS, Linux (মোবাইল/টিভি নেই) | Win, macOS, Linux, Web/Docker (মোবাইল/টিভি নেই) | Win, macOS, Linux (মোবাইল/টিভি নেই) |
| লাইসেন্স | MIT বা GPL-3.0 (Windows বিল্ড: GPL-3.0) | AGPL-3.0-or-later | MIT | GPL-3.0 | AGPL-3.0 |

## এক নজরে

<p align="center">
  <img src="docs/look-glass.webp" alt="Glass লেআউটে MixMusic-এর দুটি উইন্ডো: মিশ্র প্লেলিস্ট ও নতুন গানের সারিসহ Home, পাশের প্যানেলে গানের মন্তব্য; এবং গানের কভারের চলমান রঙের উপরে শব্দে শব্দে জ্বলে ওঠা ফুল স্ক্রিন লিরিক্স, কভারের নিচে প্লেয়ার ও শব্দের মানের ব্যাজসহ।" />
</p>

<p align="center"><sub>Glass লেআউট: পাশে গানের মন্তব্যসহ Home, এবং চলমান কভারের উপরে ফুল স্ক্রিন লিরিক্স।</sub></p>

<p align="center">
  <img src="docs/look-listen.webp" alt="MixMusic-এর ক্লোজ-আপ: শব্দে শব্দে জ্বলে ওঠা সিঙ্ক করা লিরিক্স, প্রতিটি লাইনের নিচে romaji ও ইংরেজি অনুবাদ এবং সেগুলোর কন্ট্রোলসহ; Up next কিউ; ঢেউখেলানো প্রগ্রেস বারসহ Now Playing কন্ট্রোল; এবং লিরিক্স, কিউ, মন্তব্য, গতি, স্লিপ টাইমার, ভলিউম ও মিনি প্লেয়ারের জন্য প্লেয়ার বারের বোতাম।" />
</p>

<p align="center"><sub>romaji ও অনুবাদসহ শব্দে শব্দে জ্বলা লিরিক্স, আপনার নিজের কিউ এবং প্লেয়ারের বোতামগুলো।</sub></p>

<p align="center">
  <img src="docs/look-sound.webp" alt="MixMusic-এর ক্লোজ-আপ: প্রিসেট, Auto হেডরুম ও AutoEq হেডফোন প্রোফাইলসহ 10-ব্যান্ড Equalizer; Slowed + reverb, Nightcore ও 8D সাউন্ড মুড; সবসময় উপরে থাকা মিনি প্লেয়ার; এবং সাতটি লিরিক্স স্টাইল।" />
</p>

<p align="center"><sub>AutoEq সহ 10-ব্যান্ড ইকুয়ালাইজার, সাউন্ড মুড, মিনি প্লেয়ার এবং সাতটি লিরিক্স স্টাইল।</sub></p>

<p align="center">
  <img src="docs/look-yours.webp" alt="MixMusic-এর ক্লোজ-আপ: 15টি বিল্ট-ইন থিম; টাইপ করার সাথে সাথে সার্চের পরামর্শ; এবং প্রতিটি অ্যাকশন ও তার শর্টকাটসহ কমান্ড প্যালেট।" />
</p>

<p align="center"><sub>15টি বিল্ট-ইন থিম, টাইপ করতে করতে সার্চ এবং কমান্ড প্যালেট।</sub></p>

## ইনস্টল

[সর্বশেষ রিলিজ](https://github.com/fzn0x/mixmusic/releases/latest) থেকে আপনার সিস্টেমের ফাইলটি ডাউনলোড করুন। কোন ফাইলটি বেছে নেবেন, তা [Getting started](docs/getting-started.md) (ইংরেজিতে) বলে দেয়। [ওয়েবসাইটে](https://mixmusic.functionx.dev/bn/#download) macOS, Windows, Linux ও Android-এর প্রতিটির জন্য একটি বোতাম আছে, যা তার ফাইল ডাউনলোড করে। Android-এ `mixmusic-<version>-android.apk` সব ফোনে চলে।

MixMusic-এর জন্য macOS 13 বা তার পরের সংস্করণ লাগে, আর Linux-এ WebKitGTK 6.0 সহ GTK 4.14 লাগে: Ubuntu 24.04, Debian 13 এবং Fedora 40 বা তার পরের সংস্করণ, Ubuntu 22.04, Debian 12 বা Linux Mint 21 নয়। Flatpak নিজের লাইব্রেরি নিজেই সঙ্গে আনে।

প্যাকেজ ম্যানেজারও এটি ইনস্টল করতে এবং হালনাগাদ রাখতে পারে:

- **macOS**, Apple silicon বা Intel-এ, [Homebrew](https://brew.sh) দিয়ে:

  ```sh
  brew install --cask fzn0x/tap/mixmusic
  ```

- **Linux**, x86_64 বা arm64-এ, flakes চালু করা [Nix](https://nixos.org) দিয়ে। Nix main-এর সবচেয়ে নতুন সোর্স কোড থেকে MixMusic তৈরি করে, যা সর্বশেষ রিলিজের চেয়ে এগিয়ে, আর `nix profile upgrade` main অনুসরণ করে। `nix run github:fzn0x/mixmusic` ইনস্টল না করেই এটি চালু করে।

  ```sh
  nix profile install github:fzn0x/mixmusic
  ```

- **Android**, [Obtainium](https://github.com/ImranR98/Obtainium) দিয়ে, যা রিলিজের APK এবং সেগুলোর আপডেট ইনস্টল করে। আপনার ফোনে এই ব্যাজে ট্যাপ করুন:

  <a href="https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%22app.mixmusic%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2Ffzn0x%2Fmixmusic%22%2C%22author%22%3A%22fzn0x%22%2C%22name%22%3A%22MixMusic%22%2C%22additionalSettings%22%3A%22%7B%5C%22includePrereleases%5C%22%3Afalse%2C%5C%22apkFilterRegEx%5C%22%3A%5C%22-android-%28arm64-v8a%7Carmeabi-v7a%7Cx86_64%29%5C%5C%5C%5C.apk%24%5C%22%2C%5C%22autoApkFilterByArch%5C%22%3Atrue%7D%22%7D"><img src="docs/obtainium.png" width="161" height="48" alt="Get it on Obtainium" /></a>

  অথবা **Add app** বেছে নিন, App source URL-এ `https://github.com/fzn0x/mixmusic` দিন, আর **Filter links by regex**-এ নিচের লাইনটি দিন। তখন Obtainium আপনার ফোনের চিপের APK বেছে নেয় এবং TV-র APK বাদ দেয়।

  ```text
  -android-(arm64-v8a|armeabi-v7a|x86_64)\.apk$
  ```

- **Android**, [F-Droid](https://f-droid.org) দিয়ে, বা এর রিপোজিটরি পড়তে পারে এমন অন্য অ্যাপ দিয়ে। F-Droid-এ সেটিংস › রিপোজিটরি খুলুন, নিচের ঠিকানা দিয়ে MixMusic-এর নিজস্ব রিপোজিটরি যোগ করুন, তারপর MixMusic খুঁজুন। এরপর F-Droid প্রতিটি রিলিজ দেখায়। [শুরু করার নির্দেশিকায়](docs/getting-started.md#install) (ইংরেজিতে) স্ক্যান করার একটি কোড আছে।

  ```text
  https://mixmusic.functionx.dev/fdroid/repo?fingerprint=3D6FE8C1C678DEA97A8967DFFC47359D90D133B56DF4D212D060072A1D7083A8
  ```

## কমিউনিটি

যে কেউ মার্কেটপ্লেস থেকে, অর্থাৎ সাইডবারের স্টোর আইকন থেকে, কমিউনিটি থিম ও
প্লাগইন ইনস্টল করতে পারে, আর আপনিও নিজেরটি যোগ করতে পারেন।

### থিম

- **[থিম](https://mixmusic.functionx.dev/themes/)**: প্রতিটি বিল্ট-ইন ও কমিউনিটি থিম, নিজের চেহারায় আঁকা, প্রতিটির নিজের পাতা।
- **[একটি থিম বানান](https://mixmusic.functionx.dev/make-a-theme/)**: যেকোনো থিম থেকে শুরু করুন, ব্রাউজারে এর রং ও ফন্ট বদলান, বদলানোর সঙ্গে সঙ্গে এর কনট্রাস্ট যাচাই হয়, তারপর ডাউনলোড করুন।

### একটি থিম বানান

থিম হলো একটি `theme.json` ফাইল, যা রং, ফন্ট ও কোণ ঠিক করে, আর ব্যবহারকারীর
বেছে নেওয়া লেআউটে সেগুলো দেখা যায়।
[docs/themes.md](docs/themes.md) প্রতিটি টোকেন তালিকাভুক্ত করে এবং একটি
সম্পূর্ণ থিম দেখায়। নিজেরটি পরখ করতে এর ফোল্ডারটি থিম ফোল্ডারে রাখুন
(Settings › Appearance › open themes folder (সেটিংস › অ্যাপিয়ারেন্স › থিম
ফোল্ডার খুলুন)) এবং Settings › Appearance-এ এটি বেছে নিন।

### একটি প্লাগইন বানান

প্লাগইন হলো TypeScript বা JavaScript-এ লেখা ছোট একটি মডিউল, যা পেজ, কমান্ড,
ট্র্যাক অ্যাকশন ও উইজেট যোগ করে। [docs/plugins.md](docs/plugins.md) API
ডকুমেন্ট করে, আপনার এডিটরের জন্য এর [টাইপ](sdk/index.d.ts)সহ। কমিউনিটির
[sleep timer](community/plugins/sleep-timer) ও
[spectrum](community/plugins/spectrum) কাজ করা উদাহরণ।

### শেয়ার করুন

1. এই রিপোজিটরি ফর্ক করুন।
2. একটি ফোল্ডার যোগ করুন: থিমের জন্য `community/themes/<id>/`, এর
   `theme.json` সহ, অথবা প্লাগইনের জন্য `community/plugins/<id>/`, এর
   `plugin.json` ও `index.ts` সহ।
3. চালান `bun install`, `bun run build:plugins`, `go run ./tools/registry`
   এবং `go run ./tools/registry -check`।
4. একটি স্ক্রিনশটসহ পুল রিকোয়েস্ট খুলুন।

মার্জ হয়ে গেলে CI এটি
[registry ব্রাঞ্চে](https://github.com/fzn0x/mixmusic/tree/registry) প্রকাশ
করে, আর তা সবার মার্কেটপ্লেসে দেখা যায়।
[community/README.md](community/README.md)-এ বিস্তারিত আছে।

## অ্যাক্সেসিবিলিটি

MixMusic-এর লক্ষ্য WCAG 2.2 AA। প্রতিটি কন্ট্রোলের স্ক্রিন রিডারের জন্য একটি নাম
আছে আর কিবোর্ড দিয়ে সেখানে যাওয়া যায়, উইন্ডো ২০০% পর্যন্ত বড় হয়, আর আপনার সিস্টেম
কম নড়াচড়া চাইলে অ্যানিমেশন থেমে থাকে। MixMusic এখনও পুরোপুরি সেখানে পৌঁছায়নি:
[অ্যাক্সেসিবিলিটি](docs/accessibility.md) পাতায় আছে কী কাজ করে, কী এখনও করে না, আর শুধু শুনে কীভাবে
শুরু করবেন। কিছু আপনাকে MixMusic ব্যবহারে বাধা দিলে [আমাদের জানান](https://github.com/fzn0x/mixmusic/issues/new?template=accessibility.yml)।

## কৃতজ্ঞতা

MixMusic এই প্রজেক্টগুলোর ওপর দাঁড়িয়ে আছে:

- **[MyGo](https://github.com/egoist/mygo),** যে ডেস্কটপ ফ্রেমওয়ার্ক দিয়ে
  MixMusic বানানো। MixMusic MyGo-র নেটিভ UI ব্যবহার করে: MyGo প্রতিটি উইন্ডো
  নিজেই Go-তে আঁকে, ওয়েবভিউ ছাড়া, পেজ ও প্লেয়ার বার থেকে মিনি প্লেয়ার পর্যন্ত।
  এর কমান্ড লাইন অ্যাপটি প্যাকেজ করে, ইনস্টলার সহ এবং সাইন করা আপডেটসহ, যা
  থেকে অ্যাপ নিজে আপডেট হয়।
- **[Go](https://go.dev),** অ্যাপের ভাষা, সঙ্গে
  [purego](https://github.com/ebitengine/purego), যা cgo ছাড়াই সিস্টেমের
  লাইব্রেরি কল করে, এবং [golang.org/x/image](https://pkg.go.dev/golang.org/x/image)
  ও [golang.org/x/text](https://pkg.go.dev/golang.org/x/text)।
- **[Sobek](https://github.com/grafana/sobek),** যে JavaScript ইঞ্জিনে
  প্রতিটি প্লাগইন চলে।
- **[Nix](https://nixos.org),** যা রিলিজ বিল্ডের টুলগুলো পিন করে এবং
  সোর্স থেকে Linux-এর জন্য MixMusic বিল্ড করে।
- **[GoReleaser](https://goreleaser.com),** যা রিলিজ প্রকাশ করে, এবং এর
  [nFPM](https://nfpm.goreleaser.com), যা RPM প্যাকেজ বানায়।
- **[Bun](https://bun.sh),** যা বিল্ড চালায়, এবং
  **[TypeScript](https://www.typescriptlang.org),** যা প্লাগইন কম্পাইল করে ও
  প্লাগইন SDK-র টাইপ যাচাই করে।
- **[Zola](https://www.getzola.org),** যা ওয়েবসাইট বিল্ড করে।
- **[NSIS](https://nsis.sourceforge.io),** যা Windows ইনস্টলার বানায়, এবং
  [appimagetool](https://github.com/AppImage/appimagetool), AppImage-গুলো।
- **[yt-dlp](https://github.com/yt-dlp/yt-dlp),** যা সেসব গানের অডিও খুঁজে
  দেয় যা MixMusic নিজে খুঁজে পায় না।
- **[SponsorBlock](https://sponsor.ajay.app),** YouTube ভিডিওর অংশগুলোর
  ওপেন, ক্রাউডসোর্সড ডেটাবেস, Ajay Ramachandran ও এর অবদানকারীদের তৈরি,
  যার চিহ্নিত অংশ আপনি চাইলে MixMusic বাদ দেয়। Uses SponsorBlock data
  licensed under
  [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/)
  from https://sponsor.ajay.app/.
- **[Better Lyrics](https://betterlyrics.org),** যার সেবা শব্দে শব্দে সিঙ্ক
  করা লিরিক্স রাখে।
- **[Unison](https://unison.betterlyrics.org),** লিরিক্সের ওপেন, ক্রাউডসোর্সড
  ডেটাবেস, Unison Community License-এর অধীনে, এবং **[LRCLIB](https://lrclib.net),** সিঙ্ক করা
  লিরিক্সের ওপেন ডেটাবেস।
- **[kagome](https://github.com/ikawaha/kagome),** জাপানি মর্ফোলজিক্যাল
  অ্যানালাইজার, যা লিরিক্সের কানজি পড়ে তার romaji-র জন্য, সঙ্গে
  [kagome-dict](https://github.com/ikawaha/kagome-dict)-এর IPA অভিধান,
  mecab-ipadic থেকে বানানো, যা romaji প্রথমবার চালু করলে MixMusic ডাউনলোড
  করে।
- **[libopus](https://opus-codec.org),** যার ডিকোডারের পোর্ট হলো Opus
  ডিকোডার, এবং **[SharpJaad](https://github.com/jimm98y/SharpJaad),**
  [JAAD](https://sourceforge.net/projects/jaadec/)-এর C# পোর্ট, যা থেকে AAC
  ডিকোডার উদ্ভূত।
- **[Chromium](https://www.chromium.org)-এর** Web Audio, যার biquad,
  DynamicsCompressor ও AnalyserNode-এর পোর্ট হলো ইকুয়ালাইজারের ফিল্টার,
  ভলিউম লেভেলিং ও ভিজ্যুয়ালাইজার।
- **[AutoEq](https://github.com/jaakkopasanen/AutoEq),** Jaakko Pasanen ও এর
  অবদানকারীদের তৈরি, যার প্রোফাইল হেডফোনের সাউন্ড সংশোধন করে,
  [Equalizer APO](https://sourceforge.net/projects/equalizerapo/)-র ফরম্যাটে।
- **[go-mp3](https://github.com/hajimehoshi/go-mp3)** ও
  **[jfreymuth/vorbis](https://github.com/jfreymuth/vorbis),** যা আপনার
  কম্পিউটারের MP3 ও Vorbis ফাইল ডিকোড করে, এবং
  **[Xiph.Org](https://xiph.org),** যার FLAC ও Ogg `flac` ও `ogg` পড়ে।
- **[FFmpeg](https://ffmpeg.org),** যার সঙ্গে ডিকোডারগুলোর টেস্ট তুলনা করে।
- **[Selawik](https://github.com/microsoft/Selawik),**
  **[Quicksand](https://github.com/andrew-paglinawan/QuicksandFamily),**
  **[Roboto Flex](https://github.com/googlefonts/roboto-flex),**
  **[Archivo](https://github.com/Omnibus-Type/Archivo)** ও
  **[Inter](https://github.com/rsms/inter),** উইন্ডোগুলোর
  টাইপফেস।
- **[Material Color Utilities](https://github.com/material-foundation/material-color-utilities),**
  যার HCT কালার সায়েন্সের পোর্ট হলো Material থিমগুলোর রং।
- **[FCast](https://docs.fcast.org),** যে উন্মুক্ত প্রোটোকল দিয়ে MixMusic FCast
  রিসিভারে বাজায়। MixMusic তার একটি স্বাধীন বাস্তবায়ন, এবং FUTO-র সঙ্গে যুক্ত
  নয়; FCast FUTO-র নিবন্ধিত ট্রেডমার্ক।
- **[Kevin MacLeod](https://incompetech.com),** যার সংগীত,
  [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)-এর অধীনে,
  ওয়েবসাইটে বাজে।

[Credits](docs/credits.md) প্রতিটি প্রজেক্ট, গবেষণাপত্র ও স্ট্যান্ডার্ডের নাম
বলে, যার ওপর MixMusic দাঁড়িয়ে আছে।

## অবদান রাখা

ফিক্স, ফিচার, থিম, প্লাগইন ও বাগ রিপোর্ট সবই স্বাগত।

- **সমস্যা জানান** Settings › About › report a problem (সেটিংস › সম্পর্কে ›
  সমস্যা জানান) থেকে। এটি আপনার সংস্করণ, সিস্টেম, থিম ও প্লাগইন ভরা একটি
  নতুন GitHub issue খোলে। অথবা নিজে [একটি issue খুলুন](https://github.com/fzn0x/mixmusic/issues/new)।
- **পরিবর্তন পাঠান** পুল রিকোয়েস্ট হিসেবে। [CONTRIBUTING.md](CONTRIBUTING.md)
  ব্যাখ্যা করে কোন চেক চালাতে হবে, কমিটের ধরন, এবং মানুষের চোখে পড়ার মতো
  পরিবর্তনে যে চেঞ্জলগ এন্ট্রি লাগে তা।
- **থিম বা প্লাগইন শেয়ার করুন:** দেখুন [কমিউনিটি](#কমিউনিটি)।
- **নিরাপত্তা দুর্বলতা জানান** গোপনে, যেভাবে [SECURITY.md](SECURITY.md)
  বলে।

অংশ নেওয়া সবাই [আচরণবিধি](CODE_OF_CONDUCT.md) মেনে চলেন।
[CONTRIBUTORS.md](CONTRIBUTORS.md) সেই মানুষদের ধন্যবাদ জানায় যাদের কোড, ধারণা
ও রিপোর্ট MixMusic-কে গড়েছে।

## লাইসেন্স

MixMusic দ্বৈত-লাইসেন্সযুক্ত: এটি ব্যবহার করুন [MIT লাইসেন্স](LICENSE-MIT)
অথবা [GNU General Public License, সংস্করণ 3](LICENSE-GPL)-এর অধীনে, যেটি
আপনার পছন্দ। অবদান দুটির অধীনেই গৃহীত হয়। `fonts`-এর টাইপফেসগুলো SIL Open
Font License-এর অধীনে: [Selawik-এরটি](fonts/OFL.txt),
[Quicksand-এরটি](fonts/quicksand-OFL.txt),
[Roboto Flex-এরটি](fonts/robotoflex-OFL.txt),
[Archivo-এরটি](fonts/archivo-OFL.txt) এবং
[Inter-এরটি](fonts/interdisplay-OFL.txt)। Opus ডিকোডার libopus-এর পোর্ট, [এর BSD
লাইসেন্সের](opus/LICENSE.libopus) অধীনে, AAC ডিকোডার SharpJaad থেকে উদ্ভূত,
[এর MIT লাইসেন্সের](aac/LICENSE.sharpjaad) অধীনে, আর HCT কালার সায়েন্স
Material Color Utilities-এর পোর্ট, [এর Apache লাইসেন্সের](internal/hct/LICENSE.material-color-utilities)
অধীনে। অন্য অংশগুলো তাদের উৎসের লাইসেন্স ধরে রাখে, যেমন Chromium-এর Web
Audio-র ফিল্টার, go-mp3, jfreymuth/vorbis, kagome ও Unihan ডেটা:
[License](docs/license.md) প্রতিটির তালিকা দেয়।

Windows-এর জন্য MixMusic-এর বিল্ডে এমন একটি প্যাকেজ আছে যা শুধু GPL,
সংস্করণ 3-এর অধীনে, তাই এই বিল্ডগুলো সামগ্রিকভাবে GPL, সংস্করণ 3-এর অধীনে:
[License](docs/license.md) জানায় কোন প্যাকেজ, আর সেটি ছাড়া কীভাবে বিল্ড করতে
হয়।

MixMusic Spotify বা Google-এর সঙ্গে সম্পর্কিত নয়, তাদের দ্বারা সমর্থিত বা
পৃষ্ঠপোষকতাপ্রাপ্তও নয়। এই সার্ভিসগুলো তাদের ব্যবহারকারীদের যা দেয়, এটি
সেই সার্ভিসগুলোর নিজস্ব ইন্টারফেসের মাধ্যমে তা-ই বাজায়; তাদের শর্ত যতটা
অনুমতি দেয় সেভাবেই ব্যবহার করুন। Spotify ও YouTube Music তাদের মালিকদের
ট্রেডমার্ক।

## স্টার ইতিহাস

<a href="https://www.star-history.com/#fzn0x/mixmusic&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
    <img alt="স্টার ইতিহাসের চার্ট" src="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
  </picture>
</a>

## অবদানকারী

যাঁদের কোড, থিম, প্লাগইন, অনুবাদ, ধারণা ও বাগ রিপোর্ট MixMusic-কে গড়ে
তুলেছে, তাঁদের সবাইকে আন্তরিক ধন্যবাদ। পূর্ণ তালিকার জন্য দেখুন
[CONTRIBUTORS.md](CONTRIBUTORS.md)।

<a href="https://github.com/fzn0x/mixmusic/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=fzn0x/mixmusic" alt="MixMusic অবদানকারীরা" />
</a>
