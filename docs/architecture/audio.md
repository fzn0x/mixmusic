# The audio engine

- **`internal/audio`** is MixMusic's audio engine: two decks, each a
  goroutine that reads a track, Opus in WebM with `webm` and `opus`, AAC
  in MP4 with `mp4`, `aac` and `resample`, or the AAC of a live stream's
  packed audio, its ID3 tags passed over, which has no length and can't
  seek, or a file of the music on this computer (`pcm.go`): FLAC with
  `flac`, Opus and Vorbis in Ogg with `ogg`, `opus` and jfreymuth/vorbis,
  MP3 with go-mp3, the delay and padding of its LAME tag dropped, WAV,
  AIFF and AIFF-C (`aiff.go`), and the ADTS frames of a `.aac` file
  (`adts.go`), each converted to the engine's rate and mixed down to stereo, and
  Apple Lossless in MP4 with `alac` (`alac.go`) and Opus in Matroska, as
  its first bytes tell, and decodes it into
  a ring the audio thread plays from, at the engine's rate, 48 kHz but
  with exclusive mode on (`rate.go`), each bringing a track to the level
  chosen, -14 LKFS at first, from the loudness its `Measured` source
  tells (Even loudness, `SetLoudnessLevel`): down for a louder track,
  and up for a quieter one, by 6 dB at most (`loudnessTrim`), from its
  album's loudness, which an `AlbumMeasured` source tells, while its
  `Cue.Album` has it play within its album, and gliding over a few
  seconds to a measure `SetMeasure` tells after the deck opened it
  (`albumloudness.go`, #923), and the
  preamp, equalizer, levelling compressor, volume and analyser of the web
  player MixMusic had, ported from Chromium's Web Audio, which they match
  sample for sample. Before the volume, a peak limiter of its own
  (`limiter.go`) holds every sample at or under 0.985 of full scale, of
  one gain for all the channels: it reacts on the sample that would pass
  the ceiling, with no look-ahead, so it delays nothing, lets go over
  80 ms, and leaves the samples as they are while it isn't cutting. A deck
  plays its track faster or slower at its own pitch by WSOLA
  (`stretch.go`), the waveform-similarity overlap-add of Verhelst and
  Roelands, between its ring and the mix; at 1× it plays the ring as it
  is, as a live stream always plays, with nothing ahead of its live edge
  to play faster. The six channels of 5.1 surround stretch alike, each
  window found on the mix of them all. A deck fails in the words of the
  web player's audio element, but a read of a `Local` source, a file on
  this computer or a download, that fails is the file's failure ("Can't
  read the file"), not the network's.
  A deck passes over the parts of its track the player tells the engine
  of by URL (`SetSkips`, `skip.go`), as the sponsor reads and intros
  SponsorBlock marks (#548), from its own position, on the audio thread:
  as it reaches one, it holds silent until the engine's loop seeks past
  it, so that a quantum of the part at most is heard, minimized or not.
  A deck that starts in one, as Load, Preload and Crossfade start a track,
  starts at its end, with no gap, and Load takes a preload that did; one
  that reaches a part that reaches within a second of the end ends there.
  A part marked on a track more than 2 s longer or shorter is left out,
  as is one under a second, and those that overlap or touch are joined
  (`Spans`). Each is passed over once a play, so that seeking back into
  one plays it, and the events hear of each (`SkipEvents`).
  A deck passes over the silences of its track as `SetSilence` asks
  (`silence.go`, #552), in the gate its goroutine writes its ring
  through, before the stretch: a frame is silent while every channel is
  under `automix.SilentLevel`, -50 dBFS, and of a silence of
  `automix.SilentFor`, a second, or longer, the gate keeps a quarter of a
  second at each side, holding back what follows the first until the
  silence lasted that long, and joins them by an equal-power crossfade of
  10 ms. The ring keeps where frames were dropped from it (`ring.drops`),
  which `heard` maps the time through, so the engine tells the track's own
  time, and `crossing` while the gate drops them, so its dry ring isn't
  buffering; `position`, which tells whether a preloaded track played, is
  the frames read. `SilenceAtEnds` passes over only the silence before
  the first sound and the one after the last, which a read ahead finds,
  in a goroutine of the deck's: through `Stretches` of what an `Ahead`
  source reads of what is on this computer, the bytes a `stream.Source`
  or a `sources.Reader` downloaded, or a file. A live stream plays every
  sample; `internal/app/skipsilence.go` gives the engine the setting, none
  while the computer follows a room's host.
  The sleep timer's fade (`fadeaway.go`, #594) is a gain of its own,
  after the volume: `FadeAway` takes it to silence on an equal-power
  curve, cos(πt/2), and holds it there, tracks that start meanwhile too,
  until `FadeBack`, so that the volume the user set never moves.
  A track Preload loads armed by its `Cue.Follow` follows the one that
  plays on the sample after its last one (`follow.go`, #600): as the
  active deck has played all it holds, its stretch too, or reaches the
  part that ends its track, the audio thread fills the rest of the quantum
  from the armed deck, at full level and with no fade-in, without
  allocating or waiting, and makes it the active deck. The loop then tells
  `Followed` (`FollowEvents`) in place of `Playing(false)` and `Ended`.
  With `Cue.Glide`, it starts at the loudness of the deck it follows and
  glides to its own. Preload of the track the idle deck holds takes a new
  cue alone, and Load, Crossfade, Stop and Unload disarm it. The stretch's
  windows stay within the track, whose end plays as it is.
  Crossfade starts the track from its `Cue.Start`, and with a `Cue.At`,
  as the track that plays reaches that frame, telling `Mixed`
  (`MixEvents`); a `Cue.Blend` shapes it a quantum at a time: a speed for
  the track fading in, the bass handed over through each deck's own
  filters, or a sweep. A crossfade with none of those, or a `Blend` that
  asks for none, fades the two by `fadeGains` (`fadecurve.go`): a sine in
  and a cosine out of the fade's progress, both scaled by one over the
  square root of their sum while it passes 1, so that unlike songs dip
  1.5 dB at most and alike ones rise 1.5 dB at most (#655). A seek ends a
  crossfade (`mix.go`, [automix.md](automix.md), #551).
  `MIXMUSIC_STRETCH_WAV=<dir> go test ./internal/audio -run StretchListen`
  writes the test files at each speed, to listen to. `Stretches`
  decodes stretches of a file as a deck plays them, from the frame a seek
  plays from, mixed down to mono, for measuring rather than playing:
  where a song starts in its music video, to time its lyrics (#565).
  `Samples` decodes the whole of a file at its own rate, converting
  nothing, for Track info's spectrogram (#1199).
  `MIXMUSIC_LIVE=1 go test ./internal/audio -run Live` plays songs of both
  codecs, and a 24/7 live stream, as the app finds them on YouTube,
  against ffmpeg's decode. `Probe` tells whether a deck plays a file, and
  how long, reading little of it, for the index of the music on this
  computer: of an MP3, the frames its Xing, Info or VBRI header counts,
  less its LAME tag's delay and padding, else its first frame's bitrate
  and its size. It decodes an MP3's first frames from where they start,
  past its ID3v2 tag, which a cover makes megabytes long (#1107). Where
  something else follows the tag, as zero padding outside its size or a
  second tag, the first frame is the first syncword in the next 64 KB
  whose frame the header of another follows, MP3's or ADTS's
  (`mp3gap.go`, #1116); a deck's go-mp3 reads the file from there, as if
  it started there. ADTS frames are a `.aac` file's, not a live
  stream's, when `Probe` or `Inspect` reads them, or a deck from a
  `Local` source:
  opening it reads the header of every frame, for its length, and keeps
  where every 32nd starts, to seek; one whose fill elements hold
  HE-AAC's SBR data plays at twice its core's rate, as its first frame
  tells `aac.ProbeConfig`, and so does an MP4 file of HE-AAC its config
  doesn't signal. With ffmpeg on the PATH, the tests play a file of each
  kind it makes against its decode.
  After the equalizer, `sound.go` runs the stages of #615: stereo width
  and crossfeed, on stereo alone, then mono and balance (`SetSound`),
  each gliding as the volume does and skipped while it rests at neutral;
  `headroom.go` sums the bands' response for Auto headroom's preamp
  (`Headroom`). `internal/app/sound.go` gives the engine what the
  settings say, Sound effects off making the equalizer flat and width
  and crossfeed neutral, and `internal/settings` keeps the user's
  presets (`Equalizer.Save`, `EncodePresets`).
  Between the equalizer and those stages, `echo.go` and `reverb.go` play
  the echo and the reverb of #546 (`SetEcho`, `SetReverb`), each at a wet
  and a dry level of its own (`MixLevels` gives both of a single mix), so
  that a sound mood (#547) can play the hall at its own: the echo a line
  of two seconds of six channels, a new delay fading in over the one
  before; the reverb four rooms, each a feedback delay network of sixteen
  lines, after Jot and Chaigne, mixed by a Hadamard matrix, with a
  low-pass in each line for the room's decay at the low and the high
  notes, a new room fading in over the one before. Both are skipped at
  neutral, keep no subnormal numbers, and allocate nothing on the audio
  thread: `SetEcho` and `SetReverb` make their lines as each is first
  turned on. A seek has their tails fade out (`cut`), an output that
  starts again forgets them (`stale`), and the engine keeps its output on
  while they ring (`ringing`). `Engine.shape` runs the stages after the
  decks' mix, which `BenchmarkEveryEffect` times with each of them on.
  `internal/app/reverb.go` gives the engine what the settings say, Sound
  effects off turning both off, and `internal/settings` keeps the room,
  the echo's preset and the mixes (`Reverb`, `Echo`, `EchoPresets`).
  The sound moods of #547 (`mood.go`) belong to a deck's track, as its
  speed does (`Cue.Mood`, `SetMood`): `tape.go` plays what the deck's
  stretch gives through a `resample.Converter` from the mood's rate to
  the engine's, a ratio of small numbers (`tapeRatio`) the same at any
  rate the engine plays at, its reels made off the
  audio thread for two channels and six (`tuneTo`). The pitch of songs
  (#652) is a mood's `Pitch`, which the player sets while no mood plays
  (`internal/player/pitch.go`): `tuneOf` makes the reels of the shift
  times the pitch, the deck's stretch plays slower by the reels' shift
  over the mood's (`slow`), and a live stream plays on the reels of the
  pitch alone (`keyed`), fading out and in as the shift changes, holding the deck's
  stretch under MaxSpeed over the shift (`tempo`), and counting what it
  holds back in where the deck is heard and in what it has left to play
  (`held`, `pending`), so that the next track follows on its last
  sample. Before the reverb, `Engine.moods` has the stages take the mood
  of the active deck's track, its hall in place of the room `SetReverb`
  set (`playRoom`), and runs `orbit.go`, 8D: Brown and Duda's spherical
  head on stereo, a delay of Lagrange's cubic and a head-shadow shelf on
  the ear turned from the sound, under a gain that keeps music's level;
  pairwise constant-power panning around the five speakers on 5.1. It
  stands still while the engine is paused, and fades over 50 ms.
  `TestOrbitLevel`, `TestTapeShiftsPitch` and the like test them with
  tones and clicks; `BenchmarkTape` and `BenchmarkOrbit` time them.
  Last, `correction.go` plays the correction of headphones of #616
  (`SetCorrection`), the filters of a ParametricEQ.txt, fading from one
  correction to the next, and skipped at none; `biquad.go` gives it
  shelves of a Q of their own, and low-pass and high-pass filters, as the
  Audio EQ Cookbook makes them. `internal/settings` reads the file
  strictly (`ParseParametricEQ`) and keeps the correction chosen
  (`Equalizer.Headphones`); `internal/autoeq` fetches AutoEq's index and
  profiles, as the list opens and a profile is picked, and keeps them;
  `internal/app/headphones.go` gives the engine the correction, and says
  why a file doesn't read in the windows' words.
  `internal/audio/output` plays it on the system's output, without cgo:
  through WASAPI on Windows, an Audio Queue on macOS, and PulseAudio,
  which PipeWire serves too, or ALSA on Linux. `Devices` lists the
  output devices (`devices.go` puts together what each system tells, so
  that tests give it what a system would), and a stream whose `Options`
  name one plays on it while it's there, checks every second that it
  still is, plays on the default device meanwhile, and tells `Moved`
  each time it moves. `internal/app/outputdevice.go` keeps the device
  Settings › Playback chose, opens the engine's outputs on it, has the
  engine open its output again (`Engine.ReopenOutput`) when the choice
  changes, and tells the windows when the device goes away and comes
  back. `internal/app/outputwork.go` opens it again beside the window
  that chose, which doesn't wait for the device, once for the choices
  made meanwhile, as they are when it runs. The player bar's device button and `outputChoices` and
  `outputMenu` in `client/outputdevice.go` show the choice.
  Exclusive mode (#658): a stream whose `Options` ask for `Exclusive`
  opens the device in WASAPI's exclusive mode (`exclusive_windows.go`),
  event driven, in the first of `formatsFor` its `Bits` the device
  takes, packs the floats it renders into the device's samples, dithering
  only those cut to 16 bits (`exclusive.go`, tested on every system),
  plays at the device's own volume, `IAudioEndpointVolume`, where its
  hardware has one (`SetDeviceVolume`; on Windows on Arm, whose floats
  Go's syscalls don't pass, a step at a time), and tells `Mode` how it
  plays, or why it plays shared. The engine's side is `exact.go`:
  `NewEngineOf` starts outputs with `OutputOptions`, which carry the bits
  of the track and the volume's gain and hear back what the output plays
  (`Played`); `SetExact` sets the stages that change the samples aside,
  opens the output for each track's bits, and keeps the engine's volume
  at full scale while the device plays it.
  On macOS and Linux (#659): `exclusive_darwin.go` takes a Mac's device
  in hog mode and sets its stream's physical format and its nominal rate
  to the first of `exclusiveRates` and `formatsFor` it lists
  (`listedFormat`, `choose`), reads them back, and plays the stream's
  Audio Queue on it, which plays on a device its process hogs;
  `exclusive_linux.go` opens a card's raw ALSA device (`rawCard`) with no
  resampling in the first of `rawFormats` it takes, else plays through
  the sound server on the same card (`cardSink`) or `plughw`, and says
  why with a `SoundServer` error, which also tells the rate a sink's card
  plays at (`/proc/asound`, `hwParamsRate`). Both play the volume on the
  device through `ownVolume` (`exclusive.go`), Windows' too: Core Audio's
  volume of the main element or each channel's, or the card's mixer.
  `restore.go` keeps what a stream changed on a device in
  `exclusive-devices.json` (`KeepRecords`, from `internal/app`) before it
  changes it, gives it back as the stream stops, as MixMusic quits
  (`Release`, from `flush`), and at the next start after a crash. A
  device that didn't take its level back as the stream stops
  (`volumeControl.restore`), as one unplugged, keeps its record (`letGo`),
  with the level it took last, read back (`setLevel`, `Left`), and the
  next give-back leaves a device whose level moved since as it is
  (`turned`).
  `DevicesFor` lists Linux's cards' raw devices while the switch is on.
  `MIXMUSIC_AUDIO=1 MIXMUSIC_HOG_DEFAULT=1 go test ./internal/audio/output
  -run TestHog` takes a Mac's default device in hog mode for a second,
  silent, and checks the crash's record; `-run 'TestRawStream|TestOpenRawNull'`
  opens each Linux card's raw device, and ALSA's null device as one.
  Each track at its own rate (#657): `Options.Rate` asks every output,
  on each system, for the rate of what render makes, which a shared
  stream has the system convert, and an exclusive one asks its device
  for, then for the higher rates of its family among `output.Rates`,
  then the nearest (`exclusiveRates`), telling `Mode.Rate`. While exact,
  `OutputOptions.Rate` is the track's own rate, and `Played.Rate` the
  one the output plays at, which the engine then plays at
  (`Engine.rate`, `rate.go`): `setRate` has its smoothers, filters,
  compressor, echo, rooms, orbit and the decks' stretches (`gridOf`,
  windows as long at any rate) follow it, and the analyser and the ring
  of what played last convert what plays back to 48 kHz, so that their
  bins and samples stay as plugins and song recognition read them. Each
  ring carries its rate; a deck decodes its track at the rate its
  `tuning` gives it, the engine's, or, while exact, the track's own when
  the output was asked for another (`track.retune` rebuilds the
  converter, a plain copy at the track's rate), and a ring of another
  rate, or a track the output opens again for (`misfit`), holds silent
  where it is and follows nothing. `report` has the output open again
  for it (`refits`): `restartOutput` lets the old one play out what it
  holds first (`drain`). `settings.SetAside` turns off
  what the player does to the samples (the crossfade, the speeds, the
  pitch and Keep the pitch, Skip silence, the sound mood), `internal/app/exclusive.go` opens the outputs so and keeps
  how the last one played, for its device and format, and the root
  package's `settings_exclusive.go` and `exclusive.go` show the switch,
  the parts it sets aside, faded, and Track info's Output device row.
  `MIXMUSIC_AUDIO=1 go test ./internal/audio/output -run TestExclusive`
  takes a device that isn't the default one to itself, if there is one,
  so as not to silence what the user hears, at 44.1 and 96 kHz too
  (`TestExclusiveRate`).
  `MIXMUSIC_AUDIO=1 go test ./internal/audio/output -run TestStream`
  plays on the default device by its ID, and on one that isn't there;
  on Linux it moves a stream between a null sink that `pactl` adds and
  takes away, and the default sink. On Windows it also hears
  what a process and its children play, through WASAPI's
  process loopback, and on macOS 14.2 and later what a process plays,
  through a Core Audio process tap: `internal/app`'s listener hears
  Spotify there, in MixMusic's webview or Spotify Soloist (by the PID of
  the one the player plays on), or the Spotify app on Windows,
  into a `Tap`, the analyser of the engine for audio outside it, which
  the visualizer, a moving cover that follows the beat (`Beats`) and the
  plugins' analyser read while Spotify plays. It
  hears only while they read it; on macOS, which asks the user once, the
  tap is of WebKit's GPU process ([Spotify here](spotify-here.md#macos)).
  `output.WatchOtherSound` (`othersound.go`, #670) tells the player whether
  another app plays sound: on Windows (`othersound_windows.go`,
  `sessions_windows.go`) it lists the audio sessions of the device in use
  and of the default communications device each second, and reads each
  active session of another process, outside the ones `Exclude` names,
  every 100 ms, keeping the highest peak of 250 ms: above 0.015, times the
  session's volume, and not muted, as the session's meter reads the stream
  before its volume and mute. `IAudioVolumeDuckNotification` tells when a call
  holds a communications stream. macOS and Linux (#671) tell an open
  stream, not a sound, as neither tells another app's level without
  recording it. On macOS (`othersound_darwin.go`) it lists Core Audio's
  processes each second, from macOS 14.2 on, and counts one whose
  `kAudioProcessPropertyIsRunningOutput` is 1, outside the ones `Exclude`
  names and macOS's services, whose executables are in
  `/System/Library/CoreServices`, `/System/Library/PrivateFrameworks`,
  `/usr/libexec` or `/usr/sbin`, all but `/usr/libexec/avconferenced`,
  which plays FaceTime's and Continuity's calls. Apple doesn't say from
  which version the property answers: `OtherSoundAvailable` asks it of
  MixMusic's own process, and the rows hide where it doesn't. No tap is made, so nothing
  is recorded and TCC asks nothing. On Linux (`othersound_linux.go`) a
  context of PulseAudio's asynchronous API, on a main loop of its own,
  follows the events of sink inputs, sinks and the server, and lists the
  sink inputs at each one and each second: one counts while it isn't
  corked and plays on the sink chosen, or the default one, unless its
  `application.name` is MixMusic's (`pulseApp`, the name all its clients
  give), it has no client, as a module's stream, its `media.role` is
  `event`, or `ExcludeApps` names its binary or application. One whose
  `media.role` is `phone` counts on any sink, as a call. Process IDs
  aren't used there: a sandboxed app tells the one it has in its sandbox.
  With no server, ALSA alone, `OtherSoundAvailable` is false.
  On phones and tablets it plays through `internal/phoneaudio`, a native
  module of MixMusic's own (#884): on iOS and iPadOS an `AVAudioEngine`,
  whose player node plays the periods, in the audio session of music, and
  on Android an `AudioTrack` of float stereo, for music. `phone.go` runs
  the stream as a desktop's runs, periods of 10 ms held 40 ms ahead, and
  its `Delay` is what the module holds and the system's latency;
  `phone_test.go` runs it with a fake of the module, on any system.
  `Devices` lists the phone, as its system routes its audio (`PhoneDevice`),
  and, on Android 14 and later, the USB audio devices plugged in, which an
  Exclusive stream plays to bit-perfect (#1198): the module's `Devices`
  lists each with the formats of its mixer (`AudioMixerAttributes`),
  `chooseUSB` picks one as `choose` does on computers, and `OpenDevice`
  asks Android's mixer for it (`setPreferredMixerAttributes`) and opens the
  `AudioTrack` in exactly its format, which `pack` packs the samples
  into. Its `Route` says whether Android took it, reads it back
  bit-perfect and routes the track to the device: `Mode` then tells
  `Exclusive`, with the device's volume, else an `AndroidMixer` error, for
  a device with no bit-perfect format, whose mixer plays the track's rate,
  or one Android declined, as during a call, which the stream asks for
  again later. As the device is unplugged, Android clears the format
  (`OnPreferredMixerAttributesChangedListener`): `Write` returns
  `ErrGone`, and the stream plays on the phone, at the same rate, and on
  the device again once `Devices` lists it; `Close` clears the format.
  `phone_usb_test.go` runs it all with a fake DAC. A DAC that Android
  lists no bit-perfect format for, as before Android 14, MixMusic drives
  itself (#1209), over Linux's usbfs, as Java has no isochronous
  transfers. The module's `USB` (`UsbAudio.kt`) lists the DACs of
  Android's USB host, has Android ask the user to allow MixMusic to use
  one, and opens it, claiming its audio interfaces from Android's own
  driver once Go read it (`Claim`), and releasing them AudioControl last
  (`Release`), apart from the close, so that Go asks the kernel on the
  descriptor still open which driver has each (`USBDEVFS_GETDRIVER`,
  `driverOf`); `usbdac.go` merges them
  with Android's devices, by Android's ID, as a choice made on Android 14
  saved it, found by either while the driver holds the DAC (`mergeDACs`,
  `sameName`, `remember`), holds one DAC while streams play to it and 3
  seconds after, and lets it go at once as MixMusic loses the audio
  focus (`dacHolder`), asks for it while the stream plays through Android
  (`ErrUSBAsking`, `ErrUSBRefused`), after 2 seconds on Android 14 for
  Android to list it, as first plugged in or again (`settling`), and
  takes Android's bit-perfect path once Android lists one, while it
  waits; reads its descriptors, speed and, on USB Audio Class 2, its
  clock's `RANGE`, picks the alt setting, rate and samples as `choose`
  does (`dacHold.choose`, with `usbaudio`'s `AltFor`, among the clock's
  rates on Class 2 and those each alt setting lists on Class 1, packets of
  1,023 bytes at most at full speed (`fitPackets`), and, at each rate, an
  alt setting that keeps the DAC's rate, in any format, among those whose
  samples hold the track's (`holdsTrack`), before an asynchronous one with
  no feedback endpoint, which `AltFor` takes last, played at the nominal
  rate (`unfed`), then so among those that round them), says why where the
  DAC tells its rate by implicit feedback, which the driver doesn't read
  yet and Android's mixer plays, where no other alt setting could play
  stereo (`ErrUSBImplicit`, `toldImplicitly`), says a DAC is in its
  configuration of Class 3 (`Config.Class3`), or runs at super speed, and
  sets the clock in alt setting 0 on Class 2, or on Class 1 the rate of
  the alt setting's endpoint once it's chosen, 50 ms after, read back
  where the DAC tells it (`setEndpointRate`). Why it can't play a DAC at
  all, of implicit feedback or in a configuration of Class 3, it keeps for
  the DAC's model, by its ID, idVendor, idProduct and class, so that a
  replug neither asks for it nor claims it (`never`), until MixMusic
  restarts or a stream asks for something else, as with Exclusive mode
  turned off and on (`letGo`). A failure lets the DAC go at once, and
  tries it again
  three times, the last with shorter URBs (`fail`, `dacRetry`), counted
  from a stream that played well for 10 seconds (`proven`). `usbdac_stream.go` sends 7 URBs of 4
  ms, of silence first, then from a ring of what the stream packs, at the
  nominal rate or as the DAC's feedback asks, on a thread of its own, and
  fails on a second with nothing through. `Mode.USB` tells Track info the
  USB Audio Class, and `Mode.Media` Android's media volume, which the
  stream plays at times the engine's. `usbdac_volume.go` plays both on the
  DAC where it has a volume of its own that works (`ownVolume`), and tells
  `Mode.DeviceVolume`, so that the engine plays at full scale and gives
  the stream the volume through `SetDeviceVolume`; `Mode.SamplesDown` says
  that the samples do a part of it. A goroutine of the stream's sets it
  (`dacVolume.run`), never above the level found (`dacUnit.levels`), and
  looks at it for as long as the stream plays (`dacVolume.check`), as
  some DACs turn themselves up, and the DAC's own knob may turn it down
  (`dacUnit.knob`). `letGoHeld` gives the level found back, and `restore.go`
  keeps it on disk until then (`usbRecord`), for a DAC plugged in since
  before, in the same configuration (`usbRecord.same`).
  `usbdac_giveback.go` hands the DAC back: before the first claim the
  record is on disk, with which audio interfaces Android's driver had then
  (`keepClaim`); once released, Android's driver has to have AudioControl
  and those again, or the DAC is claimed and released once more, and else
  Settings say to plug it in again (`handBack`, `NotGivenBack`); the
  record goes once Android has it back. A MixMusic killed as it held the
  DAC leaves the record, and the kernel binds no driver: the next start
  claims the DAC, sets its levels back and hands it back
  (`recoverDAC`, `KeepRecords`), under the records' lock, which a stream
  that takes a DAC waits for (`keeper.wait`), as two claims at once take
  the interfaces from each other; the claim waits for the record on disk
  (`keepClaim`). A DAC no music plays to is let go as the screen goes
  off, MixMusic is left, or swiped away: at once where no stream plays to
  it, as the stream stops where a paused one does, and, swiped away, the
  stream stopped first (`dacHold.stop`), half a second at most then
  (`WatchIdle`, `dacHolder.idle`). `UsbCalls.kt` pauses for a call that
  comes while a DAC is claimed and took no audio focus, by AudioManager's
  mode, read on a thread of its own (`CallWatch`), and a gap of over 2
  seconds in the URBs that come back is logged with the screen's state
  before and after (`gapTime`). Where Android lists a bit-perfect
  format, its path wins; on a failure the stream plays through Android
  and says why; as the DAC is unplugged, the stream ends interrupted,
  which pauses the music. `usbdac_test.go`, `usbdac_v1_test.go`,
  `usbdac_volume_test.go`, `usbdac_giveback_test.go`,
  `usbdac_recover_test.go` and `usbdac_phone_test.go` run it with fake DACs
  of Class 2 and 1, whose drivers bind as Linux binds them, and two real
  devices' descriptors, on every system.
  The windows offer the
  choice of device on a phone only while it lists more than itself, and
  look for the devices again as one is plugged in or out
  (`WatchDevices`, `followDevices`): never on an iPhone or iPad, whose
  system routes its audio. A phone call, or
  another app's audio, stops iOS's engine: the module's `Write` returns
  `ErrInterrupted`, and the stream's failure wraps `output.ErrInterrupted`,
  which `internal/app` passes on as `audio.ErrInterrupted`: the engine
  pauses with no error, telling the player why (`InterruptEvents`), and
  the next Play opens a new output, which the media session asks once the
  call ends (#888). A change of the route, as
  to headphones, stops the engine too: the module starts it again. MyGo's native
  modules are experimental: a release of MyGo may change the code it
  generates in `internal/phoneaudio`, so go.mod and bun.lock pin MyGo to
  one version, and a pull request that upgrades it passes CI's Android and
  iOS builds before it merges.
- **Drivers of audio interfaces** (#928): <img src="../trademarks/ASIO-compatible-logo-Steinberg-TM-BW.svg" width="120" class="trademark" alt="The ASIO Compatible logo. ASIO is a registered trademark of Steinberg Media Technologies GmbH.">
  On Windows, `internal/audio/output` plays through ASIO® drivers, as
  [Playing music](../playing-music.md#drivers-of-audio-interfaces) tells.
  `asio_windows.go` hosts a driver, a COM object of its own class, on an
  apartment of its own (`asio_apartment_windows.go`): a thread in a
  single-threaded apartment with a message loop, which makes every call
  of the driver and gives up on one after `asioCallWait`, taking the
  driver for hung until its thread ends. The stream renders blocks of
  the driver's buffer size into a ring, which the driver's buffer
  switches copy from (`asio_stream_windows.go`), and does what the driver
  asks for, as a reset, on the apartment. A driver loads once a process
  (`asioLoad`, `asio_load_windows.go`): the stream that plays on it and
  its own settings, its control panel (`ASIOPanel`,
  `asio_panel_windows.go`), share it, on its apartment, whichever loaded
  it first, and it is let go of once neither holds it, before the next
  load of it. The panel's call runs on the apartment, whose loop runs a
  panel of the apartment's thread that isn't modal; as ASIO tells no
  "panel closed", the panel holds the driver while its call hasn't
  returned, while a window of the process that wasn't there before shows
  (`processWindows`), on the apartment's thread or on a thread that
  showed none as the panel opened, as one the driver starts for its
  panel (ASIO4ALL 2.15 shows its dialog so, and returns at once), but not
  the app's own thread, so that a mini player opened meanwhile isn't
  taken for the panel, and two seconds after the call, for a window that
  shows late. The app's threads are those that had a window, shown or
  hidden, as the first driver of the process loaded, before it was made
  (`asioAppThreads`), as MixMusic's hidden window is from its start: the
  app's window, hidden to the tray as a driver loads slowly and shown
  again as its panel shows, isn't the panel's. A driver's thread may
  outlive the driver, as ASIO4ALL's panel's did across loads, and is
  never among them, nor is the first load's apartment's thread, which
  ends with it, and whose ID the system may give a driver's thread later.
  The watch can't tell one driver's panel from another's: while two
  drivers' panels show, as one chosen and opened after another's that
  still shows, the panel opened first holds its driver until the other's
  closes too, as the other's window is new to it, and the one opened
  later lets go of its driver once its own closes, as the first's showed
  as it opened; a window a thread started since shows, as a driver's
  message box, holds a panel's driver too. While a call of the
  panel may hold the thread, as a modal one does until the user closes
  it, the stream makes no call it waits for (`calling`): it plays on,
  leaves what the driver asked for until the call returns, doesn't take
  the driver for stalled, and Stop doesn't wait for the thread, whose
  teardown runs once the panel closes; a stream that would open the
  driver meanwhile plays on the default device with `ErrASIOPanel`, and
  one that would open another driver, whose slot the stream that stopped
  holds until then, with `ASIOPanelHeld`, which names the driver whose
  panel shows. A `controlPanel` call that hangs with no window looks the
  same as a modal panel, as nothing tells them apart: the stall check
  stays off, and the teardown waits, until MixMusic quits. A panel that
  is an app of the driver's own, another process, isn't seen: it is let
  go of after its two seconds, and with nothing playing the driver is
  released, which such an app doesn't need. `internal/app/asio.go` opens the
  panel of the driver chosen beside the windows (`Player.ASIOPanel`),
  and opens the output again once a panel closed while the default
  device plays in place of the driver chosen, that one or another. The
  tests run a fake driver in the test process
  (`asio_fake_windows_test.go`), never one of the system's, nor a window
  on a screen: the windows of a panel are the fake's, and the tests that
  list real windows show them on a desktop of their own, which no screen
  shows, on threads of the system's, as a driver's panel's on a thread
  it starts (`TestASIOPanelOnAThreadOfItsOwn`). ASIO is a registered
  trademark of Steinberg Media Technologies GmbH.
- **`internal/volume`** has the volume's curves, which Settings › Playback
  › Volume chooses between (#383): Natural, each tenth of the slider 6 dB
  down to -40 dB, and Linear, whose gain is the slider's position. The
  player keeps the position, as settings.json does whatever the curve
  (`Saved`, `Of`). The app gives the engine the curve
  (`Engine.SetVolumeCurve`, in `applyEngine`), Spotify's page in MixMusic
  the gain of the position on it (`hereDevice.gain`), and a Spotify
  Connect device the square root of that gain (`connectPercent`). As the
  curve changes, the player sends the device that plays the volume again.
- **`internal/audio/usbaudio`** is the start of MixMusic's own driver of
  USB DACs (#1209), for Android phones that list no bit-perfect format for
  a DAC. So far it holds what needs no device, in plain Go, which builds
  and is tested on every system. `Parse` reads the descriptors of a device
  of USB Audio Class 1 or 2, as usbfs gives them: each audio function's
  terminals, feature units and clocks, and each streaming interface's alt
  settings, with their format, their rates on UAC1, and their isochronous
  endpoint, its sync type and its feedback endpoint. `AltFor` finds the
  alt setting that plays a format at a rate, the rule `choose` in
  `internal/audio/output` is to try each by, in the order it tries formats
  and rates on computers: an asynchronous one with no feedback endpoint
  last, and none whose rate another endpoint may tell by implicit feedback
  (`Alt.Implicit`). `Config.Class3` tells a configuration that has an
  audio function of USB Audio Class 3, which it doesn't read. It builds
  the control requests that set and read the rate: UAC2's clock `CUR`,
  `RANGE` and `CLOCK_VALID` and its clock selector, and UAC1's endpoint
  rate. `Packets` paces the frames
  of each isochronous packet, at the nominal rate with its fraction
  carried, or at the rate an asynchronous DAC asks for, which `Feedback`
  reads in 10.14 or 16.16, shifted as the device needs. `Volumes` finds
  the volume a DAC has of its own for a stream: it follows the audio from
  each output back through the units to the stream, and gives the feature
  unit nearest each output. It gives none where an output has no volume, or
  where the descriptors don't tell, as that output would play at full scale
  whatever the others are set to. `Volume` reads its range, by UAC1's
  `GET_MIN`, `GET_MAX` and `GET_RES` or UAC2's `RANGE`, tries whether its
  levels move at all, and reads and sets them and its mute, through a
  `Control` that makes the requests. `LevelRange.At` rounds a level down to
  one of the DAC's steps, so that it plays no louder than asked, or at its
  quietest. Its tests read
  published `lsusb -v` outputs of four devices, in `testdata`, back into
  their descriptors. `internal/audio/output`'s driver plays through the
  usbfs transport (`usbdac.go`), of UAC1 and UAC2, plays the volume on
  the DAC's own (`usbdac_volume.go`), and hands the DAC back to Android
  (`usbdac_giveback.go`).
- **The A-B loop** (#921, `internal/audio/abloop.go`) repeats a part of the
  track that plays. `Engine.SetLoop(from, to)` seeks the active deck to A
  and gives it the decoder's loop that loop mixes use (`loop.go`): the
  decoder keeps the part's frames and the seam after them, and writes each
  pass into the ring, crossfaded over `seamFrames` (10 ms), so that the
  jump from B to A is made in the stream of samples, on the sample, not by
  the player's clock. The deck's heard position maps back into the part.
  A part longer than `MaxLoop` (3 minutes, whose frames would be kept in
  memory), and one the decoder can't loop (the track ends within the seam
  after B), is repeated as parts passed over are (`skip.go`): the audio
  thread holds the deck still at B and the engine's loop seeks it to A,
  which costs a gap. A seek into the part drops the decoder's loop, and the
  next jump from B restores it; so it is of a track loaded inside the part
  (`Cue.LoopFrom`), as the player does when the track goes on in other audio. `ClearLoop` drops the passes ahead with a
  seek. A deck with a loop never counts as played, so a deck armed to
  follow it (gapless) waits, and the player (`internal/player/abloop.go`)
  plans no crossfade or Automix while the loop is set, and clears it on a
  seek out of the part, Next, Previous or another track. It is not a
  new play: plays and scrobbles count by the track's entry, once.
- **`internal/audio/usbaudio/usbfs`** (#1209) is the transport of
  MixMusic's own driver of USB DACs, for a DAC that Android lists no
  bit-perfect format for, as before Android 14: Linux's usbfs, in plain
  Go, as Java has no isochronous transfers. `Open` takes the file
  descriptor of the device Kotlin opened. `Submit` copies a `Transfer`'s
  packets into a URB of the `Device`'s, in memory mapped off Go's heap,
  as the kernel keeps a URB's address until it is reaped and writes its
  results there then; `Reap` waits for the next, again when a signal
  interrupts it, and copies its results back, one goroutine at a time.
  `Close` discards the URBs in flight and unmaps them once each is back,
  or leaves them mapped for a later `Close`, while the descriptor is
  still open, if one isn't; a `Reap` called while `Close` reaps gets
  `ErrClosed` once `Close` has returned. Once a reap finds the descriptor
  closed (`EBADF`), the `Device` makes no more ioctls on its number,
  which may be another device's by then. `Control`, `SetInterface`,
  `Claim`, `Release` and `Speed` are its other ioctls, and an unplugged
  DAC's errors wrap `ErrGone`. The structures and ioctl numbers are the
  UAPI header's, for arm64, 32-bit arm and amd64: `abi_linux.go` checks
  every field's offset as the package builds for each, which CI's Go job
  vets for arm64 and arm. Its tests run on every system, over a fake of
  the ioctls.
