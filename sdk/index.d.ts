// Types of the MixMusic plugin API, version 2, for plugin authors: that of
// MixMusic's own interface, which a plugin declares with "api": 2 in its
// plugin.json.
//
// A plugin's module exports a default function that MixMusic calls with the
// API when the user enables the plugin. It may return a function, which
// MixMusic calls when the plugin is disabled, updated or removed, and as
// MixMusic quits:
//
//   import type { MixMusicAPI } from "./sdk";
//
//   export default function activate(api: MixMusicAPI) {
//     const off = api.player.on("trackchange", () => console.log(api.player.state().track?.title));
//     return off;
//   }
//
// MixMusic runs the JavaScript a plugin's TypeScript compiles to.
// Everything a plugin adds through the API (sidebar items, pages, track
// actions, widgets, commands, sources and translators of lyrics,
// sources of playlists, sources of music, and listeners) is removed for it when it stops, and its timers stop. See
// docs/plugins.md.

/**
 * A service tracks come from; "local" is a mix made in MixMusic, "file" the music on this computer and "server" the
 * user's music server. A source of music a plugin adds is "<plugin id>.<source id>", as "hifi.music".
 */
export type Source = "youtube" | "spotify" | "local" | "file" | "server" | `${string}.${string}`;

export interface Image {
  url: string;
  width?: number;
  height?: number;
}

/** A link to an artist or an album; id is set when the service has a page for it. */
export interface Ref {
  id?: string;
  name: string;
}

/**
 * A track. Its id starts with its service: "yt:" for YouTube Music, "sp:" for Spotify, and the source's own, as
 * "hifi.music:", for a source of music a plugin adds, its service's own ID after the colon.
 */
export interface Track {
  id: string;
  source: Source;
  title: string;
  artists: Ref[];
  album?: Ref | null;
  durationMs: number;
  artwork: Image[];
  explicit?: boolean;
  video?: boolean;
  url?: string;
  /** Set for a podcast's episode; its artists then name its show. */
  episode?: Episode;
}

/** What a podcast's episode has besides a track's. */
export interface Episode {
  /** The show; id is set when the service has a page for it. */
  show: Ref;
  /** The day it came out, as 2026-10-30, or its month or year alone. */
  released?: string;
  /** Where the user left it on its service, signed in, and whether they heard it all. */
  resumeMs?: number;
  played?: boolean;
}

export interface Album {
  id: string;
  source: Source;
  title: string;
  artists: Ref[];
  kind?: "album" | "single" | "ep";
  year?: string;
  artwork: Image[];
  trackCount?: number;
  tracks: Track[];
  url?: string;
}

export interface Artist {
  id: string;
  source: Source;
  name: string;
  artwork: Image[];
  subtitle?: string;
  description?: string;
  topTracks: Track[];
  albums: Album[];
  singles: Album[];
  related: Ref[];
  url?: string;
  /** The ID of the playlist of all the artist's songs, where their service has one, as YouTube Music does: `catalog.playlist` reads it. */
  songsId?: string;
}

export interface Playlist {
  id: string;
  source: Source;
  title: string;
  description?: string;
  owner?: string;
  artwork: Image[];
  trackCount?: number;
  tracks: Track[];
  editable?: boolean;
  url?: string;
  saved?: boolean;
  deletable?: boolean;
  /** Set for a playlist the user made on its service, not one they saved or collaborate on. */
  mine?: boolean;
  /** Set for a playlist others than its owner add to. */
  collaborative?: boolean;
  /** Who may open the playlist, where its service tells. */
  privacy?: "public" | "unlisted" | "private";
}

export interface SearchResults {
  tracks: Track[];
  /** Videos of YouTube that aren't songs, as DJ sets and live recordings; YouTube Music's only. */
  videos: Track[];
  albums: Album[];
  artists: Artist[];
  playlists: Playlist[];
}

export interface SearchResponse {
  youtube: SearchResults;
  spotify: SearchResults;
  spotifySignedIn: boolean;
  errors: string[];
}

export interface Lyrics {
  synced: boolean;
  instrumental?: boolean;
  /**
   * Lines of the lyrics; timeMs is when a line is sung, when synced. Lines
   * synced word by word have their words too, each sung from startMs to
   * endMs, in the order they come in text.
   */
  lines: {
    timeMs: number;
    text: string;
    words?: { text: string; startMs: number; endMs: number }[];
    /**
     * The id of the line's singer, one of singers, in lyrics sung by more
     * than one that tell who sings each line, as a duet's.
     */
    singer?: string;
    /**
     * The line's background vocals, which text and words hold too, each
     * where it comes, in parentheses: each with its text as text has it,
     * and its words, as words has them, where they're timed.
     */
    background?: {
      text: string;
      words?: { text: string; startMs: number; endMs: number }[];
    }[];
  }[];
  /**
   * The singers of lyrics sung by more than one that tell who sings each
   * line, in the order the lyrics name them: each with the id lines name,
   * its kind ("person", "group", "character" or "other"), and its name,
   * when the lyrics give it.
   */
  singers?: { id: string; kind?: string; name?: string }[];
  source: string;
  /**
   * The address of the source, for sources whose licence asks apps that
   * show their lyrics to credit them with it, as Unison's does: its page
   * of the song.
   */
  sourceUrl?: string;
  /**
   * Who gave the lyrics to their source, for sources that ask apps to
   * credit them too, as Unison does. A plugin that shows Unison's lyrics
   * credits both, linked: "Lyrics from Unison · submitted by <by>", with
   * Unison linked to sourceUrl and the name to byUrl.
   */
  by?: string;
  /** The address of by's page on the source, when it has one. */
  byUrl?: string;
  /** The language of the lyrics, as "ja", when known. */
  language?: string;
  /** Embedded line-aligned translation and/or romanization carried by the lyrics source. */
  translation?: {
    from?: string;
    to?: string;
    lines: { text?: string; romanized?: string }[];
  };
  /**
   * Why the lyrics don't show as their source has them, as synced lyrics
   * of a song shown without their times with a longer music video of it.
   */
  note?: string;
  /**
   * How far the lyrics show moved, in milliseconds: earlier above 0, as an
   * LRC [offset:] tag moves them, later below. It is the timing the user
   * gave this song's lyrics, above them, and Settings' Lyrics timing of
   * every song, added. The line sung is the last whose timeMs is at most
   * positionMs + offsetMs; at another speed, Settings' part grows with it.
   */
  offsetMs: number;
}

/**
 * What a source of lyrics a plugin adds is asked for: the title and first
 * artist MixMusic looks the lyrics up by (the track's title without what
 * YouTube adds, as "(Official Video)", or those the listener typed in
 * Search by title and artist…), with the track's album, length and IDs
 * where they're known.
 */
export interface LyricsQuery {
  title: string;
  artist: string;
  album?: string;
  durationMs: number;
  /** The recording's International Standard Recording Code, where its service gives one, as Spotify does. Not set for a search. */
  isrc?: string;
  /** The ID of the track's recording on YouTube: its own, or the one matched to it. Not set for a search. */
  videoId?: string;
  /** A Spotify track's ID. Not set for a search. */
  spotifyId?: string;
}

/**
 * Lyrics a plugin's source of lyrics gives: synced, each line with the
 * time it's sung at, in milliseconds, and its words timed too where they
 * are, or plain. MixMusic holds them to what its own sources give: they
 * count as synced only when two lines or more have different times, the
 * words of a line stay timed only when its text holds them in their order,
 * and lyrics of no words are none.
 */
export interface SourceLyrics {
  synced?: boolean;
  /** Set for a track that has no words. */
  instrumental?: boolean;
  lines: {
    timeMs?: number;
    text: string;
    words?: { text: string; startMs: number; endMs: number }[];
  }[];
  /** The page of the song on the source, which the credit links to, where its terms ask for it. */
  sourceUrl?: string;
  /** Who gave the lyrics to the source, which the credit names, where its terms ask for it: "lyrics from <credit> · submitted by <by>". */
  by?: string;
  /** The address of by's page on the source. */
  byUrl?: string;
  /** The language of the lyrics, as "ja", when the source tells it. */
  language?: string;
  /** A translation and/or romanization, a line for each line of lyrics. */
  translation?: Lyrics["translation"];
}

/** What a source of lyrics a plugin adds answers: lyrics, their text (LRC, enhanced LRC, TTML or plain text), or null for a track it has none of. */
export type SourceAnswer = SourceLyrics | string | null | undefined;

/** A source of lyrics a plugin adds (api.lyrics.addSource). */
export interface LyricsSource {
  /** Lowercase letters, digits and dashes, unique among the plugin's sources. */
  id: string;
  /** Its name, which Settings › Playback › Lyrics sources and the lyrics panel show beside the plugin's: "name (plugin name)". At most 60 characters. */
  name: string;
  /** What the lyrics it finds are credited to, "lyrics from <credit>", as its terms ask; name when not given. At most 60 characters. */
  credit?: string;
  /** Finds the lyrics of track, which query names. It gets 3 seconds: one that throws, rejects or takes longer counts as out of reach for that track. */
  get(track: Track, query: LyricsQuery): SourceAnswer | Promise<SourceAnswer>;
}

/**
 * A playlist a source of playlists a plugin adds is asked to read: one of Spotify's whose tracks Spotify shows
 * apps none of, as one someone else made, which the user copies into a mix.
 */
export interface PlaylistQuery {
  /** Its ID in MixMusic, as "sp:37i9dQZF1DXcBWIGoYBM5M": its service's own follows the colon. */
  id: string;
  /** Its service: "spotify". */
  source: Source;
  /** Its link, as "https://open.spotify.com/playlist/37i9dQZF1DXcBWIGoYBM5M". */
  url: string;
  /** Its name, who made it and how many tracks it has, as its service tells, where MixMusic knows them: not of a link pasted while signed out of Spotify. */
  title?: string;
  owner?: string;
  trackCount?: number;
}

/**
 * A song of a playlist a source of playlists reads, as a list's file names it. A song that carries its Spotify
 * track's ID and its title comes as that track, without a search; one of a video's ID, as that video; the others
 * are looked for in the library, then on YouTube Music, by their title, artists and length.
 */
export interface PlaylistSong {
  title: string;
  /** Its artists' names, the first first. */
  artists?: string[];
  album?: string;
  durationMs?: number;
  /** Its International Standard Recording Code, as "GBAYE0601498". */
  isrc?: string;
  /** Its Spotify track's ID, 22 letters and digits, as "4uLU6hMCjMI75M1A2tKUQC". */
  spotifyId?: string;
  /** Its YouTube video's ID, 11 characters, as "dQw4w9WgXcQ". */
  videoId?: string;
}

/** What a source of playlists answers: the playlist it read, or null for one it can't read. */
export interface SourcePlaylist {
  /** Its name, which the new mix takes: the query's title when left out. */
  title?: string;
  /** Its songs, in its order: MixMusic imports 20,000 at most. */
  tracks: PlaylistSong[];
  /** How many tracks its service says it has, when it may be more than tracks holds, as when some can't play: the import says how many weren't read. The query's trackCount when left out. */
  total?: number;
}

/** A source of playlists a plugin adds (api.playlists.addSource). */
export interface PlaylistSource {
  /** Lowercase letters, digits and dashes, unique among the plugin's sources. */
  id: string;
  /**
   * Reads the songs of the playlist query names, with the source as this, or answers null for one it can't read,
   * as one of another service. It gets 2 minutes: one that throws, rejects or takes longer fails, and MixMusic asks
   * the sources after it.
   */
  read(query: PlaylistQuery): SourcePlaylist | null | undefined | Promise<SourcePlaylist | null | undefined>;
}

/** A link to an artist or an album of a source of music a plugin adds: its service's own ID and its name, or its name alone. */
export type MusicRef = string | { id?: string; name: string };

/** Artwork a source of music gives: its sizes, or one https address alone. Addresses that aren't https are left out. */
export type MusicArtwork = string | Image[];

/**
 * A track a source of music a plugin adds answers with, by its service's own ID: MixMusic gives it its source's,
 * "<plugin id>.<source id>:<id>", which comes back to the source wherever the track is kept. One of no id or no title is
 * left out.
 */
export interface MusicTrack {
  id: string;
  title: string;
  /** Its artists, the first first; their ids link to the source's artists, where it has an artist function. */
  artists?: MusicRef[];
  /** Its album; the id links to the source's album, where it has an album function. */
  album?: MusicRef | null;
  durationMs?: number;
  artwork?: MusicArtwork;
  explicit?: boolean;
  /** Its https address on its service's website. */
  url?: string;
  /** Its International Standard Recording Code, as "GBAYE0601498", which finds its recording on YouTube Music. */
  isrc?: string;
  trackNumber?: number;
  discNumber?: number;
  year?: string | number;
}

/** An album a source of music answers with; its tracks on its page, none in a list. */
export interface MusicAlbum {
  id: string;
  title: string;
  artists?: MusicRef[];
  kind?: "album" | "single" | "ep";
  year?: string | number;
  artwork?: MusicArtwork;
  trackCount?: number;
  tracks?: MusicTrack[];
  url?: string;
  explicit?: boolean;
}

/** An artist a source of music answers with; their songs and albums on their page, none in a list. */
export interface MusicArtist {
  id: string;
  name: string;
  artwork?: MusicArtwork;
  subtitle?: string;
  description?: string;
  topTracks?: MusicTrack[];
  albums?: MusicAlbum[];
  singles?: MusicAlbum[];
  url?: string;
}

/** A playlist a source of music answers with; its tracks on its page, 20,000 at most, none in a list. */
export interface MusicPlaylist {
  id: string;
  title: string;
  description?: string;
  owner?: string;
  artwork?: MusicArtwork;
  trackCount?: number;
  tracks?: MusicTrack[];
  url?: string;
}

/** What a source of music found: 100 of each kind at most. Albums, artists and playlists show where it reads them. */
export interface MusicResults {
  tracks?: MusicTrack[];
  albums?: MusicAlbum[];
  artists?: MusicArtist[];
  playlists?: MusicPlaylist[];
}

/**
 * Where the audio of a track is: an https address, which MixMusic fetches with the headers given and plays in its
 * engine, so that the equalizer, crossfades, Even loudness, the visualizer and the offline cache work. FLAC, WAV, MP3,
 * Opus and Vorbis in Ogg, AAC in MP4, and VOD HLS playlists (.m3u8 of fragmented MP4, MP3 or ADTS segments) play;
 * encrypted playlists and audio under DRM don't.
 */
export interface MusicStream {
  url: string;
  /** Headers of its requests, as a sign-in: MixMusic sets Range and how the audio comes itself. */
  headers?: Record<string, string>;
  /** What Track info tells of it: its kind, as "flac", its bitrate in kbit/s and its sample rate in Hz. */
  format?: string;
  bitrate?: number;
  sampleRate?: number;
  /** When true, MixMusic does not keep the track's audio in the offline cache, for services whose terms forbid offline copies. */
  noCache?: boolean;
}

/** An answer of a source of music, at once or as a promise: null for none. */
export type MusicAnswer<T> = T | null | undefined | Promise<T | null | undefined>;

/**
 * A source of music a plugin adds (api.music.addSource): a service's search, albums, artists, playlists and the audio of
 * its tracks, by the service's own IDs. Each function is called with the source as this, and may throw, or reject, with
 * why it can't answer, which MixMusic shows, naming the source and its plugin. Search, album, artist and stream get 30
 * seconds, playlist 2 minutes.
 */
export interface MusicSource {
  /** Lowercase letters, digits and dashes, unique among the plugin's sources. */
  id: string;
  /** Its name, as its service's, which search and Track info show: at most 60 characters. */
  name: string;
  /** The SVG of its 24×24 icon, drawn in currentColor, beside its section of search. */
  icon?: string;
  /** Finds its songs, albums, artists and playlists. */
  search(query: string): MusicAnswer<MusicResults>;
  /** Reads the album of the service's own ID, with its tracks: without this function, the source's albums link nowhere. */
  album?(id: string): MusicAnswer<MusicAlbum>;
  /** Reads the artist of the service's own ID, with their songs and albums. */
  artist?(id: string): MusicAnswer<MusicArtist>;
  /** Reads the playlist of the service's own ID, with its tracks. */
  playlist?(id: string): MusicAnswer<MusicPlaylist>;
  /**
   * Finds the audio of the track of the service's own ID, which plays, as MixMusic has it: null for one it gives none
   * of, as one its service keeps under DRM, which plays from its recording on YouTube Music, found by its title,
   * artists, length and ISRC. Without this function, every track of the source plays so.
   */
  stream?(id: string, track: Track): MusicAnswer<MusicStream>;
}

/**
 * What a translator of lyrics a plugin adds is told besides the lines it
 * translates.
 */
export interface TranslatorQuery {
  /** The language the lyrics are in, as "ja", when MixMusic knows it. */
  from?: string;
  /** The language to translate them into, as "en" or "zh-Hant". */
  to: string;
  /** The track's title, for a translator that goes by the song's sense. */
  title: string;
  /** The track's first artist. */
  artist?: string;
}

/** A translator of lyrics a plugin adds (api.lyrics.addTranslator). */
export interface LyricsTranslator {
  /** Lowercase letters, digits and dashes, unique among the plugin's translators. */
  id: string;
  /** Its name, which Settings › Playback › Lyrics › Translate with and the lyrics panel show beside the plugin's: "name (plugin name)". At most 60 characters. */
  name: string;
  /**
   * Translates lines of lyrics, up to 40 at a time, none of them blank: the
   * rest of the song's lines come in the calls after, one at a time. It
   * answers one translation for each line, in the same order, as an array,
   * or a promise of one. One that throws, rejects, answers another number
   * of lines or takes longer than 20 seconds fails the translation: the
   * lyrics panel says so, naming the translator and its plugin. A line it
   * answers as it was needs no translation and shows alone. MixMusic asks
   * only while the user chose this translator and Translate is on above
   * the lyrics, and keeps what it answers for the track.
   */
  translate(lines: string[], query: TranslatorQuery): string[] | Promise<string[]>;
}

export interface PlayerSnapshot {
  track: Track | null;
  playing: boolean;
  positionMs: number;
  durationMs: number;
  /** From 0 to 1. */
  volume: number;
  shuffle: boolean;
  repeat: "off" | "all" | "one";
  queue: Track[];
  /** The position of the current track in the queue, or -1. */
  index: number;
  /** The speed the current track plays at, at its own pitch: 1 is its own speed, 1.25 a quarter faster. Under a sound mood that moves the pitch with the tempo, as Slowed + reverb or Nightcore, it is the rate heard: the speed set times the mood's, 0.85 for Slowed + reverb at 1×. positionMs and durationMs are the track's own time, which moves on at this speed. Tracks Spotify plays, and live streams, are always at 1. */
  speed: number;
  /** True while a private session keeps what plays out of the user's history and the services that keep one: a plugin that logs or sends plays leaves them out meanwhile, as MixMusic does. */
  private: boolean;
  /** How many semitones the current track plays above its own pitch, as heard, below 0 under it: the pitch set in Settings › Playback › Speed, which songs play at; with Keep the pitch off, what their speed adds to it, as a record's speed moves its pitch; or under a sound mood, its pitch, -2.81 for Slowed + reverb. Podcasts' episodes, and the tracks Spotify and cast devices play, are always at 0. */
  pitch: number;
}

/** What plugins may hear of the player. */
export type PlayerEvent = "trackchange" | "statechange" | "progress" | "queuechange";

/** Plugins' render functions may return a cleanup function. */
export type Cleanup = void | (() => void);

/** What pages and widgets show: elements, which api.ui's functions make, or plain objects of their shape. null, undefined and false show nothing, and arrays are flattened. */
export type Element =
  | { type: "text"; text: string; tone?: "muted" | "accent" | "danger"; size?: "small" | "body" | "subtitle" | "title" }
  | { type: "heading"; text: string }
  | { type: "button"; label: string; onClick?: () => void; primary?: boolean }
  | { type: "link"; label: string; onClick?: () => void; path?: string }
  | { type: "tiles"; children: Children }
  | { type: "tile"; title: string; onClick?: () => void; tone?: number; caption?: string }
  | { type: "row" | "column"; children: Children; gap?: number }
  | { type: "toggle"; label: string; on: boolean; onChange?: (on: boolean) => void }
  | { type: "input"; placeholder?: string; value?: string; password?: boolean; onSubmit?: (text: string) => void }
  | { type: "image"; url: string; size?: number; round?: boolean }
  | { type: "spacer"; size: number }
  | { type: "canvas"; width?: number; height?: number; animate?: boolean; draw(ctx: Context2D, width: number, height: number): void };

export type Children = Element | string | null | undefined | false | Children[];

/** The view a page or a widget renders into: set replaces what it shows. */
export interface View {
  set(...elements: Children[]): void;
  clear(): void;
}

/** The part of the web's CanvasRenderingContext2D a canvas draws with; sizes are in the interface's units, as CSS pixels. */
export interface Context2D {
  readonly canvas: { readonly width: number; readonly height: number };
  fillStyle: string;
  strokeStyle: string;
  lineWidth: number;
  lineCap: string;
  globalAlpha: number;
  save(): void;
  restore(): void;
  translate(x: number, y: number): void;
  rotate(angle: number): void;
  scale(x: number, y: number): void;
  transform(a: number, b: number, c: number, d: number, e: number, f: number): void;
  setTransform(a: number, b: number, c: number, d: number, e: number, f: number): void;
  resetTransform(): void;
  beginPath(): void;
  moveTo(x: number, y: number): void;
  lineTo(x: number, y: number): void;
  arc(x: number, y: number, radius: number, startAngle: number, endAngle: number, counterclockwise?: boolean): void;
  rect(x: number, y: number, width: number, height: number): void;
  quadraticCurveTo(cpx: number, cpy: number, x: number, y: number): void;
  bezierCurveTo(cp1x: number, cp1y: number, cp2x: number, cp2y: number, x: number, y: number): void;
  closePath(): void;
  stroke(): void;
  fill(): void;
  fillRect(x: number, y: number, width: number, height: number): void;
  strokeRect(x: number, y: number, width: number, height: number): void;
  /** Clearing the whole canvas drops what was drawn before; every frame starts clear. */
  clearRect(x: number, y: number, width: number, height: number): void;
}

/** The reading methods and properties of the web's AnalyserNode, of what MixMusic's own player plays. */
export interface Analyser {
  readonly fftSize: number;
  readonly frequencyBinCount: number;
  readonly minDecibels: number;
  readonly maxDecibels: number;
  readonly smoothingTimeConstant: number;
  getByteFrequencyData(array: Uint8Array): void;
  getFloatFrequencyData(array: Float32Array): void;
  getByteTimeDomainData(array: Uint8Array): void;
  getFloatTimeDomainData(array: Float32Array): void;
}

/** A TCP connection to an app on this computer, from api.net.connect. */
export interface Socket {
  /** Sends the data, as UTF-8 for a string. Rejects when the connection is gone or the other end doesn't take it in 10 seconds. */
  write(data: string | Uint8Array): Promise<void>;
  /** Reads exactly length bytes, 1 MB at most. Rejects when the connection ends first, or when they don't come in 10 seconds. */
  read(length: number): Promise<Uint8Array>;
  /** Closes the connection. It closes as the plugin stops too. */
  close(): void;
}

/** The colours of the theme, as CSS hex. */
export interface Theme {
  accent: string;
  accentText: string;
  text: string;
  muted: string;
  background: string;
  surface: string;
  tiles: [string, string, string, string];
  tileText: string;
  dark: boolean;
}

/**
 * A song's own short clip, as Spotify's Canvas, which loops muted in place of its cover on the now playing page,
 * cut to fill the square: an MP4 (H.264 plays everywhere, HEVC where the system's web view plays it) or a WebM, of
 * 24 MB at most. Give its url or its file.
 */
export interface Clip {
  /** Its https address, which MixMusic fetches whole once, then keeps. */
  url?: string;
  /** In place of url: a file of the plugin's own folder, as "clips/loop.mp4", which plugin.json's files list. */
  file?: string;
  /** Its type, by the extension of url or file when left out: WebM for ".webm", else MP4. */
  type?: "video/mp4" | "video/webm";
}

/** The album whose own clip album asks for: the track that plays, as its album's clip is looked for by it. */
export interface AlbumClipQuery {
  title: string;
  /** Every artist of the track. */
  artists: string[];
  /** Its album's name, "" for a single. */
  album: string;
  /** Its length in milliseconds, 0 when unknown. */
  length: number;
}

/**
 * A rendition of an album's own clip, a short video that loops muted in place of its cover: an MP4 at an https
 * address, which MixMusic fetches whole once, then keeps. MixMusic takes the narrowest H.264 rendition as wide as
 * the sleeve of at most 3 Mbps, else the widest of those, and HEVC only when none is H.264.
 */
export interface AlbumClipRendition {
  /** Its https address. */
  url: string;
  /** Its type: "video/mp4", which is all MixMusic plays here. */
  type?: "video/mp4";
  /**
   * "avc1", "avc3", "h264" or "H.264" for H.264, which a missing codec is, "hvc1", "hev1", "hevc", "h265" or
   * "H.265" for HEVC, as RFC 6381 writes them, with their parameters, as "avc1.64001f". Case doesn't matter. A
   * rendition in another codec, or not at an https address, is left out; the answer fails only when none is usable.
   * Apple's web views play HEVC only as "hvc1", and MixMusic leaves "hev1" there.
   */
  codec?:
    | "avc1" | "avc3" | "h264" | "H.264" | "hvc1" | "hev1" | "hevc" | "h265" | "H.265"
    | `avc1.${string}` | `avc3.${string}` | `hvc1.${string}` | `hev1.${string}`;
  /** In pixels. */
  width?: number;
  height?: number;
  /** In bits a second. */
  bitrate?: number;
}

/** A source of songs' own clips, albums' or both, which api.clips.addSource adds. At least one of clip and album. */
export interface ClipSource {
  /** Lowercase letters, digits and dashes, unique among the plugin's sources. */
  id: string;
  /**
   * The clip of the song track, the one that plays, or null when it has none: MixMusic asks once a song, keeps
   * the answer until "Find the moving cover again" or the plugin's next version, and waits 30 seconds at most.
   * Throw, or reject, when it can't tell, as when the service is down: after 3 failures in a row, MixMusic stops
   * asking the source until the plugin starts again, and Settings says why. It's called with the source as this.
   */
  clip?(track: Track): Clip | null | undefined | Promise<Clip | null | undefined>;
  /**
   * The renditions of the clip of the album query names, one or a list, or null when it has none, asked once
   * an album, after the song's own clip, and kept and failing as clip is. Only a track of an album or a single
   * asks, never a podcast's episode, nor while Show moving covers or plugins' clips are off, data saver is on,
   * the connection is metered or the computer is offline. It's called with the source as this.
   */
  album?(
    query: AlbumClipQuery,
  ): AlbumClipRendition | AlbumClipRendition[] | null | undefined | Promise<AlbumClipRendition | AlbumClipRendition[] | null | undefined>;
}

export interface MixMusicAPI {
  /** MixMusic's version. */
  readonly version: string;
  /** The plugin's own id. */
  readonly plugin: string;

  player: {
    state(): PlayerSnapshot;
    play(): Promise<void>;
    pause(): Promise<void>;
    toggle(): Promise<void>;
    /** Skips to the next track, as Next does: past the songs the user dislikes, while Settings › Playback skips them. */
    next(): Promise<void>;
    previous(): Promise<void>;
    seek(positionMs: number): Promise<void>;
    /** From 0 to 1. */
    setVolume(volume: number): void;
    /** Replaces the queue with tracks and plays the one at start. */
    playTracks(tracks: Track[], start?: number): Promise<void>;
    /** Puts tracks right after the current one. */
    playNext(tracks: Track[]): void;
    /** Adds tracks at the end of the queue. */
    enqueue(tracks: Track[]): void;
    /** Listens to the player; returns the function that stops listening. */
    on(event: PlayerEvent, listener: () => void): () => void;
    /** The analyser of MixMusic's own player, of fftSize 256: silence while it plays nothing. Spotify's audio, played on a Spotify Connect device, does not reach it. */
    analyser(): Analyser;
  };

  catalog: {
    /** Searches YouTube Music, and Spotify when the user signed in. */
    search(query: string): Promise<SearchResponse>;
    album(id: string): Promise<Album>;
    artist(id: string): Promise<Artist>;
    playlist(id: string): Promise<Playlist>;
    /** Tracks like the one given. While Settings › Playback skips the songs the user dislikes, it leaves them out. */
    radio(track: Track): Promise<Track[]>;
    lyrics(track: Track): Promise<Lyrics>;
  };

  lyrics: {
    /**
     * Adds a source of lyrics, which MixMusic asks as it asks its own: it
     * joins Settings › Playback › Lyrics sources after them, where the user
     * can move it or switch it off, and keeps its place while the plugin is
     * off. It learns every track it's asked about. Returns the function
     * that takes it away; it goes too as the plugin stops.
     */
    addSource(source: LyricsSource): () => void;
    /**
     * Adds a translator of lyrics. MixMusic sends the lyrics nowhere
     * itself and ships no translation service: the user chooses the
     * translator in Settings › Playback › Lyrics › Translate with, in
     * place of Unison, and only then, while Translate is on above the
     * lyrics, are the lines of the track that plays sent to it. It sees
     * them, so declare the `lyrics` permission; a key the user gives it
     * can be kept with api.storage. Returns the function that takes it
     * away; it goes too as the plugin stops.
     */
    addTranslator(translator: LyricsTranslator): () => void;
  };

  library: {
    isLiked(trackId: string): boolean;
    /** Liking a disliked track takes the dislike back. */
    setLiked(track: Track, liked: boolean): Promise<void>;
    isDisliked(trackId: string): boolean;
    /** Dislikes a track, or takes the dislike back: a track is liked or disliked, not both. MixMusic keeps the dislike, and sends a YouTube Music track's there when the user signed in. While Settings › Playback skips the songs the user dislikes, the queue passes over the track, and moves on from it at once when it plays. */
    setDisliked(track: Track, disliked: boolean): Promise<void>;
    /** The playlists made in MixMusic, without their tracks, in the order the user sorted them in Library › Mixes, those they pinned first. */
    mixes(): Playlist[];
    createMix(title: string, tracks?: Track[]): Promise<Playlist>;
  };

  /**
   * Sources of music beside MixMusic's own, as a service its code leaves out, which the plugin reaches with its user's
   * own keys: their tracks go wherever a track goes, the queue, mixes, likes and the history.
   */
  music: {
    /**
     * Adds a source of music: search shows a section of what it finds, its albums, artists and playlists open as
     * pages, and its tracks play in MixMusic's engine from the streams it gives. Returns the function that takes it
     * away; it goes too as the plugin stops, and its tracks wait for it to run again.
     */
    addSource(source: MusicSource): () => void;
  };

  /**
   * Playlists MixMusic can't read itself, as one someone else made on Spotify, which Spotify shows apps none of the
   * tracks of: the user copies them into a mix from their page, or their link, through the sources plugins add.
   */
  playlists: {
    /** Adds a source of playlists, asked after those added before it, until one reads the playlist. Returns the function that takes it away; it goes too as the plugin stops. */
    addSource(source: PlaylistSource): () => void;
  };

  ui: {
    toast(message: string, options?: { tone?: "info" | "error" | "success" }): void;
    /** Shows a page of the app, as "/search?q=jazz" or "/plugin/<id>/<page>". */
    navigate(path: string): void;
    /** Adds an item to the sidebar, opening one of the plugin's pages. icon is an SVG string of a 24×24 icon drawn in currentColor. */
    addSidebarItem(item: { id: string; label: string; icon?: string; page: string }): () => void;
    /** Adds a page at /plugin/<plugin id>/<name>, rendered into a container. */
    addPage(page: { name: string; title: string; render(view: View): Cleanup }): () => void;
    /** Adds an item to the menu of every track. */
    addTrackAction(action: { id: string; label: string; run(track: Track): void }): () => void;
    /** Adds a section to the now playing page. */
    addWidget(widget: { id: string; title: string; render(view: View): Cleanup }): () => void;
    /** The colours of the theme, which pages and canvases draw in. */
    theme(): Theme;
    text(text: string, options?: { tone?: "muted" | "accent" | "danger"; size?: "small" | "body" | "subtitle" | "title" }): Element;
    heading(text: string): Element;
    button(label: string, onClick: () => void, options?: { primary?: boolean }): Element;
    /** A link that does something, or shows a page of the app, as "/search?q=jazz". */
    link(label: string, target: (() => void) | string): Element;
    tiles(tiles: Children): Element;
    tile(title: string, onClick: () => void, options?: { tone?: number; caption?: string }): Element;
    row(children: Children, options?: { gap?: number }): Element;
    column(children: Children, options?: { gap?: number }): Element;
    /** A switch, which shows on: onChange gets what the user chose, which shows once the view is set again. */
    toggle(label: string, on: boolean, onChange: (on: boolean) => void): Element;
    input(options: { placeholder?: string; value?: string; password?: boolean; onSubmit(text: string): void }): Element;
    image(url: string, options?: { size?: number; round?: boolean }): Element;
    spacer(size: number): Element;
    /** A drawing, which draw makes, at every frame while animate is set, unless the computer asks for less motion. */
    canvas(options: { width?: number; height?: number; animate?: boolean; draw(ctx: Context2D, width: number, height: number): void }): Element;
  };

  /**
   * Songs' own clips, as Spotify's Canvas, and albums' own, which loop muted in place of the cover on the now
   * playing page while Settings › Playback shows moving covers and plugins' clips.
   */
  clips: {
    /** Adds a source of songs' or albums' clips, asked after those added before it, until one gives a clip. */
    addSource(source: ClipSource): () => void;
  };

  /** Reaches the apps that run on this computer, as OpenRGB's server: a plugin that does says "localnetwork" in its manifest's permissions. */
  net: {
    /**
     * Opens a TCP connection to a port of this computer: host is "localhost", "127.0.0.1" or "::1", and any other
     * rejects, so a plugin reaches no other computer this way. A plugin keeps 8 sockets open at most.
     *
     * The first time a plugin connects to a port, MixMusic asks the user, in its window, to allow it or not, and waits
     * for the answer; it keeps the answer for the plugin and the port, until the user takes it back in Settings ›
     * Plugins. A user who refused makes it reject at once, with a message that starts "not allowed".
     */
    connect(host: string, port: number): Promise<Socket>;
  };

  commands: {
    /** Adds a command to the command palette, with an optional shortcut as "Mod+Shift+P" (Mod is Ctrl, or Cmd on macOS). */
    register(command: { id: string; title: string; shortcut?: string; run(): void }): () => void;
  };

  settings: {
    /** The user's settings, read only. */
    get(): Readonly<Record<string, unknown>>;
  };

  /** Values the plugin keeps between runs, up to 1 MB. */
  storage: {
    get(key: string): Promise<string | undefined>;
    set(key: string, value: string): Promise<void>;
    delete(key: string): Promise<void>;
    getJSON<T>(key: string, fallback: T): Promise<T>;
    setJSON(key: string, value: unknown): Promise<void>;
  };

  /**
   * Secrets the plugin keeps between runs in the system's credential store, as MixMusic keeps its own sign-ins: a
   * sign-in to a service, or a key the user brings, which api.storage would keep in a file. Each is a string of 2,560
   * bytes at most, under a key of letters, digits, dots, dashes and underscores, 64 at most, apart from other plugins'.
   * They stay once the plugin is removed, as its storage does, and backups carry none.
   */
  secrets: {
    get(key: string): Promise<string | undefined>;
    set(key: string, value: string): Promise<void>;
    delete(key: string): Promise<void>;
  };

  /** Shows a desktop notification. */
  notify(title: string, body: string): Promise<void>;
  /** Opens a web page in the default browser. */
  openExternal(url: string): Promise<void>;
}

/** The function a plugin's module exports by default. */
export type Activate = (api: MixMusicAPI) => void | (() => void) | Promise<void | (() => void)>;
