# The app and the desktop

- **`internal/app`** gives the windows the services (`App.Services`), tells
  them when the settings, the accounts, the add-ons or the updates change
  (`App.Watch`), makes the player, and puts MixMusic on the desktop: the
  tray, media keys, global shortcuts, deep links, notifications, updates.
- **Regional formats** (`internal/app/region.go`, `locales/region.go`):
  MyGo says the messages in the language of the catalog it shows, which
  alone would write English's dates the United States' way everywhere.
  Once the app is ready, `followRegion` makes `i18n.Locale`, which the
  messages and the windows' dates and numbers read, that language with
  the computer's formats (`mygo.App.Region`), as `en-GB-u-fw-mon-hc-h23`:
  the catalog's words, the region's dates, times, numbers and clock
  (#801). `locales.FormatLocale` picks it: the region's formats for the
  language System shows and for a chosen one the region speaks, else the
  first of the computer's languages that is the same language, else the
  language's own; never a tag that would pick another catalog's words,
  as `pt-AO` picks `pt-PT`'s where `pt-BR` shows. The pseudo-languages
  stay as they are. The Language row and the direction read the language
  itself (`Context.Locale`, `mygo.App.Locale`), and MyGo's controls
  follow the region by themselves.
- **Control links and flags** (`internal/app/controlcommands.go`,
  `controlcommand.go`): `mixmusic://next` and `--next`, and the others of
  `namedCommands`, run their command through `App.command`, as the media
  keys do, and show no window. A link reaches `HandleURL`: on macOS as an
  Apple Event, on Windows and Linux as the command line of a second
  start, which MyGo's single instance lock hands to the MixMusic that
  runs. `SecondInstance` runs the flags of that command line, and shows
  the main window only for a start that asks for no command. `main`
  hands a flag over through the lock before anything else starts; a copy
  that takes the lock itself finds none running, says so, and ends with
  status 1.
- **Files opened with MixMusic** (`internal/app/openfiles.go`, #645):
  mygo.config.ts declares the music files' kinds as `fileAssociations`,
  as a Viewer, of registered MIME types, which Linux tells files by (a
  type of the `x-` tree MyGo would define as the app's own): the
  installer lists MixMusic in their `OpenWithProgids` on Windows, the
  `.deb`'s desktop entry names them, and on macOS the app's
  `CFBundleDocumentTypes`, which `macos.infoPlist` writes in place of
  MyGo's, rank it `Alternate`, so that the system's player stays the one
  a double click opens. `main` registers `App.OpenFile` with
  `OnOpenFile` before `Run`, and gives MyGo the library's extensions
  (`SetOpenFileExtensions`), so that a command line's files reach it in
  every build. They come one by one, from the file manager, the Dock
  icon or a command line, this start's or a second one's, which the
  single instance lock hands over after `SecondInstance` shows the
  window: those within `openWait`, half a second, of each other gather,
  and go, in the order of their names, to the main window, which plays
  them as Open music files does (`OnOpenFiles`), or wait for it to open.
  Flathub's build and the Nix package, made without `mygo build`, link
  the extensions in and list the MIME types in their desktop entries by
  hand; `openwith_test.go` and tools/flathub's tests keep them the same.
- **`internal/app/sungline.go`** follows the line sung now, for the media
  controls, for Read the lyrics as they're sung (`say.go`) and for any view
  that wants it: the lyrics from `Catalog.Lyrics`,
  the line by the panel's clock (`LyricsLead`, the track's timing and every
  song's), a wake at the next line's time, and a new plan at every report of
  the player. It tells each line with whether its source asks a linked credit
  (`lyrics.Lyrics.AsksCredit`: a `SourceURL` or a submitter), and
  `mediaLine` leaves those out of the media controls. The controls have a
  tracker of their own (`controls.lines`), apart from the one read out, as
  a phone's show the synced lyrics of another source in place of such ones
  (`controlslyrics.go`), by the answers the lookup kept, with a setting of
  its own that is on at first (`linesInControls`).
- **`internal/nowplaying`** shows what the engine plays in the system's media
  controls, with the line sung in the place of the artist or the title, or
  beside both on Android (`Info.Line`, `LineApart`, shown as text alone, at
  most one in `LineGap` of the system), and passes on what they ask: Now Playing on macOS, through
  MediaPlayer, and an MPRIS player on Linux, served by GIO's GDBus, both
  called with purego, and the SystemMediaTransportControls of a hidden
  window on Windows, reached through WinRT without cgo. It downloads
  nothing: `internal/app` hands it each cover (`controls_cover.go`), read
  by `coverBytes` from the music on this computer first, then from the
  copy a download keeps, and only then from the artwork store, which
  downloads it. So a downloaded track keeps its cover offline. The cover
  goes as its bytes on macOS and Windows, and on Linux
  as a file in the cache folder's `now-playing/`, whose address MPRIS
  gives the desktop. The notification of a track that starts shows the
  same cover (`notecover.go`), its centre square at most 512 pixels
  across (`artwork.Square`), as the bytes MyGo's notifications take; it
  waits 2 seconds at most for it.
- **`internal/portal`** asks the desktop's Background portal, in a
  Flatpak, to let MixMusic run without a window and to start it at login:
  the sandbox's own autostart folder is one the desktop never reads. It
  also gives GLib the Flatpak's ID (`NameApp`), before any window: without
  it the Flatpak portal refuses the processes of web pages, and the first
  web view ends the app (#1726).
  `internal/app` asks it for Start at login, and for close to the tray.
  [packaging/flatpak](../../packaging/flatpak) holds the Flatpak itself,
  which may read, read-only, the profiles of the browsers installed from
  Flathub: the import of a YouTube Music sign-in lists each apart from the
  same browser installed otherwise (`youtube_cookies_flatpak.go`).
  [packaging/flathub](../../packaging/flathub) builds MixMusic from source
  for Flathub, whose build leaves a mark that `flathub.go` tells it by:
  Flathub updates it, so Settings › About offers no download, and it runs
  the yt-dlp of its manifest rather than download one.
- **`internal/taskbar`** puts previous, play or pause, and next on the
  thumbnail of the main window's taskbar button on Windows, through the
  shell's ITaskbarList3, and takes their clicks in a window procedure in
  front of MyGo's.
- **`internal/keypad`** takes Ctrl and the keypad's +, which MyGo gives its
  windows as no key, so that they zoom in as Ctrl+= does (#251): in a
  keyboard hook of the window's thread on Windows, and on Linux in a
  handler of the GTK window's key presses, which GTK runs before the
  surface's. On macOS, View › Zoom In's ⌘+ takes them (`zoomInKey`).
- **`internal/diag`** writes the log, `mixmusic.log` in the logs folder,
  rotated at a megabyte and without the cookies, hashes and tokens a line
  may hold, and has Go write a crash to `crash.log` there, which the next
  start keeps as `crash-<time>.log` and offers to report. Its
  `MemoryRecorder` records memory use while the user has Settings ›
  About › Record memory use on (`internal/app`'s `memory.go`, off at each
  start): a line of `ReadMemory` in `memory.log` each minute, the Go
  heap's figures and the process's resident size where the system tells
  it cheaply (`/proc/self/statm` on Linux, `GetProcessMemoryInfo` on
  Windows, with its private bytes, `proc_pid_rusage` on macOS, with its
  footprint), and a heap profile (`WriteHeapProfile`) when asked, and
  once as the memory passes 1 GB, the newest five kept. Capture mode's
  `act:memory` and `act:heap` use the same. Report a problem names the
  files there are (`System.MemoryFiles`).
  Its `Rest` hands back what the process holds but doesn't use: Go's free
  heap to the system, and on Windows every page of the working set, which
  comes back as it is read; the window rests ten seconds after it was
  minimized or hidden (`client/awayrest.go`, #1882), but for the pages of
  a device it plays to on its own.
