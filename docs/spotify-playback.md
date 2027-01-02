# How Spotify tracks play
<!-- docs: group=inside order=40 -->

MixMusic plays Spotify tracks four ways: in MixMusic through Spotify's own player in a hidden page, in MixMusic through Spotify Soloist, on Spotify Connect, or from their recording on YouTube Music.

You choose the way in Settings › Playback › Spotify tracks. Each needs a
Spotify sign-in, for the tracks to come from; through Spotify Soloist, the
sign-in that plays them is Soloist's own. With your web session, tracks play from YouTube Music;
MixMusic's own player and Spotify Connect take a sign-in with a Spotify
app of your own. Signed in with your web session while In MixMusic or On
Spotify Connect is chosen, MixMusic says once, as you sign in or as the first Spotify track
plays from YouTube Music, why it plays from there and how to play it from
Spotify, and keeps your choice for when you sign in with your Client ID.
[Spotify](spotify.md) walks you through both, and tells
what to do when Spotify refuses the sign-in. For the code, read
[the player's part of the architecture](architecture/player.md) and
[its web views](architecture/webviews.md).

## The four ways at a glance

| | In MixMusic, from Spotify | In MixMusic, through Spotify Soloist | On Spotify Connect | In MixMusic, from YouTube Music |
|---|---|---|---|---|
| Who plays the audio | Spotify's player, inside MixMusic | Spotify Soloist, which MixMusic runs | a Spotify app or device | MixMusic's own engine |
| The audio | Spotify's, at Spotify's quality | Spotify's, at Spotify's quality | Spotify's, at Spotify's quality | the track's recording on YouTube Music |
| Lossless | no | in the quality set for it in a Spotify app | yes, once it's on in the device's Spotify ([how](#lossless)) | no |
| Needs Premium | yes | yes, and a Soloist key of your own | yes | no |
| Systems | Windows and macOS | Windows on x86-64, macOS on Apple silicon, Linux | every system, with a device that has Spotify open | every system |
| Equalizer, crossfade, speed | no | no | no | yes |
| Even loudness | no | yes, at Spotify's level nearest yours | no | yes |
| Output device, Exclusive mode | no | yes, but an ASIO driver; on Linux the device under PipeWire, shared | no | yes |
| Visualizer | on Windows, and macOS 14.2 and later | on Windows, but in Exclusive mode, and macOS 14.2 and later | on Windows, for the Spotify app on this computer | yes |
| Cast, 5.1 | no | no | no | yes |
| Podcast episodes | yes | yes | yes | no |
| Default | on Windows and macOS | no | on Linux | no |
| In settings.json | `"spotifyPlayback": "here"` | `"soloist"` | `"connect"` | `"match"` |

When the way you chose can't play a track, as when no device answers or
Spotify can't play in MixMusic, the track plays from YouTube Music
instead, and MixMusic says why once. A Spotify track always downloads as
its recording on YouTube Music, whatever the way, and while you're
offline it plays from its download or the offline cache that way. With
Spotify turned off in Settings › Accounts ›
[Music services](accounts.md#music-services), the Spotify songs you saved
play from YouTube Music too, and MixMusic sets up neither Spotify's player
nor its DRM.

## In MixMusic, from YouTube Music

MixMusic finds the track's recording on YouTube Music, by its title, its
artists and its length, and plays it in its own engine, with everything
[the audio engine](audio-engine.md) does. The listener needs no Premium.
This way is called Match in `settings.json` and in the code.

How the match is made:

1. **The search.** MixMusic searches YouTube Music's songs for the title
   and the first artist, and when none is close enough, its videos, as
   YouTube Music has them in the country you connect from. A
   clean track whose closest song is explicit looks among the videos
   too, and takes a clean one that is close enough over the explicit song.
2. **The score.** Each result scores from 0 to 1:
   - 45% for the title: the lower of the share of the words of the shorter
     title, and of its words other than English filler ("in", "the", "of",
     "and" and the like), that the other has, once both are in lower case,
     without accents and punctuation, and without what names a release
     rather than the song, as "(Remastered 2011)", "- Radio Edit" or
     "[Official Video]", or an unbracketed featured artist such as
     "ft. Guest". An artist's name before or after a spaced hyphen, en dash,
     or em dash doesn't count against a video or a matching artist's track,
     unless it is a self-titled song before or after a version suffix such
     as "Live". Extra bracketed tags and extra detail inside a matching
     version tag don't count against an all-filler title, and an exact
     dash-separated segment within 5 seconds of the track's known length
     counts whole for the title;
   - 35% for the artists: one of the track's artists is the result's, or
     its title names them, as uploads called "Artist - Song" do;
   - 20% for the length: within 2 seconds counts whole, within 5 seconds
     0.8, within 10 seconds 0.5, within 20 seconds 0.2, and beyond that
     nothing; half when either length isn't known;
   - and 0.05 more for a song over a video, as songs are the released
     recordings;
   - then 5% less for a result marked explicit when Spotify marks the
     track clean, or clean when Spotify marks it explicit: of an album's
     explicit and clean versions, the track gets its own.
3. **The choice.** The best result plays when it scores 0.6 or more. One
   that shares only half of the title's words, or half of its non-filler
   words, and whose length is more than 5 seconds off, is another song
   and never plays, nor does one that shares fewer, "Don't" being a word
   of its own that "Can't" isn't. Nor does a much longer unrelated title
   where the shorter shares less than half of its words or non-filler
   words, except for bilingual or subtitled dash-separated segments within 5
   seconds of the track's known length, extra or refined bracketed tags on
   one side, upload labels and credited artist names on videos,
   and user-uploaded videos within 5 seconds of the track's known length.
   A cached match whose title shares less than half of its words after
   artist stripping is also dropped and searched again. Nor does a
   song, or an official video, by another artist, whose title or length
   isn't the track's either. An official video is its artist's, or the
   artist's its title names, as "Artist - Song". Two names are one
   artist's when they share more than half the words of the longer, or
   when one is a name the other credits with others, joined by "&", "+",
   a comma, "and", "feat.", "x", "with" or "vs.", as "Prince" of "Prince &
   The Revolution". "Future Orchestra" adds a word to "Future", and is
   another artist's, and "Glenn Miller & His Orchestra" and "Duke
   Ellington & His Orchestra" are two. Names in two scripts, as 楊丞琳
   and Rainie Yang, may be one artist's, and don't count as another's;
   two Chinese names do, even when the title and the length are the same,
   as covers share a song's backing track. When no result plays, YouTube
   Music has no recording close enough, and the track can't play this way.
4. **The memory.** MixMusic keeps each match in `matches.json` in its
   cache folder, with its explicit mark, so a track is searched for once.
   When one of the two searches failed, as on a poor network, the match
   stands only until MixMusic closes. A match kept from before that these
   rules take for another song, or another artist's, is searched for
   again as the track plays; a download made from it keeps it, until Find
   another YouTube Music match.

While [Hide explicit content](playing-music.md#hiding-explicit-content)
is on, a track whose match is explicit counts as explicit, whatever
Spotify marks it: it doesn't play from that recording, nor download. On a
Spotify device, in MixMusic or over Spotify Connect, Spotify's own mark
counts.

When a match is wrong, choose **Find another YouTube Music match** in the
track's menu: the next play searches again, and a track you downloaded
downloads again as its new match.

## In MixMusic, from Spotify

MixMusic plays the track itself, with Spotify's own player, at Spotify's
quality, with no Spotify app open. It needs Spotify Premium, and Windows
or macOS.

- **How.** Spotify's Web Playback SDK, which MixMusic loads from
  `sdk.scdn.co`, plays Spotify's protected audio in a hidden window of a
  page of MixMusic's own. The web view decrypts it: WebView2 with
  Widevine on Windows, WKWebView with FairPlay on macOS. WebKitGTK on
  Linux can't, so this way is greyed out there:
  [Spotify in MixMusic on each system](architecture/spotify-here.md)
  tells what was tried, and what Linux could do.
- **A device of its own.** The page makes MixMusic a Spotify Connect
  device, named MixMusic, which shows among your Spotify devices while it
  plays. MixMusic plays tracks on it through the Web API, as on any
  device, and follows it by asking the page, which tells at once when
  its track changes. The window opens at the first Spotify track that
  plays this way, and closes when you sign in again or change the
  setting. On Windows it rests after your last Spotify track: a moment
  after that track ends, or once other music takes its place, its memory
  is lowered, and five minutes later it leaves your Spotify devices and
  is suspended. The next Spotify track wakes it, and it joins your
  devices again as the track starts. Half an hour after your last
  Spotify track the window closes, and the memory of its web view goes
  with it, up to about 70 MB: the next Spotify track opens it again, and
  takes a few seconds more to start. A paused Spotify track keeps it
  awake.
- **Your sign-in.** Playing Spotify in MixMusic needs a permission that
  sign-ins made before 0.5.0 lack: Settings › Playback asks you to sign in
  again, and until you do, Spotify tracks play from YouTube Music.
- **The sound.** Spotify's player plays at your volume, on the same curve
  as MixMusic's own, on the system's default device: the
  [output device](playing-music.md#the-output-device) chosen in Settings ›
  Playback doesn't reach it, as the web view plays it where the system
  does. The equalizer, crossfade, Even loudness and speed don't reach it
  either: Spotify keeps its own loudness and speed. On Windows 10
  build 20348 and later, the visualizer hears it through Windows' process
  loopback, and on macOS 14.2 and later through a process tap, once you
  allowed MixMusic to record what other apps play, as macOS asks the first
  time ([the visualizer](audio-engine.md#the-visualizer)). Where it can't
  hear it, it draws nothing.

### What 0.5.9 changed

- **Songs follow one another without a gap.** MixMusic gives Spotify the
  track with up to 20 of the Spotify tracks the queue moves on to after
  it, turns the device's shuffle and repeat off so that it plays them in
  the queue's order, and Spotify goes on to each by itself. Between 1 and
  2 seconds of silence came between them before (#187).
- **A YouTube Music track after a Spotify one starts at once**, as
  MixMusic hears the moment Spotify's song ends. When the queue changed
  meanwhile, as when you chose Play next, what Spotify went on to is
  silenced, and the song you chose plays (#187).
- **A seek into a song's last seconds** no longer leaves a gap or skips a
  song of the queue. Spotify stops on the song a moment while it loads the
  next: MixMusic now gives it up to 2 seconds to go on before it plays the
  next track itself (#273).
- **A track plays once you hear it.** Spotify says a track plays about
  0.3 seconds before its sound starts. Until it sounds, or for 10 seconds
  at most, the track loads: it can't be paused or moved, so a click can't
  start its load over (#184).

## In MixMusic, through Spotify Soloist

[Spotify Soloist](how-it-works.md#spotify-soloist), Spotify's own player
without a window, plays the track, and MixMusic runs it. It needs Spotify
Premium, Soloist installed with a key of your own, in Settings › Playback ›
Tools, and a computer Spotify has Soloist for: Windows on x86-64, macOS on
Apple silicon, or Linux, where nothing else in MixMusic plays Spotify's
own audio. The choice shows only there.

- **Its guide.** **set up Spotify Soloist**, under the choice in Settings ›
  Playback and in Settings › Accounts, opens a guide of four steps:
  1. **Your key**: make one on Spotify's developer dashboard, which takes
     Premium, and paste it.
  2. **Download**: MixMusic downloads Soloist from Spotify, with its
     progress.
  3. **Pair**: sign it in from a Spotify app, as below. After a minute with
     no app, the guide tells what keeps one from finding MixMusic: both must
     be on the same network, and the router, a VPN and the firewall must let
     its devices find each other, which a guest Wi-Fi often doesn't;
     Spotify's desktop app may find MixMusic first. A wait that fails says
     so, and offers Spotify tracks from YouTube Music again.
  4. **Lossless**: play a song, then in a Spotify app open the devices,
     choose MixMusic, then **Change quality settings** › **Lossless**. The
     guide says what Soloist plays as it reports it, "Lossless, 24-bit", or
     "High: Lossless isn't on for this device yet", and which plans have
     lossless. MixMusic can't choose it for you: Spotify has no way for apps
     to.

  Each step stays done, so the guide, left at any step, goes on where it
  was when it opens again.
- **Its sign-in.** Soloist signs in through Spotify Connect, once.
  Settings › Playback › Tools shows the steps under **Spotify account**:
  1. Press **connect**, then open Spotify on your phone or a computer on
     the same Wi-Fi or network, and play any song.
  2. Tap the devices button beside the song, a speaker with a phone.
  3. Choose **MixMusic** in the list. What Spotify moves onto it then,
     MixMusic pauses.

  Soloist keeps that sign-in, and the row says so. Until then, a Spotify
  track plays from YouTube Music, and MixMusic says why once. Each time it
  starts, Soloist takes a moment to sign in again, which MixMusic waits
  for. It needs no Client ID: signed in to MixMusic with your web session,
  Spotify's songs and episodes play through Soloist all the same.
- **How MixMusic follows it.** MixMusic starts Soloist as the first
  Spotify track plays, steers it over its WebSocket API on this computer,
  and follows what it tells of each change, rather than asking. A paused
  Spotify track keeps it. Ten seconds after other music took its place,
  MixMusic lets go of it, and it ends five minutes later, unless a Spotify
  track comes first. With Exclusive mode, it ends as soon as MixMusic's own
  player plays the next track.
- **What it would play by itself.** Soloist plays a track as part of its
  album, and at the track's end would go on to the album's next: MixMusic
  pauses it there and plays its own next track. It pauses what Spotify
  resumes on Soloist as it starts too, and pauses Soloist as you choose
  another way to play Spotify tracks, or quit.
- **When it fails.** A track Soloist doesn't start within 10 seconds, or
  that it says it plays but stands still for 10 seconds, or that it stops
  as it ends by itself, starts again on a Soloist started anew, from where
  it was. After three tries, the track plays on from YouTube Music, and
  MixMusic says why once. A Soloist that doesn't start at all plays the
  track from YouTube Music at once, and one that isn't signed in does once
  it had its moment to sign in again.
- **The sound.** Soloist plays at your volume, on the same curve as
  MixMusic's own, with Settings › Playback's sound where Soloist has it
  (#1635):
  - **The output device** chosen, by its ID: the endpoint's on Windows,
    the device's UID on macOS, and on Linux PipeWire's node. Soloist takes
    a device by name on Linux only under PipeWire. With PulseAudio, an ALSA
    device or an ASIO driver, or while the device chosen is unplugged, it
    plays on the system's default device; a device plugged back in is
    taken at the next Spotify track.
  - **Exclusive mode**, on that device, on Windows and macOS: Soloist takes
    it to itself, and a lossless track reaches it at its own sample rate.
    On Linux it shares the device, as MixMusic's own player shares the
    sound server's. While it holds the device, Soloist ends as soon as
    MixMusic's own player plays the next track, which then takes it.
  - **Even loudness**, at Spotify's own level nearest yours: Quiet (-19
    LUFS) for -20, Normal (-14) for -14, and Loud (-11) for -11 and -7.
    Off, or while Soloist plays to its device alone, it plays each track
    as loud as it was made.

  Soloist starts with them, so changing one starts it anew, and the track
  goes on from the same place. The equalizer, crossfade and speed don't
  reach it, and the settings say so. Soloist takes one track at a time, so
  a moment of silence comes between two Spotify tracks.
- **The visualizer** hears Soloist as it hears Spotify's player in
  MixMusic: through Windows' process loopback, from build 20348, and
  macOS's process tap, from 14.2. On Windows it hears nothing of it in
  Exclusive mode, whose sound goes past the system's mixer, and on Linux
  it draws nothing.

## On Spotify Connect

A Spotify device plays the track: the Spotify app on this computer, your
phone, a speaker or a TV. It needs Spotify Premium, and a device with
Spotify open.

- **Which device.** Settings › Playback › Spotify tracks › Device, or the
  devices button of the player bar, chooses it; by default, the active
  device. Open Spotify on a device for it to show there.
- **How MixMusic follows it.** MixMusic sends the device commands through
  the Web API, asks it what it plays every 3 seconds, and moves the
  progress on each second between. Spotify's reports lag its commands by
  a few seconds, and may name the track by the ID of the copy Spotify
  plays in your country, so MixMusic waits for the device to settle, and
  knows a track by more than its ID. While the device still reports the
  track as loading, paused, right after a command, MixMusic takes that as
  not settled yet, not as paused. A device that takes the track but sits
  paused within 1.5 seconds of where the track was to start is told once
  more to play, once for each track. After that MixMusic follows what the
  device reports.
- **The queue stays in MixMusic**, which tells the device to play the
  next track as one ends.
- **The visualizer** hears the Spotify app on this computer, on Windows;
  other devices it can't hear, and it draws nothing then.
- **Sleep.** As the computer goes to sleep, MixMusic pauses its own
  player, and a device elsewhere plays on. The
  [sleep timer](playing-music.md#a-sleep-timer) pauses that device too,
  after stepping its volume down once a second, which it puts back once
  paused, and hands it no tracks ahead while it ends with a track.

## Lossless

Spotify streams music losslessly, in up to 24-bit quality, but only to
Spotify's own apps (the desktop app 1.2.67 or later, the mobile app 9.0.58
or later) and some Spotify Connect devices. It needs Spotify Premium; in
the countries where Spotify sells Premium Lite, Standard and Platinum, as
India, Indonesia, the UAE, Saudi Arabia and South Africa, it needs
**Premium Platinum**, and Lite and Standard don't have it. So in MixMusic,
Spotify tracks play losslessly **On Spotify Connect**, and through
**Spotify Soloist** in the quality set for it in a Spotify app. In
MixMusic, from Spotify, Spotify's player in MixMusic gets its usual, lossy
audio, and from YouTube Music the track is YouTube Music's recording.

To listen in lossless:

1. In Settings › Playback › Spotify tracks, choose **On Spotify Connect**,
   and open the Spotify app, on this computer or another device. Or, on a
   computer, choose **In MixMusic, through Spotify Soloist**, once it's set
   up ([above](#in-mixmusic-through-spotify-soloist)).
2. Turn Lossless on there:
   - **In the Spotify app on a computer, phone or tablet**: choose your
     profile picture › **Settings and privacy** › **Media quality**, then
     **Lossless**, for Wi-Fi or cellular streaming.
   - **For Soloist, or another Spotify device**, as a speaker: in Spotify on
     your phone, while it plays there, tap the devices button, choose the
     device, MixMusic for Soloist, then **Change quality settings** ›
     **Lossless**.

Through Soloist, the quality badge beside the song, Track info and the
Audio quality sheet show the quality Soloist reports for the song it plays:
Low, Normal, High, Very high, or Lossless with its bits, as "Lossless,
24-bit". It is what plays, not what was chosen: the badge and the sheet
change as soon as Soloist reports another, and Track info shows it as it
opens. The quality sheet says where it is chosen.

Lossless doesn't cover music videos, podcasts or audiobooks, and a weak
connection, Bluetooth or a device without lossless can play it lossy.
[Spotify's help](https://support.spotify.com/article/lossless-audio-quality/)
tells more. Settings › Playback › Spotify tracks tells the same, under the
ways, but through Spotify Soloist.

## Premium and development mode

Spotify keeps apps that it hasn't reviewed in development mode, and every
MixMusic user signs in with such an app, made in two minutes on Spotify's
developer dashboard. Spotify limits these apps, more so since February
2026:

- **The app's owner needs Premium**, or Spotify refuses every sign-in with
  the app. The other accounts need Premium only to play Spotify's own
  audio, in MixMusic or on Spotify Connect: without it, their Spotify
  tracks play from YouTube Music.
- **Five users.** Up to five Spotify accounts, added under Users
  Management in the app's settings, can sign in with it. To let a friend
  in, add them there, or have them make an app of their own.
- **Smaller answers.** A search gives at most ten results of each kind;
  the app sees the tracks of the playlists you own or collaborate on, not
  of playlists others made, which a search leaves out; Spotify gives no
  artist's top tracks, which MixMusic finds with a search instead; and
  shows come without their publisher.
- **A quota.** When MixMusic makes too many requests, Spotify asks it to
  wait, and MixMusic says so.

## Podcast episodes

Spotify's podcast episodes play only from Spotify, in MixMusic or on
Spotify Connect: YouTube Music has no recording of them, so the YouTube
Music way doesn't play them, and says so.

- **Where you left them.** MixMusic keeps where you left each episode, and
  starts it 5 seconds before. An episode you never played in MixMusic
  starts where Spotify says you left it, as on your phone. That takes a
  permission sign-ins made before 0.5.9 lack: sign in to Spotify again for
  it.
- **What's different.** Episodes don't crossfade, play at Spotify's own
  speed, and don't scrobble. A search asks Spotify for ten shows and ten
  episodes.
