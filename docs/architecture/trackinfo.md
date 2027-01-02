# Track info

Track info, in every track's menu, shows in a dialog what a track is and
how it plays (#342). Nothing in it asks a service but the estimate
of dislikes, and its likes, credits and concerts, below: it tells what MixMusic's files, the
resolver and the engine hold.

- **What a file holds.** `audio.Inspect` reads the headers of a file as
  a deck opens it (`openTrack`), and `describe` tells, of the track it
  opened, its kind of file, codec, sample rate, bit depth and channels,
  from what its headers told: an MP4's sample entry, ALAC's config
  among them, a WebM's or an Ogg's OpusHead, a FLAC's STREAMINFO, a
  Monkey's Audio file's header, a WAV's format chunk, an AIFF's COMM, the first ADTS frame of a `.aac` file,
  or of an MP3, its first frame's header, which `Inspect` reads as
  `Probe` does, without the scan of every frame a deck makes.
- **What the engine plays.** A deck keeps what `describe` told as it
  opens its track, and `Engine.Loaded` tells, of the active deck, the
  URL it loaded, that, and the loudness its `Measured` source told, with
  the trim Even loudness plays it at; and, for exclusive mode (#658),
  what the output told it plays, the rate the engine plays at (#657),
  the volume and its gain, and whether two tracks sound. `playingLine`
  says the engine converts a track only to another rate than its own,
  and `exclusiveChanges`, in `client/exclusive.go`, says
  "bit-perfect" from those only while nothing changes the samples, and
  names what does.
- **A file of its own** (#680). A track of a service that plays a file
  of this computer, the one that plays now as the player's source tells it
  (`Source.File`), or else the one the user chose while it is ready,
  shows that file in place of a recording and a stream: `FileOwn`, read
  with its tags, labelled Plays your file.
- **A file's loudness** (#923). Of a file on this computer, the index
  tells how loud it is (`fileLoudness`): `LoudnessFrom` its ReplayGain
  tags, its R128 tags or MixMusic's measure, or `Measuring` while it
  waits for one. Of the file that plays, the engine's album loudness, as
  `Loaded.Album` tells, is `AlbumLKFS`, the track's own staying. The root
  package's `fileLoudnessLine` joins the sentence of where it comes from
  to the one of what Even loudness makes of it.
- **What a track plays from.** `Player.TrackInfo` (`internal/app`) takes
  the track, and how it plays when it's the one playing, as the player's
  state tells it. A file on this computer is its own file, read with its
  tags (`internal/tags`), its picture left out. A track of a service
  plays its recording on YouTube Music: the one playing, else the one its
  download holds, else the one the matcher found before
  (`Matcher.Matched`), and the proxy serves it, as `Player.TrackInfo`
  follows it, from its download (`Snapshot.VideoFile`), else the offline
  cache's copy (`Cache.Find`), else the stream the resolver holds of it
  (`Resolver.Known`, `Resolver.KnownSurround` while it plays its 5.1
  surround audio), which it doesn't find when it holds none. A track that
  started with the stream found signed out (#955) plays that from
  YouTube to its end, which it tells (`Resolver.KnownSignedOut`). The book of
  loudness tells how loud YouTube measured it. Of the track that plays in
  the engine, while the engine's active deck plays its URL, or its 5.1
  surround audio's, what the engine tells takes the place of the rest.
  A Spotify track that Spotify's own player plays, in MixMusic or on a
  Connect device, tells only that: Spotify tells MixMusic nothing of its
  audio. Of a video of several audio tracks (#663), it follows the audio
  key the track plays at, or its download's, and names the track
  (`TrackInfo.AudioTrack`).
- **The quality in words** (#1605). `QualityOf` (`audioquality.go`) makes
  of a `TrackInfo` one `AudioQuality`: codec, bitrate, kHz, bits,
  channels, where it comes from, and what the output plays. The dialog's
  rows read it, and `Short` and `Long` word it the same everywhere: "Opus
  130 kbit/s", and "Opus, 131 kbit/s, 48 kHz, stereo". The full-screen
  player shows it in badges (`qualitybadge.go`, #1731): `qualityMarks` gives
  the icons, of `internal/qualityart`, and the words, and `qualityCard` the
  numbers under the pointer.
- **The Audio quality sheet** (#1607, `qualitysheet.go`) opens from the badge
  as a button (`qualityButton`), on the now playing page, a phone's sheet, the
  player bar and the full-screen lyrics (`stageQuality`), whose ink it takes
  (`badgeInks`), and from the palette. The floating lyrics' badge (#1608) is in
  another window: it asks the main one for the sheet
  (`app.AudioQualityPath`). It reads no file: `NowQuality` gives
  the audio, and `Player.NowPlays` what the engine and the output make of it,
  which `outputLine` words. `choicesOf` tells which choices a source has.
  They set `Quality` or `ServerQuality`, or `QualityOnMetered` or
  `ServerQualityOnMetered` while the connection is metered, as the window's
  `metered` signal has it (`followMetered`). What a choice brings, as High's line,
  shows beside the radio buttons, which are made again only for another source
  or connection, so that they keep the focus.
- **The quality of what plays** (`nowquality.go`) is kept as it changes,
  for a view that shows it all the time: `Player.NowQuality` reads it, and
  `Player.WatchQuality` tells of the next. The player's events and the
  cast's compare what plays (`playsNow`: the track, the URL the engine
  opened, the output, the cast device) with what the value is of, and work
  it out again only when it changed, on a goroutine of its own. The engine
  tells the player once a track is ready, paused or not, so that one that
  waits paused has its value too. `Source.PlaysAs` tells which audio of a
  track the engine loaded: its stereo audio, its 5.1, or either tried
  again, by a URL of its own. The value is that
  of `trackInfo`, which asks a file's size instead of reading it
  (`sizedTrackFile`), as the engine told what the file holds. While a
  track loads it is the zero value, rather than a guess.
- **The dialog** (`trackinfo.go`) fetches it as the page's answers are
  fetched, once each time it opens, and of the track that plays, again
  once a second for 10 seconds at most, until the engine opened it or
  the track started or stopped playing. `trackFacts` words the rows, and
  tests give the dialog its answers through `trackInfoOf`. Show in
  Explorer, Finder or its folder shows the file of a track on this
  computer, or its download, through `showInFolder`.
- **The spectrogram** (`trackinfospectrum.go`, #1199). Of the file a
  track plays from, the dialog draws the spectrogram of its audio, and
  says what it finds the audio really holds. `audio.Samples` decodes the
  whole file with a deck's decoders at its own rate, converting nothing,
  so a 96 kHz file shows what it holds up to 48 kHz and a 24-bit file's
  samples keep their lowest bits. `internal/spectrum` mixes it down to
  mono and draws the spectrogram from Hann-windowed 2048-point transforms,
  each column the mean power of those of its stretch of time, from -120 to
  0 dB of a full-scale sine wave, in colours of its own: as long as the
  length is unknown, a column starts as one transform, and once there are
  twice the width's, each two become one. From the spectrum averaged over
  the whole file, of 8192-point transforms half overlapping, those under
  -60 dBFS skipped, smoothed over 200 Hz, it finds the sharpest fall from
  2 kHz up, from 250 Hz below to 250 Hz above: 25 dB or more, to 45 dB or
  more under the music's level between 500 Hz and 5 kHz, is a sharp edge.
  Near half the sample rate it's the recording's own anti-aliasing filter
  (full band); in a file of 88.2 kHz or more between 19.5 and 30 kHz,
  where converting a file of 44.1 or 48 kHz cuts, it was upsampled; up to
  20.7 kHz, where an MP3 encoder at 320 kbit/s cuts, lossy, named after
  the MP3 bitrate whose encoder's low-pass is within 700 Hz of it (15.1
  kHz at 96 kbit/s to 20.5 at 320). With no sharp edge, the audio reaches
  near the top, unless the level there is 40 dB or more under the music
  and the audio stands out of it no more from below 80% of half the rate,
  or 26 kHz in a hi-res file: band-limited, as an analogue recording
  rolls off into its hiss. Under 3
  seconds of loud audio tells nothing. Of a 24-bit file in one or two
  channels, the bits set in any sample tell how many it uses. The
  transforms of real frames run two at a time, one as the real part and
  the next as the imaginary, through `internal/fft`, the transform
  automix's pitch classes use. The thresholds were tuned on noise encoded
  on purpose at the low-passes of known bitrates, which
  `internal/spectrum`'s tests make with ffmpeg where it is. Only a FLAC,
  ALAC, Monkey's Audio, WAV or AIFF file is warned of: a lossy file's own cut-off is
  expected. The dialog reads the file in a goroutine as it shows it,
  telling its progress, stops when it closes, and keeps what it found for
  the latest 6 files, by path, until a file's size or time of change
  differs; tests replace the reading with `spectrumOf`.
- **The estimate of dislikes** (`trackinfo_dislikes.go`, #664). While
  `ShowDislikes` is on (Settings › Playback › Track info, off at first),
  the dialog fetches, under its own key and after the rest showed,
  `Player.Dislikes` (`internal/app/dislikes.go`), which finds the video
  as `Player.TrackInfo` does (`recordingOf`) and asks
  `internal/dislikes` for its estimate. It has no video, so asks nothing,
  for a file on this computer, a track of the user's server and a Spotify
  track the matcher found no recording of. The row, "About 1.2K, an
  estimate from Return YouTube Dislike" with the name linking to
  returnyoutubedislike.com, shows only once the estimate came: while it
  loads, when the service has none and on any failure there is no row,
  and nothing else of Track info waits for it or changes. Tests give the
  dialog its answers through `dislikesOf`.
- **Likes** (`trackinfolikes.go`, #585). How many like the track's video
  on YouTube, or its recording's for a Spotify track
  (`Catalog.CommentsVideo`), is the exact count of the video's page on
  YouTube's website, the answer the comments read too, checked to be of
  that video (`comments.md`): fetched by `videoPageKey` as the dialog
  opens, kept for each video, and asked again when it failed the last
  time (`forgetFailedLikes`). A track without a video has no row.
- **Credits and concerts** (`trackinfocredits.go`, #1815) come from the
  same answer, so they ask nothing more (`internal/youtube`'s
  `songdetails.go`). `VideoPage.Credits` reads the description YouTube
  makes of what a label gave it, "Provided to YouTube by" to
  "Auto-generated by YouTube.", whose words are English in every language:
  the ℗ line, "Released on:" and a line for each credit after them, whose
  roles, parted by commas, go to the producers, the writers or the others.
  A description someone wrote has none. `VideoPage.Concerts` reads the
  shelf of tickets, which is there for an artist with concerts alone: the
  nearest has its town in the shelf's title, and `concertDay` finds the year
  by the weekday. The links of the artists show at once, the rest once the
  answer came, and nothing where it failed, which the row of the likes tells.
- **Copies.** `trackCopies` (`copies.go`) shows, for a song on this
  computer with two copies or more, a section "its copies": a row for each
  copy, labelled "Plays" for the best copy, the one that plays, else
  "Copy", with its format, its place and its path. It shows nothing for a
  track that isn't a file on this computer, or a song with one copy.
- **How a stream was found** (`trackinfostream.go`, #475). The stream the
  resolver holds tells its route (`Stream.Route`: the player API, yt-dlp's
  quick run, its full run, or the full run as the account), the
  arguments of the yt-dlp run that found it (`Stream.Args`), and whether
  it was asked for as the account (`Stream.AsAccount`). `TrackStream`
  carries them, the arguments as one command line that `stream.ShownArgs`
  made safe to show: the session's cookies file, tokens (PO token,
  visitor data, data sync ID and the like), passwords and a proxy's login
  are hidden, and the user's home folder is "~". Only a stream the
  resolver holds is told of: one that plays from a download or the cache
  has none. Copy stream URL puts `TrackStream.URL` on the clipboard. The
  address stops working after a few hours and carries the IP address of
  the network that asked for it, so nothing shows it, logs it or keeps
  it beyond the resolver's own copy: only the click copies it.
