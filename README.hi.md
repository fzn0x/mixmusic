<p align="center"><a href="README.md">English</a> · <strong>हिन्दी</strong> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.id.md">Bahasa Indonesia</a> · <a href="README.ur.md">اردو</a> · <a href="README.ha.md">Hausa</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.bn.md">বাংলা</a> · <a href="README.ru.md">Русский</a> · <a href="README.am.md">አማርኛ</a></p>

<p align="center">
  <img src="brand/icon.png" width="112" height="112" alt="MixMusic का आइकन: काले रंग पर दो गुलाबी छल्ले और एक प्ले बटन" />
</p>

<h1 align="center">MixMusic</h1>

<p align="center"><strong>YouTube Music और Spotify के लिए एक ही प्लेयर।</strong></p>

<p align="center">macOS, Windows, Linux, Android, iPhone और iPad के लिए YouTube Music और Spotify क्लाइंट। YouTube Music बिना अकाउंट के चलता है। एक सर्च, एक क्यू, मिली-जुली playlist, सिंक होने वाले lyrics, पॉडकास्ट, आपकी अपनी संगीत फ़ाइलें, कास्टिंग, थीम और प्लगइन।</p>

<p align="center"><sub>यह <a href="README.md">अंग्रेज़ी README</a> का अनुवाद है। जहाँ दोनों में फ़र्क़ हो, वहाँ अंग्रेज़ी वाला ताज़ा और सही है।</sub></p>

<p align="center">
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml/badge.svg" alt="वेबसाइट" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases/latest"><img src="https://img.shields.io/github/v/release/fzn0x/mixmusic" alt="नवीनतम रिलीज़" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases"><img src="https://img.shields.io/github/downloads/fzn0x/mixmusic/total" alt="डाउनलोड" /></a>
  <a href="https://pkg.go.dev/github.com/fzn0x/mixmusic"><img src="https://pkg.go.dev/badge/github.com/fzn0x/mixmusic.svg" alt="Go Reference" /></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/fzn0x/mixmusic" alt="Go का संस्करण" /></a>
  <a href="https://awesomemygo.dev/apps/mixmusic"><img src="https://awesomemygo.dev/badge.svg" height="20" alt="Awesome MyGo में सूचीबद्ध" /></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20iOS-lightgrey" alt="macOS, Windows, Linux, Android, iPhone और iPad" />
  <a href="#लाइसेंस"><img src="https://img.shields.io/badge/license-MIT%20or%20GPL--3.0-blue" alt="MIT या GPL-3.0" /></a>
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/313095?utm_source=trendshift-badge&amp;utm_medium=badge&amp;utm_campaign=badge-trendshift-313095" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/trendshift/repositories/313095/daily?language=Go" alt="fzn0x%2Fmixmusic | Trendshift" width="250" height="55"/></a>
  <a href="https://mixmusic.functionx.dev/make-a-theme/"><img src="docs/make-a-theme-badge.svg" alt="अपने ब्राउज़र में MixMusic के लिए थीम बनाएँ" width="250" height="55"/></a>
</p>

<p align="center">
  <a href="https://mixmusic.functionx.dev/">वेबसाइट</a> ·
  <a href="https://github.com/fzn0x/mixmusic/releases/latest">डाउनलोड</a> ·
  <a href="https://mixmusic.functionx.dev/docs/">दस्तावेज़</a> ·
  <a href="docs/features.md">हर सुविधा</a> ·
  <a href="CHANGELOG.md">बदलावों की सूची</a>
</p>

<p align="center">
  <img src="docs/banner.webp" alt="Android और डेस्कटॉप पर MixMusic, जिसमें Android होम के साथ डेस्कटॉप अभी चल रहा है दिख रहा है, Glass लेआउट में शब्द-दर-शब्द सिंक होने वाले lyrics, romaji, अंग्रेज़ी अनुवाद, लाइव स्पेक्ट्रम, Up next क्यू और लहराती प्रोग्रेस बार के साथ।" />
</p>

<p align="center"><sub>Android होम के साथ डेस्कटॉप अभी चल रहा है, शब्द-दर-शब्द lyrics, romaji, अनुवाद और लहराती प्रोग्रेस बार के साथ (डेमो प्रोफ़ाइल)।</sub></p>

## विषय-सूची

- [MixMusic क्यों](#mixmusic-क्यों)
- [तुलना](#तुलना)
- [एक नज़र](#एक-नज़र)
- [इंस्टॉल करें](#इंस्टॉल-करें)
- [समुदाय](#समुदाय)
  - [थीम बनाएँ](#थीम-बनाएँ)
  - [प्लगइन बनाएँ](#प्लगइन-बनाएँ)
  - [इसे साझा करें](#इसे-साझा-करें)
- [सुलभता](#सुलभता)
- [श्रेय](#श्रेय)
- [योगदान करें](#योगदान-करें)
- [लाइसेंस](#लाइसेंस)
- [स्टार इतिहास](#स्टार-इतिहास)
- [योगदानकर्ता](#योगदानकर्ता)

## MixMusic क्यों

अगर आपका संगीत YouTube Music और Spotify में बँटा है, तो आमतौर पर आपको दो ऐप चाहिए होते हैं, जिनमें दो सर्च, दो क्यू और दो लाइब्रेरी होती हैं। MixMusic दोनों सेवाओं को एक ही नेटिव प्लेयर में ले आता है, आपकी लोकल फ़ाइलों, सेल्फ-होस्ट किए गए सर्वर और रेडियो के साथ।

| सुविधा | MixMusic | YouTube Music | Spotify Desktop |
|---|---|---|---|
| सेवाएँ और एकीकृत क्यू | एक ही क्यू में YouTube Music, Spotify, लोकल फ़ाइलें, Navidrome/Jellyfin और रेडियो | केवल YouTube Music | केवल Spotify + लोकल फ़ाइलें |
| अकाउंट की ज़रूरत | YouTube Music के लिए नहीं; Spotify और लाइब्रेरी के लिए वैकल्पिक | सामान्य वेब प्लेबैक के लिए नहीं; लाइब्रेरी/mix के लिए Google अकाउंट (Free में विज्ञापन) | हाँ (Free में विज्ञापन; lossless और ऑफ़लाइन के लिए Premium) |
| मेमोरी और आर्किटेक्चर | नेटिव Go/MyGo GPU UI; 84 MB मापा गया* | ब्राउज़र/Chromium PWA; 399 MB मापा गया* | Chromium/CEF डेस्कटॉप ऐप; 578 MB मापा गया* |
| सिंक होने वाले lyrics और अनुवाद | हाँ: शब्द-दर-शब्द, 9+ स्रोत, 47 भाषाओं में अनुवाद, romaji/romanization | सिंक होने वाले lyrics; चुनिंदा जगहों पर अनुवाद (Premium) | सिंक होने वाले lyrics; आधिकारिक अनुवाद केवल मोबाइल पर |
| इक्वलाइज़र और आवाज़ | 10-बैंड EQ (23 प्रीसेट), 8,800+ AutoEq, DSP, Exclusive मोड, Windows ASIO, स्पेक्ट्रोग्राम | कोई बिल्ट-इन डेस्कटॉप/PWA EQ नहीं | बिल्ट-इन डेस्कटॉप EQ (केवल लोकल प्लेबैक, Connect नहीं) |
| लेआउट / थीम / प्लगइन | 5 लेआउट, 15 बिल्ट-इन थीम, समुदाय की थीम और JS प्लगइन | नहीं | नहीं |
| भाषाएँ और RTL | 67 (EN + 66; 65 मशीनी अनुवाद); 4 RTL (AR/HE/FA/UR) | Google अकाउंट से दर्जनों; पूरा RTL | दर्जनों; RTL समर्थित |
| कास्टिंग और साथ में सुनना | Cast (Chromecast/DLNA/FCast) + दोस्तों के साथ P2P सुनना | नेटिव Google Cast; नेटिव साथ में सुनना नहीं | Spotify Connect + Jam (मोबाइल से शुरू, डेस्कटॉप जुड़ता है) |
| गोपनीयता और टेलीमेट्री | अपना कोई अकाउंट, सर्वर, analytics या telemetry नहीं | Google अकाउंट ट्रैकिंग और Free में विज्ञापन | अकाउंट टेलीमेट्री, सुनने का analytics और Free में विज्ञापन |
| प्लेटफ़ॉर्म | macOS, Windows, Linux, Android, Android TV, iOS/iPadOS | Web/PWA (डेस्कटॉप/ChromeOS), मोबाइल और TV ऐप | Windows, macOS, Linux, मोबाइल और TV ऐप |
| लाइसेंस | MIT या GPL-3.0 (Windows बिल्ड: ASIO के कारण GPL-3.0) | प्रॉप्राइटरी | प्रॉप्राइटरी |

\*मेमोरी बेंचमार्क (2026-11-12, Windows 11 Pro 32 GB): Kevin MacLeod के "Local Forecast - Elevator" के 10 मिनट के म्यूट प्लेबैक के आखिरी 3 मिनट में सभी प्रोसेस का औसत प्राइवेट वर्किंग सेट: MixMusic 0.5.10 (84 MB, 1 प्रोसेस, साइन आउट), YouTube Music चला रहा Chrome 147 (399 MB, 10 प्रोसेस, साइन आउट, एक टैब), और Spotify 1.3.9 (578 MB, 7 प्रोसेस, वॉल्यूम 0 पर साइन इन, क्योंकि Spotify चलाने के लिए लॉगिन ज़रूरी है)।

## तुलना

[docs/features.md](docs/features.md) हर सुविधा को हिस्से-हिस्से में सूचीबद्ध करता है, साथ ही यह भी कि हर सुविधा किस संस्करण में आई।

| सुविधा | MixMusic | Spotube | Pear Desktop | Feishin | Nuclear |
|---|---|---|---|---|---|
| आर्किटेक्चर / UI स्टैक | Go + MyGo नेटिव GPU UI + प्योर-Go डिकोडर | Kotlin / Compose Multiplatform + Rust + GraalVM + vlcj | Electron 45 + SolidJS (YT Music वेब रैपर) | Electron 43 + React 19 (MPV/Web) + Web/Docker | Tauri (Rust + React) |
| संगीत स्रोत | YouTube Music, Spotify, लोकल, Navidrome/Jellyfin, रेडियो | केवल प्लगइन (अपने मेटाडेटा/ऑडियो प्लगइन जोड़ें) | केवल YouTube Music | केवल सेल्फ-होस्ट किए गए (Navidrome, Jellyfin, OpenSubsonic) | केवल प्लगइन (अपने मेटाडेटा/ऑडियो प्लगइन जोड़ें) |
| एकीकृत सर्च और मिली-जुली क्यू | हाँ (YT Music + Spotify + लोकल + सर्वर) | प्लगइन के ज़रिए; प्लेयर में मिली-जुली क्यू | नहीं (केवल YT Music) | नहीं (एक बार में एक सक्रिय सर्वर) | प्लगइन के ज़रिए; एक बार में एक सक्रिय मेटाडेटा प्रदाता |
| बिना अकाउंट के प्लेबैक | हाँ (YouTube Music बिल्ट-इन) | हाँ (इंस्टॉल किए गए प्लगइन पर निर्भर) | हाँ (YT Music वेब जैसा ही) | नहीं (सेल्फ-होस्ट सर्वर लॉगिन ज़रूरी) | हाँ (इंस्टॉल किए गए प्लगइन पर निर्भर) |
| शब्द-दर-शब्द सिंक होने वाले lyrics और romaji/अनुवाद | हाँ: शब्द-दर-शब्द, 9+ स्रोत, डिवाइस पर romaji/romanization, 47 भाषाओं में अनुवाद | LRCLIB/प्लगइन से सिंक lyrics (शब्द-दर-शब्द सिंक की पुष्टि नहीं) | प्लगइन: लाइन-सिंक (LRCLIB/Genius/Megalobiz/YTMusic) + romanization | सिंक/सादा (LRCLIB/Genius/NetEase/आदि) + Kuroshiro furigana/romaji | प्लगइन आधारित: शब्द-दर-शब्द, furigana/pinyin, romanization और अनुवाद |
| EQ / AutoEq / स्पेक्ट्रोग्राम | 10-बैंड (23 प्रीसेट), 8,800+ AutoEq, स्पेक्ट्रोग्राम, Exclusive, ASIO | 10-बैंड EQ + प्रीसेट, क्रॉसफ़ेड, लाउडनेस नॉर्मलाइज़ेशन (v6.2.0); AutoEq/स्पेक्ट्रोग्राम नहीं | प्लगइन: Web Audio EQ (`bass-booster` प्रीसेट); AutoEq/स्पेक्ट्रोग्राम नहीं | 12-बैंड EQ (MPV/WebAudio); AutoEq/स्पेक्ट्रोग्राम नहीं | Web Audio EQ प्लगइन; AutoEq/स्पेक्ट्रोग्राम नहीं |
| लेआउट / थीम / प्लगइन | 5 लेआउट, 15 बिल्ट-इन थीम, मार्केटप्लेस थीम और JS प्लगइन | 2 बिल्ट-इन थीम (Millennium, Modern) + ZIP थीम/आइकन पैक + Zipline JS प्लगइन | कस्टम CSS थीम + बिल्ट-इन प्लगइन टॉगल (SponsorBlock, डाउनलोडर, आदि) | बिल्ट-इन + कस्टम JSON थीम (केवल डेस्कटॉप); प्लगइन स्टोर नहीं | बेसिक + JSON थीम + थीम और प्लगइन स्टोर |
| कास्टिंग / साथ में सुनना / MCP | Cast (Chromecast/DLNA/FCast), दोस्तों के साथ सुनें, रिमोट, stdio MCP | Jam सिंक रूम + आउटपुट पिकर; Cast/MCP नहीं | `music-together` (PeerJS) + HTTP `api-server`; Cast/MCP नहीं | DLNA कास्टिंग + वेब रिमोट; साथ में सुनना/MCP नहीं | Nuclear Jam LAN फ़ोन रिमोट + HTTP MCP + MPD सर्वर; Cast नहीं |
| लोकल संगीत फ़ाइलें | हाँ (फ़ोल्डर, वॉच, टैग एडिट, ALAC/AIFF सहित 9 फ़ॉर्मैट) | हाँ (लोकल फ़ाइल एक्सप्लोरर + लोकल playlist/एल्बम/कलाकार) | नहीं | नहीं (केवल सर्वर पर रखी फ़ाइलें) | किसी बिल्ट-इन लोकल स्कैनर की पुष्टि नहीं |
| प्लेटफ़ॉर्म (Android TV समेत) | macOS, Win (x64/Arm), Linux, Android, Android TV, iOS | Win x64, macOS (Arm/Intel), Linux, Android, iOS IPA (Android TV मैनिफ़ेस्ट नहीं) | Win, macOS, Linux (मोबाइल/TV नहीं) | Win, macOS, Linux, Web/Docker (मोबाइल/TV नहीं) | Win, macOS, Linux (मोबाइल/TV नहीं) |
| लाइसेंस | MIT या GPL-3.0 (Windows बिल्ड: GPL-3.0) | AGPL-3.0-or-later | MIT | GPL-3.0 | AGPL-3.0 |

## एक नज़र

<p align="center">
  <img src="docs/look-glass.webp" alt="Glass लेआउट में MixMusic की दो विंडो: मिली-जुली playlist और नए गानों की कतारों वाला होम, जिसके बगल के पैनल में गाने की टिप्पणियाँ हैं; और फ़ुल-स्क्रीन lyrics, जो गाने के कवर के चलते रंगों पर शब्द-दर-शब्द जगमगाते हैं, और कवर के नीचे प्लेयर और आवाज़ की क्वालिटी का बैज।" />
</p>

<p align="center"><sub>Glass लेआउट: बगल में गाने की टिप्पणियों के साथ होम, और चलते कवर पर फ़ुल-स्क्रीन lyrics।</sub></p>

<p align="center">
  <img src="docs/look-listen.webp" alt="MixMusic के क्लोज़-अप: शब्द-दर-शब्द जगमगाते सिंक होने वाले lyrics, हर पंक्ति के नीचे romaji और अंग्रेज़ी अनुवाद व उनके कंट्रोल के साथ; Up next क्यू; लहराती प्रोग्रेस बार वाले अभी चल रहा है के कंट्रोल; और lyrics, क्यू, टिप्पणियों, गति, स्लीप टाइमर, वॉल्यूम और मिनी प्लेयर के प्लेयर बार बटन।" />
</p>

<p align="center"><sub>romaji और अनुवाद के साथ शब्द-दर-शब्द जगमगाते lyrics, आपकी अपनी क्यू, और प्लेयर के बटन।</sub></p>

<p align="center">
  <img src="docs/look-sound.webp" alt="MixMusic के क्लोज़-अप: प्रीसेट, Auto हेडरूम और AutoEq हेडफ़ोन प्रोफ़ाइल वाला 10-बैंड इक्वलाइज़र; Slowed + reverb, Nightcore और 8D साउंड मूड; हमेशा सबसे ऊपर रहने वाला मिनी प्लेयर; और सात lyrics स्टाइल।" />
</p>

<p align="center"><sub>AutoEq वाला 10-बैंड इक्वलाइज़र, साउंड मूड, मिनी प्लेयर और सात lyrics स्टाइल।</sub></p>

<p align="center">
  <img src="docs/look-yours.webp" alt="MixMusic के क्लोज़-अप: 15 बिल्ट-इन थीम; टाइप करते ही सर्च सुझाव; और हर एक्शन व उसके शॉर्टकट के साथ कमांड पैलेट।" />
</p>

<p align="center"><sub>15 बिल्ट-इन थीम, टाइप करते ही सर्च, और कमांड पैलेट।</sub></p>

## इंस्टॉल करें

[नवीनतम रिलीज़](https://github.com/fzn0x/mixmusic/releases/latest) से अपने सिस्टम के लिए फ़ाइल डाउनलोड करें। कौन-सी फ़ाइल चुनें, यह [Getting started](docs/getting-started.md) (अंग्रेज़ी में) बताता है। [वेबसाइट](https://mixmusic.functionx.dev/hi/#download) पर macOS, Windows, Linux और Android में से हर एक के लिए एक बटन है, जो उसकी फ़ाइल डाउनलोड करता है। Android पर `mixmusic-<version>-android.apk` हर फ़ोन पर चलता है।

MixMusic को macOS 13 या उससे नया चाहिए, और Linux पर WebKitGTK 6.0 के साथ GTK 4.14: Ubuntu 24.04, Debian 13 और Fedora 40 या उससे नए, Ubuntu 22.04, Debian 12 या Linux Mint 21 नहीं। Flatpak अपनी लाइब्रेरी खुद साथ लाता है।

पैकेज मैनेजर भी इसे इंस्टॉल कर सकता है और अपडेट रख सकता है:

- **macOS**, Apple silicon या Intel पर, [Homebrew](https://brew.sh) से:

  ```sh
  brew install --cask fzn0x/tap/mixmusic
  ```

- **Linux**, x86_64 या arm64 पर, flakes चालू किए हुए [Nix](https://nixos.org) से। Nix, MixMusic को main के सबसे नए सोर्स से बनाता है, जो नवीनतम रिलीज़ से आगे है, और `nix profile upgrade` main के साथ चलता है। `nix run github:fzn0x/mixmusic` इसे इंस्टॉल किए बिना चलाता है।

  ```sh
  nix profile install github:fzn0x/mixmusic
  ```

- **Android**, [Obtainium](https://github.com/ImranR98/Obtainium) से, जो रिलीज़ के APK और उनके अपडेट इंस्टॉल करता है। अपने फ़ोन पर इस बैज पर टैप करें:

  <a href="https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%22app.mixmusic%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2Ffzn0x%2Fmixmusic%22%2C%22author%22%3A%22fzn0x%22%2C%22name%22%3A%22MixMusic%22%2C%22additionalSettings%22%3A%22%7B%5C%22includePrereleases%5C%22%3Afalse%2C%5C%22apkFilterRegEx%5C%22%3A%5C%22-android-%28arm64-v8a%7Carmeabi-v7a%7Cx86_64%29%5C%5C%5C%5C.apk%24%5C%22%2C%5C%22autoApkFilterByArch%5C%22%3Atrue%7D%22%7D"><img src="docs/obtainium.png" width="161" height="48" alt="Get it on Obtainium" /></a>

  या **Add app** चुनें, App source URL में `https://github.com/fzn0x/mixmusic` डालें, और **Filter links by regex** में नीचे की पंक्ति लिखें। फिर Obtainium आपके फ़ोन की चिप वाला APK चुनता है और TV वाले APK छोड़ देता है।

  ```text
  -android-(arm64-v8a|armeabi-v7a|x86_64)\.apk$
  ```

- **Android**, [F-Droid](https://f-droid.org) से, या उसके रिपॉज़िटरी पढ़ने वाले किसी और ऐप से। F-Droid में सेटिंग › रिपॉज़िटरी खोलें, नीचे दिए पते से MixMusic का अपना रिपॉज़िटरी जोड़ें, और MixMusic खोजें। इसके बाद F-Droid हर रिलीज़ की पेशकश करता है। [शुरुआती गाइड](docs/getting-started.md#install) (अंग्रेज़ी में) में स्कैन करने के लिए एक कोड है।

  ```text
  https://mixmusic.functionx.dev/fdroid/repo?fingerprint=3D6FE8C1C678DEA97A8967DFFC47359D90D133B56DF4D212D060072A1D7083A8
  ```

## समुदाय

कोई भी मार्केटप्लेस से समुदाय की थीम और प्लगइन इंस्टॉल कर सकता है, जो साइडबार में
स्टोर का आइकन है, और आप अपनी भी जोड़ सकते हैं।

### थीम

- **[थीम](https://mixmusic.functionx.dev/themes/)**: हर बिल्ट-इन और समुदाय की थीम, अपने ही रूप में बनी हुई, हर एक का अपना पेज।
- **[थीम बनाएँ](https://mixmusic.functionx.dev/make-a-theme/)**: किसी भी थीम से शुरू करें, ब्राउज़र में उसके रंग और फ़ॉन्ट बदलें, बदलते समय ही उसका कंट्रास्ट जाँचा जाता है, फिर उसे डाउनलोड करें।

### थीम बनाएँ

थीम एक `theme.json` फ़ाइल है जो रंग, फ़ॉन्ट और कोने तय करती है, जो उपयोगकर्ता के
चुने लेआउट में दिखते हैं। [docs/themes.md](docs/themes.md) हर टोकन गिनाता है और
एक पूरी थीम दिखाता है। अपनी थीम आज़माने के लिए, उसका फ़ोल्डर थीम फ़ोल्डर में रखें
(Settings › Appearance › open themes folder (सेटिंग › दिखावट › थीम फ़ोल्डर खोलें))
और उसे Settings › Appearance में चुनें।

### प्लगइन बनाएँ

प्लगइन एक छोटा मॉड्यूल है, जो TypeScript या JavaScript में लिखा जाता है और पेज,
कमांड, गाने की क्रियाएँ और विजेट जोड़ता है। [docs/plugins.md](docs/plugins.md)
API को documented करता है, आपके एडिटर के लिए उसके [types](sdk/index.d.ts) के साथ।
समुदाय के [sleep timer](community/plugins/sleep-timer) और
[spectrum](community/plugins/spectrum) चलते-फिरते उदाहरण हैं।

### इसे साझा करें

1. इस रिपॉज़िटरी को fork करें।
2. एक फ़ोल्डर जोड़ें: थीम के लिए `community/themes/<id>/` उसकी `theme.json` के
   साथ, या प्लगइन के लिए `community/plugins/<id>/` उसकी `plugin.json` और उसकी
   `index.ts` के साथ।
3. `bun install`, `bun run build:plugins`, `go run ./tools/registry` और
   `go run ./tools/registry -check` चलाएँ।
4. एक स्क्रीनशॉट के साथ pull request खोलें।

मर्ज होने के बाद, CI उसे
[registry branch](https://github.com/fzn0x/mixmusic/tree/registry) पर प्रकाशित
करता है, और वह सबके मार्केटप्लेस में दिखने लगती है।
[community/README.md](community/README.md) में ब्योरा है।

## सुलभता

MixMusic का लक्ष्य WCAG 2.2 AA है। हर कंट्रोल का स्क्रीन रीडर के लिए एक नाम है और
कीबोर्ड से उस तक पहुँचा जा सकता है, विंडो 200% तक बड़ी होती है, और जब तक आपका
सिस्टम कम हलचल माँगता है, एनिमेशन रुके रहते हैं। MixMusic अभी वहाँ तक पहुँचा नहीं है:
[सुलभता](docs/accessibility.md) बताता है कि क्या काम करता है, क्या अभी नहीं, और सिर्फ़ सुनकर शुरुआत
कैसे करें। अगर कुछ आपको MixMusic इस्तेमाल करने से रोकता है, तो [हमें बताएँ](https://github.com/fzn0x/mixmusic/issues/new?template=accessibility.yml)।

## श्रेय

MixMusic इन प्रोजेक्ट पर बना है:

- **[MyGo](https://github.com/egoist/mygo)**, वह डेस्कटॉप फ़्रेमवर्क जिससे MixMusic
  बना है। MixMusic, MyGo का नेटिव UI इस्तेमाल करता है: MyGo हर विंडो खुद बनाता
  है, Go में, बिना webview के, पेज और प्लेयर बार से लेकर मिनी प्लेयर तक। इसकी
  कमांड लाइन ऐप को इंस्टॉलर और साइन किए हुए अपडेट के साथ पैकेज करती है, जिनसे
  वह खुद को अपडेट करता है।
- **[Go](https://go.dev)**, ऐप की भाषा, [purego](https://github.com/ebitengine/purego)
  के साथ, जो cgo के बिना सिस्टम की लाइब्रेरी को कॉल करता है, और
  [golang.org/x/image](https://pkg.go.dev/golang.org/x/image) और
  [golang.org/x/text](https://pkg.go.dev/golang.org/x/text)।
- **[Sobek](https://github.com/grafana/sobek)**, वह JavaScript इंजन जिसमें हर
  प्लगइन चलता है।
- **[Nix](https://nixos.org)**, जो रिलीज़ बनाने वाले टूल को पिन करता है, और
  MixMusic को Linux के लिए सोर्स से बनाता है।
- **[GoReleaser](https://goreleaser.com)**, जो रिलीज़ प्रकाशित करता है, और उसका
  [nFPM](https://nfpm.goreleaser.com), जो RPM पैकेज बनाता है।
- **[Bun](https://bun.sh)**, जो बिल्ड चलाता है, और
  **[TypeScript](https://www.typescriptlang.org)**, जो प्लगइन को कंपाइल करता है
  और प्लगइन SDK के types जाँचता है।
- **[Zola](https://www.getzola.org)**, जो वेबसाइट बनाता है।
- **[NSIS](https://nsis.sourceforge.io)**, जो Windows के इंस्टॉलर बनाता है, और
  [appimagetool](https://github.com/AppImage/appimagetool), AppImage बनाने वाला।
- **[yt-dlp](https://github.com/yt-dlp/yt-dlp)**, जो उन गानों का ऑडियो ढूँढता है
  जिन्हें MixMusic खुद नहीं ढूँढ पाता।
- **[SponsorBlock](https://sponsor.ajay.app)**, YouTube वीडियो के हिस्सों का खुला,
  crowdsourced डेटाबेस, Ajay Ramachandran और उसके योगदानकर्ताओं का, जिसके
  हिस्से MixMusic तब छोड़ता है जब आप कहें। Uses SponsorBlock data licensed under
  [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/)
  from https://sponsor.ajay.app/.
- **[Better Lyrics](https://betterlyrics.org)**, जिसकी सेवा शब्द-दर-शब्द समय वाले
  lyrics रखती है।
- **[Unison](https://unison.betterlyrics.org)**, lyrics का खुला, crowdsourced
  डेटाबेस, Unison Community License के तहत, और **[LRCLIB](https://lrclib.net)**, सिंक होने वाले
  lyrics का खुला डेटाबेस।
- **[kagome](https://github.com/ikawaha/kagome)**, जापानी morphological analyser
  जो romaji के लिए lyrics के kanji पढ़ता है, [kagome-dict](https://github.com/ikawaha/kagome-dict)
  की IPA डिक्शनरी के साथ, जो mecab-ipadic से बनी है, और जिसे MixMusic romaji
  पहली बार चालू होने पर डाउनलोड करता है।
- **[libopus](https://opus-codec.org)**, जिसके डिकोडर का Opus डिकोडर एक पोर्ट है,
  और **[SharpJaad](https://github.com/jimm98y/SharpJaad)**, [JAAD](https://sourceforge.net/projects/jaadec/)
  का C# पोर्ट, जिससे AAC डिकोडर निकला है।
- **[Chromium](https://www.chromium.org)** का Web Audio, जिसके biquad,
  DynamicsCompressor और AnalyserNode के पोर्ट इक्वलाइज़र के फ़िल्टर, वॉल्यूम
  लेवलिंग और विज़ुअलाइज़र हैं।
- **[AutoEq](https://github.com/jaakkopasanen/AutoEq)**, Jaakko Pasanen और उसके
  योगदानकर्ताओं का, जिसकी प्रोफ़ाइल हेडफ़ोन की आवाज़ सुधारती हैं,
  [Equalizer APO](https://sourceforge.net/projects/equalizerapo/) के प्रारूप में।
- **[go-mp3](https://github.com/hajimehoshi/go-mp3)** और
  **[jfreymuth/vorbis](https://github.com/jfreymuth/vorbis)**, जो आपके कंप्यूटर की
  MP3 और Vorbis फ़ाइलें डिकोड करते हैं, और **[Xiph.Org](https://xiph.org)**,
  जिसके FLAC और Ogg को `flac` और `ogg` पढ़ते हैं।
- **[FFmpeg](https://ffmpeg.org)**, जिससे डिकोडरों के टेस्ट तुलना करते हैं।
- **[Selawik](https://github.com/microsoft/Selawik)**,
  **[Quicksand](https://github.com/andrew-paglinawan/QuicksandFamily)**,
  **[Roboto Flex](https://github.com/googlefonts/roboto-flex)**,
  **[Archivo](https://github.com/Omnibus-Type/Archivo)** और
  **[Inter](https://github.com/rsms/inter)**, विंडो के फ़ॉन्ट।
- **[Material Color Utilities](https://github.com/material-foundation/material-color-utilities)**,
  जिसके HCT कलर साइंस का पोर्ट Material थीम के रंग हैं।
- **[FCast](https://docs.fcast.org)**, वह खुला प्रोटोकॉल जिससे MixMusic FCast
  रिसीवर पर चलाता है। MixMusic उसका एक स्वतंत्र कार्यान्वयन है, और FUTO से जुड़ा
  नहीं है; FCast FUTO का पंजीकृत ट्रेडमार्क है।
- **[Kevin MacLeod](https://incompetech.com)**, जिनका संगीत,
  [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) के तहत, वेबसाइट पर
  बजता है।

[Credits](docs/credits.md) हर उस प्रोजेक्ट, शोधपत्र और मानक का नाम बताता है जिन
पर MixMusic बना है।

## योगदान करें

सुधार, नई सुविधाएँ, थीम, प्लगइन और बग रिपोर्ट, सभी का स्वागत है।

- **समस्या बताएँ** Settings › About › report a problem (सेटिंग › परिचय ›
  समस्या बताएँ) से। यह आपके संस्करण, सिस्टम, थीम और प्लगइन भरे हुए एक नया GitHub
  issue खोलता है। या खुद [एक issue खोलें](https://github.com/fzn0x/mixmusic/issues/new)।
- **बदलाव भेजें** pull request के रूप में। [CONTRIBUTING.md](CONTRIBUTING.md)
  बताता है कि कौन-सी जाँचें चलानी हैं, commit की शैली क्या है, और ऐसे बदलाव के
  लिए changelog की कौन-सी प्रविष्टि चाहिए जिसे लोग नोटिस करेंगे।
- **थीम या प्लगइन साझा करें:** देखें [समुदाय](#समुदाय)।
- **सुरक्षा कमज़ोरी की रिपोर्ट** निजी तौर पर करें, जैसा [SECURITY.md](SECURITY.md)
  बताता है।

हिस्सा लेने वाला हर व्यक्ति [आचार संहिता](CODE_OF_CONDUCT.md) का पालन करता है।
[CONTRIBUTORS.md](CONTRIBUTORS.md) उन लोगों का धन्यवाद करता है जिनके कोड, विचारों
और रिपोर्ट ने MixMusic को आकार दिया।

## लाइसेंस

MixMusic दोहरे लाइसेंस के तहत है: इसे [MIT लाइसेंस](LICENSE-MIT) या
[GNU जनरल पब्लिक लाइसेंस, संस्करण 3](LICENSE-GPL) के तहत इस्तेमाल करें, जो भी
आपको पसंद हो। योगदान दोनों के तहत स्वीकार किए जाते हैं। `fonts` में मौजूद
फ़ॉन्ट SIL Open Font License के तहत हैं: [Selawik के](fonts/OFL.txt),
[Quicksand के](fonts/quicksand-OFL.txt),
[Roboto Flex के](fonts/robotoflex-OFL.txt),
[Archivo के](fonts/archivo-OFL.txt) और
[Inter के](fonts/interdisplay-OFL.txt)। Opus डिकोडर libopus का पोर्ट है,
[उसके BSD लाइसेंस](opus/LICENSE.libopus) के तहत, AAC डिकोडर SharpJaad से निकला
है, [उसके MIT लाइसेंस](aac/LICENSE.sharpjaad) के तहत, और HCT कलर साइंस Material
Color Utilities का पोर्ट है, [उसके Apache लाइसेंस](internal/hct/LICENSE.material-color-utilities)
के तहत। बाकी हिस्से उन चीज़ों के लाइसेंस रखते हैं जिनसे वे निकले हैं, जैसे
Chromium के Web Audio के फ़िल्टर, go-mp3, jfreymuth/vorbis, kagome और Unihan
डेटा: [License](docs/license.md) हर एक को गिनाता है।

Windows के लिए MixMusic के बिल्ड में एक ऐसा पैकेज शामिल है जो केवल GPL,
संस्करण 3 के तहत है, इसलिए ये बिल्ड पूरे के पूरे GPL, संस्करण 3 के तहत हैं:
[License](docs/license.md) बताता है कि वह कौन सा पैकेज है, और उसके बिना कैसे
बिल्ड करें।

MixMusic का Spotify या Google से कोई संबंध नहीं है, और न ही इन्होंने इसे
समर्थन या प्रायोजित किया है। यह वही चलाता है जो ये सेवाएँ अपने उपयोगकर्ताओं को
देती हैं, सेवाओं के अपने इंटरफ़ेस के ज़रिए; इसे वैसे ही इस्तेमाल करें जैसा उनकी
शर्तें अनुमति देती हैं। Spotify और YouTube Music अपने-अपने मालिकों के ट्रेडमार्क
हैं।

## स्टार इतिहास

<a href="https://www.star-history.com/#fzn0x/mixmusic&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
    <img alt="स्टार इतिहास चार्ट" src="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
  </picture>
</a>

## योगदानकर्ता

उन सभी लोगों का धन्यवाद जिनके कोड, थीम, प्लगइन, अनुवाद, विचारों और बग रिपोर्ट ने MixMusic को आकार दिया। पूरी सूची के लिए [CONTRIBUTORS.md](CONTRIBUTORS.md) देखें।

<a href="https://github.com/fzn0x/mixmusic/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=fzn0x/mixmusic" alt="MixMusic के योगदानकर्ता" />
</a>
