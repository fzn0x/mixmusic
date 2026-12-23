# Spotify
<!-- docs: group=start order=30 -->

MixMusic reads your Spotify library, personalized Home shelves, and catalog, and plays Spotify tracks from their recording on YouTube Music, or (with a Developer API sign-in and Premium) itself or on Spotify Connect.

## Sign in

### Web session (`sp_dc`), recommended

Signing in with your Spotify web session (`sp_dc`) requires **no Spotify Developer app, no Client ID, and no Premium subscription**, and bypasses the 2026 Developer Mode restrictions (giving you full search results, personalized Spotify Home shelves, artist top tracks and related artists, and the tracks of playlists made by Spotify or other users). Audio plays automatically from the matching recording on YouTube Music, whichever way Settings › Playback says Spotify tracks play: In MixMusic and On Spotify Connect stay chosen for a later sign-in with a Client ID, as Spotify refuses a web session both. MixMusic says so once, as you sign in or as the first track plays, and Settings › Playback shows it under those choices, in place of Spotify Connect's devices.

A web session uses the web player's private API, which Spotify can change at any time. Signing in and refreshing tokens also depend on two external files hosted outside Spotify (the current TOTP secret on GitHub Gist and the persisted-query hashes on GitHub Pages, listed in [Your data and privacy](data-and-privacy.md#what-each-feature-sends-where)): if Spotify rotates the secret or query hashes and those files do not follow right away, web sessions stop working until they do, or until a MixMusic release bakes in new values.

In [Settings › Accounts](accounts.md#spotify), choose **Web session (`sp_dc`)** under **Sign-in method**, then sign in any of four ways:

1. **Open Spotify sign-in**: opens Spotify's sign-in page inside MixMusic and captures the `sp_dc` session cookie automatically.
2. **Sign in in a browser**: opens Firefox or Zen with a temporary isolated profile so you can sign in cleanly without touching your own browser profiles.
3. **Import from a browser**: imports your existing signed-in `sp_dc` session from an installed browser.
4. **Paste your `sp_dc` cookie**: paste a raw `sp_dc` value, `sp_dc=...`, a `Cookie` header from `open.spotify.com`, or a Netscape `cookies.txt` export.

#### On a phone or a tablet

A phone, a tablet or an Android TV signs in by **Open Spotify sign-in** too: Spotify's page opens inside MixMusic, and MixMusic reads the `sp_dc` cookie from it once you're in. On Android the page is a plain web view of MixMusic's own, as [YouTube Music's sign-in page](accounts.md#the-sign-in-window) is there. MixMusic keeps the session encrypted, then has the page forget its own copy, which the system's web view keeps unencrypted, with Apple's or Facebook's if you continued with one. Signing out forgets it too, whichever way you signed in. A phone has no browser to sign in through or import from, and its browser can't copy the cookie to paste, so the other three ways don't show there.

If Spotify refuses the session the page held, Settings › Accounts says so and the page forgets it: press **Open Spotify sign-in** to try again. If Spotify's page offers to continue with Google and Google refuses it inside an app, sign in with your email or a code Spotify sends instead, or from your computer: a phone can also sign in with the web session of MixMusic on your computer, once the two are paired by [remote control](remote-control.md#from-a-phone-or-a-tablet), as [YouTube Music's sign-in](accounts.md#on-a-phone-or-a-tablet) does:

1. Sign in to Spotify on the computer by **Web session (`sp_dc`)**, any way above, and turn remote control on there. A computer signed in by a Client ID has no web session to give.
2. Pair the phone with the computer, under **More › Remote control**.
3. On the phone, in Settings › Accounts › Spotify, choose **Sign in from** the computer.
4. The computer asks whether the phone may have its Spotify sign-in: **Allow** it there. It waits two minutes for you.

The computer hands the phone its `sp_dc`, encrypted, to the phone paired alone, and the phone signs in with it as with one pasted, as the same Spotify account. If Spotify has ended that session, the phone says so and names the computer: sign in to Spotify again in MixMusic there, then try again. A phone can also sign in by its own Client ID, as [below](#developer-api-optional): its sign-in page opens inside MixMusic.

### Developer API (optional)

If you want to stream Spotify's own audio directly (via the Web Playback SDK or Spotify Connect), choose **Client ID (Developer API)** under **Sign-in method** and sign in with a Spotify Developer app of your own. Spotify lets each app it does not review serve only up to five accounts its owner adds, and only while the owner has Spotify Premium:

1. Open the [Spotify developer dashboard](https://developer.spotify.com/dashboard),
   signed in with a Spotify account that has Premium, and create an app. Any
   name and description do; choose the **Web API**.
2. In the app's settings, add this redirect URI exactly:

   ```
   http://127.0.0.1:47823/callback
   ```

3. In the app's settings, under **Users Management**, add your name and the
   e-mail address of the Spotify account you sign in to MixMusic with, as
   your Spotify account page shows it.
4. Copy the app's **Client ID**.
5. In MixMusic, open [Settings › Accounts](accounts.md#spotify), paste the
   Client ID and choose **sign in to spotify**. Your browser opens Spotify's
   sign-in page; once you agree, it sends you back to MixMusic. On phones,
   tablets and TVs the page opens inside MixMusic, which closes once
   you agree, so you never leave MixMusic.

To let a friend sign in with your app, add their name and Spotify e-mail
address under **Users Management** too.

### When Spotify refuses the sign-in

Spotify can let you sign in and then refuse the app the account's data.
Settings › Accounts says which refusal it was:

- **This Spotify account is not one of the app's users.** Add it under
  **Users Management** in the app's settings, with the e-mail address of the
  account you signed in with. Your browser may be signed in to Spotify with
  another account than the app's: Spotify's sign-in page shows which, and
  **Not you?** changes it.
- **The app's owner has no Spotify Premium.** Subscribe with the account that
  made the app, or make one with an account that has Premium. Spotify can take
  a few hours to notice a new subscription. The developer dashboard says so
  too: the app's page reads "Your application is blocked from accessing the
  Web API since you do not have a Spotify Premium subscription", and the
  **Web API** box can't be ticked when you create an app. A new app of the
  same account doesn't help: Spotify blocks them all. Without Premium,
  MixMusic still searches and plays YouTube Music, with no account at all.
- **Spotify refused (HTTP 403)**, without a word of why: check both of the
  above. Spotify can take a few minutes to let in an account just added.

Then choose **sign in to spotify** again, or **sign out** to stop using
Spotify.

MixMusic never sees your password. It keeps the token Spotify gives it in
your system's [credential store](data-and-privacy.md#sign-ins): the
Keychain on macOS, the Credential Manager on Windows, the Secret Service
(GNOME Keyring, KWallet…) on Linux. On Windows, where the Credential
Manager can't keep it, it is encrypted for your Windows account in
`spotify-token.dpapi`, in MixMusic's
[data folder](data-and-privacy.md#the-data-folder). On Linux without a
Secret Service, it is in a file only your user can read,
`spotify-token.json` in the data folder; once a Secret Service is there, the
token moves into it and the file goes.

## How Spotify tracks play

Settings › Playback chooses:

- **In MixMusic, from Spotify** (the default on Windows and macOS). MixMusic plays the track
  itself, with Spotify's Web Playback SDK, at Spotify's own quality, and no
  Spotify app needs to be open: MixMusic shows among your Spotify devices
  while it plays. It needs Spotify Premium, and Windows or macOS, whose
  webviews play Spotify's protected audio: WebView2 with Widevine, and
  macOS's with FairPlay. WebKitGTK on Linux can't, so Settings › Playback
  greys this way out there
  ([what each system can do](architecture/spotify-here.md)). The
  equalizer and crossfade leave Spotify's audio as it is, as on Spotify
  Connect: use a system-wide equalizer for it, since Spotify
  [notes](https://support.spotify.com/us/article/equalizer/) that its audio
  settings can't change while another device plays it. The
  [visualizer](audio-engine.md#the-visualizer) and the plugins' analyser
  hear it on Windows 10 build 20348 and later, and on macOS 14.2 and
  later once you allow MixMusic to record what other apps play, as macOS
  asks the first time.
  Sign-ins made before MixMusic played Spotify itself do not allow it:
  Settings › Playback asks you to sign in again. When Spotify cannot play
  here, MixMusic plays the track from YouTube Music instead, and says why.
- **On Spotify Connect** (the default on Linux). A Spotify device plays the track: your
  Spotify app on this computer, your phone, a speaker. It needs Spotify
  Premium, and a device with Spotify open. The devices button of the player
  bar chooses which device plays; by default, the active one. When no device
  can play, MixMusic plays the track from YouTube Music instead, and says so.
  On Windows, the visualizer and the plugins' analyser hear the Spotify app
  on this computer, as it plays, never recording it; other devices they
  can't hear, and the visualizer shows nothing then.
- **In MixMusic, from YouTube Music.** MixMusic finds the track's recording
  on YouTube Music and plays it in its own player, with the equalizer,
  crossfade and the visualizer. It works without Premium. When a match is
  wrong, choose **Find another YouTube Music match** in the track's menu.

On Android phones and tablets, and on iPhone and iPad, Spotify tracks play
as on Linux: on Spotify Connect, the default there, or from YouTube Music.
Only Windows and macOS play them in MixMusic from Spotify.

![Settings › Playback › Spotify tracks: In MixMusic, from Spotify, On Spotify Connect and In MixMusic, from YouTube Music, the one chosen, each with a line on what it needs, and a link to sign in to Spotify in accounts](shots/playback.webp)

[How Spotify tracks play](spotify-playback.md), under How it works, tells
what each way does inside.

## Play on an artist

Play on a Spotify artist's page plays all of their songs, not the ten of
Top songs: MixMusic reads every page of their albums and singles, then
the tracks of each release, three at a time. Sound starts with the first
release, and the others join the end of the queue as they are read. A
song on a single and on its album plays once. A release that can't be
read is passed over, and a toast says how many came; when none can, their
top songs play instead. Shuffle plays them shuffled, with the later releases scattered among the songs still to play. An artist's tile and its menu play them too.

## What Spotify allows apps

Apps in Spotify's development mode, as yours is, have limits:

- The app's owner needs Spotify Premium.
- Up to five accounts, added under **Users Management**, can use it.
- A search returns at most ten results of each kind.
- Apps see the tracks of the playlists you own or collaborate on, not of
  playlists others made. A search leaves those out, and one you follow
  opens with a way to play it on Spotify, and, through a plugin that
  reads such playlists, to
  [copy it into a mix](import-export.md#a-playlist-someone-else-made-on-spotify).
- Spotify shows apps nothing of its own playlists, as Today's Top Hits or
  a Daily Mix: one you follow opens with a way to play it on Spotify too.
- Spotify removed the artist top tracks endpoint: MixMusic finds an artist's
  popular tracks with a search instead, at most ten. Play on an artist's page
  reads their releases instead: [Play on an artist](#play-on-an-artist).
- Requests are counted against a quota; when MixMusic hits it, Spotify asks it
  to wait, and MixMusic says so.
