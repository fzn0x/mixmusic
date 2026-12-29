# The player

Autoplay's taste (#593) is in `internal/affinity`, which keeps `taste.json`:
a score for each song, as `media.SongKey` names it, and for each artist,
learned from `Counted`, `Finished`, `Skipped` and `Liked`, halved every 30
days, within -8 and 8, capped at 5,000 songs and 2,000 artists, and written
on a timer, never on the player's goroutine. The player tells the app of a
full listen or an early skip when an entry stops being current (`Tasting`,
`internal/player/taste.go`), and asks it for autoplay's songs (`Autoplaying`):
`app.playerServices.AutoRadio` ranks the radios of two seeds with
`Profile.Rank`, on top of `Catalog.Radio`, which has the filters of the
settings applied; after a track of the user's own it ranks their own
songs. A rank is under 2 ms for the 600 songs it takes at most. A backup
merges two profiles song by song (`affinity.Merge`). The radio request keeps
sending `AUTOMIX_SETTING_NORMAL` (`youtube.TunerValue`).

- **`internal/player`** plays the queue: one goroutine owns the queue and
  what plays, and the network calls run beside it. It plays YouTube Music,
  and Spotify tracks matched to their recording, through the engine, and
  Spotify tracks on a Spotify device: a Spotify Connect device, or MixMusic
  itself, as below. It shuffles, repeats, crossfades, starts radios when the
  queue runs out, or at once after a suggested song (`PlayWithRadio`, `PlayRadio`),
  passes over the songs the user dislikes but those they
  pick, counts plays and keeps up to 500 tracks of the queue,
  around the one playing, in `queue.json`, as it changes and as MixMusic
  quits. It keeps up to 10 queues (`queues.go`, #674): the active one is
  `State.Queue`, the others are held as they were left, and the app keeps
  them, with their names, in `queues.json` (`Keeper`). A track that can't play for want of the network gives way at once
  to the next that plays without it, a download or a track the offline
  cache holds, as the app tells; once none is left, it waits for the
  network where it was, and plays on once it answers. A track that plays
  without the network, whose audio fails, doesn't wait for it: it is tried
  once more, at once, and then fails with why. The player pauses as the
  computer sleeps.
  As it moves on by itself it passes over, on one path
  (`skip.go`), the entries the settings skip, but those the user picks:
  songs the user dislikes, and songs YouTube labels as made with AI
  (`labels.go`); and explicit songs while the settings hide them, those
  the user picks too ([explicit.md](explicit.md)). A track whose label the app doesn't know is checked
  before it's announced, beside the search for its stream, and the next
  track before it's preloaded or crossfaded into.
- **Parts of videos** (`parts.go`, #548): while Skip the parts
  SponsorBlock marks is on, the player asks the app for the parts of each
  stream (`Marked`) as it is found, the next track's as it is prepared,
  and tells the engine those of the kinds ticked before it loads,
  preloads or crossfades into it (`Skipper`, `audio.Engine.SetSkips`):
  playback never waits for them, and those that come late apply from
  then on. `State.Parts` and `State.Highlight` are the current track's,
  fitted to its length as the engine fits them, for the seek bars. Each
  part the engine passed over is told (`Notice.Undo` goes back to it, which
  then plays), but for one that ended the track. Plays count, and
  Previous's 3 seconds go, by what played without the parts, and half the
  length without them; the app hears how long they last (`Now.Skipped`)
  for Last.fm. A crossfade takes the start of a part that reaches the end
  as the track's end. Nothing is asked for while it's off, nor of a live
  stream, a Spotify device's track, or a cast device's, which plays them.
- **On a Spotify device** (`connect.go`), the player sends commands and
  asks what the device plays, and waits for its reports, which lag the
  commands, to settle. A track ends when the device stops on it, goes back
  to its start, plays another track, or tells it plays on well past the
  track's end: MixMusic's own device, given a track with nothing after it,
  may stay on it once it ended, its position counting on (#373). The time
  shown never passes the track's end. Leaving the device, the player
  pauses the track it follows there. A Spotify Connect device that plays
  something else is left to whoever plays it. MixMusic's own device,
  whose sound comes out of MixMusic, is hushed instead once the player sent
  it a play (`sounds`), whatever it plays: a track lost there, one whose
  play failed after it took it, or one it went on to by itself past the
  queue's (#745). A device MixMusic sent nothing to is told nothing.
- **How long each play sounded** (`heard.go`, #544): the time the
  current entry sounded adds up on the clock (`Player.clock`) as the
  engine, a cast device or a Spotify device tells its position moved,
  in steps of at most 8 seconds, while it plays and neither loads nor
  buffers: a pause, sleep or a stall adds nothing, a seek only the
  moment it took, and at another speed the clock's time counts. A
  crossfade's overlap counts once, for the track faded into, which
  `becomeCurrent` makes current at the fade's start. The play still
  counts by its position; with Services that are `Hearing`, it counts
  with the time so far (`RecordPlayHeard`), and the whole time is told
  (`Heard`) once the play is recorded, as the entry stops being current,
  the queue ends on it, or MixMusic quits or is suspended (`Flush`,
  from the state last published). On the computer playback moved to,
  the time counts from the takeover.
- **Giving way to other apps' sound** (`othersound.go`, #670): the app's
  services, if they have `OtherSounds`, read whether another app plays
  sound (`Heard`: sound, and a call that holds a communications stream),
  while the settings ask and the music plays on this computer
  (`PlaysHere`: not a cast output, a Spotify Connect device that isn't
  this one's, or a room's shared music). `otherSync` starts and stops the
  reading after each task. A sound that lasts `otherLoudFor` pauses the
  music as `Sleeping` does, or fades the music down by a dip that
  scales the gain of the volume on its curve (`lowered`, `volume.Curve.Position`), the volume the user set never moving; quiet that lasts
  `otherQuietFor` and no call brings it back. The player plays again only
  what it paused: `otherUser`, from a Pause, seek or skip, and a play
  seen in the state, cancel it. A first reading that sounds, as the music
  starts, is ignored until it has been quiet. A Spotify device that
  refuses the lower volume pauses instead. The detector per system is
  the app's: `output.WatchOtherSound`, on Windows, macOS and Linux
  (#671). The app's `ownProcesses` takes MixMusic's process tree, the
  WebKit GPU process macOS holds it responsible for, and the Spotify app's
  while Spotify Connect plays on it (`connectHere`: a computer of the host
  name or, on macOS, the name Sharing gives it); `ownApps` names the
  Spotify app on Linux, where streams aren't told by process.
- **The sleep timer** (`sleep.go`, #594): a timer of minutes runs on the
  monotonic clock, and its fade starts so that half a second of silence
  comes before the pause (`checkSleep`). A timer that ends with a track
  counts the tracks that end where the queue moves on after one
  (`advance`, `sleepEnded`), and as one fades into the next
  (`fadingInto`); the last plays to its end, with no crossfade
  (`sleepLast`), its fade in its last seconds (`sleepProgress`), and
  Spotify devices get no tracks ahead meanwhile (`aheadOnDevice`). At
  the end of the queue it stops before the radio's entries, unless the
  radio plays already, and doesn't go round. It pauses as `Sleeping`
  does, a Spotify Connect device elsewhere too; then the next entry waits
  at its start, held paused. The engine fades (`Fader`); a Spotify device
  or a cast output gets its volume stepped once a second instead, put
  back a moment after the pause, or at the next play. Bedtime starts a
  timer of the length the settings keep as playback starts, rather than
  plays on, inside a window of `SleepTimer.Window`; a timer cancelled
  inside one holds it off until it ends. `State.Sleep` and `SleepLeft`
  tell the windows what runs; the app keeps the length the user chose
  last (`KeepSleepMinutes`), and runs the tray's submenu, the global
  shortcuts' commands and the assistants' `sleep_timer` tool
  (`internal/app/sleeptimer.go`, `assistantsleep.go`).
- **Lists that play while they're read** (`queue_list.go`, #543):
  `PlayList` plays the first part of a list as `PlayAll` does, and
  returns a `List`, whose `Add` adds each part after it as it comes: in
  the queue's own order after the list's last entry and the current one,
  and shuffled at random among the entries after the current one, before
  the radio's (`scatter`). Once none of the list's entries is left in the
  queue, as when another queue replaced it, `Add` adds nothing and says
  so, which stops the reading.
- **Crossfades** (`crossfadeTo`): the next track fades in on the
  engine's other deck, and the crossfade ends once the engine's did
  (`Stream.Fading`), which a next track whose audio is late, or a pause,
  holds past its seconds. Until then the player starts no other, nor
  loads 5.1 audio, which would cut the track fading out off (#549).
  Once the app measured the songs' ends, the fade ends where the song
  falls silent and starts the next past its silence, and Automix blends
  them on the beat, at a frame the engine starts it at (`fadeOrMix`,
  [automix.md](automix.md)).
  While the settings keep albums gapless (`gapless.go`, #601), the next
  song of the same album, right after the current one in the queue's own
  order, plays without one; a Spotify track only when both recordings
  are songs, as the next one's preparation tells (`preparedNext`).
- **Fetching ahead** (`fetchahead.go`, #550): an app that tells how
  many entries are fetched ahead (`Ahead`) has the next one readied on
  the engine's other deck as before, none on a metered connection the
  settings don't fetch ahead on, and, after each task, is told of the
  tracks after it to fetch whole into the offline cache (`FetchAhead`,
  `tellAhead`): up to as many as it asks, in the order the queue plays,
  past those it passes over, episodes, tracks a Spotify device plays and
  those known to be labeled as made with AI. They're told once the
  current track played `prefetchAfter`; before, those told stay while
  the queue still holds them ahead, so that a fetch under way goes on as
  the next track becomes current, and the others go, which stops their
  fetches. The app fetches them one at a time (`internal/app/fetchahead.go`):
  through `Proxy.Download` into `Cache.Begin`'s capture, which it commits
  once the audio came whole, skipping those that play offline already,
  live streams, and those the settings pass over or hide; one that fails
  isn't tried again while it's wanted, and loads at its turn. One the cache
  holds at a lower quality than Streaming asks for is fetched again
  (`betteraudio.go`, #1606), after a raise too (`followQuality`). As such a
  track is readied, `Player.better` waits up to `surroundWait` for the better
  stream, and tells the proxy which of the two plays (`Proxy.PlayBetter`). One
  asked to play now takes what is found signed out, or starts from a Normal
  copy at once: its better audio is fetched, after the tracks ahead, once 10
  seconds of it were heard and it closed (`songPlays`). No copy is replaced
  while it plays, over a metered connection, or while songs play on a cast
  device, which is told their types ahead (`mayReplace`).
- **An album's loudness** (`albumloudness.go`, #923): while the settings
  keep albums' dynamics, the cue of an entry whose neighbour in the queue
  is the next or the one before of its album, neither the radio's, asks
  the engine to play it at its album's loudness (`Cue.Album`): as it
  loads, as it is preloaded (in `join`), and as it is crossfaded into.
- **The songs of music videos** (`song.go`, #1836): while the settings don't
  show the pictures of music videos, an official one becomes its song in the
  queue, and keeps the video (`Item.Other`), which the rows of its list still
  match (`Item.Holds`, `shell.playsNow`). The app knows the song from before
  (`Songs.KnownSong`) or looks for it (`SongOf`): the next entry's before it
  is made ready (`songAhead`), those Fetch ahead covers one at a time
  (`songsAhead`), else at its turn, which waits for the answer (`asSong`).
  What the player asks of an entry ahead, as whether it plays without the
  network, it asks of the song (`fetched`). The queue passes over a video
  whose song it passes over, as one the user disliked (`skippedSong`,
  `passBy`): the entry becomes that song then too, so that what lifts the skip
  finds it. `PlayAs` goes on in the other recording
  from where the current one is, as the Song and Video switch asks
  (`songorvideo.go` of the window), and so does a change of the setting
  (`videosChanged`), which takes the entries after it back to their videos, in
  the queues held aside too (`shownHeld`), but not those whose list held the
  song (`Item.ListedSong`).
  An entry that changes is made ready again (`unready`), as the engine may
  hold the other's audio. A song that can't play goes back to its video
  (`backToVideo`), which `Item.AsVideo` keeps. The app finds the pairs
  (`internal/app/videosong.go`), and none for a guest of a room, who plays
  what the host does, or for a video that is downloaded.
- **The next track on the next sample** (`follow.go`, #600): the next
  entry's audio the player preloads (`holdAhead`) is armed to follow the
  current track on the engine's other deck, at its kind's speed, and at
  the current track's loudness for a song of the same album. After each
  task, the player tells the engine again when that changed (`arm`): the
  next entry must be the one the queue plays next, the engine must play
  the current stream here, with no crossfade under way, and the stream
  may refuse (`Joiner`), as a room's host's does while guests listen. As
  the engine follows (`Followed`), the next entry becomes current as after
  a crossfade (`becomeCurrent`); a Followed the state no longer lets moves
  on as an end does, and one after a load changes nothing.
- **Sound moods** (`mood.go`, #547): each track the engine plays takes
  the settings' mood with its speed (`pace`), as `Cue.Mood` and
  `Stream.SetMood`: none for a podcast's episode, on a Spotify device or
  a remote output (`State.Remote`), and on a live stream or while the
  app's `InStep` tells the player plays in a listening room, only 8D and
  Slowed + reverb's reverb, with no tape. `State.Speed` is the rate heard,
  the speed set times the mood's `State.Shift`, no faster than 3×, which
  everything that follows the speed follows; the engine takes the speed
  under the tape (`State.Tempo`). Automix plans with both songs' rates
  heard, and the engine takes a Matched blend's speed over the next
  song's shift (`mixCue`). The app has the player take its mood
  again as a room starts or ends (`StepChanged`), and keeps a rate the
  system's controls ask over the shift as the speed.
- **5.1 surround** (`surroundready.go`): a stream plays its 5.1 audio
  while the settings ask for it, once the app tells it plays at once
  (`Surrounds.SurroundReady`). Until then the engine plays its stereo
  audio, while the app makes the 5.1 audio ready
  (`Surrounds.PrepareSurround`): yt-dlp finding it, and YouTube serving
  it. Once ready, the engine loads it from where the track is then, as
  pressing 5.1 does, after a crossfade under way (#457). Another entry,
  or 5.1 turned off, stops the preparation, and what it finds plays no
  more; 5.1 audio that can't be had leaves the entry in stereo, as 5.1
  audio that fails does (`stereoFor`).
- **Audio tracks** (`audiotrack.go`, #663): a stream's Source lists its
  video's audio tracks and the one that plays. `SetAudioTrack` keeps the
  user's choice for the current entry, which marks the context of each of
  its Prepares (`ChosenAudioTrack`), and prepares it again: the engine
  loads its new address from where it is, as 5.1 switches. The choice
  goes once another entry is the current one; a change of the settings'
  Audio language switches an entry no one chose a track of.
- **Another quality** (`anotherquality.go`, #1619): as the user chooses
  one, or another format, `QualityChosen` has the app find the current
  entry's audio in it (`Qualities.AnotherQuality`), `qualitySettles` after
  the last choice, while the entry plays on. The engine then loads the new
  address from where the entry is, playing or paused as it is (one that
  ended, with nothing after it, waits), after a crossfade under way, and
  not in the entry's last seconds (`qualityLast`), as the next one is
  ready by then. The part an A-B loop repeats goes on, as it does whenever
  the engine loads the entry again where it was (`loopOn`), unless the
  entry waited for the network. An address
  tells the quality of its stream (`?quality=saver`, none for Normal, and
  `format=aac`, none for Opus: `streamIn` in the app), as the engine and
  `withTold` tell two streams apart by it; the proxy goes by the path
  alone. What can't be found leaves the entry as it plays, and a notice
  says so: also High that the account is refused (`Resolver.WantsBest`,
  and `Proxy.Another`, which asks YouTube for the first byte), while an
  entry at data saver goes on in Normal then, and a dub
  that only the original is found of. The app looks again once the audio
  is found, as the song may be kept, or play on a cast device or to a
  room's guests, by then: it stays. Another entry or audio track, or a
  stop, drops the search. The next entry is prepared again in any case. A
  quality that comes with another connection searches nothing
  (`followQuality`).
- **Failures** (`failures.go`): the player keeps the last 10 tracks that
  couldn't play, until MixMusic quits (`Failures`, `FailureOf`), and the
  notice of each names its own (`Notice.Failure`). Each holds the steps
  tried of the track since it loaded, in turn, with why each failed: the
  Spotify device it fell back from (`fellBack`), the 5.1 audio it gave
  up, the stream and its tries again, one step for each run of the same
  error, and the error that failed it, named after how the track was to
  play (`way`): the file, a download or the offline cache, the stream,
  or finding it. An error that tells its own steps, as the resolver's
  does when yt-dlp failed after YouTube's player API (`stream.bothFailed`),
  gives them in its place: `await` keeps the error of the answer the
  player takes in, for `tried` to read.
- **A file in place of a failed stream** (`standin.go`, #680): when the
  Services have `StandIn`, the app's answer to the one file of this
  computer that is a YouTube Music or Spotify track's song (see
  [copies.md](copies.md)), `standIn` plays it from where the stream was,
  as the same entry: its source has `File` set and the track asked for.
  It is tried where a track would fail or wait: when `Prepare` or
  `PrepareStream` fails, also for want of the network, as the retry of a
  stream does, when the tries ran out, and when the network goes while a
  stream plays. The notice says it played, and a file that plays is never
  stood in for with another. The file the user chose for a track plays
  before all this, from `Prepare`.
- **`internal/online`** tells the player whether the network answers: a
  check of YouTube's and Spotify's addresses over HTTPS, shared by its
  callers, which audio coming from YouTube answers too, and a wait for the
  network, with checks further apart the longer it lasts. The system's
  word on the network, through MyGo, only has it check at once.
