# Containers and codecs

- **`webm`** reads the audio of WebM files, as YouTube serves it:
  the packets of the first audio track with their times, and seeking by the
  Cues, reading a file played from its start straight through. Of a
  Matroska or WebM file kept on a computer, it reads the Tags, before
  the clusters or where the SeekHead points, as ffmpeg writes them, their
  levels and targets, and the title of its Info.
- **`opus`** decodes Opus: a pure Go port of libopus 1.6.1's decoder
  (`celt`, `silk` and the range decoder `rangedec`, in `opus/internal`), which decodes the test
  vectors of RFC 8251 as libopus does, bit for bit.
- **`mp4`** reads the audio of MP4 files, as YouTube serves its
  AAC: the packets of the first audio track with their times, and the
  codec delay of the edit list, from progressive files and fragmented
  ones, seeking by the sample table, the `sidx` or the `moof` boxes. Of
  an ALAC sample entry, its config is the `alac` box's, in a QuickTime
  file within its `wave`, which tells the rate and the channels.
- **`aac`** decodes AAC-LC, in mono or stereo, with all of its
  tools, and reads the headers of ADTS frames: a pure Go decoder derived
  from SharpJaad, the C# port of JAAD, under SharpJaad's MIT license,
  which decodes YouTube's AAC within about 136 dB of ffmpeg's decoder,
  but for the few frames whose channels share their noise, as the
  standard has it and ffmpeg's decoder doesn't. It decodes HE-AAC too,
  written from ISO/IEC 14496-3: the spectral band replication of v1
  (`sbr.go`), whose QMF banks split the core into 32 bands and put 64
  together at twice its rate, and the parametric stereo of v2
  (`ps.go`), which makes two channels of a mono core with a hybrid
  filterbank, a decorrelator and the mixing its IID, ICC, IPD and OPD
  tell, in the 20-band configuration of the standard's baseline decoder.
  A stream signals HE-AAC by its config's object type or sync
  extension, or only by the SBR data of its frames, which
  `ProbeConfig` finds in the first. It decodes the conformance streams
  of FFmpeg's FATE suite within about 130 dB of ffmpeg's decoder, and
  the one of IPD and OPD within 96 dB, as ffmpeg interpolates the phases
  of its two hybrid bands of negative frequencies otherwise than the
  standard; the downsampled SBR of a stream that signals SBR at its
  core's rate is `errors.ErrUnsupported`.
  **`resample`** converts it from its rate, 44.1 kHz for
  YouTube, to the engine's 48 kHz, or to the rate an output that has
  its device to itself plays in its place (#657), with a polyphase
  filter of Kaiser-windowed sincs.
- **`alac`** decodes Apple Lossless, as Apple's reference decoder,
  open source since 2011, does: the adaptive Golomb coding of the
  residuals, the adaptive prediction that undoes them, a pair's mix, and
  the low bytes of 24 and 32-bit samples kept apart, of 16, 20, 24 and
  32 bits and 1 to 8 channels, given in WAV's order of the channels, as
  ffmpeg's decoder gives them. A packet decodes on its own. Its tests
  decode ffmpeg's files to the MD5 of ffmpeg's decode, and, with ffmpeg
  on the PATH, encode sound of each layout and order of prediction and
  decode it back as it was; what ffmpeg's encoder never writes, as 20
  and 32 bits, they write themselves.
- **`flac`** decodes FLAC, written from RFC 9639: the STREAMINFO and
  SEEKTABLE, and every kind of frame and subframe, checking their CRCs and
  passing over the frames that fail them, seeking by the SEEKTABLE's
  points, else by halving the file, searching for frames by their sync
  codes and headers. Its tests decode FFmpeg's files to the MD5 of their
  STREAMINFO, and, with ffmpeg on the PATH, encode sound at each of its
  levels and ways of coding stereo and decode it back as it was.
- **`ape`** decodes Monkey's Audio, derived from its SDK, under the SDK's
  BSD license: the residuals the range coder holds, of version 3.99's way
  of splitting them, by a pivot, and of 3.98's, by bits, the neural
  network filters of the levels Normal to Insane, the predictor after
  them, and a pair's mid and side. A frame, 1.7 seconds of CD sound or,
  at Insane, 26.7, decodes only from its start, so a seek decodes what
  comes before its moment; the filters' loops, most of the work at Insane,
  are in assembly on amd64 (SSE2) and arm64 (NEON), and in Go elsewhere,
  which a test compares. A damaged frame plays silence from where its
  residuals or samples can't be right, and the next plays on. Some
  versions of the SDK summed in 64 bits where others did in 32, which a
  file doesn't tell: once a sum of a 24-bit file passes 32 bits, the
  frame's CRC tells which. Older files than 3.98, samples of 8 or 32 bits
  or of floating point, and more than two channels are
  `errors.ErrUnsupported`. Its tests write their files with an encoder of
  their own, decode them to the samples they were made of, and, with
  ffmpeg on the PATH, check that ffmpeg decodes them to the same.
- **`ogg`** reads the packets of an Ogg file's first logical bitstream,
  RFC 3533, with the granule positions of their pages, checking their
  CRCs, and seeks by them, as the Opus and Vorbis of files on a computer
  are kept.
- **`ac3`** decodes AC-3 and E-AC-3, the 5.1 surround of YouTube's
  formats 380 and 328: a pure Go decoder written from ATSC A/52 and its
  Annex E, spectral extension and AHT among its tools, into six
  channels, with the stereo downmix the
  stream's own mix levels ask for. Of AC-3 it decodes every audio coding
  mode, 1/0 to 3/2, with or without the LFE, at 48, 44.1 and 32 kHz, of
  bsid 8 and below, and reads the Lo/Ro mix levels of Annex D's alternate
  syntax (bsid 6) for the downmix. Of E-AC-3 (bsid 11 to 16) it decodes
  frames of 1, 2, 3 or 6 blocks and independent substream 0, and skips the
  frames of the others: of a stream of more than 5.1 channels, or of joint
  object coding, it plays the 5.1. Enhanced coupling and the reduced
  sample rates return `errors.ErrUnsupported`, and transient pre-noise
  processing, optional for a decoder, is left out. The six channels are
  float32, interleaved as Left, Right, Center, LFE, LeftSurround,
  RightSurround, those the stream lacks silent. It applies the blocks'
  dynamic range gains, leaves dialnorm to the player, checks each
  syncframe's CRCs, and makes errors of malformed frames, never panics.
  `ParseDAC3` and `ParseDEC3` read the payload of an MP4's `dac3` and
  `dec3` box (header left out) into a `Config`: sample rate, `BSID`, mode,
  LFE and bitrate, with `Channels()` giving 6 for 5.1; `ParseDEC3`
  describes independent substream 0. A `Decoder` needs neither, as each
  syncframe says it all again. It decodes streams of ffmpeg's encoders
  as ffmpeg's decoder does to about 110 dB, and its tests edit those
  streams, or write them again, to use the tools the encoders don't.
