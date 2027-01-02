<p align="center"><a href="README.md">English</a> · <a href="README.hi.md">हिन्दी</a> · <strong>简体中文</strong> · <a href="README.id.md">Bahasa Indonesia</a> · <a href="README.ur.md">اردو</a> · <a href="README.ha.md">Hausa</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.bn.md">বাংলা</a> · <a href="README.ru.md">Русский</a> · <a href="README.am.md">አማርኛ</a></p>

<p align="center">
  <img src="brand/icon.png" width="112" height="112" alt="MixMusic 的图标：黑色背景上的两个粉色圆环和一个播放按钮" />
</p>

<h1 align="center">MixMusic</h1>

<p align="center"><strong>一个播放器，同时播放 YouTube Music 和 Spotify。</strong></p>

<p align="center">适用于 macOS、Windows、Linux、Android、iPhone 和 iPad 的 YouTube Music 与 Spotify 客户端。YouTube Music 无需账号即可使用。统一的搜索和播放队列，还有混合歌单、同步歌词、播客、你自己的音乐文件、投放、主题和插件。</p>

<p align="center"><sub>本文译自<a href="README.md">英文 README</a>，如有出入，以最新的英文版为准。</sub></p>

<p align="center">
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml/badge.svg" alt="网站" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases/latest"><img src="https://img.shields.io/github/v/release/fzn0x/mixmusic" alt="最新版本" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases"><img src="https://img.shields.io/github/downloads/fzn0x/mixmusic/total" alt="下载量" /></a>
  <a href="https://pkg.go.dev/github.com/fzn0x/mixmusic"><img src="https://pkg.go.dev/badge/github.com/fzn0x/mixmusic.svg" alt="Go 参考文档" /></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/fzn0x/mixmusic" alt="Go 版本" /></a>
  <a href="https://awesomemygo.dev/apps/mixmusic"><img src="https://awesomemygo.dev/badge.svg" height="20" alt="已被 Awesome MyGo 收录" /></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20iOS-lightgrey" alt="macOS、Windows、Linux、Android、iPhone 和 iPad" />
  <a href="#许可证"><img src="https://img.shields.io/badge/license-MIT%20or%20GPL--3.0-blue" alt="MIT 或 GPL-3.0" /></a>
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/313095?utm_source=trendshift-badge&amp;utm_medium=badge&amp;utm_campaign=badge-trendshift-313095" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/trendshift/repositories/313095/daily?language=Go" alt="fzn0x%2Fmixmusic | Trendshift" width="250" height="55"/></a>
  <a href="https://mixmusic.functionx.dev/make-a-theme/"><img src="docs/make-a-theme-badge.svg" alt="在浏览器中为 MixMusic 制作主题" width="250" height="55"/></a>
</p>

<p align="center">
  <a href="https://mixmusic.functionx.dev/">网站</a> ·
  <a href="https://github.com/fzn0x/mixmusic/releases/latest">下载</a> ·
  <a href="https://mixmusic.functionx.dev/docs/">文档</a> ·
  <a href="docs/features.md">全部功能</a> ·
  <a href="CHANGELOG.md">更新日志</a>
</p>

<p align="center">
  <img src="docs/banner.webp" alt="Android 和桌面端上的 MixMusic，展示 Android 主页与桌面端正在播放页面并排，采用 Glass 布局，带逐字同步歌词、罗马音、英文翻译、实时频谱、接下来播放队列和波浪进度条。" />
</p>

<p align="center"><sub>Android 主页与桌面端正在播放页面并排，带逐字歌词、罗马音、翻译和波浪进度条（演示配置）。</sub></p>

## 目录

- [为什么选择 MixMusic](#为什么选择-mixmusic)
- [对比](#对比)
- [界面一览](#界面一览)
- [安装](#安装)
- [社区](#社区)
  - [制作主题](#制作主题)
  - [制作插件](#制作插件)
  - [分享作品](#分享作品)
- [无障碍](#无障碍)
- [致谢](#致谢)
- [参与贡献](#参与贡献)
- [许可证](#许可证)
- [星标历史](#星标历史)
- [贡献者](#贡献者)

## 为什么选择 MixMusic

如果你的音乐分散在 YouTube Music 和 Spotify 两边，通常就得用两个应用，也就有两处搜索、两个播放队列和两个音乐库。MixMusic 把这两个服务连同你的本地文件、自托管服务器和电台放进同一个原生播放器里。

| 功能 | MixMusic | YouTube Music | Spotify Desktop |
|---|---|---|---|
| 服务与统一队列 | YouTube Music、Spotify、本地文件、Navidrome/Jellyfin 和电台共处同一队列 | 仅 YouTube Music | 仅 Spotify + 本地文件 |
| 是否需要账号 | YouTube Music 无需账号；Spotify 与音乐库可选 | 网页基础播放无需账号；音乐库/合集需 Google 账号（免费版含广告） | 需要（免费版含广告；无损和离线需 Premium） |
| 内存与架构 | 原生 Go/MyGo GPU 界面；实测 84 MB* | 浏览器/Chromium PWA；实测 399 MB* | Chromium/CEF 桌面应用；实测 578 MB* |
| 同步歌词与翻译 | 支持：逐字同步、9+ 来源、47 种语言翻译、罗马音/拉丁转写 | 同步歌词；翻译分批开放（需 Premium） | 同步歌词；官方翻译仅限移动端 |
| 均衡器与音效 | 10 段均衡器（23 个预设）、8,800+ AutoEq、DSP、独占模式、Windows ASIO、频谱图 | 无内置桌面/PWA 均衡器 | 内置桌面均衡器（仅本地播放，不支持 Connect） |
| 布局 / 主题 / 插件 | 5 种布局、15 款内置主题、社区主题与 JS 插件 | 无 | 无 |
| 语言与 RTL | 67 种（英语 + 66 种；其中 65 种为机器翻译）；4 种 RTL（阿拉伯语/希伯来语/波斯语/乌尔都语） | 通过 Google 账号支持数十种；完整 RTL | 数十种；支持 RTL |
| 投放与一起听 | 投放（Chromecast/DLNA/FCast）+ P2P 和朋友一起听 | 原生 Google Cast；无原生一起听 | Spotify Connect + Jam（手机端发起，桌面端加入） |
| 隐私与遥测 | 无自有账号、服务器、统计分析或遥测 | Google 账号追踪及免费版广告 | 账号遥测、收听分析及免费版广告 |
| 平台 | macOS、Windows、Linux、Android、Android TV、iOS/iPadOS | Web/PWA（桌面/ChromeOS）、移动端与 TV 应用 | Windows、macOS、Linux、移动端与 TV 应用 |
| 许可证 | MIT 或 GPL-3.0（Windows 版本因 ASIO 为 GPL-3.0） | 专有软件 | 专有软件 |

\*内存基准测试（2026-11-12，Windows 11 Pro 32 GB）：静音播放 Kevin MacLeod 的《Local Forecast - Elevator》10 分钟，取最后 3 分钟所有进程的平均私有工作集：MixMusic 0.5.10（84 MB，1 个进程，未登录），播放 YouTube Music 的 Chrome 147（399 MB，10 个进程，未登录，单个标签页），以及 Spotify 1.3.9（578 MB，7 个进程，音量 0 下已登录，因 Spotify 必须登录才能播放）。

## 对比

[docs/features.md](docs/features.md) 按领域列出了每一项功能，以及各自加入的版本。

| 功能 | MixMusic | Spotube | Pear Desktop | Feishin | Nuclear |
|---|---|---|---|---|---|
| 架构 / UI 技术栈 | Go + MyGo 原生 GPU 界面 + 纯 Go 解码器 | Kotlin / Compose Multiplatform + Rust + GraalVM + vlcj | Electron 45 + SolidJS（YT Music 网页套壳） | Electron 43 + React 19（MPV/Web）+ Web/Docker | Tauri（Rust + React） |
| 音乐来源 | YouTube Music、Spotify、本地、Navidrome/Jellyfin、电台 | 仅插件（需自带元数据/音频插件） | 仅 YouTube Music | 仅自托管（Navidrome、Jellyfin、OpenSubsonic） | 仅插件（需自带元数据/音频插件） |
| 统一搜索与混合队列 | 支持（YT Music + Spotify + 本地 + 服务器） | 通过插件；播放器内支持混合队列 | 不支持（仅 YT Music） | 不支持（仅单个活动服务器） | 通过插件；仅单个活动元数据提供方 |
| 无账号播放 | 支持（内置 YouTube Music） | 支持（取决于所装插件） | 支持（与 YT Music 网页版一致） | 不支持（需登录自托管服务器） | 支持（取决于所装插件） |
| 逐字同步歌词与罗马音/翻译 | 支持：逐字同步、9+ 来源、本地设备生成罗马音/拉丁转写、47 种语言翻译 | 通过 LRCLIB/插件提供同步歌词（未确认支持逐字同步） | 插件：逐行同步（LRCLIB/Genius/Megalobiz/YTMusic）+ 罗马化 | 同步/纯文本（LRCLIB/Genius/NetEase 等）+ Kuroshiro 注音/罗马音 | 插件驱动：逐字同步、假名注音/拼音、罗马化与翻译 |
| EQ / AutoEq / 频谱图 | 10 段（23 个预设）、8,800+ AutoEq、频谱图、独占模式、ASIO | 10 段 EQ + 预设、交叉淡入淡出、响度归一化（v6.2.0）；无 AutoEq/频谱图 | 插件：Web Audio EQ（`bass-booster` 预设）；无 AutoEq/频谱图 | 12 段 EQ（MPV/WebAudio）；无 AutoEq/频谱图 | Web Audio EQ 插件；无 AutoEq/频谱图 |
| 布局 / 主题 / 插件 | 5 种布局、15 款内置主题、市场主题与 JS 插件 | 2 款内置主题（Millennium、Modern）+ ZIP 主题/图标包 + Zipline JS 插件 | 自定义 CSS 主题 + 内置插件开关（SponsorBlock、下载器等） | 内置 + 自定义 JSON 主题（仅桌面端）；无插件商店 | 基础 + JSON 主题 + 主题与插件商店 |
| 投放 / 一起听 / MCP | 投放（Chromecast/DLNA/FCast）、和朋友一起听、远程控制、stdio MCP | Jam 同步房间 + 输出设备选择；无投放/MCP | `music-together`（PeerJS）+ HTTP `api-server`；无投放/MCP | DLNA 投放 + 网页遥控；无一起听/MCP | Nuclear Jam 局域网手机遥控 + HTTP MCP + MPD 服务器；无投放 |
| 本地音乐文件 | 支持（文件夹、监视、标签编辑、含 ALAC/AIFF 在内 9 种格式） | 支持（本地文件浏览器 + 本地歌单/专辑/艺人） | 不支持 | 不支持（仅限服务器托管文件） | 未确认内置本地扫描器 |
| 平台（含 Android TV） | macOS、Win（x64/Arm）、Linux、Android、Android TV、iOS | Win x64、macOS（Arm/Intel）、Linux、Android、iOS IPA（无 Android TV 清单） | Win、macOS、Linux（无移动端/TV） | Win、macOS、Linux、Web/Docker（无移动端/TV） | Win、macOS、Linux（无移动端/TV） |
| 许可证 | MIT 或 GPL-3.0（Windows 版本：GPL-3.0） | AGPL-3.0-or-later | MIT | GPL-3.0 | AGPL-3.0 |

## 界面一览

<p align="center">
  <img src="docs/look-glass.webp" alt="Glass 布局下的两个 MixMusic 窗口：主页上有混合歌单和新歌的推荐行，旁边的面板显示歌曲的评论；以及在歌曲封面流动的色彩上逐字亮起的全屏歌词，封面下方有播放器和音质徽标。" />
</p>

<p align="center"><sub>Glass 布局：旁边显示歌曲评论的主页，以及流动封面上的全屏歌词。</sub></p>

<p align="center">
  <img src="docs/look-listen.webp" alt="MixMusic 特写：逐字亮起的同步歌词，每行下方附有罗马音和英文翻译及其控件；接下来播放队列；带波浪进度条的正在播放控件；以及播放器栏中歌词、播放队列、评论、速度、睡眠定时器、音量和迷你播放器的按钮。" />
</p>

<p align="center"><sub>逐字亮起的歌词，附带罗马音和翻译，专属于你的播放队列，以及播放器的各个按钮。</sub></p>

<p align="center">
  <img src="docs/look-sound.webp" alt="MixMusic 特写：带预设、自动余量（Auto headroom）和 AutoEq 耳机配置文件的 10 段均衡器；Slowed + reverb、Nightcore 和 8D 声音风格；置顶的迷你播放器；以及七种歌词样式。" />
</p>

<p align="center"><sub>带 AutoEq 的 10 段均衡器、声音风格、迷你播放器和七种歌词样式。</sub></p>

<p align="center">
  <img src="docs/look-yours.webp" alt="MixMusic 特写：15 款内置主题；边输入边显示的搜索建议；以及列出每个操作及其快捷键的命令面板。" />
</p>

<p align="center"><sub>15 款内置主题、边输入边搜索，以及命令面板。</sub></p>

## 安装

从[最新版本](https://github.com/fzn0x/mixmusic/releases/latest)下载适合你系统的文件。[Getting started](docs/getting-started.md)（英文）说明该选哪个文件。[网站](https://mixmusic.functionx.dev/zh-cn/#download)上有 macOS、Windows、Linux 和 Android 的按钮，点一下就下载对应的文件。在 Android 上，`mixmusic-<version>-android.apk` 适用于所有手机。

MixMusic 需要 macOS 13 或更高版本；在 Linux 上需要 GTK 4.14 和 WebKitGTK 6.0，即 Ubuntu 24.04、Debian 13、Fedora 40 或更新版本，Ubuntu 22.04、Debian 12 和 Linux Mint 21 不满足。Flatpak 自带所需的库。

也可以用包管理器安装，并保持更新：

- **macOS**（Apple 芯片或 Intel），使用 [Homebrew](https://brew.sh)：

  ```sh
  brew install --cask fzn0x/tap/mixmusic
  ```

- **Linux**（x86_64 或 arm64），使用开启了 flakes 的 [Nix](https://nixos.org)。Nix 从 main 分支最新的源代码构建 MixMusic，比最新版本更新，`nix profile upgrade` 也会跟随 main。`nix run github:fzn0x/mixmusic` 无需安装即可启动。

  ```sh
  nix profile install github:fzn0x/mixmusic
  ```

- **Android**，使用 [Obtainium](https://github.com/ImranR98/Obtainium)，它会安装各版本的 APK 及其更新。在手机上点按这个徽章：

  <a href="https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%22app.mixmusic%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2Ffzn0x%2Fmixmusic%22%2C%22author%22%3A%22fzn0x%22%2C%22name%22%3A%22MixMusic%22%2C%22additionalSettings%22%3A%22%7B%5C%22includePrereleases%5C%22%3Afalse%2C%5C%22apkFilterRegEx%5C%22%3A%5C%22-android-%28arm64-v8a%7Carmeabi-v7a%7Cx86_64%29%5C%5C%5C%5C.apk%24%5C%22%2C%5C%22autoApkFilterByArch%5C%22%3Atrue%7D%22%7D"><img src="docs/obtainium.png" width="161" height="48" alt="Get it on Obtainium" /></a>

  或者选择 **Add app**，在 App source URL 中填入 `https://github.com/fzn0x/mixmusic`，并把 **Filter links by regex** 设为下面这一行。Obtainium 随后会选出适合你手机芯片的 APK，并排除电视版。

  ```text
  -android-(arm64-v8a|armeabi-v7a|x86_64)\.apk$
  ```

- **Android**，使用 [F-Droid](https://f-droid.org)，或其他能读取其仓库的应用。在 F-Droid 中打开“设置 › 仓库”，用下面的地址添加 MixMusic 自己的仓库，然后搜索 MixMusic。此后 F-Droid 会提示每个新版本。[入门指南](docs/getting-started.md#install)（英文）中有可扫描的二维码。

  ```text
  https://mixmusic.functionx.dev/fdroid/repo?fingerprint=3D6FE8C1C678DEA97A8967DFFC47359D90D133B56DF4D212D060072A1D7083A8
  ```

## 社区

任何人都可以从市场（侧边栏中的商店图标）安装社区主题和插件，你也可以添加自己的作品。

### 主题

- **[主题](https://mixmusic.functionx.dev/themes/)**：所有内置主题和社区主题，各以自己的样子呈现，每个主题都有自己的页面。
- **[制作主题](https://mixmusic.functionx.dev/make-a-theme/)**：从任意主题开始，在浏览器中修改它的颜色和字体，边改边看对比度检查结果，然后下载。

### 制作主题

主题就是一个 `theme.json` 文件，用来设置颜色、字体和圆角，它们会显示在用户选择的布局中。[docs/themes.md](docs/themes.md) 列出了所有 token，并给出了一个完整的主题。想试试你的主题，就把它的文件夹放进主题文件夹（用 Settings › Appearance › open themes folder 打开，即“设置 › 外观 › 打开主题文件夹”），然后在 Settings › Appearance 中选择它。

### 制作插件

插件是用 TypeScript 或 JavaScript 编写的小模块，可以添加页面、命令、歌曲操作和小组件。[docs/plugins.md](docs/plugins.md) 是 API 的文档，还附有供编辑器使用的[类型定义](sdk/index.d.ts)。社区里的 [sleep timer](community/plugins/sleep-timer) 和 [spectrum](community/plugins/spectrum) 都是能直接运行的示例。

### 分享作品

1. Fork 本仓库。
2. 添加一个文件夹：主题放在 `community/themes/<id>/`，并附上它的 `theme.json`；插件放在 `community/plugins/<id>/`，并附上它的 `plugin.json` 和 `index.ts`。
3. 运行 `bun install`、`bun run build:plugins`、`go run ./tools/registry` 和 `go run ./tools/registry -check`。
4. 提交一个 pull request，并附上截图。

合并之后，CI 会把它发布到 [registry 分支](https://github.com/fzn0x/mixmusic/tree/registry)，它就会出现在所有人的市场中。详情见 [community/README.md](community/README.md)。

## 无障碍

MixMusic 以 WCAG 2.2 AA 为目标。每个控件都有供屏幕阅读器朗读的名称，也都能用键盘到达；窗口最大可放大到 200%；系统要求减少动态效果时，动画会停止。目前还没有完全达到目标：[无障碍](docs/accessibility.md) 说明了哪些可用、哪些还不可用，以及如何只靠听来上手。如果有什么妨碍你使用 MixMusic，请[告诉我们](https://github.com/fzn0x/mixmusic/issues/new?template=accessibility.yml)。

## 致谢

MixMusic 基于以下项目构建：

- **[MyGo](https://github.com/egoist/mygo)**：MixMusic 所用的桌面框架。MixMusic 使用 MyGo 的原生 UI：从各个页面、播放栏到迷你播放器，每个窗口都由 MyGo 用 Go 自己绘制，不使用 webview。它的命令行工具负责打包应用，包括安装程序，以及应用自我更新所用的签名更新包。
- **[Go](https://go.dev)**：应用使用的语言；以及 [purego](https://github.com/ebitengine/purego)（无需 cgo 即可调用系统库）、[golang.org/x/image](https://pkg.go.dev/golang.org/x/image) 和 [golang.org/x/text](https://pkg.go.dev/golang.org/x/text)。
- **[Sobek](https://github.com/grafana/sobek)**：每个插件运行所在的 JavaScript 引擎。
- **[Nix](https://nixos.org)**：锁定构建正式版本所用的工具，并从源码构建 Linux 版 MixMusic。
- **[GoReleaser](https://goreleaser.com)**：发布正式版本；以及它的 [nFPM](https://nfpm.goreleaser.com)，用来制作 RPM 包。
- **[Bun](https://bun.sh)**：运行构建流程。**[TypeScript](https://www.typescriptlang.org)**：编译插件，并检查插件 SDK 的类型。
- **[Zola](https://www.getzola.org)**：构建网站。
- **[NSIS](https://nsis.sourceforge.io)**：制作 Windows 安装程序；[appimagetool](https://github.com/AppImage/appimagetool) 则用来制作 AppImage。
- **[yt-dlp](https://github.com/yt-dlp/yt-dlp)**：为 MixMusic 自己找不到音频的歌曲找到音频。
- **[SponsorBlock](https://sponsor.ajay.app)**：由 Ajay Ramachandran 及其贡献者建立的开放的、由众包建立的 YouTube 视频片段数据库，MixMusic 在你要求时会跳过其中标记的片段。Uses SponsorBlock data licensed under [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/) from https://sponsor.ajay.app/.
- **[Better Lyrics](https://betterlyrics.org)**：提供逐字同步歌词的服务。
- **[Unison](https://unison.betterlyrics.org)**：开放的、由众包建立的歌词数据库，采用 Unison Community License 许可；**[LRCLIB](https://lrclib.net)**：开放的同步歌词数据库。
- **[kagome](https://github.com/ikawaha/kagome)**：日语形态分析器，读出歌词中的汉字以生成罗马音；搭配 [kagome-dict](https://github.com/ikawaha/kagome-dict) 的 IPA 词典，它由 mecab-ipadic 制成，MixMusic 在第一次打开罗马音时下载。
- **[libopus](https://opus-codec.org)**：MixMusic 的 Opus 解码器移植自它的解码器。**[SharpJaad](https://github.com/jimm98y/SharpJaad)**：[JAAD](https://sourceforge.net/projects/jaadec/) 的 C# 移植版，MixMusic 的 AAC 解码器就源自它。
- **[Chromium](https://www.chromium.org)** 的 Web Audio：均衡器的滤波器、音量均衡和可视化效果，分别移植自它的 biquad、DynamicsCompressor 和 AnalyserNode。
- **[AutoEq](https://github.com/jaakkopasanen/AutoEq)**：由 Jaakko Pasanen 及其贡献者建立，它的配置文件用来校正耳机的音色，采用 [Equalizer APO](https://sourceforge.net/projects/equalizerapo/) 的格式。
- **[go-mp3](https://github.com/hajimehoshi/go-mp3)** 和 **[jfreymuth/vorbis](https://github.com/jfreymuth/vorbis)**：解码你电脑上的 MP3 和 Vorbis 文件；**[Xiph.Org](https://xiph.org)**：`flac` 和 `ogg` 所读取的 FLAC 和 Ogg 格式出自它。
- **[FFmpeg](https://ffmpeg.org)**：解码器的测试以它作为对照。
- **[Selawik](https://github.com/microsoft/Selawik)**、**[Quicksand](https://github.com/andrew-paglinawan/QuicksandFamily)**、**[Roboto Flex](https://github.com/googlefonts/roboto-flex)**、**[Archivo](https://github.com/Omnibus-Type/Archivo)** 和 **[Inter](https://github.com/rsms/inter)**：窗口中使用的字体。
- **[Material Color Utilities](https://github.com/material-foundation/material-color-utilities)**：Material 主题的颜色移植自它的 HCT 色彩科学。
- **[FCast](https://docs.fcast.org)**：MixMusic 用来在 FCast 接收器上播放的开放协议。MixMusic 是它的独立实现，与 FUTO 没有关联；FCast 是 FUTO 的注册商标。
- **[Kevin MacLeod](https://incompetech.com)**：网站中播放的是他的音乐，采用 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) 许可。

[致谢](docs/credits.md)列出了 MixMusic 所基于的每个项目、论文和标准。

## 参与贡献

欢迎提交修复、新功能、主题、插件和 bug 报告。

- **报告问题**：在 Settings › About › report a problem（设置 › 关于 › 报告问题）中报告。它会新建一个 GitHub issue，并自动填好你的版本、系统、主题和插件。你也可以自己[新建 issue](https://github.com/fzn0x/mixmusic/issues/new)。
- **提交改动**：以 pull request 的形式提交。[CONTRIBUTING.md](CONTRIBUTING.md) 说明了需要运行的检查、提交信息的风格，以及用户能感知到的改动需要附带的更新日志条目。
- **分享主题或插件**：见[社区](#社区)。
- **私下报告安全漏洞**：按 [SECURITY.md](SECURITY.md) 的说明进行。

所有参与者都要遵守[行为准则](CODE_OF_CONDUCT.md)。[CONTRIBUTORS.md](CONTRIBUTORS.md) 列出了以代码、想法和问题报告帮助塑造 MixMusic 的人，感谢他们。

## 许可证

MixMusic 采用双重许可：你可以任选 [MIT 许可证](LICENSE-MIT)或 [GNU General Public License, version 3](LICENSE-GPL) 来使用它。贡献同时以这两种许可证接受。`fonts` 中的字体采用 SIL Open Font License：[Selawik 的许可证](fonts/OFL.txt)、[Quicksand 的许可证](fonts/quicksand-OFL.txt)、[Roboto Flex 的许可证](fonts/robotoflex-OFL.txt)、[Archivo 的许可证](fonts/archivo-OFL.txt)和 [Inter 的许可证](fonts/interdisplay-OFL.txt)。Opus 解码器移植自 libopus，采用[它的 BSD 许可证](opus/LICENSE.libopus)；AAC 解码器源自 SharpJaad，采用[它的 MIT 许可证](aac/LICENSE.sharpjaad)；HCT 色彩科学移植自 Material Color Utilities，采用[它的 Apache 许可证](internal/hct/LICENSE.material-color-utilities)。其他部分沿用它们所源自项目的许可证，例如 Chromium 的 Web Audio 的滤波器、go-mp3、jfreymuth/vorbis、kagome 和 Unihan 数据：[许可证](docs/license.md)逐一列出了它们。

MixMusic 的 Windows 版本包含一个仅采用 GPL 第 3 版的包，因此这些版本整体上采用 GPL 第 3 版：[许可证](docs/license.md)说明了是哪个包，以及如何在不包含它的情况下构建。

MixMusic 与 Spotify 和 Google 没有任何关联，也未获得它们的认可或赞助。它通过这些服务自己的接口，播放它们向用户提供的内容；请在它们的条款允许的范围内使用。Spotify 和 YouTube Music 是其各自所有者的商标。

## 星标历史

<a href="https://www.star-history.com/#fzn0x/mixmusic&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
    <img alt="星标历史图表" src="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
  </picture>
</a>

## 贡献者

感谢每一位用代码、主题、插件、翻译、想法和 bug 报告塑造 MixMusic 的贡献者。完整名单请见 [CONTRIBUTORS.md](CONTRIBUTORS.md)。

<a href="https://github.com/fzn0x/mixmusic/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=fzn0x/mixmusic" alt="MixMusic 贡献者" />
</a>
