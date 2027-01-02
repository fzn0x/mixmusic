# The audio engine
<!-- docs: group=inside order=20 -->

MixMusic plays YouTube Music through an audio engine of its own, written in Go. This page covers its decoders, loudness, limiter, equalizer, reverb and echo, crossfade and Automix, speed, sound moods and 5.1.

The engine plays everything MixMusic plays itself: YouTube Music tracks
and podcast episodes, live streams, and Spotify tracks played from their
recording on YouTube Music. Spotify tracks that Spotify plays, in MixMusic
or on Spotify Connect, play in Spotify's own player instead, which the
engine's equalizer, crossfade and speed don't reach:
[how Spotify tracks play](spotify-playback.md) tells why. For the code,
read [the audio engine's part of the architecture](architecture/audio.md)
and [its codecs](architecture/codecs.md).

## Decoding

MixMusic decodes the audio YouTube serves it in Go, with decoders of its
own. It uses no FFmpeg and no codec of the system.

| Format | What YouTube uses it for | Decoder | Written from |
|---|---|---|---|
| Opus in WebM | almost every track | `opus`, a port of libopus 1.6.1's decoder | RFC 6716, with the updates of RFC 8251, whose test vectors it decodes as libopus does, bit for bit |
| AAC-LC in MP4 (format 140, or 141) | the few tracks YouTube has only in AAC, and most tracks with [Format](playing-music.md#audio-quality) on AAC | `aac`, derived from SharpJaad, the C# port of JAAD | ISO/IEC 14496-3; it decodes YouTube's AAC within about 136 dB of FFmpeg's decoder |
| AAC in HLS packed audio (formats 234 and 233) | live streams | `aac`, after the packed audio's ID3 tags | RFC 8216 |
| AC-3 and E-AC-3 in MP4 (formats 380 and 328) | the 5.1 surround mix some tracks have | `ac3` | ATSC A/52 and its Annex E, every channel layout and every tool; it matches FFmpeg's decoder to about 110 dB |

- **The containers** are read by `webm` (Matroska's EBML, seeking by the
  file's Cues) and `mp4` (ISO/IEC 14496-12, seeking by the sample table,
  the `sidx` or the `moof` boxes).
- **No added silence.** The decoders drop the samples an encoder puts
  before the music, as the Opus header's pre-skip and the MP4 edit list
  tell, so they add no silence before a track, and its times are exact.
- **What it doesn't play.** HE-AAC (format 139), which YouTube also
  serves, is never picked: a video in AAC alone plays its AAC-LC stream.
  HE-AAC files on this computer play. A track in no format the engine
  decodes fails, naming its format.

### Radio streams

The stream of an [internet radio station](radio.md) plays through the same
decoders, as it comes, with no length:

| Stream | Decoder | Notes |
|---|---|---|
| MP3 | go-mp3 | read from its first frame, past bytes a station sends before it |
| Ogg Vorbis and Opus | `ogg`, [jfreymuth/vorbis](https://github.com/jfreymuth/vorbis), `opus` | a station's mount chains a stream for each song, which the engine reads on into, taking each song's `ARTIST` and `TITLE` comments as what is on air; a drop that connects again starts the new connection's headers anew |
| AAC and HE-AAC in ADTS frames | `aac` | SBR and parametric stereo are found in the first frame, as for a .aac file |

- **Metadata.** The blocks of metadata a station puts every `icy-metaint`
  bytes are taken out before the decoder reads, and tell what is on air.
- **A live stream.** It can't seek or change speed, and has no Even
  loudness measure, as a live video's.
- **After a drop** the stream connects again and its bytes go on. Each
  connection's bytes are a stream of their own to the decoder, which
  starts at the new connection's first frame.
- **What it doesn't play.** Streams of HLS, FLAC, WAV, AAC in LATM and
  Ogg FLAC.

These decoders are Go packages anyone can import, documented on
[pkg.go.dev](https://pkg.go.dev/github.com/fzn0x/mixmusic): `opus`, `aac`,
`ac3`, `flac`, `ape`, `ogg`, `webm`, `mp4` and `resample`. Among the module's
other public packages are `lyrics`, which finds lyrics on Better Lyrics, Unison
and LRCLIB and reads TTML and LRC, and `brand`, MixMusic's logo and the
Discord status badges. They come under the same choice of licences as the
rest, with those of the code they derive from.


### Files on this computer

The [music on this computer](local-music.md) plays through the same
engine, from its files, which the engine tells apart by their first bytes:

| Format | Decoder | Notes |
|---|---|---|
| FLAC | `flac`, written from RFC 9639 | every frame and subframe kind, up to 8 channels and 32 bits; it decodes FFmpeg's FLAC as it was encoded, sample for sample, as the MD5 of its STREAMINFO checks; seeking by the SEEKTABLE, else by searching for frames |
| Monkey's Audio | `ape`, derived from Monkey's Audio's SDK | every compression level, of 16 or 24 bits, mono and stereo, sample for sample as FFmpeg's decoder; seeking by its table of frames, and then by decoding up to the sample, as a frame can't be entered partway: up to 27 seconds of sound at Insane |
| Opus in Ogg | `opus`, after `ogg`, written from RFC 3533 and RFC 7845 | mono and stereo; seeking by the pages' granule positions |
| Vorbis in Ogg | [jfreymuth/vorbis](https://github.com/jfreymuth/vorbis), after `ogg` | within about 109 dB of FFmpeg's decoder |
| MP3 | [go-mp3](https://github.com/hajimehoshi/go-mp3), of Hajime Hoshi | MPEG-1, 2 and 2.5 Layer III, to 16 bits, within about 80 dB of FFmpeg's decoder; the delay and padding LAME's tag tells are dropped, as FFmpeg drops them, so that an album plays without gaps |
| WAV | the engine's own | PCM of 8 to 32 bits, and floats |
| AAC in MP4 (`.m4a`) | `aac`, after `mp4` | AAC-LC, as YouTube's |

- **Any rate, any channels.** A file's audio is converted to 48 kHz by
  `resample`, or, with [Exclusive mode](#exclusive-mode) on, plays at its
  own rate where the device takes it, and more than two channels are mixed
  down to stereo, as ITU-R BS.775 mixes 5.1 down, scaled so that they
  don't clip.
- **The decoders MixMusic didn't write**, go-mp3's and Vorbis's, run
  guarded: a file made to break one fails as a broken file, and never
  stops MixMusic. Every reader of files, MixMusic's own and theirs, is
  fuzzed with broken files.

## Resampling

The engine plays everything at 48 kHz, the rate Opus decodes to, unless
[Exclusive mode](#exclusive-mode) is on. YouTube's AAC is at 44.1 kHz
(22.05 kHz for a live stream with data saver), so `resample` converts it:
a polyphase filter of Kaiser-windowed sincs, with exact coefficients for
each of its phases, 160 of them from 44.1 to 48 kHz. From 44.1 kHz, it
passes everything below 20 kHz untouched, within 0.001 dB, and keeps the
images and aliases it makes 100 dB below the sound.

With Exclusive mode on, the engine plays at the rate of its output, which
plays each track at the track's own rate where the device takes it: a
track at that rate isn't converted at all, as the converter passes it as
it is. A track the device can't take at its own rate is converted the
same way to the rate the device plays in its place, as cleanly as 44.1 to
48 kHz: from 44.1 to 88.2 kHz, it passes everything below 20 kHz within
0.001 dB, its images 100 dB down.

## What a track goes through

Each track plays on one of two decks, so that one can fade into the next.
In order:

1. **The deck** reads the track and decodes it into a buffer of about 1.4
   seconds of audio, passing over its long silences while
   [Skip silence](#skipping-silence) is on.
2. **Speed** stretches or squeezes it, at its own pitch, when it isn't 1×,
   and a **sound mood**'s tape plays it faster or slower, pitch and all.
3. **Even loudness** turns the track down when it is loud, or up when it
   is quiet, as below.
4. **The two decks are mixed**, which a crossfade moves from one to the
   other.
5. **The preamp and the equalizer** shape the sound.
6. **The echo**, then **8D**'s turn around the head, then **the reverb**,
   when they're on.
7. **Stereo width and crossfeed**, on stereo, then **mono and balance**.
8. **The correction of your headphones**, when one is chosen.
9. **Volume levelling**, when it's on, squeezes loud and quiet moments
   closer together.
10. **The limiter** holds every sample at or under 0.985 of full scale,
    whatever the steps before it added, as below.
11. **The volume** of the slider.
12. **The analyser** reads what you hear, for the visualizer and plugins.
13. **The output** plays it on your device.

Steps 5, 9, 12 and 13 are ports of Chromium's Web Audio, the biquad
filters, DynamicsCompressor and AnalyserNode of Blink, which MixMusic used
while it ran in a web view, before 0.5.0. They match Chromium sample for
sample, so MixMusic sounds as it did; the limiter leaves every sample it
isn't cutting as it is. Pausing and playing fade over 5 ms, so that they
don't click.

## The output on each system

The engine plays 32-bit float audio at 48 kHz on the system's default
output device, or at the rate its output asks the system for, as
[Exclusive mode](#exclusive-mode) asks for a track's own, which the
system converts to the device's own on a device it shares, in stereo, or
in 5.1 where the device has it, and follows
the default device when you change it. It renders 10 ms of audio at a
time, at most 40 ms ahead of the device. After a second of silence, as
when you pause, it lets the device go, so that the computer can sleep;
the tail of the reverb or the echo, while it sounds, isn't silence.
[Reverb and echo](#reverb-and-echo) tells how long a tail sounds.

[The output device](playing-music.md#the-output-device) of Settings ›
Playback has it play on another device. It plays there while the device
is there, and checks every second that it still is: once it's gone, the
engine plays on the default device and says so, and once it's back, the
engine plays there again. What the device held, 40 ms at most, is
dropped as the engine moves, and the track plays on from there. The
engine asks each device for 5.1 itself, so surround plays on the device
chosen as it does on the default one.

- **Windows:** WASAPI, in shared mode, with Windows converting to the
  device's own format, or, with [Exclusive mode](#exclusive-mode) on, in
  exclusive mode on the device chosen. The thread that renders the audio
  registers with Windows' multimedia scheduler, MMCSS, as Pro Audio (or
  runs at a higher priority where MMCSS isn't there), so the music
  doesn't stutter while a game or a browser keeps the computer busy
  (fixed in 0.5.2). The devices are the render endpoints that are
  active, by their friendly names, and the device chosen is its
  endpoint, by its ID. The output plays through an audio interface's own
  driver too, one built for Arm on Arm, alone, on the pair of its outputs
  chosen, falling back to the default device with why, as
  [Drivers of audio interfaces](playing-music.md#drivers-of-audio-interfaces)
  tells.
- **macOS:** an Audio Queue of Core Audio on the default output, or,
  with [Exclusive mode](#exclusive-mode) on, on the device chosen in hog
  mode. A 5.1 queue tells Core Audio its channel layout, which maps the
  channels to your speakers. The devices are Core Audio's devices with
  output channels that Sound settings shows, and a device chosen gets a
  queue of its own, by its UID.
- **Linux:** PulseAudio's simple API, which PipeWire serves too, or else
  ALSA's default device. PulseAudio and PipeWire move the stream when the
  default device changes; ALSA's stays stereo. The devices are the sound
  server's sinks, by their descriptions, or, without a sound server,
  ALSA's: each card's default device, its HDMI and S/PDIF outputs, and the
  devices of your own ALSA configuration. With
  [Exclusive mode](#exclusive-mode) on, each card's raw devices (`hw:`)
  are listed too, which MixMusic opens as they are.

Spotify tracks that Spotify's own player plays don't go through the
engine: in MixMusic, on Windows and macOS, its web view plays them on the
system's default device, whatever the device chosen, and on Spotify
Connect, the Spotify device plays them.

No C library is linked in: the output calls the system's audio libraries
while MixMusic runs.

### Exclusive mode

With [Exclusive mode](playing-music.md#exclusive-mode) on, on Windows,
the output opens the device chosen in WASAPI's exclusive mode (macOS and
Linux take it as the next sections tell): event
driven, a period of the device at a time (10 ms on most, from 10 to
50 ms), at the track's own rate, in 2 channels, or 6 where 5.1 plays
today, with no conversion by Windows. It asks for the track's rate
first; a device that doesn't take it gets the higher rates of the same
family, 88.2, 176.4, 352.8 and 705.6 kHz for 44.1 kHz, or 96, 192, 384
and 768 kHz for 48 kHz, and then the nearest of those ten standard
rates, which the engine converts the track to. At each rate, it asks the
device, in turn, for the narrowest
integers that hold the track's samples, as the file tells them (16 bits
for 16, 24 bits, in 32 or packed in 3 bytes, for 24), then wider ones,
then 32-bit floats, then 16 bits; a stream, whose samples are floats,
asks for floats first, then the widest integers. The engine renders
floats, which 16 and 24 bits hold exactly for a track of as many bits;
only samples cut to 16 bits are dithered, with noise of triangular
distribution of one step, and silence stays silent.

The next track at the same rate and the same bits follows on its very
next sample, as with Crossfade off. A track of another rate or other
bits than the output was opened for opens it again for its own: the
output plays out what it holds, the new track waits silent at its start,
and it plays from there once the device opened again, after a short gap.
YouTube's Opus plays at 48 kHz and its AAC (formats 140 and 141), which
[Format](playing-music.md#audio-quality) asks for, at 44.1 kHz,
unconverted. Without Exclusive mode, everything plays at
48 kHz, as before.

While it's on, the engine sets aside every stage that changes the
samples: the equalizer and those after it, Volume levelling, the
limiter, Even loudness and Automix's filters, and the player plays no
crossfade, no speed and no sound mood. Where the device has a volume in
its hardware (IAudioEndpointVolume), the engine plays at full scale and
the volume moves the device's: its level, in dB, is the volume's gain on
its curve, in the device's range and never above 0 dB, and never above
what it was as the output opens; the output gives the device its level
and its mute back as it closes, as MixMusic quits, and, after a crash,
as MixMusic starts next, from `exclusive-devices.json` in its data
folder, which keeps them before the output changes them. A device
unplugged as it plays keeps them there, with the level it took last,
until it's back, as the next output opens on it or MixMusic
starts next, on each system: one whose level moved since, turned by
its user or by the device itself as it got power again, keeps that
level and its mute. After a
fallback to shared mode, the engine's own volume takes over at once, at
the volume's level, never at full scale.

When the device takes none of the formats, another app has it to
itself, or its Allow applications to take exclusive control of this
device box is cleared, the output plays shared on the same device, from
its first buffer, and says why; where it can't play shared either, as
while another app has it, it plays on the default device, as for a
device that can't play. The render thread keeps its MMCSS Pro Audio
priority.

On macOS, the output takes the device chosen in Core Audio's hog mode,
which leaves its IO to MixMusic's process alone, and sets the physical
format of its output stream and its nominal rate, as Audio MIDI Setup
shows them, to the first rate and format of the same turns the device
lists, integers first, then floats, as on Windows, keeping its own
channels; it reads them back, waiting a second at
most for the device to switch. The Audio Queue then plays on it at that
rate, in the process that has it: Core Audio turns the queue's floats
into the device's integers, which a track of as many bits or fewer goes
through as it is. Where the device has a volume Core Audio sets, of its
main element or of each channel's, the volume moves it as on Windows.
Before it changes anything, the output keeps what the device had in
`exclusive-devices.json` in MixMusic's data folder, and gives it all
back as it closes, as MixMusic quits, and, after a crash, as MixMusic
starts next; hog mode goes with the process. A device another process
has in hog mode, one that lists none of the formats at any of the
rates, or one that doesn't play at the format it was given, plays
shared, and the output says why.

On Linux, the output opens a card's raw device, `hw:CARD=…,DEV=…`, with
no plug layer and no resampling, in stereo, at the first of the same
rates the card takes, in the first of the same formats it takes at it:
S16_LE, S24_LE (24 bits in the bottom of 32), S24_3LE or S32_LE, then
FLOAT_LE, as on Windows, and FLOAT_LE first for a stream; it reads back
the rate, the format and the channels it got. It opens without waiting, so that a card in use answers
at once: while PipeWire or PulseAudio has the card open, as
`/proc/asound` tells, the output plays through the sound server's sink
of the same card, else through ALSA's `plughw` of it, from its first
buffer, and says why. The card's mixer plays the volume where it has a
playback volume in dB (its Master control, else PCM, else the first),
and gets its levels back as above. A sink of the sound server plays
shared, at the track's rate, and the output tells the rate the card
under it plays at, from `/proc/asound`, as it changes: PipeWire switches
the card to the stream's rate where `default.clock.allowed-rates` lists
it.

On Android 14 and later, the output plays to a USB DAC chosen in Output
device through Android's own way for one app to play bit-perfect to a
USB device: it asks Android for the formats the DAC's mixer takes
(`AudioManager.getSupportedMixerAttributes`), picks among the
bit-perfect ones of two channels the first of the same rates and
formats as on Windows (Android's 24 bits are packed in 3 bytes), asks
for it (`setPreferredMixerAttributes`), and opens its `AudioTrack` in
exactly that format, routed to the DAC. It plays bit-perfect when
Android took the format, the mixer reads back bit-perfect, and the track
is routed to the DAC; Android then sets the DAC's own volume from the
phone's volume buttons, and the engine plays at full scale. A DAC that
lists no bit-perfect format gets a format of its mixer at the track's
rate, or the nearest, through Android's mixer, and the output says why,
as it does when Android declines, as during a call, which it asks again
for after 10 seconds, then twice as long each time, 5 minutes at most.
As the DAC is unplugged, Android clears the format, and the output plays
on the phone at the same rate, then on the DAC again a second after it's
back; it clears the format as it closes.

Where Android has no bit-perfect format for the DAC, as before Android
14, MixMusic plays to it through its own driver (#1209): Java has no
isochronous transfers, so Android's USB host asks the user to allow
MixMusic to use the DAC, opens it and claims its audio interfaces, and
the output sends the DAC's packets itself through Linux's usbfs, in plain
Go. It plays DACs of USB Audio Class 2 and of Class 1, as cheap dongles
and headsets often are, at high speed or at full speed. It reads the
DAC's descriptors, picks the format and the rate as on Windows among its
alt settings and, on Class 2, its clock's rates, or on Class 1 those each
alt setting lists, with packets of 1,023 bytes at most at full speed, so
24-bit stereo plays at 96 kHz at most there; it sets the clock, or on
Class 1 the rate of the alt setting's endpoint once it's chosen, and
sends 7 URBs of 4 ms, 224 packets at high speed or 28 at full speed,
under the 256 a phone stalled at, all at once of silence first, then
refilled from a ring of 80 ms, from a thread of their own at a raised
priority. Each packet carries the frames of its share of the rate, its
fraction carried to the next, or, for an asynchronous DAC, as many as its
feedback endpoint asks for, in 10.14 or 16.16. One with no feedback
endpoint plays at the nominal rate, as on Linux: at a rate, the driver
takes an alt setting with feedback, or one the DAC follows, before such a
one, first among those whose samples hold the track's, then among those
that round them. A DAC that tells its rate by what it records, as
implicit feedback, which the driver doesn't read yet, plays through
Android's mixer, and the output says why. The volume plays times
Android's media volume, which the volume buttons set and the output
follows. A DAC with a volume of its own, in the feature units on the way
to its outputs, plays both itself, and the samples reach it as they are
at any volume. The driver tries it first, as some devices list a volume
that does nothing, and turns the DAC down from the level it found it at,
the loudest it plays. Some go back to 0 dB at a new rate or at the first
packets, and the samples would play at full scale: so as each stream
opens, it sets the DAC's level, sends silence, sets it again once the DAC
played some, and sends samples once a look finds the DAC, playing on,
where it was set. It looks at the level for as long as the stream plays,
each second, and sooner after each change. A DAC louder than asked has
the samples turned down, then is set to what was asked again; the third
time, the samples play the volume from then on. A level the DAC's own
knob turned down is the user's: the DAC stays as much lower at every
volume, and as the driver lets it go. A goroutine of its own makes the
requests, as each may wait on the DAC, and passes over the volumes asked
for meanwhile. What the DAC doesn't do, below a step above its quietest,
which is silence on many, and silence, the samples do, gliding over 10
ms; the driver tries how wide that step is, as some work in coarser ones
than they tell. A few DACs known to tell a volume that isn't so, or to
lock up, keep theirs as it is. Where the DAC has no volume, or it fails,
they do it all, and the sound is bit-perfect with both volumes at full;
one that fails as it plays gets its level back only once the louder
samples written before have played, or, where it doesn't answer while it
plays, as the stream opens again. The level found is on disk before the
driver first changes it, with the DAC's path and how many times Android
has started, and goes back as the driver lets the DAC go, as Android's
own driver leaves a DAC at the level it's at; after a MixMusic that was
killed, the next start gives it back, unless the DAC was plugged in again
since. Until the user answers, and where the driver can't play to the
DAC, the output plays through Android's mixer, and says why. A stream
that fails, as one whose URBs stop coming back, or come back with nothing
through for a second, lets the DAC go at once, and the driver tries it
again after 0.3, 1 and 2 seconds, the last time with URBs of 1 ms,
counting from the last stream that played well for 10 seconds; then it
plays through Android until the DAC is plugged in again. As the DAC is
unplugged, the music pauses, as Android pauses it for headphones. The
driver holds the DAC for 3 seconds after a stream stops, for the next,
and lets it go at once for a stream that asks for something else and as
MixMusic loses the audio focus, and, while no music plays to it, as the
screen goes off, MixMusic is left, or swiped away, as some phones freeze
a paused app seconds later with the DAC still claimed: at once where no
stream plays to it; as the stream stops, a second into a pause; and, as
MixMusic is swiped away, the stream stops at once first. A call that
comes while the DAC is claimed and took no audio focus, as some phones
send none with a USB device plugged in, pauses the music all the same,
by Android's audio mode, a quarter of a second in; a call Android was in
already, as one the user plays music during, pauses nothing. As it lets the DAC go, it releases its streaming interfaces
before its AudioControl, on which Android's own driver binds, so that
Android plays to it again, and then asks the kernel which driver has
each, as Android tells apps nothing: AudioControl, and each interface
Android's driver had before the driver first claimed the DAC, which it
keeps on disk before that claim; the claim waits for that record to be
on disk. Where one isn't Android's, it claims them all again and releases
them, once; where one still has no driver, Settings say so under
Exclusive mode, until the DAC is plugged in again, given back, or played
to again, and where another app's own driver has one, the driver leaves
the DAC to it and says nothing. Where the system doesn't let an app ask,
the driver takes it as given back. A
MixMusic that was killed, or crashed, as it held a DAC left the DAC with
no driver, at its own level, as the kernel binds none as it releases a
dead app's: the next start finds the DAC by its record, still plugged in
since, in the same configuration, and, where MixMusic may use it still,
claims it, sets its level back, and releases it as above, without asking
the user; a stream that takes the DAC waits for that. The level goes
back once: the record keeps it no more after, so that a knob turned
since stays. Where a give-back released the DAC since its last claim and
the system doesn't let an app ask which driver has it, the start leaves
it to Android's driver, which may play on it. The driver logs a gap of
over 2 seconds in the URBs that come back as a stream plays, with the
screen's state before the gap and after, to find the phones that freeze
an app with the screen off.

## Even loudness

Settings › Playback › Sound › Even loudness, on by default, brings tracks
to one level, so that none jumps out: loud ones down, and quiet ones up by
6 dB at most. **Loudness level**, under it while it is on, chooses the
level.

- **Where the measure comes from.** YouTube measures the loudness of each
  video, the integrated loudness of ITU-R BS.1770 in LKFS, and its player
  API tells it with the video's streams. For a stream yt-dlp found, which
  doesn't carry it, MixMusic asks the player API for the measure apart.
- **Files on this computer.** A file's own tags tell first: ReplayGain's
  `REPLAYGAIN_TRACK_GAIN` and `REPLAYGAIN_ALBUM_GAIN`, in the Vorbis
  comments of FLAC, Ogg and Opus files, the TXXX frames of an MP3 file's
  ID3v2 tag, its APEv2 tag, and the freeform items of an M4A file, and an
  Opus file's `R128_TRACK_GAIN` and `R128_ALBUM_GAIN`. A gain is what
  brings the audio to a reference level, so the file's loudness is that
  level less the gain: -18 LUFS for ReplayGain 2.0, whose reference the
  first ReplayGain's gains were made to match, or the level a file's
  `REPLAYGAIN_REFERENCE_LOUDNESS` names, and -23 LUFS for the R128 tags,
  of 1/256 dB, on top of the Opus header's output gain, which the decoder
  applies. A file whose tags tell nothing MixMusic measures itself, by
  ITU-R BS.1770-4 and EBU R128: the K-weighting filter made for the
  file's own rate, blocks of 400 ms overlapping by 75%, gated at -70 LUFS
  and then 10 LU below the rest, and the true peak, interpolated four
  times as BS.1770-4's Annex 2 does. It measures EBU Tech 3341's test
  signals within 0.1 LU, and ffmpeg's measures of noise and tones within
  0.01 LU. A mono file is measured as it plays, in both speakers. The
  measures run in the background after each scan, one file at a time,
  paced to a third of a processor, on Linux and Android on a thread of
  lower priority, and only a file that changed is measured again.
  **Measure files' loudness**, under Even loudness, stops them. A file
  that plays before its measure is taken is measured first, at once,
  plays at its own level meanwhile, and glides to its level over a few
  seconds once measured.
- **Albums.** With **Keep albums' dynamics**, on by default under Even
  loudness, the songs of one album played in order, the one before or
  after each being the next of its album in the queue, take the album's
  loudness rather than their own: the album comes to the level as a
  whole, and a quiet song stays quiet within it. A file's album loudness
  is its `REPLAYGAIN_ALBUM_GAIN` or `R128_ALBUM_GAIN`, or, once MixMusic
  measured every file of the album, the loudness of all their blocks
  gated together, as if the album played whole. A song played alone, or
  of an album whose loudness isn't known, takes its own.
- **What it does.** A track louder than the level, -14 LKFS at first,
  YouTube's own target, plays turned down by the difference: a master at
  -8 LKFS plays 6 dB quieter. A quieter track plays turned up by the
  difference, by 6 dB at most: a recording at -17 LKFS plays 3 dB louder,
  and one at -22 LKFS 6 dB louder, at -16 LKFS. YouTube tells no peak
  level, and a quiet recording's loudest moments often come near full
  scale already: what turning it up takes past the ceiling, the limiter
  holds back (below). Loud masters are common, so many tracks play 4 to 7
  dB quieter than with it off, and quiet ones, as older and classical
  recordings often are, up to 6 dB louder.
- **Loudness level.** -20, -14 (the default), -11 or -7 LKFS, kept as
  `loudnessLevel` in settings.json. A lower level turns more tracks down,
  and further: at -20, a master at -8 LKFS plays 12 dB quieter. A higher
  one turns fewer down, and less, and more up: at -7, the same master
  plays 1 dB louder, and a recording at -16 LKFS 6 dB louder, by the same
  6 dB at most. Track info says how far Even loudness turns the track
  down or up, and names the level it used. The track that plays glides to
  the new level, as to any change.
- **When.** A track takes its level with its first sample, so it never
  starts loud; a later change glides. The next song of the same album,
  following on without a crossfade, starts at the level of the one before
  and glides to its own over a few seconds.
- **Offline.** MixMusic keeps the measures of the tracks you played in
  `loudness.json` in its cache folder, so cached and downloaded tracks
  keep their level without the network.
- **Not measured.** Live streams have no measure, and play at their own
  level, neither turned down nor up, as do files too short or too quiet
  to measure. Spotify tracks that Spotify plays keep Spotify's own
  loudness.

**Volume levelling**, the switch below it and off by default, is
different: a compressor that squeezes loud and quiet moments closer
together as they play, and lifts quiet recordings. It starts at -24 dB,
with a knee of 24 dB, a ratio of 4 to 1, an attack of 10 ms and a release
of 250 ms, the settings of the web player MixMusic had.

**The volume slider** has even steps of loudness: each tenth of it is
6 dB, down to -40 dB, and one press of the volume keys is about 3 dB.
That is the Natural curve of Settings › Playback › Volume, the default.
On Linear, the gain is the slider's position itself, so that its middle
is -6 dB, where Natural's is -30 dB. Spotify's own player in MixMusic
plays at the gain of the same curve, and a Spotify Connect device gets
the square root of that gain as its volume, as MixMusic has always sent
it. The slider keeps its position as the curve changes, and so does
settings.json, whose `volume` is the square root of the position's gain
on Natural, whatever the curve.

## The limiter

A peak limiter holds every sample the engine plays at or under 0.985 of
full scale, about -0.13 dBFS. It comes after the equalizer, the echo, 8D,
the reverb, the stages after them, the correction of your headphones and
Volume levelling, and before the volume, so it catches what any of them
adds: a quiet track that Even loudness turns up, an equalizer's boost, an
echo's repeats, or two songs overlapping in a crossfade. The volume then
turns down what it lets through, so it cuts the same at any volume.

- **At once.** It reacts to a peak on the very sample that would pass the
  ceiling, rather than looking ahead, so it delays nothing: the clock,
  synced lyrics and the picture of music videos keep their time.
- **Letting go.** A cut lets go over 80 ms, along a smooth curve that is
  flat at both ends: the gain barely moves between the peaks of a loud
  passage, and is back at 1 80 ms after the last cut. A track turned up
  keeps its punch, and the gain doesn't flutter into a crackle.
- **Untouched otherwise.** While it isn't cutting, every sample at or
  under the ceiling passes as it is, bit for bit: a track that needs
  nothing sounds exactly as it did before the limiter.
- **5.1.** The six channels share one gain, so that a cut keeps the
  balance of the mix.
- **On the audio thread.** It works in the engine's quanta of 128
  frames and allocates nothing, a few microseconds at most of each
  quantum's 2.67 ms. Exclusive mode sets it aside, with every stage that
  changes the samples.

Tests play sines, square waves and bursts at full scale and 6 dB past it,
and a crossfade of two loud songs, at 44.1, 48 and 96 kHz and on 5.1, and
no sample passes the ceiling.

## The equalizer

Settings › Playback › Equalizer has ten bands, each from -12 dB to +12 dB
in steps of half a decibel, and a preamp, from -30 dB to +12 dB. The
lowest band, 32 Hz, is a low shelf, the highest, 16 kHz, a high shelf,
and the eight between are peaking filters at 64, 125, 250, 500 Hz and 1,
2, 4 and 8 kHz, with a Q of 1.1. Choosing a preset turns the equalizer
on; moving a band makes it Custom.

| Preset | 32 | 64 | 125 | 250 | 500 | 1k | 2k | 4k | 8k | 16k |
|---|---|---|---|---|---|---|---|---|---|---|
| Flat | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| Bass boost | +6 | +5 | +4 | +2 | 0 | 0 | 0 | 0 | 0 | 0 |
| Bass reducer | -6 | -5 | -4 | -2 | -1 | 0 | 0 | 0 | 0 | 0 |
| Treble boost | 0 | 0 | 0 | 0 | 0 | +1 | +2 | +4 | +5 | +6 |
| Treble reducer | 0 | 0 | 0 | 0 | 0 | -1 | -2 | -4 | -5 | -6 |
| Vocal | -2 | -1 | 0 | +2 | +4 | +4 | +3 | +1 | 0 | -1 |
| Spoken word | -6 | -4 | -1 | +1 | +3 | +4 | +4 | +2 | 0 | -3 |
| Acoustic | +3 | +2 | +1 | +1 | +2 | +1 | +2 | +2 | +2 | +1 |
| Classical | +3 | +2 | +1 | 0 | 0 | 0 | -1 | -1 | +1 | +3 |
| Dance | +6 | +5 | +2 | 0 | -1 | -2 | -1 | +1 | +3 | +4 |
| Electronic | +5 | +4 | +1 | 0 | -1 | +1 | 0 | +1 | +4 | +5 |
| Hip-hop | +6 | +5 | +2 | +3 | -1 | -1 | +1 | -1 | +2 | +3 |
| Jazz | +3 | +2 | +1 | +2 | -1 | -1 | 0 | +1 | +2 | +3 |
| Metal | +4 | +3 | +1 | -1 | -2 | 0 | +2 | +4 | +4 | +3 |
| Piano | +1 | +1 | 0 | +2 | +3 | +1 | +3 | +4 | +2 | +2 |
| Pop | -1 | 0 | +2 | +3 | +3 | +1 | 0 | 0 | +1 | +1 |
| R&B | +4 | +6 | +4 | +1 | -2 | -1 | +2 | +2 | +3 | +3 |
| Rock | +4 | +3 | +2 | 0 | -1 | 0 | +2 | +3 | +4 | +4 |
| Live | -2 | 0 | +2 | +3 | +3 | +3 | +2 | +1 | +1 | +1 |
| Late night | +4 | +3 | +1 | 0 | 0 | 0 | 0 | +1 | +2 | +3 |
| Lo-fi | -3 | 0 | +3 | +4 | +2 | 0 | -2 | -4 | -6 | -8 |
| Small speakers | -8 | -4 | +3 | +3 | +1 | 0 | 0 | +1 | +2 | +2 |
| Warm | +3 | +3 | +2 | +1 | 0 | 0 | -1 | -1 | -2 | -3 |

The gains are in dB. The equalizer shapes only what the engine plays.
Spotify's own player, in MixMusic or on Spotify Connect, can't be changed
by any app, as [Spotify notes](https://support.spotify.com/us/article/equalizer/):
use a system-wide equalizer for it.

**Auto headroom**, on by default, sets the preamp to the peak of the
bands' summed response, the gain of all ten filters together, plus 0.5
dB, as a cut, rounded down to a tenth of a decibel: no frequency comes
out louder than it went in. The peak is looked for at 0 Hz, 96 points to
an octave from 5 Hz to 24 kHz, and each band's own frequency. Bass boost
gets a preamp of -7.2 dB, all ten bands at +12 dB one of -21.8 dB,
and bands that only cut get none.

**Simple mode** sets the ten bands from three sliders. Each band takes a
share of Bass, Mid and Treble, the three shares adding up to 1, so that
the three at one gain make the bands flat at it:

| | 32 | 64 | 125 | 250 | 500 | 1k | 2k | 4k | 8k | 16k |
|---|---|---|---|---|---|---|---|---|---|---|
| Bass | 1 | 1 | 0.8 | 0.4 | 0.1 | 0 | 0 | 0 | 0 | 0 |
| Mid | 0 | 0 | 0.2 | 0.6 | 0.9 | 1 | 0.8 | 0.4 | 0.1 | 0 |
| Treble | 0 | 0 | 0 | 0 | 0 | 0 | 0.2 | 0.6 | 0.9 | 1 |

Turning simple mode on finds the three whose bands come nearest the ones
set, by least squares, to the half decibel.

### Balance, mono, crossfeed and width

After the equalizer, the engine runs four stages of its own:

- **Stereo width** scales the side signal, (L − R) / 2, by the width, from
  0 to 2. Above 1 it turns the mid signal, (L + R) / 2, down by as much
  instead of turning the side up, so that no sample goes past the larger
  of the two it came from.
- **Crossfeed** mixes into each side the other's copy through a one-pole
  low-pass at 700 Hz, 4 samples late, about 0.3 ms with the low-pass's
  own delay, and takes the side's own copy, as late, out of it, by the
  same share: at 100%, the copy plays 4.5 dB below the side at the low
  notes. What plays alike on both sides comes out as it went in. This is
  Bauer's crossfeed for headphones, as bs2b's default makes it.
- **Mono** moves each side to their mix.
- **Balance** turns the side away from where it leans down, linearly: at
  -40, the right plays at 60%.

On 5.1, mono and balance take the front and the surround pairs, and leave
the centre and the subwoofer; width and crossfeed are skipped. Sound
effects off has the equalizer glide flat, and width and crossfeed to
neutral, keeping their settings. Each stage glides to a new setting with
the volume's time constant, 20 ms, and is skipped once it rests at
neutral, so that the samples come out as they went in.

### Headphones

**Headphones**, in Settings › Playback › Equalizer, corrects the sound of
your headphones with a profile of
[AutoEq](https://github.com/jaakkopasanen/AutoEq) or a ParametricEQ.txt
file (#616). It runs as a stage of its own after balance, on every
channel, the six of 5.1 too, whether the equalizer and Sound effects are
on or not.

- **The preamp**, in dB, then **up to 20 filters**, in order, each with
  its own frequency, gain and Q: peaking (PK), the equalizer's own
  filter; low and high shelves (LSC and HSC), half way at their
  frequency, of the Audio EQ Cookbook's with a Q of their own, a Q of
  0.707 being the equalizer's shelves; and low-pass and high-pass (LP
  and HP), the cookbook's, which fall 12 dB an octave.
- **None**, the default, skips the stage: the samples come out as they
  went in.
- **A new correction**, as from None to a profile or from one profile to
  another, plays beside the one before for the volume's glide, 20 ms of
  time constant, about a quarter of a second in all, the new one fading in
  as the other fades out, so that it doesn't click. A change asked for
  meanwhile follows once it ends.

The list is AutoEq's `results/INDEX.md`, on raw.githubusercontent.com:
fetched the first time the list opens, kept in the data folder's
`autoeq`, and checked again a week later at the earliest, with its ETag,
for which GitHub sends it again only once it changed. A profile's
ParametricEQ.txt is fetched when it is picked, and kept beside it, never
fetched again. The correction chosen is kept in `settings.json`, under
`equalizer.headphones`, with its filters, so that it plays without the
network. Nothing else is sent, and no key is needed. MixMusic ships no
profile: each comes from AutoEq when you ask for it.

A ParametricEQ.txt, AutoEq's or one of Import file…, is read strictly:

- `Preamp: -6.1 dB` lines, which add up, and filters, as
  `Filter 1: ON PK Fc 105 Hz Gain 5.5 dB Q 0.70`, whose number may be left
  out and whose parameters may come in any order. Filters that are `OFF`,
  or of the type `None`, blank lines, and comments, from `#`, are left
  out. PEQ reads as PK, and LPQ and HPQ as LP and HP.
- A frequency from 1 Hz to 22,000 Hz, a gain, and the preamp, from -30 dB
  to +30 dB, and a Q from 0.01 to 100. LP and HP may leave out their Q,
  0.707 then, and take no gain.
- A decimal comma reads as a point, and a frequency of three decimals, as
  `1.000`, in thousands, as Equalizer APO reads them.
- Any other line, as Equalizer APO's `Channel:` or `Device:`, which
  change what the filters after them do; another type of filter, as the
  shelves set by their corner, LS and HS, band-pass, notch, all-pass or
  IIR; a width in octaves, `BW Oct`, or a slope, as `LSC 12 dB`; more
  than 20 filters, or none: each stops the file, which changes nothing,
  and says which line, and why.

## Reverb and echo

**Reverb** and **Echo**, in Settings › Playback beside the equalizer
(#546), play after the equalizer, the echo first, so that its repeats
sound in the room. Each has a wet level, of the effect, and a dry level,
of the sound as it came, kept apart: the **Mix** of Settings sets both,
the wet at sin(πm/2) and the dry at cos(πm/2) of a mix m from 0 to 1, a
crossfade of equal power, so that the two, mostly unlike, keep the
loudness. At 100%, the effect plays alone.

Each room is a feedback delay network, after Jot and Chaigne: sixteen
delay lines, of prime lengths spread geometrically from 700 to 2,900
samples, 15 to 60 ms, times the room's size, mixed each pass by a 16 by
16 Hadamard matrix, so that the tail is dense within a few passes. The
left comes into the even lines and the right into the odd ones, after
the pre-delay and four all-pass filters of Schroeder's a side, at the
delays of Dattorro's, which smear the sound before it enters. Each line
has a low-pass of its own that sets how much a pass along it falls: by
60 dB in the room's reverb time at the low notes, and in its share of it
at 4 kHz, and more above, as walls and air take up the high notes. At a
wet level of 1, a room plays white noise as loud as it came in, within
half a decibel.

| Room | Reverb time | At 4 kHz | Pre-delay | Size |
|---|---|---|---|---|
| Small room | 0.6 s | half of it | 5 ms | 0.32 |
| Hall | 2.4 s | half of it | 25 ms | 1 |
| Plate | 1.8 s | 0.85 of it | 10 ms | 0.5 |
| Large space | 4 s | 0.4 of it | 40 ms | 1.5 |

The reverb times are the 60 dB fall of the sound once it stops, measured
at the middle notes; the tests measure each room's from its impulse
response, by Schroeder's backward integration, within 10% of its own.

**The echo** repeats each channel after its **Time**, from 20 ms to 2 s
by 10 ms, and feeds each repeat back into its line at the **Feedback**'s
share, from 0, a single repeat, to 90%, so that the repeats always fade.
Its presets: **Slapback**, one repeat 120 ms later, at a mix of 30%;
**Quarter note**, repeats every 500 ms, a quarter note at 120 beats a
minute, fed back at 30%, at 25%; and **Long tail**, every 750 ms, fed
back at 60%, at 30%. Moving a slider makes the echo Custom.

- **No clicks.** The levels and the feedback glide as the volume does, at
  20 ms of time constant. A new room fades in over the one before, both
  playing for about a quarter of a second, and a new time of the echo
  fades in over the one before, read from the same line, so that the
  pitch never bends. A room, or the echo, that starts from silence takes
  its input over 5 ms, so that a sound already playing doesn't start it
  with a step.
- **Off is off.** Off, at a mix of 0, or while Sound effects is off, the
  levels glide to the dry sound alone, and the stage is then skipped: the
  samples come out as they went in.
- **Tails.** A seek fades the tails out over the next 2.7 ms and forgets
  them, and so does playback stopping, or a pause long enough for the
  output to stop, so that an old tail never sounds as play resumes. A
  change of track lets them ring out, and the output stays on while a
  tail sounds above -100 dBFS. What the effects keep is set to 0 below
  10<sup>-20</sup>, so that a tail fading into silence never reaches the
  subnormal numbers that slow a processor down.
- **5.1.** The echo repeats each of the six channels on its own. The room
  hears the five main channels mixed down to two, as the engine's
  default downmix mixes them, the bass channel left out, and plays on the
  front pair and the surround pair, each its own outputs of the network,
  unlike each other; the centre and the bass channel take the dry level
  alone, so that a voice in the centre stays clear.
- **Cost.** With every effect on, a block of 128 frames, 2.7 ms, renders
  in under 2% of its time on stereo and 3% on 5.1, on a recent desktop
  processor, and allocates nothing: `go test ./internal/audio -bench
  EveryEffect` shows it. The lines, about 390 KB for the four rooms and
  2.3 MB for the echo, are made as each effect is first turned on.

Like the equalizer, they shape only what the engine plays: they don't
reach Spotify played by Spotify, or a cast device.

## Crossfade and the next track

**Crossfade**, in Settings › Playback › Sound, overlaps tracks by up to 30
seconds, in steps of half a second, 61 positions; at 0, the default, it is
off.

- The next track starts on the other deck while the one playing fades
  out: one goes down and the other up, over the seconds you set, and the
  middle of the fade keeps its loudness (below).
- **A fade that keeps its loudness.** The track fading out follows a
  cosine of the fade's progress and the one fading in a sine, so that two
  unlike songs keep the same power all through, where gains in straight
  lines sag 3 dB halfway: halfway, each plays at 0.71, and the two keep
  their full loudness. Two alike songs add their samples rather than
  their powers, and rise by up to 3 dB halfway. Where two loud songs
  overlapping pass full scale, [the limiter](#the-limiter) holds them
  back, so neither is scaled down for it. The gains move a quantum of 128
  frames at a time (`fadeGains`, `fadecurve.go`; Automix's blends on the
  beat follow the same curve). Pause and play fades, and each deck's
  Even loudness level, stay as they were.
- **Half seconds.** settings.json keeps the whole seconds in `crossfade`,
  as an older MixMusic reads them, and the exact value in
  `crossfadeExact`, as 2.5. Which of the two was set last decides when
  they differ: the file after a downgrade and a change there has the
  whole seconds right.
- **Long fades.** A fade of 30 seconds needs nothing more of the decks:
  each decodes ahead of the audio thread into a ring of 1.4 seconds,
  whatever the fade's length, and the next track's stream is found a
  second into the one playing and its audio fetched ten seconds in, long
  before a fade that starts with 30 seconds of the track left, which
  needs a track of more than 90 seconds. A test plays fades of 2.5, 12
  and 30 seconds through the engine and measures their loudness.
- **Past the silence.** Once the end of the track playing and the start
  of the next are measured (below), the fade ends where the track falls
  silent, a second or more under -50 dBFS, or has faded out, 30 dB under
  its loud level, and the next starts after the silence it opens with. A
  fade never passes over more than 12 seconds of audible music, nor
  starts the next track past a quarter of its length. Until both are
  measured, it starts as before.
- A next track whose audio comes late holds the fade, a live stream's
  too: the one playing keeps its volume until the audio is there, then
  the next fades in from silence, over the seconds you set or what is
  left of the one playing, if less. With under half a second of it left,
  or once it ended, the next track starts at full volume. The engine
  checks for the audio every 2.7 ms, and holds the fade the same way when
  the next track's audio runs out midway.
- A pause during the fade holds it, however long: played again, both
  tracks go on from where they were.
- The seconds are those you hear: at 2×, a fade of 5 seconds starts 10
  seconds of the track before its end.
- A track doesn't crossfade when it is no longer than three times the fade,
  when it or the next is a podcast's episode, while you cast, or when
  Spotify plays it.
- **Keep albums gapless**, on by default, plays the songs of one album
  straight on, as without a crossfade: both have the same album ID, which
  tells its service, the next comes right after the one playing in the
  queue's own order (with Shuffle on, the order from before it), and
  neither is the radio's. Tracks that tell their track and disc numbers
  (Spotify's, a YouTube Music album page's rows and a file's tags) must
  follow on the disc, or go from the last of one disc to track 1 of the
  next. A Spotify track played from YouTube Music joins only when both
  recordings are songs, not music videos. The player decides again at
  each time the engine tells, every 250 ms, until the fade would start.
- A pause in a track's last seconds holds: the next track doesn't fade in
  behind it. Played again, it fades while there's time, or the next one
  starts as it ends.

**Without a crossfade**, the next track starts on the sample right after
the last one of the track before, with no silence and no fade-in, at any
speed and in every format the engine plays: there is nothing to set.
That holds with Crossfade off, between the songs of an album that Keep
albums gapless plays straight on, and wherever a track ends without a
crossfade, so music that runs on, as a live album does, never stops at a
track change.

- **Ready before its turn.** A second into a track, MixMusic finds the
  next one's stream, and ten seconds in, it fetches its audio and decodes
  its start on the other deck, armed to follow the one playing. As that
  one has played all it holds, its speed's stretch too, the engine fills
  the rest of what it renders from the other deck, at full level, and
  makes it the one that plays. The app, the media controls and Discord
  see one track change, as after a crossfade. On a metered connection,
  unless Fetch ahead on metered connections is on, nothing is fetched
  ahead, and the next track loads as the one before ends.
- **What disarms it.** A change to the queue, Shuffle or Repeat, a next
  track newly passed over, or a move to a cast device: the next track
  that plays then starts as below. A speed changed meanwhile reaches the
  next track too.
- **Songs of one album** under Even loudness: the next one starts at the
  level of the one before and glides to its own over a few seconds, so
  that the album doesn't step in level.
- **As before**, a next track whose audio wasn't fetched in time loads as
  the one before ends, and starts once it has, and so do live streams and
  podcast episodes, which are never fetched ahead, tracks on a cast device
  and tracks Spotify plays. While friends listen to a room you host, the
  next track waits for them, as it always has.
- **The ends of tracks.** The decoders drop the samples an encoder adds
  at both ends of a track, as its file tells them, and YouTube's Opus
  files tell their ends to the sample. A few of YouTube's files start
  with up to 20 ms of near silence of their own, which plays.

### Automix

**Automix**, a switch in the Crossfade row, off by default, blends each
song into the next on the beat, with **Longest blend** beside it: 4, 8
(the default), 16 or 32 bars, and **Match keys**, off by default. The
slider's seconds become the fade of the songs it can't blend so, or 6
seconds at 0.

- **Measured on your computer.** MixMusic reads the last 70 seconds of
  the song playing and the first 45 of the next, only from what is
  downloaded of them (a file, a download, the offline cache, or the bytes
  already fetched to play them), so it never fetches more. It keeps a
  small envelope of them, never the whole decoded song, and finds their
  tempo, from 40 to 220 BPM, guarded against half and double tempo, their
  beats and downbeats, each with a confidence from 0 to 1, where the sound
  starts and ends, and their key, one of 24, from the notes heard. A
  minute of audio takes a fraction of a second. What it found is kept in
  `mixpoints.json` in the cache folder, 2,500 songs at most. The song
  after the next is measured too, from its start, when its audio is on
  the computer already.
- **Beat-matched** when both songs' beats are clear (0.55 or more) and
  the next song reaches the tempo of the one ending by playing up to 10%
  slower or 25% faster, after halving or doubling its tempo. Only the
  next song is stretched, at its own pitch, and it glides back to your
  song speed over 8 seconds once the blend ends. It comes up without its
  bass, which hands over from one song to the other at 200 Hz in half a
  beat, near 70% of the blend, never past 85% or 6 seconds in; then the
  song ending fades out.
- **On the beat** when either song's beats are clear enough (0.2 or
  more): the blend starts on a beat of each, each at its own tempo, the
  song ending riding a low-pass filter from 7 kHz down to 300 Hz while a
  high-pass on the next one opens. Otherwise, the songs fade evenly.
- **Whole bars.** The blend fills whole bars of the song ending, at least
  4 beats and 4 seconds, and the longest blend at most, from a downbeat
  or the line of an 8-bar phrase. Matched, the two songs' beats keep
  within 10 ms of each other: the engine starts the next song within a
  quantum (2.7 ms) of the frame the player names a few seconds ahead,
  and the speed's stretch looks for its windows within 7.5 ms of where the
  speed puts them, rather than 15.
- **Loop mix** when both songs' beats are clear but too far apart in
  tempo to match, such as 95 and 125 BPM. The song ending hands over to
  a loop of 4 bars without singing from the last 60 seconds of its sound,
  or of 2 bars, or 1, when no 4 clean bars are there, and the next song
  comes in on a loop of its own from its first 45 seconds, its bass cut
  by 18 dB with a low shelf at 200 Hz. A bar is without singing when the
  synced lyrics have at most 3% of it sung, in no run over 0.2 seconds,
  or when the lyrics mark the song as instrumental; a song whose lyrics
  tell neither gets no loop mix. Both decks play at one tempo, which
  glides from the one song's tempo to the other's, as you hear them at
  your song speed, by 2.5 BPM a bar at most, over 2 to 24 bars, halving or
  doubling counting: so a pair 60 BPM or more apart gets the blend on the
  beat instead. The blend takes 4 bars for the next song to enter, the
  glide, 2 bars for the song ending to leave, draining through a
  high-pass that rises from 20 Hz to 1.5 kHz as the next song's bass
  comes back, and 2 for the next song to settle; it then plays on from
  the end of its loop at your song speed. Whether a pair gets one is
  settled before the mark on the seek bar shows, and it plays as marked.
- **Loops on one clock.** Each deck's decoder keeps the frames of its
  loop as it decodes them and writes the loop's passes into the deck's
  buffer, so that the audio thread plays them as any other frames: each
  pass after the first starts on the frames past the loop's end and
  crossfades into its own start over 10 ms, so the seam has no click,
  and the frames past the loop follow the last pass as they would the
  first. A quantum at a time, the engine counts the blend's beats from
  the song ending's loop as it plays, and sets each deck's speed for its
  beats to go at the blend's tempo. The next song enters on a bar line of
  the other's loop, at its frame within the quantum, once half a second
  of its audio is there, or up to a quarter of a beat after it, from as
  far into its own loop: until then the song ending loops on, for 30
  seconds at most, then falls back to a plain fade. Once in, the next
  song is held to the other's beats, making up for how far it is off over
  half a second, up to 2% faster or slower, and both decks' stretches,
  the song ending's from when the blend is scheduled, look for their
  windows within 3 ms of where the speed puts them: the
  beats keep within 10 ms of each other at any song speed, in any sound
  mood. The time heard counts the loop's passes as the loop's own time,
  so the clock and synced lyrics go back with each pass.
- **Keys and voices.** Keys that clash, both clear (0.25 or more),
  shorten the blend to 8 beats. With **Match keys** on, the song ending
  moves its pitch instead, by 1 or 2 semitones toward the next song's
  key, the fewest that keep them from clashing, as the blend starts, at
  its tempo, and the blend keeps its length: its tape plays faster or
  slower by the pitch, as a sound mood's does, within a cent of it, on
  the [pitch](#pitch) of songs, and its stretch slower or faster by as
  much, so that its beats stay where they were. Keys more than 2
  semitones from any that fits, or songs on different sound moods'
  tapes, blend as without it. The synced lyrics of both songs tell when
  each sings: when both sing through over 30% of the blend, up to 3
  other exits are tried, and one is taken only if it halves that.
- **What stays as before.** Songs under 45 seconds, and songs not
  measured yet, fade as with Crossfade. Episodes, live streams, cast
  devices and tracks Spotify plays never crossfade. While friends listen
  to a room you host, whose blends wait for them, there is no loop mix. A
  pause holds a blend, and a seek or Next ends it: the song ending goes,
  and the next plays on at its own speed, out of its loop.

## Speed, at the track's own pitch

Settings › Playback › Speed sets the speed of songs and, apart, of
podcasts' episodes, from 0.2× to 3× in steps of 0.01. The speed button by
the player, the mini player's menu and the command palette change it too.

The engine changes the speed without changing the pitch by WSOLA, the
waveform-similarity overlap-add of Verhelst and Roelands (1993). It cuts
the audio into windows of 20 ms, half a window apart in what you hear.
Each window is taken from about where the speed puts it, within 15 ms
either way, at the place that best continues the window before it, so
that their overlap adds up in phase rather than smearing. At 1× the track
plays as it is, with nothing in between. The six channels of 5.1 are cut
at the same places, so they stay together. The windows stay within the
track: its last 50 ms at most play as they are, so that it ends on its own
last sample, rather than fade into silence, and the next one follows on.

The clock, the seek bar and synced lyrics keep the track's own time.
Spotify's players and live streams keep their own speed, and the speed
button is dimmed for Spotify's, its speed for a live stream's.

## Pitch

The pitch of songs (#652), from 24 semitones down to 12 up by 0.05,
plays at any speed, on the tape of [the sound moods](#sound-moods): the
stretch plays the song at its speed divided by the pitch's ratio, and the
tape restores the speed as it moves the pitch, so that 2 semitones up at
1.5× stretches to 1.336× and plays on a tape at 1.122×. The stretch so runs
from 0.1×, a fifth of a song's speed an octave up, to 12×, three times it
two octaves down, and holds up to 8,192 frames, as far ahead as 12×
reaches. A live stream's speed stays at its own: its stretch plays at the
pitch's inverse, its tape at the pitch, and it takes no mood's tape.

The tape's rate is a ratio of small numbers to 48 kHz, the nearest to
the pitch asked of all whose converters keep their coefficients within
270 KB: within 960 phases, or fewer as a tape playing faster needs a
longer filter. Every pitch of the setting, at every speed, plays within a
tenth of a cent, and within a cent with Keep the pitch off. The stretch
plays at the rate the tape took, rather than the one asked, so that the
tempo, the clock and synced lyrics don't move at all. A whole Hz, or 100,
would leave a pitch two octaves down several cents off, or need
megabytes.

At 1× and 0 semitones a deck plays its buffer as it is, sample for
sample. A new pitch while a song plays fades the tape out and in over
5 ms, as a mood does. With **Keep the pitch** off, the speed plays on the
tape alone, as a record's does, and the pitch on it: 0.5× plays the
stretch at 1× on a tape at 0.5×, an octave down, by resampling alone.
While a sound mood plays, its tape sets the pitch. Episodes, and what
Spotify's players and cast devices play, take no pitch.

## Skipping silence

Skip silence (#552), in Settings › Playback › Speed, has the deck pass
over a track's long silences as it decodes them, before anything else
the track goes through: what is silence doesn't change with the speed,
Even loudness, the equalizer or the volume. [Playing
music](playing-music.md#skip-silence) tells what it does for you.

- **Silence** is a stretch where every channel of every sample stays
  under -50 dBFS, the level under which Automix takes the ends of songs
  for silence. Automix measures that level over 10 ms of the song; Skip
  silence tests each sample's peak instead, so no sample above it is ever
  dropped.
- **The gate.** A silence plays its first quarter of a second as it
  comes; the deck holds back what follows until the silence has lasted a
  second, then plays it as recorded if the sound came back sooner. Of a
  longer silence, it keeps the last quarter of a second before the sound
  comes back, or before the track ends, and drops the rest. The two sides
  are joined by a crossfade of 10 ms, on an equal-power curve, so a
  silence of any length sounds as half a second.
- **Crossing.** What is dropped passes as fast as the deck decodes it,
  40 times as fast as it plays or more: a desktop computer decodes Opus
  hundreds of times as fast. The deck's buffer plays what it held
  meanwhile and may run dry, which shows no buffering.
- **Time.** The buffer keeps where it dropped frames, so that where the
  deck is heard, which the clock, the seek bar, synced lyrics and an
  episode's resume take, stays the track's own time, and jumps forward
  over a cut. A seek starts the gate over where it lands.
- **At the start and end only.** The silence before the first sound is
  held back as any when the deck decodes the track from its start. For a
  later one, once its first quarter of a second played, the deck reads
  ahead in a second decoder of its own, in the file or in what was
  downloaded of the stream, never past it, as a read past what came would
  move the download there. When the silence lasts to the end, the deck
  passes over the rest of it; until then, and when the audio it needs
  hasn't come, which it tries again 2 seconds later, it plays as
  recorded.
- **What keeps every sample.** A live stream, as it plays as it's
  broadcast, and a guest of a listening room, which keeps in step with
  its host. A cast device and Spotify's players play the audio
  themselves.

## Sound moods

A sound mood (#547) plays songs as Slowed + reverb, Nightcore or 8D;
[playing music](playing-music.md#sound-moods) tells what each sounds like
and where to choose it. Off, the engine plays as it did before the moods,
sample for sample: each stage of them is skipped.

**The tape.** Slowed + reverb and Nightcore play a deck's track on a tape
at 0.85× and 1.25×, after the stretch that plays it at its speed, so that
its pitch moves with its tempo, 2.81 semitones down or 3.86 up, as a tape
played slower or faster moves it, and the speed set moves the tempo
alone. The tape is a converter of [the resampler](#resampling): at 0.85×,
the stretch's frames are taken as 40,800 a second and played at 48,000, at
1.25×, as 60,000. Its converters, one for stereo and one for 5.1, are made
as the track loads or the mood changes, not on the audio thread, and a
mood that comes or goes while the track plays fades the tape out and in
over 5 ms each way, rather than click. The tape plays no faster than 3×,
the speed a deck's buffer is made for: under Nightcore, the stretch slows
to 2.4× at most. A live stream plays no mood's tape, as it comes only as
fast as it's broadcast, though it plays [the pitch's](#pitch). Where the track is heard counts what the tape holds back,
a few milliseconds, so the clock and synced lyrics stay true. Under a
mood, Automix plans its blends as heard: the speed a blend plays the next
song at, for its beats to meet those of the song ending, is a speed under
the tape, both songs on the same one, and a blend that waits for its
frame starts as the song ending reaches it, as heard.

**The reverb.** Slowed + reverb and 8D play the hall of
[the reverb](#reverb-and-echo), at a wet level of 50% and a dry one of
80%, and of 22% and 91%: while the track that plays has one of them, its
hall takes the place of the room set in Settings, gliding as a new room
does, and gives way back as it goes. Between two tracks, the mood stays,
so that its tail rings out.

**8D** turns the sound around the head, once every 3 to 30 seconds, after
the echo and before the reverb. For headphones, a spherical head after
Brown and Duda (1998) keeps each ear's own channel: the ear turned from
the sound hears it later, by Woodworth's path around a head of 8.75 cm,
up to 0.66 ms as the sound passes beside it, through a fractional delay of
Lagrange's cubic, and through the head's shadow, a shelf that turns at
1.25 kHz and takes the highs down to Brown and Duda's gain at its angle,
the most 60° to the side. The ear turned to the sound hears it as it is.
A gain that follows the shadow keeps the level of music, whose power
spreads evenly over its octaves, within 1 dB around the circle. On 5.1,
the left and the right of the sound turn around the five speakers, 60°
apart as the front speakers are, each played on the two speakers beside
it at a constant power; the subwoofer stays. One turn serves both decks
of a crossfade, carries on into the next track and across a seek, and
stands still while the music is paused; 8D fades in and out over 50 ms.

The stages allocate nothing on the audio thread, and run in a small part
of a block's time: on a desktop processor, about 7 µs a block of 128
frames for the tape and 3 µs for 8D, of the 2.7 ms the block lasts.

## Surround sound

Some tracks on YouTube Music have a 5.1 surround mix beside their stereo
one, in AC-3 or E-AC-3. While one plays, a 5.1 button shows by the player,
which plays the surround mix from where the stereo one was. "Play 5.1
surround when a track has it", in Settings › Playback › Sound and off by
default, keeps the choice for later tracks. [Data
saver](playing-music.md#data-saver) sets it aside. Finding the mix takes yt-dlp
and a JavaScript runtime: [where the audio comes from](streams.md#surround-mixes-and-what-they-need)
tells why.

- **On a 5.1 device**, the six channels play as they are: left, right,
  centre, LFE and the two surrounds, which go to side speakers where the
  device has them, else to rear ones. On Windows, a device whose speakers
  have a centre, an LFE and a pair of surrounds; on macOS, a device of
  six output channels or more; on Linux, a PulseAudio sink with them.
- **On headphones or two speakers**, the engine mixes the six channels
  down to stereo the way the track's own stream asks, by the LoRo downmix
  of ATSC A/52, section 7.8: the left output takes the left channel, the
  centre at its mix level and the left surround at its mix level, and
  the right output the same of the right.
- **The mix levels** come from the stream: the centre at -3, -4.5 or
  -6 dB, the surrounds at -3 or -6 dB or left out, and a stream may also
  carry levels meant for this downmix, from +3 dB to -6 dB in steps of
  1.5 dB. An E-AC-3 stream without them takes the middle levels of
  AC-3, the centre at -4.5 dB and the surrounds at -6 dB. The gains are
  scaled down so that neither output can overload, and the LFE is left
  out, as the standard allows, unless an E-AC-3 stream gives its level.
- **Stereo tracks**, while the setting is on, play on the front left and
  right speakers of a 5.1 device.
- **Offline**, a track plays its stereo audio: downloads keep stereo
  only. The offline cache keeps a surround mix beside the stereo audio of
  the tracks it played in 5.1.

## The visualizer

The now playing page draws the spectrum of what plays as 48 bars over the
foot of the cover, in the accent colour, and plugins read the same
analyser through `api.player.analyser()`. It is the Web Audio
AnalyserNode of the web player, ported: a Blackman-windowed FFT of 256
samples (128 bands), with a smoothing time constant of 0.8, from -100 to
-30 dB. It hears the
mono mix of what plays: the average of left and right, and of 5.1, its
stereo downmix at the standard's levels without the LFE, so a track draws
alike either way.

Spotify plays in Spotify's own player, which the engine never hears. On
Windows 10 build 20348 and later, MixMusic hears it anyway, in MixMusic's
own web view or in the Spotify app on this computer, through Windows'
process loopback, which hears one app and its children alone. On macOS
14.2 and later, it hears Spotify in MixMusic through a process tap of
the part of macOS that plays MixMusic's web views. It hears only while the
visualizer, a [moving cover that follows the
beat](look-and-feel.md#the-now-playing-ground) or a plugin shows what it
hears, and analyzes that audio in memory: it never records or sends it.

- **On a Mac, macOS asks first.** The first time one of them would
  hear Spotify in MixMusic, macOS asks whether MixMusic may record what
  other apps play: that is how macOS names hearing another app. Allow it,
  and the visualizer moves. Refuse it, and the visualizer stays flat for
  Spotify, and the cover moves evenly; allow it later in System Settings ›
  Privacy & Security › Screen & System Audio Recording, then play the
  track again.
- **Before macOS 14.2,** MixMusic can't hear Spotify, and the visualizer
  stays flat for it.

Where MixMusic can't hear what plays, as on a Spotify device elsewhere,
the visualizer draws nothing, and the log says why.

## What Identify a song hears

[Identify a song](identify.md) hears sound to send, unlike the
visualizer, and only during a take you start: up to 12 seconds of it go,
as a WAV file of 16 kHz mono, to AudD or ACRCloud, the service of your
key, and nothing else, nor at any other time.

- **What MixMusic plays.** The engine keeps the last 12 seconds it
  played, mixed down to mono, in memory alone: after the equalizer and
  the sound effects, before the volume and the sleep timer's fade, so
  that a song muted or played quietly is heard alike. It takes about a
  megabyte, once something played, and is never written to disk nor sent
  but by a take. Spotify, as it plays its own tracks, never reaches it.
- **This computer's sound.** On Windows, the loopback of the default
  output device, which hears every app, MixMusic and its web view too: so
  MixMusic pauses what it plays for the take, and plays it again after.
  On macOS 14.2 and later, a global tap, which hears every process, under
  the same permission as the visualizer's tap. On Linux, a record stream
  of PulseAudio's, or PipeWire's PulseAudio server, on
  `@DEFAULT_MONITOR@`, the monitor of the default output. Each gives
  float32 stereo at 48 kHz, which a take mixes down to mono and resamples
  to 16 kHz with the engine's own resampler.
- **Microphone.** The system's default input device, opened as the take
  starts and closed as it ends (`output.CaptureMicrophone`): on Windows,
  WASAPI in shared mode on the default capture device, its raw stream
  where it has one; on macOS, an input queue beside the output queue; on
  Linux, a record stream of PulseAudio's on the default source, or ALSA's
  default capture device where no server answers. Each gives float32 mono
  at 48 kHz, which a take resamples to 16 kHz. MixMusic pauses what it
  plays for the take, as the microphone would hear it.
- **A file** decodes as a deck decodes it, from 30 seconds in, then from
  its middle.

## Buffering

- **The stream.** A track's audio is fetched from its start in the
  background, in chunks of 4 MB, as YouTube throttles requests for whole
  files, and kept in memory while it plays, so seeking back costs
  nothing. A seek more than 512 KB past what came starts a new request
  there.
- **The engine** decodes about 1.4 seconds ahead on each deck, and the
  output holds at most 40 ms.
- **When the network stalls.** A request that gets no byte for 15
  seconds, or whose connection drops, connects again from the byte it
  reached, after a wait that doubles each time, for up to two minutes;
  the track plays on as soon as the network answers. A track that broke
  off after it played is loaded again up to three times, after 1, 3 and 9
  seconds, and gets all three tries back once it plays on for ten
  seconds. A download, or a track on this computer, is loaded again once,
  at once, and then skipped, as its file is what fails.
- **When the network is gone.** After 8 seconds of buffering, MixMusic
  checks whether the network answers. While it doesn't, the queue plays
  on with the tracks it holds, downloads and the offline cache, and waits
  where it was once none is left.

## The offline cache

Settings › Playback › Offline cache keeps the tracks you played, so that
they play again without the network.

- **What goes in.** Each track whose whole audio came, as one you played
  to its end, kept as YouTube sent it, in the `audio` folder of the cache
  folder. Live streams never go in.
- **How much.** Size: Off, 512 MB, 1 GB (the default), 4 GB or 16 GB. The
  tracks played least recently go first. A full disk never interrupts
  playback: the track just isn't kept.
- **Clearing.** Tracks kept shows how many tracks it holds and their size,
  with Clear tracks; Covers kept does the same for the covers MixMusic
  keeps, up to 256 MB, with Clear covers.
- **Fetched ahead.** With Fetch ahead above the next track alone, the
  tracks after the next one go in whole before their turn, one at a
  time, a few seconds apart, as many as it asks, up to 10: those the
  queue still holds after the next one once a track played ten seconds.
  A fetch the queue no longer needs stops, and one that fails isn't
  tried again ahead.
- **Downloads are apart.** Downloads stay until you remove them, and
  clearing the cache leaves them:
  [downloads and the cache](streams.md#downloads-and-the-cache) compares
  the two.
