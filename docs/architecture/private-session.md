# The private session

A private session (#662) keeps what the user plays and searches out of
their history in MixMusic and out of the services that keep one, until it
is turned off, or MixMusic quits. Each part that records or reports a play
or a search checks it where it would record or send.

- **The setting** (`internal/settings/private.go`): `settings.Private`, in
  the Accounts section, as `private` in settings.json: `on`, `keep`
  (Keep it on after a restart), and what it covers, `plays` and
  `searches`, both on at first. `CoversPlays` and `CoversSearches` are on
  only while the session is. Settings › Accounts, the palette's command
  and the tray's check all set `on`; `App.New` sets it off as MixMusic
  starts, unless `keep` is on (`endPrivateAtStart`), and a reset of the
  settings keeps it as it is.
- **Plays** (`internal/app/private.go`). The player counts a play as
  before, by its position: `Collection.RecordPlayHeard`, at the count
  point, keeps it from the history and the play log while the session
  covers the plays (`countsPlay`), and remembers the track, so that the
  time it sounded, which `Heard` tells as it ends, amends no earlier play
  of it. A play counts as the session is at that moment, once: one that
  counted before the session started keeps its time, and one that counted
  during it never joins later. The YouTube Music play report, sent beside
  the player, checks again just before it goes, as does the client
  itself (`youtube.Client.SetPrivate`): `ReportPlay` and `Watch.Report`
  send nothing while it keeps the plays, `StartWatch` fails with
  `ErrPrivate`, and `reportWatchtime` drops the watch of the episode that
  plays, as the history setting turned off does. Each
  `scrobble.Scrobbler`, Last.fm's, ListenBrainz's, Libre.fm's and the
  music server's, hears of the session with each report
  (`Scrobbler.SetPrivate`): a play that counts meanwhile joins no queue,
  no now-playing update goes, and the queue of the plays before still
  goes out. Discord hears of no track (`privateNow`), which clears the
  status, and Home's own shelves leave Recently played and Picked for
  you out (`Catalog.LocalShelves`, `homeGroups`).
- **Searches.** `Catalog.Search` keeps no recent search, `Collection.Searches`
  and the search box's suggestions show none, `endTake` keeps the song
  named out of Identified, and the YouTube Music client asks `search`
  and `music/get_search_suggestions` through the anonymous call
  (`callOptions.anonymous`), without the session's cookies or the
  visitor ID: the matches of Spotify tracks, and Identify's, too.
- **The windows** (`privatesession.go`): the group at the top of Settings
  › Accounts, the command `privacy.privateSession`, the player bar's mark,
  the toast as the session starts and ends, wherever it changed, which
  the main window tells by comparing it with the frame before, and Remove
  from history in a play's menu (`Library.RemovePlay`, which takes that
  play out of `library.json`'s history and rewrites the play log
  without it). The tray's check is the app's: Linux keeps the tray's menu
  as it was made, so `applyPrivate` makes it again as the session
  changes.
- **Plugins** read `api.player.state().private`, set while the session
  keeps the plays.
- **What it can't keep.** Spotify adds what it plays to its own history:
  its Web API reports a private session (`is_private_session`) but can't
  start one. The system's media controls still show what plays, and a
  track moved to another computer by remote control counts there, as that
  computer's session says.
