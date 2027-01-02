# Phones and tablets

MixMusic runs on iPhone, iPad, and Android phones and tablets (#2),
through [MyGo's support for phones](https://github.com/egoist/mygo/blob/main/docs/mobile/README.md):
the same Go code and the same windows, which MyGo draws with the GPU there
too. Android installs the APK of each release, and an iPhone or iPad its
IPA, through a sideloading tool that signs it with the user's Apple ID
([Getting started](../getting-started.md#install)), or a build of the
user's own (steps below). This page says
how MixMusic builds for them, and what its code does there.

## Building

- **Android**: the Android SDK, its NDK and a JDK from 17 on (17 to 21
  with Discord's SDK, as Prefab stops on newer ones), on any
  system. `bun run build -- -platform android/arm64` builds an APK for
  phones and tablets, `android/arm` one for 32-bit Arm, `android/amd64`
  one for the emulator, and `android` one of all three, each signed with
  the debug key, as `build/android/mixmusic-<version>.apk`. Android knows
  the app as `app.mixmusic` (`android.identifier`). `GOFLAGS=-tags=tv`
  builds the TV's (#1013): `tv.go` takes in `internal/phonetv`, a native
  module whose manifest puts MixMusic on Android TV's home screen (the
  leanback launcher's category), with its banner, which `tools/phoneicons`
  draws, and asks for no touchscreen. `phonetv.Screen` tells whether the
  device is a TV (`UI_MODE_TYPE_TELEVISION`), which the log's start says.
  A TV's screen is 960 by 540 DIPs, which shows the computer's layout,
  and turns as the TV's system does, not held upright as a phone's.
  CI's Android job builds the TV's too, and checks that a TV's home screen
  lists it (`leanback-launchable-activity`). No emulator opens it: on
  Android TV's, whose one software renderer on the runner draws for
  every app, Android's first draw of MixMusic's window waited behind
  MixMusic's own drawing for more than 5 seconds, and a TV, unlike a
  phone, kills an app that leaves its input waiting that long.
  A TV's remote (#1014, `tvremote.go`): MyGo moves the focus by Tab, and by
  the arrows only inside a focus group or a list; elsewhere they scroll.
  So on a TV the window takes the arrows nothing else takes as shortcuts,
  which keeps them from scrolling, and `phonetv.Remote` presses Tab for
  them (Down and Right) or Shift+Tab (Up and Left), on Android's main
  thread, from a goroutine. Its `Start` wraps the activity's window
  callback, which passes OK (`DPAD_CENTER`) and a game pad's A on as
  Enter, which MyGo names neither. A dialog, the full-screen lyrics and the
  now playing sheet take the arrows themselves (`remoteArrows`), as the
  window's shortcuts wait behind them. What takes more arrows than a group lets go of some, as a
  remote has no Tab (#1739): a slider, a segmented choice and a
  drop-down keep the two along them (`remoteLeaves`), a text area, the search
  boxes and the taste map let go at their ends (`remoteLeavesText`,
  `remoteLeavesSearch`), a dialog's body once it is scrolled as far as it
  goes (`remoteScrolls`). `TestTVRemoteWalks` walks every page by Down. The arrows' commands, seek and volume,
  give them up there; the focus ring is 4 DIPs wide; and the remote's keys
  show no shortcut's keys, as a keyboard's would.
- **iPhone and iPad**: a Mac with Xcode. For a device:

  1. In Xcode, add your Apple ID under Settings › Accounts. A free one does.
  2. On the device, turn on Developer Mode (Settings › Privacy & Security),
     and connect it to the Mac.
  3. Run `bunx mygo devices` for its name, then
     `bun run dev -- -platform ios -device "<its name>"`, which builds
     MixMusic for it, signs it for your Apple ID and installs it.

  A free Apple ID's apps stop opening after 7 days, until you build them
  again, and Apple lets a free account sign for only a few devices and
  apps ([Apple's comparison of memberships](https://developer.apple.com/support/compare-memberships/)).
  MixMusic hasn't been installed on an iPhone this way yet: tell us how it
  goes in an [issue](https://github.com/fzn0x/mixmusic/issues).

  `bash .github/scripts/build.sh ios/arm64` makes the release's kind of
  IPA, `build/ios-arm64/mixmusic-<version>.ipa`, with no signature and no
  provisioning profile (`ios.distribution` in `mygo.config.ts`), for a
  sideloading tool to sign. `dev` signs for the device all the same.

  `bun run build -- -platform ios/simulator` builds the app for the
  simulator, which
  `xcrun simctl install booted build/ios-simulator/MixMusic.app` installs.

`bunx mygo doctor` says which of these tools a computer has, and how to get
those it lacks.

Go links for phones with their own C compilers (cgo): the NDK's clang, and
Xcode's. So only CI's jobs **Android** and **iOS** compile MixMusic for
them, on every pull request: Android's on Ubuntu, with the runner's SDK, and
iOS's on macOS. Their APKs and the simulator's app are the run's
`android` and `ios-simulator` artifacts, for testers. Each job then opens
MixMusic, in Android's emulator and in an iPhone simulator, from a build
that takes MyGo's automation plugin (`e2e.go`, with `-debug`):
`.github/scripts/phone-check.sh` reads its main window as a screen reader
does, and its log, and the run keeps a screenshot of each (the
`android-screenshot` and `ios-screenshot` artifacts). Android's emulator
then resizes its screen as a tablet's split screen and free-form windows
resize the window, changes its density, and moves MixMusic to a second
display and back, as a tablet's connected one (#897): `android-check.sh`
checks that MixMusic lays the window out by its width each time, two
panes, the computer's layout and the phone's, in the same process. The
runner's emulator draws with a software GPU, which at times crashes the
emulator, or Android's system server, as MyGo makes its EGL surface anew
on a new size: `android-check.sh` tells that apart from a failure of
MixMusic's, and the job runs the check again on a new emulator, up to twice. Android's emulator then plays a song of the
phone's own music, and `android-check.sh` checks
the phone's media session (#888): it shows the song, playing, from a
service in the foreground, with its notification, whose screenshot the
artifact keeps too, pauses and plays again as Android's media keys ask,
and plays on with the screen off and Android idle (Doze). iOS's simulator
has no tool that reads Now Playing. On a computer without
those compilers, `CGO_ENABLED=1 GOOS=android go list -deps ./...`, and the
same with `GOOS=ios`, check the files each build takes, without compiling
them.

## Releases

Each release has four APKs for phones and tablets (#1012), with every
chip's code or one chip's, as Android names them:
`mixmusic-<version>-android.apk`, of all three, for whoever doesn't know
their phone's chip; `-arm64-v8a.apk`, which nearly every phone since 2017
takes; `-armeabi-v7a.apk`, for 32-bit Arm; and `-x86_64.apk`, for
Chromebooks and the emulator. And four of the TV build, named the same
way after `-android-tv` (#1013), from a job of their own. The TV's show on
its home screen, which release.yml checks (`leanback-launchable-activity`),
and the others don't. release.yml's Android job builds them, and
signs each with MixMusic's upload key, the `ANDROID_KEYSTORE`
secret (CONTRIBUTING.md). Every APK must be signed with that key: Android
installs an update signed otherwise only once the user uninstalls the app,
and its data with it. So without the key the release has no APK, rather
than one of the debug key, and an APK of CI's, signed with a runner's
debug key, must be uninstalled before a release's installs. Android orders
updates by the version code, from the version: 0.5.13 is 513. From
0.5.15, the phones' and tablets' APKs are built with Discord's Social
SDK (#1151), as the betas' are: the job clones its Android parts from a
private repository, with a deploy key that only reads it (#1473), checks
them by their SHA-256, and fails without them. It then checks that each of those APKs holds the SDK's library and
the bridge for each of its ABIs, and the SDK's notices, and that the
TV's hold none of it. A tag from before 0.5.15 builds again without it.

From 0.5.15, each release has an IPA for iPhone and iPad too (#1463),
`mixmusic-<version>-ios.ipa`, which ios-ipa.yml builds on a Mac runner for
the release, the betas and the nightly. It is unsigned, as a signature
that any device takes needs a paid Apple developer account: AltStore
Classic, SideStore or Sideloadly signs it with the user's own Apple ID,
which keeps the app's data from one version to the next. The job reads
Discord's SDK from the same private repository, takes the SDK's headers
out of the app, and stops when the IPA is signed, or lacks the SDK's
framework or the address its sign-in comes back to
(`discord-<application ID>`). `tools/altstore` then reads the app inside
the IPA, and stops unless it is `app.mixmusic.desktop`, of the version it
should be, with a program for arm64. When this job fails, the release goes
out without the IPA, as it does without an APK or a Flatpak, and with the
source of the release before it.

With the IPA goes the source that AltStore Classic and SideStore offer
MixMusic from and update it by, `mixmusic-altstore.json`, at one address
for every release, `releases/latest/download/mixmusic-altstore.json`.
`tools/altstore` writes it from the IPA as it goes out, since both refuse
an app whose version, SHA-256 or reasons for asking (each
`UsageDescription` of Info.plist) aren't those of its source, and
SideStore one of another size. It lists its own release alone. It has no
`marketplaceID`, with which AltStore Classic refuses a source, and which
AltStore PAL's need. The app's identifier must stay as it is: another one
is another app to the device, with none of the data.

Google Play and the App Store aren't part of MixMusic's releases.

A copy of the release's APK tells when a new version is out (#906): its
kind is `android` (`kindOf`), and Settings › About and the update's offer
give the new version's APK to download: the one of the ABI this copy
runs as (`releaseFile`), or else the one of every ABI (`anyChipFile`),
the TV's for the TV build (`releaseKind`, `Options.TVApp`).
The browser downloads it, and Android installs it over this copy, which
the same key signs. MyGo's updater does nothing on phones, so nothing
installs by itself. An iPhone's copy is of the kind `ios`: it looks for no
new version, and About shows no row of one (`noReleases`), as AltStore
Classic and SideStore tell of it themselves.

## Build constraints

Go's `ios` satisfies the `darwin` build tag and `_darwin.go` names, and
`android` satisfies `linux`. So a file for macOS alone says `!ios`, a file
for desktop Linux says `!android`, and its `_other.go` counterpart takes
the phone:

| On a computer | Its counterpart on phones |
|---|---|
| `internal/audio/output`: `output_darwin`, `devices_darwin`, `tap_darwin`, `output_linux`, `devices_linux` | `output_phone`, through `internal/phoneaudio`, and `loopback_other` |
| `internal/nowplaying`: `nowplaying_darwin`, `nowplaying_linux` | `nowplaying_other` |
| `internal/keypad`: `keypad_linux` | `keypad_other` |
| `internal/portal`: `background_linux`, `appid_linux` | `background_other` |
| `internal/app`: `processes_darwin`, with a private call of libSystem, which App Review turns down | `processes_other` |
| `internal/localfiles`: `watch_darwin`, with FSEvents | `watch_other` |
| `internal/diag`: `memory_darwin` | `memory_other` |
| `client`: `notch_darwin` | `notch_other` |

Their tests take the same constraints. Phones keep `watch_linux`, as
Android has inotify, `memory_linux`, which reads `/proc/self/statm`, and the
files for `unix`, whose calls phones have too.

## In the code

`runtime.GOOS` is `ios` on iPhone and iPad, and `android` on Android, so a
check for `darwin` or `linux` never takes a phone. `app.OnPhone()`
(`internal/app/phone.go`) tells whether MixMusic runs on a phone or a
tablet, for the windows to leave out what belongs to computers; tests set
`onPhone` to try what phones show.

Nothing says a message as Go starts, in a package's variables or its
`init`: the message's language asks MyGo's `App`, which on a phone then
makes its backend before the host has started Go, without the host, and
the app never opens. An error kept in a variable takes the message's
function, as `wordedLater` does. `TestNoMessageAsGoStarts` (`locales`)
reads the sources for it, as the desktops' tests can't tell.

On a phone, MixMusic starts without what belongs to computers (#885):

- `App.Start` adds no tray, nor asks to play on in it, attaches no
  taskbar buttons, and keeps no yt-dlp current. `hotkeys` gives no global
  shortcuts, so neither the user's nor the media keys register, and
  `MediaKeysAsShortcuts` says so for `ios` and `android`.
- The mini player and the player around the notch don't open, and the
  player bar has no mini player button: a phone shows one window, which
  fills its screen.
- Phones know `mixmusic://` links from `urlSchemes` in `mygo.config.ts`
  as the app installs (`registersScheme`), and start it with no command
  line, so `main` skips `--mcp`, `--allow-firewall` and the player's
  commands.
- The firewall (`firewall.Supported`), the Flatpak portal (`inFlatpak`),
  macOS's menu bar and the keypad's + leave phones out by themselves.
- The downloads go in the app's own data folder (`defaultDownloadsDir`):
  Application Support on iOS, the app's files on Android, never the cache,
  which the system clears. On iPhone and iPad the folder stays out of
  iCloud's backup (#905), as Apple asks of what an app can fetch again:
  `internal/phonefiles`, a native module in Swift, marks it
  (`isExcludedFromBackup`) once MyGo is ready, and a folder's mark leaves
  out all it holds. They wait for Wi-Fi at first: a phone's mobile data is
  a metered connection to MyGo (`mygo.Network`), which the downloads wait
  out unless `DownloadOnMetered` lets them, and the setting and the hold
  say Wi-Fi and mobile data there.
- On Android they may go to an SD card or a USB drive instead (#1440,
  `internal/app/sdcard.go`): `internal/phonefiles`'s Kotlin (`Storage`)
  lists the removable volumes mounted, each with the app's own folder
  there (`Context.getExternalFilesDirs`, which needs no permission, makes
  the folder, and goes with the app; Android 11 and later keep other apps
  out of it, while on 8 to 10 an app allowed to read the shared storage
  reads it too), its name (`StorageVolume`) and its free space, and tells
  of the media broadcasts (mounted, eject, unmounted, removed). Settings ›
  Playback › Downloads shows **Keep downloads on** while a card is in, or
  holds them (`Downloads.Places`): this device or each card, with no
  path. `Downloads.MoveTo` checks the room first (the downloads, the cache
  merged with them, and 64 MB more), writes a `.nomedia` in the card's
  folder, and moves them with `downloads.Manager.Move`, which an eject of
  the card it moves from or to stops and takes back (`watchCardMove`);
  the settings keep the card's folder as `DownloadsFolder`, device-local
  in backups. `watchCardMove` stops the offline cache's move into or out
  of the downloads on a card too (`System.SetCacheMerged`), which waits,
  both ways, while the downloads are held.
- The eject: vold, as it unmounts a card, sends SIGINT to each process
  with a file open there (`KillProcessesUsingPath`), then SIGTERM 5
  seconds later, and apps hear of the eject after it began. MyGo quits on
  SIGINT, so Android ignores it (`unmountsignal_android.go`), and the
  eject (`cardChanged`, on the main thread) reads and writes nothing on
  the card: the move stops, `stream.Cache.SetAway` closes what the cache
  serves, writes and copies there and stops reading it, and
  `downloads.Manager.SetAway` holds the downloads, forgets what the folder
  holds without deleting it, closes the files `Serve` and Automix's
  reader have open, and keeps what changed since its index was written
  to write once the card is back, only over an index this version reads:
  a later version's stays as it is. While the index is unknown, every file
  in the folder counts as a download's, so a cache merged with them
  prunes none. A mount, a resume and the start check again (`Reach`),
  beside the main thread: a card that mounts after MixMusic started, as
  some seconds after the phone does, brings them back. The main thread
  counts each card's ejects (`cards.ejects`) and the downloads'
  (`downloads.Manager.Aways`) as it takes in a mount, so a mount handled
  after a newer eject, as of a USB drive that comes and goes, lifts no
  hold: the cache's is checked under `cards.mu`, and the downloads' under
  their own lock (`BackAfter`). Tracks asked for,
  and a pause chosen, while the card is out wait on the device
  (`downloads-waiting.json` in the data folder, `Options.Pending`), across
  a restart too, and join the card's index once it's back. On a phone, a
  folder other than its own that can't be reached is said as the SD card
  or USB drive that isn't in (`downloadsHoldCardOut`, `Status.Chosen`),
  its own folder that can't be reached as this device's, with no path
  (`downloadsHoldUnreachableDevice`), and an index that can't be read
  without its path. An automatic backup
  made while the card is out lists no downloads. iPhones and iPads have
  no card: Swift's `makeStorage` is unsupported, and no row shows. Live
  checks of the eject on a phone are still to do.

MyGo's single instance lock takes a Unix socket in the temporary folder,
with a lock file beside it. Android's is the app's cache, where it works as
on Linux. An iPhone app's folder has too long a path for a socket, so MyGo
takes `/tmp`, which the sandbox refuses: MixMusic then runs as the only
instance, as an iPhone app always is. The simulator's `/tmp` is the Mac's,
which every simulator shares.

A phone controls computers by remote control, and nothing controls it
(#900): `hostsAtStart` never starts the server there, and the phone's
More tab opens `/remote` (`remotecomputers.go`), the computers found, with
a box that adds one by its address and port. `remote.Dialer.Probe`
connects there and learns the computer's ID from its key, as discovery
would tell it; once paired, `PairedComputer.Addr` keeps the address, which
the next starts list as found. The computers keep the port they listen on
in `remote.json`, and Settings shows their addresses. Android's phones
often drop multicast to save the battery: `internal/phonenet`, a native
module in Kotlin, holds Wi-Fi's multicast lock while MixMusic looks for
computers (`withMulticast`). In the background, a phone's MixMusic looks
for no computers, cast devices or rooms, whose lists nobody sees there, and
looks at once as it is seen again (`lookEvery`, `sight.go`, #1776). A guest
that dropped off a room looks for its host itself (`comeBack`). On iOS, raw multicast, as Go's mDNS sends,
needs Apple's multicast entitlement, which a paid team asks Apple for: so
there remote control finds the computers by the system's own Bonjour
(#982), `bonjourDiscovery`, whose `phonenet.Bonjour` is Network's
`NWBrowser` in Swift. It browses `_mixmusic._tcp`, which
`NSBonjourServices` names, for a second, then connects to each instance
found, over IPv4, to learn its address, and gives Go its name, address and
TXT record, which `remote.FoundOf` reads as mDNS's. iOS asks the user
first, with `NSLocalNetworkUsageDescription`'s reason; until they allow it,
the browser finds nothing. CI's iOS check announces a computer from the
runner with `dns-sd`, and finds it on the simulator's page of the
computers.

Phones end an app that keeps too much memory, and their users watch the
battery (#907). As the system runs short of memory (`mygo.App.OnMemoryWarning`),
the windows let go of the artwork the last frame didn't show and of the
GIFs of covers it didn't build (`freeMemory`, `memory.go`), and the app of
the results it keeps of what it asked for (`internal/app/memory.go`); MyGo
then drops its own caches, as of laid-out text, and the garbage collector
returns what it can. What shows stays, and what showed before loads again
from the disk as it shows again. Phones draw no blur of what shows under the
dialogs and panels, nor the glow of Terminal's titles (`phoneEffects`): a
blur costs the GPU about three times a frame, and a large one 130 MB
(#764). The visualizer pauses with the screen off by itself: it asks the
engine for its bars as a frame paints, and no frame paints then.
`MYGO_FRAME_STATS=1`, in the environment of an e2e build's launch, has MyGo
log what each frame costs on a phone.

Phones run no yt-dlp: iOS runs no other program, and Android none an app
downloaded (#887). There `tools.Manager.Phone` is set: `YTDLP` returns
`tools.ErrPhone`, which is `ErrNoYTDLP` too, `JSRuntime` finds none, and
nothing installs or updates. The resolver finds every stream through
YouTube's player API (`Direct`), and a track that API doesn't give, as a
video made for children, fails with `ErrPhone`, which the windows tell as
a track that can't play on phones yet, and the downloads as one that
can't download there yet. Asking as the account and 5.1 surround take
yt-dlp, so phones turn them off, whatever the settings say, and hide
their rows, the tools' group of Settings › Playback, and Home's word of
a yt-dlp to install.

On mobile data (#914, #1604, `QualityOnMetered`), a row of Settings ›
Playback › Audio quality, has the streams take another quality than
Streaming's (`Quality`) while the connection is metered, as MyGo's
`Network` tells it, and the picture of music videos its smallest in Data
saver (`streamQuality`): the resolver's quality follows the settings and
the network (`applyQuality`, from `apply` and `setMetered`). A computer has
the same row, as On a metered connection. `SaverOnMetered`, the switch
the row was before 0.5.17, is written still, for an older MixMusic, and
read of a file without `QualityOnMetered` (`Playback.OnMetered`). A
phone's best is Normal, as it never asks as the account: its page offers
no High, and `streamQuality` gives the resolver one quality for both, so
that the streams found stay as it leaves the Wi-Fi. Music videos and the
music server have such a row of their own (#1620):
`MusicVideoQualityOnMetered` and `ServerQualityOnMetered`, 0 for the same
as elsewhere, which `MusicVideoQualityIn` and `ServerQualityIn` read. A
height chosen there goes before data saver (`videoSaver`), and with a
quality chosen there, any copy of a server's track the cache keeps plays
(`meteredCopies`). The moving covers'
clips wait out a metered connection already.

Spotify's sign-in through the developer API (#899) opens Spotify's page in
a window of MixMusic on a phone (`internal/app/spotifyphone.go`), not in the
browser, which would take the user out of MixMusic, and would land
Spotify's way back, its redirect to `http://127.0.0.1:47823/callback`, in
the browser. The window's `OnWillNavigate` catches that redirect as it
starts, cancels it, and hands it to the listener of `spotify.Auth.Login`
over the loopback, with no proxy: the window never loads the page, whose
plain HTTP a phone's web view may refuse. Closing the window first ends
the sign-in at once. Spotify tracks play on Spotify Connect there, as on
Linux: only Windows and macOS decrypt them in MixMusic.

YouTube Music's sign-in on a phone is the sign-in window's, as a
computer's, or a computer's own (#901): a phone's browser can't copy a
Cookie header to paste, and a phone reads no browser's session. So
Settings › Accounts on a phone offers those two (`youtubeSignInWays`).

On Android the window is MixMusic's own, `SignInPage` in its native module
`internal/phonenet` (#1398): a plain `WebView`, with JavaScript and DOM
storage alone, in a dialog over MyGo's Activity, the whole screen. MyGo's
web window puts its `mygoAndroid` bridge and a script that replaces `fetch`
and `XMLHttpRequest` into every page it shows, and Google's sign-in refuses
such a page ("Something went wrong", egoist/mygo#4091). A dialog, not an
Activity of its own: MyGo's Activity is `singleTask`, so coming back to it
by its icon or a notification, as from another app with a 2-step code,
would close an Activity above it. `youtubePageLogin` opens it on Google's
page and waits until Google sends it on to music.youtube.com. Android TV
signs in the same way, with its remote. iOS shows the page in MyGo's web
window, whose bridge there replaces neither `fetch` nor `XMLHttpRequest`:
Google's sign-in in it is untried.

`mygo.Cookies` reads no web view's cookies on phones (egoist/mygo#2108), so
MixMusic reads them itself, in `internal/phonenet` too: `WebCookies` is
Android's `CookieManager`, the process's, which every `WebView` of the app
keeps its cookies in, and on iOS WebKit's default website data store, which
MyGo's `WKWebView` uses. `windowSession`
takes music.youtube.com's as a Cookie header, names and values alone, and
makes them the session as a pasted header's are; `forgetWindowSession`
forgets those of Google's and YouTube's origins alone, as the store keeps
the other sign-ins' too. A phone, a tablet or a TV forgets them once
MixMusic keeps its own copy, whichever way it signed in
(`youtubeSignInFrom`), and once YouTube Music refused them
(`windowSignIn`): that copy is encrypted, the web view's cookie store
isn't, and Android's backup takes it. A first sign-in that failed on the
network leaves them, so that trying again needs no password; with a
session kept, add account forgets them before Google's page anyway. A
sign-in by a code (#1216), Google's device flow for OAuth, came out again:
YouTube Music refuses its tokens on the web client with HTTP 400, as
ytmusicapi has found since 2025-08-29.

From a computer (#901), `Remote.YouTubeSignIn` (`internal/app/youtube_remote.go`)
dials that computer and asks for its sign-in (`remote.Session.SignIn`,
`FeatureSignIn`). The computer's server waits for its user beside the
session's messages, one ask at a time, for `signInFor`, two minutes:
`remoteHost.SignIn` shows the ask (`SignInAsk`), and the window's dialog
answers it (`remotesignin.go`). Allowed, the computer hands over the
cookies of its session, cleaned, with the Google account it uses, to a
computer still paired; the phone signs in with them as with any session
(`youtubeSignIn`), as that account, and keeps them in its own store.

Spotify's web session comes from the sign-in window first (#1251), whose
cookies MixMusic reads itself on a phone as YouTube Music's:
`spotifyWindowSession` takes sp_dc, sp_key and sp_t from `WebCookies`'
Cookie header of a request to open.spotify.com. Android opens Spotify's
page in `SignInPage` (`spotifyPageLogin`), which reads the cookies each
second, as the window's are, and closes the page once sp_dc is there: the
page Spotify ends on may put a language in its address, so no page is
waited for. A phone forgets Spotify's origins, with Apple's and
Facebook's sign-in pages (`spotifyOrigins`), once MixMusic keeps its own
copy, whichever way it signed in (`spotifySignInSPDC`, or a Client ID's
`SpotifyLogin`, whose window leaves Spotify's session behind too), once
Spotify refused the window's (`spotifyWindowSignIn`), and on any sign-out
(`signOutSpotify`); a sign-in that failed on the network leaves them, and
a computer's session Spotify refused leaves the phone's own.
It comes from a computer the same way as YouTube Music's too (#1041):
Settings › Accounts on a phone offers, by Web session (sp_dc), a computer
it controls, paired, under the sign-in window, in place of a browser's
and a pasted sp_dc, which a phone's browser can't copy (#1217); a phone
also signs in by its Client ID. `youtubeBrowsers` lists no browser on a
phone. `Remote.SpotifySignIn`
(`internal/app/spotify_remote.go`) asks for the session with
`remote.Session.SignInTo(ctx, remote.ServiceSpotify)`, which a computer
whose welcome tells `FeatureSignInSpotify` answers: an older one would hand
its YouTube Music sign-in over in its place, so it isn't asked
(`ErrOlder`). The ask names the service (`SignInAsk.Service`), and the
dialog asks in Spotify's words. Allowed, a computer signed in by a web
session hands over its sp_dc, sp_key and sp_t (`spotify.Client.WebSession`),
and the phone signs in with them as with an sp_dc pasted
(`spotifySignInSPDC`). A computer signed in by a Client ID has no web
session to hand over, and answers as signed out.

Phones don't relaunch an app. `mygo.App.Relaunch` and `Quit` stop MyGo's
loop there, and MixMusic shows nothing until the system ends it. Relaunch
then starts the process's executable again, which iOS refuses, and which
on Android is the system's `app_process`, not MixMusic. So nothing on a
phone may offer a restart: Backups are in Settings › On the desktop, which
phones leave out (#893), and updates install nothing there (#906).

Share sends through the system's share sheet on a phone or a tablet
(#911, `mygo.Share`): in the menu of a song, an album or a playlist, Share
link… opens it with the link, where a computer copies it, and Share
image… with the card's PNG, which MixMusic draws into the temporary folder
(`sendCard`), where a computer asks where to save it (`keepCard`). The
sheet saves the image, or sends it on. The lyrics' lines and the recap
share their images the same way, and a phone's user taps the lines to
share.

Phones leave out the settings and commands of what belongs to computers
(#893). Settings has no On the desktop section (`shownSettingsTabs`), so
neither shows nor finds the tray, the notch, a window kept on top,
Discord's status, the overlay, the remote control, Listen with friends,
the firewall, the AI assistants, the backups or settings.json; About
resets the settings instead. Shortcuts lists no global ones, and the
command palette no mini player, window on top, settings.json or backups
(`computerCommands`). A phone casts (#1303): the now playing sheet has the
cast button, whose menu starts with "This device" and holds no rooms, and a
link to a room says rooms aren't on phones yet. Android finds the devices
as a computer does, with Wi-Fi's multicast lock held (`browseCast` runs
its looks in `withMulticast`), mDNS for Google Cast and FCast and SSDP for
DLNA. iOS finds Google Cast devices and FCast receivers by the system's
Bonjour (`defaultCastBrowse`, `defaultFarBrowse`, in `castphone.go`),
which `_googlecast._tcp` and `_fcast._tcp` in `NSBonjourServices` allow,
and no DLNA renderer, as SSDP needs the multicast entitlement. The phone
serves the device its audio from its own proxy as a computer does
(`serveCast`), and the media session of `phoneaudio` follows the player,
so the lock screen's controls steer the cast. A phone
shows no app's folders, so no row opens the downloads', the offline
cache's, the themes', the plugins' or the logs' folder, nor picks another
(`opensFolders`). Where a computer shows a file in its file manager, a
phone shares it: `Shell.ShowItemInFolder` opens the share sheet there, and
the item says Share.

Discord's status on a phone (#1151) goes through `internal/discordphone`,
a native module over Discord's Social SDK. On Android, its Kotlin
(`kotlin/`) sets the status through the SDK's client, which binds to the
Discord app's service on the device: no sign-in of MixMusic's, but the
Discord app installed and signed in. A C shim (`kotlin/src/main/c`)
calls the SDK's C API, `cdiscord.h`, over JNI, with texts as UTF-8 bytes.
One thread makes every call of the SDK's and runs its callbacks, every
100 ms while a status shows or an answer is awaited, and never otherwise.
The Kotlin checks that the Discord app is installed, waits up to 4 s for
the SDK's answer, and tells a missing app, one that refuses or doesn't
answer, as `ErrNoDiscord`. It names every status, as the SDK calls one without a name
"Game". The SDK wants the app's activity (`setEngineActivity`), which it
only binds to the Discord app's service from, and Android unbinds what an
activity bound as it is destroyed, as when MixMusic is swiped away from
the recent apps while music plays, without the SDK knowing: the status
stayed on the song it showed (#1698). So the Kotlin gives it one of its
own (`Reach`), which never shows and is never destroyed, over a context
of the app's. Close clears the status, runs the
callbacks a moment, and ends the client, and returns once it has: the
next client's first call waits for it (`phoneTurn`), so an old client's
end can't end the new one's status.

Only builds that have the SDK take it, which Discord's terms let ship
inside the app, not in the repository. Where `MIXMUSIC_DISCORD_SDK` names
an unzipped SDK, and the tag `tv` isn't in `GOFLAGS`,
`kotlin/build.gradle.kts` adds the SDK's AAR, whose library the shim
links to by Prefab, the shim, the SDK's notices among the app's assets,
and a manifest (`kotlin/src/discord`). That manifest removes what the SDK
brings for voice chat, the microphone, Bluetooth and a microphone
foreground service, and for linking an account, an exported
`AuthenticationActivity`, which a status over the Discord app's service
never opens. MixMusic's own permissions stay: a library's removal reaches
the manifests below it, not the app's. The Kotlin reaches the SDK's
classes by reflection, so the same sources build without it:
`makePresence` then throws `NativeUnsupportedException`, so `NewPresence`
answers `errors.ErrUnsupported`, `app.PhoneDiscord` is false,
`presence.update` makes no client on a phone, and the Discord group of
Settings › Accounts (`discordphone.go`, below Libre.fm's) stays hidden.
R8 keeps what the module reaches by name (`kotlin/consumer-rules.pro`).

Where a build has the module, presence's client on a phone is its
`Presence`, given the activity a computer's Discord gets, fitted the same
way (`discord.Activity.Fitted`) and always named (`app.PhoneStatusName`).
The module's `ErrNoDiscord` is `discord.ErrNotRunning`, which presence
retries quietly, and the client then leaves the module alone, where
every report would call it: 5 s twice, then 15 s, 30 s, and a minute
each time after (`phoneDiscordWaits`), as Android may only be starting
the Discord app. The player reports while music plays, so nothing tries
while paused. Every second such call in a row, the client closes the
`Presence`, and the next call makes another (`phoneDiscordTries`), as
turning the status off and on does. The module is left alone for a
minute (`phoneDiscordRetry`) after its `Presence` couldn't be made, and
after the SDK refused a status otherwise, which presence logs once; a
call that ran out of presence's 5 s with no wait before it goes again at
the next report instead. A Clear goes through these waits while the
client has a `Presence`, as a Set that failed may have left the status
before it up: so does the Kotlin, which ends a client that had a status
up once a Set doesn't show, and keeps one that had none, bound to a
Discord app that may still be starting. After any failure, what Discord
shows is unsure (`presence.unsure`), so the next report goes whatever it
is, even of nothing playing. MixMusic coming back to the foreground
(`mygo.Power.OnResume`, `presence.woke`) ends the wait, starts the waits
from the first again, and sends the newest report again at once,
whatever was last sent, as the status may have gone meanwhile, as with a
Discord app that Android ended, and the player sends none while paused.
Meanwhile
`app.PhoneDiscordMissing` is set, and the group says under its switch
that the status didn't reach Discord, as the Discord app isn't
installed, signed in or answering, or the application ID is wrong, which
the SDK doesn't tell apart, until a status shows or the client closes,
as the ID changes or the status is turned off. The module's updates, of
every client, go 5 at once and then one every 4 s (`phoneSlot`), the 5
in 20 s that Discord's older Game SDK allowed: a call waits its place
within presence's 5 s, and one whose deadline comes first is quiet, for
the next report. They go in the order they are made (`phoneTurn`): a
client turned off clears its status before the next client's first call,
and a closed client's calls return at once. A module's `Close` that
never returns holds that order `phoneCloseWait`, 5 s, at most. The TV
build tells Discord nothing and shows no rows (`presence.tv`,
`tvBuild`). The group words its rows for a phone's status, whose name
never is the application's: the preview, the Listening to field's
placeholder and the member list's choice say MixMusic or the status's
name, and the Discord application ID row says the status goes as
MixMusic's application, or, in a copy without one, asks for the user's
as a computer does. A file there is on "my device". The SDK's notices
show among the licenses of Settings › About in builds that have it
(`phoneNotices`).

On iOS, the module's Swift (`swift/`) sets the status over Discord's
gateway, as the Discord account the user linked, which the SDK asks for
there, and as the application the build was made with: `mygo.config.ts`
writes `DISCORD_APP_ID`'s URL scheme, `discord-<ID>`, beside `mixmusic`,
and `LSApplicationQueriesSchemes` `discord`, and the Swift reads the ID
back from that scheme (`Account.App`), so a build without it links
nothing and shows no rows (`app.PhoneDiscord`). `swift/Package.swift`
takes the SDK only where `MIXMUSIC_DISCORD_SDK` names it and
`DISCORD_APP_ID` is set as the build runs, as an app without an
application would carry it and show nothing: its xcframework as a binary
target, by a path relative to the package as SwiftPM asks, which the app
embeds and signs among its Frameworks, found by the module's run path
`@loader_path/..`; a C++ shim (`Sources/DiscordShim`) over `cdiscord.h`,
as the framework's module holds the SDK's C++ header too, which Swift
can't import; and the SDK's notices, which the shim embeds (`#embed`).
Without it, both factories throw `NativeError.unsupported` (under `go
test` and `go run` on Linux, MyGo counts the module's Swift as one it
may load, so the constructors say it isn't built instead). One actor, on
its own serial queue, makes every call of the SDK's and runs its
callbacks: every 20 ms in a call that awaits an answer, and every 250 ms
while connected. `Account.Link` runs the SDK's `Authorize` with a PKCE
challenge and the presence scopes: the SDK opens
`discord://view/oauth2/authorize` in the Discord app where iOS finds it,
and takes the redirect back through the scene delegate's
`scene(_:openURLContexts:)`, MyGo's, which it wraps and still calls, so
`mixmusic://` links still reach `App.OnOpenURL`, and Go's `HandleURL`
leaves `discord-` ones alone; elsewhere it opens an
`ASWebAuthenticationSession`. `GetToken` exchanges the code as a public
client, `FetchCurrentUser` names the account, and the tokens go to the
Keychain (`Tokens.swift`), one item per application, readable after the
first unlock, on this device only. `Presence.Set` refreshes them a day
before their week ends, gives the client the access token
(`UpdateToken`), connects (`Connect`) and waits for the gateway to be
ready, then `UpdateRichPresence`. The refresh is a task of the actor's
own, which no call's end cancels, as Discord invalidates the old tokens
as it answers: its answer is kept whatever becomes of the call, the
calls meanwhile wait for it, and tokens the Keychain didn't take stay in
memory until it does. A refresh Discord refuses forgets the tokens it
refused, unless a link replaced them meanwhile, and Set returns
`ErrNotLinked`, which presence takes as quiet, as the Discord app
missing on Android, with `app.PhoneDiscordAccount` emptied, unless an
account was linked meanwhile. The gateway's close code 4004 marks the
token for a refresh at the next call, which fails meanwhile. A
generation counter, which links, unlinks and forgettings bump, keeps a
call that began before one from saving tokens after it; forgetting
deletes the tokens and the token given before it awaits the connection's
end, and a Set re-checks the generation after each await, before it
connects, and gives up once it changed, so a Set during an unlink
connects as no one. A Clear clears the status while the client is
connected or connecting again, and the callbacks' pump clears it once
more as the connection is ready again, which may bring it back. Close of
the Presence that showed the status clears it and disconnects, which
ends it in any case. `Account.Unlink` waits for a refresh under way,
disconnects, deletes the tokens, and asks Discord to revoke them, 10 s
at most; a Discord out of reach doesn't get it. Settings › Accounts
(`phoneDiscordAccountRow`) links, names and unlinks the account, beside
the switch, whose description says it needs one, and leaves out the
application ID row and the Discord app's note. The link has its own
state (`shell.discordLink`) and a cancel button while it waits, as
coming back from the Discord app without deciding tells the app nothing;
a cancelled link says nothing. Unlink asks first. Linking wakes presence
(`presence.woke`), so the status shows at once. The SDK's warnings and
errors go to the app's standard error. The SDK's notices show among the
licenses wherever the build has the SDK (`phoneDiscordBuilt`), its rows
or not.

Colour and type has no Colours from a file on a phone (#1105,
`colorsFromFile`). pywal and matugen run on computers, and write nowhere
a phone's MixMusic reads: their paths there were in its own data and
cache folders. A path typed reaches no other app's files, and a file
chosen comes from the system's picker as a copy in the cache, which never
changes to follow. So the app follows no colour file there
(`followColorFile`), and the look wears the theme's colours, though the
settings name a file, as a phone's could before.

A row of the settings in a window narrower than 600 DIPs puts its control
under its title and description, at its start, and they take the row's
width (#978, `settingRow`): beside them, a select or a few buttons left
a column a few words wide, as the language's description over twelve
lines at 390. The row wraps, its text growing from no width to at least
three quarters of it, so a control that fits beside those three quarters,
as one switch does, stays beside the title, as phones' settings keep
their switches. The controls take no more than the row's width (#1104):
ones that don't fit side by side shrink, as the colour file's path does
beside Choose, or wrap where they wrap, as the typeface's two menus do,
rather than run past the screen's edge. Controls of a width of their own
give way too (#1117): a menu shrinks beside its button, as the
equalizer's preset does beside Save as…, and Lyrics timing's slider
beside its field, whose reset goes after them, under them where there's
no room, so that the slider stays where it is as reset comes. A
segmented control's segments share the row, a label too long for its
share wrapping; the equalizer's preamp and ten bands, 428 DIPs side by
side, share it too; and the Discord status's preview is as wide as
Discord's card or the row, the narrower. A test lays every section of
the settings out 360 and 392 wide, in both layouts, on a phone and in a
computer's window as narrow, and finds every row's controls inside the
row. A wider window lays the rows out as before.

A finger has no double click and no pointer to hover (#891). On a phone
or a tablet, a tap on a track's row plays it, and a long press opens its
menu, as MyGo opens context menus, with Select, which starts picking
tracks; while tracks are picked a tap picks. Each row's menu button always
shows, and so does the play circle of each tile that plays: the queue's
buttons of a song's tile stay in its menu. While a screen reader runs, each
tile has an unseen More button for that menu too, as a long press may be out
of its user's reach ([windows.md](windows.md), Tiles). A menu button opens its
menu on a tap, as the finger lifts without having moved (#1254), so a
swipe from one scrolls. Every menu of a phone, a tablet or a TV shows as a sheet at the window's foot, one level
at a time (#1235, `phonemenus.go`): `menuOn`, `contextMenu` and `submenu`
give a button, an element and an item theirs, and keep MyGo's own on a
computer and in an iPad's mini player (`sheetMenus`). A submenu shows in
its menu's place, under a row that goes back, and what a track's menu is
asked for less is under More (`menuRest`). A finger lights the row it
presses only until it scrolls, where MyGo's own highlight stays on it
(#1586), a row's second line, end words and red are its own colors
(`menuWords`), and a track's menu keeps the track at its top (`pinnedHead`). Once
keys go through a menu, a remote's or a keyboard's, MyGo's highlight shows
where they are, and the track scrolls away with the rows. The
page dims under a layer of its own, which takes the tap that closes the
menu, and screen readers hear the menu alone (`underMenu`). A page pulls to refresh with
MyGo's `PullToRefresh` (`touchPull`), the system's own indicator, in place
of the strip a wheel or a touchpad pulls on computers.

A tick plays under the finger (#910, `haptics.go`), through MyGo's
`Haptics`: UIKit's feedback generators on iOS and Android's haptic
constants, as the user's settings allow. A track liked plays a light
impact, and one no longer liked, or a row of the queue that drops in its
new place, a selection's tick; the sleep timer set, from its menu, a
track's or a command, plays success. iPads have no haptics, and computers
play nothing (`tick`).

Rows and tiles that drag to reorder took a finger at once in MyGo, up to its
beta.17, so a swipe from one moved it instead of scrolling (#1253, #1257). Since
then one held still drags them, but a grip is for nothing else: in Edit home, Edit
tabs and the editors of the window's items it moves its row at once, itself
(`gripRow`, `gripdrag.go`). On a phone
or a tablet their words are a face (`dragFace`, `queueWords` for Up next):
a button that takes the tap, so that a swipe from it scrolls, as one from
a button does, and a finger held still on it lifts the row, as Android's
lists do. The face does what a tap on the row did: it plays a track of a
mix ordered by hand or of a computer's queue, opens a mix's tile or a
tag, and turns a source of lyrics on or off.

A phone shows no volume of MixMusic's, as its buttons set the system's, so
the player's is full there, and a tablet's and a TV's at first
(`firstVolume` in `internal/settings/playback.go`, #1811). Up to 0.5.16 it
was a computer's 0.8, 3.9 dB down: a settings.json that still has it reads
as full (`volumeOn`). A phone goes to full at each start (`fullVolume` in
`orientation.go`), whatever a backup or a room's host left it at, and so
does a foldable that starts folded, as its screen is a phone's then. A
restored backup leaves the volume alone (`ownVolume` in `internal/backup`).
A Spotify Connect device, whose volume the sleep timer's fade and the mute
set, plays no louder for all this: 0.8 at most after each start at full,
until the volume is set in MixMusic (`Player.DeviceAtMost`,
`Player.FullVolume`).

A phone never quits an app either: the user leaves it, and the system may
end it in the background without a word, so that the handlers of a quit
never run (#886). MyGo tells the app's going to the background as the
computer's sleep (`Power.OnSuspend`), on the main thread, and there
`save` (`internal/app/flush.go`, `lifecycle.go`) saves at once what
waits a moment to be saved: what the windows hold back, the queue and the
volume, the downloads' index, where episodes were left and the settings.
It saves as a computer goes to sleep too. What only a quit does waits for
one: the backup of each quit, and the end of following `settings.json`.
MyGo also asks what to keep as the app goes to the background
(`App.OnSaveState`): the main window keeps the page it shows and how far
it scrolled (`place.go`). The next start gets them back
(`App.RestoredState`) if the system ended MixMusic there. Android tells
when the user meant to leave, which gives nothing back; iOS can't tell,
so an app the user swiped away from the background comes back too. The
page shows, and scrolls as far once it loaded as far, unless the user
scrolled first. Desktops never ask.

A window narrower than 600 DIPs, a phone's or an iPad's in Slide Over,
takes the phone's layout (#889, `phoneshell.go`). The width decides, as
MyGo tells no phone from a tablet, and a window that widens takes the
computer's layout again, on the same page. The phone's has no rail, top
bar or side panel:

- The pages take the whole width, with margins of 16 DIPs (`look.phone`
  in `layoutOf`).
- Under them, a player bar of one row: the artwork, the title and the
  artists, which open the now playing sheet, then like, play or pause and
  next, over a line that fills as the track plays.
- The now playing sheet (#890, `nowsheet.go`) is a `phoneSheet`, MyGo's
  `mobile.Sheet` that a short swipe down closes (#1230), as tall as the
  window under its status bar, over the page. Under the system's bar it
  joins the bar, with square corners (#1816): the bar names it (`barName`)
  and its way back closes it (`barOfSheet`), rather than the page's. Its pages, in a `sheetPager`
  that a finger swipes and its chips choose, hold
  the cover with the transport and the seek bar, the lyrics (their own
  `lyricsView.sheet`, with the full-screen lyrics and their search), the
  queue (`queueEntries`, the queue panel's list), and the comments
  (`comments.go`). Its chips scroll across where the screen is too narrow
  for them, and bring the chip of the page shown into view. A swipe down,
  a tap above it, back and its button close it, and so does a link in it
  that shows another page, as an artist's, or a window that widens past
  two panes'. Its first page also holds the speed and the sleep timer,
  which no player bar of a phone or of two panes has room for. It shows the
  picture of the music video that plays, or the clip of the album that
  loops, in place of the cover, as the now playing page does
  (`sheetSleeve`, #904), under the box that keeps the finger from the page
  and opens the track's menu. Between the cover and the title, the line
  sung and the next one show (#1236, `coverlyrics.go`): the cover gives up
  to 56 DIPs of its side for them, a screen with less room than that has
  none, and their room stays while a song's lyrics are on their way. On a
  short screen it gives up the row of the quality's badge as well (#1607),
  so that the buttons under the seek bar stay in view. The Song and Video
  switch (`songorvideo.go`) is in that row. The picture's page may play what MixMusic
  starts (`AutoplayAllow`): phones' web views play nothing a page starts
  by itself otherwise. Android's WebView serves the app's schemes at
  `https://<scheme>.localhost`, where the streams' addresses go there
  (`schemeURLOn`): the engine reads an address by its path alone. The
  picture's page, at `https://mygo.localhost` there, fetches from another
  origin, which MyGo allows the app's pages on every system but Android:
  `videoHandler` allows it itself (#1784).
- Along the foot, a bar with Home, Search, Library and More (`footTabs`). It
  looks as MyGo's `mobile.BottomBar`, but its tabs are buttons on a phone:
  up to its beta.17 MyGo never told Android which of its own bar's tabs is
  chosen (egoist/mygo#4616). More lists the rail's other pages, with Podcasts. A
  tab starts the history afresh at its page, as phones' tabs do. A page any
  tab reaches, as an album's, keeps lit the tab it was reached from.
- Search shows the search box over its page. Before a search, the page has
  the recent ones right under the box, then Explore's New and Charts and the
  moods and genres, which it asks YouTube Music for as Explore does, and
  asks again as it opens when they couldn't load (`phoneSearch`).
- A finger swipes a track's row aside (#912, `trackSwipes`,
  `phoneswipe.go`): to the right, Like, or Unlike for a song liked; to
  the left, Play next and Add to queue. The row closes after its action.
  It is MyGo's `mobile.SwipeRow` but for where it rests (`phoneRow`): it
  follows the finger by `pageDrag`, as the now playing sheet does, whose
  speed comes from when the touches were, not from when they are heard, as
  phones hand over those of a frame together. A swipe opens the side it
  lifts on alone, and one of an open row only closes it (#1782).
  While tracks are picked, rows don't swipe, as a tap picks them. The
  computer's Shift swipe and two-finger swipe (#672, `rowswipe.go`) are
  not built on a phone: its rows keep this one.
- Each text field brings the keyboard of the text it takes (#903,
  `keyboards.go`): the search box the Search key and no corrections;
  keys, tokens, IDs and paths no corrections and no capitals; addresses the
  keyboard of addresses; codes of digits the digits'; rooms' codes
  capitals; and the names the user gives a capital to start. Fields of
  free text, as tags and lyrics, keep the default keyboard.
  `TestEveryFieldHasItsKeyboard` reads the sources for a field without
  one, as no test can read what a phone's keyboard shows; Android's
  `dumpsys input_method` shows a focused field's `inputType` and
  `imeOptions` on a device.
- A keyboard attached to an iPad or an Android tablet, or a phone, runs
  MixMusic's shortcuts (#898). On an iPad, Mod is Command, as MyGo's
  `ui.Cmd` is on iOS, and the shortcuts read as macOS writes them (⌘K,
  `macKeys`); Refresh is ⇧⌘R there, as iPads' keyboards have no F5. The
  keys of shortcuts show once a keyboard is attached (`hardkeys.go`): the
  palette's button shows them, rather than an icon, its rows show each
  command's, and Settings shows Shortcuts. MyGo tells no keyboard apart
  from the on-screen one, so MixMusic takes the first key only a keyboard
  sends, as Tab, the arrows or a function key, or Control, Alt or Command
  held, as a shortcut's: on-screen keyboards type text, and send Return,
  Backspace and Shift for a capital, and Android's back sends Escape, then
  Back. The window observes each key as it comes (`ObserveInput`), as a
  key let go before the next frame is never seen held, and each frame
  reads the keys held, for those that come while nothing has the focus.
  Until then, a text that names keys tells the touch way, or leaves the
  keys out (#1106, `keysOr`): Edit home's, Edit tabs' and Lyrics
  sources' hints tell to drag a row, with no Alt+Up, and the zoom's row
  names no Ctrl+=. A TV's remote has neither drag, tap, Alt nor Shift:
  `hintFor` takes a third text there, that names OK (#1299), the editors that reorder by drag give each row
  Move up and Move down buttons (`moveButtons`), and macOS's
  keyboards name Alt Option (`nameKeys`). A phone's import of playlists asks for no files
  dropped on the window, which MyGo doesn't take there.
- In the phone's layout, Settings › Appearance has no Icons only in the
  sidebar, nor Edit tabs' hint the sidebar's Liked songs (#1106,
  `hasSidebar`): the tabs along the foot take the sidebar's place. Lyrics
  size there tells of the now playing sheet, not of the panel and the mini
  player (#1118, `phoneWindow`). A tablet wide enough for the rail keeps
  the computer's rows and texts, and so does a computer's window as
  narrow, which widens to its sidebar again.

The router shows its pages as the system's stack (`Router.SystemStack`):
under UIKit's navigation bar on iOS, with its swipe back from the left
edge, and under Material's toolbar on Android, each with the page's
title (`Route.Title`) and a way back. Where the system shows no bar, as
in the tests, a page reached from another has a bar of its own, with the
way back and, once a playlist's or an album's head scrolled away, the
head. MyGo gives the system's bar to one view of the pages at a time: as
the window is made again, for a theme, a text size or the colour of the
song that plays, the new pages wait for those before them to go, or the
bar would go with those (`mainPane`). The full-screen lyrics take the
bar away: the pages are made again as they open and close. Each page
goes on from where its visit was scrolled, those behind the one shown
too (`visits.go`), and the search field from its focus (`keepField`).
MyGo keeps the window's content inside the phone's bars and cutout, and
the tabs reach under the home bar. The status bar's icons follow the
theme: light over a dark one, dark over a light one (`setBarStyle`).
`phoneshell_test.go` holds the window at 390 by 844 and 360 by 800 DIPs,
with the bars' insets, and taps it with a finger.

A window from 600 to 940 DIPs wide, a tablet's in portrait or an iPad's
in Split View, shows two panes (#892, `tablet.go`): the rail, folded to its
icons as in any window narrower than 1180, and the main pane, over the
player bar. There is no side panel: the lyrics, the queue and the comments
are the now playing sheet's pages, which the player bar's buttons, their
commands and Find in the lyrics open (`togglePanel`, `sheetPanels`), as in
the phone's layout. The side panel the user chose stays, for a window that
widens: one that widens with the sheet on the lyrics, the queue or the
comments shows them there. The bar of two panes sits closer, and what
plays gives up its room first; it leaves shuffle, repeat, dislike, the
speed and the volume's slider to the sheet and the tablet's own buttons.
From 940 DIPs, a tablet shows the computer's layout, with touch (#891).
A turn or a resize lays the window out again on the same page, where it
was, as an iPad's Split
View, Slide Over and Stage Manager do while the user drags (#896): with
the focus, the text of the field being typed in, an open dialog, and the
now playing sheet between the phone's layout and two panes. Both layouts
hold the page and the search box by the same keys (`keyBody` in
`shell.go`), which MyGo knows an element and its focus by, and
`multitask_test.go` drags Split View's divider across 600 and 940 both
ways. The main window is MyGo's first scene on iPad, with multitasking
on. MyGo's Android
manifest lists the `configChanges` that keep the activity through them,
and iOS keeps its scene. `tablet_test.go` holds the window at each iPad's
size and an Android tablet's, in portrait and landscape, and at Split
View's widths of 320, 375, 507 and 694.

An iPad shows the mini player in a window of the system's own (#913),
beside MixMusic's main window and other apps, in Split View, Slide Over
or Stage Manager: `ios.multipleWindows` in `mygo.config.ts` lets
`WindowOptions.OwnScene` open it (`miniWindow` in `mini.go`). The window
is the whole scene, which the user sizes, so the mini player's own
resizing for its panels changes nothing there. `miniScene` (`ipadmini.go`)
knows an iPad as iOS on a screen at least 600 DIPs wide at its narrowest,
whatever the main window takes of it; `hasMini` then keeps the player
bar's button and the palette's command, and `Options.MiniOnPhone` has
`App.showMini` open it. An iPhone has no mini player, as its one window
fills the screen, nor has an Android tablet, which splits the screen
with other apps by itself.

A phone's screen stays upright, and a tablet's turns every way (#895,
`orientation.go`): a screen whose smaller side is under 600 DIPs is a
phone's, as every iPhone and Android phone, and a foldable closed. The main
window asks MyGo's `SetOrientations` for portrait there, on Android and on
iPhones alike, as its size first shows and again as it changes, so a
foldable opened turns, and closed stays upright again. A tablet's screen is
left to the system, and so is a TV's (#1013), though its smaller side is a
phone's, 540 DIPs: held upright, Android would show MixMusic in a box of a
phone's shape across the TV. iPhones' Info.plist keeps both ways (`ios.orientations`),
as iOS never turns to a way it leaves out, for the lyrics stage on its side
(#916): while the stage shows, a phone may turn every way, for its lines
to run across the screen held on its side, and the window asks again as
it opens and closes (`orientationState.stage`). The stage shows over
either layout, so the phone on its side lays out two panes beneath it;
closed, the phone is held upright again, which turns its screen back.
Android 16 may turn a large screen whatever an app asks, which
tablets need not mind: their window is laid out by its width.
`orientation_test.go` stands in for the screen and the system.

`internal/audio/output` plays on phones through `internal/phoneaudio`, a
native module of MixMusic's own, in Swift and Kotlin, which only phones'
builds import ([the audio engine](audio.md)). The windows offer no choice
of output device on a phone (`onPhone` in `client/`), whose system
routes its audio, but on Android while a USB DAC is plugged in, which
Exclusive mode plays to bit-perfect, through Android 14 and later
(#1198) or MixMusic's own driver (#1209, `deviceChoice`).

It also holds the phone's microphone (#1305), which Identify a song hears
(`mic_phone.go`, and `mic_phonehost.go` with its test run on any system
with a fake): an `AudioRecord` on Android, an `AVAudioEngine` input on
iOS, opened only while a take runs ([song recognition](recognize.md)).

The same module holds the phone's media session (#888), which
`internal/nowplaying` shows what plays in (`nowplaying_phone.go`, with
`phone.go` and its tests run on any system with a fake). The session
passes on what the controls ask, and what the audio session tells:

- **iOS**: Now Playing (`MPNowPlayingInfoCenter`), which the lock
  screen, Control Center and AirPlay show, and `MPRemoteCommandCenter`'s
  play, pause, next, previous and seek, which headphones, Bluetooth and
  CarPlay send too. A phone call or another app's audio pauses, and plays
  again once the system says so. Headphones unplugged pause.
- **Android**: a `MediaSession`, whose notification Android 13 and later
  show in Quick Settings, in `PlaybackService`, a service of media
  playback in the foreground while music plays (`kotlin/src/main/
  AndroidManifest.xml` declares it), with a partial wake lock, so that the
  system lets it play with the screen off. It stays there for ten minutes
  while a track waits for the network (`NowPlaying.Waiting`), for an hour
  while a call holds the music, and for half a minute once nothing plays
  (`Stay.kt`): Android cuts an app in the background off the network, and
  lets it start no service in the foreground, so a track would wait until
  MixMusic is opened, and a service left between two tracks wouldn't come
  back (#1590). The controls show a track that waits as playing, at no
  speed, so that they can pause it, and as paused once the ten minutes are
  over: Play, or MixMusic opened, stays for it again. It
  holds the audio focus while music plays: another app's sound ducks it,
  or pauses it, for a while or for good, and
  `ACTION_AUDIO_BECOMING_NOISY` pauses it. Once the engine
  has no track, as Spotify's app plays the next, the session is inactive
  and empty: Android keeps what an inactive one showed last. A media
  session's notification needs no `POST_NOTIFICATIONS`, which Android 13
  exempts it from, so MixMusic asks for none. Go tells the module the
  names of the notification's buttons, which Android 12 and older show and
  TalkBack reads, and of its channel, in the app's language, and again as
  that changes (`SetWords`, #1921). The line of the lyrics
  being sung goes beside the title and the artist
  (`nowplaying.LineApart`), in `METADATA_KEY_DISPLAY_TITLE`, which
  Android's controls show before the title: scrobblers and Bluetooth read
  `METADATA_KEY_TITLE` and `METADATA_KEY_ARTIST`, which stay the song's,
  or each line would be a new song to them (#1814). Its small icon is
  `res/drawable/ic_stat_mixmusic.xml`, `brand/mark.svg`'s path in white
  on transparent, which Android tints as it does every app's (#1073).
  Swiping the app away from Recent Apps while music plays leaves it
  playing. Paused or stopped, `PlaybackService.onTaskRemoved` ends the
  session, the notification and the process, as the app saved its state
  as it went to the background: the next start is a fresh one (#1242).
  Swiped away while music plays, and paused later, MixMusic ends the same
  way ten minutes after it left the foreground (`STAY_LEFT`), unless music
  plays again or its screen opens: Android 11 and older let it run on
  otherwise, for as long as they have the memory (#1776). The ten minutes
  count the phone's sleep, but it looks whether they are over once a minute
  of the time awake (`LEFT_LOOK`), so that it wakes no phone for that.
  Newer Androids freeze it meanwhile, which costs no battery, and a press
  on Play thaws it: a look that comes late waits another minute
  (`endsLeft`). The notification is detached from the service, as Android 8
  and later end a service of an app in the background within minutes, and
  would take it away with it.
- **Android Auto** (#1919): `CarBrowserService`, a `MediaBrowserService`
  the manifest exports with the `automotive_app_desc.xml` Android Auto
  reads, hands the car the session and lists two tabs, Up next and Recently
  played (`CarScreen.kt`). `internal/app/carscreen.go` shows them through
  `Session.ShowBrowse`: the queue's entries after the current one that it
  doesn't pass over, at most 100, by the run, their UID and their track's
  ID (`q:<run>:<uid>:<id>`, `carRun`), the last 50 tracks played, by ID
  (`r:`), none while a
  private session keeps the plays, under the app's own names of them, and
  the current entry. They show anew as the queue or the track changes, as
  a play is counted or the history cleared, and as the settings or the
  language change. A
  tap comes back through `ListenItems` as `nowplaying.PlayItem`:
  `PlayEntry` of that UID, or the recent tracks from that one, as Home's
  shelf plays them. The UIDs are new at each start, so an entry chosen from
  the lists kept from the run before is the first after the current one of
  its track, else any; one of this run gone meanwhile plays nothing. The
  session's
  queue is Up next too, which the car's queue button lists and
  `onSkipToQueueItem` plays, each item by an ID of its own for the
  process's life. Only the system's apps, MixMusic itself and Android
  Auto's (`CALLERS`) may browse. The car may bind while MixMusic isn't
  running: the session is the process's (`CarMedia`), made by the service
  or by the player, whichever comes first, with every action in its state
  from the start, and the lists the player showed last are kept in
  `noBackupFilesDir/carscreen.json`, which answer at once. The root of an
  app of `CALLERS` starts Go with no window (`HostImpl.startHeadless`): the
  system's other browsers, as Bluetooth's, which browses every media app as
  it starts, read the file alone. What a car asks meanwhile, a command or
  an item, waits for the player's `Listen` or `ListenItems`; a list asked
  before any is known waits 15 seconds for one. For that, on Android the
  media controls open as the player starts, not with its first track
  (`carScreen`, `startCar`). Android's media controls (Android 11 and
  later) read the recent root as they test the service, at a Play on their
  card, and after a restart, and keep a card of MixMusic once it stops,
  swiped away too: the file answers with the current entry, which Play
  plays on, or no root with none, without starting Go. While an app of
  `CALLERS` is connected (`carConnected`, until the service has no client),
  MixMusic swiped away, paused or not, doesn't end under it: it ends at the
  first look once the car has gone, ten minutes after the swipe at the
  soonest (`leftToCar`, `STAY_LEFT`). A command the
  session's callback gets lets the app start its service in the foreground
  for ten seconds from the background (`MEDIA_SESSION_CALLBACK`): on the
  emulator, Go's start and the track's load took five. Apps from outside
  Google Play show in Android Auto once its developer setting Unknown
  sources is on ([the guide](../desktop.md#in-the-car-with-android-auto)).
  iOS lists nothing: CarPlay's audio apps need an entitlement Apple grants
  only to the accounts it approves.

The phone shows the track only as what it shows changes: it moves the
position on by itself. MixMusic's own notification of each track stays
off on phones, as the media notification shows it.

A phone's music on the device (#902, `internal/app/phonemusic.go`) is folders the
user doesn't choose, in place of the settings' `MusicFolders`: Android's
shared Music folder (`$EXTERNAL_STORAGE/Music`: MyGo's `PathMusic` is the
app's own there, as its HOME is the app's files) and the other folders of
the shared storage (#1238, `sharedFolders`: not hidden ones, Android's
apps' data, DCIM and Pictures; Music is the one Add songs copies into,
and a new folder is read at the next scan), but those a switch in the
settings leaves out (#1585, `leftOutFolders`: `musicFolders` drops them,
so they are neither scanned nor watched), and on iPhone and iPad MixMusic's Documents (`mygo.PathDocuments`),
which the Files app shows, as `UIFileSharingEnabled` and
`LSSupportsOpeningDocumentsInPlace` in `mygo.config.ts` let it. Android
reads it only once the user allows it: `internal/phonemedia`, a native
module in Kotlin, asks for `READ_MEDIA_AUDIO` from Android 13 and
`READ_EXTERNAL_STORAGE` before, both in the manifest, through MyGo's
`PluginHost.requestPermissions`, and the module loads at its first use,
never as Go starts. Library › On this device and Settings › Playback show
Allow until then, and on iPhone and iPad Add songs, which copies what the
system's picker gives into the folder. The index scans the folders as a
computer's, and inotify watches it on Android. Tests stand in for a phone
with `Options.PhoneMusic`, and for the shared storage with its `Storage`.

On iPhones and iPads each change of what a screen reader reads had MyGo
give VoiceOver every element again, up to its beta.17, and it could lose its
place (egoist/mygo#4577). So what changes by itself there as a song plays tells it
seldom (`voiceoverplace.go`, #1668): a seek bar tells its place through
`tellsPlace`, at every tenth second of the song and at once after a seek, a
pause or another song, `besideBar` hides the time played beside it, a sleep
timer tells its whole minutes, and the lyrics go to the line sung at once
while a screen reader runs, one change for each line.
`TestIPhoneReaderKeepsItsPlace` plays ten seconds on the pages of
`accessPaths` and on the now playing sheet, with one change at most.

VoiceOver and TalkBack (#915) read the accessibility tree MyGo gives
them, which `ui.Tester.AccessAll` reads in tests as they get it.
`TestPhoneControlsHaveNames` reads a phone's and a tablet's pages, and the
now playing sheet's: every control, and every element that takes the
focus, has a name. A page is one such element, as the router names it
with its route's title: a page named by what it shows, as an album's, an
artist's or a playlist's, takes the title its header shows, or its kind
while it loads (`titleByHead`).

On iPhones and iPads a switch, a check box and the header of what opens in
a page tell their state in words, as their value (`tellsOn`, `tellsOpen`,
`voiceover.go`, #1667): up to its beta.17 MyGo didn't tell VoiceOver what is
off, nor what is open (egoist/mygo#4576), and it tells what is open from iOS 18
on. Make a switch with `switchOf`, a check box with `checkboxOf`, and one the
app draws itself with `checkboxBase`, which do it.

Up to MyGo's beta.17 TalkBack got every element of the window as one flat list,
in which nothing scrolls (egoist/mygo#4575): a swipe past the last row in view
went on to the player bar. A view that says it scrolls doesn't help, as TalkBack scrolls it
only past the last element of all, the tabs at the foot. So the window goes
along with TalkBack (`readalong.go`, #1665): `internal/phoneaccess`, a native
module in Kotlin, hears on the parent of MyGo's view which element TalkBack
goes to, and `readerWent` scrolls once that is in the first or the last 30% of
what scrolls it, as far as the other side of the middle, so that the next ones
show before the user swipes on. A shelf goes along only with what lies in it: the
elements around it are as wide as the page. While a finger explores the screen
nothing moves until it lifts, and a row pinned under the top bar never scrolls
the page. The page around a list that scrolls by itself holds still while the
reader is in the middle of that list, or it would go back as the list goes on.
Synced lyrics stay where the reader has them for as long as a finger's scroll
holds them (`readRoom.went`), and a line's row tells its words and is pressed
(`lyricsRowTold`, `readerPresses`): what is in it is made again with each line
sung, and TalkBack lost its place with it.
TalkBack's own gestures to scroll, Switch Access and Voice Access scroll by the
view's two actions (`readerTurns`), and TalkBack then goes to the first row that
came into view, or the last, which the module points at with a hover, as a
finger that explores there: else it goes to the first or the last element of the
window. The module also tells the system that elements changed with each change
of the view, or TalkBack goes by where they were and skips some.

What scrolls tells it where it's made, with `readsIn`, `readsAcross` for what
goes sideways, as a shelf, `readsInner` for a list that scrolls inside of what
scrolls, as a room's chat, `readsOver` in a dialog or a popover, under which
nothing scrolls, or `readsOptions` for a select's options, which lie over a
dialog too: do so for each `ui.ScrollView`, and each `ui.List` or `ui.Table`
(its `Rows`) that scrolls by itself. A select on a phone or a tablet is `phoneSelect`, MyGo's look on MyGo's parts, as
MyGo keeps the box of its own options to itself. It keeps that of its menus too,
so a menu longer than the screen doesn't go along. `TestReaderGoesThroughPages`
and those beside it swipe through pages, shelves, a dialog, a select, lyrics and
the queue as TalkBack does, and fail for what a swipe can't reach.

A row's place in its list, "3 of 40", is its value on phones, tablets and TVs
(`placeRow`), as MyGo gives `PositionInSet` to computers alone. TVs have only the
places, as a remote moves the focus itself.

VoiceOver (#1666) gets the same flat list, and goes on to what is past the edge
too, as far as MyGo made it: it read songs out of sight, with its frame over the
tabs. So `readerWent` scrolls for it as for TalkBack, told by the module's Swift
(`internal/phoneaccess/swift`), and `roomsPast` finds what scrolls to what lies
wholly out of view, as VoiceOver's rotor may jump there. The Swift also adds two
methods to the class of MyGo's view, through the Objective-C runtime, and each
only while MyGo has none. MyGo's beta.20 has both, so that neither is added on iOS
18 and later, and the Swift only hears from MyGo's hit test where a finger touched
(`hears`):

- `accessibilityHitTest(_:event:)`, from iOS 18 on, answers a touch with the
  element on top. VoiceOver took the first element at a point, which is the page,
  as it holds all the rest. An element that scrolls counts only where the part of
  the window that holds it shows, the last one before it that holds others and
  stays itself, so that none is found behind the player bar or an iPad's sidebar.
  A control that stays goes before it, as a sheet's Close. MyGo leaves out what
  holds others without a name, so a menu whose rows scroll, and the sidebar's list
  of mixes, get one for VoiceOver (`namedOver`): their rows would be the page's, and
  what they lie over be read. A table that scrolls inside a page isn't told apart:
  over its header a touch may find a row that scrolled under it.
- `accessibilityScroll(_:)` turns the page for a swipe of three fingers
  (`readerTurns`), and VoiceOver goes on from what is then in the same place,
  which tells where that is: "17 of 120".

A stop is `Still` where a finger is, as the page shouldn't go from under it, and
for what nothing scrolls, as the tabs, by the actions MyGo gives the element. It
gives none to a control that is off, which scrolls as those around it do, and the
one of what scrolls to every link in a text, which scrolls as its text does. `Part` is
the part of the window that holds it, by which a tile that goes on under an iPad's
side panel isn't taken for a row of that panel's. Only the main window is followed,
and not an iPad's mini player. Up to MyGo's beta.17 each change of the window sent
VoiceOver to the page (egoist/mygo#4577), so that after a scroll `Land` sends it
back to what it was at. It does nothing where MyGo keeps its elements, as its
beta.20 does.

MyGo's beta.20 has `accessibilityScroll`, keeps the elements, brings a row of a
list on a page into view, finds what is on top for a touch, and scrolls its lists
for TalkBack. The Swift and the Kotlin go once each is tried on a device without
them.

## Configuration

The `ios` and `android` sections of `mygo.config.ts` hold what phones need
from the start, so that each phone's task keeps out of that file:

- **iOS**: audio in the background (`backgroundModes`), both orientations
  on iPhones, which MixMusic holds upright itself (#895), local network access with its reason and Bonjour services, as
  on a Mac, and MixMusic's folder in the Files app.
- **Android**: the media playback service in the background
  (`FOREGROUND_SERVICE`, `FOREGROUND_SERVICE_MEDIA_PLAYBACK`, `WAKE_LOCK`),
  the songs on the phone (`READ_MEDIA_AUDIO`), multicast DNS
  (`CHANGE_WIFI_MULTICAST_STATE`) and a USB DAC's format in Exclusive mode
  (`MODIFY_AUDIO_SETTINGS`, #1198). MyGo declares the network and
  notifications itself.
- **Icons** (#908): Android's adaptive icon (`adaptiveIcon`) is the rings
  on transparency over the black of the icon's tile, which launchers mask
  to their shape, and the same black shows while MixMusic starts
  (`splash`), under the icon; iOS shows the rings centred on black
  (`launchScreen`). iOS's own icon fills its square, which iOS rounds:
  `brand/icon.png` has clear margins around its tile, which MyGo would
  fill with white. MyGo has one icon for every system but Android, so
  `mygo.config.ts` takes `brand/ios-icon.png` where `MIXMUSIC_IOS_ICON` is
  1, as `.github/scripts/build.sh` sets it for iOS alone.
  `go run ./tools/phoneicons` draws the three images,
  `brand/android-foreground.png`, `brand/launch.png` and
  `brand/ios-icon.png`, from
  `brand/icon.png`, taking the rings out of its black tile by their colour,
  and its test keeps them as it draws them. The rings span 0.56 of the
  foreground, inside the middle 72 of its 108 that launchers show, and
  inside the circle they may mask that to. The phone's tabs draw
  MixMusic's own icons (#889).
