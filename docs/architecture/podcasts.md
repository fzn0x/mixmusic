# Podcasts

Shows and their episodes, on YouTube Music and Spotify: found by search,
opened on a page of their own, followed in the Library, and played where
the user left them.

- **`internal/media`.** A show is a `Podcast`, with a page of its episodes
  and `More`, which reads the next. An episode is a `Track` with an
  `Episode`: its show, the day it came out, and where the user left it on
  Spotify. Its artists name its show, so that the player bar, the tray,
  notifications and the media controls name it too. Shelves hold shows as
  items of `ItemPodcast`.
- **YouTube Music (`internal/youtube/podcast.go`).** Search has a
  podcasts and an episodes filter. A show is the browse page `MPSP` and
  the playlist of its episodes: its head is an album's, and its episodes
  are `musicMultiRowListItemRenderer` rows, which play a video of the type
  `MUSIC_VIDEO_TYPE_PODCAST_EPISODE`. Their days ("8h ago", "Oct 26",
  "Dec 29, 2025") and lengths ("2 hr 18 min") are read in English, as
  MixMusic always asks. Pages of about a hundred more come from browse's
  continuation. An episode plays as any video, through the resolver. The
  shows the user saved are `FEmusic_library_non_music_audio_list`, and
  saving one likes its playlist, as for a playlist.
- **Spotify (`internal/spotify/podcast.go`).** Search asks for `show` and
  `episode`, 10 of each, the most since February 2026. A show is
  `GET /shows/{id}`, its pages of 50 `GET /shows/{id}/episodes` by offset,
  the shows saved `GET /me/shows`, and saving is `/me/library` with
  `spotify:show:` URIs. `resume_point` comes with the
  `user-read-playback-position` scope, which sign-ins made before it lack.
  Shows have no publisher for apps in development mode. Episodes play only
  from Spotify, as `spotify:episode:` URIs, on Spotify Connect or the Web
  Playback SDK: `PrepareStream` refuses them, as YouTube Music has no
  recording of them. `GET /me/player` asks with `additional_types`, or
  Spotify would tell no item while an episode plays, and the player would
  take the device for playing something else.
- **Where episodes were left (`internal/library/positions.go`).** The
  player's reports, each second, keep the place of the episode that
  plays, in memory, written to `positions.json` once they rest 10 seconds
  and as MixMusic quits, for the latest 500 episodes. Under 15 seconds in,
  nothing is kept; within 2 minutes of the end, or 3% of a short episode,
  it counts as played. An episode that becomes current plays from 5
  seconds before its place, through the player's optional `Resumer`, or
  from its service's while MixMusic has none: Spotify's `resume_point`,
  or YouTube Music's, as below. Moving within the current episode, as
  Previous does, never resumes. Remove, in Keep listening, marks a place
  `Hidden`, which `InProgress` leaves out and `Keep` carries over as the
  episode plays on: the `Resumer` clears it as the episode becomes
  current again.
- **Where YouTube Music saw them (`internal/youtube/progress.go`,
  `internal/library/resume.go`, `internal/app/youtube_watchtime.go`).**
  Signed in, a row of a show's episodes tells how far the user got, as
  `playbackProgressPercentage` of its length, and "Played" in its
  `playbackProgressText` once they finished it: the episode keeps it as
  `ResumeMs` and `Played`, with `ToldAt`, when it was read. That place
  outranks MixMusic's own when it is newer: it changed since MixMusic kept
  its own, whose track keeps the place YouTube Music told then, and was
  read after. When MixMusic never saw it, the place further along wins.
  One within 30 seconds and a percent of MixMusic's own keeps MixMusic's,
  exact to the second. Once an episode's play counts, the play goes to
  the history with a `youtube.Watch`, which reports the listening to the
  player response's `videostatsWatchtimeUrl` as YouTube's player does,
  with the same playback nonce: what was heard since it started, then on
  the schedule the response tells, 10, 20 and 30 seconds after it started
  and every 40 after, a few seconds early at random as the player has
  them; as it pauses and plays again; and a last time, `final=1`, as
  another track plays or none does. The history setting governs it as it
  does the plays: off, or signed out, nothing goes.
- **The player.** Episodes never crossfade, the next episode's audio
  isn't fetched ahead, and the queue that ends on an episode stops rather
  than start a radio. Episodes don't scrobble, and the stats leave them
  out: the history and the play log keep them, which the Plays sort
  counts.
- **Skips (`skip.go`, `internal/app/skip.go`).** `podcastSkip` holds
  Skip back and Skip forward, of `settings.SkipChoices`; songs move by
  `settings.SongSkip`. The transport of the player bar and the phone's
  sheet, the mini player (`miniRowWith`, whose menu takes them where its
  row has no room) and the notch draw the skip buttons while an episode
  plays, with icons of their own made at start, an arc and the seconds
  drawn as lines. The window's `player.forward` and `player.back` move by
  the seconds of what plays, and so do the global shortcuts of the same
  IDs. On macOS, `nowplaying` offers `skipBackwardCommand` and
  `skipForwardCommand` of `MPRemoteCommandCenter` while `Info` has
  `SkipBack` and `SkipForward`, which the app sets for an episode, and
  asks `Skip` with the interval the event tells.
- **Speed.** Episodes play at a speed of their own, `podcastSpeed`, and
  songs at `songSpeed`: the player's `speedOf` picks by the track that
  becomes current. The speed button by the player, the mini player's
  menu, the command palette and the rate the media controls set change
  the speed of the kind that plays (`speed.go`). Spotify's players, and
  live streams, keep their own speed: the button is dimmed for them.
- **Details (`episodedetails.go`).** Where a song shows its lyrics, in
  the side panel, on the now playing page and in the notch, an episode
  shows its details, which `Catalog.EpisodeDetails` asks for the first
  time they show, then keeps: `media.EpisodeDetails`, its show, views,
  day and length, and its description line by line, in runs of plain
  text, links and times. YouTube Music's come from the page of the Details
  tab its player has where a song has Lyrics, browsed by `MPPE` and the
  video ID, whose runs mark the links and the times; the episode's own
  page, `MPED`, has the same description, and the player's answer none.
  Spotify's come from `GET /episodes/{id}`, whose plain `description`
  `media.ParseDescription` reads, finding web addresses and times as
  12:34 or 1:02:03. Lines that start or end with a time are chapters
  (`media.ChaptersOf`): the panel lights the one that plays, and the notch
  shows it. Links open only web pages, http and https, and times past the
  episode's length don't seek. Under the description, the episode's
  captions on YouTube show as its transcript (`episodetranscript.go`,
  `Catalog.Transcript`), rows of the same list after the description's.
- **Follows.** `library.json` keeps the shows the user follows, without
  their episodes, signed in or not; following one saves it on its service
  too, where the user signed in. Signed in, a show saved there, as from
  another profile or device, counts as followed on its page: the page
  tells (`Saved`), or else the shows saved there do, the list Library ›
  Podcasts shows, asked for once. Stopping takes it out there, and fails
  when the service refuses one followed only there. The list takes the
  change in place rather than be read again, which the service may answer
  as it was a moment before.
- **New episodes (`internal/app/newepisodes.go`).** `episodeChecks`
  reads the first page of each show followed, in MixMusic and saved on
  each service signed in to, one show at a time, 20 seconds after start,
  every 6 hours, and as Library › Podcasts shows 30 minutes after the
  last check (`CheckNewEpisodes`). `newepisodes.json` keeps, by show,
  the IDs its page listed and its first check, and the episodes found
  new, at most 100: a show's first check records, and an episode not seen
  before is new unless it came out a week before that. A 429 or 503 waits
  30 seconds, then 60, or as long as Spotify's Retry-After says, and
  after a third leaves the service's shows to the next check; a show that
  fails waits for it too. A show no longer followed, or unfollowed here,
  takes its new episodes with it. `tellNewEpisodes` shows a notification
  for each show, under `newEpisodeNotices`. Episodes carry their
  `Description`, from YouTube Music's rows and Spotify's episodes, only
  in memory, for the search of a show's page.
- **Episodes for later (`internal/app/episodesforlater.go`).** YouTube
  Music's Episodes for later is its playlist `SE`, read as any playlist
  (`browse` of `VLSE`), and written with `browse/edit_playlist`:
  `ACTION_ADD_VIDEO` to save, `ACTION_REMOVE_VIDEO` with the episode's
  `playlistSetVideoId` to take it out. Its New episodes is the playlist
  `RDPN`, which the card opens as a playlist's page. YouTube documents
  neither.
- **Downloads (`episodedownloads.go`, `internal/app/episodedownloads.go`).**
  An episode of YouTube Music is a `media.Track` like a song, so it
  downloads on the queue of `internal/downloads`, with its waits for the
  network and a metered connection, and plays from its file through the
  proxy's `Kept` store, offline too. Its `Episode` is kept in `index.json`,
  which lists it in Library › Podcasts (`downloadedEpisodes`, the newest
  first) and not in the songs of Library › Downloads. A Spotify episode
  has no file, as above: `downloadable` refuses it. Beside the audio, the
  app keeps `<video id>.details.json`, the episode's `EpisodeDetails` with
  its chapters (`Snapshot.DetailsFile`, as `LyricsFile` is for lyrics):
  `Catalog.EpisodeDetails` reads it before the network, and `Done` asks
  for the details of an episode downloaded, in place of the lyrics a song
  gets. It goes with the audio and moves with the folder, which no backup
  holds, so no backup part changes. Where the episode was left is
  `positions.json`'s, kept as the episode plays from either source, and
  the private session leaves it, as it leaves downloads, alone. Delete
  once played (`deletePlayedEpisodes`): `keepPlace`, which `keepPosition`
  calls, notes an episode downloaded that became played, or was marked so
  (`Collection.SetPlayed`), and `sweepHeard` removes it once another track
  plays or none does. **Long audio** (`stream.Long`, 96 MiB): a `Source`
  holds only a window of it, 8 MiB behind its read and 16 MiB ahead, and
  its download waits for the read; a read behind the window starts the
  download again by range. The offline cache's `Begin` takes none of it.
- **The windows (`podcasts.go`).** `/podcast/<id>` is a show's page, the
  search's podcasts pivot asks only once it shows, and Library › Podcasts
  lists the new episodes, the episodes in progress, those for later, the
  shows followed, and those saved on each service. Episode rows are built
  only near the view. A show's page lists its episodes as its view says
  (`podcastview.go`): the oldest first, or searched, it reads every page
  first, a page a frame; Hide played is a setting, `hidePlayedEpisodes`.
  The queue an episode starts goes on from the show's list, whatever the
  view shows.
