# Webviews

Three web pages still show, and only while they're needed:

- **Spotify in MixMusic itself** (`internal/app/spotifyhere.go`): Spotify's
  Web Playback SDK, which decrypts Spotify's protected audio, in the hidden
  window of `public/spotify.html`, one of the app's two pages, which it
  embeds.
  It opens at the first Spotify track that plays in MixMusic, and makes
  MixMusic a Spotify device of its own, which the player plays tracks on
  through the Web API and follows by asking the page (`Page.Eval`); the page
  gets its token from `SpotifyPage.Token`, and tells `SpotifyPage.Changed`
  when what it plays changes, for the player to ask at once. A track plays
  with the Spotify tracks the queue moves on to after it, which the device
  goes on to without a gap, and the player follows it there
  (`internal/player/connect.go`). At a track's end, the player gives it up
  to 2 s to go on before it plays the next track itself: after a seek into
  a track's last seconds, Spotify stops on it a moment while it loads the
  next. WebView2 decrypts Spotify's audio with Widevine, and macOS's
  WKWebView with FairPlay, where the window keeps its page running while
  hidden (`herePage`). On Windows the page rests after the last Spotify
  track (`internal/app/spotifyrest.go`): 10 s after the device's last use
  a page that plays nothing gets WebView2's low memory target
  (`Page.SetMemoryTarget`), and after 5 min its player disconnects, as a
  suspended page couldn't answer Spotify, and the page is suspended
  (`Page.Suspend`). The next track resumes it, with its memory back, and
  its player connects again. A Spotify track paused keeps it awake, as
  the player asks the device what it plays every second; a command to a
  resting page doesn't wake it, and a page whose player plays, as from
  Spotify's apps, stays awake. A hidden page like it held about 230 MB
  awake, 210 MB at the low target and 42 MB suspended, and answered
  within 10 ms of its resume. Suspended, WebView2's other processes
  stay: on a Windows 11 PC, 86 MB of private memory, the decryption
  module of Spotify's frame 32 MB of it. So 25 min after the page fell
  asleep the window closes (`hereCloseAfter`), and the next track opens
  it cold, 2.4 to 5 s to sound against 0.7 s warm (#1952). The page's own
  check of the web view's DRM asks for a key system and makes no keys
  (`canPlay` in `public/spotify.html`): keys made there started a second
  decryption module, for `mygo.localhost`, 19 MB, which stayed. WebKit can't lower or suspend a page, and
  macOS's page keeps running.
  WebKitGTK has no EME:
  [Spotify in MixMusic on each system](spotify-here.md) tells what each web
  view gives the SDK.
- **Google's sign-in to YouTube Music**, whose cookies MixMusic keeps.
- **The picture of music videos** (`video.go`, `internal/app/video.go`),
  with "Show the video of music videos" on in Settings › Playback, which
  the Song and Video switch turns too (`songorvideo.go`): a web
  view of the main window, on the now playing page, in place of the
  cover, of `public/video.html`, the other page of the app. It is made
  when a picture first shows, and closed a minute after the last one. The
  page plays the picture, muted, through Media Source Extensions, fetching
  it from the proxy at the stream scheme, which serves that page alone,
  and follows the engine's time (`Player.Clock`), which the window sends
  it four times a second with the moment it read it. A box over the web
  view keeps the pointer and the keyboard in the native interface, and
  the line sung, with Lyrics on the video on, paints over the picture
  (`videolyrics.go`), as what paints after a web view shows over it. The
  mini player's window makes a web view of its own while its video is
  on (`windows.md`); the stream scheme serves the page of the window that
  shows the picture. The
  stream is picked for the view's largest frame (`videoPixels`): the
  square's, or the larger view's, the width of the display
  (`largerRoom`), or for the height chosen (`videoAsk`,
  `stream.PickVideoLines`), so that a window resized keeps it; another
  view or height fetches another, the one before playing until it comes.
  One the page can't play steps down to the next lower height once
  (`videoBroke`). What only offers the picture, as the rows of the settings
  and the video button while it is off, asks `videoMissing`: on Linux, where
  asking MyGo for a web view loads WebKitGTK, it looks for the files where
  the system's loader does (`internal/app/webkit.go`). A switch turned on
  asks MyGo (`videoSwitch`), as does a picture about to show (#1927).
  On Linux, MyGo gives a web view it hid its new size
  before it shows it again, which GTK doesn't measure: the page kept the
  size it last showed at (#1859). So there the picture and the clips are
  three points shorter as they come into view, scrolled there too, and
  take their own size 100 ms later (`sizeWeb`), as a size that changes
  while a web view shows is taken. Made again while it shows, a picture
  keeps its size.
  Its loop mode plays the clip of an album's moving cover
  (`movingclip.go`, `internal/app/movingcovers.go`), which plugins give
  (`internal/app/albumclips.go`), and before it a song's own, which
  plugins give too (`internal/app/songclips.go`,
  `internal/plugins/clips.go`): the page fetches the clip whole from
  the stream scheme, which serves it from the store of clips, as a blob,
  loops it muted and cut to the sleeve's square, follows no clock, and
  fails a clip that shows no new frame for 5 seconds. The page follows
  the sound, and sees new frames, by `requestVideoFrameCallback`, whose
  time it takes only where it is near now (`shownAt`): WebKit on a Mac
  tells it on another clock. Without it `timeupdate` serves. WebKitGTK
  has it and may never call it: `timeupdate` sees a clip's frames there,
  and a video keeps the sound's speed and jumps once it is 0.3 s off, as
  each change of the rate empties WebKitGTK's player for some 200 ms. A
  time told more than 2 seconds ago, as before the computer slept, isn't
  followed. GIF covers move
  with no web view (`movingcover.go`): MyGo's GIF decoder draws each
  frame into a bitmap that a `Draw` closure paints as it comes due.

The pages take the proxy of Settings › Desktop › Network on Windows
(#660): `proxyWebPages` (`webproxy.go`) adds `app.WebProxyArgs`,
Chromium's `--proxy-server` and `--proxy-bypass-list`, or
`--no-proxy-server`, to `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS` before
the first page, so a change applies from the next start
(`WebProxyChanged` tells the row). Chromium speaks SOCKS4 without 4a and
SOCKS5 without a sign-in: SOCKS4a goes as SOCKS4, SOCKS5h as SOCKS5.
`answerProxySignIn` gives each window MyGo's `Page.SetAuthHandler`,
which answers an HTTP proxy's challenge, whose host WebView2 names, with
the sign-in of the settings. macOS's WKWebView and Linux's WebKitGTK
keep the system's proxy until MyGo has an API to set theirs.
