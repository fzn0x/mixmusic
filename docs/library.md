# Your library
<!-- docs: group=using order=20 -->

MixMusic keeps your liked songs, mixes, downloads, history and stats for Spotify and YouTube Music tracks together, beside each service's own library.

What MixMusic keeps itself, as your liked and disliked songs, your mixes, the artists you follow without an account and your history, is in `library.json` in your [data folder](data-and-privacy.md#the-data-folder), and works with no account. What you keep on a service, as its playlists and saved albums, shows once you [sign in](accounts.md) to it, and the changes you make in MixMusic reach it.

## The Library page

Library, in the sidebar or with Alt+2 (⌥2 on macOS), has these pivots, each with how many it holds:

- **Liked:** the songs you liked, of every service.
- **Mixes:** the playlists you make in MixMusic.
- **Tags:** your mixes, playlists and albums [by their tags](#tags), together, once you made a tag.
- **Podcasts:** the episodes you're listening to and the shows you follow: see [Podcasts](podcasts.md#following-shows).
- **Artists:** the new releases of the artists you follow, and the artists themselves: see [Artists you follow](#artists-you-follow).
- **Downloads:** what plays without the network.
- **On this computer:** the music files of the folders you add, which play from your computer: see [Music on this computer](local-music.md).
- **History:** what you played.
- **Disliked:** the songs you disliked, once there are any.
- **Spotify** and **YouTube Music:** your library on each service you signed in to.
- **Music server:** the library of [your own server](music-server.md#your-servers-library), once you signed in to one.

**Edit tabs**, the pencil at the end of the pivots, lists them to put in your own order: drag one onto another, or press <kbd>Alt</kbd> <kbd>↑</kbd> and <kbd>Alt</kbd> <kbd>↓</kbd> (<kbd>⌥</kbd> on macOS) on it. Its × hides a pivot you don't use, which waits under Hidden with Show; a hidden pivot still opens from a link or a command that leads to it, as Liked songs does from the sidebar. Reset puts them back as they come. `settings.json` keeps them as `libraryTabs`. Pivots that don't apply stay out, as they do anyway: Spotify, YouTube Music and Music server while you're signed out, Disliked while it's empty.

## Liked songs

Like a track with the heart in the player bar, on the now playing page, in the [mini player](desktop.md#the-mini-player) or on its row, with Add to liked songs in its menu, or with Ctrl+L (⌘L on macOS) for the track playing. The heart again, or Remove from liked songs, takes it back.

- **One list for both services.** Library › Liked, Liked songs in the sidebar, Home's Liked songs tile and Alt+3 open it.
- **Signed in, a like reaches the service too:** a Spotify track is saved to your Spotify library, a YouTube Music track is liked on YouTube Music, and a track of [your music server](music-server.md) is starred there.
- **Liking a song you disliked** takes the dislike back.
- **The list** has Play, Shuffle and Download, a box that searches it and a Sort menu: the list's own order, Title, Artist, Length or Plays, which counts your own plays, or the plays the list shows where YouTube Music tells them, as in all an artist's songs. What you search shows how many tracks of the list match.
- **Plays** puts the songs you played most in MixMusic first, as the [stats](#stats) count them, every play; songs played as often, and those not played, keep the list's order. The list follows the plays as they're counted.

The songs you liked on a service before, or in its own app, are in that service's pivot of the library: Liked on Spotify, in pages that Load more adds to, and Liked on YouTube Music.

## Disliked songs

Library › Disliked lists the songs you disliked, newest first, with the same search and Sort. Remove the dislike, in a song's menu, or its thumbs-down, takes one back. [Playing music](playing-music.md#dislikes-and-skipping) tells what a dislike does to the queue and to radios.

## Mixes

A mix is a playlist of MixMusic's own, which holds tracks of every service.

![Library › Mixes: the New mix tile, "Tracks of every service, together", then three mixes, Anisong night, Focus, no words and Weekend, each with its cover and how many tracks it holds, and the same mixes under Your mixes in the sidebar](shots/mixes.webp)

- **Make one** with the New mix tile in Library › Mixes, the + beside Your mixes in the sidebar, Add to mix › New mix… in a track's menu, or Save as a new mix in the More menu of an album or a playlist, which copies its tracks.
- **Add tracks** with Add to mix in a track's menu, then the mix's name. A track the mix holds already stays out, and the toast says Already in, with Add anyway, which adds it a second time.
- **Save the queue** as a mix, or into one of yours, with Save in Up next's head, or the command palette's Save the queue as a mix: [Saving the queue](playing-music.md#saving-the-queue) tells how, and what goes in. After a restart the queue holds 500 tracks at most, and so does a save of it.
- **Copy a service's playlist** with Copy into a mix you can extend, in the playlist's More menu: the mix keeps its tracks, and any track can join them. A long playlist is read whole first, which can take a while.
- **Import a playlist** from a CSV, M3U or JSON file, from text, or from your data from Spotify or Google, with the Import a playlist tile beside New mix: see [Import and export playlists](import-export.md), which tells how to export a list too.
- **Share a mix** with Share › As a YouTube Music playlist…, in its More menu, signed in to YouTube Music: it becomes a playlist there that anyone with its link can open, as [Collaborating on playlists](#collaborating-on-playlists) tells, and that keeps in step with the mix unless you clear Keep it in step, as [Mixes kept in step](#mixes-kept-in-step-with-youtube-music) tells.
- **A mix's page** has Play, Shuffle and Download, the search and Sort of its tracks, and in its More menu Rename and Delete. Deleting asks first; the tracks stay where they came from. Remove from this mix, in a track's menu there, takes it out.
- **Put a mix in order** by dragging a track onto another, which it takes the place of: a line shows where it goes. From the keyboard, <kbd>Tab</kbd> to the list and go to a track with <kbd>↑</kbd> and <kbd>↓</kbd>, then <kbd>Alt</kbd> <kbd>↑</kbd> and <kbd>Alt</kbd> <kbd>↓</kbd> (<kbd>⌥</kbd> <kbd>↑</kbd> and <kbd>⌥</kbd> <kbd>↓</kbd> on macOS) move it a place up or down, and the focus goes with it. A track's menu has Move up, Move down and Move to the top, under More on a phone, a tablet or a TV. The mix keeps its new order at once. While its tracks show sorted or searched, they don't move: choose the mix's own order in Sort and clear the search first.

Your mixes show in the sidebar under Your mixes, with how many tracks each holds, [in folders](#folders) if you group them, and on Home's Your mixes tile and shelf.

### Mixes kept in step with YouTube Music

A mix can keep a playlist on YouTube Music in step with it: the playlist you play on your phone, or that friends add to, follows the mix's edits, and the edits made there come back to the mix.

- **Link it** with Keep it in step, the check box under the name that Share › As a YouTube Music playlist… and Save as a YouTube Music playlist ask for, ticked at first, or with **Keep in step with YouTube Music**, in the More menu of a mix that isn't linked, while you're signed in to YouTube Music, which makes a private playlist of the mix. The toast counts up while the Spotify tracks are looked for on YouTube Music, then says how many went in, and why the others stayed out: files on this computer, or songs with no recording found there.
- **Its page** says linked to YouTube Music under its name, with how many of its tracks stay out of the playlist. Its More menu has **Open on YouTube Music**, and **Stop keeping in step**, which unlinks it and leaves the playlist as it is.
- **Your edits go there** about 5 seconds after the last of them: adding tracks, Add anyway too, Remove from this mix, moving a track and Rename. MixMusic reads the playlist, then adds, takes out and moves tracks until they match the mix, and renames the playlist when you renamed the mix. A track the mix holds twice goes in twice. Edits made offline, signed out or before you quit go at the next start or edit.
- **Songs added there stay.** MixMusic keeps the songs it last sent, in `library.json`, and takes out of the playlist only those the mix no longer holds: songs you or collaborators added on YouTube Music stay.
- **Edits made there come back** when the mix's page opens or is refreshed: songs added to the playlist, in YouTube Music's apps or by collaborators, join the mix where they are in the playlist, and songs it sent that are gone from the playlist leave it. A song you added to the mix that isn't sent yet stays, and is sent. An empty or failed answer takes nothing out, and for a minute after MixMusic sent edits, it doesn't bring any back, as YouTube Music may not show them yet. Sending and bringing back never run at once for one mix.
- **Delete** on a linked mix asks too, with a check box, off at first, whether to delete its playlist on YouTube Music.
- **When it fails,** as when YouTube Music refuses an edit or your sign-in ended, the toast says so, once, and the mix stays linked: its edits wait, and go once they can. Signed in to another account or [brand channel](accounts.md#several-google-accounts-and-brand-channels) than the playlist's, MixMusic sends nothing, and says so. A playlist deleted on YouTube Music unlinks the mix, and the toast says that too.

MixMusic reads and changes the playlist through YouTube Music's own website, as its other playlist edits do: YouTube doesn't document these calls. They need you signed in, and send the playlist's ID and name, and the tracks' video IDs and order; the edits go 50 to a request, as a save of the queue's do.

### The order of your mixes

Your mixes keep the order you put them in. A new mix goes first, and changing one doesn't move it: a rename, a new cover, adding, removing or moving its tracks only make it the latest in Recently changed. Updating from a version before 0.5.12, they start in the order they had, the last changed first, so nothing moves.

- **Move a mix** by dragging it onto another, in Library › Mixes or in the sidebar's Your mixes: it takes that one's place. From the keyboard, <kbd>Tab</kbd> to it, then <kbd>Alt</kbd> with the arrows (<kbd>⌥</kbd> on macOS) moves it a place, and the focus goes with it. A move works while the mixes show in Your order, searched or not: a move made while you search keeps the place of every mix the search hides.
- **Sort** them above Library › Mixes: Your order, Recently changed, Recently added, Title or Track count. The button beside it turns the last four the other way, as Newest first and Oldest first, or A to Z and Z to A. `settings.json` keeps the choice as `mixesSort` and `mixesDescending`.
- **That order holds** wherever mixes are listed: the sidebar, Add to mix, Home's Your mixes shelf, Edit home's One of your mixes, the assistants, and `api.library.mixes()` for [plugins](plugins.md).
- **Search** them with the box above Library › Mixes, or the one above the sidebar's Your mixes: it keeps the mixes whose names hold every word you type, regardless of case and accents. <kbd>Esc</kbd> clears it.

### Pin to top

**Pin to top**, in the menu of a mix, of a playlist of Spotify or YouTube Music in your library (yours, saved or one you collaborate on), of an album you saved and of an artist you follow, or in the More menu of its page, puts it first in every list it's in, in any sort: in the Library, in the sidebar and in Add to mix, with a pin by its name. **Unpin**, in the same menus, puts it back in its place.

- **In the sidebar,** the playlists, albums and artists you pin show under Liked songs and Downloads, before your mixes, and open their pages. Pins move among themselves by drag, or with <kbd>Alt</kbd> and the arrows, in any sort.
- **Liked songs and Downloads** drag anywhere among the pins and the mixes of the sidebar too. **Hide from the sidebar**, in their menu, takes them out of it; the menu of the Your mixes title shows them again. `settings.json` keeps where they are as `sidebarPlaces`.
- **As many as you like:** pins have no cap, and keep their order.

### Hide from library

**Hide from library**, in the menu of a playlist or a saved album in Library › Spotify or Library › YouTube Music, takes it out of MixMusic's library, and changes nothing on the service: unlike Remove from library on a saved YouTube Music playlist, which takes it out of your library on YouTube Music. **Hidden**, at the foot of the page, lists what you hid, with **Show again**.

MixMusic keeps your pins and what you hid in `library.json` in your [data folder](data-and-privacy.md#the-data-folder), by ID. One of a service goes only once that service listed your whole library without it, under the account or [brand channel](accounts.md#several-google-accounts-and-brand-channels) you pinned or hid it under: never while the list loads, fails, comes in part or you're signed out, nor while another brand channel is chosen. An artist you follow in MixMusic keeps their pin while you do. Deleting a mix takes its pin with it.

### Folders

Group your mixes, and the playlists of Spotify and YouTube Music in your library, in folders of the sidebar's Your mixes, one level deep: by mood, by person or by season. The folders show after Liked songs, Downloads and the pins in no folder, and before the mixes in none.

- **Put one in a folder** with **Move to folder** in its menu: on its tile, in the More menu of its page, or with a right click on it in the sidebar. It lists every folder, then **New folder…**, which asks for a name. Or drag it in the sidebar onto a folder's header. A mix or a playlist is in one folder at most.
- **Take it out** with **Remove from folder**, in the same menus, or drag it onto an entry of the sidebar outside the folders. A folder with nothing left goes away.
- **Names** hold up to 64 characters. The spaces around a name go, and each run of spaces in it becomes one. Names that differ only in case or spacing are one folder: a new folder of a name taken is that folder, and a rename to it makes the two one.
- **The header** shows the folder's name and how many playlists it holds. A click on it, or <kbd>Enter</kbd>, closes the folder or opens it again; `settings.json` keeps the folders you closed as `collapsedFolders`. A closed folder opens by itself while the sidebar's search finds what it holds, and once the page open is one of its playlists.
- **Their order:** folders show by name until you drag one onto another, or press <kbd>Alt</kbd> <kbd>↑</kbd> or <kbd>Alt</kbd> <kbd>↓</kbd> (<kbd>⌥</kbd> on macOS) on a header; then they keep your order, and a new folder goes first. In a folder, the pinned playlists come first, then the others in the order they came in, which you change the same way.
- **The header's menu** has **Play folder**, which plays all its playlists one after another, each track once: a playlist that doesn't load is left out, and a toast names it. **Rename folder…** names it anew, and **Ungroup folder** takes the folder away and keeps its playlists.
- **The sidebar's search** finds a folder by its name, and shows all it holds, and by the names of its playlists, and shows those.

MixMusic keeps your folders in `library.json`, by the playlists' IDs, and they never reach a service. Spotify's Web API neither gives apps playlist folders nor makes them ([Spotify's playlists guide](https://developer.spotify.com/documentation/web-api/concepts/playlists)), so folders made in Spotify's app don't show. A playlist of a service keeps its folder as it keeps its pin: until that service listed your whole library without it. Hiding a playlist, or deleting a mix, takes it out of its folder.

### Tags

Tag your mixes, the playlists and saved albums of Spotify and YouTube Music in your library, and the albums [on this computer](local-music.md), to find them by tag together: every "workout" playlist of both services and your mixes, or the albums of one mood from everywhere. An item takes as many tags as you like, and an album's tags hold for all the versions its tile groups.

- **Tags…**, in the menu of its tile or in the More menu of its page, lists your tags with a check box each: a check puts the tag on, and clearing it takes the tag off, at once. The field under them names a new tag, which <kbd>Enter</kbd> or **Add tag** makes and puts on.
- **Manage tags** lists your tags. Drag one onto another, or press <kbd>Alt</kbd> <kbd>↑</kbd> or <kbd>Alt</kbd> <kbd>↓</kbd> (<kbd>⌥</kbd> on macOS) on it, to put them in the order the chips show them. Choose a tag to rename it, which takes effect on <kbd>Enter</kbd>, Back or Done, to give it another colour, or to delete it, which asks first and takes it off all it's on: the items stay. **Choose items…** lists every playlist and album with a check box, and a search, to tag many at once.
- **Colours:** 25, made to read on every theme, light and dark: each shows a little lighter on a dark theme and a little darker on a light one. A new tag takes a colour no tag has yet.
- **Names** hold up to 64 characters. The spaces around a name go, and each run of spaces in it becomes one. Names that differ only in case or spacing are one tag: a new tag of a name taken is that tag, and a rename to it makes the two one. You can have up to 200 tags.
- **The row of chips**, above Library › Mixes and in Library › Tags once a tag exists: **All**, each tag in your order, and **Manage tags**. Choose one tag or several: **Match any**, the default, shows what has any of them, and **Match all** only what has every one. `settings.json` keeps the choice as `tagFilter` and `tagsMatchAll`, by the tags' IDs; a tag you delete leaves the choice at once.
- **Library › Tags** shows your mixes, both services' playlists and albums, and the albums on this computer, together in one grid: those with the tags chosen, or, with All, all that has a tag, the pinned ones first.
- **Show tag filters**, in Settings › Appearance › Colour and type, on at first, hides the row above Library › Mixes when you turn it off, and the mixes all show; the choice waits for it to come back (`tagFilters`). Library › Tags keeps its row.

MixMusic keeps your tags in `library.json`, by the items' IDs, and they never reach a service. A playlist or an album of a service keeps its tags as it keeps its pin: until that service listed your whole library without it, under the account or brand channel you tagged it under, never while the list loads, fails, comes in part or you're signed out. Hiding a playlist or an album, or deleting a mix, takes its tags off.

### A mix's cover

A mix shows the cover of its first song that has one, until you choose another.

- **Change cover…**, in the More menu of the mix's page, or in the menu of its tile in Library › Mixes and on Home, opens a dialog: **choose an image…** opens a PNG, JPEG, GIF or WebP file of yours, and the covers of the mix's songs below are a click away.
- **The cover** shows cut to a centred square, on the mix's page and its tiles. MixMusic keeps a copy of it, at most 600 pixels across, in `mix-covers` in your [data folder](data-and-privacy.md#the-data-folder): the file you chose can move or go.
- **A GIF that moves** is kept so too, every frame of it, beside a still of its first frame, which the tiles show. With [Show moving covers](playing-music.md#moving-covers) on, it moves in the head of the mix's page.
- **Use the songs' covers**, in the same dialog, goes back to them. Deleting the mix deletes its cover too.

## Artists you follow

Follow an artist with Follow on their page, with Follow in the page's More menu (⋯), or with Follow in the menu of their tile, a right click on it in the search, on Home or in the library. Following, or Unfollow in those menus, stops.

- **Signed in to the artist's service,** you follow them there: you subscribe on YouTube Music, or follow on Spotify, as in the service's own app.
- **Signed out,** MixMusic keeps them itself, in `library.json`, as it keeps the podcasts you follow, and the toast says "following in MixMusic". Signing in later doesn't follow them on the service: MixMusic never writes to your account on its own. Their page still says Following, and stopping stops in MixMusic, and on the service too where you follow them there.
- **Library › Artists** has their new releases first, then Followed in MixMusic, the artists MixMusic keeps, then Followed on Spotify and Followed on YouTube Music, the artists you follow on each service you signed in to, past those MixMusic keeps. The pivot counts the artists MixMusic keeps.

### New releases

Home shows "New from artists you follow" after your own shelves, and Library › Artists shows it first, once there are any: the albums, singles and EPs of the artists you follow, in MixMusic and on the services you signed in to, newest first. Home's Spotify and YouTube Music pivots keep that service's.

- **New** is out in the last 8 weeks. Spotify tells the day a release came out, which its tile shows, as Nov 1. YouTube Music tells only the year, which its tile shows: a release of this year counts as new all year, and last year's in the first 8 weeks of the new one.
- **Newest first:** a release known by its year alone counts from the first day of its year, so this year's come after those of the last weeks. Of one day, or one year, an artist's newest come first.
- **At most** an artist's four newest show, and 30 in all.
- **Where they come from:** the artist's page on YouTube Music, which lists their latest albums and singles, or Spotify's list of their albums and singles, the 10 newest of each. Neither service gives apps a feed of the new releases of the artists you follow: YouTube Music's New releases are everyone's, and Spotify took its own list from apps in February 2026. Spotify's artists need you signed in to Spotify.
- **How often:** MixMusic asks for an artist's releases at most every 12 hours, and an hour after their service failed, as Home or Library › Artists shows and when you [refresh](settings.md#refresh-a-page) them: up to 30 artists in one go, 3 at a time, those never asked first, and the rest the next time. An artist whose service fails shows what was read before. What it read is kept in `releases.json` in the [cache folder](data-and-privacy.md#the-cache-folder), so that Home shows it at once at the next start, then what's new once it's read.

## YouTube Music playlists, albums and artists

Signed in to YouTube Music, Library › YouTube Music has your Playlists, with a new playlist link, the Playlists you collaborate on, your Albums, the Artists you follow, the Songs in your library, and Liked on YouTube Music. A [brand channel](accounts.md#several-google-accounts-and-brand-channels) of your account, chosen in Settings › Accounts, has a library of its own.

- **Save** an album or a playlist with Save on its page, which then says Saved; pressing it again takes it out of your library. **Follow** an artist with Follow on their page, which subscribes on YouTube Music.
- **Make a playlist** with new playlist in Library › YouTube Music, with Add to YouTube Music playlist › New playlist… in a track's menu, or with Save as a YouTube Music playlist in an album's or a playlist's More menu. Spotify tracks are found on YouTube Music first.
- **Add a track** with Add to YouTube Music playlist in its menu, then one of your playlists, or one you collaborate on, which names who made it, as "Title · Owner": it lists those you can edit. Tracks of either service go in. The item shows for one track at a time, while you're signed in to YouTube Music, and not for a file on this computer. MixMusic reads your playlists once you sign in, before any menu opens, and forgets them when you sign in or out or choose another channel. The list starts with New playlist…. While the first answer is awaited it says "Loading your playlists…", greyed. When YouTube Music didn't answer it says "Couldn't load your playlists", greyed, and asks again at once, so the next time the menu opens it may list them. With none to add to it says "No playlists of yours". A song the playlist holds already YouTube Music doesn't add again: the toast says Already in, with Add anyway, which adds it a second time, as YouTube Music's own Add anyway does. Other refusals say what they are, as a playlist that may be another account's, or a sign-in YouTube Music no longer accepts.
- **All of them show,** however many playlists, albums, artists, songs and podcasts you keep on YouTube Music, up to 1,000 pages of each list, some 24,000 items: MixMusic reads them a page at a time and shows what it has read as the pages come, with "Loading more…" under the list until it ends, so you can browse the first pages of a large library while the rest is read. Add to YouTube Music playlist lists the playlists read so far, with "Loading more…" as its last item. New releases wait for the whole list of the artists you follow. MixMusic tries a page that fails again a few times. YouTube Music doesn't say how long a list is, so a list that still came in part shows what came and says how much, as "Showing the first 1,200 songs", with Try again; so does Add to YouTube Music playlist. A list longer than 1,000 pages says it shows as far as MixMusic reads a list. While Songs in your library is still coming, or came in part, a song's menu asks YouTube Music whether you keep it, so that a song saved long ago offers Remove from library.
- **Take a track out** of a playlist of yours with Remove from this playlist, in its menu on the playlist's page. Of one you collaborate on, YouTube Music lets you take out the tracks you added alone, which have it.
- **Put a playlist of yours in order**, or one you collaborate on, as you do a mix, once its tracks are all read: it changes on YouTube Music too. When YouTube Music refuses a move, a toast says so and the playlist shows as YouTube keeps it.
- **Delete a playlist you made** with Delete from YouTube Music…, in the More menu of its page or of its tile in Library › YouTube Music. It asks first, since the playlist goes from YouTube too and can't come back: to keep its tracks, copy it into a mix first. Mixes copied from it, and the queue, keep their tracks.
- **Rename or describe a playlist you made** with Rename… or Edit details…, in the More menu of its page or of its tile in Library › YouTube Music: the name, and with Edit details… the description too, change on YouTube Music. The page, the sidebar's pin, your folders and tags show the new name at once; if YouTube Music refuses, the toast says why.
- **A playlist you saved** has Remove from library on its tile instead, which takes it out of your library without asking: saving it again undoes it. To keep it on YouTube Music and out of MixMusic's library, [Hide from library](#hide-from-library) instead.
- **Search and sort** your playlists with the box and Sort above them: YouTube Music's order, Title or Track count, each way. They search and sort the Playlists you collaborate on too, and `settings.json` keeps the sort, for Spotify's as well, as `playlistsSort` and `playlistsDescending`.
- **Suggestions:** below the tracks of a playlist of yours, once they're all loaded, Suggestions has five songs YouTube Music suggests adding to it, leaving out those you dislike. Each plays alone from its cover, and Add puts it at the playlist's end at once; Refresh shows five more, and adding the last brings them too. They aren't the playlist's: Play and Shuffle leave them out. While you search the playlist's tracks, they hide.
- **Keep a song without liking it** with Add to library in its menu: it goes to Songs in your library, as YouTube Music's own Save to library does, and stays out of your likes, which shape what YouTube Music recommends. Remove from library in its menu takes it out. Spotify keeps no such songs apart from those you like.

## Spotify playlists, albums and artists

Signed in to Spotify, Library › Spotify has your Playlists, the Playlists you collaborate on, your Albums, the Artists you follow, and Liked on Spotify.

- **Save** an album or a playlist, and **follow** an artist, from their pages, as for YouTube Music: it happens on Spotify.
- **Search and sort** your playlists, and those you collaborate on, as in Library › YouTube Music: Spotify's order, Title or Track count. [Pin](#pin-to-top) and [hide](#hide-from-library) them, and your albums, from their menus.
- **Add a track** of Spotify's with Add to Spotify playlist in its menu, then one of your playlists, or one you collaborate on, which names who made it. Spotify's playlists hold Spotify's tracks alone: to mix in YouTube Music's, copy the playlist into a mix.
- **All of them show,** however many playlists, albums, artists and podcasts you keep on Spotify: MixMusic reads every page of each list, and tries a page that fails again a few times. A list that still came in part shows what came, and says how much, as "Showing 200 of 250 playlists", with Try again; so do Add to Spotify playlist and Add a shelf. Home's Spotify shelves show your first 50 playlists and albums, so that Home doesn't wait.
- **Put a playlist in order** as you do a mix, your own or one you collaborate on, once its tracks are all read: it changes on Spotify too, one move at a time. A playlist that holds what MixMusic doesn't show, as podcast episodes or the local files of Spotify's app, doesn't move. When Spotify refuses a move, a toast says so and the playlist shows as Spotify keeps it.
- **Rename or describe a playlist you made** with Rename… or Edit details…, in the More menu of its page or of its tile in Library › Spotify: the name, and with Edit details… the description too, change on Spotify. Spotify takes this only from the playlist's owner: a playlist you collaborate on or follow doesn't offer it. The page, the sidebar's pin, your folders and tags show the new name at once; if Spotify refuses, the toast says why.
- **Delete a playlist you made** with Delete from Spotify…, in the same menus. It asks first. Spotify's own apps delete a playlist by taking it out of your library, and so does MixMusic: it is gone from Library › Spotify and can't be brought back from MixMusic. To keep its tracks, copy it into a mix first.
- Spotify shows an app in development mode, as your Spotify app is, the tracks of the playlists you own or collaborate on, not of playlists others made: a search leaves those out, and says so above the playlists of its Playlists pivot when Spotify is the service chosen, and one you follow shows what Spotify tells of it, with a way to play it on Spotify. Its tile has no play button, and its menu no Play or Download. Its page shows its name, owner, cover, description and number of tracks, with "open on Spotify" in place of Play, and Save, or Saved, while you're signed in to Spotify. A line under it says why: Spotify shows apps the tracks of the playlists you own or collaborate on only. With a plugin that reads such playlists, **Copy into a mix you can extend**, under that line and in its More menu, [copies it into a mix](import-export.md#a-playlist-someone-else-made-on-spotify); without one, the page says a plugin is needed, with a way to the marketplace's plugins. Spotify's own playlists, as a Daily Mix, and playlists deleted or made private, open the same page, with a line that says Spotify shows apps nothing of them; their name and cover come from Library › Spotify when it lists them, else the title reads "Spotify playlist". Home's Add a shelf leaves such playlists out, and says so in grey. [Spotify](spotify.md#what-spotify-allows-apps) lists the other limits.

## Collaborating on playlists

Others can add to a playlist of yours on YouTube Music or Spotify, from their own apps, once you let them.

- **On YouTube Music,** Invite collaborators, in the More menu of a playlist of yours, turns YouTube Music's collaboration on and copies its invite link: whoever opens it can join the playlist and add to it. Collaborators can't open a private playlist, as the playlists MixMusic makes are at first: MixMusic asks first, then makes it unlisted, which anyone with its link can open, and which shows on none of your pages. Each invite makes a new link. **Stop collaboration**, in the same menu once the playlist has collaborators, or once you invited, turns it off, once you agree: YouTube Music takes the collaborators off the playlist, and its invite links stop working. What they added stays.
- **On Spotify,** Make collaborative, in the More menu of a playlist of yours, makes it collaborative, as Spotify's own apps do, and copies its link, for those who'll add to it. Spotify keeps collaborative playlists off your profile: for a playlist on it, MixMusic asks first. **Stop collaboration**, in the same menu, makes it yours alone again.
- **Playlists others made that you collaborate on** have a shelf of their own in Library › YouTube Music and Library › Spotify, Playlists you collaborate on, with who made each. Their pages say collaborative, Add to YouTube Music playlist or Add to Spotify playlist in a track's menu lists them, and they're put in order as yours are. On YouTube Music, you join one by opening its invite link there, which puts it in your library; MixMusic tells it from a playlist you saved as YouTube Music offers it to add to. Of its tracks, you take out those you added alone.
- **A mix** becomes a playlist on YouTube Music to share it with Share › As a YouTube Music playlist…, in its More menu: name it, and MixMusic makes it, unlisted, with the mix's tracks, Spotify's found on YouTube Music first, copies its link and opens its page, where Invite collaborators lets others add to it. Save as a YouTube Music playlist, in the same menu, makes a private one instead. With Keep it in step ticked, as it is at first, the playlist follows the mix's later edits, and the songs collaborators add there join the mix when you open it: see [Mixes kept in step](#mixes-kept-in-step-with-youtube-music). Cleared, the mix is copied once.
- **When a service refuses,** the toast says why: Spotify, for instance, lets only a playlist's owner make it collaborative, and an app in development mode, as yours is, only the accounts added to it.

## Searching your library

Search's last choice, **Your library**, searches only what you keep, on this computer and without the network, from an index in memory, so no keystroke waits for a service. See [Search](playing-music.md#search) for the page. It holds your liked songs, your mixes and their tracks, the downloads, the songs you saved on a service, the tracks of the playlists and saved albums of Spotify, YouTube Music and your music server that MixMusic has read, the [music on this computer](local-music.md#search), and the artists and shows you follow. The pivots are the same. Every word typed must be in the title, the artists or the album, regardless of case and accents. Each song says where it's kept: Liked, In 3 mixes, Downloaded, On this computer, or the name of a playlist or album. A playlist or an album of a service whose tracks weren't read yet matches by its name only; a line says how many, with **Read them now**, which reads them four at a time. Sort by offers Best match, **Recently added** (the songs by the time you liked or downloaded them in MixMusic, or saved them on Spotify when you signed in with a Client ID, or by the day a music file was first found on this device, the last first; the rest come after, the newest of each list first: songs liked before MixMusic recorded the time, those of YouTube Music, of Spotify signed in by its web session, of a music server's starred songs, and the tracks of playlists and albums; files found before the first scan share its time) and Most played, by your own plays, on the songs and videos. While Your library is chosen, the box's suggestions show its matches first. The index holds about 0.5 KB a track: 22 MB for a library of 50,000 tracks, which the files of your computer don't add to, as their own index searches them.

## Long playlists

MixMusic reads playlists of up to 20,000 tracks, and the songs you liked on YouTube Music as far.

- The first hundred tracks or so show at once on YouTube Music, and the first 50 on Spotify, and the rest load beside them, as "Loading tracks" above the list says, with how many came.
- Play and Shuffle, pressed meanwhile, wait for all of them. The menu's queue items and the download show once they're read.
- A page of the playlist that fails is tried again a few times. Then the playlist says how many of its tracks loaded, with Try again. One past 20,000 tracks says where it was cut.
- Once all of it is read, a muted line under the header says why its count may be above the rows: how many of its items can't play here, of what kind (on Spotify, local files, podcast episodes, and removed or unavailable items), and how many each setting leaves out of a playlist of someone else's, by the setting's name, as Hide explicit content or Hide music videos. The count shown equals the rows plus what the line names.
- A YouTube Music playlist whose header counts more than 100 songs, but that ended with fewer than 90% of them, says "Only 100 of this playlist's 1,527 tracks came from YouTube Music." under the header, with Try again, which loads it again from its first page. A smaller gap stays quiet, since YouTube Music's count may hold videos that are hidden or no longer available.
- A long Spotify playlist goes on loading when Spotify asks MixMusic to wait. The page waits as long as Spotify asks, up to 60 seconds each time, then reads the rest by itself. Meanwhile the line above the list reads "Spotify asked MixMusic to wait" with how many tracks came, as "120 of 450". If you pressed Play or Shuffle, it adds that it plays or shuffles once they're all here. A wait of more than 60 seconds isn't waited out: the read stops, as for any page that fails, with Try again. The read goes on while you open other pages; signing in or out of an account, or choosing another YouTube Music channel, ends the wait and the read.
- Playing a long playlist from its tile, downloading it or copying it into a mix reads all of it first, which can take a while.

## The header that stays

Scrolled down a playlist, an album, an artist or your liked songs, the top bar shows what you're in: its cover, its name, and Play, Shuffle and Download, which fade in as the page's head scrolls away. An artist's has no Download. Its Play and Shuffle play all of the artist's songs, as the page's head does; an artist whose head says Play top songs has no Shuffle. In a narrow window, the name shortens, and Download moves into the bar's menu.

The search and Sort of a playlist's tracks, and of your liked and disliked songs, stay pinned under the top bar while the list scrolls, and what you search or sort there shows from the list's start.

## History and Recently played

A track counts as played once it played for 30 seconds, or half of a shorter one: a track you skip sooner, or that fails to load, doesn't count.

- **Library › History** lists your last 300 plays, the latest first. Clear history forgets every track you played, after asking, and your stats start over. **Remove from history**, in a play's menu, takes that one play out of your history and Stats, at once.
- **A [private session](accounts.md#private-session)**, in Settings › Accounts, keeps what you play out of your history while it's on.
- **Home** shows the track you played last in its Jump back in tile, and the tracks you played lately in its Recently played shelf.
- **YouTube Music's history.** Signed in to YouTube Music, the songs you play also join your history there, so that YouTube Music's home and its radios learn from them. ["Add what you play to your history"](accounts.md#your-youtube-music-history), in Settings › Accounts, turns it off.

## Identified

Library › **Identified** keeps the songs [Identify a song](identify.md)
named, the latest first, under Today, Yesterday, This week, This month
and Earlier, with what each take heard and when. Its search looks through
every field; each row plays and likes the song's closest track, opens its
card, and deletes it; **Clear identified songs** forgets them all, after
asking. The tab shows once a song is kept, while **Keep a history** is on
in Settings › Playback › Identify a song.

## Stats

The Stats page, in the sidebar, shows what you listened to over the **Last 7 days** or the **Last 30 days**, today and the days before it, or **All time**; or over a **Week**, Monday to Sunday, a **Month** or a **Year** of the calendar, in your own time zone. A week, a month or a year shows the current one first; the arrows beside its name step back to earlier ones, as far as the one of your first play, and forward again to the current one. Each shows:

- how many tracks you played and for how long, and how many of them came from Spotify and how many from YouTube Music;
- its totals: the minutes, the plays, and how many different songs, artists and albums, each with its change from the span before, as "+12%", the 7 or 30 days before, or the week, month or year before; a total whose span before had no plays shows none;
- the minutes you listened each day, as a chart, or each month of a year: the pointer on a column, or the arrow keys while the chart has the focus, show its minutes and plays, and a table of them follows it, the newest first. The sentence above and the chart count the same whole days;
- The mix, two rings of each service's share;
- your top artists, as circles, your top 10 tracks, and your top 10 albums. **Show all** under each lists every one the span played, with its plays and minutes;
- the top 5 genres, once some are known: see [Top genres](#top-genres);
- a taste map of the artists you played, under the top artists: see [Taste map](#taste-map);
- your habits: the minutes by hour of the day, with the hour you listen most, by day of the week, and by the decade the albums came out in, once half the plays have an album whose year is known. Each play counts once, at the time it counted.

**Filter by artist**, over the lists, keeps the top tracks, artists and albums to the artists you tick in its menu; All artists lets it go. **Remove from stats**, in the menu of a top track, takes every play of it out of `plays.jsonl` after asking: Stats, Your year and the Plays sort stop counting it, and the history keeps it.

**Save image** saves a card of what Stats shows as a PNG, a square for a chat or a feed, and **Save image for a story** a tall one, with your top 5 artists too: its name and days, minutes, plays and top 5 songs, in your theme's colours, named after it, as "MixMusic March 2027". **Save as mix** makes a mix of its most played songs, of every service, the most played first: the top 50, or every song it played.

### Minutes you heard

The minutes are the time each play's audio really sounded: a song skipped after 31 seconds adds 31 seconds, and a live stream adds the time it played. MixMusic adds the time up as the track plays, in steps of at most 8 seconds, so that a pause, the computer asleep or a stall adds nothing; a seek adds nothing; a crossfade's overlap counts once, for the track faded into; and at another speed the time on the clock counts. It's so on a cast device, through Spotify Connect, and on the computer you moved playback to with remote control, from where it took over. MixMusic writes the time as the track ends, is skipped or replaced, or MixMusic quits.

What counts as a play doesn't change: 30 seconds, or half of a shorter track. Plays counted before MixMusic knew the time keep the track's listed length.

### Top genres

Stats and Your year rank the 5 genres your artists played most, by the genres [MusicBrainz](https://musicbrainz.org) gives each artist: at most 2 an artist, of some 190 genres MixMusic counts, as rock, hip hop or shoegaze. MixMusic looks each artist up once, by name, and takes an artist only when MusicBrainz finds one with confidence; what it finds is kept in `artist-genres.json` in your [cache folder](data-and-privacy.md#the-cache-folder), and an artist MusicBrainz didn't know is asked again after 90 days. The lookups run in the background, one at a time, at most one request a second, never while the network is gone and for a minute after one failed, the most played artists first; the list shows what is known meanwhile, and doesn't show before anything is. No account is needed.

### Taste map

Under the top artists, Stats draws a map of the artists you played in the range or the period it shows, in a past period too. Each artist is a star, up to 60 of them, the most played first: its size follows the square root of its plays against your top artist's, the 24 most played show the cover of their most played track, and the rest are small glowing points. Podcast episodes stay out, as they do of the stats, and so do the "Unknown artist" of untagged files and a "Various Artists" with no artist page. Artists are matched by name, as the top artists are.

Two stars are joined by a line, the brighter the stronger the bond, up to 160 lines. Artists credited on the same track bond most, at each play of it; two plays one after the other bond the first artists of their tracks less, when the second counted within the first track's length and 15 minutes. A star is placed from its name and then pulled toward the artists it is joined to, so the same plays draw the same map.

Stars that bond together form a constellation, which shares a colour: the theme's four tile colours and a shade of each, the biggest constellation taking the first. The **Constellations** list beside the map, under it when the window is narrow, shows up to 8 constellations of two or more artists, each named after its most played artist, with the next 3 names and how many artists it holds. The pointer on a row lights its constellation, a click focuses it, and a second click on the row, or a click on empty space in the map, lets it go.

The names of your 3 top artists always show, and up to 24 names in all, none over another. The pointer on a star, or the arrow keys, show its name, its exact plays and minutes, and the two artists it is most joined with. A click on a star, or Enter, opens the artist's page when the artist has one. With the map in focus, the arrow keys go to the nearest star in their direction and a screen reader reads it out, and Escape lets the focus go. **Show as a list**, under the map, lists every constellation with its artists and plays, as text.

The map shows itself over about a second, or at once when the system asks for less motion. With fewer than 3 artists in the range, Stats asks you to play a few more. It is built beside the window, when Stats first shows a range or a period and again after your plays change, so a long history doesn't slow the page. Your year draws the map of the year after its top lists. All time counts the last 1,000 plays, as the stats do.

### The plays kept

Tracks count as in the history, every play: MixMusic keeps each in `plays.jsonl` in your [data folder](data-and-privacy.md#the-data-folder), with the time it sounded and the year of its album where its source tells it, which grows by about 1 MB a year at 10 plays a day. Of the plays before MixMusic kept them all, the stats count the last 1,000, which the history held. Podcast episodes stay out of the stats, and clearing the history starts them over.

### Your year

Next to Stats' ranges, Your year looks back at one calendar year of your history. It shows for past years that have plays. The current year shows once it has 30 days with plays, or from December whatever its days; until it ends it is the year so far, its sentence starts "So far in" and its chip reads, for example, **2027 so far**. With several years, a row of years above it chooses one. It tells:

- how many tracks you played and the minutes you listened;
- your top five songs, artists and albums;
- the month you listened most, the song the year began with, the song you played most often in one day, and how many new artists you found, which are those you hadn't played before the year, when your plays reach back that far.

It shows the year's [top genres](#top-genres) too, once some are known, and its [taste map](#taste-map). **Save image** saves a card of the year as a PNG, a square for a chat or a feed, and **Save image for a story** a tall one, with your top artists and albums too. Both are in your theme's colours; a card of the year so far says so in its heading and in the file's name, and under its minutes tells the days it covers, from 1 January to today. **Save as mix** makes a mix of the year's most played songs, the top 50 or every one. Your year counts every play of the year, as the stats do; a year before MixMusic kept every play shows what the last 1,000 plays of the history held of it.

## Downloads

Download tracks, albums, playlists, mixes and your liked songs, and they play without the network. They stay until you remove them, apart from the offline cache.

### What you can download

- **Download** in a track's menu downloads it. The download button of an album's, a playlist's or a mix's page, or of your liked songs, downloads it whole, as Download in its More menu does.
- **YouTube Music tracks** download as they are. **Spotify tracks** download as their [recording on YouTube Music](playing-music.md#how-spotify-tracks-play).
- **[Live streams](playing-music.md#live-streams)** don't download: a playlist holding one downloads the rest, and once MixMusic has found a stream live, its menu offers no Download. **Podcast episodes** of YouTube Music download as songs do, and are [in Library › Podcasts](podcasts.md#downloaded-episodes), not in the list of songs here. Spotify's episodes don't: they play only from Spotify.
- **Many at once:** over a hundred tracks, or about a gigabyte, asks first, with the size.

### Following a download

- **Track rows** show a mark after the service's: downloaded, a ring while it waits, a ring that fills as it downloads, or a warning when it failed, whose tip tells why. Tracks whose chosen version is kept in the [offline cache](#the-offline-cache) also show a muted cached mark on their row (and in the player bar while playing), distinct from downloads even while Merge with downloads is on; while you have no downloads, track and episode lists reserve that column only when any row of the list is cached, leaving completely uncached lists, the queue and the player bar without a blank slot. The track's menu then has Remove download, Cancel download or Download again.
- **The download button** of a page says downloading 3 of 12 while it downloads, download 2 more when the page holds tracks its download doesn't, or downloaded. Remove download, in its More menu, asks first; tracks that another download holds stay.
- **Library › Downloads** says how many tracks the downloads hold, their size and their folder, with links to open the folder and to the settings. While tracks download, it shows how far they came, with pause or resume, cancel all, and retry failed, and each track's state, with why one failed. Then come your downloaded albums, playlists and mixes, whose tracks show below when you choose one, and every downloaded track, with Play, Shuffle, search and Sort. Remove all downloads, at its foot, asks first.
- **The sidebar** lists Downloads under Your mixes once you have some, and the command palette's Downloads opens them.

![Library › Downloads: 10 tracks, 29 MB, with Open folder and Settings, the album THE BOOK 3 under Albums & playlists, and the Tracks list below with Play and Shuffle, while Downloads shows in the sidebar under Liked songs](shots/downloads.webp)

### How they download

- Episodes of hours download as they are, and play from their file with little memory. The offline cache, on the other hand, keeps no audio of 96 MiB or more, about an hour and a half: a long episode plays offline only once it is downloaded.
- Two tracks download at a time, in the quality of Settings › Playback › Downloads › **Download quality**: **Same as streaming**, at first, takes the one of Settings › Playback › Audio quality › [Streaming](playing-music.md#audio-quality), whatever the connection; **Data saver**, **Normal** and **High** take theirs whatever playback streams. High is YouTube Music Premium's audio, of about 256 kbit/s, on a computer with [Play audio as your account](playing-music.md#play-audio-as-your-account) on Every track. Until then it downloads as Normal, and a line under the row says what it waits for. Each download is fetched in the quality it was added with, and a change leaves those done as they are, until you [download them again](#in-another-quality).
- **Lyrics** come with them. As a song finishes downloading, its lyrics are looked up and kept beside it in the downloads folder: synced and word by word where the source has them, with the line that credits their source. They're read before the network, so they show offline, after a restart too. The songs downloaded before get theirs once, in the background. The lookups ask [the same sources](lyrics.md#where-they-come-from), with the same details, as a song that plays, one at a time and at least 3 seconds apart. One that fails never fails the download: the lyrics are kept the next time they load online.
- They wait while you're offline, on a metered connection unless you allow it, and when YouTube turns requests down, then go on where they stopped, after a restart too.
- Downloads keep the stereo audio of a track. A 5.1 surround mix plays from the offline cache or YouTube, and offline the stereo audio plays.

### In another quality

A song already downloaded keeps its quality until you ask for it in the one [Download quality](#how-they-download) now chooses:

- **One song:** choose **Download again in Normal**, or High or Data saver, in its menu.
- **All of them:** in Library › Downloads, a link beside the folder says how many tracks another quality changes, such as **download 24 tracks again in High**. It tells about how much they take, and how much their files take now, before anything downloads.
- **Meanwhile, each song plays from the copy it has.** The new one takes its place once it's whole. If the download fails, or you cancel it, the song keeps the copy it had. A song that plays as its new copy comes goes on in the old one to its end.
- They download after the songs you add, two at a time, and wait on a metered connection as any download does.
- While Download quality is High, only songs in a lower quality than you'd get are offered, so a song in High never goes down to Normal because you signed out. A song YouTube gave in no better quality isn't offered again.
- A video or an episode downloaded in your [audio language](playing-music.md#audio-tracks-and-dubs) keeps the copy it has when YouTube has the other quality in the original language alone. An earlier MixMusic didn't note which language came: what it downloaded with an audio language chosen keeps its copy too, except official music videos.
- Each track in Library › Downloads shows its quality, and [Track info](playing-music.md#track-info) tells it with the bitrate. Songs that an earlier MixMusic downloaded in Best and Normal show by their bitrate.

### Songs added later

A playlist, an album, a mix or your liked songs that you downloaded download the songs added to them since on their own. A song you like, or add to a mix, downloads at once, from wherever you do it: a heart, a track's menu, Ctrl+L, the global shortcut, a plugin or an import, with no page to open, and it shows as waiting in Library › Downloads right after. The songs added to a playlist or an album on its service download as you open its page or refresh it.

- A song on this computer, a track of your music server and a live stream aren't downloaded.
- Over a hundred songs at once, or a gigabyte, wait for you to choose Download more on the page, as a notice tells. A like or an add that would start that many leaves them to the page.
- Offline, on a metered connection or while YouTube turns requests down, a song waits like any download and starts when it can.
- A song that failed isn't tried again, and one whose download you removed isn't downloaded again: Download more still offers them.
- Songs taken out of a playlist or a mix stay downloaded with it until you remove its download, which removes them too. A song you unlike stays downloaded with your liked songs the same way.
- "Download songs added later", in Settings › Playback › Downloads, turns it off.
- "Download songs as you like them", beside it, is off by default. On, every song you like from then on downloads, even when your liked songs aren't downloaded. The songs you liked before stay as they are. With it off, and your liked songs not downloaded, a like downloads nothing.

#### Checking for them in the background

By default MixMusic looks only as you open a page. **Check downloaded playlists for new songs**, under it in Settings › Playback › Downloads, off at first, has MixMusic look for you, so that songs you added to a downloaded playlist on a phone or in a browser are downloaded before the network goes. It needs "Download songs added later", and is greyed out while that is off.

- Once on, MixMusic reads each downloaded playlist and album **every 12 hours** while it runs, in the tray too, and **at start**, once the network is up, when 6 hours or more passed since the last full check. Mixes live in MixMusic's library, and need no request.
- It reads one playlist or album at a time, whole, with the requests and the account its page uses: about one YouTube Music request for every 100 songs of a playlist. The requests are at least 400 ms apart, and 20 seconds pass between one playlist and the next, so that many playlists never ask at once.
- What it finds follows the rules of songs added later: only songs the download never held download, a song that failed or whose download you removed isn't tried again, and songs taken out of the playlist stay downloaded with it. Over a hundred songs in one playlist, or about a gigabyte, wait for you: a notice, or a notification while no window of MixMusic is in front and Settings › Desktop lets it, says how many were added to which playlist, and its page offers them. An open page shows what was found at once.
- It stops while you're offline, on a metered connection unless downloads may go on over one, while YouTube or Spotify turns requests down, when the disk is full, and during a [private session](accounts.md#private-session). A check that stopped tries again an hour later, and a playlist that can't be read (removed, made private) is left as it is and read again at the next check.
- Settings › Playback › Downloads is where to turn it off. Its last check is kept in `listchecks.json` in the data folder, which a backup leaves out.

### Export to a folder

Take your downloads, and the music on this computer, to a phone or another player: **Export…** in a track's menu, or **export** in the bar of the [tracks you selected](playing-music.md#selecting-tracks), asks for a folder and writes a copy of each track there.

- Each copy is named "Artist - Title", made safe for file names on Windows, macOS and Linux. A name that's taken gets a number, as "Artist - Title (2)", so that nothing in the folder is written over.
- **Exporting again** writes only what isn't there: a file of the name a copy would take, whose tags tell the same title and artists, and whose length is the track's within 2 seconds, less the parts it leaves out (below), counts as exported, and stays as it is.
- **Export layout**, in Settings › Playback › Downloads, lays the copies out: **One folder**, by default, **By artist** (`Artist/`), **By artist and album** (`Album artist/Album/03 - Title`, as Jellyfin reads a library) or **By playlist** (`Playlist/`, when the export starts on a playlist's or a mix's page, else one folder). Without its album page's album artist, a copy takes its first artist, and without its number there, the number its service tells, else none. Each path stays under the 260 characters Windows takes, by shortening the album's folder, then the title.
- A download's copy holds its title, artists and album, the cover the downloads keep, and, from its album's page, the year, the album's artists and its track number, which need the network. Spotify songs from a playlist, your liked songs or a search also carry their ISRC.
- **Lyrics** kept with a download (see [downloads and the offline cache](lyrics.md#downloads-and-the-offline-cache)) go into its copy, in the place each format keeps them: an MP3's ID3v2 tag gets them as USLT text and, when they're synced, a SYLT frame with each line's time; an M4A file's lyrics item, an Ogg Opus, Ogg Vorbis or FLAC file's `LYRICS` comment, hold synced lyrics as LRC text, a line each after its time, and plain lyrics as text. Plain lyrics go in as unsynced lyrics. The times of a line's words stay out, so that other players show clean lines; the lines in a part an Opus copy leaves out are left out, and the times after it move earlier by its length. A song without kept lyrics is copied as before.
- **Only lyrics that ask for no credit** are written. Lyrics from a source that asks to be credited, as [Unison's](lyrics.md#credits) do (its licence asks for the source and who submitted them), stay out of the copy, as a file's tags have no place for that credit, and no other source's lyrics stand in.
- **Also write .lrc files**, off by default, writes beside each copy a `.lrc` file of the copy's own name, as "03 - Title.lrc" beside "03 - Title.m4a", for apps and devices that read only such files. Lyrics timed word by word have their words' times there, as enhanced LRC, and nowhere else. It follows the same rule for credit, leaves out the same parts, and doesn't write over a `.lrc` file of that name that is there already. A copy made before gets its file once you turn it on and export again.
- A download keeps its format: an M4A file stays M4A, and Opus, which YouTube serves in WebM, a container few players read tags from, becomes an Ogg Opus file (`.opus`), with the same audio, packet for packet.
- With [Leave marked parts out of exports](playing-music.md#skipping-parts-of-videos) on, an Opus copy leaves out the parts SponsorBlock marks that the player skips: one at the start or the end to the sample, one between to the nearest 10 ms, without changing the sound. An export asks SponsorBlock of the downloads whose parts MixMusic doesn't know yet, as playing them would, and a copy whose parts can't be found goes whole. M4A copies keep their parts.
- A song on this computer is copied as it is, with its own tags and cover; of a song with copies, its best copy.
- The downloads and your files stay as they are. While it exports, a toast says "Exporting 12 of 240", with **stop**, which ends it before the next track. As it ends, the toast tells how many were exported, how many were there already and how many failed, with show, which shows them in their folder.
- **On a phone, a tablet or a TV**, which can't choose a folder to write in, Export… hands each copy to the system's save picker in turn, as the backup does: you choose where each goes, and canceling one ends the export. As the picker saves a file, not folders, each copy is named as One folder names it, "Artist - Title", and Export layout shows on computers only. With Also write .lrc files on, each song's `.lrc` file comes to the picker after its song. A toast says "Exporting 2 of 10" meanwhile, with **stop**, and Export does nothing while one runs. As it ends, a notice tells how many tracks you saved.

### Where they are

Settings › Playback › Downloads shows how many tracks the downloads hold and their size, with Show, which opens Library › Downloads, and:

- **Folder:** where they are, with open, change and, once you moved it, use the default. Moving the downloads asks first, and they wait meanwhile. By default, the folder is `%LocalAppData%\MixMusic\downloads` on Windows, `~/Library/Application Support/MixMusic/downloads` on macOS and `~/.local/share/MixMusic/downloads` on Linux: never a folder the system treats as a cache, whose files cleaning tools delete. A phone, a tablet or a TV keeps them in MixMusic's own storage, with no folder to change or to show in Settings, and on iPhone and iPad out of iCloud's backup, as MixMusic can download them again.
- **Keep downloads on:** on an Android phone, tablet or TV with an SD card or a USB drive in, **This device** or the card, by the name Android gives it, each with its free space. Choosing the other moves the downloads there, after asking, and the offline cache with them while Merge with downloads is on; a place without room for them says so and nothing moves. On the card they go in MixMusic's own folder there, which Android gives every app without a permission and deletes with the app, and no music app lists them; from Android 11 other apps can't open it, while on Android 8 to 10 an app allowed to read your files can. A card ejected while they move stops the move, and they stay where they were. A card taken out or ejected holds the downloads: the row says the SD card or USB drive isn't in, nothing on it is deleted, and they come back as soon as it's in again, after a restart too. Meanwhile the tracks stream, and downloads you add, and a pause or resume, wait for it on the device, after a restart too. Choosing another place while the card is out keeps new downloads there, and those on the card come back if you choose it again. Merge with downloads can't be turned on or off while the card is out, so no cached track is left behind on it. An automatic backup made while the card is out lists no downloads. iPhones and iPads have no card, and no such row. A restore from a backup keeps this device's own choice.
- **Download on metered connections:** off by default, so that downloads wait on a phone's hotspot and the like. On a phone or a tablet it's **Download on mobile data**: off at first, the downloads wait for Wi-Fi, and use none of your mobile data.
- **Download songs added later:** on by default.
- **Download songs as you like them:** off by default.
- **Check downloaded playlists for new songs:** off by default; once on, [every 12 hours](#checking-for-them-in-the-background). Greyed out while Download songs added later is off.
- **Download quality:** Same as streaming by default, as [how they download](#how-they-download) tells.
- **Export layout:** One folder by default, as [export to a folder](#export-to-a-folder) tells. Phones, tablets and TVs don't show it, as their exports name each copy as one folder does.
- **Also write .lrc files:** off by default, as [export to a folder](#export-to-a-folder) tells.

The folder holds the tracks' audio as WebM or M4A files, their lyrics, their covers and an index of what it holds, which MixMusic reads. It moves whole. [Where the audio streams come from](streams.md#downloads-and-the-cache) tells what a download fetches, and [the library's part of the architecture](architecture/library.md) how the folder is kept.

When the network goes while you have downloads, a toast says that they still play, with a link to them, and Home offers to open them when it can't load, as it does when only the offline cache holds tracks.

## The offline cache

Apart from downloads, MixMusic keeps the tracks you played, so that they play again without the network. Settings › Playback › Offline cache shows it:

- **Tracks kept:** how many tracks the cache holds and their size, with **show** and Clear. Clearing the cache leaves your downloads. Show opens **In the offline cache**, in Library › Downloads, below your downloads and while you have none: the tracks the cache holds, the last played first, with Play, Shuffle, search and Sort. The cache records each track's title, artists, album, cover and length beside its audio, for the list, and its lyrics once they loaded, which show offline; a track cached before MixMusic kept these gets them as it plays again.
- **Their quality:** each track is kept once, in the best quality it played in. After you choose a better one under [Streaming](playing-music.md#audio-quality), a kept track plays in it, and that audio takes the place of the old. A lower one leaves the tracks as they are. Offline, over mobile data or a metered connection, and on a cast device, the kept track plays, whatever its quality.
- **Covers kept:** the covers you saw, up to 256 MB, which show again without the network, with Clear.
- **Size:** Off, 512 MB, 1 GB (the default), 4 GB, 16 GB, Unlimited, or Custom (any size from 1 MB to 1 TB). Off keeps no tracks, and Unlimited keeps every track that plays without removing older ones.
- **Fetch ahead:** how many tracks coming up are fetched before their turn, from the next track alone, as before and by default, to 10. The next one is readied to play at once; those after it are fetched whole into the cache, one at a time, each with its lyrics, an official music video as [the song it plays as](playing-music.md#song-or-video). Tracks that play offline already, live streams, podcast episodes, tracks Spotify plays and those [passed over as made with AI](playing-music.md#skipping-songs-made-with-ai) aren't. A fetch the queue no longer needs stops, and one that fails waits for the track's turn. A track the cache keeps at a lower quality than [Streaming](playing-music.md#audio-quality) is fetched again. With the cache Off, the next track alone is fetched.
- **Fetch ahead on metered connections:** off by default, as Download on metered connections is: on a metered connection, such as a phone's hotspot, nothing is fetched ahead, the next track neither, and each track loads at its turn. On a phone or a tablet it's **Fetch ahead on mobile data**.
- **Moving covers kept**, once a plugin gives [songs' own clips](playing-music.md#songs-own-clips) or [albums'](playing-music.md#albums-own-clips): the clips that played, which loop again without the network, with Clear, in a store of their own, so that they never push covers out. Each album's or song's clip is looked for once, and so is one found to have none. Their **Size** is Off, 64, 128, 256 (the default) or 512 MB, 1, 2, 4 or 8 GB, or Unlimited; Off keeps only the clip that plays.
- **Folder:** where cached audio lives (`audio` inside MixMusic's cache folder by default), with open, change and, once you moved it, use the default. Moving the cache asks first when tracks are kept.
- **Merge with downloads:** keeps cached tracks in your downloads folder's `audio` subfolder instead of a folder of its own. The cache follows your downloads folder if it moves, downloading a cached track promotes it in place without downloading or duplicating it, and clearing, trimming or un-merging the cache leaves your downloads untouched.

The cache keeps the tracks of [your music server](music-server.md#playing) too, at the quality they played at, and how loud YouTube measured each track, for [Even loudness](playing-music.md#even-loudness-volume-levelling-and-the-volume) offline. Live streams aren't kept in it, and a track's 5.1 surround mix is kept beside its stereo audio. [The audio engine](audio-engine.md#the-offline-cache) tells how it fills and empties.
