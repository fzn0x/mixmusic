# The streams

- **`internal/stream`** finds the audio of a YouTube video through YouTube's
  player API, asked signed out as YouTube's visionOS app (`Direct`), else
  with yt-dlp: its Opus stream, else, of a video YouTube has only in AAC,
  its AAC-LC one (itag 140), never HE-AAC (itag 139), or AAC-LC first where
  the settings ask for it (`Resolver.SetFormat`, #1622). It keeps the stream
  until its URL expires, and opens it for the audio engine
  (`Proxy.Open`): chunked fetches from YouTube in the background, a
  new URL when YouTube refuses the old one, found past the way that found
  it once refused again (`Resolver.Refused`, refusedways.go: the full run
  first after the visionOS ways' streams were refused twice, #1520), a new
  connection, from the byte
  it reached, when a download gets no bytes for 15 seconds or its
  connection drops, and an on-disk cache of tracks played to their end.
  A `Source` tells whether its audio comes from this computer, a download
  or the cache (`Source.Local`), whose failure the engine words as the
  file's. Once all of its audio came, a `Source` reads a copy on this
  computer with the same bytes, the download or the cache's, which it
  opens once, sharing deletes, and drops what it held in memory
  (sourcefile.go, #1511): clearing the cache or removing the download as
  the song plays leaves the file it opened readable. A copy on storage
  that may go, as an SD card, a USB drive or a network share, isn't read:
  the song stays in memory, as before. Bytes that come take room for
  the rest of the song at once, up to 16 MB (`roomAtOnce`, #1705): grown
  as they come, they'd be copied over and over. A seek far ahead gives
  back what the download it stops had left (`Source.fit`).
  `Proxy.OpenRanges` reads a video's audio a block at a time instead, as
  it is read, with range requests of 64 KB that grow to 1 MB as the reads
  go on: the stretches of a song that time its music video's lyrics
  (#565), never the rest of it.
  A read far ahead of the download starts it again there, which would
  leave the track out of the cache; of a track the engine passes over
  parts of (#548), the download from the start goes on beside the one
  from there (`Source.KeepWhole`), so that it still goes to the cache.
  It goes on in the stream the `Source` started with (`oneFile`,
  onefile.go), or a copy of it on this computer, told by its size, and not
  in another file, as a change of quality finds (#1593): the player
  opens it again for that, once `Proxy.Another` tells that what was found
  is another file, which YouTube serves by then (#1619). A `Held` is the
  same for a client without a `Source`, as a cast device (#1662). Where YouTube refuses that
  stream, it's found again, and where that is another file by then, the
  load fails, and the player starts the track again where it was.
  YouTube lists no 5.1 surround audio to the visionOS app, so the direct
  route asks as YouTube's app for Samsung's TVs too, at once, which it
  tells of a video's AC-3 and E-AC-3 (formats 380 and 328). The stream
  doesn't wait for that answer: one that comes after it goes with it
  (`toldLater`), the resolver keeps it with the stream it keeps and tells
  the app (`Resolver.Told`), and the app the player
  (`Player.SurroundFound`), whose track then offers the 5.1 audio, and
  plays it from where it is while 5.1 is on. Their URLs
  need a challenge solved, which yt-dlp does with a JavaScript runtime:
  it finds the 5.1 audio as it is asked for (`Resolver.Surround`), once,
  in some 3 s, and YouTube serves it a few seconds after. The proxy tells
  whether it serves a video's 5.1 audio at once (`Proxy.SurroundReady`):
  from the cache, or found, once YouTube serves it. Else the player plays
  the stereo audio while the proxy makes the 5.1 audio ready
  (`Proxy.PrepareSurround`), and the 5.1 audio once it is. Without yt-dlp
  and a runtime, no 5.1 audio is offered.
  A live video's audio is an HLS media playlist (RFC 8216) of AAC-LC in
  packed audio, format 234, or 233 with data saver, which `Proxy.OpenLive`
  follows from near its live edge: it loads the playlist again about once
  per target duration, fetches each new segment once, and finds the
  stream again before its URL expires, never caching it.
  The direct route checks the last byte of the stream it picked
  (`Direct.check`): YouTube serves the streams it gave some visitor IDs
  only for their first minute or so, and refuses the rest with HTTP 403
  (#1323). A stream the media server refused is asked for once more at
  once, with a new visitor ID (`Direct.count`).
  After `pauseAfter` refusals of the player API in a row, the direct
  route asks for the last once more with a new visitor ID, then rests
  (`Direct.Stream`, `directrest.go`): `restFirst`, 2 minutes, then twice
  as long each time it is refused again after a rest, up to `restMax`,
  30 minutes, until it finds a stream. A try that runs out of its time
  counts as a refusal, without the new visitor ID, and the one after it
  is bounded by `slowTimeout`, 2 s, rather than the resolver's 4 s.
  On phones, which run no yt-dlp, the route is alone (`Direct.SetAlone`):
  a try gets `aloneTimeout`, 20 s, `Resolver.direct` asks again, for a new
  URL, when one runs out of its time or the network fails, up to
  `aloneTries`, 3, and the route never rests, refusals included: no yt-dlp
  takes over there. A track that
  still finds no stream tells why in plain words (`phoneFailure`: the
  connection was too slow,
  `ReasonStalled`, or refused, or no audio), never yt-dlp.
  The URL of a track's stream names each of YouTube's servers that hold
  it: when one doesn't connect within 3 seconds, the TLS handshake
  included, the stream's requests, and the direct route's check of it,
  ask the next, as YouTube's player does, and for 10 minutes ask the one
  that didn't answer last (`mediaServers`).
  yt-dlp runs quickly first (`Resolver.findWithYTDLP`): as its visionos
  client alone, `youtube:player_client=visionos;skip=hls,dash`, without
  `--js-runtimes`, the only client of yt-dlp 2026.10.26 whose streams need
  neither a challenge solved nor a PO token. When that finds no audio, it
  runs the full way (`Resolver.ytdlp`), with its default clients and the
  runtime, which alone finds 5.1 audio (`findSurround`); at once when the
  player API told the visionOS client that the video has no stream for it
  (`quickHelps`). The log tells which run found a stream, and how long
  each took. While 5.1 is on (`Resolver.SetSurround`), a stream the quick
  run found has the full run look for its 5.1 audio behind it, once, as
  `Resolve` hands it out, never for a download, which keeps the stereo
  audio alone (`resolveStereo`): the stream doesn't wait, and the 5.1
  audio found goes with it as the TV client's late answer does
  (`lookBehind`, `keepTold`, `Resolver.Told`, `surroundbehind.go`,
  #540), its URL found already.
  While the user asks for their account's audio (`Resolver.SetAsAccount`,
  `account.go`, #471), the resolver asks yt-dlp as the account before
  any of that (`accountStream`): the full way, with the session the app
  gives (`Resolver.Session`: signed in, its first Google account) in a
  Netscape cookies file of its own (`writeSession`, `--cookies`), made
  with `os.CreateTemp` and removed after the run, named as the app's
  copies of browsers' cookies, which it removes at start
  (`SessionFilePrefix`). Which identity of the session it asks as is
  told by `Resolver.DataSyncID` (`audioAsAccountDataSyncID`, #643): for
  a brand channel of the session's first Google account, the data sync
  ID the account list tells (`youtube.AccountChannel.DataSyncID`,
  "channel||account"), as a second `--extractor-args
  youtube:data_sync_id=...`, which yt-dlp takes as the delegated session
  of its requests (`X-Goog-PageId`); "" for the account itself, with no
  argument. The ID is read once a channel, checked against digits and
  `||`, and an error, or one that isn't, finds the stream signed out,
  telling the log once. yt-dlp has no argument for the index of a Google
  account: it takes `X-Goog-AuthUser` from the `SESSION_INDEX` of the
  page it loads, the session's first account's, and data_sync_id feeds
  only the hash of the Authorization header (yt-dlp 2026.10.26 and
  2026.11.23, `yt_dlp/extractor/youtube/_base.py`), so another Google
  account gives no session (`noAudioAsAccountSession`, `AccountNotFirst`)
  and Settings says so. `ForgetAccountStreams` drops the streams found as
  the account when the app uses another account or channel. yt-dlp picks
  its clients for a signed-in
  session, and for a Premium account those whose streams need no PO
  token, adding `web_music` for a music.youtube.com address, but
  `web_creator` and `web`, whose audio is `tv_samsung`'s, and the HLS
  and DASH manifests (`accountArgs`, #955); the formats are the same,
  so Premium's Opus of format 774 comes first. It
  asks first only with the best quality (`every`, which at `QualityNormal`
  makes Every track ask as Only when YouTube asks to sign in does),
  never with data saver, and with a JavaScript runtime and a session
  holding LOGIN_INFO and SAPISID, without which yt-dlp asks signed out.
  The run gets `accountTimeout`, 30 s; one that fails, finds nothing the
  engine plays, or a live stream, falls back to the ways above, and a
  stream found so that YouTube refuses (`Forget`) marks its video, found
  signed out for `refusalMark`, 10 minutes (`refusedAsAccount`, #578).
  `SetAsAccount` clears the marks, and so does `ForgetRefusals`, which
  the app calls as it signs in (`youtubeSignIn`) and as it switches
  Google account or channel (`useYouTubeAccount`), at once. It also drops
  the streams kept in `calls` that the signed-out ways found only because
  a mark sent their video past the account (`Stream.pastMark`), so the
  next play asks as the account; every other stream kept stays, and a
  mark that ends after `refusalMark` drops none. Another
  session, told by a hash of its LOGIN_INFO and SAPISID cookies
  (`sessionKey`, `marked`), clears them too as the next video is asked
  for, the backstop for the changes the app doesn't call it for: the app
  gives no session signed out, after YouTube ended it, or as another
  Google account. A marked video whose signed-out ways meet YouTube's
  sign-in wall (`signInWall`: "Please sign in", the check of age, a
  channel's members only, YouTube Music Premium's members only, never
  the check of bots) is asked for as the account once more, once a
  resolve (`againAsAccount`), never with data saver.
  Play audio as your account is a choice of three (#644): Off, Only
  when YouTube asks to sign in (`settings.AudioAsAccountWhenAsked`,
  `Resolver.SetAsAccountWhenAsked`, `whenasked.go`) and Every track
  (`AudioAsAccount`, `SetAsAccount`, which outranks it). The one between
  never asks first (`accountLater`): the signed-out ways find the
  stream, and `againAsAccount` asks as the account, once, only when they
  meet YouTube asking to sign in (`asksToSignIn`: the sign-in wall, and
  the check of bots, which an account passes). A run as the account that
  fails then marks the video (`markAsked`, `mark`), for `refusalMark`,
  of the same session, and a marked video isn't asked for again; a
  stream found so that YouTube refuses later marks nothing (`refused`
  marks for Every track alone), so its next play asks again.
  `SetAsAccountWhenAsked` drops the streams found as the account and the
  marks as it changes. While the choice is Off, `Resolver.AsAccountOnce`
  has the next resolve of a video ask as the account first, as Every
  track does, once (`onceAsAccount`, taken by `resolve`, `asking.once`):
  `ResolveFirst` races the signed-out ways beside it, and a run that
  fails at the wall marks the video too. A failure at YouTube asking to
  sign in, while the choice is Off and `accountSession` would ask for
  the video once, offers it (`accountFailure.offer`, `OffersAccount`);
  of a marked one, it says the account was refused too.
  A resolve that fails tells how asking as the account went
  (`needsaccount.go`, #577): `accountSession` says why it didn't ask
  (the switch off, no session, and why, as `Resolver.NoSession` tells,
  data saver, no runtime, a mark), or the run's error does. With the
  switch on, or at a sign-in wall, the error is an `accountFailure`,
  whose `Steps` start with "as your account", and whose words, at a
  wall, say what to change, or that the account was asked too
  (`Account`, which the app says in the language). One that names
  something to change is an `ErrNeedsAccount`, whose toast offers the
  playback settings (`Player.SetSettingsErrors`). One `OffersAccount`
  reports sets the notice's `AsAccount` (`Player.SetAccountErrors`),
  whose toast offers play as your account in their place: the app's
  `Player.AsAccountOnce` tells the resolver the track's video, or its
  recording's, and the player plays the failure's entry again
  (`Failure.UID`, `PlayEntry`).
  The track that plays now (`player.PlaysNow`, which the player marks on
  its Prepare's context) doesn't wait for that run (`ResolveFirst`,
  `first.go`, #955): the signed-out ways look beside it, each shared as
  `Resolve` shares (`begin`, `wait`), and the first stream found plays.
  One the signed-out ways found first is kept apart
  (`startedSignedOut`), in stereo, and the app gives the engine its own
  path (`SignedOutPath`), which the proxy serves from YouTube alone,
  neither from what is kept nor into the cache, and resolves again
  signed out (`ResolveSignedOut`, `ForgetSignedOut`): its ranges stay
  of the same file to the play's end, while the account's, kept in
  `calls`, is the next play's. Track info reads it (`KnownSignedOut`).
  `Stream.AsAccount` tells which way a
  stream was found. `Stream.Route` tells which route found it, and
  `Stream.Args` the arguments of the run of yt-dlp that did (#475): Track
  info shows them through `ShownArgs`, which hides the session file, tokens
  and passwords, and the home folder. Which account's answers tell Premium, the youtube
  package reads (`Client.Premium`).
  The player API also tells how loud YouTube measured each video
  (`Stream.Loudness`, `Direct.Loudness`), and lists its captions
  (`Direct.Captions`, `captions.go`), whose timedtext addresses answer the
  visionOS client without a proof-of-origin token, and which
  `Direct.CaptionText` reads in json3. Both list the streams of a
  video's picture beside its audio (`Stream.Videos`), which the now
  playing page plays (`Proxy.Picture`, `Proxy.ServeVideo`): a cluster or
  fragment at a time, as the index at the start of YouTube's DASH
  streams tells (`parseIndex`), since WebView2 hands a page a custom
  scheme's response only once it is whole, and WebKitGTK plays no media
  from a custom scheme. Its answers are tested against recorded ones in
  `testdata/`, and against YouTube with
  `MIXMUSIC_LIVE=1 go test ./internal/stream -run Live`.
  A video's audio tracks (#663, `audiotrack.go`) are found by an audio
  key (`AudioKey`): the video's ID for its original audio, as every
  stream was before, or its ID and a track's or a language's, as
  `0e3GPea1Tyg.es`, which the direct route answers by the language of
  YouTube's track IDs (`chosenTrack`, `trackMatch`) and yt-dlp by the
  `language` it prints of each format (`formatsFor`): that very track,
  then any of its language without an audio description, then the
  original. The stream tells the video's tracks (`Stream.Tracks`) and
  the one it is of (`Stream.Track`, "" for the original), whose key
  (`keyOf`) the resolver keeps it by too, so that the proxy, asked for
  that key, finds it once. The proxy serves, the cache keeps and the
  downloads hold each key apart, as `<id>.es.webm`, its 5.1 and AAC audio
  as `<id>.es.5.1` and `<id>.es.aac`; a failure is the video's, of any of
  its keys. `Cache.FindTrack` finds a track the cache holds by the
  language asked for.
  The cache's file of a stereo track tells its quality after that key, as
  `<id>.normal.webm` (cachequality.go, #1606): what the stream was asked for
  in, and best only as the account, so that the best YouTube has of a track
  isn't fetched again. A file kept before tells none, and its bitrate does.
  The key stays the same in any quality, so whoever asks the cache for a
  track finds it, and it counts once. A copy lower than what is asked for now
  (`Proxy.Low`) steps aside for the better stream the resolver holds when
  whoever readied the song chose that (`Proxy.PlayBetter`), and the stream's
  file takes its place as it is committed, never the other way. The copy plays
  at once when that stream fails, or doesn't start within `copyAfter`, or the
  copy is chosen while it's waited for (`Proxy.tryBetter`), on when the song
  started with it, and while `Proxy.Upgrades` says no, as over a metered
  connection. `Proxy.Copy` tells Track info which of the two plays.
  While AAC is asked for (`Proxy.SetFormat`), a copy in AAC stands before one
  in Opus of any quality (`Cache.standing`), so that one in Opus is low too,
  until the resolver finds that YouTube has no AAC of the track. Each search
  carries its format in its context (`inFormat`), so that every way it tries
  asks for the same.
- **`internal/tools`** finds yt-dlp and a JavaScript runtime, and installs
  yt-dlp from its releases, checked against their published checksums. It
  downloads from the latest release's address, `releases/latest/download/`,
  and when GitHub fails that one alone, as it can, from the release's own
  address, by the version its page or GitHub's API names (#431). Each
  download tries again after a network error, a 5xx or a 429, a second
  after the first failure and twice as long after each, for up to two
  minutes in all; not after a 404 or a checksum that doesn't match
  (`Manager.fetch`, #538). On
  macOS it installs the unpacked build, `yt-dlp_macos.zip`, into
  `bin/yt-dlp_macos/`: the single file starts in 8 s, the unpacked one in
  0.2 s (#245). A yt-dlp that comes with MixMusic (`Manager.Bundled`), as
  in Flathub's build, runs unless the user chose another, and none is
  downloaded beside it.
