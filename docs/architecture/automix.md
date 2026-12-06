# Automix

Crossfades past the silence at the songs' ends, and Automix, which blends
each song into the next on the beat (#551). The app measures the end of
the song that plays and the start of the next from what is downloaded of
their audio; the player plans the blend from that; the engine starts it at
a frame and shapes it a quantum at a time.

- **`internal/automix`, the measuring.** A `Meter` takes in a stretch of
  a song mixed down to mono, as `audio.Stretches` decodes it, and keeps
  an envelope of it, never the audio: a level every 10 ms; the rises of
  three bands' energies (a low-pass at 150 Hz, a band-pass at 600 Hz and a
  high-pass at 2.5 kHz, at about 12 kHz) every 4 ms; and the pitch
  classes of each 0.34 s, by a transform of 4,096 points. `Start` and
  `End` read an `Edge` from it: where the sound starts, past the silence
  before it, or ends, where it falls silent for a second or more under
  -50 dBFS, or has faded 30 dB under its loud level, never with more than
  12 s of audible music after it; its beats there (`Grid`: a first beat,
  a period and a count, of 8 beats or more, a confidence from 0 to 1, and
  which of the first four is a downbeat, with its own confidence); and its
  key, one of 24, by the Krumhansl–Kessler profiles, with a confidence.
  The tempo is the lag from 40 to 220 BPM whose multiples repeat the
  onsets most, held to tempos near 120 when two are as likely, and halved
  while the half repeats them as much; a beat tracker by dynamic
  programming (Ellis, 2007) follows the onsets at it, and a least-squares
  line through the beats it found, each at its onset's peak between the
  frames, makes the grid. The confidence is how far the beats' onsets
  stand out of those between them, how close the beats fall to the line,
  and how strongly the onsets repeat. The tests measure click tracks and
  tones made in the test: tempos to 0.05 BPM, each beat to 3 ms, the
  silences to 10 ms. `go test ./internal/automix -bench Measure` measures
  a song's last 70 seconds, about 70 ms on a desktop processor.
- **`automix.Make`, the plan.** It plans how a song blends into the next
  from their edges, the settings and their speeds: a `Fade` past the
  silence, as every crossfade has once one of the songs is measured; with
  Automix on, `Matched`, the next song at the tempo of the one ending,
  when both grids are clear (0.55) and it plays from 0.9× to 1.25× its
  own speed for it, after halving or doubling; else `OnBeat`, when one is
  (0.2). The blend fills whole bars of the song ending, 4 beats and 4 s at
  least, `Options.Bars` at most, 8 beats when the keys clash, from a
  downbeat, the line of the 8-bar phrase that ends at its last downbeat
  first, and the next song starts on its first downbeat past its silence,
  a quarter of it in at most. When both songs sing through more than 30%
  of it, by their synced lyrics, up to 3 other exits are tried. `Why`
  tells what held a plan back.
- **`internal/app/automix.go`, the app.** `playerServices` is the
  player's `Mixer`: it reads what is on the computer of a song
  (`stream.Proxy.Downloaded`: a download, the cache's copy, or the bytes a
  `stream.Source` open of it downloaded, failing past them rather than
  fetching them, which would move its download), one song at a time, and
  keeps what it measured in `mixpoints.json` in the cache folder, by
  video ID or a file's path and modification time, 2,500 songs at most.
  It is `Sung` too, from the synced lyrics `Catalog.Lyrics` finds. The
  engine's stream schedules crossfades (`MixScheduler`), but on the host
  of a room while guests listen, whose crossfades wait for them.
- **`internal/player/automix.go`, the player.** At each time the engine
  tells, it asks for the current song's end and the next one's start and
  end, once the engine holds the next one's audio, and the start of the
  song after that when its audio is on the computer (`measureAhead`), and
  plans the blend (`planFor`), which the state tells (`State.Mix`) for the
  seek bars and Track info. Until a song is measured, the fade starts as
  before. A few seconds before the blend's start, it tells the engine the
  frame (`Cue.At`), from the next song's start (`Cue.Start`), as the plan
  blends it (`Cue.Blend`), and keeps the blend that waits (`awaitMix`): the
  next entry becomes current as the engine tells `Mixed`. A load
  meanwhile, or a seek, lets it go. A stream that doesn't schedule has
  the player start the blend as the time it hears reaches it.
- **`internal/audio/mix.go`, the engine.** Crossfade with a `Cue.At`
  waits on the idle deck until the track that plays reaches it, within
  half a quantum, or ends first, and the loop tells `Mixed`
  (`MixEvents`). A `Blend` plays the track fading in at another speed,
  its stretch's search narrowed to 7.5 ms (`stretcher.narrow`) so that
  the beats keep within 10 ms, and glides it back to its own speed a
  quantum at a time once the blend ends; hands the bass over through each
  deck's own high-pass (`deckFilter`, the cookbook's low-pass and
  high-pass of `biquad.go`, for stereo and 5.1), the track fading in up
  to full level by then and the one fading out down after it; or sweeps a
  low-pass down the track fading out while a high-pass on the one fading
  in opens. A seek ends a crossfade under way, and calls off one that
  waits.
