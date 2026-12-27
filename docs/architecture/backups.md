# Backups

Back up and restore (#592) live in `internal/backup`, which knows the
files, and in `internal/app/backup.go` and the root's `backup.go`, which
ask for them.

- **A backup** is a zip of the files of the data folder of the parts
  ticked (`backup.Part`): Library (`library.json`, `plays.jsonl`,
  `local-copies.json`, `taste.json`, `mix-covers/`), Settings (`settings.json`, `background/`),
  Add-ons (`addons/`), Queue (`queue.json`, `queues.json`, `positions.json`), and
  Downloads, a `downloads.json` made of `downloads.Manager.Listing`, not
  a file of the folder. Each part names its files, so that nothing else,
  as a sign-in or a file added later, ever goes in. `manifest.json` tells
  the format (`backup.Format`), the version, the time, the system, the
  folders of music and downloads, and each entry's size and SHA-256.
  `backup.Write` writes the zip beside its file, and renames it over.
- **Opening one** (`backup.Open`) refuses, with a `*backup.Error`, a file
  that isn't a backup, is damaged (its CRC, size or hash), is of a newer
  format, is past 512 MB, unpacks past 2 GB, or has an entry outside the
  data folder or of no part. It unpacks it into the data folder's
  `restore/open-*`, for the preview to read, and brings an older format
  up to date (`upgrades`).
- **A new format** comes with any path a part gains, so that an older
  MixMusic says the backup is of a newer version rather than damaged, as
  it would of an entry of no part it knows. Format 2 (0.5.14) has the
  taste profile in the Library part, the background picture, the
  `background/` folder, in the Settings part and the queues besides the
  active one, `queues.json`, in the Queue part; a backup of format 1 opens
  as is.
- **A restore** (`Backup.Stage`) moves what is ticked into
  `restore/next/files`, then makes it fit this computer: the songs of
  music files move to the folder here that matches theirs
  (`localfiles.MoveID`, `Library.Move`, `localfiles.MoveLinks`, which moves
  the files chosen to play for tracks of a service as well, #680), the
  library is merged with this one's for Add to my library
  (`library.MergeData`, `library.MergePlays`), and the settings keep this
  computer's folders, tools, devices and network settings, with no plugin on
  (`backup.KeepLocal`), and its volume where it or the backup's device is a
  phone, a tablet or a TV (`ownVolume`, #1811). `restore/next/plan.json`, written last, lists the
  paths it replaces. MixMusic restarts, and `main` calls `backup.Apply`
  before `app.New` opens anything: each path moves to `restore/aside`,
  and the staged one into its place; should one fail, all move back.
  What was set aside becomes `restore/undo`, which `backup.StageUndo`
  stages to swap back.
- **Automatic backups** (`App.autoBackup`) look a moment after the start
  and then each hour whether one is due (`backup.Due`), and run in
  `App.flush` as MixMusic quits for those of each quit. `backup.Sum`, a
  fingerprint of the entries, leaves out one where nothing changed since
  the last, which `backups.json` keeps. `backup.Auto` writes it to the
  folder and keeps the last few (`backup.Prune`), deleting only the names
  `backup.AutoName` makes. A folder's problem is a `*backup.FolderError`,
  which the windows tell, and the next start tries again.

## Phones (#1229)

A phone's apps have no paths of other apps' folders, so Back up writes the
backup in a temporary folder and `saveCopy` (MyGo's `Dialog.SaveCopy`)
hands it to the system's picker of places, then removes it. Restore opens
the picker, which gives a copy of the file in the app's temporary folder;
it goes once the backup is unpacked. The group is in Settings › About, as
the desktop section is hidden on phones, and has no automatic backups. A
phone's app never quits itself, so after staging `swapIn` tells the user
to close MixMusic and open it again, which swaps the restore in at the
start.
