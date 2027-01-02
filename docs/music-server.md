# Your music server
<!-- docs: group=using order=26 -->

MixMusic plays the music of your own server: Navidrome or another Subsonic server, Jellyfin, or Plex. Browse its library, search it, play its tracks in MixMusic's engine, and like them there.

The music you keep on a server of your own, on your network or on the
internet, plays as a service's does: in the same search, the same queue
and the same mixes, with the equalizer, crossfade, speed and the
visualizer of [the audio engine](audio-engine.md). MixMusic talks to the
address you give alone, through the server's own API: the
[Subsonic API](https://www.subsonic.org/pages/api.jsp), version 1.16.1,
with [OpenSubsonic](https://opensubsonic.github.io/docs/)'s additions,
[Jellyfin's](https://api.jellyfin.org/), or
[Plex's](https://developer.plex.tv/pms/), which also signs in through
plex.tv.

## Sign in

Settings › Accounts › Music server, between YouTube Music and Last.fm:

1. **Address:** the server's address, as you open it in a browser. On
   your own network, plain http works, as `http://192.168.1.10:4533`;
   anywhere else, the address must be of https, as
   `https://music.example.com`, since your password would travel
   unencrypted. An address copied from the server's pages, with its
   `/rest` or its `/web/…`, works too.
2. **User name** and **Password or API key:** your account on the server.
   A Subsonic server that offers API keys, as Navidrome does, takes one in
   place of the password: leave the user name empty then.
3. **test** checks the address and the sign-in, without signing in, and
   says what failed: no answer from the address, a wrong user name or
   password, or an address that isn't a Subsonic, Jellyfin or Plex
   server.
   **sign in** checks the same, then signs in.

MixMusic finds which kind of server answers: one of the Subsonic API
first, then Jellyfin. A Plex server's address says to sign in with Plex.
Once you're signed in, the group names the server and your user, with
**sign out**, and Server quality.

### With Plex

**sign in with Plex** signs in to your Plex account by a code, with no
password through MixMusic:

1. MixMusic shows a code. On any device signed in to Plex, as your phone
   or a browser, open [plex.tv/link](https://plex.tv/link) and type it.
   The code runs out within minutes; **Cancel** gives the sign-in up.
2. With no address typed, MixMusic signs in to your account's server. An
   account that reaches several, its own and those shared with it, lists
   them under **Your Plex server** to pick from, then **sign in**.
   MixMusic reaches the server at the first of the addresses Plex lists
   that answers: on your own network before the internet, Plex's relay
   last, and over the internet by https alone. Once that one stops
   answering, as a phone's home address does away from home, MixMusic
   reaches the server at another, and keeps that one.
3. With an address typed, as `http://192.168.1.10:32400`, MixMusic signs
   in to that server, once it's one your account reaches. Plain http
   works on your own network alone, as for the other servers.

A server shared with you may not stream away from home, or only within
the bandwidth its owner allows: a song it refuses says so, in plain
words, and the queue goes on.

## Your server's library

Library gets a **Music server** pivot once you're signed in:

- **shuffle all** plays 200 songs of the whole server, picked at random
  by the server.
- **Playlists:** every playlist you may play, yours and those others made
  public.
- **Albums** and **Artists:** all of the server's, read a page at a time,
  up to 20,000 albums. An artist's page lists their albums, and its Play
  plays them all, album after album.
- **Recently added**, **Recently played**, **Most played** and **Albums at
  random:** the albums the server lists so; Jellyfin's and Plex's are the
  first and the last.
- **Starred on** your server: the songs you starred, here or in another
  app. A like in MixMusic stars a song on the server, and taking the like
  back takes the star back; Jellyfin calls them favourites. Plex has no
  star: a like rates the song 5 stars there, taking it back takes the
  rating away, and the songs rated 4 stars or more show as starred.

A playlist is read whole as it opens, up to 20,000 tracks, as every
playlist is. When the server doesn't answer, the pivot says "Can't reach
your music server", with Try again.

## Search

With All music chosen, search shows what your server finds, its songs,
albums and artists, in a section of their own, Music server, as the music
on this computer has its own.

## Playing

The server's tracks play in MixMusic's engine, and go in your mixes, your
liked songs and the queue as any track does. MixMusic asks the server for
the file as it keeps it, when it's of a kind
[MixMusic plays](local-music.md#what-plays): MP3, FLAC, WAV, AAC in MP4,
Opus and Vorbis; seeking reads the file where you seek, as the server
answers byte ranges. A file of another kind, as WMA, or Apple Lossless,
plays as a transcode the server makes.

**Server quality**, in the Music server group, chooses what streams:

- **Original**, the default: each file as the server keeps it.
- **320**, **192** or **128 kbit/s:** a transcode the server makes, to
  MP3 at 320 kbit/s and to Opus below, of at most that bitrate; Plex
  makes MP3 at each. A file
  that is smaller already, as an MP3 of 192 kbit/s at 320, plays as it
  is. A transcode comes as the server makes it: it plays once it came
  whole, and seeks within it then.

**Server quality on mobile data**, on a phone or a tablet, or **on a
metered connection** on a computer, chooses a transcode for such a
connection, as a phone's hotspot: 320, 192 or 128 kbit/s, or **Same as
Server quality**, as at first. MixMusic changes from one to the other as
the connection does, from the next track. With one chosen, a track the
offline cache keeps plays from there meanwhile, at any quality.

A track whose audio came whole, as it does
while it plays, joins the [offline cache](library.md#the-offline-cache),
and plays from it from then on, without the server, at the quality it
played at. Track info names
the server, and tells whether the file streams as the server keeps it or
a transcode, with its format, bitrate and sample rate.

Your server's tracks start no radio, and Autoplay adds none after them:
they go to no service, as the music on this computer doesn't. They don't
[download](library.md#downloads) either: the offline cache keeps them.
They [cast](casting.md#what-plays-on-the-device) to your speakers and TVs,
through MixMusic: your server's address and your sign-in stay with it.
[Listen with friends](listen-with-friends.md) doesn't play them yet.

## Plays

What starts playing is sent to the server as now playing, and a play that
counts as Last.fm counts one, half the track or four minutes, is sent
once it counts, with the time it started, with or without Last.fm: the
server keeps its play counts and recently played. Plex marks the song
played, without its time. Plays made while the
server is out of reach wait, as scrobbles do, and go with their times
once it answers. Settings › Accounts says how many wait.

## When the server doesn't answer

A track of your server that can't play because the server doesn't
answer passes over to the next track of the queue that plays, at once:
another service's, or one of the server's the offline cache holds. One
notice says "Can't reach your music server". While the network is gone,
the queue plays what the cache holds, as it does for every service.

## What MixMusic sends, and keeps

- **To your server alone:** your sign-in, what you search and open, the
  stars of what you like, what you play, and the requests of the audio
  and the covers. Nothing of it goes elsewhere.
- **A Subsonic server** is signed in to with a salted token, the MD5 of
  your password and a new salt, for each request; the password itself
  goes, hex-encoded, only to a server that refuses tokens, as one that
  checks passwords with LDAP. An API key goes in place of both.
- **Jellyfin** takes your user name and password once, and gives a
  token, which goes with each request in a header, never in an address;
  MixMusic keeps the token, not the password. Signing out ends the
  session on the server.
- **Plex:** the code's sign-in goes to plex.tv, which gives a token of
  your account. MixMusic asks plex.tv with it for the servers your
  account reaches and their addresses, and keeps the token plex.tv lists
  for the server, not the account's: for a server you own it may be the
  same one. Once none of the addresses it keeps answers, MixMusic asks
  plex.tv again, with that token, for the addresses of a server you own.
  The addresses are kept in `plex-addresses.json` of MixMusic's data
  folder, which signing out deletes. The token goes with each request in a header, never in an address,
  and never to another host a server's answer sends a request on to.
  Through Plex's relay, the last address MixMusic tries, your requests
  pass through Plex's servers.
  plex.tv lists this copy of MixMusic in your account's Authorized
  Devices, by an ID it made up, and gets nothing else: what you search,
  open and play goes to your server alone. Signing out forgets the token;
  remove MixMusic from Authorized Devices to take it back on plex.tv
  too.
- **The sign-in,** the server's address and kind, your user name, and the
  password, API key or token, are kept in your system's
  [credential store](data-and-privacy.md#sign-ins), never in
  `settings.json` or the log. The addresses of covers and streams that
  MixMusic keeps with the tracks carry no part of it.
- **Discord** shows no cover of your server's tracks: its address would
  tell where your server is.

Sign out in Settings › Accounts › Music server: MixMusic forgets the
sign-in and the plays waiting. Your mixes and liked songs keep the
server's tracks, which play again once you sign in to the same server.
