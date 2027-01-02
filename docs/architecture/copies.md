# Copies of one song

The music on this computer often holds a song more than once, as an MP3
and a FLAC of it, or a single and its album's copy. Those files are one
song, which shows once and plays its best copy (#340).

- **Which files are copies** (`internal/localfiles/copies.go`). `group`
  works the songs out of the entries of the index and what was kept of
  them. Files of the same match key, their titles and their artists as
  `fold` reads them, the artists in any order, whose lengths are within
  three seconds of the shortest, are copies; a file without a title or
  an artist of its own, as a voice memo, has no key. Those the user
  linked by hand are copies of their song whatever their tags say, and
  those the user took out of one (`Apart`) are copies only by hand.
- **Which song a group of copies is.** A song with copies has an ID of
  its own, `file:song:<key>`, whose key is its best copy's path in
  base64 when it's made, so that the same files make a song of the same
  ID again should its links be lost; `FileOf` plays the file the ID
  names then. A group is the song whose copies it holds most of, those
  linked by hand counting most, then those of the song's key; else, of a
  song that lost all its files, as when they moved, the one of its key
  and length; else, of two files or more, a new song. A song whose files
  all went to another's group became that one. One without files is
  kept, with its key, for them to come back.
- **The best copy** (`compareCopies`): lossless (FLAC, ALAC, Monkey's
  Audio, and the PCM of WAV and AIFF) before lossy, then the higher bitrate, of its
  file's size over its length, then the higher sample rate. Until
  `Index.Inspect`'s function, `audio.Inspect` in the app, read a copy's
  audio, its extension tells its codec, from the one list of the kinds
  the library takes (`localfiles/kinds.go`): an M4A's is AAC until its
  audio says ALAC; what it read is kept by the copy's size and time of
  change.
- **Kept in the data folder** (`internal/localfiles/songs.go`), in
  `local-copies.json`, beside the index, never in the files: the songs,
  their copies best first, those linked by hand, their keys and lengths,
  the files taken apart, and what each copy's audio is. A scan, an
  update of the watch and a reread group them again (`relink`), as do
  `Link` and `Unlink`. The views show a song once, as its first copy,
  under its ID, in the tracks, the search, which reads every copy's
  album, and an artist's songs; an album shows its own files.
- **What follows the song** (`internal/app/copies.go`). The liked and
  disliked songs, the mixes and the history keep the song's ID: once in
  each run, and as the songs change, `OnLinked` tells the app which
  tracks, each copy's file and each song merged into another, are a
  song's now, and `library.Retarget` gives them the song's track, once
  in a list where two were, keeping when each played. What the user does
  with a copy, as one an album shows or one played alone, is done with
  its song: `asSong` in Collection's likes, dislikes, plays and mixes,
  and `songID` in `IsLiked` and `IsDisliked`; `PlayCounts` counts a
  song's plays for each of its copies. A copy unlinked leaves them to its
  song.
- **What plays.** `prepareFile` plays a song's best copy whose file is
  there, and goes on to the next when one is found gone. Track info,
  Show in Explorer, Edit info… and Move to album… of a song use the copy
  that plays (`FileOf`, `fileID`); Edit info… writes to every copy
  (`copyIDs`), so that they stay one song.
- **Own files** (#680). The file the user chose for a track of a
  service is kept in the same `local-copies.json`, as `own` beside
  `songs`: the track's ID, the file's path, size and time of change
  (`internal/localfiles/own.go`). A file written before it has none, and
  reads as ever; one written with it reads in a build that doesn't know
  it, which ignores it. `relinkHeld` carries `own` over each grouping,
  `cloneLinks` and `mapPaths` copy it, and `MoveLinks`, which a restore
  of a backup runs, moves its paths as those of songs, so the backup's
  Library part holds them with no new entry. `Own` stats the file for
  its status, ready, changed or gone, when asked, never from the index:
  the file needn't stay in it. `SetOwn` takes a file of the index, or a
  song with copies, whose best copy plays.
- **What plays for a service's track.** `Player.Prepare` and
  `PrepareStream` ask `ownSource` first (`internal/app/ownfile.go`): a
  file that is ready plays as a `PlaybackSource` with `File` set, the
  stream address of the file's path, and the track the one asked for, so
  that the player, the likes and the scrobbles go on with the service's
  track, and `noteCached` leaves it alone. A file that changed or is gone
  gives way to the stream, and `tellOwnGone` tells it once for each track
  while it is the one playing now. `playsOffline` counts such a track, and
  one `Match` finds a file of, as playing without the network.
- **The one file that is the song** (`internal/localfiles/match.go`).
  `Index.Match` finds the entries of a track's title and artists
  (`titleKey`, as `matchKey` reads a file), a length within 0.5% of its
  length, bounded by 0.5 s and 2 s (`matchWithin`), and the same album
  when both name one. Files that are copies of one song count as one,
  whose best matching copy that is there it returns; none, or more than
  one song, is no match. `LengthDiffers` is the dialog's warning, 2 s or
  1%.
- **The windows** (`copies.go`): Play this copy and "2 copies…" in a
  song's menu, beside its other local items, Link a copy… of a file
  without copies, the dialog of the copies side by side, with Play,
  Unlink and a search of the songs to link, and the copies in Track info
  (`trackCopies`).
- **Play my own file…** (`client/ownfile.go`): an item of
  the menu of a YouTube Music or Spotify track, but not of the mini
  player's, which opens a dialog with the file chosen now, **Use the
  stream again**, and a search of the index (`LocalFiles.Search`), each
  file with its length, in the danger colour with the song's when
  `LengthDiffers`. Choosing one runs `ChooseOwnFile` beside the main
  thread, as the index keeps it in the data folder. **Use my own files
  when a stream fails** (`ownFiles` in `settings.json`, on at first) is a
  row of Settings › Playback › Music on this computer, and of a phone's
  music settings, which search the phone's own folder. The player's side
  is in [player.md](player.md).
