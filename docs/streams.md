# Where the audio streams come from
<!-- docs: group=inside order=30 -->

MixMusic finds the audio streams of YouTube Music tracks itself, through YouTube's player API, and with yt-dlp for the rest. Here are the formats and rules.

Every track MixMusic plays in its own engine is a YouTube video: YouTube
Music's songs, music videos, uploads, podcast episodes and live streams,
and Spotify tracks played from their recording on YouTube Music. This page
tells how MixMusic gets their audio, and what it does when YouTube makes
that hard. For the code, read
[the streams' part of the architecture](architecture/stream.md).

## YouTube's player API

For each track, MixMusic asks YouTube's player API itself, the way
YouTube's own apps do: as YouTube's app for visionOS, signed out.

- **Why that app.** YouTube answers it with Opus streams whose addresses
  play as they are given, with no signature to work out and no challenge
  to solve, and without a pre-roll ad, so YouTube serves them at once.
  The answer also tells how loud YouTube measured the video, which
  [Even loudness](audio-engine.md#even-loudness) uses.
- **Signed out, always.** MixMusic sends no cookie and no account with
  it, also while you're signed in to YouTube Music: with an account,
  YouTube answers with fewer streams, often none that plays. Only
  [Play audio as your account](#as-your-account), and a track you choose
  **play as your account** for, ask as you, through yt-dlp.
- **A visitor ID.** YouTube gives each visitor an ID, which MixMusic keeps
  and sends back, as a browser would.
- **Checked before it plays.** MixMusic asks YouTube's server for the
  last byte of the stream it picked before the player gets it, so that a
  stream YouTube refuses goes to yt-dlp rather than failing in the player.
  The first byte wouldn't tell: YouTube sends some visitors only the
  first minute or so of a stream, and refuses the rest. Such a stream is
  asked for once more at once with a new visitor ID, whose streams mostly
  play. Before 0.5.15, MixMusic asked for the first byte, and kept such a
  visitor ID for hours, so that every track failed with "YouTube refused
  to send its audio" (#1323).
- **Fast.** It takes a fraction of the time yt-dlp takes, which is why
  tracks start in a moment since 0.5.6.

When YouTube changes what it asks of this app, MixMusic's requests change
with it, in an update of MixMusic.

## When yt-dlp is needed

MixMusic runs [yt-dlp](https://github.com/yt-dlp/yt-dlp) for what the
player API won't give it:

- **Videos YouTube gives that app no streams of**, such as those made for
  children.
- **Videos whose streams need a signature or a challenge solved**, which
  YouTube's web player does in JavaScript. yt-dlp solves them with a
  JavaScript runtime: Deno, Node.js, Bun or QuickJS. Without one, yt-dlp
  can't read most streams.
- **5.1 surround mixes**, as below.
- **A rest from the player API.** When YouTube's player API refuses
  three streams in a row, MixMusic asks for the third once more with a
  new visitor ID, as YouTube may refuse the one it gave rather than
  MixMusic. Refused again, it leaves the player API alone for 2 minutes,
  and yt-dlp finds every stream meanwhile; refused after a rest, it rests
  twice as long as before, up to 30 minutes, until a stream is found. A
  track it doesn't answer for in time, 4 seconds, counts as a refusal,
  and the next track waits 2 seconds at most for it. The log says how
  long it rests. Before 0.5.11, it rested 30 minutes at once.

yt-dlp runs signed out too, unless you ask for
[your account's audio](#as-your-account), with its own cache in MixMusic's cache folder,
for at most 90 seconds a track. Install it, and choose the JavaScript
runtime, in Settings › Playback › Tools;
[how it updates](how-it-works.md#yt-dlp-and-the-javascript-runtime) is on
the first page of this section. When yt-dlp finds no stream, MixMusic says
why in plain words, such as "this track is not available in your
country", "only the members of its channel can play this track",
"YouTube plays this track only to signed-in adults", or "YouTube plays
this track only to signed-in viewers". Of a track YouTube plays only to
some signed-in viewers, it also says whether your account was asked, and
[what to change](#when-a-track-needs-an-account) when it wasn't. The log
keeps each track that couldn't play, with why.

yt-dlp runs twice at most for a track, a quick way first:

- **The quick run** asks the player API as the visionOS app alone, as
  MixMusic's own requests do, without the JavaScript runtime and without
  the HLS and DASH manifests. It solves no challenge, which takes the
  full run several seconds of the computer's time, and YouTube serves its
  streams at once. It runs when the player API rests, doesn't answer in
  time, or refuses MixMusic's own request.
- **The full run** asks as yt-dlp's default apps, with the JavaScript
  runtime: when the quick run finds no audio, and at once when the player
  API said that the visionOS app gets no stream of the video, as of one
  made for children. It alone finds 5.1 surround mixes. With "Play 5.1
  surround when a track has it" on, a track the quick run found starts
  in stereo at once, while the full run looks for its mix behind it, once
  a track: the 5.1 button shows when it finds one, and the track goes on
  in 5.1 from where it is. Before 0.5.12, such a track offered no 5.1.
  With 5.1 off, the quick run is all that runs.
- **The log** says which run found the stream, and how long each took.
  Before 0.5.11, yt-dlp ran the full way only.

## As your account

YouTube Music Premium's audio has a higher bitrate: Opus of format 774
and AAC-LC of format 141, near 256 kbit/s, beside the 130 or so of
formats 251 and 140. YouTube serves them only to a request made as a
Premium account. **Play audio as your account**, in Settings › Playback
› Audio quality, chooses when MixMusic asks as your account: Off, as at first,
never but for a track you choose **play as your account** for in its
toast; Only when YouTube asks to sign in, after the signed-out ways, for
a track they can't find as YouTube asks to sign in; and Every track,
before anything else, for each track, while they stream in High. In
Normal, which signed-out requests get too, Every track asks as the choice
before it does. See
[Playing music](playing-music.md#play-audio-as-your-account) for when it
does, and what it risks.

- **How.** yt-dlp gets your YouTube Music session as a file of cookies of
  the Netscape format, with `--cookies`: written for that run alone, in
  the system's temporary folder, readable by you alone, and deleted once
  yt-dlp ran, as the copies of a browser's cookies MixMusic imports are.
  One that a MixMusic that stopped meanwhile left goes as MixMusic starts.
  The session MixMusic keeps never changes for it.
- **Which account and channel.** yt-dlp asks as the Google account and
  brand channel MixMusic uses, as chosen in Settings › Accounts. For a
  brand channel it is told its data sync ID, which the account list
  MixMusic reads tells (`channel||account`), with its `data_sync_id`
  argument. yt-dlp has no argument for the index of a Google account of
  the session: it reads the index from the page it loads, which YouTube
  serves for the session's first account, so while MixMusic uses another
  Google account, tracks are asked for signed out, and Settings ›
  Playback says so beside the switch. When the account list can't be
  read, or tells no ID for the channel, the log says so, once, and the
  track is found signed out. Changing the account or channel drops the
  streams found so far, and they are found again as the new one.
- **What yt-dlp asks as.** The full run, with the JavaScript runtime and
  yt-dlp's own apps for a signed-in session, which it picks itself: for a
  Premium account, apps that need no proof-of-origin token for their
  streams, and YouTube Music's own web app too for a music.youtube.com
  address. MixMusic leaves out YouTube's own web apps, whose audio is
  the same as the TV app's, and the HLS and DASH manifests, each a
  request less: YouTube Music's web app serves Premium's audio. yt-dlp
  asks as an account only with your session's LOGIN_INFO and SAPISID
  cookies; the log says when they're missing.
- **A track you play starts at once.** With Every track, or a track
  played from its toast, yt-dlp takes a few seconds for
  it, so the signed-out ways look for the track beside it, and the
  track starts with whichever finds its audio first. Audio found signed
  out plays to the track's end, and the log says so; the audio found as
  your account, which comes on, is the track's next play, in 5.1 too
  when YouTube has some. The tracks after it in the queue are found
  while the one before plays, so they start as your account.
- **What it picks.** The same formats as signed out, best first: Opus of
  the most bits, so 774 when YouTube lists it, else AAC-LC, so 141 before
  140. In Normal, 774 and 141 are passed over.
- **When it fails, with Every track.** yt-dlp gets 30 seconds. A run as
  your account that fails, finds no audio the engine plays, or finds a
  live stream, whose audio is the same either way, is followed by the
  signed-out ways, as with Off: YouTube's player API, then yt-dlp signed
  out. A stream found as your account that YouTube refuses, as after a
  move to another network or a VPN, is found signed out for that track
  for 10 minutes at most. Changing the choice, signing in, or choosing
  another Google account or channel in Settings › Accounts ends that at
  once, and any other change of your YouTube Music session as the next
  track is found. When YouTube plays the track only to signed-in viewers
  meanwhile, so that the signed-out ways meet its "Please sign in", its
  check of age, a channel's members only or YouTube Music Premium's
  members only, yt-dlp asks as your account once more, once a play: with
  Premium, a Premium-only track plays; without it, the track fails as it
  does signed out. Its check of bots never asks again. Data saver never
  asks as your account.
- **Only when YouTube asks to sign in.** The signed-out ways look for
  each track first, as with Off. When they find nothing as YouTube asks
  to sign in to play it, with its "Please sign in", its check of age, a
  channel's members only, YouTube Music Premium's members only, or its
  check of bots, which an account passes too, yt-dlp asks as your
  account, once a play, in the 30 seconds above. Any other failure, such
  as a track not in your country, never asks. When YouTube gives your
  account nothing that plays either, the track fails, and isn't asked
  for as your account again for 10 minutes, as long as your session is
  the same: changing the choice, signing in, or choosing another Google
  account or channel ends that at once. A stream found so that YouTube
  refuses later leaves no mark: the track's next play asks again.
- **Play as your account.** With the choice Off, the failure of a track
  YouTube asks to sign in to play, of the same kinds, offers **play as
  your account** in its toast, while asking as your account would ask:
  signed in, the session's first Google account or one of its brand
  channels, more than data saver and a JavaScript runtime, and your account not refused the track in the last
  10 minutes. It plays the track again from its place in the queue, asked
  for as your account first, as Every track does, once: the stream found
  so plays until it expires, after a few hours, and the track's play
  after that is signed out again. When YouTube refuses your account too,
  the toast doesn't offer it again for 10 minutes.
- **The log** says when a stream was found as your account, in how long,
  and its codec and bitrate, or why it wasn't. It never names the session.

### When a track needs an account

YouTube plays some tracks only to signed-in viewers, signed-in adults, a
channel's members or YouTube Music Premium's members. When one doesn't
play, MixMusic says why, and how asking as your account went:

- **The choice Off.** Signed in, that Play audio as your account can play
  a track for signed-in viewers, or, of the others, that your account
  wasn't asked. Signed out, to sign in to YouTube Music, then turn Play
  audio as your account on.
- **Your account not asked, with another choice.** What to change: sign
  in to YouTube Music, or sign in again once YouTube ended the session;
  use the first Google account of your session, or one of its brand
  channels, which yt-dlp can be told; stream in Normal or High rather
  than data saver; or install yt-dlp and a JavaScript runtime, in
  Settings › Playback › Tools. The words never tell you to turn on Play
  audio as your account while it is on.
- **Your account asked too.** That YouTube didn't give it to your account
  either: its run failed, took longer than 30 seconds, or found nothing
  that plays, or YouTube refused the stream it found a while ago; or,
  asked in the last 10 minutes, the account wasn't asked again.

While there is something to change, the toast offers **settings**, which
opens Settings › Playback, in place of **details**: the track's details
stay in Settings › About › Recent playback errors. While the choice is
Off and your account would be asked, it offers **play as your account**
in their place, which plays the track as your account once, its check of
bots too. The details tell a step "As your account": asked, and why it
failed, or not asked, and why. With Every track, the details of every
track that couldn't play start with it; with Only when YouTube asks to
sign in, those of a track YouTube asked to sign in to play end with it.

## Formats and quality

Settings › Playback › Audio quality › Streaming chooses High, the
default on computers, Normal, the best a phone gets, or data saver. The
row under it can choose another for a metered connection. Downloads take
Streaming's, unless Download quality says otherwise, and can be [made
again in another](library.md#in-another-quality).

| | High | Normal | Data saver |
|---|---|---|---|
| Songs and videos | Premium's Opus, format 774, [as your account](#as-your-account), else as Normal | the Opus stream of the most bits, format 251 as a rule | the smallest Opus stream, format 249 as a rule |
| Videos YouTube has only in AAC | Premium's AAC-LC, format 141, else as Normal | AAC-LC in MP4, format 140 | the same |
| Live streams | as Normal | AAC-LC at 44.1 kHz in stereo, about 128 kbit/s, format 234 | HE-AAC at 22.05 kHz, format 233, whose AAC-LC core the engine plays |
| 5.1 surround, while it's on | the track's 5.1 mix, 384 kbit/s | the same | stereo, unless the offline cache holds the mix |
| The picture of music videos | Auto: at least 1.5 times its frame at the zoom, at most 1080 lines; or the height chosen | the same | the smallest picture |

With Format on AAC, songs and videos take the second row in High and
Normal, format 141 or 140, where YouTube has it, and the first where it
hasn't. YouTube has no AAC-LC smaller than format 140, so data saver
stays in Opus.

Of a video's audio, MixMusic picks:

- **The original audio track**, before a dub, and audio descriptions last,
  unless [Audio language](playing-music.md#audio-tracks-and-dubs) or the
  Audio track button asks for another. On the player API route MixMusic
  ranks the tracks itself. Of what yt-dlp finds, it asks for the track
  yt-dlp marks with a language preference of 10, then YouTube's default
  of 5, then any: yt-dlp sorts by quality before language, so data
  saver's smallest Opus would be a dub's. The 5.1 mix and the AAC beside
  the stream are of the stream's track.
- **The track of the language asked for**, before the original. YouTube's
  player API tells a track's language in its ID, as `es.3` or `en-US.4`,
  whether YouTube dubbed it itself, and its name; yt-dlp prints the same
  language of each format (`language`, `-desc` after it for an audio
  description). MixMusic asks for that very track first, then any of its
  language, with or without a region, never an audio description, then
  the original. Of two of the language, as `pt` and `pt-BR`, the lower
  code comes first, so that both qualities take the same one.
- **Stereo or mono.** A 5.1 surround format is never picked as a track's
  stereo stream, though it is the best of them; it comes beside it.
- **The original dynamics.** YouTube also serves a few videos in a
  stable-volume version, whose format names end in "drc", whose sound is
  squeezed and no smaller. MixMusic takes it only when the video has no
  other of its codec.
- **Unencrypted and whole**: never a stream cut short.
- **Never format 139**, YouTube's HE-AAC: a video in AAC alone plays its
  AAC-LC stream, format 140.

## Stream addresses expire

- **How long they last.** A stream's address works for some hours, as
  its `expire` parameter tells, or six hours when it doesn't tell.
  MixMusic keeps each stream it found until 30 minutes before it expires,
  then finds it again, so that a track started near the expiry plays to
  its end.
- **A refused address.** When YouTube refuses an address while a track
  plays (HTTP 403), MixMusic finds the stream again and goes on from the
  byte it reached.
- **A refused way.** Of one refusal, a new address found the same way
  often plays, and fast. But now and then YouTube refuses the audio of the
  streams one way finds, for a network or a while, and that way then finds
  another of the same kind, refused too. The player API and yt-dlp's quick
  run both ask as the visionOS app, so once YouTube refused two streams of
  a track they found, MixMusic finds it again with yt-dlp's full run
  first, for 10 minutes, and every track while it refused one of two
  tracks so. The visionOS ways still look when the full run finds
  nothing, or takes more than 40 seconds. This takes a JavaScript runtime:
  without one, yt-dlp's full run asks as the visionOS app too, and
  MixMusic keeps the usual order. The log
  says which way found each refused stream, and YouTube's answer. When
  nothing it finds plays, the track says "YouTube refused to send its
  audio; try again in a while", and asks to update yt-dlp only while a
  newer one is out. Before 0.5.15 it found the stream the same way again,
  and always asked to update yt-dlp.
- **`available_at`.** YouTube refuses a stream that yt-dlp found for a few
  seconds after it gave out the address: its own player would show an ad
  meanwhile. yt-dlp tells the moment YouTube starts to serve it,
  `available_at`, and MixMusic waits until then, up to 30 seconds, rather
  than ask at once and be refused. Before 0.5.1 it asked at once, and such
  a track failed with "YouTube refused to send its audio". Streams of the
  player API play at once, and the next track is looked up a second into
  the one before, so the wait seldom shows.
- **Never in the log.** A stream's address carries your IP address, so
  the log never keeps one.

## Servers that don't answer

YouTube keeps each stream on several of its media servers, and the
stream's address names all of them. When the one MixMusic asks doesn't
connect within 3 seconds, the TLS handshake included, MixMusic asks the
next, as YouTube's own player does, and for 10 minutes asks the others
before the one that didn't answer. Any answer of a server, a refusal too,
is the stream's: no other server is asked then. Before 0.5.9, such a track
waited on its one server and failed with "MixMusic could not reach
YouTube's audio servers", while other tracks played.

A stream that stops coming, or whose connection drops, connects again from
the byte it reached, for up to two minutes:
[the audio engine](audio-engine.md#buffering) tells how.

## Live streams

Live videos, such as YouTube's 24/7 radio channels, play for as long as
the broadcast goes on.

- **How.** YouTube gives a live video's audio as an HLS media playlist
  (RFC 8216) of AAC in packed audio, format 234, or 233 with data saver.
  MixMusic loads the playlist again about once per segment's length, and
  fetches each new segment once, in order.
- **How far behind.** It starts three segments from the end of the
  playlist, as RFC 8216 asks of a player, about 15 seconds behind the
  broadcast, which leaves room to ride out a slow network.
- **After a pause.** MixMusic holds up to four segments you haven't heard
  yet, then waits. Played again, the stream goes on from where it was
  while YouTube's playlist still has the next segment, which it does for
  about an hour; after a longer pause, it goes on from near the live
  edge.
- **What's different.** The player bar and the mini player say "live" in
  place of a time, with no seeking, and Previous goes to the track
  before. A live stream plays at 1× and at its own level, as YouTube
  measures no loudness of it. MixMusic finds its stream again before the
  address expires. A live stream is never kept in the offline cache,
  never downloaded and never scrobbled, and it doesn't cast yet. It ends
  when the broadcast does.

## Surround mixes and what they need

Some tracks have a 5.1 surround mix beside their stereo one, which
[the audio engine](audio-engine.md#surround-sound) plays: AC-3, format 380,
or E-AC-3, format 328.

- **Asking a TV app.** YouTube lists no 5.1 audio to the visionOS app.
  So, at the same time, MixMusic asks the player API as YouTube's app for
  Samsung's TVs, which YouTube tells of a video's AC-3 and E-AC-3. A
  track doesn't wait for that answer: it starts as soon as its stereo
  stream is found and checked, and when the answer comes after, the 5.1
  button shows a moment later, and on later plays of the track at once.
  Before 0.5.11, a track waited up to half a second for the answer,
  which on a slow connection often came late or not at all.
- **yt-dlp and a JavaScript runtime.** The addresses of these streams
  need a challenge solved, which only yt-dlp does. MixMusic has it find
  the mix only when it is asked for, as you press 5.1 or a track starts
  with "Play 5.1 surround when a track has it" on, once a track, in about
  3 seconds; YouTube serves it a few seconds after. The track plays in
  stereo meanwhile, and goes on in 5.1 from where it is once YouTube
  serves the mix; before 0.5.11, it was silent until then. Without yt-dlp
  and a runtime, no 5.1 is offered.
- **Which.** AC-3 first, then the mix of the most bits, of the original
  audio track.
- **Offline.** Downloads keep the stereo audio only, which plays while
  you're offline; the offline cache keeps the 5.1 mix beside it.

## The picture of music videos

A song's own picture is its official music video's, played muted over the
song's sound: the page is told the song's clock moved by where the song
starts in the video and at the speed the video plays it, which
`internal/align` measured (`lyrics-timing.json`), and the cover stays until
that is known. The video is found by YouTube Music's own pairing of the song
(the `counterpart` of its "next" answer) or a search of its videos, both of
its undocumented app API, and kept in `song-videos.json`.

Turn on "Show the video of music videos" in Settings › Playback › Music
videos, or choose Video in the switch by the quality while a song or its
official video plays; what someone uploaded has a video button by the
transport.

- **What shows it.** It shows only for official music videos and other
  uploads, and, with "Show the music video of songs", for a song's official
  video (below), never for live streams. MyGo draws no video, so a web
  view of the main window shows a page of MixMusic's own over the cover,
  which plays the picture, muted, through the browser's Media Source
  Extensions. The sound stays in MixMusic's engine, with its equalizer and
  its speed, and the picture follows the engine's clock, which MixMusic
  sends it four times a second.
- **Where it comes from.** YouTube lists a video's pictures beside its
  audio, as streams without sound. MixMusic picks the codec the web view
  plays best, then, on Auto, the smallest picture at least 1.5 times the
  frame it shows in at the zoom, or as many pixels as the frame has on a
  sharper display, of at most 1080 lines, and of two of a size the one of
  at most 30 frames a second. The frame is the view's largest: 420 points
  across for the square, so that it takes 360p at 100%, and the width of
  the display for the larger view, so that resizing the window keeps the
  picture. A height chosen in Video quality picks the picture of that
  height, in the first codec that has it, or else the nearest lower one;
  heights are named as YouTube names them, a picture of 1920 × 800 being
  1080p. Over a metered connection it's the height chosen for that, if one
  is. With data saver, else, the smallest. Its stream proxy serves it to
  the page a part at a time, as the index at the start of the stream tells.
- **What it costs.** About 3 MB a minute more than the sound at 360p,
  under 1 MB with data saver, about 9 MB at 1080p and 100 MB at 2160p,
  more at 60 frames a second
  ([Playing music](playing-music.md#the-picture-of-music-videos) has the
  cost of each height), fetched only while the picture shows and
  plays: nothing on another page, with the window hidden or minimized, or
  with the mini player open, unless the mini player's video is on
  ([the video in the mini player](desktop.md#the-video-in-the-mini-player)),
  which plays it in its own cover or window instead of the main window's.
  The web view takes memory, and closes a minute after the last picture.
- **What it needs.** WebView2 on Windows, WebKitGTK on Linux. Without
  them, the cover stays. While your system asks for less motion, a button
  on the cover plays it.

## Downloads and the cache

MixMusic keeps audio on disk two ways:

| | Offline cache | Downloads |
|---|---|---|
| What | tracks you played, once their whole audio came, but not audio of 96 MiB or more, as a long episode | tracks, albums, playlists, mixes and liked songs you download |
| How long | until it is full: the tracks played least recently go first | until you remove them |
| Where | `audio` in the cache folder | the downloads folder, which Settings › Playback › Downloads can move |
| Quality | the best they played in, or were fetched ahead in: a better one takes the place of a lower one | Download quality's, as each download was added, or made again |
| 5.1 | kept beside the stereo audio, while 5.1 is on | stereo only |
| Audio track | the one that played, apart from the others | Audio language's, as each download was added |
| Clearing | Settings › Playback › Offline cache › Clear tracks | Remove download in its menu, or remove all downloads in Library › Downloads |

- **Which comes first.** A track plays from its download, then from the
  cache, then from YouTube. Downloading a track the cache holds moves it
  out of the cache, with no network.
- **How downloads go.** Two at a time, the oldest first, a few seconds
  apart. A download that stops goes on where it stopped, after a restart
  too, when YouTube sends the same file. Downloads wait while you're
  offline, on a metered connection unless you allow it, for 15 minutes
  once YouTube turns one down, and on a full disk. A track YouTube won't
  send fails with why; others try again after 30 seconds, 2 minutes and
  10 minutes.
- **What they hold.** The downloads folder holds each track's audio,
  `audio/<video id>.webm`, or `.m4a` for a track in AAC, or
  `audio/<video id>.<language>.webm` in an Audio language other than
  Original, its lyrics beside it, `audio/<video id>.lyrics.json`, its cover
  in `art/`, and an `index.json` of what it holds. Its paths are relative,
  so the folder moves whole. The cache's file names tell the quality too, as
  `<video id>.normal.webm`.
- **Spotify tracks** download as their recording on YouTube Music. A live
  stream doesn't download.

## Proxies

MixMusic connects through a proxy when one is set, for every request it
makes: the catalog, the streams, the covers, lyrics, Spotify, plugins'
`fetch`, updates and yt-dlp. **Settings › Desktop › Network › Proxy**
chooses which, on every computer:

- **System**, at first, as before 0.5.14: the proxy the environment
  names, else the one of the system's settings, as below.
- **No proxy** connects directly, whatever the environment and the
  system's settings name.
- **Manual** connects through the proxy you give, whatever the
  environment and the system's settings name, as below.

No proxy and Manual come before `HTTPS_PROXY` and the system's
settings, so that a choice made in MixMusic isn't overridden unseen. A
change applies from the next request, with no restart; requests under
way keep their connections. Loopback addresses, such as `127.0.0.1`,
never take a proxy, and neither do casting, remote control and the
router that forwards a room's port.

### A proxy of your own

Manual takes one address, such as `socks5://192.168.1.2:1080`, and the
**Type** list beside it writes the same address with another scheme. Six
kinds work:

| Type | Scheme | Names resolve |
|---|---|---|
| HTTP | `http://` | at the proxy |
| HTTPS, TLS to the proxy | `https://` | at the proxy |
| SOCKS4 | `socks4://` | on your computer |
| SOCKS4a | `socks4a://` | at the proxy |
| SOCKS5 | `socks5://` | at the proxy for MixMusic; on your computer for yt-dlp |
| SOCKS5h | `socks5h://` | at the proxy |

The address is checked as you type: a host, a name or an IP address,
and a port from 1 to 65535, in at most 200 characters, with no spaces,
path, query or fragment. An address with no scheme is an HTTP proxy's. A
bad one isn't saved, and its error shows two that are. An empty field
connects directly. A proxy sees every address MixMusic reaches, so a
free one you don't know may be unsafe.

- **User name** and **Password**, both optional, sign in to HTTP and
  HTTPS proxies (Basic) and SOCKS5 proxies; a SOCKS4 proxy takes the
  user name as its user ID. The password stays in your system's
  [credential store](data-and-privacy.md#sign-ins), never in
  `settings.json`, which plugins can read, and yt-dlp gets it in its
  environment, off its command line, which the computer's other
  programs can read.
- **Bypass** lists the addresses that connect directly, separated by
  semicolons, in the form of Windows' bypass list: `<local>` for the
  names without a dot, `*.example.com`, `10.0.0.0/8` or `host:port`. At
  first, `<local>` and the private ranges: `10.0.0.0/8`,
  `172.16.0.0/12`, `192.168.0.0/16`, `169.254.0.0/16`, `fc00::/7` and
  `fe80::/10`.
- **Streams connect directly**, off at first, has yt-dlp, the requests
  of YouTube's player and the audio skip the proxy together, never one
  alone, as YouTube may refuse a stream from another address than the
  one that found it.

**Web pages**, such as Google's sign-in and Spotify in MixMusic, take
the choice from the next start on Windows, where WebView2 is given it as
it starts, and MixMusic answers an HTTP proxy's sign-in. WebView2 speaks
SOCKS4 without its 4a extension, so it resolves the names itself
through a SOCKS4a proxy, and signs in to no SOCKS5 proxy. On macOS,
Linux, Android and iOS, web pages keep the system's proxy settings:
MixMusic can't set theirs until MyGo has a way to, and says so under
Proxy while No proxy or Manual is chosen.

### The system's proxy

With System, the environment comes first, then the system's settings,
as browsers follow them:

- **The environment.** When `HTTPS_PROXY`, `HTTP_PROXY`, `ALL_PROXY` or
  `NO_PROXY` is set, in capitals or in lower case, the environment
  decides alone: `HTTPS_PROXY` for secure addresses, `HTTP_PROXY` for
  the others, `ALL_PROXY` for those without one of their own, and none
  for the hosts `NO_PROXY` names. With `NO_PROXY` alone, everything
  connects directly. Before 0.5.14, only `HTTPS_PROXY` and `HTTP_PROXY`
  did.
- **Then the system's proxy settings**:
  - **On Windows**, automatic setup first, by detecting the settings or
    by a setup script, which Windows answers for each site and MixMusic
    remembers for 5 minutes, then the proxy server you set, unless its
    bypass list names the address.
  - **On macOS**, the proxies of System Settings › Network, with their
    exceptions, and automatic setup by a setup script (a PAC file).
  - **On Linux**, GNOME's proxy settings, or KDE's and setup scripts
    through libproxy, as GIO reads them; in the Flatpak, those the
    desktop portal passes on.
- **It follows them** as VPN and proxy apps turn them on and off: on
  Windows as they change, on macOS and Linux within 5 seconds. When the
  settings can't be read, as with a setup script that fails, or without
  GIO on Linux, MixMusic connects directly.
- **yt-dlp goes the same way.** MixMusic hands it the proxy where
  yt-dlp wouldn't find it itself: yt-dlp reads the environment, Windows'
  proxy server and macOS's manual proxies, but no setup script, and none
  of Linux's settings.

Before 0.5.9 on Windows, and 0.5.14 on macOS and Linux, MixMusic
connected directly, so on a network that lets traffic out only through
a proxy, songs were found but didn't play.

### Test connection and errors

**Test connection** asks YouTube Music's `generate_204` address, which
YouTube doesn't document and the online check asks too, the way
MixMusic's requests go, with 10 seconds to connect and 10 to answer. It
says what happened: connected, and how fast; the proxy didn't answer;
the proxy refused the sign-in (HTTP 407, or the SOCKS proxy's refusal);
another HTTP status, shown; or time ran out.

A song, a search or a run of yt-dlp that fails at the proxy says so,
naming it: "The proxy at host:port did not answer", "The proxy at
host:port refused the sign-in", or the status it answered. "This track
is not available in your country" names the proxy too, as the proxy's
address decides the country YouTube sees. Each offers **proxy
settings**, which opens Settings › Desktop › Network, or Windows' proxy
page while MixMusic follows Windows' settings.

The log says what MixMusic connects through, and when that changes, and
[Track info](playing-music.md#track-info) names the proxy a track's audio comes
through, without user names or passwords.

### IP version

**Settings › Desktop › Network › IP version** chooses Automatic, at
first, IPv4 only or IPv6 only, for every request and for yt-dlp
(`--force-ipv4`, `--force-ipv6`), from the next connection. One version
alone helps where the other is broken, as an IPv6 route that times out.
An IP address, as a cast device's or a server's on your network,
connects as it is.

### DNS over HTTPS

Where a network blocks or rewrites the names of YouTube or Spotify
through DNS, songs aren't found or don't play, and the system's DNS is
the only way round it, for every app at once. **Settings › Desktop ›
Network › DNS over HTTPS** looks the names MixMusic connects to up
through a resolver of your choice instead, as an
[RFC 8484](https://www.rfc-editor.org/rfc/rfc8484) query, over HTTPS:
**Off**, at first; **Cloudflare**, **Google**, **Quad9** or **AdGuard**,
whose resolver that filters nothing; or **Custom**, with an
`https://…/dns-query` address, which has to be `https://` and is refused
with a message otherwise. No key or account is needed.

- It covers every request MixMusic makes through its connections: the
  audio, downloads, covers, lyrics, plugins' `fetch`, updates and the
  online check. It looks up IPv4 and IPv6 addresses, or only one with
  [IP version](#ip-version), keeps each answer for its time to live, and
  tries the addresses in turn, the next after a quarter of a second, or
  at once when an attempt fails. A change applies from the next
  connection, with no restart.
- **The resolver you chose sees every name MixMusic looks up**, which
  [Data and privacy](data-and-privacy.md#what-each-feature-sends-where)
  tells. It helps only where a network blocks by DNS, not where a service
  limits a country.
- Each of the four is reached at the addresses its provider documents,
  so that reaching it needs no lookup of its own. A custom address's own
  name is looked up through the system's DNS, unless it is an IP address.
- **When the resolver fails, the request fails.** The error names the
  resolver, "the DNS-over-HTTPS resolver Cloudflare could not look the
  name up", and nothing falls back to the system's DNS: a resolver you
  chose is one you want the names to go to, so a quiet fallback would
  show them to the system's. A name that doesn't exist isn't a failure:
  it is an unknown host, as before.
- Names of your own network stay with the system's DNS, which a public
  resolver can't answer for: a name without a dot, or ending in
  `.local`, `.lan`, `.home.arpa`, `.internal` or `.localhost`, as your
  music server's may be, and an IP address.
- **With a proxy**, the proxy looks up the names it connects to for an
  HTTP or HTTPS proxy, and for SOCKS5, SOCKS5h and SOCKS4a, which are
  given the name; the resolver isn't asked for them. The name of the
  proxy itself is the system's to look up. SOCKS4, which takes IPv4
  addresses only, is the one that needs an address from MixMusic: the
  resolver looks it up, IPv4 only. A query to the resolver goes straight
  to it, not through the proxy.
- **yt-dlp and the web pages keep the system's DNS.** yt-dlp has no DNS
  option, and neither WebView2 nor the other web views take a resolver
  from MixMusic. The audio itself, once yt-dlp found its address, comes
  through MixMusic's connections, and so through the resolver.

## "Sign in to confirm you're not a bot"

YouTube sometimes answers a request with "Sign in to confirm you're not a
bot", which it asks of a visitor it doesn't trust.

- **Through the player API**, MixMusic drops the visitor ID YouTube
  doesn't trust, takes the new one YouTube's answer carries, or asks for a
  new one, and asks once more. Refused that way for three tracks in a
  row, it leaves the player API to yt-dlp for a few minutes, as above.
- **Through yt-dlp**, the track's alert says "YouTube asks to confirm
  this is not a bot" and tells computer users to sign in to YouTube Music
  in Settings › Accounts and turn on Play audio as your account for
  sign-in prompts, update yt-dlp in Settings › Playback › Tools, or wait
  a while, change network or turn off a VPN. **details** lists those
  steps under **What to try**, leaving out sign-in or the switch when
  an account step shows it is already done. Signed-in users with **Play
  audio as your account** off get **play as your account** on the toast
  and can open **details** from Settings › About › Recent playback
  errors. When yt-dlp hears "try again later", the track says "YouTube is
  turning down requests from this network for now".
- **On phones, tablets and TVs** (which have no yt-dlp or Play audio as
  your account), the player API's bot-check alert and **What to try**
  show only waiting, changing network or turning off a VPN.
- **What to do.** Wait a while and play the track again. Signing in to
  YouTube Music alone doesn't change it, as MixMusic asks for streams
  signed out. With Play audio as your account on Every track, yt-dlp asks
  as your account first, at the best quality; with Only when YouTube asks
  to sign in, after the check of bots stopped the track; with it Off, the
  toast offers **play as your account**, for that track. An old yt-dlp fails more often as YouTube changes: Settings ›
  Playback › Tools shows whether yours is up to date.
  [Troubleshooting](troubleshooting.md) has more.
