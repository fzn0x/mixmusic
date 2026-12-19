# Internet radio
<!-- docs: group=using order=45 -->

MixMusic plays the streams of internet radio stations, Icecast and Shoutcast, and finds stations in Radio Browser, a free directory its community makes. A station needs no account and no key.

## Open a stream address

**Open a stream address…** in the [command palette](settings.md#the-command-palette) opens the Radio page with the cursor in its address field. Type or paste an http or https address and choose **play**, or press Enter. The address may be:

- a stream's, such as `https://radio.example:8000/live`;
- a `.pls` or `.m3u` file that names one: MixMusic reads it and plays the first of its streams that answers.

A page, a stream of HLS (a `.m3u8` list of segments) or a kind of audio MixMusic doesn't play says so in a notice, and nothing plays.

## What plays

A station's stream plays in [MixMusic's own engine](audio-engine.md#radio-streams): MP3, Ogg Vorbis, Ogg Opus, and AAC and HE-AAC in ADTS frames. So the equalizer, the sound moods, the visualizer and the volume work as for any track. The crossfade doesn't: a station has no end to fade out at.

A station is live, so some things don't apply to it: no seeking, no speed or pitch change, no A-B loop, no Even loudness measure (there is no whole track to measure), no skipping of silences, and nothing to download.

## What's on air

MixMusic asks the station for its metadata (`Icy-MetaData: 1`) and reads the title it sends between the audio, the convention of Shoutcast that Icecast serves too. The player bar shows it:

- **"Artist - Title"** shows as the title, by the artist, with the station as the album, and [lyrics](lyrics.md) look the song up;
- **other words**, as the station's name for an ad or the news, show as the title, by the station;
- **nothing** leaves the station's name.

## Scrobbling

The songs a station says are on air go to Last.fm, ListenBrainz and Libre.fm only while **Scrobble radio** on the Radio page is on. It is off at first. Only "Artist - Title" counts: a station's own words never do. A station tells no length, so a song counts after 2 minutes of listening to it, as a song of 4 minutes does. A [private session](accounts.md#private-session) keeps them back, as every play.

A station is never added to your history or Stats, never liked or disliked, and never starts a radio of recommendations.

## Find stations

The Radio page lists the most played stations of Radio Browser, then the ones that match the words you type in **Name**, **Country**, **Language**, **Tag** and **Codec** and choose **Search stations**. Each station is a tile: its play button plays it, and its menu saves it to your library, pins it, and copies the link of its website.

- **How it asks.** MixMusic finds the directory's servers with a DNS lookup of `all.api.radio-browser.info`, as its documentation asks (or, while [a proxy or DNS over HTTPS](streams.md#dns-over-https) is chosen in the settings, or when the lookup fails, by the page that lists them, `/json/servers`, which it asks as it asks the rest), sends a User-Agent that names MixMusic and its version, and tells the directory when a station starts, which counts the play, there and then it learns the stream's current address.
- **No copy of the directory.** Its documentation states no licence for its data, so MixMusic keeps none of its answers: the results show while you look at them. What you save of a station is yours: its name, logo address, stream address, and tags. The logos of the stations a page shows are loaded from their own hosts, and kept in the [cache](data-and-privacy.md#the-cache-folder) with the covers. The queue and its saved copy hold the names of the stations in it.
- **No other directory.** Shoutcast's directory needs a developer key under Nullsoft's licence agreement, so MixMusic doesn't use it. A Shoutcast stream still plays by its address.

## Your stations

**Save to Library** keeps a station with its name, logo and stream address in Library › Radio, a tab that shows once you saved one. A saved station plays from its saved address while Radio Browser doesn't answer. **Pin to top** puts it in the sidebar. **Remove from Library** takes it out, with its pin.

- **Backups.** Saved stations are part of the library: a [backup](data-and-privacy.md#back-up-and-restore) carries them, and a restore adds the ones you don't have.
- **Export.** Library › Radio has an **Export** button, and **Export the library…** in the command palette includes a list of your stations: CSV, M3U8 or JSON, each with its stream's address. Other players read the M3U8. An import leaves the stations of MixMusic's own files out, as they are no songs; a backup brings them back as saved stations.

## When a station drops

A stream that breaks off reconnects: MixMusic waits 1 second, then 2, 4 and so on up to 30, and tells you with a notice that it lost the station and is trying again, and again once it is back. After 10 tries in a row it gives up and says why. A station whose address is gone (HTTP 401, 403, 404 or 410) is given up at once.

## On phones, tablets and TVs

The Radio page, Library › Radio, the pins and the export are the same on a phone, a tablet and a TV, and a TV's remote reaches every part of them. The playing is the engine's, which runs there too.
