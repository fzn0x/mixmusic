# Casting

MixMusic plays on cast devices, Chromecasts, Google Home and Nest speakers
and TVs with Chromecast built in, through their default media receiver,
which plays the media at a URL it's given and shows its title, artist and
cover on a screen; and, the same way, on DLNA and UPnP media renderers and
on FCast receivers.

- **`internal/cast`** finds the devices and speaks to them, in Go, with no
  library: the Cast v2 protocol, from its public descriptions.
  - `Browse` asks for `_googlecast._tcp.local.` by mDNS, as a one-shot
    querier (RFC 6762, 6.7): from a port of its own, to the mDNS group on
    each of the computer's networks, so the devices answer it directly, and
    MixMusic listens on no port of mDNS's. The few DNS records it reads,
    PTR, SRV, TXT and A, it reads by hand (`dns.go`); a device that
    answers the first question alone is asked for the rest. The TXT record
    tells the device's ID, its name (`fn`) and its model (`md`). A group
    of speakers, made in the Google Home app, answers as a device of its
    own, with the model "Google Cast Group", on a port of its own at the
    address of the speaker that leads it: it is a `Device` with `Group`
    set, and plays as any device.
  - A `Session` connects over TLS to the device's port, 8009, with the
    protocol's frames: a 4-byte length, then a `CastMessage` protocol
    buffer, whose seven fields `message.go` writes and reads by hand. It
    pings the device every 5 s, answers its pings, and takes it for lost
    after 16 s of silence. It launches the default media receiver,
    `CC1AD845`, or joins it where it runs, connects to its transport, and
    loads, plays, pauses, seeks and stops the media, sets the volume, and
    hears the device's statuses: of the media, which come as it changes,
    statuses of media a later load took over from left out, and of the
    receiver, whose volume shows in MixMusic and whose end, as another app
    takes the device over, ends the session. Devices have certificates of
    their own, which aren't checked: the connection is encrypted, and
    MixMusic doesn't ask the device to prove what it is.
  - The receiver's queue (`queue.go`), as Google documents its messages
    (`cast.framework.messages`): `LoadQueue` sends `QUEUE_LOAD` of
    `QueueItem`s, each with a `preloadTime` of 20 s, `InsertQueue`
    `QUEUE_INSERT` at the end, `RemoveQueue` `QUEUE_REMOVE`, and the
    device's numbers of the items come from `QUEUE_GET_ITEM_IDS`, or from
    the answer's status, which lists them, where the device doesn't take
    that. No message goes over the protocol's 64 KiB: a queue's load holds
    the items that fit, the first and the next 3 at least, bare of their
    metadata if need be, and an insert takes as many messages as its items
    need; the connection sends no bigger message. A
    status tells its item (`currentItemId`) and the one the device loads
    next (`loadingItemId`), and a status of a later media session that
    plays an item of the queue is the queue's, not another sender's.
  - `casttest` is a fake device for tests, a TLS server on the loopback
    address that speaks the protocol and keeps the messages it gets, and an
    mDNS responder for it, with DNS and frames of their own, apart from
    the package's.
- **`internal/upnp`** finds media renderers and plays on them, with no
  library. `Search` sends SSDP's M-SEARCH for `MediaRenderer:1` three
  times in 2.5 s, from a port of its own, never UDP 1900, which Windows'
  SSDP service holds, to the SSDP group on each of the computer's networks
  (`dnssd.SendToGroup`). It keeps the answers from private or link-local
  IPv4 hosts whose description, and the control addresses of their
  services, are their own, with an AVTransport of any version. A `Session`
  sends SOAP actions: `SetAVTransportURI` with DIDL-Lite metadata, `Play`,
  `Pause`, `Seek`, `Stop`, `SetNextAVTransportURI`, RenderingControl's
  volume and mute, and ConnectionManager's `GetProtocolInfo`, whose sink
  tells the formats the renderer plays. It asks `GetTransportInfo` and
  `GetPositionInfo` every 1 s while the renderer plays, every 0.6 s
  otherwise, and the volume every 5 s, and turns them into `cast`'s media
  statuses: a stop within 4 s of the end is the end, a track address that
  isn't MixMusic's ends the session as another app's, and so do 10 failed
  polls in a row. Media loaded to wait paused isn't sent until it plays.
  The renderer gets the track after the one it plays with
  `SetNextAVTransportURI`, and a poll that finds it went on to that one
  tells the end of the one before and a status of the next, whose load
  takes it in rather than loading it again. `upnptest` is a fake renderer
  over HTTP on the loopback address, and an SSDP responder for it.
- **`internal/fcast`** finds FCast receivers under `_fcast._tcp` with
  `internal/dnssd`, and speaks protocol v4 to one whose `v` TXT value is 4
  or more: the plaintext `Version`, then TLS 1.3 on the same connection,
  the receiver's key checked against its `fp` TXT value (the SHA-256 of its
  SubjectPublicKeyInfo, in base64), never v3 then; then FlatBuffers
  messages, which `flat.go` writes and reads by hand, each offset aligned
  as FlatBuffers' verifier asks. An older receiver gets v3, in JSON. The
  session pings a receiver silent for 3 s and ends after 6 s. FCast has no
  mute: a muted receiver's volume is 0. A v4 receiver has a queue
  (`queue.go`): `LoadQueue` sends a `Load` of a `Queue` that plays on by
  itself (`autoplay`), `InsertQueue` and `RemoveQueue` send `QueueInsert`
  at its back and `QueueRemove` by index, and the receiver tells
  `QueueItemSelected` as it goes on, after `Ended` unless it went on with
  no gap. The protocol numbers the items by their place alone: the session
  numbers them itself, as `cast`'s queue does. A v3 receiver turns a queue
  down. `fcasttest` is a fake receiver of both versions, with a key of its
  own and its own FlatBuffers, which it checks as the verifier does, and a
  queue.
- **The player** (`internal/player/output.go`) plays the queue as it does,
  through a `Stream`; `SetOutput` gives it the cast device's in the
  engine's place, on its goroutine, and loads the current stream again
  there, where it was, playing or paused as it was. On a cast device the
  volume is the device's, which the settings don't keep, and tracks don't
  crossfade. Spotify tracks that play on a Spotify device stay there. A
  stream that queues (`player.Queuer`, `queuer.go`) is told after each
  task, when it changed, the current entry and the entries the queue
  moves on to by itself after it, up to 99: past those it passes over,
  round it on repeat all, at least 3, the current one again on repeat
  one, each with where it starts and the speed of its kind. They stop
  before one whose label a move would check first, one a Spotify device
  plays, one prepared as a live stream, one that can't play while the
  network is gone, and where the sleep timer stops the music. The stream
  tells `Ended` as its device goes on by itself, and the player moves on
  as at the end of any track.
- **The app** (`internal/app/cast*.go`) looks for devices a few seconds
  after start, then every 45 s and as the cast menu opens, though not on a
  phone in the background (`lookEvery`, `sight.go`), and lists those
  seen in the last 3 minutes. `castOut` turns the player's stream commands
  into the session's, one after another beside the player's goroutine, and
  the device's statuses into the engine's events: the position moves on
  between them, and the device is asked where it is every 5 s. The engine's
  events go nowhere while casting. A renderer's or a receiver's session is
  a `castOut`'s as a Google Cast session is (`castkinds.go`), and picks
  the format its device plays (`castformats.go`): Opus in WebM only where
  it lists it, else the stream's AAC (`stream.AACPath`), and a song on this
  computer in its own format. A Google Cast session takes a stream as it
  comes, and a song on this computer in its own format
  (`googleSource`): the default media receiver plays the kinds of
  `fileFormats`, but FLAC beyond 96 kHz and 24 bits and WAV of
  floating-point samples, which are refused, with why (`googleBeyond`).
  The library's other kinds, Apple Lossless, AIFF, Monkey's Audio, `.aac`,
  WebM and Matroska, aren't cast.
- **The user's music server** (`castsourced.go`, #1819): a track of it goes
  by the same formats and bounds, as the server tells them of its file:
  the copy the offline cache plays, else the stream Server quality asks
  for, else, where the device plays neither, an MP3 the server makes
  (`sources.Transcoder`), which takes no call to ask for and doesn't join
  the cache. MixMusic fetches it and serves it (`castSong`), so that
  neither the server's address nor the sign-in reaches the device, nor the
  address of the cover, which comes through the artwork store. Each
  request of a file reads its own part of it, by ranges
  (`sources.Ranged`). A transcode, or the file of a server that answers no
  ranges, is fetched once for all the requests (`sources.Reader` with
  `Options.Once`, each with a `View`), and held in memory while the track
  is cast or queued: a request waits up to 5 s for it to come whole, for
  its length and for seeking, and gets it as it comes after that; one of a
  part past its start waits as long as it takes. One the server drops is
  cut short, not ended. A copy the cache lets go of while it is cast goes
  on from the server, asked then for the same quality (`castSong.source`).
  What Server quality asks for joins the offline cache once it came whole.
  Tracks queued ahead need the server's word of their file first: it is
  asked of 10 at once beside the player, and the device's queue is brought
  in line then (`castSourcedAhead`).
- **The device's queue** (`castqueue.go`): `castOut` is the player's
  `Queuer`. Its load of a track on a device with a queue (`castQueue`:
  Google Cast, FCast v4) loads the entries after it too, but for a track
  to wait paused, which loads alone, as before, and the entries after it
  join the queue that load makes. 100 ms after what comes next changed, it
  brings the device's queue in line: the items the device played go, the
  part after the one it plays that still matches, by entry and by the
  address and type each was handed as, stays, and the rest is replaced. A renderer (`castNext`) gets the first
  of them, unless it starts elsewhere than at its start. The addresses of
  those tracks are found without the network (`castahead.go`), as
  `PrepareStream` gives them: a YouTube Music track's, or a Spotify
  track's recording's once found, which is then looked for, in 5.1 where
  it's known to have some, or a song on this computer's file, and its
  audio only as the device fetches it. A device that goes on to the next
  item by itself tells it by the item of its status: the output tells the
  player `Ended`, and takes the player's load of that entry as what the
  device plays (`adopt`), sending only the speed of its kind again;
  meanwhile `Unload` stops nothing, and a player that moved on elsewhere
  stops the device. The end of an item with one after it waits up to 3 s
  for the device to go on. While items are inserted, the device's
  statuses wait for their numbers (`holdBack`), and are taken in their
  order once those come: an item it went on to meanwhile would be one
  MixMusic doesn't know, and the end of the one before the end of the
  queue. A device that turns its queue, or a change of it, down, or fails
  an item it went on to, plays one track at a time from then on, as
  before.
- **The audio** comes from MixMusic: the addresses the player plays are
  MixMusic's own, which no device can open, and YouTube's streams need the
  proxy, which fetches them in chunks, waits for YouTube to serve them, and
  serves downloads and the cache first. `castServer` serves the proxy's
  `/yt/` paths, only while casting, at a port of its own on the address
  that reaches the device, to that device's address alone, under a random
  128-bit token. It serves the file of a song on this computer, and the
  cover the index keeps of it, at the addresses handed to the device, only
  while that track is the one cast or one queued on the device after it
  (`castServer.keep`), and no other path. A device asks for a song in
  parts, with requests that know nothing of each other: all are answered
  from the file the first came from (`stream.Held`), until the song is cast
  again (`castServer.anew`), though its quality changed or a download was
  made since (#1662). Its address has a number before the path then
  (`castServer.turn`): Chrome keeps what it fetched of an address for some
  minutes, though told not to, and asked for the rest of the first file in
  the second. A renderer goes on by itself to the song it was handed
  ahead, and only tells that the one before ended: the load that follows
  keeps that song's file (`castOut.went`), and its address too when that
  names the Audio language of the settings, as the track wasn't found yet,
  and the load the very track (`castSame`). A request from another address
  is turned away, and the log tells it once: which speaker of a group
  fetches the audio is to be checked on a real group, where the one that
  leads it is taken to. A renderer or a receiver fetches the addresses handed to
  it, with a file extension, served as the type it was told, a renderer with
  DLNA's `transferMode.dlna.org` and `contentFeatures.dlna.org` headers
  (`DLNA.ORG_OP=01`) over at most 8 connections at once. A load the device
  fails without fetching anything is told as a firewall's doing.

Not yet: live streams, converting a song beyond a Google Cast device's
bounds, lyrics on screens, a receiver of MixMusic's own, AirPlay, and
video.
