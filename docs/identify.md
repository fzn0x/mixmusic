# Identify a song
<!-- docs: group=using order=35 -->

**Identify a song** names the song another app, MixMusic or a file plays,
or one playing in the room, plays it, and keeps it in Library ›
Identified, where you find it again.
MixMusic doesn't name songs itself: it asks [AudD](https://audd.io) or
[ACRCloud](https://www.acrcloud.com), with a key of yours, and sends them
nothing until you start a take.

## Add a key

In Settings › Playback › **Identify a song**, choose the service and give
its key. The key stays in the system's credential store, as your other
sign-ins do ([Your data and privacy](data-and-privacy.md#sign-ins)).

- **AudD:** sign up on [AudD's dashboard](https://dashboard.audd.io), and
  copy your API token into **API token**. A new account's first 300
  requests are free; then AudD sells plans of requests a month.
- **ACRCloud:** on [ACRCloud's console](https://console.acrcloud.com),
  make a project of Audio & Video Recognition with the ACRCloud Music
  bucket, and copy its **Host**, as `identify-eu-west-1.acrcloud.com`, its
  **Access key** and its **Access secret**. Its first 14 days are free;
  then ACRCloud sells plans.

**Save key** keeps it, and the group then shows the service and the last
characters of the key, with **Remove**, which forgets it. One key at a
time: saving another replaces it.

## Start a take

**Identify a song…** is in the command palette, on <kbd>Ctrl</kbd>
<kbd>Shift</kbd> <kbd>I</kbd> (<kbd>⌘</kbd> <kbd>Shift</kbd> <kbd>I</kbd>
on macOS), and a button at the end of the search box. It opens a sheet
that starts listening at once to the source you chose last, which
**Source** changes:

- **This computer's sound**, at first: what plays on this computer, in
  any app, a browser's tab or a video. MixMusic pauses what it plays
  itself during the take, and plays it again after, as Windows can't hear
  every app but MixMusic and its web view. On Windows, MixMusic hears the
  default output device. On macOS 14.2 and later, it hears every app
  through a tap, once you allowed it to record what other apps play, as
  macOS asks the first time, the visualizer's permission. On Linux, it
  hears the monitor of the default output through PulseAudio, or
  PipeWire's PulseAudio server. Before macOS 14.2, on Linux without either,
  and with the permission refused, the sheet says why, and the other
  sources still work.
- **Microphone**: the room around this computer, through its microphone:
  a song in a shop, a car or on another device. MixMusic opens the
  microphone only while a take runs, and closes it as the take names the
  song, as you choose **Cancel**, and as the sheet closes. It pauses what
  it plays itself during the take, as the microphone would hear it too,
  and plays it again after. [The microphone](#the-microphone) tells what
  each system asks first.
- **What MixMusic plays**: the last 12 seconds MixMusic's own player
  played, at most, and what it plays during the take: for a DJ mix or an
  upload with no title. It hears the sound before the volume, so a song
  muted or played quietly works too. Spotify tracks that Spotify plays,
  in MixMusic or on a Spotify device, never reach it.
- **A file**: choose one, of the kinds the library takes
  ([what plays](local-music.md#what-plays)), or a video of Matroska with
  Opus (`.mkv`) or QuickTime with AAC (`.mov`). MixMusic reads 12 seconds of it from 30
  seconds in, or the last 12 seconds of a shorter file, then 12 from its
  middle.

A level meter shows what the take hears, and **Cancel** stops it. A take
asks the service a first time after about 4 seconds, then at 8 and 12
seconds with all the sound so far, and stops at the first answer that
names the song: most songs take one request. Silence is never sent.

When the take names no song, the sheet says why, with **Try again**: no
song matches, it heard nothing, the service is busy, no answer came, the
service refused your key or it has no requests left, the sound couldn't be
heard, or the service answered what MixMusic can't read.

## The microphone

MixMusic asks for the microphone only when you start a take of
**Microphone**: choosing it in the sheet, or opening the sheet, the tray's
item or the global shortcut while it's the source of your last take.

- **macOS** asks you the first time, with MixMusic's reason. Refused, the
  sheet says so, and **Open settings** opens System Settings › Privacy &
  Security › Microphone, where you allow it.
- **Windows** asks nothing, but **Let desktop apps access your
  microphone**, in Settings › Privacy & security › Microphone, keeps every
  desktop app from it while it's off. The sheet then says so, and **Open
  settings** opens that page. MixMusic hears the default recording device
  in its raw mode, without the echo cancelling and noise suppression made
  for calls, where the device has one.
- **Linux** asks nothing: MixMusic hears the default source of PulseAudio
  or PipeWire, or ALSA's default capture device where neither answers.
  The Flatpak's permission of the sound server lets it record.
- **iPhone, iPad and Android phones, tablets and TVs** ask you the first time
  you start a take, with MixMusic's reason. Refused, the sheet says
  **MixMusic isn't allowed to use the microphone**, and **Open settings**
  opens MixMusic's page in this device's settings, where you allow it. A
  phone, a tablet or a TV hears its own microphone alone, so its sheet has no choice of
  source. The take ends as the sheet closes, and as you leave the app:
  the device keeps the microphone from an app in the background anyway.

A take that heard nothing says the microphone may be muted, or blocked in
the system's settings, with **Open settings** on macOS, Windows and
phones. Without
a microphone, the sheet says **No microphone found**, and while another
app holds it alone, **Another app is using the microphone**.

A Bluetooth headset may switch to its call mode while an app records from
its microphone, at a lower sound quality, until the take ends: the sheet
says so under **Microphone**. With another microphone as the system's
default input, as the computer's own, the headset stays as it was.

## The song's card

The sheet shows the song it named, and so does a row of Library ›
Identified: its cover, title and artist, what the take heard and when,
then its album, genre, release date, label and ISRC, as the service tells
them, and which service named it. Then:

- **Play**, **Play next**, **Add to queue**, **Like** and **Add to
  playlist** act on the song's closest track: Spotify's of the same
  recording, where the service names it and Spotify tracks play from
  Spotify, else the closest song YouTube Music has, as
  [importing a playlist](import-export.md#which-track-each-song-becomes) finds them. Where neither has
  it, the card says so, and **Search** searches for it.
- **Search** searches its title and artist.
- **Share** copies its links, and **Copy** its title and artist.
- **Open in** opens it on the service, or on the one it names: AudD's page
  of the song, or Spotify's, Deezer's or YouTube Music's.
- **Fill tags**, for a song of a file on this computer, opens [Edit
  info…](local-music.md#edit-tags) of the file with its fields filled from
  what the service told: saving writes those that changed.

## Library › Identified

Library › **Identified** lists the songs named, the latest first, under
Today, Yesterday, This week, This month and Earlier, each with what the
take heard and when. The tab shows once a song is kept.

- **Search identified songs** looks through every field: title, artist,
  album, genre, release date, label, ISRC, the service, the file and the
  source.
- Each row has **Play** and **Like**, which act on its closest track, and
  **Delete** in its menu. A click opens its card.
- **Clear identified songs** forgets them all, after asking.

There's no cap. In Settings › Playback › Identify a song, **Keep a
history**, on at first, keeps them; off, a take still names songs, and
keeps none.

**Play a song once it's named**, off at first, plays the song's closest
track as soon as a take names it, in place of what MixMusic paused.

## From any app

**Identify a song** is in the tray icon's menu, and can be a
[global shortcut](desktop.md#global-shortcuts) in Settings › Shortcuts ›
**From any app**. It runs with MixMusic's window closed, with the source of
your last take (this computer's sound, for a file), and answers in a
notification, which opens the song's card. While MixMusic is in front, or
its notifications are off, the window shows the card at once.

## What a take sends

Only a take you start sends anything, and only to the service of your key:
up to 12 seconds of the sound it heard, as a WAV file of 16 kHz mono, of
this computer, of the microphone, of what MixMusic played or of a file, with
your key: AudD's API token, or ACRCloud's access key and a signature made
with its secret, which never leaves your computer. MixMusic makes one
request at a time, a second apart; it tries again twice when the service
says it's busy, after 2 then 4 seconds, and keeps an answer 5 minutes, so
that Try again on the same sound asks nothing. It connects through the
proxy of your other requests, and gives up after 8 seconds to connect and
20 in all. What the service tells of a song is cleaned and cut to 240
characters, and its cover shows only from the service's own image hosts,
over HTTPS. [Your data and privacy](data-and-privacy.md#what-each-feature-sends-where)
lists it with the others.

Phones, tablets and TVs have Identify a song too: its button is in the search box,
where a phone's or a tablet's X takes its place while the box holds text,
and its key goes in Settings › Playback › Identify a song, as on a
computer. It hears this device's microphone, the one source it has.
