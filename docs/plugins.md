# Plugins
<!-- docs: group=make order=20 -->

A plugin adds to MixMusic: a page, a command, an item in the menu of every
track, a widget on the
[now playing page](getting-started.md#up-next-lyrics-and-now-playing), a
[source of lyrics](#lyrics-sources), a [translator of
lyrics](#lyrics-translators), a [source of music](#music-sources). It is
a folder holding a manifest
and an ES module, written in TypeScript and compiled to the JavaScript
MixMusic runs:

```
my-plugin/
├── plugin.json
├── index.ts    the plugin
└── index.js    what it compiles to, which MixMusic runs
```

```json
{
  "id": "my-plugin",
  "name": "My Plugin",
  "version": "1.0.0",
  "author": "Your Name",
  "description": "What it does, in one sentence.",
  "main": "index.js",
  "api": 2,
  "permissions": ["playback"],
  "files": ["plugin.json", "index.js"]
}
```

`api` is the version of the plugin API the plugin is written for: 2, that
of MixMusic's own interface. MixMusic runs plugins of `api` 2 only: those
written for the web interface of MixMusic 0.4 and before need their
author to move them to the API of this page.

`permissions` tell users what the plugin does that they should know of
before they enable it: `playback` (controls the player), `network` (talks to
the internet), `localnetwork` (talks to apps on this computer), `notifications`
(shows desktop notifications), `storage`
(keeps values, or [secrets](#secrets)), `lyrics` (sees the lyrics of what plays, to translate them). They are shown, not enforced: every plugin can use the
whole API, which is why MixMusic asks the user to trust a plugin before
enabling it.

## The module

The module's default export is called with the API when the user enables
the plugin, and may return a function MixMusic calls when it stops it: when
the user turns it off, updates or removes it, and as MixMusic quits:

```ts
import type { MixMusicAPI } from "./sdk"; // sdk/index.d.ts, copied beside it

export default function activate(api: MixMusicAPI) {
  api.commands.register({
    id: "shout",
    title: "Shout what plays",
    shortcut: "Mod+Shift+S",
    run: () => {
      const track = api.player.state().track;
      api.ui.toast(track ? `Now: ${track.title}` : "Nothing plays");
    },
  });

  const off = api.player.on("trackchange", () => {
    const track = api.player.state().track;
    if (track) console.log("playing", track.title, "from", track.source);
  });
  return off;
}
```

Everything a plugin adds through the API (pages, sidebar items, commands,
track actions, widgets, sources and translators of lyrics, sources of music and listeners) is removed for it
when it stops, and its timers stop: return a function only for what else
you started.

Make that function quick, and have it do its work at once. MixMusic waits
3 seconds for it, then interrupts it; as it quits, it waits 3 seconds for
all the plugins together, then ends. What the function keeps with
`api.storage` is saved, even as MixMusic quits, but nothing else it starts
that takes time finishes: the plugin has stopped, so the promises the API
gives never settle and an `await` goes no further, its requests (`fetch`,
`api.catalog`) are cancelled, and its timers never fire. To keep several
values, call `api.storage.set` for each without awaiting it.

A plugin runs in a JavaScript engine of MixMusic's own, not in a browser:
the language is all there, with `async` functions, classes and the rest, as
are `console`, `setTimeout`, `setInterval`, `queueMicrotask`,
`performance.now()` and `fetch`, but not the DOM, `localStorage` or
`window`. The module may import the plugin's own files, as
`import { helper } from "./helper.js"`, and nothing else. `console.log`
writes to MixMusic's log, `mixmusic.log` in its logs folder.

### From TypeScript to JavaScript

MixMusic runs JavaScript, so a plugin ships what its TypeScript compiles
to: `"main"` and `"files"` name `index.js`, and `index.ts` stays with its
source, as the registry leaves it out. Any compiler that keeps the module an
ES module does; with TypeScript's own:

```sh
tsc --target ES2022 --module ESNext --moduleResolution bundler --strict index.ts
```

The plugins of this repository's `community/plugins` are written so, and
keep only their TypeScript: `bun run build:plugins` compiles them, as it
does the plugin API's own `internal/plugins/api.ts`, and the Registry
workflow publishes their JavaScript to the registry branch, where the
marketplace downloads it. A plugin of your own may be written in
JavaScript straight away too: the same module, without the types.

## The API

[sdk/index.d.ts](../sdk/index.d.ts) types the whole API; copy it next to your
plugin and import its types, as above, or in a JavaScript plugin point your
editor at it with a JSDoc `@param {import("./sdk").MixMusicAPI} api`.
A track that is a podcast's episode has an `episode`, with its show, and
its artists name the show.

| object | what it gives |
|---|---|
| `api.player` | the state of the player (`state()`, with the `speed` the track plays at, as heard under a sound mood, the `pitch`, in semitones from the track's own, as heard, and `private`, set while a [private session](accounts.md#private-session) keeps what plays out of the user's history, for a plugin that logs or sends plays to pause too), the transport, the queue (`playTracks`, `playNext`, `enqueue`), events (`on("trackchange" \| "statechange" \| "progress" \| "queuechange")`) and the `analyser()` of what plays, which has the reading methods of the web's AnalyserNode: MixMusic's own player, and on Windows Spotify too, in MixMusic or the Spotify app on this computer, and on macOS 14.2 and later Spotify in MixMusic, once macOS allowed it. While Settings › Playback skips the songs YouTube labels as made with AI, the player passes over them in what plugins queue too, but the track `playTracks` starts from, and one queued by itself |
| `api.catalog` | search both services, and read albums, artists, playlists, radios and lyrics, with how far the user moved them (`offsetMs`); a line timed word by word carries `words`, each with its `text`, `startMs` and `endMs`, in the order they come in the line's text; a line of a duet names its `singer`, one of the lyrics' `singers`, and a line's background vocals, which its text holds in parentheses, are its `background` too, each with its `text` and `words`; while Settings › Playback skips the songs the user dislikes, radios leave them out |
| `api.lyrics` | `addSource`, a [source of lyrics](#lyrics-sources) MixMusic asks as it asks its own, and `addTranslator`, a [translator of lyrics](#lyrics-translators) the user can choose in Unison's place |
| `api.library` | liked and disliked songs (`isLiked`, `setLiked`, `isDisliked`, `setDisliked`), and the user's mixes; while Settings › Playback skips disliked songs, `api.player.next()` passes over them as Next does, and they never fire `trackchange` |
| `api.playlists` | `addSource`, a source that reads the playlists someone else made on Spotify, which the user copies into a mix: see [Playlists someone else made](#playlists-someone-else-made) |
| `api.music` | `addSource`, a source of music: a service's search, albums, artists, playlists and the audio of its tracks, with its user's own keys: see [Music sources](#music-sources) |
| `api.ui` | `toast`, `navigate`, `theme`, `addSidebarItem`, `addPage`, `addTrackAction`, `addWidget`, and the elements pages show |
| `api.clips` | `addSource`, a source of songs' or albums' own clips, which loop on the now playing page: see [Songs' clips](#songs-clips) and [Albums' clips](#albums-clips) |
| `api.commands` | `register` a command of the command palette, with an optional shortcut |
| `api.net` | `connect`, a TCP socket to an app on this computer, and to no other computer: see [Lighting your devices with OpenRGB](#lighting-your-devices-with-openrgb) |
| `api.settings` | the user's settings, read only |
| `api.storage` | strings, or JSON, the plugin keeps between runs, up to 1 MB |
| `api.secrets` | strings the plugin keeps in the system's credential store, as a sign-in: see [Secrets](#secrets) |
| `api.notify`, `api.openExternal` | a desktop notification; a web page in the browser |

### Pages and widgets

A page and a widget show elements, which their `render` function sets on
the view it gets, and sets again when they change; it may return a
function MixMusic calls when the page closes, or before it renders the
page again:

```js
api.ui.addSidebarItem({ id: "home", label: "my plugin", page: "home", icon: svgString });
api.ui.addPage({
  name: "home",
  title: "my plugin",
  render(view) {
    const { text, button, row } = api.ui;
    let count = 0;
    const draw = () =>
      view.set(
        text(`Clicked ${count} times.`, { size: "subtitle" }),
        row([button("click", () => (count++, draw()), { primary: true }), button("search lofi", () => api.ui.navigate("/search?q=lofi"))]),
      );
    draw();
    return () => {}; // runs when the page closes, or refreshes
  },
});
```

The page lives at `/plugin/<plugin id>/<name>` and gets MixMusic's giant
title; a widget shows on the now playing page, under the lyrics, with its
title. Refreshing the page (F5, or ⇧⌘R on macOS) renders it again, and
the widgets shown: the function `render` returned runs, then `render`,
as when the user leaves the page and comes back, but what the view
showed stays until `render` sets it anew. Elements take the theme's colours and type, as MixMusic's own pages
do. `icon` is the SVG of a 24×24 icon drawn in `currentColor`.

| element | what it shows |
|---|---|
| `text(text, { tone, size })` | a paragraph; `tone` is `"muted"`, `"accent"` or `"danger"`, `size` `"small"`, `"subtitle"` or `"title"`, which screen readers read as a heading |
| `heading(text)` | a section's title |
| `button(label, onClick, { primary })` | a button, outlined, or filled with the accent |
| `link(label, onClick or path)` | a link that does something, or shows a page |
| `tiles([...])`, `tile(title, onClick, { tone, caption })` | blocks of the theme's four tile colours, `tone` 1 to 4 |
| `row([...], { gap })`, `column([...], { gap })` | elements side by side, or one under the other |
| `toggle(label, on, onChange)` | a switch: it shows `on`, and `onChange` gets what the user chose, which shows once the plugin sets it |
| `input({ placeholder, value, password, onSubmit })` | a text field: `onSubmit` gets its text when the user presses Enter; `password: true` masks the text and clears it after submit |
| `image(url, { size, round })` | artwork |
| `spacer(size)` | room |
| `canvas({ width, height, animate, draw })` | a drawing |

Elements are plain objects, such as `{ type: "text", text: "hi" }`, which a
plugin may write itself; `null` and `false` show nothing, and arrays are
flattened.

### Drawing

A canvas calls `draw(ctx, width, height)` to draw its frame, at every frame
while `animate` is set, unless the computer asks for less motion; `ctx` has
a part of the web's `CanvasRenderingContext2D`: `save`, `restore`,
`translate`, `rotate`, `scale`, `transform`, `setTransform`,
`resetTransform`, `beginPath`, `moveTo`, `lineTo`, `arc`, `rect`,
`quadraticCurveTo`, `bezierCurveTo`, `closePath`, `stroke`, `fill`,
`fillRect`, `strokeRect` and `clearRect`, and `fillStyle`, `strokeStyle`,
`lineWidth`, `lineCap` and `globalAlpha`. Its sizes are in points, as the
interface's, and `api.ui.theme()` gives the colours of the theme:

```js
api.ui.addWidget({
  id: "pulse",
  title: "pulse",
  render(view) {
    const levels = new Uint8Array(128);
    view.set(
      api.ui.canvas({
        height: 120,
        animate: true,
        draw(ctx, width, height) {
          api.player.analyser().getByteFrequencyData(levels);
          ctx.fillStyle = api.ui.theme().accent;
          ctx.fillRect(0, height * (1 - levels[4] / 255), width, height);
        },
      }),
    );
  },
});
```

### Songs' clips

A plugin can give a song a short clip of its own, as Spotify's Canvas: a
video that loops, muted, in place of its cover on the now playing page,
cut to fill the square. `api.clips.addSource` adds a source of them:
MixMusic calls its `clip` with the track that plays, the source as
`this`, and it answers with the clip, or `null` for none, at once or as a
promise:

```js
api.clips.addSource({
  id: "loops",
  async clip(track) {
    const q = (s) => encodeURIComponent(s ?? "");
    const res = await fetch(`https://clips.example.com/v1/clip?title=${q(track.title)}&artist=${q(track.artists[0]?.name)}`);
    if (res.status === 404) return null; // the song has none
    if (!res.ok) throw new Error(`clips.example.com answered HTTP ${res.status}`);
    return { url: (await res.json()).mp4 };
  },
});
```

A clip is an MP4 or a WebM of 24 MB at most: H.264 plays everywhere, HEVC
only where the system's web view plays it. It's at an https address,
`{ url }`, which MixMusic fetches whole, or in a file of the plugin's own
folder, `{ file: "clips/loop.mp4" }`, which `plugin.json`'s `files` list.
`type`, `"video/mp4"` or `"video/webm"`, goes by the extension when left
out.

- **When MixMusic asks:** while Settings › Playback shows moving covers
  and plugins' clips, for the track the now playing page shows, a song, not
  a podcast's episode, once. What the source answers is kept: the clip,
  in the moving covers of Settings › Playback › Offline cache, and `null`
  too, until **Find the moving cover again** in the track's menu, or the
  plugin's next version. With data saver on, on a metered connection or
  offline, MixMusic asks nothing, and only the clips kept play.
- **Several sources** are asked in turn until one gives a clip. A song's
  clip comes before its album's, and the picture of a music video before
  either.
- **When it can't tell,** as when its service is down or changed its
  addresses, the source throws, or rejects, and the cover stays. MixMusic
  waits 30 seconds for an answer. After 3 failures in a row, it stops
  asking the source until the plugin starts again, as once it's reloaded,
  updated or enabled again, and Settings › Playback › Moving covers says
  why. A clip that doesn't play is asked for once more; then the track
  keeps its cover until MixMusic starts again.
- **What it gets** is the track, as `api.player.state()` gives it.
  Settings names the plugins that give clips; say in your plugin's
  description what it sends its service.

### Albums' clips

An album can have a clip of its own too, which loops in the sleeve in
place of its cover after the song's own clip, if the song has one.
MixMusic ships no source of them and uses no unofficial one: a source
adds an `album` function, beside `clip` or instead of it, and MixMusic
calls it with the album of the track that plays, the source as `this`:

```js
api.clips.addSource({
  id: "albums",
  async album({ title, artists, album, length }) {
    if (!album) return null; // a single has no album's clip
    const q = (s) => encodeURIComponent(s ?? "");
    const res = await fetch(`https://clips.example.com/v1/album?album=${q(album)}&artist=${q(artists[0])}`);
    if (res.status === 404) return null; // the album has none
    if (!res.ok) throw new Error(`clips.example.com answered HTTP ${res.status}`);
    const { renditions } = await res.json();
    return renditions.map((r) => ({ url: r.url, codec: "h264", width: r.width, height: r.height, bitrate: r.bitrate }));
  },
});
```

It answers with one rendition, or a list of them, or `null` for none, at
once or as a promise. A rendition is `{ url, type?, codec?, width?,
height?, bitrate? }`: an MP4 at an https address, with its `codec`,
`"avc1"`, `"avc3"`, `"h264"` or `"H.264"` for H.264 (which a missing one
is), `"hvc1"`, `"hev1"`, `"hevc"`, `"h265"` or `"H.265"` for HEVC, with
RFC 6381's parameters if you like, as `"avc1.64001f"`, and in any case;
Apple's web views play HEVC only as `"hvc1"`, so MixMusic leaves `"hev1"`
out there. A rendition that isn't one of these, or isn't at an https
address, is skipped, and the answer fails only when none is usable. Its
`width` and `height` are in pixels and its `bitrate` in bits a second. There is no file of the plugin's folder here.
MixMusic takes the narrowest H.264 rendition as wide as the sleeve of at
most 3 Mbps, else the widest of those, and HEVC alone when none is H.264,
and fetches it whole, up to 24 MB, as songs' clips are.

- **What it gets** is `{ title, artists, album, length }`: the track's
  title, the names of all its artists, its album's name, `""` for a
  single, and its length in milliseconds, `0` when unknown. Match the
  album by those: no clip of a compilation, nor one cut from a music
  video.
- **When MixMusic asks** is as for songs' clips: while Settings › Playback
  shows moving covers and plugins' clips, once an album per source, never
  for a podcast's episode, never on data saver, on a metered connection
  or offline, and what it answers is kept, `null` too, until **Find the
  moving cover again** or the plugin's next version. A clip the player
  can't play, as HEVC in a web view that doesn't, or one MixMusic can't
  fetch because it is gone from its host (HTTP 404 or 410) or too large,
  with no other rendition to try, is kept as the
  album's having none, so that no song of the album asks again. A plugin
  is never asked while moving covers are off. A redirect to an address
  that isn't https is refused, for songs' clips too.
- **When it can't tell,** it throws, or rejects, as for songs' clips:
  the cover stays, 30 seconds is the longest wait, and a source that
  fails 3 times in a row isn't asked again until its plugin starts. Each
  function counts its own failures.
- **Motion and battery:** the sleeve plays a clip only when the system
  doesn't ask for less motion and the battery saver is off; otherwise it
  shows a button that plays it.
- **Say what it sends:** the album's title, artists and length, which the
  plugin passes to its own service, and in your plugin's description.

### Playlists someone else made

Spotify shows apps none of the tracks of a playlist the user doesn't own
or collaborate on, nor of its own playlists, as a Daily Mix, and
MixMusic reads nothing more of them itself. A plugin can read them, from
a service of its choice: `api.playlists.addSource` adds a source of
playlists. When the user copies such a playlist into a mix, MixMusic
calls its `read` with the playlist, the source as `this`, and it answers
with the playlist's songs, or `null` for one it can't read, at once or
as a promise:

```js
api.playlists.addSource({
  id: "shared",
  async read(playlist) {
    if (playlist.source !== "spotify") return null;
    const id = playlist.id.slice("sp:".length);
    const tracks = [];
    for (let page = 0; ; page++) {
      const res = await fetch(`https://lists.example/v1/playlists/${id}?page=${page}`);
      if (res.status === 404) return null; // the service can't read it
      if (!res.ok) throw new Error(`lists.example answered HTTP ${res.status}`);
      const body = await res.json();
      for (const t of body.tracks) {
        tracks.push({ title: t.name, artists: t.artists, durationMs: t.duration_ms, spotifyId: t.id });
      }
      if (!body.next) return { title: body.name, tracks, total: body.total };
    }
  },
});
```

- **When MixMusic asks:** when the user chooses **Copy into a mix you
  can extend** on the page of such a playlist, or in its More menu, or,
  signed out of Spotify, in the toast of a pasted playlist link. Without
  a source, the page says copying needs a plugin, with a way to the
  marketplace's plugins.
- **What it's asked.** `read(playlist)` gets the playlist's `id`, as
  `"sp:37i9dQZF1DXcBWIGoYBM5M"`, its `source`, `"spotify"`, and its
  `url`, and, where MixMusic knows them, its `title`, `owner` and
  `trackCount`: not for a link pasted while signed out. That's all it's
  handed: nothing of the user's account.
- **What it answers.** `{ title, tracks, total }`, the shape of
  `SourcePlaylist` in the [SDK](../sdk/index.d.ts): each song with its
  `title`, `artists`, `album`, `durationMs`, `isrc`, and its Spotify
  track's `spotifyId` or its YouTube video's `videoId` where it knows
  them. A song of a Spotify ID and a title comes as that Spotify track,
  without a search; the others are found as an
  [import's](import-export.md#which-track-each-song-becomes) are. `title`
  names the new mix, the playlist's own when left out, and `total`, how
  many tracks its service says it has, lets the import say how many
  weren't read.
- **What comes of it:** an import of the songs, which the user reviews,
  20,000 at most, and which goes to a new mix named as the playlist.
  Copying the same playlist again adds only its new songs to that mix.
- **Several sources** are asked in turn, in the order they came, until
  one reads the playlist. MixMusic waits 2 minutes for each; one that
  throws, rejects or takes longer is passed over, and when none reads
  it, a toast says why, naming the plugin.
- **Away.** `addSource` returns the function that takes the source
  away; it goes too as the plugin stops. The page names the plugins that
  read playlists; say in your plugin's description what it sends its
  service.

### Tracks

Tracks have an `id` whose prefix tells their service: `yt:` for YouTube
Music, `sp:` for Spotify, and the source's own for a [source of
music](#music-sources) a plugin adds, as `hifi.music:`. A track's `source`
says the same: `youtube`, `spotify` or `hifi.music`.

```js
api.ui.addTrackAction({
  id: "share",
  label: "Search the web for it",
  run: (track) => api.openExternal(`https://duckduckgo.com/?q=${encodeURIComponent(`${track.title} ${track.artists[0]?.name ?? ""}`)}`),
});
```

### Music sources

A plugin may add a source of music: a service MixMusic's own code leaves
out, which the plugin reaches with its user's own account and keys. Its
songs, albums, artists and playlists join search, and its tracks go
wherever a track goes: the queue, mixes, likes, the history and Stats.
MixMusic plays their audio in its own engine, from the address the source
gives, so that the equalizer, crossfades, Even loudness, the visualizer
and the offline cache work as for any track. The source answers with its
service's own IDs, as `album`, `artist`, `playlist` and `stream` are asked
by them:

```js
const service = async (path) => {
  const token = await api.secrets.get("token"); // the user's own sign-in
  const res = await fetch(`https://api.example.com/v1${path}`, { headers: { Authorization: `Bearer ${token}` } });
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(`the service answered ${res.status}`);
  return await res.json();
};
const track = (t) => ({
  id: t.id,
  title: t.title,
  artists: [{ id: t.artistId, name: t.artist }],
  album: { id: t.albumId, name: t.album },
  durationMs: t.seconds * 1000,
  artwork: t.cover, // an https address
  isrc: t.isrc,
});

api.music.addSource({
  id: "music",
  name: "Example Music",
  icon: svgString,
  async search(query) {
    const found = await service(`/search?q=${encodeURIComponent(query)}`);
    return {
      tracks: found.tracks.map(track),
      albums: found.albums.map((a) => ({ id: a.id, title: a.title, artists: [a.artist], artwork: a.cover })),
    };
  },
  async album(id) {
    const a = await service(`/albums/${id}`);
    return a && { id, title: a.title, artists: [a.artist], artwork: a.cover, tracks: a.tracks.map(track) };
  },
  async stream(id) {
    const s = await service(`/tracks/${id}/stream?quality=lossless`);
    if (!s) return null; // none of its audio: it plays from its recording
    return { url: s.url, headers: { Authorization: `Bearer ${await api.secrets.get("token")}` }, format: s.codec, sampleRate: s.rate };
  },
});
```

- **Its IDs.** MixMusic gives the source's items IDs of the source's own
  prefix, the plugin's ID and the source's joined by a dot, as
  `example-music.music:1234` for the item `1234` of the source `music` of
  the plugin `example-music`, and the same `source`, `example-music.music`.
  However the item travels, a queue, a mix or a like, its ID comes back
  to the source, which gets its own ID again.
- **Where it shows.** Search, under All music, has a section of each
  source, with its name and its icon: its songs, its albums, its artists
  and its playlists. Their pages open as a service's. A source without an
  `album` function has none of its albums in search, and its tracks'
  albums open nothing; the same goes for `artist` and `playlist`. Track
  info names the source and its plugin, "Example Music (My Plugin)", and
  the stream: its format, bitrate and sample rate, as `stream` told
  them.
- **What it answers.** Search results, tracks, albums, artists and
  playlists, of the shapes of `MusicResults`, `MusicTrack`, `MusicAlbum`,
  `MusicArtist` and `MusicPlaylist` in the [SDK](../sdk/index.d.ts): an
  artist or an album may be its name alone, and artwork its https address
  alone. Artwork and links at other addresses than https are left out,
  and items of no ID or no title; a search gives 100 of each kind at
  most, a playlist 20,000 tracks. `album`, `artist` and `playlist` answer
  `null` for one the service doesn't have.
- **Its audio.** `stream(id, track)` gets the track's own ID, and the
  track as plugins see tracks, and answers the https address of its
  audio, with the `headers` to fetch it with, as the user's sign-in, and
  what Track info tells of it: `format`, `bitrate` in kbit/s and
  `sampleRate` in Hz. FLAC, WAV, MP3, Opus and Vorbis in Ogg, AAC in
  MP4, and VOD HLS playlists (`.m3u8` of fragmented MP4 or MP3 segments)
  play; encrypted playlists and audio under DRM can't come this way.
  MixMusic asks as the track starts, and asks again for an address more
  than a minute old, as a service's last minutes; it sets `Range` itself. Redirects stay on https when the address is https, and
  cross-origin redirects drop sign-in headers. Once the audio came whole,
  the [offline cache](library.md#the-offline-cache) keeps it, and it plays
  from there next, without the network or the plugin, unless the stream
  sets `noCache: true` for services whose terms forbid offline copies.
- **No audio.** A source without `stream`, or whose `stream` answers
  `null` for a track, has the track play from its recording on YouTube
  Music, found by its title, artists, length and ISRC as a Spotify
  track's is: a source can be a catalogue alone.
- **Time.** `search`, `album`, `artist` and `stream` get 30 seconds,
  `playlist` 2 minutes. One that throws, rejects or takes longer fails
  what it was asked for, and the windows say why, naming the source and
  its plugin: "Example Music (My Plugin) couldn't answer: the service
  answered 401".
- **While its plugin is off.** The source's tracks stay where they're
  kept. Those the offline cache holds play; the queue passes over the
  others, saying to turn the plugin on, as their pages do.
- **Keys and the marketplace.** Each user brings their own account and
  keys: keep a sign-in with [`api.secrets`](#secrets), not in
  `api.storage`. A source that reaches its service otherwise than through
  what the service documents for apps isn't listed in the
  [marketplace](marketplace.md#what-a-plugin-can-do), and MixMusic's own
  code has none of these services in it.
- **Not yet.** Casting the source's tracks, and playing them in [Listen
  with friends](listen-with-friends.md), as for the music server.
- **Away.** `addSource` returns the function that takes the source away;
  it goes too as the plugin stops.

### Secrets

`api.secrets` keeps strings in the system's credential store, as MixMusic
keeps its own sign-ins: the login Keychain on macOS, the Credential
Manager on Windows, the Secret Service on Linux. It's for a sign-in to a
service, a token or a key the user brings, which `api.storage` would keep
in a file:

```js
await api.secrets.set("token", token); // once the user signed in
const token = await api.secrets.get("token"); // undefined when there is none
await api.secrets.delete("token"); // as the user signs out
```

- **Its size.** A secret is a string of 2,560 bytes at most, the most the
  Credential Manager keeps, under a key of letters, digits, dots, dashes
  and underscores, 64 at most. A plugin's secrets are apart from the
  others'.
- **Without a credential store,** as on Linux without a Secret Service,
  they're kept as MixMusic keeps its own: sealed for the Windows user, or
  in a file the user alone may read.
- **They go with the plugin.** Removing it deletes its secrets, unlike
  what it keeps in `api.storage`, which stays; turning it off keeps them.
  Backups carry none. A plugin that keeps them says `storage` in its
  `permissions`.

### Lyrics sources

A plugin may add a source of lyrics, for a catalogue MixMusic doesn't ask
itself. MixMusic asks it as it asks its own sources, one at a time, in
the order of [Lyrics sources](lyrics.md#choose-and-order-the-sources):

```js
api.lyrics.addSource({
  id: "archive",
  name: "Archive",
  credit: "The Lyrics Archive",
  async get(track, query) {
    const find = `title=${encodeURIComponent(query.title)}&artist=${encodeURIComponent(query.artist)}`;
    const res = await fetch(`https://lyrics.example/find?${find}`);
    if (res.status === 404) return null;
    if (!res.ok) throw new Error(`the archive answered ${res.status}`);
    return await res.text(); // LRC, or plain text
  },
});
```

- **Where it shows.** Settings › Playback › Lyrics lists it as "name
  (plugin name)", Archive (My Plugin) here, after MixMusic's own sources,
  in the order the plugin added its sources. The user can move it or switch
  it off, as any source; it keeps its place while the plugin is off, and
  shows there, and in the menu of the lyrics' sources, only while the
  plugin runs.
- **What it's asked.** `get(track, query)` gets the track, as plugins see
  tracks, and what MixMusic looks the lyrics up by: `query.title`, the
  track's title without what YouTube adds, as "(Official Video)", and
  `query.artist`, its first artist, or those the listener typed in [Search
  by title and artist…](lyrics.md#pick-another-source); its `album` and
  `durationMs`, and, but for a search, its `isrc`, `videoId` and
  `spotifyId` where they're known. Such a source learns every track it's
  asked about, a file's on this computer too.
- **What it answers.** Lyrics, as `{ synced, lines: [{ timeMs, text,
  words }] }`, the shape of `SourceLyrics` in the
  [SDK](../sdk/index.d.ts); or their text, as LRC, enhanced LRC, TTML or
  plain text; or `null` for a track it has none of. A promise of one of
  these does too.
- **The same checks as MixMusic's own sources.** Lyrics count as synced
  only when two lines or more have different times; the words of a line
  stay timed only when its text holds them, in their order; and lyrics of
  no words are none.
- **3 seconds.** A source that takes longer, throws or rejects counts as
  out of reach for that track: the lyrics panel says so, and MixMusic
  asks the sources after it. While it answers for a track, MixMusic
  doesn't ask it again for that one: `api.catalog.lyrics` of the track,
  inside `get`, has the other sources' lyrics.
- **The credit.** Under its lyrics, "lyrics from <credit>", or its name
  when it gives no credit, as the catalogue's terms ask. Lyrics with a
  `sourceUrl` link the credit to it; with `by`, and `byUrl`, they credit
  who gave them to the catalogue too: "lyrics from <credit> · submitted by
  <by>". Addresses that aren't `http` or `https` are left out.
- **Away.** `addSource` returns the function that takes the source away;
  it goes too as the plugin stops.

### Lighting your devices with OpenRGB

[OpenRGB](https://openrgb.org) lights the keyboards, mice, fans and LED
strips of a computer from one program, and runs an SDK server on this
computer, which other programs ask to set the colours. **MixMusic itself
sends nothing to OpenRGB.** It has no OpenRGB support of its own: it gives
plugins what they need to do it, and the
[OpenRGB lighting](../community/plugins/openrgb/index.ts) plugin of this
repository, a small example of that, lights your devices in the accent
colour of the cover, beating with the bass.

What a plugin reads for that:

- **The colour.** `api.ui.theme().accent` is the theme's accent. It is the
  cover's while Settings › Appearance takes the accent from the artwork, and
  it changes when the track does, perhaps a moment after `trackchange`: read
  it again as you set the lights, as the example plugin does twice a second.
  The theme nudges the cover's colour so that text on it stays readable, so
  it is close to the cover's colour, not its exact pixels.
- **The bass.** `api.player.analyser()` gives the same reading as the
  visualizer's, at any rate you ask for it: read it from a `setInterval` of
  33 milliseconds for about 30 readings a second. The lowest bins, 0 to 2, of
  `getByteFrequencyData`, hold what is below 500 Hz.
- **A connection to OpenRGB.** `api.net.connect(host, port)` opens a TCP
  socket and gives a promise of an object with `write(data)`, which takes a
  string or a `Uint8Array`, `read(length)`, which gives exactly that many
  bytes as a `Uint8Array`, and `close()`. `host` is `"localhost"`,
  `"127.0.0.1"` or `"::1"`: any other rejects, so a plugin reaches the apps
  of this computer and no other computer. **MixMusic asks you, per port.**
  The first time a plugin connects to a port, a window says so ("OpenRGB
  lighting wants to connect to port 6742 on this computer") with **Allow**
  and **Don't allow**, and `connect` waits for the answer, up to the minute
  a call of the API takes. The answer is kept for that plugin and that port:
  allowed, it connects without asking; refused, `connect` rejects at once
  with an error whose message starts "not allowed", and the plugin isn't
  asked again until you take the answer back in [Settings ›
  Plugins](settings.md#plugins) (Escape refuses too). Removing the plugin
  forgets its answers. A plugin keeps
  8 sockets open, each read or write waits 10 seconds at most, and they
  close as the plugin stops. The plugin says `localnetwork` in its
  `permissions`.

```js
const socket = await api.net.connect("localhost", 6742); // OpenRGB's SDK server
await socket.write(new Uint8Array([79, 82, 71, 66 /* "ORGB", then the rest of a packet */]));
const header = await socket.read(16);
```

To try the example plugin, start OpenRGB's server, in its SDK Server tab
with **Start Server**, and enable the plugin in
[Settings › Plugins](settings.md#plugins). It speaks version 3 of OpenRGB's
protocol, that of OpenRGB 0.7 and later, finds every device with LEDs, and
sets them all to one colour about 30 times a second while a track plays,
dimmer between beats; when OpenRGB isn't running, it asks again every 5
seconds. If you don't allow it, it logs that once and stops trying. It leaves the lights as they were last set when you disable it:
choose a profile in OpenRGB to take them back. It sends OpenRGB the colour
and the level of the bass, and nothing else: no title, no artist, no cover.

### Lyrics translators

A plugin may translate lyrics, with a service its user brings a key to, such
as DeepL or an AI, or with none. MixMusic ships no translation service and
sends the lyrics nowhere itself: a plugin that translates sees them, and
what it does with them is its own. It declares the `lyrics` permission, and
`network` when it asks a service on the internet:

```js
api.lyrics.addTranslator({
  id: "service",
  name: "Service",
  async translate(lines, query) {
    const key = await api.storage.get("key"); // the user's own, kept by the plugin
    const res = await fetch("https://translate.example/v1/translate", {
      method: "POST",
      headers: { Authorization: `Bearer ${key}`, "Content-Type": "application/json" },
      body: JSON.stringify({ text: lines, from: query.from, to: query.to }),
    });
    if (!res.ok) throw new Error(`the service answered ${res.status}`);
    return (await res.json()).translations;
  },
});
```

- **Where it shows.** Settings › Playback › Lyrics has a **Translate with**
  row once a plugin has added a translator: Unison, as before and by
  default, or "name (plugin name)", Service (My Plugin) here. Until a plugin
  adds one the row isn't there, and nothing is asked of any plugin. The
  choice keeps while the plugin is off, and Unison translates then.
- **When it's asked.** Only while it is the one chosen and Translate is on
  above the lyrics, as for Unison's translation: the lines of the track
  that plays, once for each song and language. The answer is kept on disk
  for the track, apart from Unison's and other translators', so a song is
  translated once; try again, beside a failed translation, asks again. It
  is asked beside the audio, never on the thread that plays it.
- **What it's asked.** `translate(lines, query)` gets up to 40 lines at a
  time, none of them blank, and `query`: `from`, the language of the
  lyrics, as `"ja"`, when MixMusic knows it; `to`, the language to translate
  into, as `"en"` or `"zh-Hant"`; and the track's `title` and first
  `artist`, for a translator that goes by the song's sense. No video ID, nor
  anything else of the track. The next lines of a long song come in later
  calls, one at a time.
- **What it answers.** One translation for each line, in the same order,
  as an array of strings, or a promise of one. A line it answers as it was
  needs no translation, and shows alone.
- **20 seconds.** A call that takes longer, throws, rejects, or answers
  another number of lines fails the translation. The lyrics show as they
  are, with a note that names the translator and its plugin, and why:
  "Service (My Plugin) couldn't translate the lyrics: the service answered
  456", with try again.
- **Away.** `addTranslator` returns the function that takes the translator
  away; it goes too as the plugin stops.

The community's [Pseudo
Translator](https://github.com/fzn0x/mixmusic/tree/main/community/plugins/pseudo-translator)
shows the hook with a pseudo-language that needs no service or key.

## Try it

1. In [Settings › Plugins](settings.md#plugins), choose **open plugins
   folder** and put your plugin's folder there, named after its `id`.
2. Choose **reload**, then enable it. A plugin that fails to start says why,
   in a notice and in the list; reload tries it again.

## Share it

[community/README.md](../community/README.md) tells how to add your plugin to
the community registry, from which everyone can
[install it](marketplace.md#install-and-enable-a-plugin).
