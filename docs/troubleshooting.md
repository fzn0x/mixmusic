# Troubleshooting
<!-- docs: group=start order=90 -->

MixMusic writes what goes wrong to `mixmusic.log`, without your sign-ins:
[Settings › About](settings.md#about) › open logs folder shows it, beside
the reports of any crash, in
[the logs folder](data-and-privacy.md#the-logs-folder). Settings › About ›
report a problem opens a new issue on GitHub with your version, system,
tools, theme and plugins filled in; attach the log after reading it. After
a crash, MixMusic offers to report it the next time it starts. A
phone, a tablet or a TV can't open the logs folder: Settings › About ›
save the log asks where to save `mixmusic.log`, and after a crash
MixMusic asks where to save the crash report, to attach them to the
issue.

![Settings › About: the version of MixMusic and whether it's the newest, with the Report a problem and Open logs folder buttons under it, and the Updates group below](shots/about.webp)

## Tracks that fail to play

When a track can't play, a toast says why, and MixMusic moves on to the
next one. Its **details** shows what MixMusic tried, in turn, and why each
try failed, with the time:

- Spotify Connect, or Spotify in MixMusic, before a Spotify track plays
  from YouTube Music;
- YouTube's player API, then yt-dlp, which find a track's stream;
- the stream itself, as many times as MixMusic tried it again;
- a download or the offline cache, or a file on this computer.

**copy** puts it all on the clipboard, as text ready for an issue, with
MixMusic's version and your system. The details show in the language of the window, and **copy** keeps them in English, as the logs do, so that an issue can be read by anyone. It leaves out the names of your
accounts, cookies and tokens, your computer's addresses, and the name of
your home folder, which a path shows as `~`.

The last 10 stay until MixMusic closes, in
[Settings › About](settings.md#about) › Recent playback errors, each with
its **details**. The toast says so too, for you to report the problem after
it's gone. The keyboard reaches **details** in the toast with
<kbd>Tab</kbd>, and **copy** has the focus as the details open. A track
the playback settings can make play, as one YouTube plays only to
signed-in viewers, offers **settings** in its toast instead, which opens
Settings › Playback; its details stay in Settings › About.

## Common problems

- **A YouTube Music track doesn't play.** It says why: some are not
  available in your country. Some YouTube plays only to signed-in viewers,
  signed-in adults or a channel's members, which
  [Play audio as your account](playing-music.md#play-audio-as-your-account)
  may play: the toast says whether your account was asked, and
  [what to change](streams.md#when-a-track-needs-an-account) when it
  wasn't, with **settings**, which opens Settings › Playback. While Play
  audio as your account is off, it offers **play as your account** in
  its place, which plays that track as your account, once. The log says
  why too. The tracks MixMusic can't find the audio of itself, such as those
  made for children, [need yt-dlp](streams.md#when-yt-dlp-is-needed): check
  Settings › Playback that it is installed, and a JavaScript runtime found. MixMusic updates the yt-dlp it
  installed every day, as an old one stops finding streams; one of your
  own, chosen there, you keep up to date yourself (`yt-dlp -U`, or your
  package manager).
- **The JavaScript runtime is not found.** Opened from the Finder, the Dock
  or a desktop menu, MixMusic does not get the `PATH` of your terminal. It
  also looks where Homebrew, Deno, Bun, Volta, Scoop and WinGet install;
  elsewhere, choose the runtime in Settings › Playback.
- **YouTube Music signed you out.** Settings › Accounts says so when YouTube
  [ends the session](accounts.md#when-youtube-ends-the-session), as it does
  when you sign out of Google everywhere or change your password. Sign out
  there, then sign in again.
- **Google refuses the sign-in window** with "This browser or app may not
  be secure". Google decides this; try again later, or from another
  network. Or sign in with a browser instead, in Settings › Accounts:
  [sign in with your browser](accounts.md#sign-in-with-your-browser), with
  a profile of its own,
  [import the session](accounts.md#import-from-a-browser) of a browser you
  signed in to YouTube Music with, or
  [paste the Cookie header](accounts.md#paste-a-cookie-header) of a request
  of a signed-in music.youtube.com tab. On a phone, a tablet or a TV, sign
  in [from MixMusic on your computer](accounts.md#on-a-phone-or-a-tablet).
- **Importing a browser's session fails.** Close the browser first: while
  it runs, it may hold its cookies, or not have saved a new sign-in yet.
  Recent Chrome on Windows seals its cookies against other programs:
  import from Firefox there, or paste a cookie header. On macOS, reading
  Safari's cookies takes Full Disk Access for MixMusic, in System
  Settings › Privacy & Security. Zen and Helium are read from their
  profile folders: give the folder when MixMusic doesn't find it. On
  Linux, a browser installed from Flathub is in the list as "Chrome
  (Flatpak)", and so on, read from its folder in `~/.var/app`: Firefox,
  Chrome, Chromium, Edge and Brave.
- **Spotify plays from YouTube Music, not in MixMusic.** Spotify
  [plays in MixMusic](spotify.md#how-spotify-tracks-play) on Windows and
  macOS, with Premium, and with a sign-in made since MixMusic played
  Spotify itself: Settings › Playback asks you to sign in again when yours
  is older.
- **The visualizer stays flat for Spotify on a Mac.** It hears Spotify in
  MixMusic from macOS 14.2 on, once you allowed MixMusic to record what
  other apps play, as macOS asks the first time. Allow it in System
  Settings › Privacy & Security › Screen & System Audio Recording, then
  play the track again. The log says why it can't hear.
- **Spotify refuses the sign-in.** A Spotify app in development mode serves
  only while its owner has Premium, and only the accounts added under Users
  Management in its settings, by their Spotify email. Settings › Accounts
  says which it was: see
  [Spotify](spotify.md#when-spotify-refuses-the-sign-in).
- **settings.json has a mistake.** MixMusic tells where, as "line 4,
  column 1: a comma before } has nothing after it", and goes on with the
  settings it had, without saving to the file, until you fix it. If it
  quits first, it keeps your text as `settings.json.broken` beside it, and
  saves its settings in its place. A file that doesn't read as MixMusic
  starts is kept the same way, and MixMusic starts with the settings of a
  new install: see [Settings](settings.md#when-it-has-a-mistake).
- **MixMusic takes too much memory.** Turn on Settings › About › Record
  memory use, and use MixMusic as when it grew: it writes how it uses its
  memory to `memory.log` each minute, and saves a heap profile once it
  passes 1 GB, or when you press save a heap profile. Report a problem
  then tells of them: attach them to the issue. They hold only how
  MixMusic uses its memory ([the logs folder](data-and-privacy.md#the-logs-folder)).
  It's off again at the next start. On a phone, a tablet or a TV, save a
  heap profile and save the memory log ask where to save the file, and
  save the memory log stays under Memory log after recording stops; the
  report names `memory.log` alone there, as the profile made past 1 GB
  stays on the device.
- **No tray icon on Linux.** The [tray](desktop.md#the-tray) needs
  a desktop that shows tray icons, which it asks over D-Bus, with no
  library of its own; GNOME needs its AppIndicator extension. Without it,
  closing the window quits MixMusic.
- **Chinese, Japanese or Korean letters are blank on Linux.** No font on
  the system has them, and MixMusic bundles none. Install one, such as
  `fonts-noto-cjk` on Debian and Ubuntu, `google-noto-sans-cjk-vf-fonts` on
  Fedora, `noto-fonts-cjk` on Arch or `google-noto-sans-cjk-fonts` on
  openSUSE, then restart MixMusic, as
  [Getting started](getting-started.md#the-first-launch) says. Thai, the
  Indic scripts, Hebrew, Arabic, Ethiopic and emoji need a system font
  too: MixMusic says so in a toast, once for each of them in a run, with
  the package for your system, read from `/etc/os-release`, and this item
  behind its **How to fix**. For those, `fonts-noto-core` and
  `fonts-noto-color-emoji` on Debian and Ubuntu; `noto-fonts` and
  `noto-fonts-emoji` on Arch; on Fedora and openSUSE a package for each,
  as `google-noto-sans-thai-vf-fonts` or `google-noto-sans-thai-fonts`,
  and `google-noto-color-emoji-fonts` or `google-noto-coloremoji-fonts`.
  To stop the toast for good, turn off **Tell me about missing fonts** in
  Settings › Desktop.
- **Linux does not start it.** MixMusic needs GTK 4.14 and WebKitGTK 6.0:
  Ubuntu 24.04, Debian 13 and Fedora 40 have them, and Ubuntu 22.04,
  Debian 12 and Linux Mint 21 don't. Install them, as
  [Getting started](getting-started.md#the-first-launch) says, or use the
  Flatpak, which brings its own.
- **macOS 12 or older does not start it.** MixMusic 0.5.15 and later need
  macOS 13 or later; 0.5.14 is the last for older Macs.
- **MixMusic 0.5.14 or older doesn't update on macOS or Linux,** and says `update-darwin-universal.json: 404 Not Found`, or the same of a `update-linux-` file. Later versions need macOS 13, or GTK 4.14 with WebKitGTK 6.0, so they don't install over a copy that may run on an older system. If yours has what they need, [download MixMusic](getting-started.md#install) once and install it over the copy you have: your library and settings stay, and later versions update as before. A `.deb`, an `.rpm` or an AppImage of 0.5.14 shows no 404: it names no file to install, and needs the same. After 0.5.16, MixMusic says so itself when a version needs this, and its button opens the version's page.
- **Linux x64 copy on 0.5.6 does not start, or does not update.** 0.5.6's x64 downloads, the `.deb`, the `.rpm`, the AppImage and the archive, asked for a program loader that only NixOS has, so they started only there. 0.5.7 and later ask for the system's. A copy that updated itself to 0.5.6 can't update on its own: install the newest version from the [release page](https://github.com/fzn0x/mixmusic/releases/latest), or run `install.sh` of the archive again. Your settings and library in `~/.config/MixMusic` are kept.
- **macOS cannot check the app,** as it is not notarized yet: open it from
  System Settings › Privacy & Security › Open Anyway, as
  [Getting started](getting-started.md#the-first-launch) says.
- **macOS asks again whether MixMusic may use your sign-ins.** The Keychain knows an update by the certificate it is signed with. Every official release is signed with the same one, so an update doesn't make it ask again for your sign-ins. The update to 0.5.12 from an older copy asks one last time, as earlier builds were signed another way. A build made without that certificate is signed another way and asks as before.

## Known issues

- MixMusic reads YouTube Music through the interfaces of its own website,
  and plays it through YouTube's player API and yt-dlp. When YouTube
  changes them, searching, playing or signing in can stop working until
  MixMusic or yt-dlp catches up.
- YouTube Music has no sign-in for other apps: MixMusic signs in with a
  browser session, which can do with your account what YouTube Music can.
  Treat it like a password; sign out in Settings › Accounts to delete it.
- Spotify plays in MixMusic itself only on Windows and macOS, whose
  webviews play Spotify's protected audio: WebKitGTK on Linux does not, so
  Spotify Connect plays it there.
- Spotify allows apps in development mode up to five users, while their
  owner has Premium, and lets them read less: search shows ten results of
  each kind, and the tracks of playlists you do not own stay hidden.
- Tracks YouTube restricts to some countries, to signed-in adults or to a
  channel's members do not play, as streams are found signed out while
  Play audio as your account is off. With it on, Every track or Only when
  YouTube asks to sign in, yt-dlp asks as your account, in every quality
  but data saver, which may play those for adults or members, but not
  those of another country.
- The macOS app is not notarized and the Windows installer is not signed
  yet, so the first launch asks you to allow it.
- The portable zip does not register
  [`mixmusic://` links](desktop.md#mixmusic-links), and Windows on Arm is
  less tested than the rest.
- The Flatpak is new: it sees none of your home folder but the profiles
  of the browsers installed from Flathub, read-only. So a
  yt-dlp of your own must be in `~/.var/app/io.github.fzn0x.mixmusic`, a
  YouTube Music sign-in imports only from a browser that is a Flatpak too,
  and a Discord app that isn't a Flatpak shows what plays only if it was
  running when MixMusic started. Its settings and library are apart from
  another copy's: [Clear, move or reset](data-and-privacy.md#clear-move-or-reset)
  tells how to bring them over.
