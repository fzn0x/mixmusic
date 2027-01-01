# Marketplace
<!-- docs: group=using order=80 -->

The MixMusic marketplace has community themes and plugins: install them,
enable plugins, see what a plugin can do and asks for, and reload add-ons.

Themes and plugins are add-ons: a theme sets MixMusic's colours, typefaces
and corners, and a plugin adds pages, commands and more. The community
makes them, and the ones in the marketplace were reviewed in the open, in
MixMusic's repository on GitHub.

## Open the marketplace

- **Marketplace** in the sidebar, the store icon;
- **get more themes** in [Settings › Appearance](look-and-feel.md#themes) ›
  Theme, or **get plugins** in [Settings › Plugins](settings.md#plugins);
- **Marketplace** in the [command palette](settings.md#the-command-palette)
  (<kbd>Ctrl</kbd> <kbd>K</kbd>, <kbd>⌘</kbd> <kbd>K</kbd> on macOS);
- a [link](desktop.md#mixmusic-links) to one theme or plugin, as
  `mixmusic://marketplace/themes?theme=paper-mint`. The marketplace opens at
  its card, which has the keyboard's focus and an edge in your accent colour.
  A link never installs anything: you choose **install** there.

Its two pivots, **themes** and **plugins**, say how many of each there
are. Each add-on has a card: a preview, its name, version and author, what it
is in one sentence, and for a plugin, what it asks for.

A theme's preview is a small player drawn in the theme itself, as MixMusic
looks in it with your layout: its colours, its typefaces on a computer, its
sidebar, tiles and player bar, and a line of the full-screen lyrics in
[its own style of them](themes.md#lyrics), or Spotlight's. It keeps the
theme's colours in the high contrast form too: the card's own words take the
form's. A theme with a picture of its own shows that instead. Under its
description, a theme's card tells its license, what it is based on and its
own page, with links. Screen readers read a theme's card as one: its name,
whether it's dark or light, who made it, and whether it's installed, has an
update or is in use.

Each card is a stop of <kbd>Tab</kbd>: the arrows move from card to card, and
<kbd>Home</kbd> and <kbd>End</kbd> to the first and the last; <kbd>Tab</kbd>
goes on into the card's links and buttons. On a TV, the remote's arrows go
through each card's buttons in turn.

![The marketplace's themes: the Themes and Plugins pivots, the search box, the sort and the chips All, Dark, Light and Installed, and the cards of Blue Galaxy, Dracula, Neon Nights and Paper Mint, each drawn as a small player in its own colours, with its version and author, a line on what it is, its license and Install](shots/marketplace.webp)

The marketplace reads the community registry from GitHub when you open it,
and keeps it for ten minutes. Refresh the page (<kbd>F5</kbd>,
<kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>R</kbd> on macOS) to read it again sooner.

## Search, filter and sort

Over the cards of each pivot:

- **The search box** finds a name, an author, a tag or words of the
  description, whatever their case or accents. Every word you type must be
  there. <kbd>Esc</kbd> empties it.
- **The chips:** **All**, **Dark**, **Light** and **Installed** for themes,
  **All** and **Installed** for plugins.
- **Sort by:** **Newest first**, the day each reached the marketplace, or
  **A to Z**.

Under **Installed**, a theme or plugin you remove keeps its card, with
**install**, until the search or the chip changes.

While the search or a chip hides some, a line says how many show of how many,
and screen readers hear it once you stop typing. When nothing matches, **Clear
the search and filters** brings them all back. Each pivot keeps its own search
while the marketplace is open, and it goes once you leave the marketplace. A
[link to a card](#open-the-marketplace) that the search hides clears it.

## Install a theme

Choose **install** on its card. Once it's installed, a toast says so, with
**use it**, which wears the theme; the card has **use it** too, while you
wear another theme. An installed theme joins the
[theme cards](look-and-feel.md#themes) of Settings › Appearance, and works
with every [layout](look-and-feel.md#layouts) and option there.

While your themes follow the computer's light or dark mode, "use it" makes
it the theme of the mode the computer is in now, or by the time of day, of the
mode the hours show now.

## Try a theme

Choose **try it** on the card of a theme you haven't installed. MixMusic
wears it at once, in light and dark mode alike, and a bar at the top of the
window, on every page, says **Trying** and its name. Look around as you
like; the bar stays.

- **install** on the bar installs the theme and keeps it on.
- **Back to** your theme, or <kbd>Esc</kbd> on a computer, wears your own
  theme again. On a phone or a TV, the system's Back goes back a page as
  ever, and the theme stays on.

Nothing is saved while you try: close MixMusic and it opens in your own
theme. Your contrast, and the accent that follows the artwork, stay as you
set them. If the marketplace can't send the theme, its card says so and
nothing changes.

## Install and enable a plugin

![The marketplace's plugins: the cards of Sleep Timer and Spectrum, each with its version and author, a line on what it does, what it asks for, as "Asks for playback, storage", and Install](shots/plugin.webp)

1. Choose **install** on the plugin's card. MixMusic asks first:

   > Plugins can control the player, change your library and reach the
   > internet, whatever they ask for. Install plugins from authors you
   > trust.

   followed by what the plugin asks for.
2. Once it's installed, the toast offers **enable**. A plugin doesn't run
   until you enable it.
3. To enable it later, or turn it off, use its switch in Settings ›
   Plugins › Installed plugins. Enabling it there asks you to trust it
   first, as installing does.

A plugin that fails to start says why, in a notice and on its row in
Settings › Plugins ("failed:" and the reason); **reload** tries it again. A
card that says "made for an older MixMusic" is a plugin written for the
web interface of MixMusic 0.4 and before, which doesn't run until its
author moves it to the plugin API of MixMusic's own interface.

## What a plugin can do

A plugin runs in a JavaScript engine of MixMusic's own, inside MixMusic,
not in a browser. Through the [plugin API](plugins.md#the-api), it can:

- add **pages**, with an item of their own in the sidebar;
- add **commands** to the command palette, with keys you can change in
  Settings › Shortcuts, under "plugins";
- add **actions** to the menu of every track;
- add **widgets** to the now playing page, under the lyrics;
- control the **player** and the queue, and read what plays, and the
  spectrum of its sound;
- search YouTube Music and Spotify, and read albums, artists, playlists,
  radios and lyrics;
- add a **source of music**, a service MixMusic's own code leaves out,
  with your own sign-in there: its songs, albums, artists and playlists
  join search, and its tracks play as any track;
- read and change your **liked and disliked songs** and your mixes;
- read your **settings**, but not change them;
- show toasts and **desktop notifications**, open web pages in your browser,
  reach the **internet**, keep up to 1 MB of its own **storage**, and
  keep a sign-in in your system's credential store.

What it draws, it draws in your theme's colours and type. Everything it
added goes when you turn it off.
[How MixMusic works](how-it-works.md#themes-plugins-and-the-marketplace)
tells how plugins run, and
[the add-ons' part of the architecture](architecture/addons.md) shows the
code.

### What it asks for

A plugin's card and the question before you enable it list what it asks
for:

| It asks for | What it does |
|---|---|
| `playback` | controls the player |
| `network` | talks to the internet |
| `notifications` | shows desktop notifications |
| `storage` | keeps values between runs |
| `lyrics` | sees the lyrics of what plays, to translate them |

These tell you what the plugin does. They aren't enforced: every plugin can
use the whole API, which is why MixMusic asks you to trust it, and why the
community's reviewers read every line of it before it reaches the
marketplace.

A plugin that adds a source of music reaches its service through what the
service documents for apps, with your own account and keys: one that uses
a service's private API isn't listed in the marketplace, and MixMusic's
own code keeps to documented routes too.

## Update and remove

- When the marketplace has a newer version of an add-on you have, its card
  says **update to** and the version.
- **remove**, on a card, removes the add-on. If it was your theme, the default
  takes its place: [Mix](look-and-feel.md#the-built-in-themes), or Daylight
  for light mode. A plugin stops first.
- In Settings › Plugins, the trash button beside a plugin removes it, after
  asking.
  The plugin and its files are deleted; what it stored stays.
- Built-in themes say "built in", and can't be removed.

## Reload add-ons

**Reload add-ons**, in the command palette, finds the themes and plugins
in your add-ons folders again, reads your
[colour file](look-and-feel.md#colours-from-a-file) again, and starts
again the plugins that failed. **reload** in Settings › Plugins does the
same. Run it after you put an add-on in a folder yourself, or change one.

The folders are in MixMusic's
[data folder](data-and-privacy.md#the-data-folder), `addons/themes` and
`addons/plugins`: **open themes folder** in Settings › Appearance › Theme
and **open plugins folder** in Settings › Plugins open them.

## Make your own, and share it

- [Themes](themes.md) lists every colour, font and corner a theme sets,
  and shows a complete one.
- [Plugins](plugins.md) documents the plugin API, with its types, and how
  to try a plugin from the plugins folder.
- [community/README.md](../community/README.md) tells how to share yours:
  you add its folder to the repository in a pull request, and once it's
  merged, it shows in everyone's marketplace.
