# Accounts
<!-- docs: group=start order=20 -->

Sign in to YouTube Music, Spotify, your own music server, Last.fm, ListenBrainz and Libre.fm in MixMusic, all optional:
the sign-in window, your own browser, a browser's session, brand channels, scrobbling and signing out.

MixMusic needs no account: YouTube Music's search, artists, albums,
playlists and radios work signed out, as soon as you open it. Sign in for
your own library and recommendations. Every account is in Settings ›
Accounts, and MixMusic keeps each sign-in in your system's
[credential store](data-and-privacy.md#sign-ins) (the keyring on Linux): on
Windows, one the Credential Manager can't keep goes in a file encrypted for
your Windows account, and on Linux without a keyring, in a file only you can
read, not encrypted. The texts of Settings name the place your system uses.

## Private session

**Private session**, at the top of Settings › Accounts, keeps what you
play and search out of your history and out of the services that keep
one, as when you lend your computer, or play something you'd rather not
see in your recommendations. It shows whether or not you signed in
anywhere. Turn it on there, with **Private session** in the command
palette, which Settings › Shortcuts can give a key, or with its check in
the tray icon's menu. While it's on, a mark in the player bar says so, and
opens these settings; a toast says when it starts and when it ends.

It ends when MixMusic quits. **Keep it on after a restart** keeps it on
until you turn it off. Two checks under it choose what it covers, both on
at first:

- **Plays.** No play joins your history, or the play log behind Stats,
  Your year and the Plays sort. None goes to your YouTube Music history,
  as a play or as how far you got in an episode, and Last.fm,
  ListenBrainz, Libre.fm and your music server get no scrobble, no
  now-playing update and no play report. Your Discord status clears. A
  track counts as the session is when it
  [counts as played](library.md#history-and-recently-played): one that
  counted before you turned the session on stays counted, and one that
  counted during it never counts, not even once you turn it off before
  the track ends.
- **Searches.** No search joins your recent searches, the songs
  [Identify a song](identify.md) names stay out of Identified, and
  YouTube Music is searched signed out, so its answers hold nothing made
  for you, and your account's search history keeps none of it.

What it covers hides too: the recent searches, on the search page and in
the search box, and Home's Recently played, Picked for you and Jump back
in.

**Still saved** during the session: likes, which still go to your
services and, with Send likes as loves on, as loves to the scrobbling
services; playlists and mixes; downloads; where you left episodes; the
saved queue; and the offline cache, which keeps the audio of what you
play and lists it in Library › Downloads. Scrobbles queued before the
session still go out. The
[check of the downloaded playlists](library.md#checking-for-them-in-the-background),
which asks YouTube Music and Spotify in your name, waits for the session
to end.

What it can't keep:

- **Spotify** still adds the tracks it plays to its own history, in
  MixMusic or on Spotify Connect: Spotify lets apps read whether its own
  private session is on, not start one. Start one in Spotify's app if you
  want that too.
- The system's media controls still show what plays, to any app that
  reads them, such as [one that scrobbles](accounts.md#lastfm) on Android, as do the [stream overlay](stream-overlay.md) and the
  programs that use the [control API](control-api.md), while you turn
  them on.
- Android's [home screen widget](desktop.md#on-androids-home-screen) shows
  what plays too, while it plays. It keeps nothing of it after.
- YouTube Music on your other devices doesn't learn how far you got in an
  episode, so it [doesn't go on from there](podcasts.md#with-youtube-music).
- A track you move to another computer with
  [remote control](remote-control.md) counts there, as that computer's
  own private session says.
- In [Listen with friends](listen-with-friends.md), everyone in the room
  sees and hears what plays, as always. A guest's own plays count on the
  guest's computer, as its session says: the host never sees them.
- Your music server still sends MixMusic the audio of its tracks, which
  its own logs may keep.
- Plugins can read whether the session keeps the plays, and a plugin
  that logs plays can pause too; what a plugin does is up to it.

**Remove from history**, in the menu of a play in Library › History,
takes that one play out of your history and Stats, such as one made
before you turned the session on. What YouTube Music and the scrobbling
services already got of it stays there.

In settings.json, the session is `private`, with `on`, `keep`, `plays`
and `searches`.

## Music services

Settings › Accounts › Music services, above the sign-ins, has a switch for
Spotify and one for YouTube Music. Both are on at first. A service you turn
off leaves MixMusic's pages: its pivot and shelves on Home, its scopes in
search, its part of the library, its sign-in here, and, for YouTube Music,
Explore. Turn it on again and everything comes back as you left it.

- **Spotify off.** MixMusic asks Spotify nothing, keeps your sign-in for
  later, and sets up neither Spotify's player nor its DRM. The Spotify
  songs you saved stay in your library and play
  [from YouTube Music](spotify-playback.md#in-mixmusic-from-youtube-music).
- **YouTube Music off.** MixMusic asks YouTube Music nothing as your
  account, and keeps your sign-in for later. Songs still play from
  YouTube, which finds the audio of every song, Spotify's too.

With both off, MixMusic plays [the music on your computer](local-music.md).
The first time MixMusic starts, a page asks which of the two it shows, with
a tickbox for each; an update keeps both on and never asks. In
settings.json, the switches are `spotifyOn` and `youtubeMusicOn`.

## YouTube Music

Settings › Accounts › YouTube Music offers four ways to sign in. The
first is the simplest; the others are for when it can't open, or Google
refuses it. A phone, a tablet or an Android TV signs in in
[the sign-in window](#the-sign-in-window) too, or
[from MixMusic on your computer](#on-a-phone-or-a-tablet). Signed in, **add account** offers them again, to
sign in with another Google account beside the first:
[Several Google accounts and brand channels](#several-google-accounts-and-brand-channels)
tells how.

![Settings › Accounts › YouTube Music, signed out: the sign in to youtube music button and a note on Google's own page, Import from a browser with Firefox chosen, Profile, "The browser's own", and the Import button, then Paste a cookie header, with its box and the sign in with it button](shots/accounts-youtube.webp)

### The sign-in window

Choose **sign in to youtube music**. On a computer, a window of MixMusic
opens on Google's own sign-in page; on a phone, a tablet or a TV, the page
opens inside MixMusic. Either way, sign in there as you would in a
browser. What you type goes to Google only, so MixMusic never sees your
password, and it keeps the session encrypted on your computer, or your
phone. It closes once you're in. A phone, a tablet or a TV keeps no other
copy: once MixMusic keeps its own, the window forgets Google's session.

The window needs the system's web view: WebView2 on Windows, which Windows
11 includes, WebKitGTK 6.0 on Linux, Android's WebView, and WebKit on an
iPhone or iPad. Google sometimes refuses it with "This browser or app may
not be secure". That's Google's decision: try again later or from another
network, or use one of the ways below.

### Sign in with your browser

**Sign in with your browser** lists the browsers MixMusic finds on your
computer: Firefox and Zen. Choose one, then **sign in with** it:

1. The browser opens with a new, empty profile of its own, made for this
   sign-in alone, at YouTube Music's sign-in. Your own profiles, with
   their tabs, bookmarks and sign-ins, stay as they are: MixMusic neither
   opens nor reads them.
2. Sign in there, as in any browser. Google knows the browser, so it
   doesn't refuse it as it may refuse the window.
3. Once YouTube Music is signed in, MixMusic takes the session from the new
   profile, keeps YouTube's cookies alone, encrypted on your computer, as
   the window does, closes the browser and deletes the profile.

Closing the browser, or **cancel** beside the button, ends the sign-in, as
do 10 minutes without one; the profile is deleted then too. On macOS,
Firefox and Zen go on running once you close their last window: quit them
to end it.

Chrome, Edge and the other browsers made from Chromium aren't offered.
One that another program opens tells the pages so, and Google then refuses
the sign-in with "This browser or app may not be secure". To sign in with
one of them, use **Import from a browser**, below.

- **Where MixMusic looks.** On Windows, where each browser installs, and
  the browsers Windows knows from the registry; on macOS, in Applications
  and the Applications folder of your home; on Linux, the browsers'
  commands, as `firefox` or `zen-browser`, and the folders their packages
  install to. Snaps work, as Ubuntu's Firefox is.
  Browsers installed from Flathub, and MixMusic's own Flatpak, which sees
  none of your programs, aren't offered: use one of the ways below there.
- **How it reads the session.** Firefox and Zen keep the cookies in the
  profile's own cookie store, which MixMusic reads. Nothing listens on the
  network.
- If MixMusic quits while you sign in, it closes the browser, and deletes
  what's left of the profile at its next start.

### Import from a browser

If you're signed in to music.youtube.com in a browser, MixMusic can take
that session:

1. Sign in to music.youtube.com in the browser, if you aren't.
2. **Close the browser.** While it runs, it may hold its cookies, or not
   have saved a new sign-in yet.
3. In Settings › Accounts › YouTube Music, choose the browser under
   **Import from a browser**. For a profile other than the browser's own,
   type its name or its folder under **Profile**.
4. Choose **import**.

MixMusic reads the browser's cookies with its yt-dlp, keeps YouTube's
alone, encrypted on your computer, and deletes the rest at once.

| System | Browsers |
|---|---|
| Windows | Firefox, Chrome, Chromium, Edge, Brave, Opera, Vivaldi, Helium, Zen |
| macOS | the same, and Safari |
| Linux | the same as Windows, and Firefox, Chrome, Chromium, Edge and Brave installed from Flathub |

- **Chrome on Windows.** Recent versions of Chrome on Windows seal their
  cookies against other programs, so MixMusic can't read them. Import from
  Firefox there, or paste a cookie header.
- **Safari** on macOS needs Full Disk Access for MixMusic, in System
  Settings › Privacy & Security, for its cookies to be read.
- **Zen and Helium** are read from their profile folders. When MixMusic
  doesn't find them, give the folder of a profile under Profile.
- **Flatpak browsers on Linux.** A browser installed from Flathub keeps its
  profiles in `~/.var/app`, so it shows in the list apart from the same
  browser installed otherwise, as "Chrome (Flatpak)", once its folder is
  there. MixMusic's own Flatpak may read those folders, read-only, and
  imports only from them, as its sandbox sees no other folder of yours.

### Paste a cookie header

Where neither of the ways above works, paste the session yourself:

1. In a browser tab signed in to music.youtube.com, open the developer
   tools and their Network panel.
2. Reload the page, choose a request to music.youtube.com, and copy its
   **Cookie** request header. The text of a `cookies.txt` file works too.
3. Paste it under **Paste a cookie header** in Settings › Accounts ›
   YouTube Music, and choose **sign in with it**.

A cookie header is as good as your password: paste it there and nowhere
else. YouTube may end a session that goes on being used in the browser;
one copied from a private window that you then close lasts longest.

### On a phone or a tablet

A phone or a tablet can't read a browser's session, nor copy a cookie
header to paste: its browser has no developer tools. So, after
[the sign-in window](#the-sign-in-window), it offers a way of its own for
when Google refuses that: the sign-in of MixMusic on your computer, once
the two are paired by
[remote control](remote-control.md#from-a-phone-or-a-tablet):

1. Sign in to YouTube Music on the computer, any way above, and turn
   remote control on there.
2. Pair the phone with the computer, under **More › Remote control**.
3. On the phone, in Settings › Accounts › YouTube Music, choose **Sign in
   from** the computer.
4. The computer asks whether the phone may have its sign-in: **Allow** it
   there. It waits two minutes for you.

The computer hands the phone the cookies of its YouTube Music session,
encrypted, to the phone paired alone, and the phone keeps them as it keeps
its own, as the same Google account. The two share the session from then
on: signing out on either signs that one out alone, but signing out of
Google, or YouTube ending the session, ends it on both.

### Several Google accounts and brand channels

MixMusic keeps as many YouTube Music sessions as you sign in with. **Add
account**, beside **Signed in as** in Settings › Accounts › YouTube Music,
offers the four ways to sign in again, with **cancel** to close them: the
session you sign in with joins the others, and MixMusic uses it at once.
The sign-in window starts signed out of Google then, as Google would
otherwise send it straight back as the account you have. Signing in again
to an account MixMusic has already, in any session, takes the place of
the session that used it.

Each session is kept as the first one is: its cookies, the account and
the brand channel it uses, and their name and email, encrypted on your
computer, never in settings.json or a backup. One session can reach more
than one Google account too, when the browser you imported it or pasted
it from was signed in to several.

The **Account and channel** row (or **Channel**, for one account with
brand channels) lists every account of every session, and each brand
channel they manage, grouped by email, with its handle and, for several
accounts, its email. Choosing one switches to it at once, with no
restart. Until you choose, MixMusic uses the first account of a new
session still signed in. An account signed out of since, as from another
device, isn't listed.

- A brand channel that YouTube lists without the ID MixMusic needs shows in
  the list, but can't be chosen, and says so.
- If YouTube Music still answers as the account itself after you choose a
  brand channel, MixMusic goes back to the one it used before, and tells
  you.

While you're signed in, the picture of the account or channel in use sits
in the top bar, beside the command palette's button. A click opens a menu
of every account and channel, each with its picture, its name, its handle
and, for several accounts, its email, a check on the one in use and
**Add account** last: choose one to switch to it. Those MixMusic can't
switch to show greyed out, saying why. **Switch YouTube Music account**,
in the [command palette](settings.md#the-command-palette), opens the same menu.

Each session has its own **sign out** in Settings › Accounts, which
forgets that session alone; MixMusic goes on with the next one. **Sign out
of all**, under them while there are several, signs out of every one, as
[signing out](#signing-out) did with one.

**Play audio as your account** asks as the account and channel you choose
here, with one limit: yt-dlp can be told a brand channel, but not which
Google account of the session to ask as, so it asks as the first. While
you use another Google account, tracks are asked for signed out.

### What signing in adds

| | Signed out | Signed in |
|---|---|---|
| Home | YouTube Music's home, as it shows signed out | your own home feed and recommendations |
| Library | [MixMusic's own](library.md): liked songs, mixes, podcasts, artists, downloads and history | also [Library › YouTube Music](library.md#youtube-music-playlists-albums-and-artists): your liked songs, the songs in your library, playlists, albums and artists there, in full |
| Likes and dislikes | kept in MixMusic | kept in MixMusic, and they reach YouTube Music |
| Albums, playlists, artists | [follow artists](library.md#artists-you-follow) in MixMusic, and see their new releases | save albums and playlists, and follow artists, on YouTube Music, from their pages |
| Playlists | | make playlists on YouTube Music, add tracks of either service to them, take tracks out, and delete the ones you made |
| Podcasts | | the shows you follow are saved on YouTube Music, and episodes [start where you left them](podcasts.md#with-youtube-music) on another device |
| History | | what you play joins your YouTube Music history |

While
[Play audio as your account](playing-music.md#play-audio-as-your-account)
is Off, as it is at first, tracks play the same signed in or out: your
session never goes to [yt-dlp](streams.md#when-yt-dlp-is-needed), which
finds some tracks' audio, so tracks YouTube keeps for signed-in viewers,
signed-in adults or a channel's members don't play either way. The toast
of such a track offers **play as your account**: then, for that track
alone, once, yt-dlp gets your session and asks as you. With **Only when
YouTube asks to sign in**, it gets it for every track YouTube asks to
sign in to play, once the ways that ask signed out found nothing, and
for no other. With **Every track**, it gets it for each track, and asks
as your account first, for YouTube Music Premium's higher bitrate, while
Streaming is on [High](playing-music.md#audio-quality): in Normal, it asks
as the choice before it does. Data saver never asks as your account.
With Every track, a track it can't get that way is found signed out.
When MixMusic sees your account has Premium, it offers Every track once.

### Your YouTube Music history

**Add what you play to your history**, in Settings › Accounts › YouTube
Music and on by default, adds the tracks you play to your history on
YouTube Music, which its home and its radios are made from. A track joins
it once it [played a while](library.md#history-and-recently-played), as it
does on Last.fm, not as soon as it starts. The switch also lets MixMusic
tell YouTube Music how far you got in an episode, as its own player does,
so that YouTube Music on your phone
[goes on from there](podcasts.md#with-youtube-music). Turn it off to keep
what you play in MixMusic.

### The country of its content

**Country**, in Settings › Accounts › YouTube Music, signed in or out,
chooses the country whose charts and Home suggestions YouTube Music
shows. **System**, the first choice and the default, follows your
computer's or your phone's region, as Windows' region setting, macOS's
Region or the locale on Linux name it, when YouTube has content of that
country, and the United States otherwise. Then come the 109 countries of
YouTube's content, by their names in the language MixMusic shows. Home
and Explore load again as you choose one. It's kept as `youtubeCountry`
in settings.json, `""` for System.

- **Explore › Charts** shows that country's charts, as their own menu of
  countries on YouTube Music's website does. A country without charts of
  its own gets the global ones. The same list is over the charts, to
  change the country there.
- **Home** takes part of its suggestions from it, as its trending songs.
- **Explore › New and Moods & genres** stay those of the country you
  connect from: YouTube Music answers them by your network, whatever
  country is asked.
- **Spotify's songs that play from YouTube Music**, and those of an
  imported playlist, are looked for in the country you connect from too,
  as that is where they play. The country chosen here counts for them only
  where you connect from has no YouTube Music.
- MixMusic still asks for YouTube Music's words in English, which it reads
  to tell what a row holds; it shows them in its own language.

### When YouTube ends the session

YouTube ends a session when you sign out of Google everywhere or change
your password. Settings › Accounts then says that YouTube Music refused
the sign-in, and the rows of that session say that YouTube ended it, in
the Account and channel list and the top bar's menu: sign out of that
session, then sign in again. Your other sessions keep working, and you
can switch to one of them meanwhile.

A session you [imported from a browser](#import-from-a-browser) renews
itself: MixMusic remembers the browser and the profile it came from, and
once YouTube ends it, reads that browser again, once, the same way, with
yt-dlp, within 90 seconds and with no click. It keeps what it read only
when YouTube Music answers as the same Google account, by its email, and
goes on with the account and channel the session used. When the browser
can't be read, as an open browser may hold its cookies, or it no longer
holds that account, Settings › Accounts asks you to sign out, then sign
in again, as above. On macOS, reading Chrome or another browser made from
Chromium can bring up a Keychain prompt for your password, so MixMusic
asks first there, in a notice and under the session in Settings ›
Accounts: choose **read again** to read it. Sessions from the sign-in
window, **Sign in with your browser** or a pasted cookie header aren't
read again.

## Spotify

Settings › Accounts › Spotify has a **Sign-in method** switcher with two
ways to connect:

- **Web session (`sp_dc`)**, recommended. Needs no Spotify Developer app,
  Client ID, or Premium subscription, and gives you full catalog search,
  Spotify Home shelves, and all playlists (including those made by Spotify
  or other users). Audio plays automatically from the matching recording
  on YouTube Music.
- **Client ID (Developer API)**, optional: for direct Spotify playback in
  MixMusic (Premium, on Windows and macOS) or on Spotify Connect. Spotify
  lets an app in development mode serve up to five accounts, and only
  while the app's owner has Spotify Premium:

1. Create an app in the Spotify developer dashboard, with the Web API,
   signed in with a Spotify account that has Premium.
2. Add the redirect URI that Settings › Accounts › Spotify shows (its
   **copy** link copies it).
3. In the app's settings, under Users Management, add your name and the
   email of the Spotify account you sign in with.
4. Paste the app's **Client ID** in Settings › Accounts › Spotify, choose
   **sign in to spotify**, and finish in your browser.

![Settings › Accounts › Spotify, signed out: the four steps, with the redirect URI and its copy link, the Client ID box, "32 letters and digits", the sign in to spotify button, and a note on what Spotify's development mode allows](shots/accounts.webp)

[Spotify](spotify.md) walks through all four `sp_dc` sign-in options and
each Developer API step, says what to do when Spotify refuses the sign-in,
and explains how Spotify tracks play.

Signed in, MixMusic searches Spotify beside YouTube Music, and shows your
Spotify library in
[Library › Spotify](library.md#spotify-playlists-albums-and-artists);
likes, saved albums and playlists, followed artists and followed shows
reach Spotify. [Dislikes](playing-music.md#dislikes-and-skipping) stay in
MixMusic, as Spotify takes none.

## Music server

Settings › Accounts › Music server signs in to your own server, between
YouTube Music and Last.fm: Navidrome or another Subsonic server, or
Jellyfin, at the address you give, with your user name and your password,
or an API key of a Subsonic server's. **test** says what fails before
you sign in, and Server quality chooses the files as the server keeps
them, or a smaller transcode. [Your music server](music-server.md) tells
how, and what MixMusic sends it.

## Last.fm

MixMusic scrobbles what you listen to to your Last.fm profile. It comes
with no Last.fm key of its own: Last.fm gives each app a key and a shared
secret, and one shared by everyone would be one rate limit and one ban for
all of them, and, in an open-source app, a secret anyone can read. So you
make an API account of your own, once.

**Making a key needs Last.fm Pro**, Last.fm's paid plan: since 1 December
2026, [Last.fm](https://support.last.fm/t/api-update-pro-will-not-be-required-to-use-scrobbling-methods/121188)
asks for it to create a new API key. A key made during Pro, even one month
of it, keeps scrobbling after Pro ends. Without Pro, and without a key
made earlier, scrobble to [ListenBrainz](#listenbrainz) or
Libre.fm instead: both are free, and both have a section below.

**On Android there is a way without a key**: MixMusic tells the system what
it plays, with the song's title, artists, album and length, as the
notification and the lock screen show. An Android app that scrobbles what
the device plays reads it there, and sends it to Last.fm with a key of its
own, so it needs neither Pro nor the steps below. Use either that app or
MixMusic's own connection, and turn the other off: with both, each play
counts twice. What that app scrobbles is its own choice:

- MixMusic's switches don't reach it, and a
  [private session](#private-session) doesn't hide what plays from it, so
  pause it there too.
- It may scrobble podcasts' episodes and live streams, which MixMusic's
  own connection doesn't, and it reads all of a song's artists as one name.
- It can't scrobble what plays on [Spotify Connect](spotify.md), which
  MixMusic doesn't show in the system's controls.

To connect MixMusic itself:

1. Settings › Accounts › Last.fm has an **Open Last.fm's API page**
   button; it opens
   [last.fm/api/account/create](https://www.last.fm/api/account/create).
   Sign in to Last.fm, and fill in the form. The **application name**,
   such as MixMusic, is the only field you must fill in; the contact
   email, the description and the homepage are optional. Leave **Callback
   URL** empty: it is for websites, and MixMusic doesn't use it.
2. Send the form. Last.fm then shows the **API key** and the **shared
   secret**. You can read them again, at any time, on
   [last.fm/api/accounts](https://www.last.fm/api/accounts).
3. Paste them in the two boxes of Settings › Accounts › Last.fm. Spaces
   around them don't matter, and the whole block Last.fm shows, with its
   "API key" and "Shared secret" lines, pasted in the API key box, fills
   both boxes.
4. Choose **connect to last.fm**, and approve MixMusic on the page that
   opens in your browser.

Each of the two is 32 letters and digits (0 to 9 and a to f). MixMusic
says so when what you pasted isn't, and it asks Last.fm about them before
it opens your browser: when Last.fm doesn't know the key, or the secret
doesn't belong to it, you're told right away, to copy it again, rather
than after a page that can't work. MixMusic keeps both in your system's
credential store.

Settings › Accounts then says **Scrobbling as** your name, with a switch
that pauses scrobbling and starts it again. A track counts once half of it
played, or four minutes, and scrobbles made offline are sent once you're
back online: as soon as MixMusic hears the network again, and after a send
that failed, again after 15 seconds, then twice as long each time, up to
every 5 minutes. While scrobbles wait, a line under **Scrobbling as** says
how many. When Last.fm rejects a batch of scrobbles, MixMusic sends it
again in halves, so that only the one at fault is dropped. Last.fm ignores
a play more than 13 days old, so MixMusic drops those from the waiting
scrobbles instead of sending them, and writes in its log how many it
dropped, and how many plays of a batch Last.fm ignored. Last.fm hears
that a [live stream](playing-music.md#live-streams) plays, but it isn't
scrobbled, and [podcasts' episodes](podcasts.md#not-counted) aren't either.

**Now playing**, under **Scrobbling as**, has a switch, **Show what plays
now on Last.fm**, on at first: Last.fm shows the track you play now on your
profile. Off, MixMusic sends no now-playing update, and the scrobbles go as
before. Since 1 December 2026, a Last.fm account without Pro can still
scrobble, send now playing and sign in; the other calls need Pro. A
[private session](#private-session) sends neither.

**Send likes as loves**, off at first, sends each song you like to Last.fm
as a love, and each you unlike as the love taken back. Since 1 December
2026, Last.fm takes loves only from an API key whose Last.fm account has
[Last.fm Pro](https://support.last.fm/t/api-update-pro-will-not-be-required-to-use-scrobbling-methods/121188);
scrobbles need no Pro. When Last.fm refuses a love so, MixMusic says it
once, sends no more loves till you connect again, and goes on scrobbling.
Your likes stay in MixMusic, and ListenBrainz and Libre.fm take loves for
free.

When Last.fm no longer accepts the connection, Settings › Accounts says so.
Plays you hear meanwhile still count and wait with the earlier ones. Choose
**connect again** and approve MixMusic in your browser: the connection
returns with the API key and secret kept, and every waiting scrobble is
sent. If you approve as another Last.fm user, MixMusic asks whether to send
the waiting scrobbles to that profile or drop them. **Disconnect** forgets
the connection and drops the scrobbles not sent yet, and its question says
how many.

## ListenBrainz

MixMusic scrobbles to [ListenBrainz](https://listenbrainz.org) too, beside
Last.fm or without it, with the user token of your free account, or to a
server of your own that speaks its API:

1. Copy your **user token** from
   [listenbrainz.org/settings](https://listenbrainz.org/settings/), or
   from your own server's settings.
2. Paste it in Settings › Accounts › ListenBrainz, and choose **connect to
   listenbrainz**.

MixMusic checks the token with the server, and shows **Scrobbling as** the
name the server knows you by. A token the server refuses, or on
ListenBrainz itself one that isn't one of its tokens of 36 characters,
says "ListenBrainz doesn't accept this token", and nothing is kept. A good
one goes in your system's credential store, as Last.fm's connection does,
until you disconnect.

**Server** stays empty for ListenBrainz itself
(`https://api.listenbrainz.org`). A ListenBrainz of your own takes its
address, and [Maloja](https://github.com/krateng/maloja) its address
followed by `/apis/listenbrainz`. A server's address must be `https://`,
but on your local network: there, plain `http://` works too, and
MixMusic warns that the token travels to it unencrypted, for anyone on the
network to read.

What counts is what counts on Last.fm: a track over 30 seconds, once half
of it or 4 minutes played, without the parts
[SponsorBlock skips](playing-music.md#skipping-parts-of-videos).
Episodes, files that name no artist and live streams are left out. When a
track starts, ListenBrainz hears that it plays; once it counts, it gets
the listen, with its title, first artist and album, how long it is, that
MixMusic sent and played it, and for YouTube Music and Spotify tracks the
service and the track's page there, with Spotify's address and the
recording's ISRC where they're known. Listens that wait, offline or while
the server doesn't answer, are kept, and go as Last.fm's do: up to 1,000
at a time, one request a second at most, as ListenBrainz asks, and after
the wait it asks for when it has had too many. A line under **Scrobbling
as** says how many wait.

When the server no longer accepts the token, as after you made a new one,
Settings › Accounts asks for a new token. Plays you hear meanwhile still
count and wait with the others; a new token sends them all. If the new
token is another user's, MixMusic asks whether to send the waiting listens
to that account or drop them. **Disconnect** forgets the token and drops
the listens not sent yet, and its question says how many.

ListenBrainz also refuses the listens of an account whose email address
isn't verified, though it accepts its token. MixMusic says so as the first
song plays, and in Settings › Accounts, where it tells how many listens
wait. Verify the address on
[your MetaBrainz profile](https://metabrainz.org/profile), then choose
**try again** there: the listens that wait go out, and no new token is
needed. Starting MixMusic again tries too. An account that MetaBrainz, or a
server of your own, paused is told the same way.

**Send likes as loves**, off at first, sends each song you like to
ListenBrainz as a love, and each you unlike as the love taken back, on the
recording its play was heard as. A song that didn't play since you
connected is looked for in ListenBrainz's metadata, and left out when
nothing matches.

If you also linked Spotify to your account on ListenBrainz's site, it
hears your Spotify plays from Spotify as well: they count twice. Turn one
of the two off.

## Libre.fm

MixMusic scrobbles to [Libre.fm](https://libre.fm) too, beside Last.fm and
ListenBrainz or without them, or to another server that runs GNU FM, the
free software Libre.fm runs. There is no API account to create:

1. In Settings › Accounts › Libre.fm, keep **Server** on **Libre.fm**, or
   choose **Another GNU FM server** and write its **Address**.
2. Choose **connect to libre.fm**, then sign in and approve MixMusic on
   the server's page that opens in your browser. MixMusic never sees your
   password.

Connecting works as Last.fm's does: MixMusic asks the server for a token,
opens its approval page, and asks every 2 seconds whether you approved,
for up to 5 minutes. Libre.fm's pages don't give its API's addresses, so
MixMusic uses those of GNU FM's code: `https://libre.fm/2.0/` for the API
and `https://libre.fm/api/auth/` for the approval page, or `/2.0/` and
`/api/auth/` after another server's address. GNU FM checks only that an
API key is 32 characters long, so MixMusic sends a key of its own. For a
server that wants an API account of yours, turn on **Use your own API
account**, and paste its **API key** and **shared secret**.

A server's address must be `https://`, but on your local network: there,
plain `http://` works too, and MixMusic warns that your password and the
session travel to it unencrypted, for anyone on the network to read. The
server stays with the connection, in your system's credential store:
connecting to another means disconnecting first.

What counts, what's sent and what waits are as for Last.fm: a track over
30 seconds, once half of it or 4 minutes played; the now playing update
when it starts, and scrobbles up to 50 at a time, kept while the server
can't be reached or fails on its side. **Scrobble to Libre.fm** pauses
it, a line under **Scrobbling as** says how many scrobbles wait, and
**Send likes as loves**, off at first, sends each song you like as a love
and each you unlike as the love taken back. When the server no longer
accepts the connection, choose **connect again**, as for Last.fm; if you
approve as another user, MixMusic asks whether to send the waiting
scrobbles to that profile or drop them.

MixMusic was built and tested against a stand-in of GNU FM's published
code. Whether Libre.fm's own server runs that code as it's published
isn't known yet: a sign-in with a real Libre.fm account is still to be
checked.

## Discord on a phone or a tablet

A phone or a tablet shows what plays on your Discord profile (#1151), in
the builds made with Discord's Social SDK: the release's APKs for Android,
and its IPA for iPhone and iPad, from 0.5.15. Its rows are here in
Settings › Accounts, below Libre.fm's, as a phone has no Settings ›
Desktop: **Show what plays on Discord**, on at first as on a computer, the
**Discord application ID** on Android, your **Discord account** on an
iPhone or an iPad, and the same rows of
[what your Discord status shows](desktop.md#what-your-discord-status-shows)
that a computer has, the preview, the activity, the lines, the pictures,
the time and the buttons.

- **Android** shows it through Discord's own Social SDK, by the Discord
  app on the phone, which must be installed and signed in. While the
  status doesn't reach Discord, the switch says why it may not: the
  Discord app isn't installed, signed in or answering, or the application
  ID is wrong. While music plays, MixMusic tries again a few seconds
  later, as Android may only be starting the Discord app, then less
  often, up to a minute apart. It also tries as you come back to it.
  The status goes on with the music when you swipe MixMusic away from
  the recent apps. MixMusic asks for no Discord sign-in of its own, and
  leaves out what the SDK has for voice chat: its Bluetooth permissions
  and its microphone service. The microphone permission stays, for
  Identify a song, which asks for it when first used.
  The release's APKs carry the SDK; a copy built from the source
  carries it only when its builder downloads the SDK with a Discord
  developer account, as [CONTRIBUTING.md](../CONTRIBUTING.md) tells, and
  shows no Discord rows otherwise.
- **iPhone and iPad** show it for a Discord account you link to MixMusic,
  as Discord's SDK asks there, and over Discord's own servers rather than
  the Discord app. Below the switch, **link Discord** opens Discord's page
  of the application, in the Discord app where it's installed, else in a
  sheet of Discord's site, where you approve it once; the row then says
  **Linked as** your account's name, with **unlink**, which asks first,
  then ends the status, forgets the account on the device, and asks
  Discord to revoke MixMusic's access: if Discord can't be reached then,
  remove the application in Discord's Settings › Authorized Apps
  yourself. While the link waits for you on Discord's page, **cancel**
  ends it, as when you came back from the Discord app without deciding.
  Discord's page names more than MixMusic uses, such as managing your
  friends list and the users you blocked: Discord's SDK asks for those
  together with the status, as one permission. Discord may send the SDK
  those lists as it connects, but MixMusic does nothing with them: it only
  sets your status, and reads your account's name for the row.
  The account stays linked with the switch off, which only stops the
  status. Discord's tokens stay in the device's Keychain, on that
  device alone, and MixMusic renews them before they end, about every
  week; once Discord refuses them, as after you remove the application in
  Discord's Settings › Authorized Apps, the row asks you to link again.
  The release's IPA carries the SDK, and its status goes as MixMusic's
  Discord application. A copy built from the source has Discord rows only
  when its builder adds the SDK and a Discord application of their own,
  as [CONTRIBUTING.md](../CONTRIBUTING.md) tells, and its status goes as
  that one. The build holds the application's ID, so there's none to
  paste.
- **A TV** shows none: there's no Discord app for TVs, and the TV's APK
  leaves the SDK out.

A track on the phone shows as on "my device", where a computer's says "my
computer". With **Listening to** left empty, a phone's status says
"Listening to MixMusic" whatever its application, as Discord's SDK would
say "Game", where a computer's shows the application's own name; the
phone's preview, the field and the member list's choice say so. On
Android, the status goes as MixMusic's Discord application, or as one of
your own once you paste its ID; a copy built without MixMusic's asks for
yours, as
[Your own Discord application](desktop.md#your-own-discord-application)
tells. Without the SDK, Discord's own Spotify connection may show the
Spotify tracks a phone plays, which the Spotify app plays for it, as
"Listening to Spotify", if you linked Spotify in Discord's Connections.

## Signing out

Each account has its button in Settings › Accounts, which asks first:

- **YouTube Music: sign out.** MixMusic forgets your session; your library
  stays on YouTube Music. With several sessions, each has its sign out,
  and **sign out of all** forgets every one.
- **Spotify: sign out.** MixMusic forgets your Spotify sign-in.
- **Last.fm: disconnect.** MixMusic forgets the connection; your scrobbles
  stay on Last.fm.
- **ListenBrainz: disconnect.** MixMusic forgets the token; your listens
  stay on ListenBrainz, or on your server.
- **Libre.fm: disconnect.** MixMusic forgets the connection; your
  scrobbles stay on Libre.fm, or on the GNU FM server.
- **Music server: sign out.** MixMusic forgets the sign-in, and the plays
  still to send it; your music stays on the server. A Jellyfin server
  ends the session too.
- **Discord, on an iPhone or an iPad: unlink.** MixMusic forgets the
  account on the device, which ends your status, and asks Discord to
  revoke its access.

Signing out deletes the sign-in from your computer. What MixMusic keeps
itself, your [liked songs, mixes and history](library.md), stays. The YouTube Music
session is a browser session, which can do with your account what YouTube
Music can: treat it like a password, and sign out to delete it.
