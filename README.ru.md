<p align="center"><a href="README.md">English</a> · <a href="README.hi.md">हिन्दी</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.id.md">Bahasa Indonesia</a> · <a href="README.ur.md">اردو</a> · <a href="README.ha.md">Hausa</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.bn.md">বাংলা</a> · <strong>Русский</strong> · <a href="README.am.md">አማርኛ</a></p>

<p align="center">
  <img src="brand/icon.png" width="112" height="112" alt="Значок MixMusic: два розовых кольца и кнопка воспроизведения на чёрном фоне" />
</p>

<h1 align="center">MixMusic</h1>

<p align="center"><strong>Один плеер для YouTube Music и Spotify.</strong></p>

<p align="center">Клиент YouTube Music и Spotify для macOS, Windows, Linux, Android, iPhone и iPad. YouTube Music работает без учётной записи. Один поиск, одна очередь, смешанные плейлисты, синхронизированные тексты песен, подкасты, ваши собственные музыкальные файлы, трансляция на другие устройства, темы и плагины.</p>

<p align="center"><sub>Это перевод <a href="README.md">английского README</a>. Если есть расхождения, верна актуальная английская версия.</sub></p>

<p align="center">
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml/badge.svg" alt="Сайт" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases/latest"><img src="https://img.shields.io/github/v/release/fzn0x/mixmusic" alt="Последний релиз" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases"><img src="https://img.shields.io/github/downloads/fzn0x/mixmusic/total" alt="Загрузки" /></a>
  <a href="https://pkg.go.dev/github.com/fzn0x/mixmusic"><img src="https://pkg.go.dev/badge/github.com/fzn0x/mixmusic.svg" alt="Справочник Go" /></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/fzn0x/mixmusic" alt="Версия Go" /></a>
  <a href="https://awesomemygo.dev/apps/mixmusic"><img src="https://awesomemygo.dev/badge.svg" height="20" alt="Есть в списке Awesome MyGo" /></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20iOS-lightgrey" alt="macOS, Windows, Linux, Android, iPhone и iPad" />
  <a href="#лицензия"><img src="https://img.shields.io/badge/license-MIT%20or%20GPL--3.0-blue" alt="MIT или GPL-3.0" /></a>
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/313095?utm_source=trendshift-badge&amp;utm_medium=badge&amp;utm_campaign=badge-trendshift-313095" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/trendshift/repositories/313095/daily?language=Go" alt="fzn0x%2Fmixmusic | Trendshift" width="250" height="55"/></a>
  <a href="https://mixmusic.functionx.dev/make-a-theme/"><img src="docs/make-a-theme-badge.svg" alt="Сделайте тему для MixMusic в браузере" width="250" height="55"/></a>
</p>

<p align="center">
  <a href="https://mixmusic.functionx.dev/">Сайт</a> ·
  <a href="https://github.com/fzn0x/mixmusic/releases/latest">Скачать</a> ·
  <a href="https://mixmusic.functionx.dev/docs/">Документация</a> ·
  <a href="docs/features.md">Все возможности</a> ·
  <a href="CHANGELOG.md">Список изменений</a>
</p>

<p align="center">
  <img src="docs/banner.webp" alt="MixMusic на ПК и Android: настольный экран Сейчас играет с пословными синхронизированными текстами, ромадзи, английским переводом, живым спектром, очередью Далее и волнистой полосой прогресса в макете Glass, рядом с главным экраном Android." />
</p>

<p align="center"><sub>Настольный экран «Сейчас играет» с пословными текстами, ромадзи, переводом и волнистой полосой прогресса, рядом с главным экраном Android (демо-профиль).</sub></p>

## Содержание

- [Зачем нужен MixMusic](#зачем-нужен-mixmusic)
- [Сравнение](#сравнение)
- [Взгляд изнутри](#взгляд-изнутри)
- [Установка](#установка)
- [Сообщество](#сообщество)
  - [Сделайте тему](#сделайте-тему)
  - [Сделайте плагин](#сделайте-плагин)
  - [Поделитесь им](#поделитесь-им)
- [Доступность](#доступность)
- [Благодарности](#благодарности)
- [Участие в проекте](#участие-в-проекте)
- [Лицензия](#лицензия)
- [История звёзд](#история-звёзд)
- [Участники](#участники)

## Зачем нужен MixMusic

Если ваша музыка разбросана между YouTube Music и Spotify, обычно нужны
два приложения, с двумя поисками, двумя очередями и двумя медиатеками.
MixMusic объединяет оба сервиса в одном нативном плеере вместе с вашими
локальными файлами, собственными серверами и радио.

| Возможность | MixMusic | YouTube Music | Spotify Desktop |
|---|---|---|---|
| Сервисы и общая очередь | YouTube Music, Spotify, локальные файлы, Navidrome/Jellyfin и радио в одной очереди | Только YouTube Music | Только Spotify и локальные файлы |
| Учётная запись | Не нужна для YouTube Music; по желанию для Spotify и медиатеки | Не нужна для базового веб-воспроизведения; аккаунт Google для медиатеки и миксов (реклама в Free) | Да (Free с рекламой; Premium для lossless и офлайна) |
| Память и архитектура | Нативный GPU-интерфейс Go/MyGo; 84 МБ по замерам* | Браузер / Chromium PWA; 399 МБ по замерам* | Настольное приложение Chromium/CEF; 578 МБ по замерам* |
| Синхронизированные тексты и перевод | Да: по словам, 9+ источников, перевод на 47 языков, ромадзи и романизация | Синхронизированные тексты; перевод раскатывается выборочно (Premium) | Синхронизированные тексты; официальный перевод только на мобильных |
| Эквалайзер и звук | 10-полосный EQ (23 пресета), 8800+ AutoEq, DSP, режим Exclusive, Windows ASIO, спектрограмма | Нет встроенного EQ для ПК/PWA | Встроенный EQ на ПК (только локальное воспроизведение, не Connect) |
| Макеты / темы / плагины | 5 макетов, 15 встроенных тем, темы сообщества и JS-плагины | Нет | Нет |
| Языки и RTL | 67 (EN + 66; 65 переведены машинно); 4 RTL (AR/HE/FA/UR) | Десятки через аккаунт Google; полная поддержка RTL | Десятки; RTL поддерживается |
| Трансляция и совместное прослушивание | Cast (Chromecast/DLNA/FCast) и P2P-прослушивание с друзьями | Нативный Google Cast; нет нативного совместного прослушивания | Spotify Connect и Jam (запуск с телефона, присоединение с ПК) |
| Приватность и телеметрия | Нет собственных аккаунтов, сервера, аналитики и телеметрии | Отслеживание аккаунта Google и реклама в Free | Телеметрия аккаунта, аналитика прослушивания, реклама в Free |
| Платформы | macOS, Windows, Linux, Android, Android TV, iOS/iPadOS | Web/PWA (ПК/ChromeOS), мобильные и ТВ-приложения | Windows, macOS, Linux, мобильные и ТВ-приложения |
| Лицензия | MIT или GPL-3.0 (сборки для Windows: GPL-3.0 из-за ASIO) | Проприетарная | Проприетарная |

\*Замер памяти (2026-11-12, Windows 11 Pro 32 ГБ): средний частный рабочий
набор по всем процессам за последние 3 минуты 10-минутного воспроизведения
без звука трека Kevin MacLeod «Local Forecast - Elevator»: MixMusic 0.5.10
(84 МБ, 1 процесс, без входа), Chrome 147 с YouTube Music (399 МБ,
10 процессов, без входа, одна вкладка) и Spotify 1.3.9 (578 МБ,
7 процессов, выполнен вход при громкости 0, так как Spotify требует вход
для воспроизведения).

## Сравнение

В [docs/features.md](docs/features.md) перечислены все возможности по
областям, с версией, в которой каждая появилась.

| Возможность | MixMusic | Spotube | Pear Desktop | Feishin | Nuclear |
|---|---|---|---|---|---|
| Архитектура / стек UI | Go + нативный GPU-интерфейс MyGo + декодеры на чистом Go | Kotlin / Compose Multiplatform + Rust + GraalVM + vlcj | Electron 45 + SolidJS (веб-обёртка YT Music) | Electron 43 + React 19 (MPV/Web) + Web/Docker | Tauri (Rust + React) |
| Источники музыки | YouTube Music, Spotify, локальные файлы, Navidrome/Jellyfin, радио | Только плагины (собственные плагины метаданных и аудио) | Только YouTube Music | Только свои серверы (Navidrome, Jellyfin, OpenSubsonic) | Только плагины (собственные плагины метаданных и аудио) |
| Единый поиск и смешанная очередь | Да (YT Music + Spotify + локальные + сервер) | Через плагины; смешанная очередь в плеере | Нет (только YT Music) | Нет (один активный сервер) | Через плагины; один активный провайдер метаданных |
| Воспроизведение без аккаунта | Да (YouTube Music встроен) | Да (зависит от установленных плагинов) | Да (как в веб-версии YT Music) | Нет (нужен вход на свой сервер) | Да (зависит от установленных плагинов) |
| Пословные тексты и ромадзи/перевод | Да: по словам, 9+ источников, локальная ромадзи/романизация, перевод на 47 языков | Синхронизированные тексты через LRCLIB/плагины (пословная синхронизация не подтверждена) | Плагин: построчная синхронизация (LRCLIB/Genius/Megalobiz/YTMusic) и романизация | Синхронные/обычные (LRCLIB/Genius/NetEase и др.) + Kuroshiro фуригана/ромадзи | Через плагины: по словам, фуригана/пиньинь, романизация и перевод |
| EQ / AutoEq / спектрограмма | 10 полос (23 пресета), 8800+ AutoEq, спектрограмма, Exclusive, ASIO | 10-полосный EQ + пресеты, кроссфейд, нормализация громкости (v6.2.0); без AutoEq и спектрограммы | Плагин: Web Audio EQ (пресет `bass-booster`); без AutoEq и спектрограммы | 12-полосный EQ (MPV/WebAudio); без AutoEq и спектрограммы | Плагин Web Audio EQ; без AutoEq и спектрограммы |
| Макеты / темы / плагины | 5 макетов, 15 встроенных тем, темы маркетплейса и JS-плагины | 2 встроенные темы (Millennium, Modern) + ZIP-паки тем/иконок + JS-плагины Zipline | Пользовательские CSS-темы + встроенные переключатели плагинов (SponsorBlock, загрузчик и др.) | Встроенные + пользовательские JSON-темы (только ПК); без магазина плагинов | Базовые + JSON-темы + магазины тем и плагинов |
| Трансляция / совместное прослушивание / MCP | Cast (Chromecast/DLNA/FCast), прослушивание с друзьями, пульт, stdio MCP | Синхронные комнаты Jam и выбор вывода; без Cast и MCP | `music-together` (PeerJS) и HTTP `api-server`; без Cast и MCP | Трансляция DLNA и веб-пульт; без совместного прослушивания и MCP | Пульт по LAN Nuclear Jam + HTTP MCP + серверы MPD; без Cast |
| Локальные музыкальные файлы | Да (папки, отслеживание, правка тегов, 8 форматов вкл. ALAC/AIFF) | Да (проводник локальных файлов + локальные плейлисты/альбомы/исполнители) | Нет | Нет (только файлы на сервере) | Встроенный локальный сканер не подтверждён |
| Платформы, вкл. Android TV | macOS, Win (x64/Arm), Linux, Android, Android TV, iOS | Win x64, macOS (Arm/Intel), Linux, Android, iOS IPA (без манифеста Android TV) | Win, macOS, Linux (без мобильных и ТВ) | Win, macOS, Linux, Web/Docker (без мобильных и ТВ) | Win, macOS, Linux (без мобильных и ТВ) |
| Лицензия | MIT или GPL-3.0 (сборки для Windows: GPL-3.0) | AGPL-3.0-or-later | MIT | GPL-3.0 | AGPL-3.0 |

## Взгляд изнутри

<p align="center">
  <img src="docs/look-glass.webp" alt="Два окна MixMusic в макете Glass: главный экран с рядами миксов и новой музыки и комментариями к песне на панели рядом; и тексты на весь экран с пословной подсветкой поверх движущихся цветов обложки песни, с плеером и значком качества звука под обложкой." />
</p>

<p align="center"><sub>Макет Glass: главный экран с комментариями к песне рядом и тексты на весь экран поверх движущейся обложки.</sub></p>

<p align="center">
  <img src="docs/look-listen.webp" alt="Крупные планы MixMusic: синхронные тексты с пословной подсветкой, с ромадзи и переводом на английский под каждой строкой и их элементами управления; очередь «Далее»; элементы управления «Сейчас играет» с волнистой полосой прогресса; и кнопки панели плеера для текстов, очереди, комментариев, скорости, таймера сна, громкости и мини-плеера." />
</p>

<p align="center"><sub>Тексты с пословной подсветкой, ромадзи и переводом, собственные очереди и кнопки плеера.</sub></p>

<p align="center">
  <img src="docs/look-sound.webp" alt="Крупные планы MixMusic: 10-полосный эквалайзер с пресетами, автоматическим запасом громкости и профилями наушников AutoEq; настроения звука Slowed + reverb, Nightcore и 8D; мини-плеер поверх всех окон; и семь стилей текстов." />
</p>

<p align="center"><sub>10-полосный эквалайзер с AutoEq, настроения звука, мини-плеер и семь стилей текстов.</sub></p>

<p align="center">
  <img src="docs/look-yours.webp" alt="Крупные планы MixMusic: 15 встроенных тем; подсказки поиска по мере ввода; и палитра команд со всеми действиями и их сочетаниями клавиш." />
</p>

<p align="center"><sub>15 встроенных тем, поиск по мере ввода и палитра команд.</sub></p>

## Установка

Скачайте файл для вашей системы со страницы [последнего релиза](https://github.com/fzn0x/mixmusic/releases/latest). Какой файл выбрать, подскажет [Getting started](docs/getting-started.md) (на английском). На [сайте](https://mixmusic.functionx.dev/ru/#download) есть кнопки, которые скачивают файл для macOS, Windows, Linux и Android. На Android файл `mixmusic-<version>-android.apk` подходит для любого телефона.

MixMusic нужен macOS 13 или новее, а в Linux — GTK 4.14 с WebKitGTK 6.0: Ubuntu 24.04, Debian 13 и Fedora 40 или новее, но не Ubuntu 22.04, Debian 12 и Linux Mint 21. Flatpak приносит свои библиотеки.

Установить MixMusic и обновлять его может и менеджер пакетов:

- **macOS** на Apple silicon или Intel, через [Homebrew](https://brew.sh):

  ```sh
  brew install --cask fzn0x/tap/mixmusic
  ```

- **Linux** на x86_64 или arm64, через [Nix](https://nixos.org) с включёнными flakes. Nix собирает MixMusic из самого нового исходного кода в main, который опережает последний релиз, а `nix profile upgrade` следует за main. `nix run github:fzn0x/mixmusic` запускает его без установки.

  ```sh
  nix profile install github:fzn0x/mixmusic
  ```

- **Android**, через [Obtainium](https://github.com/ImranR98/Obtainium), который устанавливает APK из релизов и их обновления. На телефоне нажмите на значок:

  <a href="https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%22app.mixmusic%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2Ffzn0x%2Fmixmusic%22%2C%22author%22%3A%22fzn0x%22%2C%22name%22%3A%22MixMusic%22%2C%22additionalSettings%22%3A%22%7B%5C%22includePrereleases%5C%22%3Afalse%2C%5C%22apkFilterRegEx%5C%22%3A%5C%22-android-%28arm64-v8a%7Carmeabi-v7a%7Cx86_64%29%5C%5C%5C%5C.apk%24%5C%22%2C%5C%22autoApkFilterByArch%5C%22%3Atrue%7D%22%7D"><img src="docs/obtainium.png" width="161" height="48" alt="Get it on Obtainium" /></a>

  Или выберите **Add app**, укажите `https://github.com/fzn0x/mixmusic` как App source URL и задайте в **Filter links by regex** строку ниже. Тогда Obtainium выберет APK для процессора вашего телефона и пропустит APK для ТВ.

  ```text
  -android-(arm64-v8a|armeabi-v7a|x86_64)\.apk$
  ```

- **Android**, через [F-Droid](https://f-droid.org) или другое приложение, которое читает его репозитории. В F-Droid откройте «Настройки» › «Репозитории», добавьте собственный репозиторий MixMusic по адресу ниже и найдите MixMusic. После этого F-Droid будет предлагать каждый релиз. В [руководстве по началу работы](docs/getting-started.md#install) (на английском) есть код для сканирования.

  ```text
  https://mixmusic.functionx.dev/fdroid/repo?fingerprint=3D6FE8C1C678DEA97A8967DFFC47359D90D133B56DF4D212D060072A1D7083A8
  ```

## Сообщество

Любой может установить темы и плагины сообщества из маркетплейса, значка
магазина на боковой панели, и добавить свои.

### Темы

- **[Темы](https://mixmusic.functionx.dev/themes/)**: все встроенные темы и темы сообщества, каждая в своём виде, и у каждой своя страница.
- **[Сделайте тему](https://mixmusic.functionx.dev/make-a-theme/)**: начните с любой темы, меняйте её цвета и шрифты прямо в браузере, контраст проверяется сразу, потом скачайте её.

### Сделайте тему

Тема это файл `theme.json`, который задаёт цвета, шрифты и скругления,
видимые в макете, выбранном пользователем.
[docs/themes.md](docs/themes.md) перечисляет все токены и показывает
полную тему. Чтобы попробовать свою, положите её папку в папку тем
(Настройки › Оформление › открыть папку тем) и выберите её в Настройки ›
Оформление.

### Сделайте плагин

Плагин это небольшой модуль на TypeScript или JavaScript, который
добавляет страницы, команды, действия над треками и виджеты.
[docs/plugins.md](docs/plugins.md) описывает API, а его
[типы](sdk/index.d.ts) помогут вашему редактору. Рабочие примеры из
сообщества: [таймер сна](community/plugins/sleep-timer) и
[спектр](community/plugins/spectrum).

### Поделитесь им

1. Сделайте форк этого репозитория.
2. Добавьте одну папку: `community/themes/<id>/` с её `theme.json` для
   темы или `community/plugins/<id>/` с её `plugin.json` и её `index.ts`
   для плагина.
3. Выполните `bun install`, `bun run build:plugins`, `go run ./tools/registry`
   и `go run ./tools/registry -check`.
4. Откройте pull request со скриншотом.

После слияния CI публикует его в
[ветке registry](https://github.com/fzn0x/mixmusic/tree/registry), и он
появляется в маркетплейсе у всех. Подробности в
[community/README.md](community/README.md).

## Доступность

MixMusic стремится соответствовать WCAG 2.2 AA. У каждого элемента управления
есть имя для программ экранного доступа, до каждого можно дойти с клавиатуры,
окно увеличивается до 200%, и анимация останавливается, пока система просит меньше
движения. Пока это не всё, что нужно: на странице [Доступность](docs/accessibility.md) сказано,
что работает, что ещё нет и как начать на слух. Если что-то мешает вам
пользоваться MixMusic, [сообщите нам](https://github.com/fzn0x/mixmusic/issues/new?template=accessibility.yml).

## Благодарности

MixMusic построен на этих проектах:

- **[MyGo](https://github.com/egoist/mygo)**, фреймворк для десктопа, на
  котором построен MixMusic. MixMusic использует нативный UI MyGo: MyGo сам
  рисует каждое окно на Go, без webview, от страниц и панели плеера до
  мини-плеера. Его командная строка упаковывает приложение вместе с
  установщиками и подписанными обновлениями, из которых оно обновляется.
- **[Go](https://go.dev)**, язык приложения, вместе с
  [purego](https://github.com/ebitengine/purego), который вызывает
  системные библиотеки без cgo, а также
  [golang.org/x/image](https://pkg.go.dev/golang.org/x/image)
  и [golang.org/x/text](https://pkg.go.dev/golang.org/x/text).
- **[Sobek](https://github.com/grafana/sobek)**, движок JavaScript, в
  котором работает каждый плагин.
- **[Nix](https://nixos.org)**, который закрепляет инструменты, которыми
  собирают релизы, и собирает MixMusic для Linux из исходников.
- **[GoReleaser](https://goreleaser.com)**, который публикует релизы, и его
  [nFPM](https://nfpm.goreleaser.com), который делает пакеты RPM.
- **[Bun](https://bun.sh)**, который запускает сборку, и
  **[TypeScript](https://www.typescriptlang.org)**, который компилирует
  плагины и проверяет типы SDK плагинов.
- **[Zola](https://www.getzola.org)**, который собирает сайт.
- **[NSIS](https://nsis.sourceforge.io)**, который делает установщики для
  Windows, и [appimagetool](https://github.com/AppImage/appimagetool),
  который делает AppImage.
- **[yt-dlp](https://github.com/yt-dlp/yt-dlp)**, который находит звук
  треков, которые MixMusic не может найти сам.
- **[SponsorBlock](https://sponsor.ajay.app)**, открытая база частей
  видео YouTube, собираемая сообществом, от Ajay Ramachandran и её
  участников, чьи части MixMusic пропускает, пока вы об этом просите. Uses
  SponsorBlock data licensed under
  [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/)
  from https://sponsor.ajay.app/.
- **[Better Lyrics](https://betterlyrics.org)**, сервис с текстами, синхронизированными по словам.
- **[Unison](https://unison.betterlyrics.org)**, открытая база текстов
  песен, собираемая сообществом, под Unison Community License, и **[LRCLIB](https://lrclib.net)**,
  открытая база синхронизированных текстов песен.
- **[kagome](https://github.com/ikawaha/kagome)**, японский
  морфологический анализатор, который читает кандзи в текстах для их
  ромадзи, со словарём IPA из
  [kagome-dict](https://github.com/ikawaha/kagome-dict), сделанным из
  mecab-ipadic, который MixMusic скачивает, когда ромадзи включают в
  первый раз.
- **[libopus](https://opus-codec.org)**, портом чьего декодера является
  наш декодер Opus, и **[SharpJaad](https://github.com/jimm98y/SharpJaad)**,
  порт [JAAD](https://sourceforge.net/projects/jaadec/) на C#, от которого
  происходит декодер AAC.
- **[Chromium](https://www.chromium.org)** и его Web Audio, портами чьих
  biquad, DynamicsCompressor и AnalyserNode являются фильтры эквалайзера,
  выравнивание громкости и визуализатор.
- **[AutoEq](https://github.com/jaakkopasanen/AutoEq)**, от Jaakko Pasanen
  и его участников, чьи профили корректируют звук наушников, в формате
  [Equalizer APO](https://sourceforge.net/projects/equalizerapo/).
- **[go-mp3](https://github.com/hajimehoshi/go-mp3)** и
  **[jfreymuth/vorbis](https://github.com/jfreymuth/vorbis)**, которые
  декодируют файлы MP3 и Vorbis на вашем компьютере, и
  **[Xiph.Org](https://xiph.org)**, чьи FLAC и Ogg читают `flac` и `ogg`.
- **[FFmpeg](https://ffmpeg.org)**, с которым сравниваются тесты
  декодеров.
- **[Selawik](https://github.com/microsoft/Selawik)**,
  **[Quicksand](https://github.com/andrew-paglinawan/QuicksandFamily)**,
  **[Roboto Flex](https://github.com/googlefonts/roboto-flex)**,
  **[Archivo](https://github.com/Omnibus-Type/Archivo)** и
  **[Inter](https://github.com/rsms/inter)**, шрифты окон.
- **[Material Color Utilities](https://github.com/material-foundation/material-color-utilities)**,
  портом чьей цветовой науки HCT являются цвета тем Material.
- **[FCast](https://docs.fcast.org)**, открытый протокол, по которому MixMusic
  играет на приёмниках FCast. MixMusic является его независимой реализацией и не
  связан с FUTO; FCast является зарегистрированным товарным знаком FUTO.
- **[Kevin MacLeod](https://incompetech.com)**, чья музыка под лицензией
  [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) играет на
  сайте.

[Благодарности](docs/credits.md) называют каждый проект, статью и стандарт,
на которых построен MixMusic.

## Участие в проекте

Исправления, новые функции, темы, плагины и сообщения об ошибках, всё
это приветствуется.

- **Сообщите о проблеме** через Настройки › О программе › сообщить о
  проблеме. Откроется новый issue на GitHub с уже заполненными версией,
  системой, темой и плагинами. Или
  [откройте issue](https://github.com/fzn0x/mixmusic/issues/new) сами.
- **Отправьте изменение** как pull request. [CONTRIBUTING.md](CONTRIBUTING.md)
  объясняет, какие проверки запускать, какой стиль коммитов принят и какая
  запись в списке изменений нужна изменению, которое заметят люди.
- **Поделитесь темой или плагином:** см. [Сообщество](#сообщество).
- **Сообщите об уязвимости** в частном порядке, как говорит
  [SECURITY.md](SECURITY.md).

Все участники следуют [кодексу поведения](CODE_OF_CONDUCT.md).
[CONTRIBUTORS.md](CONTRIBUTORS.md) благодарит людей, чьи код, идеи и
сообщения сформировали MixMusic.

## Лицензия

MixMusic распространяется под двумя лицензиями: используйте его по
[лицензии MIT](LICENSE-MIT) или по [Стандартной общественной лицензии GNU,
версии 3](LICENSE-GPL), как вам больше нравится. Вклады принимаются под
обеими. Шрифты в `fonts` распространяются под SIL Open Font License:
[Selawik](fonts/OFL.txt), [Quicksand](fonts/quicksand-OFL.txt),
[Roboto Flex](fonts/robotoflex-OFL.txt),
[Archivo](fonts/archivo-OFL.txt) и
[Inter](fonts/interdisplay-OFL.txt). Декодер Opus это порт libopus под
[её лицензией BSD](opus/LICENSE.libopus), декодер AAC происходит от
SharpJaad под [его лицензией MIT](aac/LICENSE.sharpjaad), а цветовая
наука HCT это порт Material Color Utilities под
[его лицензией Apache](internal/hct/LICENSE.material-color-utilities).
Остальные части сохраняют лицензии того, от чего они происходят, например
фильтры Web Audio в Chromium, go-mp3, jfreymuth/vorbis, kagome и данные
Unihan: [Лицензия](docs/license.md) перечисляет каждую.

Сборки MixMusic для Windows включают пакет, который
распространяется только под GPL версии 3, поэтому эти сборки в целом
распространяются под GPL версии 3: [Лицензия](docs/license.md) объясняет,
какой это пакет и как собрать без него.

MixMusic не связан со Spotify и Google, не одобрен и не спонсируется ими.
Он воспроизводит то, что эти сервисы предлагают своим пользователям, через
их собственные интерфейсы; пользуйтесь им так, как позволяют их условия.
Spotify и YouTube Music это товарные знаки их владельцев.

## История звёзд

<a href="https://www.star-history.com/#fzn0x/mixmusic&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
    <img alt="График истории звёзд" src="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
  </picture>
</a>

## Участники

Спасибо всем, чьи код, темы, плагины, переводы, идеи и сообщения об ошибках
сформировали MixMusic. Полный список смотрите в
[CONTRIBUTORS.md](CONTRIBUTORS.md).

<a href="https://github.com/fzn0x/mixmusic/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=fzn0x/mixmusic" alt="Участники MixMusic" />
</a>
