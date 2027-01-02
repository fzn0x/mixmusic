# Getting started
<!-- docs: group=start order=10 -->

MixMusic is a free music player for Spotify and YouTube Music on macOS, Windows, Linux, Android, iPhone and iPad. This page installs it and shows you around.

MixMusic puts both services in one window: one search looks through YouTube Music and Spotify at once, one queue plays tracks of either, and your liked songs and mixes hold tracks of both. YouTube Music plays as soon as you open it, with no account. Spotify, and your own YouTube Music library, are there once you sign in. MixMusic has no account, server, analytics or telemetry of its own, and it is open source, under the MIT license or the GPL 3.0.

## Install

[The website](https://mixmusic.functionx.dev/#download) has a button that
downloads the file for macOS, Windows, Linux and Android. Or take it from the
[latest release](https://github.com/fzn0x/mixmusic/releases/latest):

- **macOS 13 and later**, on Apple silicon or Intel: `mixmusic-<version>-macos13-universal.dmg`. Open it and move MixMusic into your Applications folder. Or let [Homebrew](https://brew.sh) install it, and `brew upgrade` update it:

  ```sh
  brew install --cask fzn0x/tap/mixmusic
  ```

- **Windows 10 and 11**, on x64 or Arm: the installer, `mixmusic-<version>-windows-<arch>-setup.exe`, or the portable zip, `mixmusic-<version>-windows-<arch>-portable.zip`, which you unpack anywhere and start with `MixMusic.exe`. When MixMusic runs from the install folder, the installer, and the uninstaller, asks "MixMusic is running. Close it to continue?": **OK** asks its windows to close and, after 10 seconds, stops what still runs, as a copy hidden in the tray; **Cancel** stops the install. If one still won't stop, it says "MixMusic is still running. Quit it, then try again." and quits. A silent install, with `/S`, closes MixMusic without asking. MixMusic's own updates don't run the installer: they replace its files while it runs, and the new version starts when MixMusic restarts.
- **Linux**, on x64 or Arm64, with GTK 4.14 and WebKitGTK 6.0, as Ubuntu 24.04, Debian 13 and Fedora 40 have, or newer: the `.deb` for Debian, Ubuntu and their derivatives, the `.rpm` for Fedora and openSUSE, the AppImage for any Linux (make it executable with `chmod +x`, then open it), the Flatpak for any Linux, or the `.tar.gz` archive with its `install.sh`, which installs MixMusic in your home folder. Their names have `gtk4` in them, as `mixmusic-<version>-linux-gtk4-<arch>.deb`. Ubuntu 22.04, Debian 12 and Linux Mint 21 have older libraries: they stay on 0.5.14, or run the Flatpak, which brings its own. Or let [Nix](https://nixos.org), with its flakes turned on, build it from the newest source on main, which is ahead of the latest release; `nix profile upgrade` follows main, and `nix run github:fzn0x/mixmusic` starts it without installing it:

  ```sh
  nix profile install github:fzn0x/mixmusic
  ```

- **Android TV and Google TV**: `mixmusic-<version>-android-tv.apk`, for every chip, or the smaller APK of the TV's chip: `-armeabi-v7a.apk` for most TV boxes and sticks. Install it with a file manager that installs apps; MixMusic then shows on the TV's home screen. The remote's arrows move through MixMusic, and its OK presses what they reach. On a slider, such as the volume, the arrows along it set it, and the other two move on.
- **Android 8 and later**, phones, tablets and Chromebooks: `mixmusic-<version>-android.apk`, which works on every one of them. Open it on the device, and let your browser install apps when Android asks. It is about 110 MB, as it holds the code of three chips. If you know your device's chip, its own APK is 80 to 95 MB: `-android-arm64-v8a.apk` for nearly every phone and tablet since 2017, `-android-armeabi-v7a.apk` for older and low-cost ones, `-android-x86_64.apk` for Chromebooks. Or let [Obtainium](https://github.com/ImranR98/Obtainium) install the release's APK and its updates. On the device, tap the badge:

  <a href="https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%22app.mixmusic%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2Ffzn0x%2Fmixmusic%22%2C%22author%22%3A%22fzn0x%22%2C%22name%22%3A%22MixMusic%22%2C%22additionalSettings%22%3A%22%7B%5C%22includePrereleases%5C%22%3Afalse%2C%5C%22apkFilterRegEx%5C%22%3A%5C%22-android-%28arm64-v8a%7Carmeabi-v7a%7Cx86_64%29%5C%5C%5C%5C.apk%24%5C%22%2C%5C%22autoApkFilterByArch%5C%22%3Atrue%7D%22%7D"><img src="obtainium.png" width="161" height="48" class="trademark" alt="Get it on Obtainium" /></a>

  It opens a page of Obtainium's website, which has analytics and ads of its own. The page opens Obtainium with MixMusic's address and settings filled in, and offers Obtainium if you don't have it. To skip the page, tap <a href="obtainium://app/%7B%22id%22%3A%22app.mixmusic%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2Ffzn0x%2Fmixmusic%22%2C%22author%22%3A%22fzn0x%22%2C%22name%22%3A%22MixMusic%22%2C%22additionalSettings%22%3A%22%7B%5C%22includePrereleases%5C%22%3Afalse%2C%5C%22apkFilterRegEx%5C%22%3A%5C%22-android-%28arm64-v8a%7Carmeabi-v7a%7Cx86_64%29%5C%5C%5C%5C.apk%24%5C%22%2C%5C%22autoApkFilterByArch%5C%22%3Atrue%7D%22%7D">this link</a> on [MixMusic's website](https://mixmusic.functionx.dev/docs/getting-started/): GitHub shows it without its address.

  Obtainium asks before it adds MixMusic, and before it replaces the settings of one it already has. Then open MixMusic in its list and tap **Install**.

  Or fill them in yourself: choose **Add app**, enter `https://github.com/fzn0x/mixmusic` as the App source URL, and set **Filter links by regex** to the line below. Obtainium then picks the APK of your device's chip, and leaves the TV's out:

  ```text
  -android-(arm64-v8a|armeabi-v7a|x86_64)\.apk$
  ```

  Or let [F-Droid](https://f-droid.org), or another app that reads its repositories, install and update it, from MixMusic's own repository. In F-Droid, open Settings › Repositories, tap **+**, and scan this code:

  <p><img src="fdroid.png" width="212" height="212" alt="A QR code of the address of MixMusic's F-Droid repository" /></p>

  On the phone itself, [its page](https://mixmusic.functionx.dev/fdroid/) opens it in F-Droid. Once it is added, search for MixMusic. The code holds this address, which you can also enter by hand:

  ```text
  https://mixmusic.functionx.dev/fdroid/repo?fingerprint=3D6FE8C1C678DEA97A8967DFFC47359D90D133B56DF4D212D060072A1D7083A8
  ```

  It has the last three releases, a while after GitHub has them, as the APK that works on every chip. That is the same MixMusic, with the same signature: it updates one you installed from GitHub or with Obtainium, and they update it. F-Droid shows two notes on it: YouTube Music and Spotify aren't free network services, and from 0.5.15 the APK holds Discord's Social SDK, which is closed source.

  In the car, MixMusic shows in Android Auto once you allow apps from outside Google Play there: see [In the car with Android Auto](desktop.md#in-the-car-with-android-auto).

- **iPhone and iPad**, iOS and iPadOS 17 and later, from MixMusic 0.5.15: `mixmusic-<version>-ios.ipa`, one file for both. It isn't on the App Store, so a sideloading tool installs it, signed with your own Apple ID, a free one too. [AltStore Classic](https://faq.altstore.io) and [SideStore](https://docs.sidestore.io) also update it, when you add MixMusic's source to them, the address below, and install MixMusic from it:

  ```text
  https://github.com/fzn0x/mixmusic/releases/latest/download/mixmusic-altstore.json
  ```

  [Sideloadly](https://sideloadly.io), on Windows or a Mac, installs the IPA you download, and each new version's over it. Each tool needs a computer, SideStore only the first time, and the device's Developer Mode, in Settings › Privacy & Security. With a free Apple ID, Apple lets the app open for 7 days after it's signed: the tool signs it again before then, AltStore Classic and Sideloadly while the device reaches their program on your computer, SideStore on the device itself. AltStore PAL, AltStore's version for the EU, Japan and Brazil, takes only apps that Apple has notarized, so not this one. On a Mac with Xcode, you can also [build MixMusic](architecture/phones.md) for your own device.

`<arch>` is `amd64` for x64 and `arm64` for Arm. Each release lists `SHA256SUMS` to check the downloads with, and files you don't need, which installed copies update from. Every download is on the [latest release](https://github.com/fzn0x/mixmusic/releases/latest).

The installers, the portable zip and the Linux archive update themselves: MixMusic looks for a new version at start and every few hours, and asks before it installs one, unless you let it install updates by itself. The `.deb`, the `.rpm`, the AppImage and the Flatpak can't replace their own files, so MixMusic tells you when a new version is out and offers its file: the button opens the file's address on the release in your browser, and you install it as you did the first. For a Flatpak that is the bundle of its own architecture, so an Arm64 Flatpak is offered the Arm64 one. The Android APK tells you of a new version the same way, and offers its APK, which installs over your copy once your browser downloaded it. A Nix build offers no file: it updates with your Nix configuration. Nor does an iPhone's or an iPad's: AltStore Classic and SideStore show a new version by themselves, and with Sideloadly you install the new release's IPA over it. The TV build has no button, as a TV mostly has no browser: it shows the APK's address and a QR code, to download the file on a phone or a computer, copy it to the TV and install it with a file manager or `adb install`. [Settings › About](settings.md#about) shows your version and the newest one.

The Windows installer, macOS's list of languages for the app (System Settings › General › Language & Region › Applications) and the Linux desktop entry come in 46 of MixMusic's languages, as German, Arabic, Japanese and Brazilian Portuguese; the installer picks the one Windows shows. On macOS, the prompts that ask to find devices on your local network (for [casting](casting.md) and the remote control) and to hear Spotify's audio (for the visualizer and the moving cover) are in them too. Twenty languages, Amharic, Azerbaijani, Bengali, Filipino, Gujarati, Hausa, Hindi, Kazakh, Khmer, Kannada, Malayalam, Marathi, Burmese, Nepali, Punjabi, Sinhala, Swahili, Tamil, Telugu and Urdu, are in the app but not there: the installer, macOS's list and the desktop entry name MixMusic in English.

## The first launch

- **macOS.** The app isn't notarized by Apple yet, so the first time you open it, macOS says it can't check it. Open it anyway from System Settings › Privacy & Security › Open Anyway, or run this once in Terminal:

  ```sh
  xattr -dr com.apple.quarantine /Applications/MixMusic.app
  ```

- **Windows.** The installer isn't signed yet, so SmartScreen may warn about it: choose More info, then Run anyway. Signing in to YouTube Music and playing Spotify in MixMusic itself need the WebView2 Runtime, which Windows 11 includes. On Windows 10, install it from [Microsoft](https://developer.microsoft.com/microsoft-edge/webview2/).
- **Linux.** MixMusic needs GTK 4.14 and WebKitGTK 6.0 (its window and the sign-in to YouTube Music), a Vulkan driver, and PulseAudio (which PipeWire serves too) or ALSA. Keeping your sign-ins in the system's keyring needs `libsecret`. The tray icon needs no library, only a desktop that shows tray icons. The `.deb` and the `.rpm` install them and the Flatpak brings them; for the AppImage and the archive:

  ```sh
  # Debian and Ubuntu
  sudo apt install libgtk-4-1 libpulse0 libwebkitgtk-6.0-4 mesa-vulkan-drivers libsecret-1-0
  # Fedora
  sudo dnf install gtk4 pulseaudio-libs webkitgtk6.0 mesa-vulkan-drivers libsecret
  ```

  MixMusic carries no font for Chinese, Japanese and Korean letters, and on Linux a letter that no installed font has shows as blank space. The `.deb` and the `.rpm` ask for one (`fonts-noto-cjk`, or a font that provides `font(notosanscjkjp)`), and the AUR package lists `noto-fonts-cjk` as optional. `dpkg -i` skips what a package only recommends, and pacman only prints what is optional, so for those, the AppImage, the archive and the Flatpak, install a font yourself and restart MixMusic:

  ```sh
  # Debian and Ubuntu
  sudo apt install fonts-noto-cjk
  # Fedora
  sudo dnf install google-noto-sans-cjk-vf-fonts
  # Arch
  sudo pacman -S noto-fonts-cjk
  ```

  The Flatpak reads the fonts of your system too. `fc-list :lang=ja` prints the fonts you have for Japanese; it prints nothing when there is none. When MixMusic shows letters that none of your fonts has, a toast says so, with the package to install and a **How to fix** button that opens [Troubleshooting](troubleshooting.md).

- **yt-dlp, on every system.** MixMusic finds the audio of most YouTube Music tracks itself. For the rest, such as tracks made for children, it runs [yt-dlp](https://github.com/yt-dlp/yt-dlp). Until yt-dlp is there, Home says "Some tracks need yt-dlp", with a button that installs it; Settings › Playback › Tools installs it too, and MixMusic keeps the copy it installed up to date. yt-dlp needs a JavaScript runtime: [Deno](https://deno.com), Node.js, Bun or QuickJS, which MixMusic finds once you install one. The Flatpak has Node.js. [Where the audio streams come from](streams.md#when-yt-dlp-is-needed) tells which tracks need it.

The first time, MixMusic asks which music services it shows: tick
Spotify, YouTube Music, both or neither. Settings › Accounts ›
[Music services](accounts.md#music-services) changes it later. MixMusic
then opens on Home in the [Blend layout](look-and-feel.md#layouts). Your settings and library stay in a [data folder](data-and-privacy.md#the-data-folder) of your own: `%AppData%\MixMusic` on Windows, `~/Library/Application Support/MixMusic` on macOS and `~/.config/MixMusic` on Linux.

### The Flatpak

The Flatpak runs MixMusic in a sandbox, which sees the network, the sound server, the display and the GPU, and none of your home folder. It keeps its settings and library in `~/.var/app/io.github.fzn0x.mixmusic`, apart from a `.deb`, `.rpm`, AppImage or archive copy, and both can run at once. [Clear, move or reset](data-and-privacy.md#clear-move-or-reset) tells how to bring another copy's settings and library over.

The files are `mixmusic-<version>-linux-amd64.flatpak` and `mixmusic-<version>-linux-arm64.flatpak`, the second for the Raspberry Pi 5, Asahi Linux and Snapdragon laptops. Open the file with your software center, or run `flatpak install ./mixmusic-<version>-linux-<arch>.flatpak`; the first time, Flatpak fetches the GNOME runtime from Flathub. GTK and WebKitGTK come with that runtime, and the Flatpak brings the tray's library and Node.js for yt-dlp itself.

MixMusic isn't on Flathub for now: install the release's `.flatpak`. MixMusic's source also builds as Flathub builds apps: CI checks that build when a change touches it, and once a week. A copy built so calls itself Flathub in Settings › About, tells you a new version comes through your software center, offers no `.flatpak` to download, and runs the yt-dlp that comes with it, unless you chose another, rather than downloading one.

In the Flatpak, start at login goes through your desktop, which may ask you first, and a yt-dlp of your own must be in `~/.var/app/io.github.fzn0x.mixmusic`, as the sandbox sees no other folder. A Discord app that isn't a Flatpak shows what plays only if it was running when MixMusic started.

## The window

![MixMusic's window on Home, in its default look: the sidebar on the left, with its pages and Your mixes under them, the top bar with the back and forward arrows, Refresh and the search box, Home's Jump back in, Add Spotify, Liked songs and Your mixes tiles over its Recently played shelf, and the player bar along the foot](shots/home.webp)

The window has the system's own title bar and buttons on Windows and Linux. On macOS the traffic lights sit over the window. The title bar is light or dark as the [theme](look-and-feel.md#themes) is. The window opens at 1280 by 820, and no smaller than 940 by 600, and comes back at the size and place the last run left it, kept in `window-state.json` in the data folder. On a screen smaller than that, it opens fitting the screen; a window the last run left out of reach, with its title bar off the screen, is moved back within it, and a place on a screen that is no longer connected isn't used. A maximized or full-screen window stays so, but one quit from the [full-screen player](desktop.md#the-full-screen-player). F11 (⌃⌘F on macOS) puts the window in [full screen](desktop.md#full-screen), or takes it out.

### The sidebar

The sidebar on the left goes to MixMusic's pages: Home, Search, Explore, Library, Stats, [Marketplace](marketplace.md) and [Settings](settings.md), then the pages plugins add. Under them, Your mixes lists your liked songs, your downloads once you have some, and each [mix](library.md#mixes) you made, with how many tracks each holds; its + button makes a new mix. At its foot, a card shows what plays, and opens the now playing page; with nothing loaded it says "Nothing playing yet". The button beside MixMusic's name folds the sidebar to its icons, as Ctrl+B (⌘B on macOS) does; in a narrow window it folds by itself. On macOS, the window's buttons take the left of that top row, with the fold button, and the logo and name go under them.

While a track plays and another is up next, the card's cover turns over after about 5 seconds to show "Up next" and the next track's title, then turns back after as long. It doesn't turn while paused, while the next track is the same one, in the folded sidebar, or while the system asks for [less motion](look-and-feel.md#reduced-motion). In a window too short to show the card whole above the player bar, the card goes, in every layout; in Blend, Expressive and Crate the sidebar's pages first sit a little closer to keep its room.

- **Home** has your own tiles first: Jump back in plays the track you played last, then Liked songs and Your mixes, and Add Spotify while you aren't signed in to it. Then come your shelves, such as Recently played, [New from artists you follow](library.md#new-releases), and those of YouTube Music and Spotify. The pivots at the top keep Everything, only Yours, only Spotify's or only YouTube Music's, and [Edit home](home.md#arrange-home) moves, hides and adds its shelves.
- **Explore** has YouTube Music's new albums, singles and trending songs, its charts, and its moods and genres, each with playlists of its own.
- **Library** has your liked songs, mixes, podcasts, downloads and history, and your library on each service you signed in to: see [Your library](library.md).
- **Stats** shows what you listened to, day by day, over any week, month or year: see [Stats](library.md#stats).

### The top bar

The top bar holds the back and forward arrows, which return to a page as it was: scrolled where it was, with what you typed there and the focus where it was. Alt+Left and Alt+Right (⌘[ and ⌘] on macOS) and the back and forward buttons of a mouse do the same. MixMusic keeps the last 100 pages, and the state of the 10 nearest the one shown. Beside them are [Refresh this page](settings.md#refresh-a-page), which asks the services again for what the page shows (F5, or ⇧⌘R on macOS). [Pulling a page down](settings.md#pull-to-refresh) past its top refreshes it too. Then comes the search box, "Search Spotify and YouTube Music" (Ctrl+F, ⌘F on macOS), which suggests searches, songs, albums, artists and playlists as you type: see [Playing music](playing-music.md#search). Once you scroll down a playlist, an album, an artist or your liked songs, the top bar shows its cover and name, with Play, Shuffle and Download. While you're signed in to YouTube Music, the picture of the account in use comes next: it opens a menu of your [accounts and channels](accounts.md#several-google-accounts-and-brand-channels) to switch between. The button at the right of the top bar, which shows its key, opens the [command palette](settings.md#the-command-palette).

### The player bar

The player bar runs along the foot of the window. In the Blend and Expressive layouts it floats over it; Crate and Tiles keep it at the foot.

- **On the left,** what plays: its cover, which opens the now playing page (and its menu, on a right click), its title, which opens its album, and its artists. The line under the title says "via YouTube Music" for a Spotify track that plays from YouTube Music, "on Spotify" for one on Spotify Connect (see [How Spotify tracks play](playing-music.md#how-spotify-tracks-play)), the [speed](playing-music.md#speed) when it isn't 1×, and "waiting for the network" when the [network dropped](playing-music.md#without-the-network). In a wide window, the track that plays next shows under it. The heart [likes](library.md#liked-songs) the track and the thumbs-down [dislikes](playing-music.md#dislikes-and-skipping) it.
- **In the middle,** Shuffle, Previous, Play or Pause, Next and Repeat, and the seek bar with the time and the length.
- **On the right,** the 5.1 button for a track that has a 5.1 surround mix, Lyrics, Queue, Comments where the window has room for it, the [cast button](casting.md) while a Chromecast, a Google Home or Nest speaker, a TV with Chromecast built in, a DLNA renderer or an FCast receiver is on your network, the Spotify Connect devices when Spotify tracks play on Spotify Connect, Speed, the [output device](playing-music.md#the-output-device) where the window has room for it, the volume, and the [mini player](desktop.md#the-mini-player).

### Up next, lyrics and now playing

- **Up next,** the queue, opens at the right of the window from the Queue button, or with Ctrl+J (⌘J): the track playing, then what plays after it. See [The queue and Up next](playing-music.md#the-queue-and-up-next).
- **The lyrics panel** opens in the same place from the Lyrics button, or with Ctrl+Shift+L (⇧⌘L): see [Lyrics](lyrics.md). For a podcast episode, the same button shows [its details](podcasts.md#episode-details-and-chapters).
- **The comments** of the track that plays, YouTube's, open there too from the Comments button: see [Comments](playing-music.md#comments). MixMusic reads them only.
- **The now playing page** gives the track the whole window: open it with its cover in the player bar, the card in the sidebar, or Alt+4 (⌥4). It shows the cover with a visualizer over its foot (or the [picture of a music video](playing-music.md#the-picture-of-music-videos), if you turn that on), the artists and the album, the seek bar, play and next, like and dislike, the lyrics, the [widgets of plugins](marketplace.md#what-a-plugin-can-do), and at its foot the songs, playlists and artists YouTube Music relates to the track (whose YouTube Music shelves can also expand in place with **More**, as on [Home](home.md#what-it-shows)).

![The now playing page of アイドル by YOASOBI: its cover with the visualizer over its foot, the seek bar, play, next, like and dislike, and its synced lyrics under the Synced, Plain text, Translate and Romaji switches, with Up next open at the right of the window](shots/now-playing.webp)

### The command palette and shortcuts

The command palette, Ctrl+K (⌘K on macOS), finds every command by its name, plugins' commands too, with its key beside it. Type anything and it also offers to search for it, and to search the settings for it. These keys work from the start; [Settings › Shortcuts](settings.md#change-a-shortcut) changes any of them, and gives keys to the commands that have none:

| Keys | What they do |
|---|---|
| Space or K | Play or pause |
| ← and →, or J and L | Back or forward 10 seconds, or by an episode's skips |
| ↑ and ↓ | Volume up or down |
| M | Mute |
| Ctrl+← and Ctrl+→ (⌘ on macOS) | Previous and next track, which Shift+N plays too |
| Ctrl+S, Ctrl+R | Shuffle, and Repeat |
| Ctrl+L, Ctrl+D | Like or dislike what plays |
| Ctrl+F or / | Search |
| H and Shift+H | The next [heading](accessibility.md#keys-worth-knowing) in the window, or the one before |
| Ctrl+J, Ctrl+Shift+L | Show or hide the queue, or the lyrics |
| Alt+1 to Alt+5 (⌥ on macOS) | Home, Library, Liked songs, Now playing, Explore |
| Ctrl+M (⇧⌘M on macOS) | Mini player |
| Ctrl+B | Fold or unfold the sidebar |
| Ctrl+, | Settings |
| Ctrl+= and Ctrl+-, Ctrl+0 | Zoom in and out, back to 100% |
| F5 (⇧⌘R on macOS) | Refresh this page |

On macOS, ⌘ takes the place of Ctrl in every one of them. The [media keys](desktop.md) of your keyboard and headphones work too, and Settings › Shortcuts can set [keys that control the music from any app](desktop.md#global-shortcuts).

## What works without an account

With no account at all, MixMusic:

- searches YouTube Music and plays it, with its home shelves, Explore, artists, albums, playlists, [podcasts](podcasts.md) and [radios](playing-music.md#autoplay-and-radios);
- keeps your liked songs, dislikes, mixes, history and stats on your computer, in [your library](library.md);
- shows [lyrics](lyrics.md), [downloads tracks](library.md#downloads) to play without the network, and keeps the tracks you played in its [offline cache](library.md#the-offline-cache);
- shows what plays on your [Discord profile](desktop.md#discord), from the Discord app on your computer, with nothing to set up in the release's downloads (Settings › Desktop turns it off; [other copies](desktop.md#your-own-discord-application) need an application ID of yours), and from an [Android phone or tablet](accounts.md#discord-on-a-phone-or-a-tablet), through its Discord app, or an iPhone or an iPad, once you link your Discord account, in the builds with Discord's Social SDK (Settings › Accounts turns it off).

Every account is optional, and you add them in Settings › Accounts: [Accounts](accounts.md) tells each step.

### What each account adds

- **YouTube Music.** Sign in with [Google's own page](accounts.md#the-sign-in-window) in a window MixMusic opens, or [import the session of a browser](accounts.md#import-from-a-browser) you signed in with. You get your home feed, your library (playlists, albums, artists you follow and liked songs), likes and dislikes that reach YouTube Music, saving albums and playlists, making and deleting playlists, and a [brand channel](accounts.md#several-google-accounts-and-brand-channels) of your account if you have one. What you play joins your YouTube Music history, so its home and radios learn from it, and podcast episodes [go on where you left them](podcasts.md#with-youtube-music) on your phone. Tracks play the same signed in or out, unless you choose [Play audio as your account](playing-music.md#play-audio-as-your-account), which asks as you for every track, or only for those YouTube asks to sign in to play; with it off, such a track's toast offers to play it as you, once.
- **Spotify.** Sign in with your Spotify web session, free or Premium, with no developer app: [Spotify](spotify.md) walks you through it. You can then search Spotify too, see your Spotify library, and like, save and follow there. Spotify tracks play from their recording on YouTube Music, which needs no Premium. To play them in MixMusic itself (with Premium, on Windows and macOS) or on Spotify Connect (with Premium), sign in with a Spotify app of your own instead, as Spotify lets an app serve up to five accounts, and only while the app's owner has Premium.
- **Last.fm.** Make a Last.fm API account of yours, which takes Last.fm Pro, its paid plan (the settings link to its form and tell what to type), paste its API key and shared secret, and approve MixMusic in your browser: what you listen to joins your Last.fm profile once half of a track, or four minutes of it, played. Scrobbles made offline are sent once you're back online. On Android there is also [a way without a key](accounts.md#lastfm).
- **ListenBrainz.** Paste the user token of your free ListenBrainz account, or one of a server of your own, such as Maloja: what you listen to joins your listens there by the same rules, beside Last.fm or without it.
- **Libre.fm.** Connect, and approve MixMusic on Libre.fm's page in your browser, or on another GNU FM server's: what you listen to joins your profile there by the same rules, with no API account to create.

## Next

- [Playing music](playing-music.md): search, the queue, radios, the sound and speed.
- [Your library](library.md): liked songs, mixes, downloads, history and stats.
- [Lyrics](lyrics.md): synced lyrics, translations and Latin letters.
- [Podcasts](podcasts.md): shows, episodes and where you left them.
- [Troubleshooting](troubleshooting.md), when something doesn't work.
