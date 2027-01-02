# Spotify in MixMusic on each system

"In MixMusic, from Spotify" plays Spotify tracks with Spotify's Web
Playback SDK, in the hidden window of `public/spotify.html`
([its web view](webviews.md)). Spotify encrypts its audio, and the SDK
plays only where the web view has a decryption module (a CDM) it takes.
Here is what each system's web view gives it, as tried for #295 in
November 2026 and, on phones, for #1627 in January 2027, and what playing
there takes. MixMusic plays Spotify itself on Windows and macOS.

| System | Its web view | Spotify in MixMusic |
|---|---|---|
| Windows | WebView2: Chromium, with Widevine | plays; the default |
| macOS | WKWebView: WebKit, with FairPlay | plays; the default |
| Linux | WebKitGTK: WebKit, without EME | not in its web view; costly with an embedded Chromium |
| Android | Android System WebView: Chromium, with Widevine | the SDK starts without a sign-in; playing not tried yet |
| iPhone and iPad | WKWebView: WebKit, with FairPlay in the simulator | the SDK starts without a sign-in; playing not tried yet |

## What the SDK asks for

- **Its frame.** The SDK plays in an iframe of
  `https://sdk.scdn.co/embedded/index.html` (`allow="encrypted-media;
  autoplay"`). It looks for Widevine (`com.widevine.alpha`), then
  PlayReady, then FairPlay (`com.apple.fps.1_0`), through EME or WebKit's
  older `WebKitMediaKeys`.
- **Where none answers**, it fails with `initialization_error` ("Failed
  to initialize player") at once, before it asks for a token.
- **Widevine at software robustness** (`SW_SECURE_CRYPTO`, level L3) is
  enough. That is what desktop Chrome has on Linux.
- **On macOS, Widevine needs a host signed for Google's Verified Media
  Path (VMP).** Spotify played about a second of each song, then stopped,
  in a castlabs Electron build with Widevine, until the build was signed
  ([castlabs/electron-releases#193](https://github.com/castlabs/electron-releases/issues/193)).
  FairPlay is the system's own and needs no signing.

## macOS

MixMusic plays Spotify itself on macOS too, with the FairPlay of its web
view (#295). Two probes on the test Mac found what that takes. Both ran on
macOS 26.5 (Apple silicon), with MyGo 0.7.3's WKWebView.

**Without a sign-in.** The probe used a hidden window of
`public/spotify.html`, at `mygo://localhost`, with a script in every frame
that noted what the SDK's frame asked of EME. The SDK got a made-up token.
What it found:

- **EME.** `requestMediaKeySystemAccess` grants `com.apple.fps` and
  `com.apple.fps.1_0`, for `cenc`, `sinf` and `skd` init data, and
  `createMediaKeys` works. ClearKey is granted too. Widevine and PlayReady
  aren't.
- **The SDK starts.**
  - Its frame is a secure context. It finds FairPlay
    (`WebKitMediaKeys.isTypeSupported("com.apple.fps.1_0", "audio/mp4")`),
    makes `WebKitMediaKeys("com.apple.fps.1_0")`, and fetches Spotify's
    FairPlay certificate
    (`spclient.wg.spotify.com/fairplay-license/v1/application-certificate`,
    200).
  - Then it asks for the token. The made-up one ends in
    `authentication_error`, not `initialization_error`.
  - The same happens from an `https://` page, and with the web view's own
    user agent, which names no Safari. WKWebView needs no other scheme,
    origin or setting.
- **Media Source Extensions** play AAC in MP4 (`mp4a.40.2`, `mp4a.40.5`)
  and Opus in WebM, which Spotify streams. They don't play FLAC in MP4.
- **The hidden window plays sound without a gesture**, with or without
  MyGo's `AutoplayAllow`. That was tested with digital silence.
  - Its page is hidden (`document.visibilityState`), unlike WebView2's.
  - WebKit slows a hidden page's timers to once a second unless
    `BackgroundThrottling` is `ThrottlingOff`.

**Signed in.** A build of the change, with the maintainer's own Spotify
sign-in, played one track on MixMusic's device at volume 0. The page's
gain was set to 0 before the player was made. What it found:

- **The device gets ready.** `mm.supported()` is true, and `ready` gives a
  device ID 2.3 s after the player connects.
- **The track plays.**
  - The Web API takes the play in 0.5 s.
  - The track sounds 3.2 s after that: the player no longer loads, and
    isn't paused.
  - Its position moves a second each second, from 6 ms to 10.6 s in 11 s,
    at volume 0, on the track asked for.
- **The sound comes out of WebKit's GPU process.** Core Audio's process list
  showed `com.apple.WebKit.GPU` running output from when the track sounded
  until its pause. No other process did.
- **Not checked on the Mac:** the gapless list, a seek near a track's end,
  and the hush (#184, #187, #273). They run in the same page as on Windows.

What it took:

- **The gate.** `playsSpotifyOn` in `internal/app/spotifyhere.go` takes
  Windows and macOS. The settings ask `app.SpotifyPlaysHere`.
- **The key system.** `canPlay` in `public/spotify.html` takes FairPlay
  (`com.apple.fps`), after Widevine and PlayReady.
- **The window.** On macOS the device's window keeps its page running
  while hidden (`herePage`: `ThrottlingOff`), for the SDK's own timers.
  Its autoplay needs nothing.
- **The default.** In MixMusic is the default of a new install on macOS,
  as on Windows (`defaultSpotifyPlayback`). An install whose settings.json
  already has `spotifyPlayback` keeps it.

**The visualizer** hears it through a process tap, from macOS 14.2 on
(#304). The listener of `internal/app/listen.go` feeds the same `Tap` as
on Windows ([the audio engine](audio.md)):

- **The process.** WKWebView plays media in WebKit's GPU process,
  `com.apple.WebKit.GPU`, one for each app that has web views, with a new
  PID at each launch. MixMusic's is the one macOS holds MixMusic
  responsible for (`processes_darwin.go`):
  - launchd starts WebKit's processes, so their parent is PID 1, but
    libSystem's private `responsibility_get_pid_responsible_for_pid`
    gives the app they work for, as macOS asks permissions of it;
  - Core Audio's process list (`kAudioHardwarePropertyProcessObjectList`)
    gives each process's PID and bundle ID.
  - On the test Mac, the GPU process found so was always the one that
    WebKit's private `-[WKWebView _gpuProcessIdentifier]` names, beside
    Safari's.
- **The tap** (`internal/audio/output/tap_darwin.go`, with purego, as
  the rest of the output, without cgo, which `mygo build` turns off):
  - a `CATapDescription` of a stereo mixdown of that process, unmuted and
    private, for `AudioHardwareCreateProcessTap`;
  - a private aggregate device of the tap alone, which starts it as it
    starts;
  - an IOProc of the device, on Core Audio's I/O thread, hands each 512
    frames to the capture's goroutine, which converts them to 48 kHz when
    the output device runs at another rate, and gives silence at a
    stream's pace when the I/O stops, as the loopback of Windows does.
- **When.** The listener hears only while Spotify plays in MixMusic and
  the visualizer, a moving cover that follows the beat or a plugin reads
  the analyser, and for 2 s after the
  last read. It stops when Spotify pauses, and as MixMusic quits.
- **The permission.** macOS asks once whether MixMusic may record what
  other apps play, with `NSAudioCaptureUsageDescription` from
  `mygo.config.ts`. A tap hears only once the user allowed it: until they
  answer, and once they refuse, it runs but hears digital silence, and no
  call fails.
  - **MixMusic asks first**, through TCC's private `TCCAccessRequest`
    (`kTCCServiceAudioCapture`), and taps once the user answered. The
    capture waits for the answer.
  - **Not the tap.** A tap that has macOS ask itself started only 90 s
    later on the test Mac, though the user had answered in 5 s:
    coreaudiod started the tap at the answer, and MixMusic's call returned
    90 s later.
  - **Not the preflight alone.** `TCCAccessPreflight` (0 allowed, 1
    refused, 2 not asked) answered 2 in that process for the rest of its
    run, though the user had allowed it; a new process was told 0. So
    MixMusic keeps `TCCAccessRequest`'s answer for the run.
  - Once refused, a capture fails with `ErrRefused`, and the log says why,
    once a run, as it does of a Windows without process loopback.
- **Before macOS 14.2** there is no `AudioHardwareCreateProcessTap`: the
  capture fails with `ErrNoLoopback`, and the visualizer stays flat for
  Spotify.

**Tried on the test Mac** (macOS 26.5, November 2026), with a muted tap,
so that nothing played out loud:

- **A tone** at -80 dBFS in the page of MixMusic's device, in a build
  signed with the hardened runtime, as releases are, without entitlements:
  the analyser's waveform peaked at -80.0 dBFS, and its bars rose.
- **Spotify in MixMusic**, with the maintainer's sign-in: the tap hears
  FairPlay's decrypted audio.
  - At volume 0 the tap heard exact zeros.
  - At a gain of -80 dB, the song peaked at -90 to -105 dBFS; at -73 dB,
    about 7 dB higher; at 0 again, zeros.
  - Pausing stopped the tap.
- **The first tap, as macOS asked** at the tap itself, took about 90 s to
  start, and TCC went on answering 2 in that run: why MixMusic asks
  first.
- **The first run, as MixMusic asks first**, with the build of MixMusic's
  own name that had never been allowed: the tap started as soon as the
  user clicked Allow, and heard Spotify in that same run, as above.

**An embedded Chromium (CEF) with Widevine** isn't needed on macOS, and
would be costly:

- CEF's minimal build for macOS arm64 is 135 MB to download and 353 MB
  unpacked.
- Widevine there needs VMP signatures, files that a signing certificate
  from Google makes. They come with a Widevine agreement with Google, or
  through castlabs' commercial certification. castlabs' free signing
  service signs only its own Electron builds.

## Linux

The probe ran in GitHub Actions, on a branch of its own since deleted. It
used Python's GObject bindings, with WebKitGTK 4.1, as MixMusic does:

- Ubuntu 24.04's WebKitGTK 2.52.6 (`libwebkit2gtk-4.1-0`), as the .deb
  gets it;
- the GNOME 51 runtime's WebKitGTK 2.54.0, which the Flatpak runs on.

The page was at an `https://` origin, with the same script in every frame
and the same made-up token.

What it found:

- **No EME in either.** `navigator.requestMediaKeySystemAccess` and
  `WebKitMediaKeys` are undefined in the page and in the SDK's frame. That
  stays so with WebKitSettings' `enable-encrypted-media` on.
- **The SDK fails at once**, with `initialization_error` ("Failed to
  initialize player") within 150 ms, and logs "Platform does not support
  navigator.requestMediaKeySystemAccess".
- **Why.** WebKitGTK has EME only when built with `ENABLE_ENCRYPTED_MEDIA`.
  That is off by default, and on in none of the Debian, Ubuntu, Fedora or
  GNOME runtime builds.
  - Even built in, WebKit brings only ClearKey.
  - Widevine would come through Thunder (OpenCDM), with closed binaries
    that Google licenses to whoever builds the device.

So MixMusic can't play Spotify itself in its web view on Linux. What
remains:

- **An embedded Chromium (CEF) with Widevine.** This is possible but
  costly:
  - **Size.** CEF 156's minimal build for Linux x64 is 333 MB to download
    and 1.6 GB unpacked; its `libcef.so` comes unstripped.
  - **The CDM.** Google's licence forbids redistributing it. CEF downloads
    it at the first run, about 22 MB, through Chromium's component updater,
    as Chromium's own builds and Firefox do.
  - **Codecs.** CEF's own builds leave out AAC, which Spotify's streams
    use. It would take a CEF built with proprietary codecs, and their
    patent licensing.
  - **Spotify** accepts software Widevine (L3), which is all Chrome has on
    Linux. Linux has no VMP.
  - **Packages.** The .deb, .rpm and AppImage would carry CEF.
    - The Flatpak would download the CDM into the app's folder and show it
      to Chromium's sandbox, as zypak's `ZYPAK_EXPOSE_WIDEVINE_PATH` does.
    - Flathub accepts only content it may redistribute; the CDM isn't
      shipped, so it stays out.
  - **From Go.** CEF is a second web engine beside MyGo's WebKitGTK, with
    its own processes and message loop.
    - energy (`energye/energy`) is the maintained Go binding to CEF; the
      others aren't maintained, and none documents Widevine.
  - **Cost.** Weeks of work, then a Chromium update every month or so, for
    its security fixes.
- **Spotify Soloist**, Spotify's own headless client (August 2026), for
  Linux, Apple silicon Macs and Windows.
  - It shows among the Spotify Connect devices, so MixMusic's "On Spotify
    Connect" plays on it today, with no Spotify app open. MixMusic
    installs it (below), and doesn't play on it by itself yet (#1629).
  - Users download it from Spotify, which forbids redistributing it.
  - It starts with an API key of the user's own, made with a Premium
    account.
  - Its builds expire after 90 days.
  - MixMusic's visualizer can't hear it on Linux.
- **Unofficial clients** (librespot, and spotifyd and ncspot, built on
  it) speak Spotify's private protocol. They are a known option only, not
  a plan:
  - They are outside Spotify's Developer Terms, whose IV.2.a.ii forbids
    reverse-engineering the Spotify Platform.
  - They could put the users' accounts and the app's client ID at risk.
  - In August 2026 Spotify closed its private endpoints to the client IDs
    of other apps
    ([librespot-org/librespot#1737](https://github.com/librespot-org/librespot/issues/1737)).

## Android

Spotify has no Soloist for phones, so on Android its tracks play in the
Spotify app or from YouTube Music. Spotify's docs name Android and iOS
among the Web Playback SDK's platforms, with Premium plans for mobile only
left out. A probe asked, without a sign-in, whether the SDK starts in the
web view of a MyGo app (#1627).

The probe was a small MyGo app (MyGo 1.0.0-beta.20): one window at
`https://mygo.localhost`, the app's own origin there, a secure context. It
ran on two emulators, headless:

- Android 15 (API 35), Google Play image, Android System WebView 124;
- Android 8.0 (API 26), Google APIs image, with its own WebView 69.

It asked EME for each key system, loaded the SDK, and gave it a made-up
token. Both emulators answered alike, but for MyGo's bridge (below).

- **EME.**
  - Widevine (`com.widevine.alpha`) is granted, with no robustness named
    and at `SW_SECURE_CRYPTO`, and `createMediaKeys` works.
  - `SW_SECURE_DECODE` and both `HW_SECURE` levels are refused: the
    emulators have software Widevine (L3), which Spotify takes on Linux's
    Chrome.
  - ClearKey is granted. PlayReady and FairPlay aren't.
- **Media Source Extensions** play AAC in MP4 (`mp4a.40.2`, `mp4a.40.5`),
  Opus in WebM and FLAC in MP4.
- **The SDK's frame asks to play protected media.** Android's web view asks
  the app, and MyGo hands the request to the page's permission handler with
  no permission named (`PermissionRequest.Permissions` is empty), from
  `https://sdk.scdn.co/`.
  - **Refused**, as MyGo's default refuses it to any origin but the app's
    own, the SDK fails with `initialization_error` ("Failed to initialize
    player") 0.4 to 3.6 s after its script loads.
  - **Granted** by a handler, it fails only with `authentication_error`,
    after asking for the token, as on the Mac. It would go on with a real
    sign-in.
- **Sound without a tap.** The web view refuses `play()` without a gesture
  ("play() can only be initiated by a user gesture"). With MyGo's
  `AutoplayAllow`, which sets the web view's
  `mediaPlaybackRequiresUserGesture` off, an audio element of digital
  silence plays at once.
- **In the background.** Behind the home screen, then with the screen off,
  for over a minute in all, the page's timers kept their 2 s beat and that
  audio went on playing. The page is `hidden` then. The emulators have no
  Doze and no sound card (`-no-audio`): an hour with the screen off, and a
  real phone's battery, are still to try.
- **MyGo's bridge on an old web view.** On Android 8.0's own WebView 69,
  `window.mygo` is undefined: MyGo adds its runtime with document-start
  scripts, which that web view lacks
  (`WebViewFeature.DOCUMENT_START_SCRIPT`). Only its `mygoAndroid`
  interface is there
  ([egoist/mygo#5180](https://github.com/egoist/mygo/issues/5180)). `public/spotify.html` asks Go
  for the token with `mygo.call`, so it can't run on a web view that old.
  Android 8 phones update their web view from Google Play, and whether an
  updated one has the feature is the real phone's check.

What playing there would take, if a signed-in check holds:

- **The gate.** `playsSpotifyOn` in `internal/app/spotifyhere.go` takes
  Android.
- **The grant.** The device's window grants `https://sdk.scdn.co` its
  request with no permission named, in a permission handler.
- **Autoplay.** The window's page has `Autoplay: mygo.AutoplayAllow`.
- **Keeping on.** MixMusic's media playback service keeps the app running,
  as for its own music, with the lock screen's controls, calls and
  headphones (`internal/phonemedia`).

Not tried yet, as they need a signed-in Premium account or a real device:

- whether the device gets ready, and a track plays, at volume 0;
- whether it goes on with the screen off, in another app, and after an hour;
- its battery and memory, beside a YouTube Music track;
- a real phone's Widevine, on Android 8 and the newest.

## iPhone

The same probe ran on the test Mac's iPhone simulator, an iPhone 18 Pro on
iOS 27.3, built with MyGo 1.0.0-beta.20 (#1627). Its page is at
`mygo://localhost`, the app's own origin there, a secure context. It had no
Spotify sign-in, only a made-up token. Everything below comes from the
simulator, not from a real iPhone, and iPad wasn't tried.

- **EME.**
  - FairPlay (`com.apple.fps` and `com.apple.fps.1_0`) is granted, and
    `createMediaKeys` works. No license exchange or decryption was tried.
  - ClearKey is granted too.
  - Widevine, at any robustness, and PlayReady are refused:
    "NotSupportedError: The operation is not supported."
- **Media Source Extensions** come only as `ManagedMediaSource`:
  `window.MediaSource` is missing. It takes AAC in MP4 (`mp4a.40.2`,
  `mp4a.40.5`) and Opus in WebM, but not FLAC in MP4.
- **The SDK starts.**
  - It loads, asks for the token three times, and fails only with
    `authentication_error`. No run gave `initialization_error`.
  - With the web view's default permissions, the error came 8.3 s after
    the page started. In a second load, with a handler that grants
    everything and the script cached, it came after 6.3 s.
  - The one frame it left in the page is
    `https://sdk.scdn.co/embedded/index.html`.
- **No permission to grant.** WebKit never asks the app about protected
  media, and MyGo's iOS host forwards only requests for the camera and the
  microphone. The SDK needs no permission handler.
- **Sound without a tap** needs MyGo's `AutoplayAllow`. With it, `play()`
  works, and WebKit makes the audio the Now Playing item. Without it,
  `play()` fails: "NotAllowedError: The request is not allowed by the user
  agent or the platform in the current context, possibly because the user
  denied permission."
- **In the background.**
  - MyGo adds `UIBackgroundModes` only from `ios.backgroundModes` and from
    plugins. MixMusic's `mygo.config.ts` sets `audio`.
  - About 26 s after the app goes to the background, WebKit's own
    background task expires, and it sets the web view's audio session
    inactive. That happens with the audio mode and without it.
  - With the audio mode, the Go side keeps running. Without it, iOS
    suspended the app after about 30 s.
  - Whether sound goes on wasn't seen. The page's timers say nothing of a
    phone either: the simulator didn't freeze WebKit's processes.

Only a real iPhone can answer these:

- whether FairPlay plays Spotify on its hardware, with a real token;
- a real sign-in: `ready`, a device ID, and a track that plays. Spotify's
  docs say that on iOS a track doesn't start after playback moves to the
  SDK until the user interacts with it;
- whether sound goes on past those 26 s in the background;
- the lock screen and Now Playing controls;
- interruptions, such as calls, Siri and other apps' audio;
- its battery use.

## Spotify Soloist in MixMusic

`internal/soloist` installs Soloist and runs it (#1628), and
`internal/app/soloist.go` holds the listener's key. MixMusic ships none of it: no build is in
its releases, its tests or its repository, and no test downloads one. The
fake Soloist of the tests is the test binary itself.

- **The builds** are at addresses that never change, one for each system,
  under `https://soloist-builds.spotifycdn.com/`. `Manager.Update` asks for
  the ETag alone, and `Install` downloads over HTTPS alone, wherever a
  redirect leads.
- **Whose it is** is checked before it first runs (`verify_*.go`): on
  Windows with WinVerifyTrust, and that the signer is Spotify AB; on macOS
  with `codesign`, for a notarized program of Spotify's team. Linux builds
  carry no signature, so HTTPS is all there is. Then `--version` tells its
  version and when it was built, 90 days from which it stops working.
- **The program alone** is unpacked, as Windows would load a library that
  lay beside it, which the signature says nothing of.
- **Two builds are kept.** One that fails twice before a track played, as
  it ends by itself, doesn't answer or doesn't take the key, is set aside
  for the one before, and isn't installed again.
- **A download is waited for by nobody but who asked for it**: a track
  that needs Soloist gives up as its context ends, and quitting MixMusic
  or removing Soloist ends the download.
- **One runs at a time**, tied to MixMusic (`internal/proc`), so that it
  ends when MixMusic does, however that ends: in a job object on Windows,
  by a signal the kernel sends on Linux, and by a shell that waits for the
  end of a pipe MixMusic holds on macOS. One left running all the same is
  ended before the next starts. It ends five minutes after its last use.
- **MixMusic steers it on `127.0.0.1`**, on a port the system picks, which
  it writes in `ws.port` in its data folder. That is its WebSocket API
  alone: Soloist also shows itself on the local network, as MixMusic, for
  Spotify's apps to find it and sign it in, and nothing turns that off.
- **Windows' firewall** asks about a program by its path, and each build
  has a folder of its own, so it may ask again after an update. Soloist
  listens on the local network for Spotify's apps to sign it in; on a
  network whose firewall is off, as a home network may be, nothing asks.
  MixMusic changes no firewall rule for it.
- **The key** goes to it over its standard input (`setup-api-key`), never
  in its command line, which other programs can read. What it prints is
  kept without the key, for the log. It keeps a copy of its own in
  `credentials/` in its data folder, which `Manager.Forget` and
  `Manager.Remove` delete.
- **The network settings of MixMusic** reach the downloads, not Soloist
  itself, which connects as the system does.

### Playing on Soloist

"In MixMusic, through Spotify Soloist" (#1629) plays Spotify tracks on
Soloist where Spotify has it, Linux too. The player knows one device of
MixMusic's own, `ownSpotify` (`internal/app/spotifyown.go`), which plays
each track on the hidden page's `hereDevice` or on Soloist's
`soloistDevice` (`soloistplay.go`), as the settings choose, and sends the
commands after it to the one it played on: the settings may change
between. Where the page can't play, as on Linux with a "here" setting
from another computer, it refuses at once (`player.ErrSpotifyNotHere`),
without opening the page.

- **Its API.** `internal/soloist/ws.go` is a small WebSocket client of its
  own, so that no module comes in for it (the Nix build's vendorHash and
  the Flathub sources would change), and `api.go` keeps Soloist's state as
  its events tell it. Soloist's commands carry no ID, so they go one at a
  time, each waiting for its `command_result` or `error`.
- **It tells, rather than being asked.** Each change of the track or of
  whether it plays calls `Player.HereChanged`, and `State` answers from the
  state kept: asking costs nothing.
- **Its quality.** Soloist's snapshots tell the audio it plays
  (`audio_quality`: its tier, and a lossless source's bits). The track that
  plays has it as `TrackInfo.Heard` (`App.spotifyHeard`, `heardOf`), which
  the quality of what plays hangs on too (`playsAs.heard`), so the badge,
  Track info and the quality sheet tell what Soloist reports, never what was
  chosen. `follow` has it worked out again as soon as Soloist tells another
  (`soloistHeardChanged`), not at the player's next look, a second on, and a
  `track_changed` to another track forgets the last one's until the snapshot
  after it (#1951).
- **Its sign-in.** Each start, Soloist tells it has no account while it
  signs in again with the one it keeps, 0.5 to 4 seconds on a home
  network. A track waits for it, up to 10 seconds from Soloist's start
  (`Session.Started`): one that ran longer without an account was never
  chosen. The manager keeps what MixMusic last saw (`SawSignIn`), for the
  settings' Spotify account row, whose connect button (`App.PairSoloist`)
  starts Soloist and waits for a Spotify app to choose it.
- **Its guide** (`client/soloistguide.go`, #1630) is a dialog over any
  page, of four steps made of the settings rows' parts: the key's field, the
  install, the pairing, whose one wait (`shell.soloistPair`) it shares with
  the Spotify account row, and the Lossless step, which reads the quality of
  what plays. Each step is done as `SoloistStatus` tells, so the guide has
  nothing of its own to keep. No event marks a sign-in Spotify refuses:
  Soloist ends, and the wait fails.
- **A track starts** with `set_volume` at the player's volume, on the
  settings' curve, then `play` with its URI, and counts as started once
  Soloist tells it plays it, or its copy for the listener's country, and
  that it moves. `State` tells that copy by the track's own ID, as the
  player knows it. A start into the track seeks after that: `play` takes no
  position.
- **The connection** is made beside the track that asks for it, without
  the device's lock: the settings, which let go of Soloist on the main
  thread, never wait for Soloist to start. The engine ends the wait of a
  track another one overtook (`connectEngine.plays`), which then sends
  nothing more, and leaves Soloist to the later one. A track still
  starting as the way to play changes loads again, the new way.
- **What it plays by itself.** `play` plays a track within its album, and
  Soloist goes on to the album's next by itself at the track's end; Spotify
  also resumes on a Soloist that starts what the account last played
  there. `follow` pauses what Soloist plays that MixMusic didn't ask for,
  and `State` then tells nothing, for the player to go on to its own next
  track. MixMusic pauses Soloist as it lets go of it (`Stop`), when another
  way to play Spotify tracks is chosen and as MixMusic quits.
- **Failures.** A track that doesn't start within 10 seconds, stands
  still for as long as Soloist says it plays, or stops as Soloist ends
  counts as a failure of that track: Soloist is restarted
  (`Session.Restart`), which counts nothing against its build, and the
  track starts again from where it was (`Player.HereFailed`). After three,
  the player plays it from YouTube Music and says why once. A refusal for
  want of the Spotify Connect sign-in isn't tried again.
- **One track at a time.** `play` takes one URI (`uris` resumes, it
  plays no list), and a track added to Spotify's queue stays there whatever
  MixMusic plays next, so the player tells Soloist each track as the one
  before ends: `ownSpotify.PlaysAhead` is false, and the engine moves on
  at once, without waiting for it to go on by itself.
- **Its use ends** 10 seconds after the player last used it, while it
  plays nothing: the player asks it what it plays all the while a track is
  there, paused too. `Manager` then ends it five minutes later.
- **Its sound** (#1635). `Manager.Audio` gives Soloist's start its
  `--audio-device`, `--exclusive` and `--volume-normalization`, from the
  settings (`soloistAudioOf`): the device while the system lists it, and on
  Linux only while PipeWire serves the sound, shared. `--exclusive` goes
  only where the device takes Spotify's 44.1 kHz to itself
  (`output.TakesExclusive`, on Windows): Soloist asks for the track's rate
  alone, and on a 48 kHz headset it played nothing ("WASAPI error (13):
  Could not negotiate a format", in its `--verbose` log). In Exclusive
  mode it holds the device while it plays and lets go of it 0.3 s after a
  pause, so the engine, loading a track, pauses it first and waits for it
  to tell it paused (`soloistPlay.yield`). A change of them
  (`soloistAudioKey`) that leaves the running Soloist outdated has
  `soloistPlay.anew` stop it, as Stop does, pause first, and the player
  play its track again from where it was (`HereFailed(nil)`): the next
  connection waits for the pause, and `Manager.Use` ends the outdated one
  before it starts the next.
