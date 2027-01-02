# On the desktop
<!-- docs: group=using order=60 -->

MixMusic on your desktop: the mini player, full screen and the full-screen
player, the MacBook notch player, floating lyrics, the tray, media keys and
media controls, global shortcuts, notifications and Discord.

Most of what this page covers is in [Settings › Desktop](settings.md#desktop),
and the global shortcuts are in [Settings › Shortcuts](settings.md#shortcuts).
All of it works on Windows, macOS and Linux unless a section says otherwise.

## The mini player

The mini player is a small window that stays on top of your other
windows, unless you unpin it, with what plays and the buttons to control
it. Open it with:

- the mini player button at the end of the player bar;
- <kbd>Ctrl</kbd> <kbd>M</kbd> (<kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>M</kbd> on macOS, where <kbd>⌘</kbd> <kbd>M</kbd> stays the system's Minimize), or
  **Mini player** in the command palette;
- **Mini player** in the tray icon's menu.

On an iPad, the button and the command open it in a window of its own,
beside MixMusic and other apps in Split View, Slide Over or Stage
Manager, which you size as any. An iPhone and an Android phone or tablet
show MixMusic in one window, and have no mini player.

In its bar shape, it shows the cover, the title, the artists with the mark of their service,
and the time and the length ("live" for a live stream), with a line of the
accent along its foot for the progress. Its buttons:

- at the top right, one button that opens MixMusic's main window, a pin,
  **Keep on top**, and one that closes the mini player;
- beside the time, the buttons of its [panel](#its-panel): the queue, the
  lyrics and the output device, and, after a track couldn't play, a red
  warning sign; and, while a music video plays with
  [the mini player's video](#the-video-in-the-mini-player) on, **Video**;
- [shuffle and repeat](playing-music.md#shuffle-and-repeat), in the accent
  while they're on, around previous, play or pause, and next;
- the heart, which [likes](library.md#liked-songs) what plays, and the
  thumbs-down, which [dislikes](playing-music.md#dislikes-and-skipping) it;
- the volume: a click mutes and unmutes, the mouse wheel over it turns the
  volume up and down, and a small slider shows above it while the pointer
  is over it. <kbd>Tab</kbd> reaches the button and then the slider, whose
  arrow keys set the volume; <kbd>Escape</kbd> closes it.

![The mini player playing アイドル by YOASOBI: the cover on the left, the title, the artist with the mark of YouTube Music, 1:20 of 3:33 and the buttons of the queue, the lyrics and the output device beside it, shuffle, previous, pause, next and repeat, the heart, the thumbs-down and the volume, at the top right the buttons that open the main window and close the mini player, and along its foot the line of the progress in the accent, under the cover and a little past it](shots/mini-player.webp)

The line along its foot seeks: click it or drag it, or reach it with
<kbd>Tab</kbd> and use the arrow keys. Under the pointer it thickens, and
the time there shows above it.

The pin beside the close button, **Keep on top**, is on at first, as the
mini player always stayed on top. Press it and the mini player, and its
[video window](#the-video-window), can go behind other windows; press it
again to keep it above them. MixMusic remembers it, apart from the main
window's [Keep on top](#keep-the-window-on-top). An iPad's mini player is
a window of the system's own, which has no pin. On Linux under Wayland
no window can keep itself on top, so the pin isn't shown there.

Drag the mini player anywhere but its buttons to move it, and drag its
edges to resize it: in the bar the cover takes its height, and grows up to
180 px at 100% zoom, and a drag into another size
[changes its shape](#its-shapes). It opens where you left it. A right
click opens a menu of [speeds](playing-music.md#speed) for what plays, and
of the [sleep timer](playing-music.md#a-sleep-timer). The mini player
takes no keyboard shortcuts but the zoom's, and <kbd>Escape</kbd>, which
closes its panel. It [zooms](look-and-feel.md#density-text-size-and-zoom)
with the main window, and its window grows and shrinks with it.

### Its shapes

The mini player has three shapes. What is described above is the **Bar**,
which it has at first. The sizes here are at 100% zoom.

- **Strip**: a slim line with no cover, from 200 by 56 up to 80 high. The
  title and the artists share one line, then come previous, play or pause
  and next, the volume, and the buttons that open MixMusic and close the
  mini player, with the progress along its foot. As the strip narrows, the
  title gives way first, and below about 290 wide the volume goes. Shuffle,
  repeat, the heart, the thumbs-down, an episode's skips, the buttons of
  the [panels](#its-panel) and, where the volume has no room, **Mute** are
  in its right-click menu.
- **Bar**: the cover on the left as tall as the player, from 340 by 112
  up to 180 high.
- **Card**: square or taller, from 200 by 200, and no wider than 1.3 times
  its height. The cover fills its width on top, with the buttons that open
  MixMusic and close the mini player over its corner. Under it come the
  title, the artists with the time and the buttons of the panels, and the
  line sung now, lit word by word as in the Lyrics panel, when the lyrics
  have times: an episode shows its chapter. The lyrics' credit shows under
  that line for the first 5 seconds of each song. Then come the transport
  and the progress. MixMusic looks up the lyrics of each track while the
  card shows, as it does when the Lyrics panel is open.

Pick a shape in the right-click menu (**Shape**), with a command of the
[command palette](settings.md#the-command-palette) (**Mini player shape: Strip**,
**Bar** or **Card**), or in **Settings › On the desktop › Mini player
shape** (on an iPad, in **Settings › Appearance › Mini player**). The window changes its shape where it stands, at the size that
shape had last, and a command picked while the mini player is closed opens
it in that shape. Dragging the edge of the window changes the shape too:
up to 80 high is a strip, from 200 high is a card when it is no more than
1.3 times as wide as high, and anything else is a bar; when you let go of
the edge, a size between two shapes snaps to the nearer one, and a size
too small or too large for its shape to the shape's own limits. Each shape
keeps its own size, and the mini player opens in the shape you closed it
in.

The panels open above or below every shape, as the next section tells;
the shape is the player's part of the window, not the panel's.

### The video in the mini player

**Video in the mini player**, in Settings › On the desktop (on an iPad,
in Settings › Appearance › Mini player), is off at
first. Turned on, and with **Show the video of music videos** on in
Settings › Playback › Music videos, the cover of the bar and of the card
plays the picture of a music video, muted and in time with the sound, as
the now playing page does, whole in its cover with the rest black. The
strip has no cover and shows none. The main window shows no picture while
the mini player is open: one window plays it at a time. Everything
[the picture of music videos](playing-music.md#the-picture-of-music-videos)
tells holds here: data saver plays the smallest picture, your system's
asking for less motion leaves a button on the cover that plays it, and the
web view that plays it closes a minute after the last picture. Without a
web view, the setting says why, and the mini player shows only its cover.

The row is off, with its reason, while music videos show no picture. A
phone has no mini player and none of this.

### The video window

The **Video** button, beside the buttons of the panel and in the right-click
menu, turns the mini player into a video window while a music video
plays: a mode of its own, beside the [shapes](#its-shapes), where the
picture fills the window at its own shape. It opens at 512 by 288 at 100%
zoom where the mini player stands, and you can resize it freely, to 256 by
144 at the least and as large as you like. The Video button turns it back
into the shape the mini player had, where it was; each keeps its own size
and place, and MixMusic opens the window as you left it. Picking a shape
turns it back too, and so does turning off the video in Settings or the
picture of music videos.

In the video window the title, the artists, the buttons, the transport and
the progress stay out of sight: they show over the picture while the
pointer is over the window or a control has the keyboard's focus, and
while nothing plays. Drag the window anywhere but its controls to move it;
a right click opens the mini player's menu. With **Lyrics on the video**
on, the line sung now shows over the picture's foot, lit word by word
where the lyrics have the words' times, with the lyrics' credit for the
first 5 seconds of each song, above the progress, so that showing the
controls moves nothing. A song or a music video that can't play its
picture shows its cover whole instead. The video window has no panels:
turning back into the mini player opens the one the mini player had.

### Its panel

The buttons beside the time open a panel under the mini player, or above
it when it's at the foot of the screen, one at a time:

- **Queue:** the track playing and what plays after it, with your place in
  the queue, as "3 of 24". Click a track to play it, and right-click it
  for its menu, as in [Up next](playing-music.md#the-queue-and-up-next).
  A page its menu goes to, as Go to album, opens in the main window.
- **Lyrics:** the line sung now, which lights up word by word where the
  [lyrics](lyrics.md) have the words' times, and the line after it, in
  Latin letters where the lyrics panel shows them so. Lyrics without times
  show whole. For a podcast's episode, the chapter that plays, and the
  next.
- **Output device:** the [output devices](playing-music.md#the-output-device)
  of your computer, and the [cast devices](casting.md) on your network and
  your Spotify Connect devices, while the player bar shows their buttons.
  Click one to play there.
- **The red warning sign,** after a track couldn't play since the mini
  player opened: why, as its toast's
  [details](troubleshooting.md#tracks-that-fail-to-play) tell, with
  **copy**. Once you close it, the sign goes until another track fails.

![The mini player with its queue open under it: Up next, 1 of 20, with アイドル by YOASOBI playing at the top in the accent, then the songs after it with their covers, artists and lengths, and at the panel's top right the × that closes it; the queue's button beside the time is in the accent while the panel shows](shots/mini-player-queue.webp)

The window grows to show the panel, and shrinks back as it closes, the
mini player staying where it is. Its button again, the × at the panel's
top, or <kbd>Escape</kbd> closes it. The mini player opens with the panel
it showed as it closed, but the warning sign's.

## Full screen

**Full screen, or leave it** puts MixMusic's window in full screen on its
display, and takes it out again:

- <kbd>F11</kbd> on Windows and Linux, and <kbd>⌃</kbd> <kbd>⌘</kbd>
  <kbd>F</kbd> on macOS, where <kbd>F11</kbd> shows the desktop; the
  command palette, and on macOS **View › Enter Full Screen** and the green
  button. [Settings › Shortcuts](settings.md#change-a-shortcut) changes its
  keys: the View menu's item on macOS has none of its own, so the keys you
  give the command work there too.
- On Windows and Linux the window has no title bar in full screen, so
  <kbd>Escape</kbd> leaves it too, unless a dialog, a menu or the bar of the
  [tracks you selected](playing-music.md#selecting-tracks) takes it first.
- A window you quit in full screen starts in full screen. One you quit from
  the [full-screen player](#the-full-screen-player) starts out of it, at
  the size and place it had before.
- [Close to the tray](#close-to-the-tray) works in full screen too.

## The full-screen player

The full-screen player fills the screen with the song that plays: its
cover, or the picture of its music video, its controls, and its lyrics.
The sidebar, the top bar, the side panel and the player bar make room for
it; toasts, the command palette and dialogs still show over it. Open it
with:

- the **Full-screen player** button on the now playing page, beside the
  video's buttons, or the one over the player bar's cover, which shows as
  the pointer comes over the cover;
- <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>F</kbd> (<kbd>⇧</kbd> <kbd>⌘</kbd>
  <kbd>F</kbd> on macOS), or **Show or hide the full-screen player** in
  the command palette;
- **Full-screen player** in the tray icon's menu, beside **Mini player**,
  and on macOS **View › Full-Screen Player**;
- a double click on the [picture of a music video](playing-music.md#the-picture-of-music-videos).

It puts the window in [full screen](#full-screen) on its display, and
leaving full screen in any way closes it. Where the system won't, as some
Linux window managers, it fills the window. <kbd>Escape</kbd>, the same
keys, and the close button at its top right close it, and the window
leaves the full screen it went into for it.

- **What it shows:** the cover, its
  [moving cover](playing-music.md#moving-covers) while **Show moving
  covers** is on, or the picture of the music video, sized from the
  screen; the title, the artists and the album, which open their pages;
  the progress bar; and like, dislike, shuffle, previous, play or pause,
  next, repeat, the video's switch with **Video quality** and **Lyrics on
  the video** beside it, the column's buttons and the volume. Every control
  has a name for screen readers, and <kbd>Tab</kbd> reaches it.
- **The quality** of what plays, under the names, in the
  [badges of the full-screen lyrics](lyrics.md#full-screen-lyrics): rest the
  pointer on them for the bitrate.
- **Its column:** **Lyrics**, or a podcast episode's details, or **Up
  next**, at the right. Its button again closes the column, and the cover
  sits in the middle. A music video with no column fills the screen, the
  names and the controls over its foot, and the line sung above them while
  Lyrics on the video is on.
- **Its lyrics** have a size of their own, apart from
  [Lyrics size](lyrics.md#how-lyrics-look): 36 points, 40 in a window 1440
  points wide, and 48 from 1920. **Smaller text** and **Larger text**, at
  the head of the column, move it 4 points at a time, from 24 to 64, and
  MixMusic keeps the change. Alignment and Line spacing apply, the
  translation and the Latin letters show as the lyrics panel shows them,
  and the lyrics end with their credit.
- **The ground** is the now playing page's, as
  [Now playing ground](look-and-feel.md#the-now-playing-ground) sets it. It
  moves only while music plays, and never while your system asks for less
  motion.
- **The controls fade:** after 3 seconds with no move of the pointer and
  no key while music plays, they fade to 15% and the pointer hides. A move,
  a key, a click or a turn of the wheel brings them back. A control you
  reached with <kbd>Tab</kbd> doesn't fade. While your system asks for less
  motion they fade at once, and a music video waits for you to press play
  on it.
- **The display stays awake** while it shows and music plays: it may sleep
  again once you pause, close the player, or hide the window.
- **The picture** of a music video is chosen for the screen, as
  [Video quality](playing-music.md#the-picture-of-music-videos) says: on
  Auto up to 1080p, a height you choose up to 2160p, and the smallest with
  data saver.

A phone's or a tablet's window fills its screen already, and its now
playing sheet is its full-screen player: it has no other, and no full
screen command.

## The player around the notch

On a MacBook whose screen has a notch, MixMusic widens the black around the
camera while a track is loaded: the cover on the left, and bars that move
while it plays on the right.

- **Click either side** for a panel that grows down from the notch, with
  the player, the progress bar, and the line of the [lyrics](lyrics.md)
  sung now, with the lines before and after it. For a podcast's episode,
  it shows the [chapter](podcasts.md#episode-details-and-chapters) that
  plays instead. The panel shows the lyrics in
  [Latin letters](lyrics.md#other-scripts-in-latin-letters) when the lyrics
  panel does.
- **The cover** in the panel opens MixMusic on the now playing page.
- **To close it**, press <kbd>Escape</kbd>, click either side of the notch
  again, or move the pointer away for two seconds.

The player shows over every app and on every Space, in full screen too,
and stays while MixMusic is in the tray. It leaves the keyboard in the app
you were using until you open the panel, and gives it back when the panel
closes. It is black with white text whatever your theme, as it extends the
notch.

It is on by default. Turn it off with **Player around the notch** in
Settings › Desktop, a switch that shows only on Macs with a notch, or with
`"notchPlayer": false` in `settings.json`. Other Macs, external displays, a
MacBook with its lid closed, Windows and Linux show nothing of it.
[The notch's part of the architecture](architecture/notch.md) tells how
it's drawn.

## Floating lyrics

**Floating lyrics**, in Settings › Desktop and off at first, shows the
[lyrics](lyrics.md) sung in a see-through strip above your other windows,
over a game, a video or your work, while a track is loaded, also while
MixMusic is in the tray (the menu bar on macOS).

- It shows the line sung now, which lights up word by word where the
  lyrics have the words' times, and the line after it at half its size
  (**Next line**, on at first). It shows the lyrics in
  [Latin letters](lyrics.md#other-scripts-in-latin-letters) and their
  [translation](lyrics.md#translate) as the lyrics panel's switches
  do, so it asks nothing new of Unison.
- For a podcast's episode it shows the
  [chapter](podcasts.md#episode-details-and-chapters) that plays. Without
  timed lyrics it shows the title and the artists, with "No timed
  lyrics.", or what the lyrics panel says, as "This track is
  instrumental."
- For each song's first 5 seconds, where the lyrics come from, and who
  gave them, shows under the lines, as the lyrics panel says it: some
  sources ask for it wherever their lyrics show. The toolbar shows it
  too.

At first only the words show, with a shadow that keeps them readable over
any background. The rows under the switch set **Text size** (16 to 64 px,
32 at first), **Text opacity** (40 to 100%), **Backdrop opacity**, a dark
backing behind the words (0 to 100%, 0 at first), and **Colour**, the
colour of the words sung: the theme's accent, white, or a colour you pick.

Unlocked, drag the strip from anywhere to move it, and its edges to resize
it. Under the pointer its backdrop rises to at least 40%, and a toolbar
shows at its top: lock, smaller and larger text, the backdrop's opacity,
previous, play or pause, next, and the × that hides the strip. After them,
in a strip with room for it, a small badge shows the quality of the song that
plays, such as Opus or Lossless: click it for the
[Audio quality](playing-music.md#audio-quality) sheet, in MixMusic's main
window. **Audio quality badge**, in
[Settings › Playback › Lyrics](lyrics.md#how-lyrics-look), hides it.

**Locked**, every click goes through the strip to the windows under it,
and the toolbar hides. Show, hide, lock and unlock it from:

- the switch, and the **Lock** switch under it, in Settings › Desktop;
- **Show or hide floating lyrics** and **Lock or unlock floating lyrics**
  in the command palette, and as [global shortcuts](#global-shortcuts),
  which have no keys at first;
- the [tray](#the-tray) icon's menu, and the mini player's menu, on a
  right click;
- the floating lyrics button at the top of the lyrics panel, in the accent
  while they show.

It first opens 880 by 144 px at 100% zoom, centred 40 px above the foot of
the screen the main window is on, and opens where you left it since, at
the size you gave it, locked or not. It never takes the keyboard, so the
app you're in keeps it and [notifications](#notifications) of the tracks
that start still show; it has no taskbar or Dock button, and
<kbd>Escape</kbd> does nothing to it. It repaints only while a word fills
or its letters move, and under your system's reduce motion setting, words
only fill.

How it floats depends on your system:

- **macOS:** on every Space, and over apps in full screen.
- **Windows:** above the other windows of the virtual desktop it shows on.
  It's see-through only with DirectComposition, which Windows 8 and later
  have.
- **Linux:** above the other windows on X11, see-through only with a
  compositor running, and under Wayland where your desktop has the layer
  shell, as KDE Plasma, Sway or Hyprland, with `libgtk-layer-shell`
  installed, which the Flatpak and the `.rpm` bring. On GNOME under
  Wayland, which has no layer shell, it's a window as any: GNOME places
  it, and other windows may cover it, as the row's description in Settings
  says there. Under
  X11 a click on the unlocked strip may give it the keyboard.

It closes with MixMusic's main window. Phones and tablets have none.
[Its part of the architecture](architecture/floating-lyrics.md) tells how
it's drawn.

## The tray

MixMusic puts an icon in the tray (the menu bar on macOS). Its menu has
**Play / Pause**, **Next**, **Previous**, the
[**Sleep timer**](playing-music.md#a-sleep-timer)'s lengths and ends,
[**Identify a song**](identify.md#from-any-app),
[**Private session**](accounts.md#private-session), checked while it's on,
**Show MixMusic**,
[**Full-screen player**](#the-full-screen-player), **Mini player**, and the item that quits MixMusic. On
Windows and macOS, a click on the icon shows the main window and a right
click opens the menu; on Linux, a click opens the menu. It also has
[**Floating lyrics** and **Lock floating lyrics**](#floating-lyrics),
checked while they show and while they're locked (on Linux, **Show or hide
floating lyrics** and **Lock or unlock floating lyrics**).

![The tray icon's menu on Windows: Play / Pause, Next and Previous, then Show MixMusic and Mini player, then Exit](shots/tray-menu.webp)

### Close to the tray

On macOS this row is **Close to the menu bar**, as the icon is in the menu
bar there.

With **Close to the tray** on, in Settings › Desktop, closing the main
window keeps the music playing: MixMusic hides in the tray until you show
it again from the tray icon, by starting MixMusic again, or with a global
shortcut of your own for **Show MixMusic**. It is off on a new install, so
closing the window quits MixMusic.

- To quit with Close to the tray on, choose the quit item of the tray
  icon's menu, or <kbd>⌘</kbd> <kbd>Q</kbd> on macOS.
- On macOS, a click on MixMusic's icon in the Dock shows the window again.
  A window closed in full screen leaves full screen first, then hides, and
  comes back in full screen.
- In the Flatpak, MixMusic asks your desktop's background portal to let it
  play on with the window closed.
- On Linux, MixMusic serves the tray icon on the session bus, which needs
  no library, and a desktop that shows such icons; GNOME needs its
  AppIndicator extension. Without
  a tray icon, closing the window quits MixMusic, and a start at login
  opens the window. MixMusic asks your desktop whether it shows tray icons
  each time the window closes, so adding or removing the extension takes
  effect at once, and the **Close to the tray** row shows only while there
  is a tray: without one, or where MixMusic couldn't add its icon, the row
  is gone.
- In the Flatpak, if your desktop refuses to let MixMusic run in the
  background, MixMusic tells you and turns **Close to the tray** off. A
  window hidden in the tray comes back, and closing it quits MixMusic.

## Media keys and the system's media controls

MixMusic shows what plays in your system's own media controls, with the
cover, the title and the artists, and takes their buttons:

- **Windows**: the media flyout, which shows with the volume keys and in
  Quick Settings, with the cover, play or pause, previous, next and a seek
  bar.
- **macOS**: Now Playing, in Control Center, which the media keys and the
  buttons of headphones reach too. While an episode plays, it skips back
  and forward by the episode's [skips](podcasts.md#skip-back-and-forward).
- **Linux**: an MPRIS player, which your desktop shows in its media
  controls and passes its media keys to. In the Flatpak, it shows under the
  Flatpak's name. Setting the speed (rate) over MPRIS sets MixMusic's
  [speed](playing-music.md#speed).
- **Android**: the media notification, which Quick Settings and the lock
  screen show as well. Swipe MixMusic away from the recent apps while music
  plays, and it plays on from there. Once you pause, it ends about ten
  minutes later, or as the phone next wakes after that, to save the
  battery, unless you play on or open it. Newer versions of Android stop it
  in the background instead, where it uses no battery and Play goes on.

The covers there come from the
[covers MixMusic keeps](library.md#the-offline-cache) on disk, so a cover
you saw in the window shows there at once, and offline too. A track [on
this computer](local-music.md) shows the cover its file holds, or the one
beside it, from MixMusic's copy in its cache.

**Media keys**, in Settings › Desktop and on by default, has the keyboard's
play or pause, next and previous keys control MixMusic, and its stop key
pause it, on Windows and Linux. macOS has no such switch: there the media
keys reach MixMusic through Now Playing, as the buttons of headphones do.
Nor does Linux under Wayland: your desktop gives the keys to MixMusic
through its media controls (MPRIS), as it does to any player, without a
global shortcut to confirm.
While a track loads, they and the system's controls do nothing:
a track can't be paused or moved until you hear it.

### In the car with Android Auto

On an Android phone, MixMusic is one of the media apps on the car's screen in
Android Auto:

- **What plays**, with its cover, the seek bar, play, pause, previous and
  next. A song you change on the phone changes in the car, and one you choose
  in the car plays on the phone.
- **Up next**: the songs after the one that plays, as the
  [queue](playing-music.md) has them, up to 100. Tap one to play it.
- **Recently played**: the last 50 songs you played. Tap one to play them on
  from it, as Home's Recently played does. It is empty while a
  [private session](accounts.md#private-session) keeps your plays private.

The car may connect while MixMusic is closed: MixMusic starts without its
window, and the car lists what it showed last at once. Android 11 and later
also keep MixMusic in their media controls once it stops, after you swipe it
away or restart the phone, with the song that played: Play goes on from it.

Android Auto lists apps installed from outside Google Play, as MixMusic is,
once you allow them. It costs nothing:

1. Open Android Auto's settings on the phone: on most phones, Settings ›
   Connected devices › Connection preferences › Android Auto.
2. Tap **Version** at the bottom ten times, and allow the developer settings.
3. In the menu at the top, open **Developer settings**, and turn on
   **Unknown sources**.
4. Connect the phone to the car again.

### Lyrics in the media controls

**Show lyrics in media controls**, in Settings › Desktop below Media keys
and off at first, shows the line being sung in the system's media
controls, so that you can follow the lyrics from Windows' media flyout,
macOS's Now Playing or your Linux desktop's media widget. **In place of**
chooses what the line takes the place of, **Artist** (the default) or
**Title**, as a small screen may show only one. The switch doesn't need
Media keys, and turning it off puts the plain artist or title back at once.

- The line changes as the lyrics panel lights it, with the same lead and
  your timing of the lyrics, and MixMusic wakes at the next line's time
  instead of asking again and again. A seek, a change of speed and a pause
  plan it again, and while paused the line stays. Where you chose
  **Romanized only** or **Romaji only** for a language, the line is in
  Latin letters.
- Before the first line, in gaps, on blank lines, for lyrics that aren't
  synced or that you show as plain text, and for a track with no lyrics,
  the controls show the plain artist or title. A podcast episode is left
  alone and its lyrics never looked up, and so is a track a Spotify device
  plays.
- **Lyrics that ask for a credit stay out.** Better Lyrics, Unison and
  lrc.red, and a plugin's source that gives a credit, ask apps that show
  their lyrics to credit them with a link, which the media controls can't
  show. Their lines never reach them, no other source's lines stand in for
  them, and those tracks keep their plain title and artist there. As
  MixMusic asks Better Lyrics and Unison first, many tracks stay plain
  while the switch is on. Phones and tablets show another source's line
  instead (below).
- A new line sends only text: the cover stays. At most one line shows a
  second on Windows, macOS and phones, and two on Linux; the lines in
  between are skipped, and the last one shows.
- **Linux** also hands the desktop the whole lyrics as plain text, in MPRIS's
  `xesam:asText`, for lyrics that ask for no credit.
- **Car and headset screens** show the line only where the system passes the
  media controls on over Bluetooth (AVRCP), as BlueZ's `mpris-proxy` does on
  Linux.
- The lyrics are looked up for every track that plays while the switch is
  on, not only while a lyrics view is open, from the same sources and memory
  cache as the [lyrics panel](lyrics.md#where-lyrics-show).

#### On phones and tablets

The notification of the music and the lock screen show the line sung too,
with **Show lyrics in the notification and on the lock screen** in Settings ›
Playback › Lyrics. It is on at first there, and a setting of its own: a
backup made on a computer doesn't turn it off. A TV has the switch too.

- **On Android**, the line shows in place of the title. Headphones, cars,
  and apps that keep a list of what you play, as scrobblers do, still get
  the song's title and artist. Some phones have media controls of their
  maker's, which may show the title instead.
- **On an iPhone or iPad**, **In place of** chooses the artist or the title,
  as on a computer, and the screens of headphones and cars show the line
  too.

Where the lyrics panel's lyrics ask for a linked credit, which a
notification can't show, the line comes from the next of your
[sources](lyrics.md#choose-and-order-the-sources) that asks for none and has
synced lyrics, such as LRCLIB or QQ Music. The lyrics panel keeps its own,
so the two may word a line differently. A track no such source has synced
lyrics of keeps its plain title and artist, and so does one whose lyrics you
[picked](lyrics.md#pick-another-source) or edited, where those ask for a
linked credit: another source's may be of the wrong song. A source you turned
off is never asked.

With data saver on, or over mobile data and other metered connections, the
line of a [music video](lyrics.md#music-videos) whose lyrics weren't timed to
it before keeps the song's times, or stays out where the video is longer: the
notification reads no audio to time them.

### The taskbar thumbnail on Windows

On Windows, the thumbnail that shows while the pointer rests on MixMusic's
taskbar button has three buttons: previous, play or pause, and next. They
are off while there's no track to play.

### The window title

The main window's title names the track that plays, for the taskbar, the
window switcher and screen readers, and starts with "Paused:" while it's
paused. Turn off **Show what plays in the window title** in Settings ›
Desktop to keep it to MixMusic's name.

## Keep the window on top

**Keep on top**, in Settings › Desktop and off at first, keeps MixMusic's
main window above your other windows, for when you work beside it.
MixMusic remembers it between starts. A Wayland desktop keeps no ordinary
window above the others, so there the switch and the command are left out.
Turn it on or off with:

- the **Keep on top** switch in Settings › Desktop;
- **Keep the window on top, or not** in the command palette, which has no
  keys at first: Settings › Shortcuts can give it some. A toast says
  which it did;
- **Keep on Top** in macOS's Window menu, checked while it's on;
- `"keepOnTop": true` in `settings.json`.

The [mini player](#the-mini-player) has a pin of its own, **Keep on top**
beside its close button, on at first. On Linux, your desktop decides: one
on Wayland may keep no window above the others, the mini player included.

## Global shortcuts

Global shortcuts are keys of your own that control MixMusic whichever
window is in front, even with its window closed to the tray. Record them in
the **From any app** group at the top of
[Settings › Shortcuts](settings.md#change-a-shortcut), for:

- Play or pause
- Next track and Previous track
- Skip forward and Skip back, which move by an episode's
  [skips](podcasts.md#skip-back-and-forward), or 10 seconds in a song
- Volume up, Volume down and Mute
- Like what plays and Dislike what plays
- [Sleep timer](playing-music.md#a-sleep-timer): last length, and Sleep
  timer: cancel
- [Say what's playing and Say this line of the
  lyrics](playing-music.md#what-your-screen-reader-says), which answer in a
  notification while another app is in front
- [Identify a song](identify.md#from-any-app), which answers in a
  notification
- Show MixMusic
- [Show or hide floating lyrics](#floating-lyrics), and Lock or unlock
  floating lyrics

![Settings › Shortcuts: the From any app group at the top, "These keys control MixMusic whichever window is in front", with Play or pause, Next track, Previous track and Volume up, each with none and a Set button](shots/shortcuts.webp)

A new install has none. To set one, choose **set** on its row and press
the keys; <kbd>Escape</kbd> cancels and <kbd>Backspace</kbd> removes it.

- A global shortcut needs <kbd>Ctrl</kbd>, <kbd>Alt</kbd> or the Windows
  key on Windows, <kbd>Ctrl</kbd>, <kbd>Alt</kbd> or <kbd>Super</kbd> on
  Linux, and <kbd>⌘</kbd> or <kbd>⌃</kbd> on macOS. <kbd>F1</kbd> to
  <kbd>F12</kbd> may stand alone, but <kbd>F12</kbd> on Windows, which
  keeps it for itself.
- While MixMusic runs, those keys do nothing else, in MixMusic's own window
  too: a command of the window that had them gives them up.
- Keys the system refuses, as when another app has them, stay yours: the
  row says why, with **try again**, and MixMusic tries again at each
  start.
- On Wayland, global shortcuts need a desktop with the GlobalShortcuts
  portal: it asks you to confirm them, and its keyboard settings can change
  them. Without it they can't work, and the group says so. On macOS, a letter is the key in its place on
  a US keyboard.
- Liking or disliking from another window shows a notification, while
  notifications are on and neither MixMusic's window nor the mini player
  is in front.

The media keys work as they do without any global shortcut.

## Notifications

With **Notifications** on, in Settings › Desktop and on by default,
MixMusic shows a notification when a track starts while its window isn't
in front: the title, the artists and the album, with the cover. A click
on it shows MixMusic. None shows while the mini player is in front, or on
a MacBook while the player around the notch is open: they show the track
already. [Floating lyrics](#floating-lyrics) never hold them back. The
tray icon's tip names what plays too.

**New episodes,** below Notifications and on at first, has a notification
tell of each show you follow that has [new episodes](podcasts.md#new-episodes),
with the title of the newest, whether MixMusic is in front or not; a click
on it opens the show's page. It is a switch of its own: Notifications off
leaves it on.

On a phone, a tablet or a TV, only **New episodes** is in Settings ›
Playback › Notifications, and turning it on asks Android or iOS to allow
notifications. No notification tells of the track that starts there: the
media notification and the lock screen show it. New episodes work while
MixMusic is open or playing.

- The cover is its centre square, as the player bar shows it: the middle
  of a music video's thumbnail. On Windows it takes the place of the tray
  icon; on macOS it is attached, a thumbnail that grows as you expand the
  notification; on Linux it is the notification's image, where your
  desktop shows one.
- It is the cover the system's media controls show, from the covers
  MixMusic keeps: a track on this computer shows the cover its file holds,
  or the one beside it.
- MixMusic waits up to 2 seconds for a cover it hasn't downloaded yet:
  without one by then, the notification shows without it. When the next
  track starts meanwhile, only the next one's shows.

## Discord

While the Discord app runs on your computer, your Discord profile shows
what you listen to: the title, the artists, the cover and the time left.
Pausing clears it, and a live stream shows how long it has played. You
can [choose what it shows](#what-your-discord-status-shows). Discord's
member list shows the artist beside your name at first, which you can
change to the song's title, to any text with
[placeholders](#what-your-discord-status-shows), or to MixMusic's name. In the release's downloads there's nothing to set up: turn it
off with **Show what plays on Discord** in Settings › Desktop. A copy
built elsewhere needs an application of your own first, as
[Your own Discord application](#your-own-discord-application) tells.

- **Discord application ID**, under the switch, shows the name of a Discord
  application of your own in place of MixMusic's while the name after the
  activity is empty: create one in Discord's
  [developer portal](https://discord.com/developers/applications) and paste
  its application ID.
- Under them, a **preview** shows your status as Discord's card does, of
  what plays, or of a song while nothing does, and follows what you choose
  below it, the lines as you type them.
- Discord's own Spotify status comes from your Discord account's link to
  Spotify. To show only MixMusic, turn off "Display Spotify as your status"
  in Discord's Connections.
- MixMusic finds Discord's Canary build too, and Vesktop installed with
  Flatpak. In MixMusic's Flatpak, a Discord app that isn't a Flatpak shows
  what plays only if it was running when MixMusic started, as the
  switch's description says there.

### Your own Discord application

Discord names each status after a Discord application, whose ID MixMusic
sends with what plays. Discord's
[Developer Terms](https://support-dev.discord.com/hc/en-us/articles/8562894815383)
keep an application's ID out of open-source code, so MixMusic's source has
none: the release's downloads get MixMusic's own application as they are
built, and every update of them keeps it. Copies built elsewhere have
none, and show nothing on Discord until you paste the ID of an application
of your own; the row under the switch says so there. Those are:

- a copy built from the source, with `bun run dev`, `bun run build` or
  `nix build`, and `nix run github:fzn0x/mixmusic`;
- a copy built as Flathub builds it, from `packaging/flathub`;
- the builds that CI keeps as artifacts, of pull requests and of main.

To make one, free, with your Discord account:

1. Open Discord's
   [developer portal](https://discord.com/developers/applications) and
   choose **New Application**.
2. Name it as Discord should say after "Listening to", as "MixMusic" or a
   name of your own, accept the terms, and create it.
3. On its **General Information** page, copy the **Application ID**, a
   long number.
4. Paste it into **Discord application ID** in Settings › Desktop.

It needs nothing else: no bot, no secret and no redirect. An ID you paste
wins over MixMusic's in the release's downloads too.

### What your Discord status shows

The rows under the preview choose what your profile says. At first it
says the title, the artists, the cover and the time left, "Listening to"
and the application's name, with the artists in the member list, and a
pause clears it.
On a phone or a tablet, which has no Settings › Desktop, these rows are in
Settings › Accounts, in the builds made with Discord's Social SDK: the
APKs for Android, and the release's IPA for iPhone and iPad, once a
Discord account is linked there, as
[Discord on a phone or a tablet](accounts.md#discord-on-a-phone-or-a-tablet)
tells.

| Row | What it does |
|---|---|
| Activity | What Discord says you do: **Listening** (at first), **Playing**, **Watching** or **Competing**, which Discord writes as "Listening to", "Playing", "Watching" or "Competing in" before the name. They are the four kinds of activity that Discord's [local RPC](https://docs.discord.com/developers/topics/rpc) takes of an application such as MixMusic; the preview's header follows, as "Competing in MixMusic". |
| Listening to (Playing, Watching, Competing in) | What Discord shows after the activity, using the same placeholders and custom text as the lines below (for example `{title}` for the song's title). Empty at first, so Discord shows the application's name (MixMusic's or your own application ID's). **reset** clears it back to the application's name. |
| Member list shows | What Discord writes beside your name in the member list: **the application's name**, **the first line** or **the second line** (at first), which is the artist unless you change it. For a text of your own there, as `{artist} · {title}`, write it in that line, with any of the placeholders below. An empty line shows the application's name. Up to 0.5.15 it was the application's name at first: an update changes it to the second line, unless you had chosen a line or written a name after "Listening to". How each looks is up to Discord, which doesn't say; check it on your own Discord. |
| First line, Second line | What the two lines say. Type text and placeholders (below). A placeholder at a line's start or end with nothing to show, as the album of a single, takes the separator beside it along. Anything else in braces shows as typed, and the row says so in red. A line holds 128 characters, as many as Discord shows; an empty one shows nothing. **reset** puts back `{title}` or `{artist}`. |
| Large picture, Small picture | What each picture shows: **the cover** (the large one at first), **the artist's picture** from their page on YouTube Music or Spotify, **the service's badge**, **a link of your own**, or **none** (the small one at first). A link of your own is an `https://` address of up to 256 characters, to an image Discord can read. These two rows replace the **Cover** and **Service badge** switches, and start as you had set them. A picture that is missing, as a file's cover, is left out. The small picture shows on the large one alone: when only the small is there, it takes the large one's place. While paused, the pause badge shows as the small picture. |
| Large picture's hover text, Small picture's hover text | What each picture says as it is hovered, with the placeholders: `{album}` for the large one and `{service}` for the small one at first. Empty, the picture says nothing. |
| Time left | How long the track has played and how long it has left, as a bar; a live stream, how long it has played. On at first. |
| Button 1, Button 2 | Up to two buttons under your status, which Discord shows to the others who see your profile, not always to you. Each has a switch, a **label** of up to 32 characters, and where it leads: **the track on its service**, **the artist's page**, **the album's page**, or **a link of your own**, an `http://` or `https://` address of up to 512 characters. The label and a link of your own take the placeholders. Button 1 is the old **Listen button**: it says **Listen on Spotify** or **Listen on YouTube Music** while its label is empty, and opens the track there. Button 2 has no label at first, which leaves it out. A button with no link, as for a file on your computer, is left out. Both are off at first. |
| Keep while paused | A paused track stays, marked with a pause badge, whose tip says Paused, and without its time. Off, a pause clears your status, as before. |

The placeholders of the lines, the hover texts and the buttons are
`{title}`, `{artist}`, `{album}` and `{service}` (YouTube Music, Spotify
or my computer), and, since 0.5.14:

- `{speed}`, which shows "1.25×" while the track plays at another speed than
  its own, and nothing at its own;
- `{quality}`, which shows the quality of what plays in a few words: "Opus
  130 kbit/s", "5.1 E-AC-3", or "Lossless", with its bits and kHz above
  48 kHz, as "Lossless 24/96". It shows nothing while a track loads, for
  what Spotify plays itself, and while a cast device plays, which chooses
  the quality. [Track info](playing-music.md#track-info) tells more.

In a link of your own, each placeholder shows as part of an address, so
that `https://example.com/?q={title}` finds the song.

Discord reads the badges from MixMusic's GitHub repository, and an
application of your own shows them as MixMusic's does. The artist's picture
needs one request to the artist's page on their service, once for each
artist, as you play; a track of your music server or a file has none, and
shows no picture there.

On Linux, MixMusic finds the Discord app in the runtime and temporary
folders, and in every folder of `$XDG_RUNTIME_DIR/app/`, every
`$XDG_RUNTIME_DIR/.flatpak/<id>/xdg-run` and every `$XDG_RUNTIME_DIR/snap.*`,
so that Discord packaged as a Flatpak or a Snap, and clients such as Vesktop,
are found whatever their name.

## Start at login

**Start at login**, in Settings › Desktop, starts MixMusic when you sign in
to your computer, with its window hidden in the tray, from where the tray
icon shows it. In the Flatpak, it goes through your desktop's background
portal, which may ask you first.

## Sleep

MixMusic pauses as the computer goes to sleep, and stays paused when it
wakes, ready where it was. A Spotify Connect device elsewhere plays on.
The computer going to sleep ends the
[sleep timer](playing-music.md#a-sleep-timer).

## Control from a key or a script

A Stream Deck key, a keyboard macro or a script can play, pause and skip
in the MixMusic that runs, with no window coming forward: with a
[link](#mixmusic-links), as `mixmusic://next`, or with the flag of the
same name, given to MixMusic's program.

| Flag | What it does |
|---|---|
| `--toggle`, `--play`, `--pause` | plays or pauses, plays, pauses |
| `--next`, `--previous` | skips to the next track, goes back |
| `--volume-up`, `--volume-down`, `--mute` | turns the volume up or down by 5%, as the global shortcuts do, mutes or unmutes |
| `--shuffle`, `--repeat` | turns shuffle on or off, goes from off to Repeat: all, to Repeat: one, and back to off |

The program is in a place of its own on each system:

- **Windows**: `MixMusic.exe`, which the installer puts in
  `%LocalAppData%\Programs\MixMusic`, as in
  `"%LocalAppData%\Programs\MixMusic\MixMusic.exe" --next`. A batch file
  waits for it, and finds its status in `%ERRORLEVEL%`.
- **macOS**: the program inside the app, as in
  `/Applications/MixMusic.app/Contents/MacOS/MixMusic --next`: `open`
  gives an app its flags only as it starts it. A script opens a link
  with `open -g mixmusic://next`, which leaves MixMusic in the
  background.
- **Linux**: `mixmusic --next` with the `.deb` or the `.rpm`, or the
  AppImage itself with `--next` after it.

For what these flags can't do, as seeking, liking, playing a track of the
queue, setting the volume to a percentage, reading the state or hearing of
each change, [a program on this computer controls MixMusic over
HTTP](control-api.md), with a token.

With no MixMusic running, a flag prints `MixMusic isn't running` and ends
with status 1, without starting MixMusic. A link starts it, as any link
does.

A Stream Deck key needs no plugin. On Windows, its **Open** action takes
the program and a flag as its App / File:
`"C:\Users\you\AppData\Local\Programs\MixMusic\MixMusic.exe" --next`. On
Windows and macOS, its **Website** action takes a link as its URL:
`mixmusic://next`.

Liking or disliking what plays has no link or flag: any web page can
open a link, once the browser asks, and a like changes your account.

## mixmusic:// links

Links that start with `mixmusic://` open a page of MixMusic, or play a
track, from a browser or another app:

| Link | What it does |
|---|---|
| `mixmusic://search?q=lofi+piano` | searches for "lofi piano" |
| `mixmusic://album/<id>`, `mixmusic://artist/<id>`, `mixmusic://playlist/<id>` | opens an album, an artist or a playlist |
| `mixmusic://library`, `mixmusic://explore`, `mixmusic://stats`, `mixmusic://marketplace`, `mixmusic://settings` | opens that page |
| `mixmusic://marketplace/themes?theme=<id>`, `mixmusic://marketplace/plugins?plugin=<id>` | opens the [marketplace](marketplace.md) at that theme or plugin; it installs nothing |
| `mixmusic://play/<track id>` | plays a track |
| `mixmusic://toggle`, `mixmusic://play`, `mixmusic://pause` | plays or pauses, plays, pauses, with no window coming forward |
| `mixmusic://next`, `mixmusic://previous` | skips to the next track, goes back, with no window coming forward |
| `mixmusic://volume-up`, `mixmusic://volume-down`, `mixmusic://mute` | turns the volume up or down by 5%, mutes or unmutes, with no window coming forward |
| `mixmusic://shuffle`, `mixmusic://repeat` | turns shuffle on or off, goes to the next repeat, with no window coming forward |

The ID of music is MixMusic's own: the service's ID after `yt:` for YouTube
Music or `sp:` for Spotify. A theme's or a plugin's is the name of its folder
in the [community's add-ons](https://github.com/fzn0x/mixmusic/tree/main/community),
as `paper-mint`. Opening MixMusic a second time, or a link while it runs,
opens the page in the window that's there.
