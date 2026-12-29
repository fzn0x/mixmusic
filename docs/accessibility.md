# Accessibility
<!-- docs: group=start order=25 -->

MixMusic is for everyone who listens, with a screen reader, the keyboard
alone, large text, strong contrast or less motion. This page tells what works,
what doesn't yet, how to begin by ear, and how to tell us of a barrier.

## What MixMusic aims for

MixMusic aims for the [Web Content Accessibility Guidelines
2.2](https://www.w3.org/TR/WCAG22/) at level AA, as far as they fit an app. It
isn't there yet, and nobody outside the project has audited it. What keeps you
from using MixMusic is a bug, and is treated as one:
[tell us](#report-a-barrier).

## What a person has tried

MixMusic's tests read each page's names, roles and order the way a screen
reader gets them. That isn't the same as a person who listens. This table says
who tried what, and when. A row without a date is only checked by the tests.

| System | Screen reader | MixMusic | Tried |
|---|---|---|---|
| Windows 10 and 11 | NVDA | | not tested yet |
| Windows 10 and 11 | JAWS | | not tested yet |
| Windows 10 and 11 | Narrator | | not tested yet |
| macOS | VoiceOver | | not tested yet |
| Linux | Orca | | not tested yet |
| Android phones and tablets | TalkBack | | not tested yet |
| Android TV and Google TV | TalkBack | | not tested yet |
| iPhone and iPad | VoiceOver | | not tested yet |

You can [fill in a row](#help-test).

## First steps by ear

1. **Install MixMusic.** [Getting started](getting-started.md#install) has the
   file for each system. On a computer, a command does it with no window to
   go through on macOS and with Nix:
   `brew install --cask fzn0x/tap/mixmusic`, or
   `nix profile install github:fzn0x/mixmusic`.
2. **Open it.** macOS and Windows may warn you the first time, as Apple hasn't
   notarized MixMusic and its Windows installer isn't signed yet.
   [The first launch](getting-started.md#the-first-launch) says how to go on.
3. **Choose your services.** The first time, a dialog asks which music
   services MixMusic shows. Tick Spotify, YouTube Music, both or neither.
   YouTube Music needs no account.
4. **Play a song.** Press <kbd>Ctrl</kbd> <kbd>F</kbd> (<kbd>⌘</kbd>
   <kbd>F</kbd> on macOS), type its name and press <kbd>Enter</kbd>. With a
   screen reader on a computer, the focus goes on to the first song found, and
   <kbd>Enter</kbd> plays it. Without one,
   <kbd>Tab</kbd> to the songs, and press <kbd>Enter</kbd> on one.
5. **Pause it** with <kbd>Space</kbd>, on a song in a list too, but not while
   the focus is on another button or in a text field. The media keys do it from
   anywhere.

The command palette, <kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd>),
finds every command by its name: type a few letters, go through the list with
<kbd>↑</kbd> and <kbd>↓</kbd>, and press <kbd>Enter</kbd>.

On a phone or a tablet, search is a tab at the foot of the screen, and a double
tap plays a song.

## Keys worth knowing

On macOS, <kbd>⌘</kbd> takes the place of <kbd>Ctrl</kbd>, and <kbd>⌥</kbd>
that of <kbd>Alt</kbd>.

| Keys | What they do |
|---|---|
| <kbd>Ctrl</kbd> <kbd>K</kbd> | The command palette |
| <kbd>Ctrl</kbd> <kbd>F</kbd> | Search |
| <kbd>Enter</kbd> in the search box | Searches, and with a screen reader goes on to the first song found |
| <kbd>Tab</kbd>, <kbd>Shift</kbd> <kbd>Tab</kbd> | The next control, or the one before |
| <kbd>↑</kbd>, <kbd>↓</kbd> in a list of songs | The song before, or the next: the list is one stop of <kbd>Tab</kbd> |
| <kbd>Page Up</kbd>, <kbd>Page Down</kbd>, <kbd>Home</kbd>, <kbd>End</kbd> in a list | By a screen of songs, or to the first or the last |
| <kbd>Enter</kbd> on a song | Plays it |
| <kbd>Space</kbd> on a song | Pauses what plays, or plays on. In the mini player's queue, it plays the song |
| The menu key or <kbd>Shift</kbd> <kbd>F10</kbd> on a song | Its menu |
| <kbd>H</kbd>, <kbd>Shift</kbd> <kbd>H</kbd> | The next heading, or the one before |
| <kbd>→</kbd>, <kbd>←</kbd> on a song | On to its buttons, and back |
| <kbd>Shift</kbd> <kbd>Enter</kbd>, <kbd>Alt</kbd> <kbd>Enter</kbd> on a song | Adds it to the queue, or plays it next |
| <kbd>Alt</kbd> <kbd>↑</kbd>, <kbd>Alt</kbd> <kbd>↓</kbd> on a song of a mix or the queue | Moves it a place up or down |
| <kbd>Ctrl</kbd> <kbd>→</kbd>, <kbd>Ctrl</kbd> <kbd>←</kbd> | The next track, or the one before |
| <kbd>Ctrl</kbd> <kbd>J</kbd> | Shows or hides the queue |
| <kbd>Alt</kbd> <kbd>1</kbd> to <kbd>Alt</kbd> <kbd>5</kbd> | Home, Library, Liked songs, Now playing, Explore |
| <kbd>Escape</kbd> | Closes a dialog, a menu or a panel |

<kbd>H</kbd> goes to the song that plays, on a computer, then to the page's
title and its sections, then to the queue's or the lyrics' beside it, and round
again. In a long queue, it goes to the headings near what shows. <kbd>Tab</kbd>
goes on from there, to the controls under the heading, from one button to the
next. YouTube's keys work too: <kbd>/</kbd> to search,
<kbd>K</kbd> to play or pause, <kbd>J</kbd> and <kbd>L</kbd> to go back and
forward, <kbd>Shift</kbd> <kbd>N</kbd> for the next track, and <kbd>M</kbd> to
mute. In a text field, all of these type.

[Every shortcut](settings.md#keyboard-shortcuts) has its list. **To change
one,** open Settings › Shortcuts, choose **change** on its row, and press the
keys: [Change a shortcut](settings.md#change-a-shortcut). Do so where your
screen reader has a use of its own for a key. These commands have no keys at
first, and are worth giving some:

- **Say what's playing** says the title, the artists and the time.
- **Say this line of the lyrics** says the line being sung.
- **Go to the last message** puts the focus on the button of the newest
  message, as **undo**.

The first two can be [global shortcuts](desktop.md#global-shortcuts), which
work from any app.

## With a screen reader

MixMusic is an app of its own, not a web page. Each control has a name, a role
and a state, and [what your screen reader says](playing-music.md#what-your-screen-reader-says)
tells how songs, lyrics and messages are read. Each new song is read as it
starts. Two switches in Settings › Playback › Screen reader turn that off, and
have the lyrics read as they're sung.

- **NVDA and JAWS, on Windows.** Go through MixMusic with <kbd>Tab</kbd> and the
  arrow keys. The keys of [Keys worth knowing](#keys-worth-knowing) go to
  MixMusic as they are. Each song in a list is a button named by its title and
  its artists. In NVDA, object navigation reaches the text between the controls,
  and, one step out of a song's button, all that its row shows. NVDA's own keys
  for a web page work in web pages and in a few apps it knows, and MixMusic isn't
  one of them. It has <kbd>H</kbd> and <kbd>Shift</kbd> <kbd>H</kbd> of its own
  for the headings, and <kbd>Tab</kbd> goes from button to button, as
  <kbd>B</kbd> does on a web page.
- **Narrator, on Windows.** <kbd>Ctrl</kbd> <kbd>⊞ Win</kbd> <kbd>Enter</kbd>
  starts it, and stops it. In its
  [scan mode](https://support.microsoft.com/en-us/accessibility/windows/narrator/chapter-3-using-scan-mode),
  turned on with the Narrator key and <kbd>Space</kbd>, <kbd>H</kbd> goes to the
  next heading, as a page's title, its sections and Home's shelves, and
  <kbd>D</kbd> to the next part of the window: the sidebar, the search, the page,
  the panel and the player bar. The headings' levels tell what is under what:
  1 is the song that plays, 2 the title of a page, a panel or a dialog, 3 a
  section, and 4 a part of one. On Now playing, which the song names, the
  sections are at 2. Turn scan mode off to use MixMusic's own keys.
- **VoiceOver, on a Mac.** <kbd>⌘</kbd> <kbd>F5</kbd> starts it, and stops it.
  Its [rotor](https://support.apple.com/guide/voiceover/general-commands-cpvokys01/mac),
  <kbd>⌃</kbd> <kbd>⌥</kbd> <kbd>U</kbd>, lists the headings and the parts of the
  window. For <kbd>Tab</kbd> to reach every control, turn on Keyboard navigation
  in System Settings › Keyboard.
- **Orca, on Linux.** On GNOME, <kbd>Super</kbd> <kbd>Alt</kbd> <kbd>S</kbd>
  [starts it, and stops it](https://help.gnome.org/gnome-help/a11y-screen-reader.html).
  Go through MixMusic with <kbd>Tab</kbd> and the arrow keys: Orca can read its
  controls, and can't press them by itself.
- **TalkBack, on Android.** Hold both volume keys for a few seconds, where the
  [shortcut is on](https://support.google.com/accessibility/android/answer/6007100).
  A **More** button on each song and tile opens its menu, which a finger that
  rests on them opens otherwise.
- **VoiceOver, on an iPhone or an iPad.** Settings › Accessibility › VoiceOver
  turns it on, or a triple click of the side or the Home button, once you
  [set that up](https://support.apple.com/en-us/111771). The **More** buttons
  are there too.

## With low vision

- **Text size.** MixMusic's text starts at the text size you set for your
  system, and **Text size** makes it larger still, up to twice its usual size.
- **Zoom** makes everything larger, up to 200%: <kbd>Ctrl</kbd> <kbd>=</kbd> and
  <kbd>Ctrl</kbd> <kbd>-</kbd>, and <kbd>Ctrl</kbd> <kbd>0</kbd> for 100%. Both
  are in Settings › Appearance:
  [Density, text size and zoom](look-and-feel.md#density-text-size-and-zoom).
- **High contrast.** While your system asks for more contrast, every theme shows
  text at 7:1 or more on solid grounds, with strong borders. Settings ›
  Appearance › Theme turns it on by hand:
  [High contrast](look-and-feel.md#high-contrast).
- **Contrast otherwise.** Text has a contrast of 4.5:1 or more in every built-in
  theme, in an accent colour too. [Themes](look-and-feel.md#themes) lists the
  light and the dark ones.
- **Less motion.** While your system asks for it, MixMusic's animations hold
  still or jump to their end: [Reduced motion](look-and-feel.md#reduced-motion).
- **The focus** has a ring as you go by the keyboard, a wider one in high
  contrast.

## Known limits

- With TalkBack or VoiceOver, a menu longer than the screen, as a song's on a
  small phone, doesn't scroll along as you swipe through it. With TalkBack,
  scroll it with two fingers. VoiceOver reads and presses all of it.
- A plugin's page is as accessible as its author made it.
- The sign-in windows of Google and Spotify are their own web pages.

[Every known barrier](https://github.com/fzn0x/mixmusic/issues?q=is%3Aopen+label%3Aaccessibility)
is on GitHub.

## Report a barrier

[Open the form](https://github.com/fzn0x/mixmusic/issues/new?template=accessibility.yml)
and write what you tried, what you heard or what happened, and what you
expected. It asks for your system and your screen reader, and for no picture.
Settings › About shows MixMusic's version. Any language will do.

## Help test

Twenty minutes with your screen reader tell more than all of MixMusic's tests.
Install it, play a song, find one of your own, change the queue, and open the
lyrics. Then [send a report](#report-a-barrier), also when all went well: it
fills in a row of [the table](#what-a-person-has-tried), with your screen
reader's version and the date. If you like, [Credits](credits.md) names you.
