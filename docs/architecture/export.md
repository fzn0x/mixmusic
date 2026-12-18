# Export

Export… writes copies of tracks to a folder the user chooses, to take
them to a phone or another player (#341): named "Artist - Title", with
their tags, cover and lyrics in each file. The downloads and the user's files
stay as they are.

- **What exports** (`internal/app/export.go`). A track the downloads
  hold, by its ID, or, of a recording on YouTube Music, by its video's
  file (`Snapshot.VideoFile`); and a song on this computer, whose file is
  there, of a song with copies its best copy (`FileOf`). `Exportable`
  tells the windows which, and `Export` writes them in turn, telling its
  progress, and returns the files written and the tracks that failed,
  with why.
- **What a copy tells.** A download's copy gets the title, artists and
  album of its track as it was asked for, so a Spotify track's, its
  ISRC, which Spotify's whole tracks give (`media.Track.ISRC`), and the
  cover the downloads keep (`ArtworkFile`), as a JPEG when it's another
  kind (`export.Cover`). The page of its album (`ExportOptions.Album`,
  the catalog's `Album` in the windows) gives the year, the album's
  artists and the track's number there, by its ID, else its title: each
  album is asked for once, for at most 10 seconds, and once two in a row
  failed, as without the network, the others aren't. A song on this
  computer goes as it is, its tags and cover the user's.
- **Writing a copy** (`internal/export`). `Name` makes the name: the
  characters Windows refuses give way to ones that read alike or go, a
  dot first and dots and spaces last go, the names Windows keeps for its
  devices (CON, COM1, LPT¹ and the like) get an underscore, and a long
  name is cut at a character's end, at 200 bytes. `claim` creates the
  file with `O_EXCL`, numbered "(2)", "(3)" and on when the name is
  taken, so that two tracks of one name, and what the folder held, keep
  their files. `store.Replace` then writes the copy beside it and renames
  it over, so that a failure leaves nothing. An M4A, MP3, FLAC or Ogg
  file gets its tags through `tagwrite.Rewrite`; a WAV file, whose tags
  MixMusic doesn't write, goes as it is.
- **Opus in WebM** becomes Ogg Opus (`tagwrite.RemuxWebM`): the packets
  as they were, the OpusHead the track's CodecPrivate, then OpusTags with
  the tags and the cover, then pages of about a second of audio. A page's
  granule position counts the samples at 48 kHz decoded by the end of
  the last packet that ends on it, the pre-skip among them, and the last
  page's leaves out what the last block's DiscardPadding drops, so that
  the copy decodes to the same samples as the download.
- **Leaving out the parts SponsorBlock marks** (#735,
  `internal/app/exportparts.go`, `internal/tagwrite/cut.go`). While
  `SkipParts.On` and `SkipParts.Exports` are set, a download's copy gets
  `export.Track.Leave`, which the remux calls with the length the WebM
  tells (`tagwrite.Remux`): it looks up the video's parts in the parts
  cache, asking SponsorBlock as the player does (offline, the parts kept
  count however old; once two lookups in a row failed, the export asks no
  more), and returns the parts the engine passes over, of the kinds
  ticked, which fit the audio (`audio.Spans`), one that ends the track to
  its end; none when less than a second would be left. The remux drops
  whole Opus packets, decoding none: a stretch from the start goes by the
  OpusHead's pre-skip, the copy starting 200 ms before the stretch's end
  for the decoder to settle (within 0.3 % of the sound, where RFC 7845's
  80 ms leave it a few percent off); one to the end by the last page's
  granule position; one between by the packets whose middle is in it. The
  granule positions count the samples kept, and the pages are numbered and
  checksummed in turn. M4A copies keep their parts, as MixMusic doesn't
  rewrite an MP4 sample table, and nothing is asked for them.
- **Where a copy goes** (#550, `internal/export/place.go`,
  `internal/app/exportplace.go`). `Place` lays a copy out as Export
  layout asks: in the folder chosen, in a folder of its first artist, in
  `Album artist/Album/03 - Title`, of its album's page's album artist,
  else its first artist, and its number there, else its service's, else
  none, or in a folder of the playlist or mix whose page the export
  started on (`ExportOptions.Playlist`). It shortens the album's folder,
  then the name, so that the path, with room for a number and an
  extension, stays within Windows' 259 UTF-16 units.
- **A copy made before** stays (`Track.made`): before claiming a name,
  `Put` reads the file of that very name, if any, and takes it for the
  copy when its tags tell the track's title and artists, whatever their
  case, and it plays as long as the track, within 2 seconds, less what
  `Leave` leaves out of a remux; `Copy.There` tells it, and
  `ExportResult.There` counts it.
- **Lyrics** (#679, `internal/app/export.go`, `lyrics/export.go`,
  `internal/tagwrite/lyrics.go`). A download's copy gets the lyrics kept
  with it (`keptLyrics`, never the network) in `Tags.Lyrics`, unless
  `Lyrics.AsksCredit` (a `SourceURL`, `By` or `ByURL`: Unison's) or they
  have no words (`HasText`): no other source stands in. `tagwrite.Lyrics`,
  a field apart that `All` leaves out so that editing tags never takes
  lyrics away, writes them as each format holds them: USLT (the lines as
  text) and, of synced lyrics, SYLT (milliseconds, content type lyrics)
  in ID3v2; the `©lyr` item of an MP4 file's ilst; a `LYRICS` comment in
  FLAC, Ogg Opus and Ogg Vorbis. Those three hold synced lyrics as LRC,
  from `Lyrics.TagText`, lines only: the times of words, translations and
  romanizations stay out. In a remux, the cuts `Leave` returned also go to
  `Lyrics.Without`, which drops the lines that start in a cut and moves the
  later times, words included, earlier by the cuts before them.
  `Track.LRC` (`Settings.ExportLRC`) writes `name.lrc` beside the copy
  from `Lyrics.FileLRC`, with the words' times as enhanced LRC and the
  same cuts, unless a file of that name is there. A copy made before gets
  its file the next time too; one that can't be written is logged, the copy
  stands.
- **The windows** (`export.go`): Export… in the menu of a track that
  exports, beside its other local items, and export in the bar of the
  tracks selected, registered with `addPickAction`. The system's dialog
  asks for the folder, the Music folder first. A keyed toast says how
  many tracks were done as each is (`ExportOptions.Progress`), with stop,
  which `ExportOptions.Stopped` takes in before the next track, then how
  the export went: how many were exported, there already and failed,
  with show, which shows the first copy in its folder, and why the
  others failed.
- **Phones** (`exportToPicker`, #1286, #1379): no folder can be chosen,
  so each track is exported alone to a temporary folder, with
  `ExportOptions.OneFolder` (named "Artist - Title" whatever Export layout
  asks, as the picker saves a file, not folders) and the lookups of the
  tracks before (`ExportOptions.Lookups`), then handed to the system's
  save picker, then its `.lrc` file (`ExportResult.LRC`) when the
  settings ask. A canceled picker ends the export. A keyed toast says
  which track it is at, with stop, and closes as it ends
  (`shell.closeToasts`); `shell.phoneExport` has Export do nothing while
  one runs. The Export layout row shows on computers only.
