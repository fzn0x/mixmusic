# Phones and tablets

MixMusic is coming to iPhone, iPad, and Android phones and tablets (#2),
through [MyGo's support for phones](https://github.com/egoist/mygo/blob/main/docs/mobile/README.md):
the same Go code and the same windows, which MyGo draws with the GPU there
too. The 0.5.13 plan (#140) lists what phones still need. This page says
how MixMusic builds for them, and what its code does there.

## Building

- **Android**: the Android SDK, its NDK and a JDK from 17 on, on any
  system. `bun run build -- -platform android/arm64` builds an APK for
  phones and tablets, and `android/amd64` one for the emulator, both signed
  with the debug key, as `build/android/mixmusic-<version>.apk`. Android
  knows the app as `app.mixmusic` (`android.identifier`).
- **iPhone and iPad**: a Mac with Xcode. `bun run build -- -platform
  ios/simulator` builds the app for the simulator, which
  `xcrun simctl install booted build/ios-simulator/MixMusic.app` installs.
  A device needs a provisioning profile, as MyGo's docs say.

`bunx mygo doctor` says which of these tools a computer has, and how to get
those it lacks.

Go links for phones with their own C compilers (cgo): the NDK's clang, and
Xcode's. So only CI's jobs **Android** and **iOS** compile MixMusic for
them, on every pull request: Android's on Ubuntu, with the runner's SDK, and
iOS's on macOS. Their APKs and the simulator's app are the run's
`android` and `ios-simulator` artifacts, for testers. On a computer without
those compilers, `CGO_ENABLED=1 GOOS=android go list -deps ./...`, and the
same with `GOOS=ios`, check the files each build takes, without compiling
them.

## Releases

Each release has `mixmusic-<version>-android-arm64.apk`, for phones and
tablets with Arm64, which nearly all are: release.yml's Android job
builds it and signs it with MixMusic's upload key, the `ANDROID_KEYSTORE`
secret (CONTRIBUTING.md). Every APK must be signed with that key: Android
installs an update signed otherwise only once the user uninstalls the app,
and its data with it. So without the key the release has no APK, rather
than one of the debug key, and an APK of CI's, signed with a runner's
debug key, must be uninstalled before a release's installs. Android orders
updates by the version code, from the version: 0.5.13 is 513. Google
Play, and a download for iPhones, aren't part of 0.5.13: iPhone users
build from source.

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
| `internal/portal`: `background_linux` | `background_other` |
| `internal/app`: `processes_darwin`, with a private call of libSystem, which App Review turns down | `processes_other` |
| `internal/localfiles`: `watch_darwin`, with FSEvents | `watch_other` |
| `internal/diag`: `memory_darwin` | `memory_other` |
| the root package: `notch_darwin` | `notch_other` |

Their tests take the same constraints. Phones keep `watch_linux`, as
Android has inotify, `memory_linux`, which reads `/proc/self/statm`, and the
files for `unix`, whose calls phones have too.

## In the code

`runtime.GOOS` is `ios` on iPhone and iPad, and `android` on Android, so a
check for `darwin` or `linux` never takes a phone. `app.OnPhone()`
(`internal/app/phone.go`) tells whether MixMusic runs on a phone or a
tablet, for the windows to leave out what belongs to computers; tests set
`onPhone` to try what phones show.

`internal/audio/output` plays on phones through `internal/phoneaudio`, a
native module of MixMusic's own, in Swift and Kotlin, which only phones'
builds import ([the audio engine](audio.md)). The windows offer no choice
of output device on a phone (`onPhone` in the root package), whose system
routes its audio.

## Configuration

The `ios` and `android` sections of `mygo.config.ts` hold what phones need
from the start, so that each phone's task keeps out of that file:

- **iOS**: audio in the background (`backgroundModes`), both orientations
  on iPhones, local network access with its reason and Bonjour services, as
  on a Mac, and MixMusic's folder in the Files app.
- **Android**: the media playback service in the background
  (`FOREGROUND_SERVICE`, `FOREGROUND_SERVICE_MEDIA_PLAYBACK`, `WAKE_LOCK`),
  the songs on the phone (`READ_MEDIA_AUDIO`) and multicast DNS
  (`CHANGE_WIFI_MULTICAST_STATE`). MyGo declares the network and
  notifications itself.
