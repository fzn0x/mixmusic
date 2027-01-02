# Themes
<!-- docs: group=make order=10 -->

A theme sets the colors, the typefaces and the corners of MixMusic, which
draws everything with them. A theme is a folder:

```
your-theme/
├── theme.json   the manifest: colors, fonts, radius
└── preview.png  optional: an image for the marketplace
```

## Make one

To make one without a text editor, the website's
[Make a theme](https://mixmusic.functionx.dev/make-a-theme/) page starts from
any theme, draws MixMusic in it as you change its colours, typefaces and
corners, tells the contrast of each pair, and gives you its folder as a zip,
or the whole theme as a link. Nothing you make there leaves your browser
until you open it on GitHub yourself, to send it to the marketplace, which
takes a theme once every pair reads at 4.5:1.

The quickest start in MixMusic is the look you wear:
[save it as a theme](look-and-feel.md#save-your-look-as-a-theme), and change
the `theme.json` MixMusic writes, whose `id` starts with `my-`. Or start from
another theme:

1. In Settings › Appearance, choose **open themes folder**.
2. Copy a theme there, for example
   [community/themes/paper-mint](../community/themes/paper-mint), into a folder
   named after its new `id`.
3. Change `id`, `name` and `author`, then the colors.
4. Run **[Reload add-ons](marketplace.md#reload-add-ons)** from the command
   palette (<kbd>Ctrl</kbd> <kbd>K</kbd>) and pick the theme in
   [Settings › Appearance](look-and-feel.md#themes). Themes that fail to load
   are listed there, with the reason.

Every change to `theme.json` shows after a reload.

## theme.json

```json
{
  "id": "your-theme",
  "name": "Your Theme",
  "version": "1.0.0",
  "author": "Your Name",
  "description": "What it looks like, in one sentence.",
  "tags": ["colorful", "minimal"],
  "license": "MIT OR GPL-3.0-only",
  "scheme": "dark",
  "colors": {
    "bg": "#000000",
    "surface": "#0b0b0b",
    "surface-2": "#181818",
    "surface-3": "#272727",
    "border": "rgba(255, 255, 255, 0.16)",
    "text": "#ffffff",
    "text-muted": "#a3a3a3",
    "accent": "#00bde3",
    "accent-text": "#000000",
    "danger": "#ff5a4f",
    "success": "#a4e600",
    "youtube": "#ff4040",
    "spotify": "#1ed760",
    "tile-1": "#00bde3",
    "tile-2": "#e6007e",
    "tile-3": "#a4e600",
    "tile-4": "#ffb000",
    "tile-text": "#000000"
  },
  "fonts": {
    "body": "Selawik, 'Segoe UI', system-ui, sans-serif",
    "display": "Selawik, 'Segoe UI', system-ui, sans-serif"
  },
  "radius": "0px",
  "files": ["theme.json"]
}
```

| Field | |
|---|---|
| `id` | lowercase letters, digits and dashes; the folder's name. One that starts with `my-` is a look somebody saved: the marketplace takes none |
| `name` | up to 60 characters |
| `version` | a semantic version, as `1.2.0`; raise it with every change you publish |
| `scheme` | `dark` or `light`: the controls MixMusic draws, such as switches and sliders, follow it |
| `colors` | every color below, as `#rgb`, `#rrggbb`, `#rrggbbaa`, `rgb()`, `rgba()`, `hsl()`, `oklch()` or `transparent` |
| `fonts` | font-family lists, of which MixMusic uses the first the computer has: `body` for text, `display` for titles and the large lowercase words (the body's when left out). [Typeface](look-and-feel.md#typeface), in Settings, replaces either with a face the user chooses |
| `radius` | the corner radius of tiles and cards in the Tiles layout, as `12px`; smaller things round by 60% of it |
| `tags`, `license`, `basedOn`, `homepage` | what the theme tells of itself: [About the theme](#about-the-theme). You may leave out each of them |
| `preview` | an image of the theme, for the marketplace |
| `files` | every file of the theme: the registry installs exactly these |

### About the theme

These say what kind of theme it is and where it comes from, so that people
can find it and credit goes where it's due. They sit beside `name` and
`author`, never inside `colors`:

| Field | |
|---|---|
| `tags` | up to four of `calm`, `colorful`, `cool`, `minimal`, `monochrome`, `nature`, `neon`, `pastel`, `playful`, `retro`, `space` and `warm`. `scheme` already tells dark from light |
| `license` | `MIT OR GPL-3.0-only`: the community's themes are under [both licences](license.md), as MixMusic is, so what yours is based on has to allow both |
| `basedOn` | what you made it from, as a palette or a theme of another app: its `name`, its `author`, the `url` of its page or repository, and its `license`, as an [SPDX identifier](https://spdx.org/licenses/). It needs all four |
| `homepage` | your theme's own page, if it has one |

Addresses start with `https://`. For example, the Dracula theme says:

```json
"tags": ["colorful"],
"license": "MIT OR GPL-3.0-only",
"basedOn": {
  "name": "Dracula",
  "author": "Dracula Theme",
  "url": "https://github.com/dracula/dracula-theme",
  "license": "MIT"
}
```

MixMusic 0.5.16 and before pass over these fields, and install the theme
all the same. A mistake in them doesn't keep a theme of your own from
loading either: `go run ./tools/registry` tells of it, a misspelt field too,
once your theme is in a copy of this repository.

### Colors

| Color | Used for |
|---|---|
| `bg` | the window's ground |
| `surface`, `surface-2`, `surface-3` | panels, then hovered and pressed things on them |
| `border` | hairlines between rows and panels |
| `text`, `text-muted` | ink, and secondary ink; outlined controls are drawn in `text` |
| `accent`, `accent-text` | everything live: the playing row, the selection, the active page, primary buttons, and ink on them |
| `danger`, `success` | errors and confirmations |
| `youtube`, `spotify` | the marks telling where a track comes from |
| `tile-1` … `tile-4`, `tile-text` | the flat tiles of the home page and the stats, and ink on them |

Keep text readable. These pairs need a contrast of at least 4.5:1, and
the marketplace takes a theme only once they all have it:

| Ink | On |
|---|---|
| `text` | `bg`, `surface`, `surface-2` and `surface-3` |
| `text-muted` | `bg`, `surface` and `surface-2` |
| `danger`, `success` | `bg` |
| `accent-text` | `accent` |
| `tile-text` | each of the four tiles |

A translucent color counts as it shows over `bg`. When your theme is in a
copy of this repository, `go run ./tools/registry` measures them, and tells
of each pair that falls short its contrast and the nearest color that
reads. A theme only you use may look as you like: MixMusic loads it all the
same.

When the user picks an accent of their own, or lets it follow the artwork,
MixMusic picks the accent's ink itself, and keeps the accent readable on
your `bg`. The Blend, Expressive and Crate layouts fill what is chosen, as
the current page, and their secondary buttons with `surface-3`, where
MixMusic adjusts the muted text itself. They set the accent as small text
on the panels, so there MixMusic darkens or lightens yours until it reads
at 4.5:1 on `surface`.

### Fonts

MixMusic ships Selawik, Quicksand, Mochi's round face, Roboto Flex, the
Material themes' face, at weights 400, 500 and 700, and Archivo
SemiCondensed at 800, the Walnut themes' headings'; other families must be
on the user's computer, so end each list with a family every system has:
`system-ui` or `sans-serif` for the system's font, `monospace` for its
monospaced one.

On phones, tablets and TVs MixMusic leaves a theme's fonts out, and shows every
theme in Selawik or in the face the user chose: each font has widths of its
own, and on a narrow screen a wider one moves buttons to the next line.

### Layouts

A theme sets the colors, the faces and the corners; the layout is the
user's to choose, in [Settings › Appearance](look-and-feel.md#layouts),
with any theme:

- **Blend**, the default: Expressive's rounded shapes and springs, on
  Crate's dense rows, big covers in cards and bold headings.
- **Expressive**, after Material 3 Expressive: tonal fills, big rounded
  shapes, pill buttons, a floating player bar and springy motion.
- **Crate**: dense rows, big covers in cards and bold, tight headings.
- **Glass**: clear glass over one ground behind the whole window, with
  pages that run under the bars. Your `surface` and `surface-2` get
  translucent, and your `text` and `muted` say how clear the glass can be.
- **Tiles**, MixMusic's first: flat tiles, giant light lowercase words
  and outlined boxes. Only Tiles rounds with your `radius`; the others
  have corners of their own.

The layouts set your `display` face at their own weights: light in Tiles,
regular in Expressive, and heavy in Blend, Crate and Glass. A face with those
weights looks its best in all of them.

### Lyrics

A theme may give the full-screen lyrics a look of its own, in a `lyrics` part
at the top level of `theme.json`. Once the theme is installed, its name is one
more choice in **Lyrics style**, in Settings › Appearance, beside MixMusic's
own. It works with any theme of the app, and installing the theme never
changes the style the listener chose.

```json
"lyrics": {
  "font": "Inter, sans-serif",
  "weight": 800,
  "size": 2.6,
  "lineHeight": 1.15,
  "sung": "#ffd400",
  "unsung": "rgba(255, 255, 255, 0.45)",
  "singers": { "first": "#7fdbff", "second": "#ff8fd0", "together": "#ffd400" },
  "fade": 0.5,
  "blur": 6,
  "glow": 10,
  "cover": 20,
  "shade": 0.78,
  "ground": { "moving": true, "speed": 0.7, "warp": 0.5, "saturation": 1.1 },
  "rest": 0.9,
  "motion": "wave"
}
```

Every field may be left out, for that of the Spotlight style:

| Field | What it sets | Range |
| --- | --- | --- |
| `font`, `weight` | The face, a font-family list as in `fonts`, and its weight | 300 to 900 |
| `size` | The size of the line sung, in rem | 1.4 to 3.4 |
| `lineHeight` | Its line height, a multiple of its size | 1 to 1.6 |
| `sung` | The colour of the words sung | |
| `unsung` | The colour of the other lines before they fade, and of the words to come, as faint as the next line | |
| `singers` | The colours of the words of a duet's first singer, its second, and both together, where the listener sets them apart | |
| `fade` | How strong the line next to the one sung is: the others are fainter the farther they lie | 0.3 to 0.8 |
| `blur` | How far the farthest lines blur, in pixels | 0 to 12 |
| `glow` | The glow behind the words sung, in pixels, 0 for none | 0 to 16 |
| `cover` | The corner radius of the cover, in pixels | 0 to 32 |
| `shade` | How dark the ground under the lyrics, the blurred cover, is | 0.62 to 1 |
| `ground.moving` | Whether the ground moves while music plays, `false` to hold it still | |
| `ground.speed` | How fast it moves, a share of MixMusic's own speed | 0.25 to 1.5 |
| `ground.warp` | How far it warps, a share of MixMusic's own, 0 for not at all | 0 to 1 |
| `ground.saturation` | How strong its colours are, a share of the cover's | 0.4 to 1.3 |
| `rest` | How big the lines not sung are, a share of the line sung's size | 0.8 to 1 |
| `motion` | How each word moves as it is sung: `none`, `lift` (it rises, and stays a little higher, as MixMusic's own styles), `wave` (it rises and falls back) or `dip` (it dips and rises back) | |

The words sung must read at 4.5:1 on every cover, a white one too: on a white
cover under `shade`, and on a black cover, where a dark colour can't. The
registry's check measures it, and refuses a theme whose words don't read. A
theme of your own installs all the same: MixMusic darkens the ground as far as
your colours need, and sets words too dark for any cover in your `sung` colour,
or in white.

The listener's own lyrics face and Lyrics size go over the theme's, and so do
the system's high contrast, which sets the words in white and keeps the lines
from blurring, and reduced motion, under which the lines go to the one sung at
once. The ground, and the words' motion, stand still under reduced motion and
under Lighter effects on battery, as MixMusic's own do. The ground draws 25
frames a second on a computer, 20 on a phone, a tablet, a TV or without a GPU,
more only for the moment a beat swells it, where the listener has it follow
the beat. A part with a number out of its range, a colour that
isn't one or a motion it doesn't know is left out: the theme loads without it. MixMusic 0.5.17 and older pass over the part,
and install the theme as it is.

## Effects

The themes MixMusic ships with add effects of their own, which MixMusic
draws and the user tunes in
[Settings › Appearance](look-and-feel.md#theme-options): Mix's tile textures,
Aurora's drifting lights and frosted glass, Sakura's petals, Terminal's
scanlines and glow, Greenroom's and Glasshouse's grounds in the colour of
the cover playing, Anime's speed lines and screentone, and Mochi's rising
sparkles, and the Material themes' colours, which MixMusic makes of a
seed colour in Material's HCT color space, as Material's dynamic color
does: the cover's while it plays and "Follow the artwork" is on, the
accent you chose otherwise, or MixMusic's pink. A theme of yours sets the
tokens above, and MixMusic draws
everything else with them.

Themes made for the web interface of MixMusic 0.4 and before still load:
MixMusic reads their colors, fonts and radius, and ignores their stylesheet
and their options.

## Colours from a file

pywal and matugen make a palette from your wallpaper, and write it to a
file each time you change the wallpaper. MixMusic can wear those colours,
and follow them as they change. In Settings › Appearance › colour and type,
set **Colours from a file** to pywal, matugen, or a file of your own.
Under it, MixMusic shows the file it reads and when it last read it, or
why it can't. It's for computers only: phones and tablets don't show it,
and wear the theme's colours.

The file's colours replace the theme's. The theme keeps its type, corners
and effects, so Mochi's round face or Terminal's scanlines can wear the
wallpaper's colours. The theme cards keep showing each theme's own colours.

- **The accent** works as it does on any theme. While Follow the artwork is
  on, the cover playing sets it; otherwise your Accent colour does, if you
  picked one, then the file's. Follow the artwork is on by default: turn it
  off to keep the file's accent while music plays.
- **Light or dark.** A file with one set of colours, as pywal's, decides
  whether MixMusic is light or dark, title bar included. With Follow the
  computer on, MixMusic wears the theme you chose for the file's mode. A
  file with both, as matugen's, gives its light colours to a light theme
  and its dark ones to a dark theme, so Follow the computer keeps working.
- **Readable text.** Colours made from a wallpaper can be anything, so
  MixMusic changes the ones that don't read, keeping their hue: text,
  muted text and danger get 4.5:1 on the ground, the ink on the accent and
  on every tile 4.5:1, and the accent, success and the YouTube Music and
  Spotify marks 3:1. Your file's exact colours may differ a little on
  screen for that.
- **Glass.** Where a theme's surfaces show its ground through, as Aurora's
  and Glasshouse's, they stay glass in the file's colours.

### pywal

MixMusic reads `colors.json` where pywal writes it: in `$PYWAL_CACHE_DIR`
if it is set, else in `$XDG_CACHE_HOME/wal`, else in `~/.cache/wal`
(`%USERPROFILE%\.cache\wal` on Windows). pywal 3.3.0 and older always
write to `~/.cache/wal`, so MixMusic reads whichever of the two has a
`colors.json`. There's nothing to set up: run `wal`, and MixMusic follows.

If pywal writes somewhere MixMusic doesn't look, as when you set
`PYWAL_CACHE_DIR` only in your shell, which apps started from the desktop
don't see, choose that `colors.json` as a file of your own.

### matugen

MixMusic reads `matugen.json` in its data folder: `~/.config/MixMusic` on
Linux, `~/Library/Application Support/MixMusic` on macOS, and
`%AppData%\MixMusic` on Windows. Give matugen MixMusic's template, which
writes MixMusic's colours for dark and light (**copy the template** in
Settings copies it):

```json
{
  "dark":
  {
    "bg": "{{ colors.surface.dark.hex }}",
    "surface": "{{ colors.surface_container_low.dark.hex }}",
    "surface-2": "{{ colors.surface_container_high.dark.hex }}",
    "surface-3": "{{ colors.surface_container_highest.dark.hex }}",
    "border": "{{ colors.outline_variant.dark.hex }}",
    "text": "{{ colors.on_surface.dark.hex }}",
    "text-muted": "{{ colors.on_surface_variant.dark.hex }}",
    "accent": "{{ colors.primary.dark.hex }}",
    "accent-text": "{{ colors.on_primary.dark.hex }}",
    "danger": "{{ colors.error.dark.hex }}",
    "tile-1": "{{ colors.primary.dark.hex }}",
    "tile-2": "{{ colors.tertiary.dark.hex }}",
    "tile-3": "{{ colors.secondary.dark.hex }}",
    "tile-4": "{{ colors.source_color.dark.hex }}",
    "tile-text": "{{ colors.on_primary.dark.hex }}"
  },
  "light":
  {
    "bg": "{{ colors.surface.light.hex }}",
    "surface": "{{ colors.surface_container_low.light.hex }}",
    "surface-2": "{{ colors.surface_container_high.light.hex }}",
    "surface-3": "{{ colors.surface_container_highest.light.hex }}",
    "border": "{{ colors.outline_variant.light.hex }}",
    "text": "{{ colors.on_surface.light.hex }}",
    "text-muted": "{{ colors.on_surface_variant.light.hex }}",
    "accent": "{{ colors.primary.light.hex }}",
    "accent-text": "{{ colors.on_primary.light.hex }}",
    "danger": "{{ colors.error.light.hex }}",
    "tile-1": "{{ colors.primary.light.hex }}",
    "tile-2": "{{ colors.tertiary.light.hex }}",
    "tile-3": "{{ colors.secondary.light.hex }}",
    "tile-4": "{{ colors.source_color.light.hex }}",
    "tile-text": "{{ colors.on_primary.light.hex }}"
  }
}
```

Each brace of it is on a line of its own: two braces together are how
matugen's expressions start and end. Save it as `templates/mixmusic.json`
beside matugen's `config.toml`, which is in `~/.config/matugen` on Linux,
`~/Library/Application Support/com.InioX.matugen` on macOS, and
`%AppData%\InioX\matugen\config` on Windows, and add to `config.toml`:

```toml
[templates.mixmusic]
input_path = "templates/mixmusic.json"
# Linux
output_path = "~/.config/MixMusic/matugen.json"
# macOS
# output_path = "~/Library/Application Support/MixMusic/matugen.json"
# Windows
# output_path = "~/AppData/Roaming/MixMusic/matugen.json"
```

matugen reads `input_path` from the folder `config.toml` is in. Then run
`matugen image <your wallpaper>`, and MixMusic follows.

### A file of your own

Choose any file that holds one of these, and MixMusic tells which it is by
what it holds:

- pywal's `colors.json`;
- what `matugen image <your wallpaper> --json hex` prints, saved to a file,
  as with `> ~/matugen-colors.json`: matugen 2.x, 3.x and 4.x print it in
  shapes of their own, and MixMusic reads all three;
- what MixMusic's matugen template writes;
- a `theme.json`, whose `colors` MixMusic takes, and its `scheme`; or a
  file of those colours alone, such as one a pywal template writes (pywal
  writes the templates of `~/.config/wal/templates` into its cache folder).

A path may start with `~`, your home folder; one that Windows Explorer's
**Copy as path** puts in quotes works too.

### How the colours map

| Token | From pywal | From matugen's JSON |
|---|---|---|
| `bg` | `special.background` | `surface` |
| `surface`, `surface-2`, `surface-3` | the background mixed 4.5%, 9% and 15% toward the foreground | `surface_container_low`, `surface_container_high`, `surface_container_highest` |
| `border` | the foreground at 16% | `outline_variant` |
| `text` | `special.foreground` | `on_surface` |
| `text-muted` | `color8` if it reads at 4.5:1, else the foreground mixed toward the background | `on_surface_variant` |
| `accent` | the most vivid of `color1` to `color6` | `primary` |
| `accent-text` | black or white | `on_primary` |
| `danger` | the theme's | `error` |
| `success`, `youtube`, `spotify` | the theme's | the theme's |
| `tile-1` to `tile-4` | the four most vivid of `color1` to `color6` | `primary`, `tertiary`, `secondary`, `source_color` |
| `tile-text` | black or white, whichever reads on all four | `on_primary` |

MixMusic's template and a `theme.json` give the tokens themselves. The
fourth tile of matugen's JSON is the wallpaper's own colour, unless it is
all but the primary: then it falls between the first two.

### Changes and failures

- MixMusic watches the file. When pywal or matugen writes it again, the
  main window and the mini player change colour within a moment, with no
  reload. **Reload add-ons** reads it again too, as a file on a network
  share may need.
- Both tools empty the file before they write it again, so MixMusic may
  find it half written. It reads it again a moment later, and until the
  file reads whole, it keeps the colours it read last, never the broken
  ones. If the file still doesn't read, Settings says what's wrong.
- If the file goes away, the theme's colours come back. If it isn't there
  yet because pywal or matugen hasn't run, MixMusic looks for it every few
  seconds.
- If the file is over 1 MB, is a folder, or holds no colours MixMusic
  knows, MixMusic keeps the colours it read last, or the theme's if it
  has read none, and Settings says why.
- pywal 3.3.0 on Windows writes the wallpaper's path into `colors.json`
  without escaping its backslashes, which isn't valid JSON. MixMusic reads
  the colours from it anyway.

## Share it

Themes in [community/themes](../community/themes) can be installed by everyone
from the [marketplace](marketplace.md#install-a-theme), and each has a page on
the [Themes page](https://mixmusic.functionx.dev/themes/) of MixMusic's
website, as every theme MixMusic comes with: its look drawn from its
`theme.json`, the contrast of its colours, and a link that opens it in
MixMusic. [community/README.md](../community/README.md) tells how to add yours. A look
you saved needs an `id` without the `my-`, an `author` and a `description`
first.
