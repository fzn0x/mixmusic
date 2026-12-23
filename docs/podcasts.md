# Podcasts
<!-- docs: group=using order=40 -->

MixMusic finds and plays podcasts from YouTube Music and Spotify, follows shows, and starts each episode where you left it, here or on another device.

YouTube Music's podcasts play with no account. Spotify's play [from Spotify itself](spotify.md#how-spotify-tracks-play), which needs Spotify Premium and a [sign-in with a Client ID](spotify.md#developer-api-optional).

## Find shows and episodes

[Search](playing-music.md#search) for a show or an episode, then choose the Podcasts pivot of the results. It shows the shows found as tiles, then the episodes found, each with its show's name. The services choice above the results keeps both services with All music, only Spotify's or only YouTube Music's. MixMusic asks the services for podcasts only once you open the pivot.

- **A show's tile** opens its page. Its play button plays the episode you left partway, or else the newest one. Its menu has Open, Play and Copy link.
- **An episode's row** plays it, with the episodes that came out after it: double-click the row, or click its cover.

## A show's page

- **The head:** the show's cover, its authors, how many episodes it has, and its description, with these buttons:
  - **Play,** which plays the newest episode, or **Resume,** when you left an episode of the show partway, which plays it from where you left it;
  - **Follow,** or **Following** once you follow the show: see [Following shows](#following-shows);
  - **More,** with Open on its service and Copy link.
- **The episodes,** the newest first, each with its cover, its title, the day it came out (as "Oct 26", with the year when it isn't this one), its length, and how much of it is left ("12 min left"), or "played".
- **Above them,** a search box and two choices:
  - **Search episodes** finds the episodes that hold every word you type, in their titles and their descriptions, and reads the rest of the show's pages as you type, saying so under the list until it has them all.
  - **Newest first** turns to **Oldest first** when clicked, and back. Oldest first reads every page of the show first, as the services list the newest first, then shows the oldest at the top. The page keeps its order while MixMusic runs.
  - **Hide played** leaves out the episodes you heard to their end, on every show's page, until you turn it off.
- **What plays after an episode** is the show's next newer one, not the next row: playing an episode from the page queues the show forward in time, leaving out those you heard, but the one you chose, in any order and whatever the search shows. Play queues the newest alone, since nothing came out after it.
- **Load more episodes,** at the foot, reads the next page of them.

![The page of the Lex Fridman Podcast, a YouTube Music show: its cover, its authors and description, the Play and Following buttons and the More button, then its episodes, newest first, each with the day it came out and its length](shots/show.webp)

A Spotify show's page says so when Spotify tracks play from YouTube Music: Spotify's podcasts play only from Spotify, so choose “In MixMusic, from Spotify” or “On Spotify Connect” in [Settings › Playback](playing-music.md#how-spotify-tracks-play). Signed in with a [web session](spotify.md#web-session-sp_dc-recommended), neither plays them, as Spotify refuses a web session's sign-in to both: the page says to [sign in with a Client ID](spotify.md#developer-api-optional) in Settings › Accounts instead.

## An episode's menu

An episode's menu, from its … button or a right click, has Play, Play next and Add to queue, [Add to liked songs](library.md#liked-songs), [Dislike](playing-music.md#dislikes-and-skipping) and [Add to mix](library.md#mixes), Go to podcast, which opens its show, and Mark as played or Mark as unplayed. Signed in to YouTube Music, an episode of YouTube Music has **Save for later** too, or **Remove from saved** once it's in your [Episodes for later](#episodes-for-later). Open in its service and Copy link follow. **Download** follows for an episode of YouTube Music, or **Remove download** once it is downloaded: see [Downloaded episodes](#downloaded-episodes). Episodes don't start radios. Spotify's episodes don't download.

With the pointer over an episode's row, a button in place of its length adds it to the queue, and plays it while nothing plays. With the keyboard's focus in the row, Shift+Enter adds it, and Alt+Enter (⌥Enter on macOS) plays it next.

## Following shows

Follow a show with Follow on its page.

- **[Signed in](accounts.md) to its service,** following saves the show there too: on YouTube Music or on Spotify. Signed out, MixMusic keeps it on its own.
- **A show you saved on the service,** as in another profile or on your phone, says Following on its page, and Following stops following it there too.
- **[Library](library.md#the-library-page) › Podcasts** lists:
  - **New episodes:** those that came out lately of the shows you follow, as [New episodes](#new-episodes) tells;
  - **Keep listening:** the episodes you left partway, the latest 20, with how much is left of each;
  - **Episodes for later,** signed in to YouTube Music: see [Episodes for later](#episodes-for-later);
  - **Following:** the shows you follow in MixMusic, each with how many new episodes it has on its cover, and, signed in to YouTube Music, a card of its own New episodes first;
  - **Saved on Spotify** and **Saved on YouTube Music:** the shows saved on each service you signed in to, past those you follow here.

![Library › Podcasts with three shows under Following: the Lex Fridman Podcast, Dissect and Ongoing History of New Music, each with its cover, its authors and the mark of its service](shots/podcasts.webp)

## New episodes

Library › Podcasts lists the new episodes you haven't heard, the newest first, of every show you follow in MixMusic or saved on YouTube Music or Spotify: those that came out since MixMusic first checked their show. A show you follow says how many it has on its tile.

- **When MixMusic checks:** as it starts, every 6 hours while it runs, and when Library › Podcasts shows more than 30 minutes after the last check. It reads the first page of each show, one show at a time, as its page reads it: through YouTube Music's own API, which YouTube doesn't document, and Spotify's Web API, only while you're signed in to Spotify.
- **A show's first check** only notes what is out, so that following a show never fills the list. After it, an episode counts as new when it wasn't on the show's page before, but one that came out a week or more before that first check.
- **When a service is busy,** answering that it gets too many requests, MixMusic waits 30 seconds, then a minute, and leaves that service's other shows for the next check after a third try. A show that fails is read again at the next check.
- **Played,** an episode leaves the list, as when you mark it played. A show you stop following takes its new episodes with it. MixMusic keeps the latest 100 it found.
- **A notification** tells of each show with new episodes, with the title of the newest; a click opens the show's page. **New episodes,** in [Settings › Desktop](desktop.md#notifications), beside Notifications and on at first, turns them off. On a phone the switch is in **Settings › Playback › Notifications**, and turning it on asks the system to allow notifications; MixMusic checks while it is open or playing, not once the system has closed it, so a notification may wait until you open it.

## Episodes for later

Signed in to YouTube Music, Library › Podcasts lists your account's Episodes for later, as YouTube Music keeps them, and an episode's menu has **Save for later** and **Remove from saved**, which change the list on your account, as YouTube Music's own app does. A card under Following opens YouTube Music's own New episodes. Both are lists of YouTube Music's API that YouTube doesn't document: they may change without warning.

## Downloaded episodes

An episode of YouTube Music downloads to play without the network, as [songs download](library.md#downloads): through the same queue, which waits for the network and, unless you allow it, for a connection that isn't metered, and in the same folder. Spotify's episodes play only from Spotify, so they don't.

- **Download** is in an episode's menu, and **Download N episodes** in the More menu of a show's page: those the page lists, as far as you loaded them, that aren't downloaded. A mark on each row tells where its download is.
- **Library › Podcasts** has a **Downloaded** section, under New episodes, with a search and a sort by the day released, newest first, the title or the length, and Reverse order. They stay out of the list of songs in Library › Downloads.
- **Offline,** an episode plays from its file, keeps where you left it, and shows its description with its chapters, which MixMusic keeps beside the audio. Its transcript isn't kept.
- **Delete once played,** in Settings › Playback › Downloads, removes a downloaded episode once it counts as played, as [Where you left off](#where-you-left-off) tells, or you marked it played, and it isn't the one that plays. It is off at first; turning it on removes the episodes played already. A [private session](accounts.md) changes nothing for downloads: they download and go as they do otherwise.
- **Long episodes** of three hours or more play and download with a bounded share of memory, and stay out of the offline cache, which would give them a large share of it.

## Where you left off

MixMusic keeps where you left each episode, so that it starts there the next time, on its own or from the queue. [The podcasts' part of the architecture](architecture/podcasts.md) tells how.

- **It starts a little before:** an episode plays from 5 seconds before where you left it, to pick up the sentence.
- **What it keeps:** nothing for the first 15 seconds of an episode, and an episode within 2 minutes of its end, or the last 3% of a short one, counts as played. MixMusic keeps the places of your latest 500 episodes.
- **Whatever played before:** an episode played from its show's page starts where you left it, in MixMusic or on another device, whatever the queue before it was at.
- **Moving within an episode,** as Previous does after its first seconds, starts it again; it never jumps back to where you left it.
- **Mark as played** and **Mark as unplayed,** in an episode's menu, change what MixMusic keeps.
- **Keep listening** holds the 20 episodes you left partway most lately. **Remove,** the × on a row, with the pointer over it, or Remove from Keep listening in its menu, takes an episode out of it but keeps where you left it, with **undo** in a toast; it comes back as you play it again.

Episodes play one after another without a [crossfade](playing-music.md#crossfade-and-gapless-playback), and the next one's audio isn't fetched ahead. A queue that ends on an episode never starts a [radio](playing-music.md#autoplay-and-radios): with **Autoplay** on, it adds the show's next newer episode you haven't heard, reading up to 20 pages of the show to find it, and plays it; with Autoplay off, or nothing newer to hear, it stops there. A show whose episodes can't be read says so and stops.

### With YouTube Music

Signed in to YouTube Music, MixMusic and YouTube Music go on from each other's place:

- **From your phone:** an episode starts where you left it on another device, when that's newer than where you left it in MixMusic. One you finished there starts from its start.
- **To your phone:** while an episode plays, MixMusic tells YouTube Music how far you got, as YouTube Music's own player does, so that YouTube Music on your phone goes on from there.
- **The switch:** ["Add what you play to your history"](accounts.md#your-youtube-music-history), in Settings › Accounts, governs this too. Turned off, or signed out, nothing goes to YouTube Music.

## Spotify's episodes

- **They play only from Spotify,** with ["How Spotify tracks play"](spotify.md#how-spotify-tracks-play) in Settings › Playback set to In MixMusic, from Spotify (on Windows and macOS) or On Spotify Connect, either of which needs Spotify Premium and a [sign-in with a Client ID](spotify.md#developer-api-optional): Spotify refuses a web session's sign-in to both. YouTube Music has no recording of them.
- **Where you left them:** Spotify tells MixMusic where you left an episode on another device. A sign-in to Spotify made before MixMusic had podcasts doesn't allow it: [sign in to Spotify](spotify.md#sign-in) again once, in Settings › Accounts.
- **Speed:** Spotify plays its episodes at their own speed, so the speed button is dimmed while one plays.

## Episode details and chapters

Where a song shows its lyrics, an episode shows its details: in the [side panel](lyrics.md#where-lyrics-show), which then says Details (the same button by the player, or Ctrl+Shift+L), and on the now playing page, under the player.

- **What they show:** the show, which opens its page, the views, the day the episode came out and its length, then its whole description.
- **Times** in the description, as 12:34 or 1:02:03, play the episode from there.
- **Links** open in your browser.
- **Chapters:** lines that start or end with a time are chapters, and the chapter that plays lights up as the episode goes on. The [mini player](desktop.md#the-mini-player)'s panel shows it too, and on a MacBook with a notch, the [notch player](desktop.md#the-player-around-the-notch), with the chapters before and after it.
- **Where they come from:** YouTube Music's Details tab, or Spotify, asked for the first time they show, and kept: a refresh doesn't ask again.
- **Transcript:** under the description, an episode of YouTube Music shows its captions on YouTube as a transcript, made from speech when it has no other, while [YouTube captions](lyrics.md#choose-and-order-the-sources) is on in Settings › Playback › Lyrics. Each line shows its time, the line said now lights up, and a click on a line plays the episode from there.

![Now playing an episode of the Lex Fridman Podcast, at 1:09 of 3:34:26: its cover with the visualizer on the left, and under the player its details: the show, 1.3M views, Oct 26 and 3 hr 34 min, then its description with its links](shots/episode.webp)

## Speed

Podcasts have a speed of their own, apart from songs': Podcasts, in Settings › Playback › Speed, 1× at first. Episodes play at it, and songs at theirs.

While an episode plays, the speed button by the player, the command palette's Speed up, Slow down and Normal speed, and the rate the system's media controls set change the podcasts' speed. The palette's commands say so in a toast, "Podcasts play at" the speed; of the system's media controls, only MPRIS, on Linux, sets a rate. The button's menu has steps from 0.75× to 2× and a slider from 0.2× to 3×, at the episode's own pitch: the [pitch of songs](playing-music.md#pitch) leaves episodes as they are. [Playing music](playing-music.md#speed) has the rest.

## Skip back and forward

While an episode plays, two buttons that show their seconds sit inside Previous and Next, which stay: back before play, and forward after it. They are in the player bar, the now playing sheet of a phone, the [mini player](desktop.md#the-mini-player), whose menu holds them when its window has no room, and the [notch player](desktop.md#the-player-around-the-notch).

- **How far:** **Skip back** and **Skip forward,** in Settings › Playback › Speed, below Podcasts: 5, 10, 15, 30 or 60 seconds each, 15 back and 30 forward at first.
- **The keys agree:** while an episode plays, <kbd>←</kbd> and <kbd>→</kbd>, and the command palette's Back and Forward, move by the same seconds; a song moves 10 seconds. Back and Forward can be [global shortcuts](desktop.md#global-shortcuts) too, which move as the window's keys do.
- **The system's media controls:** on macOS, Now Playing, in Control Center and on the lock screen, has skip back and forward by those seconds while an episode plays. On Linux, MPRIS seeks as it always did, and Windows' media flyout keeps Previous and Next.

## Not counted

Episodes don't scrobble to [Last.fm or ListenBrainz](accounts.md), and the [stats](library.md#stats) leave them out. The [history](library.md#history-and-recently-played) keeps them.
