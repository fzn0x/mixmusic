# Song recognition

Identify a song (#637) names the song another app, MixMusic or a file
plays, or the room around the microphone (#638), through AudD or ACRCloud,
with a key each listener brings: MixMusic
owns no account with either, and sends nothing until the listener starts a
take. The [user's page](../identify.md) tells what it does.

## The parts

- **`internal/recognize`** speaks to the services and runs a take. `AudD`
  posts the clip to `https://api.audd.io/` as `file`, with `api_token` and
  `return=apple_music,spotify`, as [AudD's docs](https://docs.audd.io)
  describe its standard recognition; its errors are `error.error_code`,
  mapped as its Go SDK maps them (900, 901 and 903 a refused token, 902 no
  requests left, 611 busy, 300 too little sound). `ACRCloud` posts to
  `https://<host>/v1/identify` the clip as `sample`, with `sample_bytes`,
  `access_key`, `data_type=audio`, `signature_version=1`, a timestamp and
  the signature, the base64 of the HMAC-SHA1 of `POST`, `/v1/identify`,
  the access key, `audio`, `1` and the timestamp, a line each, keyed by
  the access secret, as [ACRCloud's reference](https://docs.acrcloud.com/reference/identification-api)
  signs; its status codes are those of its
  [error codes](https://docs.acrcloud.com/sdk-reference/error-codes)
  (1001 no result, 3001 and 3014 a refused key, 3003 the limit, 3015
  busy). A host must be one of `acrcloud.com` or `acrcloud.cn`.
- **`Client`** takes care of a service: one request at a time, a second
  apart; three tries on HTTP 429, after 2 then 4 seconds; the answers,
  a song or none, kept 5 minutes by the key and the clip; 8 seconds to
  connect and 20 in all, through a clone of `http.DefaultTransport`, whose
  proxy `internal/sysproxy` set. Sound whose RMS is under 0.0015 is never
  sent, and each clip is checked before it goes: a WAV file of 1 to 20
  seconds of 16 kHz mono 16-bit PCM. The answer's text loses its control
  characters and the marks that turn text around, and is cut to 240
  characters; a cover stays only over HTTPS on the service's image hosts
  (`mzstatic.com`, `scdn.co`), and a link on its own (`lis.tn`), or
  Spotify's, Deezer's or YouTube Music's of the IDs it names.
- **`Recording`** is a take's sound, which its source writes from its
  own goroutine: mixed down to mono and resampled to 16 kHz by the
  module's `resample`, the last 12 seconds kept. `Listen` asks at 4, 8
  and 12 seconds of it, each time with all of it, and stops at a match;
  sound that came before goes at once, as one try. A source that fails,
  or gives nothing for 6 seconds past a try, ends the take; one that
  ends, as MixMusic paused, is asked once with what it has. `Clips` asks
  of a file's parts in turn.
- **`internal/audio/output.CaptureSystem`** hears what the computer
  plays: on Windows the WASAPI loopback of the default render device
  (`system_windows.go`, beside the visualizer's process loopback); on
  macOS 14.2 and later a global tap
  (`initStereoGlobalTapButExcludeProcesses:` of no process), under the
  visualizer's permission (`system_darwin.go`); on Linux a record stream
  of PulseAudio's simple API on `@DEFAULT_MONITOR@` (`system_linux.go`),
  `ErrNoSoundServer` where no server answers; elsewhere `ErrNoLoopback`.
- **`internal/audio/output.CaptureMicrophone`** hears the microphone, in
  float32 mono at 48 kHz, as one more `Hearing`: on Windows WASAPI in
  shared mode on the default capture device (`eCapture`, `eConsole`) of
  the enumerator playback uses, through the process loopback's capture
  loop, asking `IAudioClient2::SetClientProperties` for
  `AUDCLNT_STREAMOPTIONS_RAW` where the device's
  `PKEY_Devices_AudioDevice_RawProcessingSupported` says it has a raw
  stream, and asking again without it where that stream doesn't start
  (`mic_windows.go`); on macOS an input queue,
  `AudioQueueNewInput`, of four buffers of 50 ms (`mic_darwin.go`); on
  Linux a record stream of PulseAudio's simple API on the default source,
  or ALSA's `default` capture device, `snd_pcm_readi`, where no server
  answers (`mic_linux.go`); on phones (#1305) `internal/phoneaudio`'s
  `Microphone`, an `AudioRecord` of float mono on Android
  (`Microphone.kt`) and the input node of an `AVAudioEngine`, tapped and
  converted to mono at 48 kHz, on iOS (`Microphone.swift`), whose
  samples `mic_phonehost.go` turns into float32 (`mic_phone.go`);
  elsewhere `ErrNoMicrophone`. On iOS the module takes the audio session
  for play and record while it hears, and gives it back as it closes.
  WASAPI's `E_NOTFOUND`, `AUDCLNT_E_DEVICE_IN_USE` and `E_ACCESSDENIED`,
  PulseAudio's `PA_ERR_NOENTITY` and `PA_ERR_BUSY`, ALSA's `ENOENT`,
  `ENODEV` and `EBUSY`, and an input queue's missing device are
  `ErrNoMicrophone`, `ErrMicrophoneBusy` and `ErrMicrophoneRefused`.
- **`internal/audio`'s engine** keeps the last 12 seconds it played,
  mono, as 16-bit samples, written in `shape` after the compressor and
  before the volume and the sleep timer's fade (`heard.go`). `Heard`
  reads them from a mark, so that a take reads what came since.
- **`internal/app/identify.go`** runs the takes: the key in the
  credential store (`secretStore`, as the scrobblers' keys), read once;
  the sources, with what MixMusic plays here paused while a take hears
  this computer, as the loopback can't leave MixMusic out, or the
  microphone, which would hear it, and played again as it ends; the history in `identified.json`; the track the
  card's actions use (Spotify's of the ID the service names, when Spotify
  tracks play from Spotify, else `internal/match`'s `Find` on YouTube
  Music); the tray's item and the global shortcut `identify.song`, whose
  take answers in a notification that opens the card.
- **`internal/app/identify_microphone.go`** runs a take of the
  microphone. Before the microphone opens, `microphone.go` checks
  its permission with MyGo's `permissionflow`: not asked yet, `Request`
  has macOS ask, with `NSMicrophoneUsageDescription` (`mygo.config.ts`);
  `Denied`, as macOS refused or Windows' consent store keeps it from
  desktop apps, is `ErrMicrophoneRefused`, and the sheet's **Open
  settings** is `permissionflow.OpenSettings`; Linux keeps none
  (`errors.ErrUnsupported`). Phones use the same: `permissionflow`'s
  native code asks `RECORD_AUDIO` on Android, with the manifest's
  permission, and the microphone on iOS, with `NSMicrophoneUsageDescription`
  (both in `mygo.config.ts`), and **Open settings** opens the app's page
  of the system's settings. A phone hears its
  microphone alone: its sheet has no picker of the source, and the take
  ends as the app goes to the background (`Power.OnSuspend`,
  `cancelMicrophoneTake`), but not while the permission's dialog covers
  the app. The
  signed macOS app has `com.apple.security.device.audio-input`
  (`packaging/macos/entitlements.plist`), without which the hardened
  runtime gives it a silent microphone.
- **The windows**: `identify.go` (the command, the search box's button,
  the sheet, its picker of the source, a drop-down, and the card),
  `identify_history.go` (Library › Identified) and `settings_identify.go`
  (Settings › Playback).

## Tests

The services' parsers read their docs' own examples, in
`internal/recognize/testdata`; their requests go to `httptest` servers,
and the ACRCloud signature is checked against one Python's `hmac` made.
`internal/app`'s tests fake the service and the capture, and keep the key
in memory: in a test binary the credential store is never asked
(`testing.Testing()`). `TestCaptureSystem` hears a tone at -100 dBFS
through the default device's loopback, on Windows with
`MIXMUSIC_AUDIO=1`. The macOS tap and the Linux monitor build on CI, but
no test runs them there. The microphone's takes are tested with a fake
microphone and permission: it opens once the permission allows it, and
closes on a song named, on Cancel and on silence. Each system's errors of
the microphone are tested as their codes. `TestCaptureMicrophone` opens
the real default microphone for a second, by hand alone, with
`MIXMUSIC_MICROPHONE=1`: CI has none, and macOS would ask.
