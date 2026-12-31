# Look and feel
<!-- docs: group=using order=50 -->

MixMusic's look is a layout and a theme: five layouts, fifteen built-in
themes, light and dark, and colours from the artwork or from pywal and matugen.

Everything on this page is in [Settings › Appearance](settings.md#appearance).
The layout sets the shapes, the density, the player bar, the headings and
the motion; the theme sets the colours, the typefaces and the corners.
On phones, tablets and TVs a theme leaves the typeface alone, so that the
buttons and the text keep their places as you change it; only a theme's own
options come and go, under the themes in Settings. Every theme works in every
layout, and each change shows at once, with nothing to restart.

## Layouts

Choose one in Settings › Appearance › Layout.

![Settings › Appearance › Layout: Blend, chosen, then Expressive, Crate and Tiles, each with a line on how it looks, and the Theme group starting below, with Get more themes and Open themes folder](shots/appearance.webp)

| Layout | What it looks like |
|---|---|
| **Blend**, the default | Expressive's rounded shapes and springy motion on Crate's dense rows: big covers in cards, bold headings, pill buttons and a floating player bar. |
| **Expressive** | After Material 3 Expressive: tonal fills, large rounded cards, pill buttons and chips, a floating player bar, and springs that overshoot a little. The Material themes are made for it. |
| **Crate** | Restrained: dense rows, big covers in cards, bold and tight headings and small corners, so that the covers do the work. Its player bar stays at the foot of the window. |
| **Tiles** | MixMusic's look before 0.5.9: flat tiles, giant light lowercase words and outlined boxes, and presses that show at once. |
| **Glass** | Frosted glass over the cover's colours, which flow behind the whole window: the pages run under the top bar and a floating player bar, which blur them, and so do menus, messages and dialogs. |

Tiles is the only layout that rounds with the theme's own corner radius;
the others have corners of their own. The layouts set the theme's heading
face at their own weight: light in Tiles, regular in Expressive, heavy in
Blend, Crate and Glass.

### After the update to 0.5.9

MixMusic opens in Blend after the update to 0.5.9, whatever it looked like
before. Your theme, your accent and your other settings stay. To keep the
look you had, choose **Tiles**.

In `settings.json`, the layout is `"layout"`: `"blend"`, `"expressive"`,
`"crate"`, `"tiles"` or `"glass"`.

### The Glass layout

- **Over the moving cover.** The Glass layout starts with **Moving cover** as
  its [Now playing ground](#the-now-playing-ground): the cover's colours flow
  behind every page, not only behind Now playing. Any other ground you choose
  there lies behind Now playing alone, and the other pages show the theme's
  own, as every page does until a song is loaded. Your
  [own picture](#a-picture-of-your-own) goes behind every page but Now
  playing, which shows it too once you choose **The theme's**. The Glass
  layout keeps the ground you choose there to itself: another layout goes
  back to its own.
- **With any theme.** Every built-in theme wears it. **Glass Dark** is made
  for it, and **Glasshouse** is the light one of glass.
- **Glass that bends what is under it.** The player bar, the menus, the
  messages and the dialogs bend the page along their edges, as a lens does,
  and catch the light at their rim. The page's colours show through them.
- **A sidebar you see through.** On Windows 11 22H2 and later and on macOS,
  what is behind MixMusic's window shows through the sidebar, blurred. On
  Windows it does from the next start after you choose the layout. On Linux
  and on older Windows, while your computer asks for less transparency or
  saves its battery, in a small window, and with a
  [picture of your own](#a-picture-of-your-own), the sidebar is a sheet of
  glass over the ground.
- **Text stays easy to read.** In each theme, the glass is only as clear as
  leaves its text easy to read over a white cover and over a black one.
- **In a narrow window.** On phones, on small tablets and in a window less
  than 940 wide, the pages keep between the bars.
- **Where nothing blurs.** On phones and tablets, and on a computer without
  a graphics card, the glass is a nearly solid tint. While the computer asks
  for less transparency, or runs on battery with
  [lighter effects](#battery), it is solid.

## Themes

Settings › Appearance › Theme shows a card for every theme you have, drawn
in its own colours, with its name, its four tile colours, and "built in",
"a saved look" for [one of yours](#save-your-look-as-a-theme), or the name of
who made it. Click a card to wear its theme; the theme you wear has an outline
in the accent. The [command palette](settings.md#the-command-palette)
(<kbd>Ctrl</kbd> <kbd>K</kbd>, <kbd>⌘</kbd> <kbd>K</kbd> on macOS) lists
every theme too, as "Theme: Aurora" and so on.

![Settings › Appearance › Theme: Get more themes and Open themes folder beside its title, the Follow the computer switch, off, then a card for each of the fourteen built-in themes, from Anime to Walnut Light, each drawn in its own colours with its four tile colours and "built in", Mix outlined as the one worn](shots/theme-cards.webp)

The title bar of the window is light or dark as the theme is.

### The built-in themes

| Theme | Light or dark | What it is | Options |
|---|---|---|---|
| **Mix**, the default | dark | True black, with cyan, magenta, lime and amber tiles and a cyan accent. | Tile texture (dot matrix, pinstripes, slashes or none), White text on tiles |
| **Daylight** | light | Black ink and deep tiles on white, for bright rooms. | |
| **Midnight** | dark | True black for OLED screens, with a coral accent. | |
| **Aurora** | dark | Frosted glass panels over slowly drifting northern lights. | Drifting lights, Glass blur (0 to 48 px), Light color |
| **Sakura** | light | Cherry blossom pinks on paper white, with serif headings and a petal pattern. | Petal pattern |
| **Terminal** | dark | Green phosphor on black, in a monospaced face, with phosphor-green artwork. | Scanlines, Text glow (0 to 16 px) |
| **Greenroom** | dark | Charcoal lit by one jade light, washed down from the top in the colour of the cover that plays. | Colour of the cover |
| **Glasshouse** | light | White glass and a rose-red accent over the colours of the cover. | Colours of the cover, Glass blur (0 to 48 px) |
| **Glass Dark** | dark | Near-black glass with white hairlines and a violet accent, for the Glass layout. | |
| **Anime** | light | Summer-sky blues and cel colours, with manga screentone and speed lines that burst as each track starts. | Speed lines, Screentone |
| **Mochi** | light | Candy pastels, set in the round Quicksand, with sparkles drifting up while music plays. | Drifting sparkles |
| **Material** | light | Every colour made of the cover that plays, in Roboto Flex. | |
| **Material Dark** | dark | The same, in its dark colours. | |
| **Walnut** | dark | Walnut-dark neutrals lit by tangerine, with heavy condensed headings. | |
| **Walnut Light** | light | Walnut by day: warm paper lit by tangerine, with heavy condensed headings. | |

### Theme options

A built-in theme with options shows them in a group under the theme cards,
named after it, as **Aurora options**: switches for its effects, sliders
for its blur or glow, and Aurora's colour of light. Each theme keeps its
own options.

![MixMusic wearing Aurora, its northern lights behind the settings: the last rows of theme cards, then the Aurora options group, with the Drifting lights switch on, the Glass blur slider at 22px and the Light color swatch, violet](shots/theme-options.webp)

While your system asks for less motion, Aurora's lights, Anime's speed
lines and Mochi's sparkles hold still (see
[Reduced motion](#reduced-motion)).

### Follow the computer's light or dark mode

Turn on **Follow the computer** in Settings › Appearance › Theme, and two
more rows show: **In light mode** and **In dark mode**, each with a list of
your themes, light ones first. MixMusic then wears one theme while your
computer is in light mode and the other while it is in dark mode, and
switches as the computer does. They start as Daylight and Mix.

Turn on **By the time of day** below them, and MixMusic wears the dark theme
during the hours you choose, from 18:00 to 06:00 at first, and the light one
the rest of the day, whatever the computer's mode. It switches at those times
while it runs, or within a quarter of an hour of waking the computer, and the
window's title bar takes the theme's mode. A new time zone counts from the
next start of MixMusic. A colour file of one mode decides
the mode itself, and hides the switch.

While Follow the computer is on, clicking a theme card, or "use it" in the
[marketplace](marketplace.md#install-a-theme), sets the theme of the mode
the computer is in now, or by the time of day, of the mode the hours show now.

### High contrast

While your system asks for more contrast, every theme takes a high contrast
form. That is a contrast theme in Windows' accessibility settings, Increase
contrast on a Mac, an iPhone or an iPad, High contrast on a Linux desktop, or
Colour contrast at its highest on Android 14 and later. A computer's window
follows it at once, and a phone or a tablet as MixMusic starts. The form keeps
the theme's own colours, made stronger:

- The grounds are solid. No cover, light, pattern or picture lies behind the
  words, on the now playing page and behind the
  [full-screen lyrics](lyrics.md#full-screen-lyrics) too.
- Text has a contrast of 7:1 or more, and the muted text is as strong as the
  rest.
- Panels, cards, buttons and text fields have borders 2 pixels wide.
- A wide ring in the text's colour marks what has the focus.
- The panes of the [Glass layout](#the-glass-layout) are solid, and its
  player bar stands under the page rather than over it.

**High contrast** in Settings › Appearance › Theme chooses it by hand: **On**
shows it whatever the system asks for, and **Off** never. It starts on
**Follow the computer**.

## The accent and the artwork

Two rows of Settings › Appearance › Colour and type set the accent, the
colour of what is chosen, of links and of the progress bars:

- **Follow the artwork**, on by default, takes the accent from the cover of
  what plays, and changes it with each track. The most vivid colour that
  covers more than 1% of the cover sets it, pure colours included. A cover
  without one, black or grey with a small mark, gives its own average,
  a readable grey.
- **Accent colour** is a colour of your own, which replaces the theme's when
  the artwork doesn't set it: while nothing plays, or with Follow the
  artwork off. "use the theme's" beside it puts the theme's back.

## The Material themes

Material and Material Dark make every colour they have, the ground, the
surfaces, the text and the tiles, of one colour, as Material's dynamic
colour does: the cover's while a track plays and Follow the artwork is on,
else your Accent colour, else MixMusic's pink. So the whole window changes
colour with each cover. They are set in Roboto Flex, which MixMusic brings
with it, and are made for the Expressive layout, though they work in any.

![The Material theme on the now playing page of アイドル by YOASOBI: a pale ground, and the buttons, switches, seek bars and the visualizer in a violet blue taken from the cover](shots/material.webp)

To keep their colours from changing with each track, turn off Follow the
artwork, and choose an Accent colour for them to start from.

A cover without a colour of its own doesn't turn the window cyan or pink. A black, white or grey cover, which
[the accent](#the-accent-and-the-artwork) makes a grey, gives a grey window: the primary, the secondary and the
tertiary colours and the grounds all lose their colour. A cover that is nearly grey keeps its hue in a calm tint. Any
other colour, even a dull one, still makes a colourful window.

## Colours from a file

MixMusic can wear the colours that [pywal](https://github.com/dylanaraps/pywal)
or [matugen](https://github.com/InioX/matugen) make of your wallpaper, or the
colours of a file of your own, and change colour as the file changes, with
nothing to reload. In Settings › Appearance › Colour and type, set
**Colours from a file** to pywal, matugen, or "A file of your own".

It's for computers only. Phones and tablets don't show it, and wear the
theme's colours: pywal and matugen run on computers, a phone keeps other
apps' files from MixMusic, and a file chosen there would come as a copy,
which never changes.

- The **Colour file** row under it shows the file MixMusic reads, and when
  it last read it, or why it can't. "how to set it up" opens the steps;
  with matugen, "copy the template" copies MixMusic's matugen template; with
  a file of your own, type its path or choose it.
- The theme keeps its type, corners and effects: Mochi's round face or
  Terminal's scanlines can wear your wallpaper's colours. The theme cards
  keep each theme's own colours.
- Colours that wouldn't read are changed, keeping their hue, so text stays
  readable on any wallpaper.
- A file with one set of colours, as pywal's, decides whether MixMusic is
  light or dark, title bar included.
- While Follow the artwork is on, the cover still sets the accent. Turn it
  off to keep the file's.

![Settings › Appearance › Colour and type with Colours from a file set to pywal: the window in the file's dark blue ground with an orange accent, the Colour file row, its path covered here, "Read at 01:14, and followed as it changes." and How to set it up, then Follow the artwork, off, and an orange Accent colour](shots/colours-file.webp)

[Themes: Colours from a file](themes.md#colours-from-a-file) has the
setup for pywal and matugen, the files MixMusic reads, and how each colour
maps.

## The now playing ground

**Now playing ground**, in Settings › Appearance › Colour and type, lays the
now playing page on the cover of what plays, in any theme, a community
theme's too:

- **The theme's**, the default but in the Glass layout: the theme's own
  ground, with its effects.
- **Cover colour**: the cover's colour, solid, under a soft gradient that
  darkens toward the foot.
- **Cover gradient**: from the cover's colour at the top to the theme's
  ground at the foot.
- **Blurred cover**: the cover, blurred to a wash of its colours.
- **Blurred cover with a gradient**: the blurred cover, fading to the
  theme's ground at the foot.
- **Cover lights**: soft lights of the cover's colour, and of the accent,
  over the theme's ground, as Glasshouse's.
- **Drifting cover lights**: the same lights drifting slowly across the
  window and back, as Aurora's. They hold still while the system asks for
  less motion.
- **Moving cover**: the blurred cover, its colours flowing while
  music plays. They ease to a stop as you pause, and hold still while the
  system asks for less motion. The
  [full-screen lyrics](lyrics.md#full-screen-lyrics) have this ground
  whichever you choose here.

The [Glass layout](#the-glass-layout) has a ground of its own, **Moving
cover** at first: what you choose in it stays in it, and the other layouts
share one. In
`settings.json`, they are `"glassGround"` and `"nowPlayingGround"`.

**Under the player bar too**, under it and off at first, lays the same
ground under the player bar, on every page. A moving cover holds still
there while another page than the now playing page shows. In the
[Glass layout](#the-glass-layout) it lies behind the whole window, and flows
on every page.

**The moving cover follows the beat**, off at first, has a moving cover
quicken and swell a little on the strong beats of what plays, here and behind
the full-screen lyrics. The beats are where the bass hits hardest, three a
second at most, so of a fast song every other one counts. It follows what
MixMusic hears, as the visualizer does, and has it
[hear Spotify](audio-engine.md#the-visualizer) while such a cover shows, for
which a Mac asks you once: music that plays on another device moves the
cover evenly. While the system asks for less motion, the cover
holds still, beats or not.

The cover's colour is the one [Follow the
artwork](#the-accent-and-the-artwork) reads, whether or not the accent
follows it, toned to the theme's ground, dark or light. The text and the
muted text keep a contrast of 4.5:1 or more on every ground: a colour too
light for a dark theme is darkened toward its ground as far as it takes, and
a blurred cover is so, pixel by pixel, which leaves its dark parts as they
are. A new cover's colour fades in over about half a second, as the themes'
effects do, and a new moving cover over 1.4 seconds, at once while the
system asks for less motion. Each ground is a colour, a gradient or a small
picture drawn once and stretched over the window, so it costs the window no
more than Aurora's lights. The moving cover costs more, as the window is
drawn anew about 25 to 40 times a second, by the display, while music plays,
or 20 to 30 on a phone, a tablet or a TV, and on a computer that draws
without a graphics card: the cover is blurred once, as it loads, and a small
picture of it then moves. While it follows the beat, it is drawn about 60
times a second for a moment on each, or about 30 there.

## A picture of your own

**Background picture**, in Settings › Appearance, after the theme's
options, puts a picture or an animated GIF of your own behind the app, in
any theme. **Choose picture…** takes a PNG, JPEG, WebP or GIF file of up to
300 MB and 80,000,000 pixels, told by what is in the file, not by its
name; **Change…** and **Remove** come after it, beside a thumbnail. **Show
the picture** turns it off and keeps it. Searching the settings for
"background", "picture", "photo" or "wallpaper" finds it.

- MixMusic keeps one copy in its data folder, scaled down to fit a screen
  of 2560 by 1440 and with every frame of a GIF, so that moving or deleting
  the original does no harm. A [backup](data-and-privacy.md#back-up-and-restore)
  of the settings carries the copy. A copy that is missing or can't be read
  as MixMusic starts is forgotten, and the group says why. A file that is
  refused leaves the picture there is, and says why.
- It replaces the theme's ground while it is on, in the main window and in
  the mini player, unless **In the mini player** is off. Terminal's
  scanlines still draw over it. The now playing page shows its
  [own ground](#the-now-playing-ground) in its place, when that is one other
  than the theme's, as it is at first in the [Glass layout](#the-glass-layout).
- **Blur**, from 0 to 60 pixels, 24 at first. **Contrast** and
  **Brightness**, from 50% to 200%, 100% at first.
- **Fit**: **Fill**, the default, crops the picture to the window around a
  point you click on the thumbnail; **Fit** shows all of it, on the theme's
  ground colour.
- **Dim**, from 0% to 85%, 40% at first, lays the theme's ground colour over
  the picture: it darkens the picture in a dark theme and lightens it in a
  light one. It never goes below what keeps muted text at a contrast of
  4.5:1 or more, as [every theme's](themes.md) text must be, over the
  picture's brightest part, or its darkest in a light theme; a note under
  the slider says when that holds it up.
- **Panels**, from 15% to 100%, 70% at first: how much the sidebar, the side
  panel, the player bar, docked or floating, the search box and the dialogs
  cover the picture. Where a theme frosts its dialogs with blur, they stay
  frosted.
- Changes show at once, behind Settings. A new picture fades in over about
  half a second, at once while the system asks for less motion, and the
  picture shows from the first frame as MixMusic starts.
- A GIF loops while the window shows, stops while it is minimized or
  hidden, and holds its first frame while the system asks for less motion.
  Its decoded frames take 128 MB at most: a larger GIF is drawn smaller, or
  refused, with a message.

[The picture behind the app](architecture/ownbackground.md) tells how it
is kept and drawn.

## Typeface

**Typeface**, in Settings › Appearance › Colour and type, sets the text,
and the titles apart, in a face of your own choosing, in place of the
theme's. Each of its two menus, **Text** and **Titles**, offers:

- **The theme's**, the default. On phones, tablets and TVs the themes
  set none: the default there is Selawik, for every theme.
- The faces MixMusic comes with: Selawik, Quicksand, Roboto Flex and
  Archivo SemiCondensed.
- Every family this computer has.
- **Font file…**, which asks for a `.ttf` or `.otf` file, or a collection
  of them, copies it into the `fonts` folder of
  [the data folder](data-and-privacy.md#the-data-folder), and sets the text,
  or the titles, in its family. The files there load as MixMusic starts, so
  the face stays when you move the original. Add each weight's file of a
  family, as its Bold, for the titles to take their weight from it.

Only the family changes: each layout keeps the weights of its titles, light
in Tiles, bold in Crate. Letters a face lacks, as Chinese, Japanese or Arabic
ones, come from your system's font, as they do with MixMusic's own faces. A
face this computer doesn't have, as one chosen on another computer, leaves
the default in its place. The full-screen lyrics' styles keep their faces.
[Lyrics typeface](lyrics.md#how-lyrics-look), in Settings › Playback ›
Lyrics, chooses another for the lyrics alone, those included.

## Save your look as a theme

**Save as a theme**, in Settings › Appearance › Colour and type, keeps the look
you wear, to wear again after you try others. Choose **save**, give it a name,
say whether it's a dark theme or a light one, and MixMusic wears it at once. It
holds:

- The colours as you see them: the theme's, with your accent, the colours
  [from a file](#colours-from-a-file), and those of the cover that plays while
  [Follow the artwork](#the-accent-and-the-artwork) is on. The accent is then
  the cover's, not the one you chose, and Follow the artwork turns off.
- The theme's corners.
- The [typefaces](#typeface) of the text and the titles, by name. A computer
  without one shows the theme's own face in its place.

The settings it holds go back to the theme's, so that they don't cover it.
With **Follow the computer** on, you wear it in the mode the computer is in,
and the other mode loses those settings too. Where a colour file with one set
of colours gave both modes the look, you wear it in both.

The layout, the text size, the [background picture](#a-picture-of-your-own)
and what a built-in theme does beside its colours, as Aurora's lights and the
tinted buttons of the Material themes, aren't part of a theme. Where words are
too faint to read, they or the colour under them are saved in a shade that
reads, and MixMusic says so.

A look you saved is a card among the others, marked "a saved look". Right-click
the card to show its file in its folder, or to **delete** it. On a phone, a
tablet or a TV, the card has a button for that, which shares the file. Where
you wear the one deleted, the default theme comes back: Mix, or Daylight for
the light mode of **Follow the computer**. The file is a
[theme.json](themes.md), to edit or to start a theme of your own from.

## Density, text size and zoom

The other rows of Settings › Appearance › Colour and type:

| Setting | What it does |
|---|---|
| **Zoom** | Makes everything larger or smaller at once, text, icons, buttons, rows and artwork, drawn sharp at each size: 80%, 90%, 100%, 110%, 125%, 150%, 175% or 200%. |
| **Text size** | Makes the text alone larger or smaller, from 85% to 200%, on top of the [text size of your system](#the-text-size-of-your-system). |
| **Density** | Comfortable, or compact, which fits more rows on the screen: rows, the sidebar and the player bar take less room. |
| **Icons only in the sidebar** | Shows the sidebar's pages as icons. A narrow window does this too, until you unfold the sidebar there. A phone has no sidebar, nor this row: its tabs along the foot take the sidebar's place. |
| **Show tag filters** | Shows the row of your [tags](library.md#tags) above Library › Mixes, which shows the mixes of the tags you choose. On at first. Library › Tags keeps its row. |
| **Wavy progress bar** | Draws the played part of the seek bar, in the player bar and on the now playing page, and of the mini player's progress line, as a gentle wave that moves along while music plays and eases flat when you pause. Seeking works as with the straight bar. Off at first. A live stream's bar stays straight. |
| **Lighter effects on battery** | Eases the effects off while this computer runs on [battery](#battery), so that it lasts longer. On at first. Its description adds "On now: this computer runs on battery." while it does. |
| **Long titles on hover** | How truncated song titles and artist names in the queue reveal their full text when you point at them: **Tooltip** (the default, showing the full name in a tooltip), **Scroll** (scrolling once across to reveal the end and returning to the start, stopping until you point away and back; falls back to **Tooltip** under [Reduced motion](#reduced-motion) or while easing effects on [battery](#battery)) or **Off** (stay clipped with an ellipsis). A phone leaves the row out. In `settings.json`, `"longTitles"`: `"tooltip"`, `"scroll"` or `"off"`. |

The zoom has keys of its own:

| | Windows and Linux | macOS |
|---|---|---|
| Zoom in | <kbd>Ctrl</kbd> <kbd>=</kbd>, <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>=</kbd> or <kbd>Ctrl</kbd> and the keypad's <kbd>+</kbd> | <kbd>⌘</kbd> <kbd>=</kbd>, <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>=</kbd> or <kbd>⌘</kbd> and the keypad's <kbd>+</kbd> |
| Zoom out | <kbd>Ctrl</kbd> <kbd>-</kbd> | <kbd>⌘</kbd> <kbd>-</kbd> |
| Back to 100% | <kbd>Ctrl</kbd> <kbd>0</kbd> | <kbd>⌘</kbd> <kbd>0</kbd> |

macOS's View menu has Zoom In, Zoom Out and Actual Size. Each change shows
a toast with a button that resets it. The
[mini player](desktop.md#the-mini-player) zooms too, and its window grows
and shrinks with it. A window too small for the zoom you chose zooms only
as far as it has room for, and Settings says so.
[Settings › Shortcuts](settings.md#change-a-shortcut) changes these keys,
as it does every other.

<kbd>Ctrl</kbd> <kbd>B</kbd> (<kbd>⌘</kbd> <kbd>B</kbd> on macOS) folds and
unfolds the sidebar.

### The text size of your system

MixMusic's text starts at the text size you set for your system, and follows
it as you change it: Windows' Settings › Accessibility › Text size, GNOME's
text size, and the text size of Android and of iOS. macOS has no such
setting. **Text size** goes on top: at 110% of a system set to 150%, the text
shows at 165%. The row tells both sizes. The two together make the text up to
twice its usual size, and the slider ends there.

Large text takes more room. Rows and buttons grow, and titles go on over a
second line. Where the pages have little room for it, as on a phone or in a
narrow window, what stood side by side goes one under another, and a song's
row leaves out the album, or on a phone the length and the heart, which the
song's menu and **Track info** have. Headings, which are large already, grow
less than the rest. The floating lyrics keep
[a size of their own](desktop.md#floating-lyrics).

## Arrange the window

**Settings › Appearance › Player bar and sidebar** arranges the buttons at
the end of the player bar and the sidebar's pages, swaps the sides, and
tells the sizes of the sidebar and the side panel. **Arrange…**, in the
right-click menu of the player bar's end and of the sidebar, opens it, and
so does *Arrange the player bar and sidebar* in the command palette
(<kbd>Ctrl</kbd> <kbd>K</kbd>, <kbd>⌘</kbd> <kbd>K</kbd> on macOS). Its
lists work as [Edit home](home.md#arrange-home) does: drag a row onto
another, or click it and press <kbd>Alt</kbd> <kbd>↑</kbd> or
<kbd>Alt</kbd> <kbd>↓</kbd> (<kbd>⌥</kbd> on macOS); its × hides it, and
**Show**, under Hidden, brings it back where it was; **Reset** puts the list
back as it comes, once you said so, and is off while it already is. Each
move, hide and reset is read out to screen readers, and each is kept at
once.

- **The player bar** lists its buttons: audio quality, 5.1 surround, audio language, lyrics, queue,
  comments, cast, Spotify Connect devices, speed, sleep timer, output device, volume (the
  mute button and the slider together) and the mini player. Audio quality, the
  [badge of the song's quality](playing-music.md#audio-quality), waits under
  Hidden at first, and shows where the bar has room for it. A button that
  shows only at times still does, and most rows say when: 5.1 surround for a
  track that has it, the audio language for a video that has several, the
  comments where the window has room, cast once a device or a computer is found, the devices
  button while Spotify plays on Spotify Connect, and the output device and
  the sleep timer where the bar has room. The output device's room check
  stays first among the buttons, as it was. Like and Dislike, by the title,
  can be hidden but not moved. The transport and the seek bar stay as they
  are.
- **The sidebar** lists its pages, those [plugins](plugins.md) add too.
  All but Settings can be hidden. Your mixes and the card of what plays at
  the sidebar's foot can be hidden too, and keep their places. The sidebar
  fits the pages it shows: it shows the card of what plays where there is
  room for it beside them.
- **How else to reach what you hid.** A row says it: the queue, the lyrics,
  the mini player, Like and Dislike have their keys
  (<kbd>Ctrl</kbd> <kbd>J</kbd>, <kbd>Ctrl</kbd> <kbd>Shift</kbd>
  <kbd>L</kbd>, <kbd>Ctrl</kbd> <kbd>M</kbd>, <kbd>Ctrl</kbd> <kbd>L</kbd>
  and <kbd>Ctrl</kbd> <kbd>D</kbd>, with <kbd>⌘</kbd> on macOS, or those
  you set in [Settings › Shortcuts](settings.md#change-a-shortcut)); speed,
  the output device and 5.1 surround are in Settings › Playback; cast and
  Spotify Connect devices are in the [mini player](desktop.md#the-mini-player)'s
  panel; the pages and the sleep timer are in the command palette.
- **Swap the sides**, a switch here and a command of the palette, puts the
  sidebar at the other end of the window and the queue and lyrics panel at
  the first, in every layout, floating or not, the sidebar folded or not.
  The bar of the tracks you selected and the edges that resize follow; the
  player bar stays as it is. On macOS the window's buttons stay over the
  top bar, which makes room for them and still drags the window. Windows and
  Linux use the system's title bar.
- **Widths.** Drag the side panel's edge, a strip inside it, from 220 to 480
  px wide (340 at first), and the sidebar's, from 190 to 340 px (its
  layout's width at first, and 76 px folded). With the edge focused,
  <kbd>←</kbd> and <kbd>→</kbd> move it 16 px, <kbd>Home</kbd> and
  <kbd>End</kbd> go to the smallest and the largest, and a double click
  puts it back. As the window narrows, the width you added gives way first
  (the panel's, then the sidebar's), so that the main pane keeps 560 px
  where it can. The panel is 300 px at most in windows under 1100 px wide,
  and the sidebar still folds in windows 1180 px wide or less.
- **A phone** has none of this: its tabs along the foot and its own player
  take their place, in their own order.
- **It's kept in settings.json,** as `playerBar` and `sidebarPages`, each
  button's or page's key and whether you hid it, and `swapSides`,
  `sidebarWidth` and `panelWidth`. A window as it comes stores nothing. A
  button or a page added later, as a plugin's, shows beside the one it
  follows as they come, not at the end.

## Reduced motion

MixMusic has no motion setting of its own: it follows your system's. While
the system asks for less motion (Reduce motion in macOS's accessibility
settings, Animation effects turned off in Windows' accessibility settings,
or animations turned off on a Linux desktop), MixMusic moves less:

- Aurora's lights, Anime's speed lines and Mochi's sparkles hold still,
  and so do the [now playing ground](#the-now-playing-ground)'s drifting
  cover lights and moving cover, and the cover behind the full-screen
  lyrics.
- The visualizer over the cover on the now playing page isn't drawn, and
  the cover shows whole.
- The card of what plays, at the sidebar's foot, doesn't turn over to show
  what plays next.
- The [wavy progress bar](#density-text-size-and-zoom) holds still, and
  goes flat at once when you pause.
- [Long titles on hover](#density-text-size-and-zoom) set to **Scroll**
  shows a tooltip instead of scrolling.
- A GIF behind the app, [of your own](#a-picture-of-your-own), holds its first
  frame.
- Lyrics timed [word by word](lyrics.md#word-by-word) fill each word as it's
  sung, but its letters don't rise, and a held note doesn't grow or glow.
- The [full-screen lyrics](lyrics.md#full-screen-lyrics) jump to each line as
  the song goes on, and their lines fade, blur and grow at once, rather
  than move on springs. Their ball doesn't hop or fly, squash or leave
  rings: it sits on the word being sung, and on the first word of the next
  line as it starts.
- What moves on springs, as a button you press or the mark of the page
  you're on, goes where it goes at once, and the head of a playlist or an
  album shows in the top bar at once as you scroll.
- The strip of [pull to refresh](settings.md#pull-to-refresh) opens and
  closes at once.
- The [picture of a music video](playing-music.md#the-picture-of-music-videos)
  waits for you to press play on the cover.
- The [full-screen player](desktop.md#the-full-screen-player)'s controls
  fade at once, and its ground holds still.
- On a [MacBook's notch](desktop.md#the-player-around-the-notch), the
  player's panel fades in place rather than growing, and its bars rest.

## Battery

**Lighter effects on battery**, in Settings › Appearance › Colour and type,
is on at first, so that a laptop gets it without a visit to Settings. While
it is on and this computer runs on battery, MixMusic eases off the effects
that cost power while music plays, and brings them all back when you plug
in. Turned off, MixMusic looks on battery as it does plugged in.

What moves on its own holds still, as under [Reduced motion](#reduced-motion):

- Aurora's lights, Anime's speed lines and Mochi's sparkles, and the
  [now playing ground](#the-now-playing-ground)'s drifting cover lights and
  moving cover, and the cover behind the full-screen lyrics.
- Greenroom's and Glasshouse's grounds take a new cover's colour without
  their fade, as the now playing ground does.
- The [wavy progress bar](#density-text-size-and-zoom), the mini player's
  too, and the bars of the notch.
- [Long titles on hover](#density-text-size-and-zoom) set to **Scroll**
  shows a tooltip instead of scrolling.
- Lyrics timed [word by word](lyrics.md#word-by-word) light each word whole
  as it starts, rather than filling it as it's sung, and the full-screen
  lyrics' ball and a break's dots hold still, as they do under Reduced
  motion.
- The [picture of a music video](playing-music.md#the-picture-of-music-videos)
  and a moving cover wait for you: a video or an album clip for its play
  button, and a GIF shows its first frame.
- The card of what plays at the sidebar's foot doesn't turn over to show
  what plays next.

Dialogs in Aurora and Glasshouse paint a solid surface in place of frosted
glass, as they do while the system asks for less transparency.

The visualizer still shows, at 15 frames a second at most, and so do
the drawings of plugins that animate. Only Reduced motion hides the
visualizer. What moves only as you touch it, as springs and pull to
refresh, follows Reduced motion alone.

MixMusic asks the system whether it runs on battery as it starts, as the
computer wakes and every 30 seconds, so that within 30 seconds of
unplugging, with music playing and nothing touched, the effects above are
still or solid; and within 30 seconds of plugging in, they all come back.
No restart is needed. A computer without a battery, or whose system doesn't
say, counts as plugged in. A phone follows its own battery the same way.

## Marketplace themes

The community makes more themes, which you install from the marketplace:
the Marketplace in the sidebar, or "get more themes" in Settings ›
Appearance › Theme. A theme you install joins the theme cards; "use it",
on its card in the marketplace or in the toast after the install, wears
it. [Marketplace](marketplace.md) tells more.

To make a theme of your own, start from [your look](#save-your-look-as-a-theme)
or from [Themes](themes.md), which lists every colour, font and corner a theme
sets, and shows a complete one. Put its folder in the themes folder ("open
themes folder" in Settings › Appearance › Theme), and run
**[Reload add-ons](marketplace.md#reload-add-ons)** from the command
palette. A theme that fails to load is listed under the theme cards, with
the reason.

## Language

MixMusic is in English and in 66 other languages. Choose one in Settings › Appearance › Language: **System**, the default, takes the first of the computer's preferred languages MixMusic has, or else English, and each language follows, named in itself. A choice applies at once, with nothing to restart. Dates, times and numbers follow the computer's region format, as [Settings](settings.md#appearance) tells.

- **English and Simplified Chinese** are the two languages a person wrote. Simplified Chinese names its translator in Settings › About.
- **The other 65 were translated by a machine**, and no speaker has read them through yet, so some words may be wrong. Settings › About › Translation says so in the language, with **fix the translation**, which tells how to send fixes on GitHub. A speaker who fixes a language's file can add their name to it, and Settings › About then names the translators ([Settings › About](settings.md#about) tells more). A message a language doesn't have yet shows in English.
- **Errors** MixMusic knows from the services and the system show in the language too, as [Settings](settings.md#appearance) tells. The logs keep every error in English.

The languages, by the name they are written in here:

- **Right to left:** Arabic, Hebrew, Persian and Urdu. The window is laid out mirrored: the sidebar on the right, rows from the right, the side panel on the left, and back arrows pointing right. The seek bars and their times, previous, play and next, the volume and the equalizer's bands, and the chart of Stats stay left to right in every language, as playback runs one way. Titles and lyrics read in the direction of their own text, so a Latin title keeps its order. [Right to left](architecture/right-to-left.md) tells how the views do it.
- **Named in the installer and by the system:** Arabic, Bulgarian, Catalan, Chinese (Simplified), Chinese (Traditional), Croatian, Czech, Danish, Dutch, Estonian, Basque, Persian, Finnish, French, Galician, Georgian, German, Greek, Hebrew, Hungarian, Armenian, Indonesian, Italian, Japanese, Korean, Latvian, Lithuanian, Macedonian, Malay, Norwegian Bokmål, Polish, Portuguese (Brazil), Portuguese (Portugal), Romanian, Russian, Serbian (in Cyrillic), Slovak, Slovenian, Albanian, Spanish, Swedish, Thai, Turkish, Ukrainian, Uzbek (in Latin letters) and Vietnamese. On Windows the installer speaks these, on macOS the app's own language list and its permission prompts do, and on Linux the desktop entry names MixMusic in them. Japanese, Chinese (Simplified) and Chinese (Traditional) take the framework's own translations for its menus and controls.
- **Named in English by the system:** Amharic, Azerbaijani, Bengali, Filipino, Gujarati, Hausa, Hindi, Kazakh, Khmer, Kannada, Malayalam, Marathi, Burmese, Nepali, Punjabi (in Gurmukhi), Sinhala, Swahili, Tamil, Telugu and Urdu. MixMusic itself shows in them, but the Windows installer, macOS's language list and the Linux desktop entry name MixMusic in English.

MixMusic's own typefaces hold Latin letters, and Roboto Flex, the Material themes' face, Greek and Cyrillic too, so the other scripts are drawn with fonts your system has.

To add a language, or to fix one, see [Contributing](https://github.com/fzn0x/mixmusic/blob/main/CONTRIBUTING.md#adding-or-fixing-a-language).
