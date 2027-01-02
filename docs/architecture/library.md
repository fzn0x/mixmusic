# The library and downloads

- **`internal/library`** keeps liked and disliked songs, mixes, the history
  and the artists followed in MixMusic ([Following artists](follows.md)),
  in `library.json`, and every play, for the stats, in the play log
  below. A mix's cover
  that the user chose is a file of `mix-covers/` in the data folder,
  which the mix names (`Playlist.Cover`): its centre square, at most 600
  pixels across, a JPEG, or a PNG where it isn't opaque, under a name of
  its own each time, so that the windows never show an older image of
  the same address (`internal/app/mixcovers.go`). A GIF that moves keeps
  its centre square, every frame, as a GIF of the same name beside the
  still of its first frame (`artwork.SquareGIF`,
  `Collection.MovingMixCover`), which moves in the head of the mix's
  page (`movingcover.go`). The mix's artwork is
  then `mixcover:<name>`, which the windows read from the file, as
  they read the local covers (`localArt`); deleting the mix, or going
  back to its songs' covers, removes the file (`mixcover.go`).
- **Mixes kept in step with YouTube Music** (#642): a linked mix holds
  its link, `Playlist.YouTube` (`internal/library/links.go`): the
  playlist's ID, the account or brand channel it is of (`youtubeKey`,
  without the index of the Google account in the session), the mix's
  name it last took, the video IDs last sent, with repeats, and
  `Unsent`, which `editPlaylist` sets in the same write as an edit that
  changes the mix's tracks or name, and tells the app of
  (`OnLinkedEdit`). `Collection.LinkMix` finds the mix's videos as a save
  does (`trackVideos`), makes the playlist with the first 50, up to the
  first that comes again, and adds the rest with
  `youtube.ChangePlaylist`, which sends adds, removals, moves and a
  rename 50 actions to an edit of `browse/edit_playlist`, as the save's
  writes go (`batch.go`). The app's sends (`internal/app/mixsync.go`)
  wait 5 seconds after the last edit, then at the next start, as the
  accounts change, or after a failure, longer each time: a send reads the
  playlist whole, and `planSend` (`mixsync_plan.go`) works out what to
  take out, only what it sent that the mix holds fewer times now, what
  to add, and the moves, along the longest run of entries already in
  order, that put the mix's tracks in its order while the songs added on
  YouTube Music keep their places. A track that couldn't be looked for
  fails the send, rather than take out what it sent of it. The page of a
  linked mix brings back the edits made there as it opens or is
  refreshed (`bringingBack`, `Collection.BringBackMix`): `planBack`
  takes in the songs beyond those sent and those the mix holds, after
  the mix's track of the entry before them, and takes out the songs sent
  that are gone, but none not sent yet, and nothing on an empty answer.
  One lock of each mix keeps its link, sends and bring-backs apart; a
  bring-back waits for a minute after a send's write, which a read may
  not show yet. A playlist YouTube Music says isn't there, and that isn't
  among those the user may add to, unlinks the mix.
- **The play log** (`internal/library/playlog.go`): the history of
  `library.json` keeps the last 1,000 plays, for History and Recently
  played, and the file is written whole on each change; every play that
  counts goes to `plays.jsonl` too, beside it, a line of JSON each, the
  oldest first, with no cap: when it counted, to the second, how long
  it sounded so far, the track's ID, source, title, artists and album
  with their IDs, the album's year where the track tells it
  (`media.Track.Year`: Spotify's tracks, an album page's, a file's
  tags), and its listed length, and no covers. As the play ends, the
  player tells how long it sounded in all (`Heard`), which a heard line
  of its own appends, `{"heard": <the play's time>, "heardMs", "id"}`:
  the reader applies it to that play among the last 64, and a whole
  write folds it into the play's line. Older versions skip heard lines
  as lines that don't read. A play of no time heard, as those written
  before #544, counts its listed length. A line of a real track is some 270 bytes, so
  the log grows by about 1 MB a year at 10 plays a day. `RecordPlay`
  appends to it: a play whose append failed waits in memory for the
  next, a line cut short is written again after a line break, and the
  reader skips a line that doesn't read, as one a crash tore, and a play
  that is the one before it again. Clear history, and the copies of a
  song (`Retarget`), write it anew, whole (`store.Replace`). The first
  start without it fills it from the history, once: a log that is there
  is never filled again. Remove from stats (`RemoveFromStats`) writes it
  anew without a track's plays, and changes the library's version, for
  the Plays sort. It is read as the library opens, a line at a
  time, into memory, where each track is kept once: a line holds its
  track after the play's time, alike in each line of the track, so that
  one read before needs no decoding. `Stats`, `StatsOf`, `Recap`,
  `RecapYears` and `PlayCounts` sum it, and keep their sums
  (`statsmemo.go`) until the log or the library changes. `StatsOf` sums
  a `Span` of local time, from its start up to its end, with the totals
  of the span before it, a chart of its days or its months, the minutes
  by hour, weekday and decade, and a `Ranking` of every track, artist
  and album, which the copies of the sums share; `Stats` of the last
  days is the span of today and the days before, whole days, so that
  its sentence and its chart count the same plays. A top track takes its cover and the rest from the history,
  the liked or disliked songs or a mix that holds it.
  `BenchmarkPlayLogOpen` and `BenchmarkPlayLogStats` measure them over
  years of made-up plays. A `Ranking` also holds the `Sittings` of the
  span: how often two artists played one after the other, the first
  artists of two plays in a row when the later counted within the
  earlier track's length and 15 minutes, counted as the stats are.
- **`internal/taste`** builds the taste map of Stats (#665) from a
  `Ranking`: the 60 most played artists, matched by name, leaving out
  podcast episodes, the "Unknown artist" of untagged files and a
  "Various Artists" with no ID; their bonds, 4 for each play of a track
  crediting both and 1 for each sitting, of which the 160 strongest
  show; constellations by weighted label propagation of at most 12
  rounds, ties by name, numbered by size; and a field layout of a fixed
  240 force steps from a point each name hashes to, then a pass that
  keeps stars 8 points apart. It takes no clock or random number, so the
  same plays draw the same map. The page (`statstaste.go`) builds it on a
  background goroutine once for each `Ranking`, which the stats memo
  hands back until the plays change, and only draws it: the work on the
  window's thread stays that of 60 stars and 160 lines, whatever the
  history holds.
- **The library search** (#922, `librarysearch.go`, `internal/libsearch`)
  is an index in memory of the lists the app has read: the liked songs,
  each mix, the downloads, the songs and playlists and albums of the
  services that were opened. A part is one list, set by key and replaced
  whole when it changes; a track in several parts is held once, with the
  parts that hold it, which the results tell as where it's kept. The shell
  keeps it current each frame (`keepLibrary`) from the library's version,
  the downloads' version and `loadStamp`, which counts the answers of the
  loads; each list is looked at again only when its stamp (a load's answer
  or a hash of its track IDs and times added) changed. Nothing reads the network but Read
  them now. The files of this computer keep their own index
  (`localfiles.Index.Search`), searched live. A track costs about 450
  bytes (`TestMemoryOfALargeLibrary`: 22 MB for 50,000), and a search of
  50,000 takes about 1 ms (`BenchmarkSearch50000`). Recently added
  sorts by `media.Track.Added`, Unix milliseconds, 0 for unknown (#1249):
  `Library.SetLiked` and `LikeAll` stamp a like, the downloads' snapshot
  stamps each track with its entry's `Added` (the time it was asked for),
  and Spotify's Web API (signed in with a Client ID) gives `added_at` of a
  saved song; the music files of this computer give the time their file
  was first found (`Index.SearchNewest` stamps it, and picks the newest
  matches, not the first by album), which `libraryFind` merges among the
  library's songs. MixMusic reads no time from YouTube Music's lists, from
  Spotify's web-session (`sp_dc`) lists, from a music server's starred
  songs or from the tracks of the playlists and albums of any service, so
  those songs stay undated; a song liked or downloaded in MixMusic is
  dated by that. A part
  keeps each member's time (a mix's, none), a song in several parts counts
  from the earliest, and the undated come after the dated by their place in
  their lists, as before. `library.json` has no version: the field is
  `omitempty`, so a library kept earlier opens with no times, and an
  earlier MixMusic ignores them. A restore keeps the time of a song liked
  here, the backup's only where here has none (`MergeData`), so an old
  backup doesn't take a re-liked song back; a restore's downloads keep the
  time they were first asked for (`AddRestored`), and the downloads'
  folders merge keeping the earlier.
- **`internal/localfiles`** keeps the index of the music on the user's
  computer, `local-files.json`: the music files of the folders the
  settings name (`musicFolders`), of the 20 extensions of `kinds.go`'s
  one list, which the Open dialog offers too, by path, with their size,
  time of change and tags, which `internal/tags` reads (ID3v2 and ID3v1,
  MP4's `ilst`, Vorbis comments and FLAC's PICTURE, the APEv2 tag of
  Monkey's Audio, WAV's INFO, AIFF's
  ID3 chunk and NAME and AUTH, Matroska's Tags), and whether the engine
  plays them, as `audio.Probe` tells, and how loud their ReplayGain or
  R128 tags (`internal/tags/gain.go`, of APEv2 too) tell they are; and
  beside it, `local-loudness.json`, MixMusic's measures of the files
  whose tags tell none (`loudness.go`, #923), each with its file's size
  and time of change, so that only a changed file is measured again, and
  the histogram of its blocks' loudness, of which an album's loudness is
  measured once all its files are. `internal/loudness` measures them by
  ITU-R BS.1770-4 and EBU R128, and `internal/app/fileloudness.go` runs
  the measures after each scan, one file at a time, paced, the file
  that plays first. A scan, at the start,
  when the folders change and on demand, reads only the files new or
  changed by their size or time of change, four at a time, drops those
  gone, and keeps those of a folder that can't be read until a scan
  reads it: a music folder that isn't there at the scan's end, as on a
  drive unplugged partway, and a folder in one whose list of files, or
  a file's information, fails to read other than as gone
  (`Folder.Unread`, which Settings counts; `Missing` looks at their
  files). Covers, held or
  beside the files, go to the cache's `local-art`, by their hash. A track's
  ID is its file's path in base64 (`file:<path>`), so that one in a mix
  or the queue plays as long as its file is there; the player plays it
  from the file (`prepareFile`), and it goes to no service: the matcher
  refuses it (`match.ErrLocal`), no radio starts from it, and a cast
  device isn't handed it. One whose file is gone is missing until a scan.
- **What the library leaves out** (`internal/localfiles/leaveout.go`,
  #645): `Index.SetLeaveOut` takes the settings' `leftOutFolders`,
  `skipShorter` and `hiddenFiles`. A scan, and an update of the watch,
  pass over the folders left out, counting their music files by name
  without reading them (`Folder.LeftOut`, which Settings shows), but for a
  phone's own folders, which aren't given to it (`musicFolders`); a change
  of them has the folders scanned (`followLocalFiles`). The tracks too
  short and the files hidden stay in the index, which knows their lengths:
  only the views leave them out, the songs, albums, artists, folders and
  the search, so that a change shows at once and reads no file. A song
  with copies shows as its first copy left in.
- **Date added and the folders** (`added.go`, `folders.go`, #645): a scan
  or the watch stamps each file it sees first with the time
  (`Entry.Added`), a field the index version doesn't count: a file of an
  older index has none, and ranks by its time of change. `AddedRanks`
  ranks the songs newest first, for Songs' sort. The folders are made of
  the paths of the tracks the views show, up to their music folders, once
  per version of the index, when first asked for: `Folders` lists those
  that hold tracks of their own, a folder's ID names its path
  (`file:folder:<path>`), and `Folder` gives its page. A folder names no
  album: a track's album stays its tags'.
- **The watch of the folders** (`internal/localfiles/watch*.go`): from
  MixMusic's start (`startLocalFiles`), a `localfiles.Watcher` watches
  the folders scanned, each through its system's own API:
  ReadDirectoryChangesW on Windows, through an I/O completion port;
  FSEvents on macOS, through purego, one stream of a whole tree, file by
  file, which holds no file open, as kqueue would of each folder; and
  inotify on Linux, a watch of each folder in it but hidden ones, added
  as folders come. What they tell gathers until it settles, a second
  without a change or five at most, and `Index.update` reads only the
  paths told: a file new or changed by its size or time of change, a
  folder made or renamed to, whole, and drops what went. A scan and an
  update take turns (`Index.work`). A watch that lost track, as when the
  system's buffer overflowed, or that ended, as when the folder was
  renamed or its drive unplugged, has the folders scanned; one that ended
  is watched again once its folder is back, looked for every 30 seconds.
  A folder on a network drive (or, on Windows, a removable one, which a
  watch would keep from being ejected), past inotify's limits, or on
  another system isn't watched, and is scanned as before:
  `LocalFiles.Unwatched` tells why, which Settings shows. Tests give
  their own watch (`Options.WatchMusic`). A folder that comes back is
  scanned, whether its watch starts or not.
- **The folders on a network drive** (`localnetwork.go` in
  `internal/app`, #925): those whose watch failed with
  `ErrNetworkDrive` (`Watcher.OnNetwork`) are scanned on the Watcher's
  timer, `Watcher.Every`, which the settings' `networkRescan` sets in
  minutes (0 is off, 15 at first), and not while `localScans.offline`,
  which MyGo's `Network` sets in `watchNetwork`, says the system has no
  network (on Linux, while there's no default route). Before a scan,
  each folder is looked at (`os.Stat`) beside the index's work, for 5
  seconds at most (`probeFor`): only those that answer are scanned. One
  whose look hasn't returned, as behind a hard NFS mount already gone
  quiet at the tick, isn't looked at again until it does, so the index's
  work, which the scan holds, doesn't wait on it; one whose look returns
  late, as a server waking slowly, is scanned then (`scanLate`), or, as
  `ScanSome` drops a scan asked for while another runs, is owed its scan
  until that one ends (`scanOwed`, every 30 seconds), while the timer is
  on, the folder still on a network drive and the network there. A server
  that goes quiet during a scan still holds the index's work until its
  calls return, as it does for a rescan. The scan is `Index.ScanSome`: it walks
  only the folders asked for, and keeps the others, their files, why one
  can't be read and the files found gone, as the last scan found them, so
  no local disk wakes every 15 minutes; one that finds nothing changed
  bumps no version, so no view is built again, and writes no index file.
  One asked for while a scan runs is dropped, so scans longer than the
  timer don't follow each other without end; a scan of them all reads
  those folders too.
- **Network shares** (`internal/webdav`, `internal/localfiles/share.go`,
  `networkshares.go` and `shareplay.go` in `internal/app`, #925): a
  WebDAV folder, as a Nextcloud's files, read without the system
  mounting it. `internal/webdav` is a client of `net/http` and
  `encoding/xml` alone: `List` is a PROPFIND of depth 1 (size, time of
  change, ETag, folder or file), `Stat` one of depth 0, and a `File`
  reads by ranged GETs of 256 KiB blocks, the next one ahead when read in
  order, the last eight kept, so tags, covers and lengths fetch a file's
  head and tail alone. It trusts no answer: certificates are verified,
  the sign-in goes to the folder's host alone, a redirect to another host
  or from https to http isn't followed (a PROPFIND's is followed by hand,
  as Go would turn it into a GET), XML with a DTD or nested past 32 is
  refused, a listing is bounded (32 MiB, 50,000 items), and an item named
  beyond the folder, of another host, or with `.` or `..` in its path
  isn't one. Each share of the settings' `networkShares` (its ID, kind,
  address and user) is a music folder of its own, `share:<id>`, which
  `musicFolders` adds on computers; its files' paths are
  `share:<id>/<path>` with the system's separators, so the views and the
  folders hold them as files, with an `Entry.ETag` beside the size and
  time that tell a scan what changed. `Index.SetShares` gives the index
  each share (`localfiles.Share`: Stat, List, Open), which a scan walks
  (`walkShare`, bounded to 64 folders deep and 250,000 items) and reads
  through (`readShareFile`): a read the network breaks leaves the entry
  as it was, to be read again, not skipped as broken. A share that doesn't
  answer, refuses the sign-in or lost its folder is its folder's
  `Problem`, as an unplugged drive is, and its tracks stay, missing. The
  Watcher takes a share as a folder on a network drive, unwatched, looked
  at by a PROPFIND, so the timer and `ScanSome` serve it. Its tracks'
  IDs are `file:share:<path>`, the path with slashes in base64, so
  `PathOf` passes over them, and with it the ~20 callers that edit, show,
  measure, cast or export a file; the songs with copies, `Match` and
  `Unmeasured` leave them out. They play at `stream:share/<native>`
  (`openShareFile`): from the offline cache, by `stream.TrackKey` of the
  share, the path and the ETag (else the size and time), else through
  `sources.Reader`, the music server's, which keeps the whole file for
  the cache once read from its start; a file the cache leaves out as long
  (`stream.Long`), or whose size the share didn't tell, plays from a
  `webdav.File`, a part at a time. Neither is `audio.Local`,
  so a failed read is the network's. `prepareShareFile` fails a share
  that doesn't answer with a `player.SourceDown`, so the queue passes over
  its uncached tracks, and while offline with `player.ErrOffline`, unless
  its host is of the local network (`shareConn.onLAN`) and it answers a
  look, which `playsOffline` counts while offline alone, so online a
  failure is the network's, which the player retries; a share whose last
  scan failed is looked at once as a track of it is prepared, and one that
  answers plays and is scanned (`ScanSome`). `LocalFiles.Missing` and
  `playsOffline` count a cached file as there. A share that refused the
  sign-in isn't asked again by a timed scan or the timer's look
  (`Index.refused`), until it's given again (`SetShares`, as a password
  changed) or a scan of all the folders asks, as its row tells
  (`computerShareRefusedProblem`). The problems name their
  cause (`ProblemCertificate`, `ProblemRedirect`, `ProblemPlain`), which
  `ShareProblemWords` words with the share's host. The password is in the
  credential store under `network-share-<id>`, read once a scan needs it
  (`shareConn.client`), rewritten alone by `SetSharePassword` while the
  share is still the settings' (saved outside the shares' lock, as the
  store may ask the user, and cleared again for a share taken out
  meanwhile), and cleared once `followShares` sees its
  ID leave the settings, as on a reset; a backup's restore keeps this
  computer's shares. A share of plain http has a transport of its own
  (`shareTransport`): no proxy, and a dial that resolves the host for each
  connection and dials only its private addresses (`listenbrainz.LocalAddr`),
  of the version of IP set, with the dial's 30 s timeout, failing with
  `errSharePlain` when it has none. So the password goes to no address
  outside a local network, nor to a proxy; a device of another local
  network that answers to the name or the address still can receive it,
  which https alone prevents. Nextcloud's files are found at
  `remote.php/dav/files/<user>/`, else at `remote.php/webdav/`, which
  names no user, for a sign-in by another name than the user's ID.
  The client of a share is of its kind (`shareClient`: Stat, List, Open,
  Close), WebDAV's or SMB's, and the blocks of either's files are read
  through `internal/blockfile` (a fetch of a range, 256 KiB blocks, the
  last eight kept); `followShares` closes the client of a share that goes
  or changes.
- **SMB shares** (`internal/smb`, `smbClient` in
  `internal/app/networkshares.go`, #925): an SMB 2 or 3 share, read by the
  client of `github.com/oiweiwei/go-smb2.fork` (a fork of Hiroshi Ioka's
  go-smb2, BSD-2), on a TCP connection MixMusic dials itself
  (`netdial.Default`, port 445 unless the address names another), so the
  system's SMB client never sees it: no path is statted, opened, mounted
  or `net use`d, and the sign-in is NTLMv2 of the user, the domain and the
  password typed alone, `Workstation` empty, `cifs/<host>` its SPN. The
  settings keep `smb://host[:port]/share/path` (`smb.Parse` takes
  `\\host\share\path` too, and refuses a user in it, empty parts, `.`
  and `..`) and `guest` for a guest's. Each connection passes through the
  guard (`smb.Guard`), which reads each frame of the server whole before
  the library sees a byte of it, as the library's receiver, on a
  goroutine of its own, would crash the app on a frame cut short or of a
  compound's offset past its end (go-smb2's #98 and #101); it hands over
  only frames of a whole header, SMB 2's magic or a transform header of
  the session's ID and size, and refuses, closing the connection, what
  would have the library encrypt without a key (the capability of
  encryption with SMB 2, or with 3.1.1 of no cipher; a session or share
  flag of encryption without a cipher, or of a guest's session, whose
  keys, of no password, anyone answering to the server's name can make)
  or decrypt before the session is set up. What it can't check is an
  encrypted frame's inside: the library decrypts it, then reads its
  header and its compound's offsets unchecked, on its receiver, so a
  server holding the session's key, the one signed in to, could still
  crash the app; worth fixing upstream. Of the address its socket reached, never of a name looked up
  before (`listenbrainz.LocalAddr`), it keeps the rules: off the local
  network, the NEGOTIATE asks for SMB 3.1.1 alone, and its answer must be
  of one SHA-512 preauthentication and one AES-128 cipher, else the
  connection closes before a SESSION_SETUP, and so an NTLM response, is
  written (`ErrUnencrypted`), though one that offers it gets the
  sign-in, as on the local network a device answering to the server's
  name does: the docs tell users so; after the sign-in, every frame written or
  read must be encrypted, a plain one written is never sent, and a
  user's on the local network must be signed. An answer in a dialect the
  client didn't offer is refused, and the wildcard 0x02FF, which makes
  the library ask again for 2.1 (it rewrites `Negotiator`, so each
  connection has a `Dialer` of its own), is taken once, on the local
  network. A user's session requires signing (the library then verifies
  the last SESSION_SETUP answer) and asks for encryption; one the server
  makes a guest's or an anonymous one is refused (`ErrGuestOnly`, the
  folder's `ProblemRefused`). A guest's (`Config.Guest`) sends no
  password, dials through `dialLocal`'s local addresses alone
  (`dialGuest`, `ErrGuestOff`), and the guard refuses it off the local
  network again; a server that lets no guest in, as one that requires
  signing every session or refuses a guest's sign-in, the guard keeping
  both from the answers it passed, is `ErrGuestRefused`, the folder's
  `ProblemGuestRefused` and a track's when played, which names no
  password; a guest's dial failing otherwise is `ErrNotSMB` as a user's. `smb.Client` keeps one session per share, dialled again
  after a call broke it (once, for a session kept from before), closed
  after 2 minutes idle; each call has 30 s, a file's open and its look
  at its size included, the library's decoding on the
  caller's goroutine is recovered from, a listing is read in batches of
  1024 up to 50,000 items, of names a share's files may have, so no `:`
  of an alternate stream, and an item's ETag is its time of change and
  size. A file opens a handle and reads it in blocks; a call that
  outlives its deadline stops the handle's calls and drops it, for the
  server to free with its session. Its errors are told by the guard's
  reason first, then the server's NTSTATUS (`ErrRefused`, `ErrNoShare`,
  `fs.ErrNotExist`), then the connection's (`ConnError`, a `net.Error`),
  as the library's errors don't unwrap. An SMB file plays from its blocks
  (`keepWhole`), its bytes read in order from its start kept for the
  offline cache once they reach its end, holding none once the file or
  what came reaches `stream.Long`. A share's connection closed, as its
  share went, makes no client again (`shareConn.closed`). Off the
  local network unencrypted is the folder's `ProblemUnencrypted`.
- **`internal/downloads`** keeps the tracks the user downloads, apart from
  the offline cache: a folder of their audio (`audio/<video id>.webm`, or
  `.m4a` for a track YouTube has only in AAC) and covers (`art/`), with
  an `index.json` of what it holds, its paths relative to the folder, so
  that it moves whole. A Spotify track downloads as its recording on
  YouTube Music, and tracks of one recording share a file. Two workers
  download what waits, oldest first, a few seconds apart, through
  `Proxy.Download`: the stream's chunks, its URL found again when YouTube
  refuses it, connecting again from the byte it reached, into a `.part`
  file that a later run goes on from when YouTube sends the same file
  (its itag, length and last change). A track the offline cache holds
  comes from the cache, but a copy in Opus while the settings ask for AAC,
  or data saver's for a better quality. Each file is read as the engine
  reads it, Opus in WebM or AAC-LC in MP4, before it's kept. Downloads
  wait while paused, while the network is gone, on a metered connection
  unless the settings allow it, for 15 minutes once YouTube turns one
  down, and on a full disk; a track YouTube won't send fails with why, and
  others try again after 30 seconds, 2 minutes and 10. A folder that goes, as on an SD
  card ejected or taken out (`SetAway`, `Reach`, in `away.go`, #1440),
  holds them, and the manager forgets what it held without deleting a
  file, closing the files `Serve` has open; once it's back, its index is
  read again and joined by the tracks asked for meanwhile, as `Move`
  joins a folder's. A move off a folder that can't be reached moves and
  deletes nothing there. A live stream has no file to keep:
  the index keeps the videos playback or a download found live, whose
  tracks it leaves out of their collections and refuses, until one plays
  as a video again. A collection downloaded keeps the tracks taken out of
  it since, until its download is removed: MixMusic can't tell them from
  those a service stopped listing, as a video made private. Its page
  brings it up to date (`syncDownload` in `downloadsync.go`), once for
  each of the page's answers: `SyncCollection` downloads the tracks its
  download never held, and leaves those it held as they are, so that one
  that failed or whose download was removed isn't asked for again. As
  many tracks as Download asks before wait for the head's button, and
  the setting `downloadAdded` turns it off. A song liked or added to a
  mix doesn't wait for its page: `SetLiked`, `AddToMix`,
  `AddToMixAnyway` and `AddToPlaylist` (and the imports) hand the
  liked songs, or the mix, to `syncDownloaded` in
  `internal/app/downloadsadded.go`, which runs the same
  `SyncCollection` of the same queue over `Snapshot.NotHeld`, and
  leaves a backlog above `downloads.BigCount` or `BigBytes` to the
  page. An unlike or a track taken out of a mix changes nothing. The
  setting `downloadLiked` downloads a song liked on its own (`Add`),
  even when the liked songs aren't downloaded. Both the page and the
  check below go through `Downloads.SyncAdded` (`internal/app/downloads.go`),
  which holds these rules and `downloads.BigCount` and `BigBytes`.
  Knowing what was added to a playlist means reading it whole, so
  nothing else happens in the background unless the user turns on
  `checkDownloadedLists` (#677): `listChecks` in `internal/app/downloadchecks.go`. Its watcher looks
  every minute, from one minute after start, whether a check is due
  (`listchecks.json` keeps when the last full one began and when one
  stopped, which a backup part doesn't hold): the setting and
  `downloadAdded` on, and 12 hours since the last full check, or, until
  the first check after start runs, 6 hours (the catch-up at start, which
  waits for the network), or an hour since one that stopped. A check
  reads each album, playlist and mix downloaded, one at a time, as its
  page does (`Catalog.Album`, `App.playlist` then `readOn`, the pages of
  a long playlist 400 ms apart, about one request for 100 tracks), the
  collections that asked a service 20 seconds apart, and gives each to
  `SyncAdded`. It stops, to try again an hour later, while the network
  is gone, the connection is metered and downloads may not use it, a
  private session is on, the downloads hold for YouTube's throttling, a
  full disk or their folder, or a service answers 429 or 503; a
  collection that fails to read is left for the next check. What it
  finds reaches an open page through `Downloads.OnListFound`, which
  refreshes it, and else, past the limits, a notice in the window and,
  with none in front, a notification. The tests set the clock, the reader and the waits (`downloadchecks_test.go`).
  The proxy serves downloads before the cache
  (`stream.Store`), and the windows read a snapshot of what they hold in
  each frame, a map lookup a track row. Downloads hold stereo audio only:
  the proxy serves 5.1 surround audio from the cache or YouTube, and
  without the network it fails, for the player to play the download's
  stereo audio instead.
- **A download's quality and lyrics** (#550). Each entry keeps the
  quality it was added in, `Settings.DownloadsIn` of Download quality,
  and the worker fetches in it whatever playback streams in now: it
  hands `Proxy.Download` a context of it (`stream.InQuality`), whose
  stream the resolver finds apart from playback's (`resolveIn`). As a
  download is done, `Options.Done` tells the app (`downloadDone` in
  `internal/app/lyricskept.go`), which keeps the song's lyrics beside its
  audio, `audio/<video id>.lyrics.json` (`Snapshot.LyricsFile`), so that
  they move and go with it: the lyrics as they came, or a word that its
  sources had none. `Catalog.Lyrics` reads them, or those the offline
  cache's record keeps, before the network (`keptOrOnline`), and keeps
  the lyrics that load online of a track downloaded or cached
  (`keepLoaded`). The lookups to keep go one at a time, 3 seconds apart
  (`keepLyricsOf`): as a download is done, for the songs downloaded
  before 30 seconds after the start, once, and for each track fetched
  ahead; offline, or as a lookup fails, nothing is kept. A music video's
  lyrics are kept as they load only once their timing to it is settled
  (`keepSettled`). Those kept for a download before that have `toTime` set,
  and are looked up again on the next play online (`keptToTime`).
- **A download made again** (#1618, `again.go`). `Manager.Again` marks
  tracks downloaded with the quality to come in (`entry.Again`), which a
  worker fetches after the tracks that have no file, never from the
  offline cache. The new file has a name of its own,
  `audio/<video id>.2.webm`, as the one before may be open, which Windows
  lets nothing take the name of. Until it's whole, and when the download
  fails or is cancelled (`KeepAsIs`), the track plays from the file it
  has. `replace` then takes the new one in for every track of that audio.
  While a song plays from the old one, here or on a cast device
  (`Options.Playing`, `App.playsAudio`), that file stays until the next
  start, and the proxy serves it to that song alone
  (`stream.Replaced`), as a song keeps to the file it started with. A
  file's quality is told by its bitrate and by what YouTube found it in
  (`file.Found`), so that a song YouTube has no better audio of isn't
  offered again. `Downloads.AgainOffer` and `AgainIn`, in
  `internal/app/downloadagain.go`, tell the windows what the settings
  change.
- **The offline cache's tracks** (#550, `internal/app/offlinetracks.go`).
  The cache keeps audio alone, by video ID, or a music server's track by
  its key (`stream.TrackKey`); the app records the track that plays from
  it as `Prepare` readies it, and each track fetched ahead, in
  `offline-tracks/<name>.json` in the cache folder, by the name the cache
  keeps its audio by, with its lyrics once they loaded. `Downloads.Cached` lists those whose audio
  the cache holds and the downloads don't, the last played first, as
  their audio's modification time tells, which the cache sets as it
  serves it again; a record whose audio never came, or went, goes once
  an hour passed. Library › Downloads reads the list beside the main
  thread, again every few seconds while it shows (`downloadscached.go`).
