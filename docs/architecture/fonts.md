# Letters no font draws

On Linux, MyGo draws a letter that no installed font has as empty space,
and gives the app no word of it (#673). MixMusic carries no font for
Chinese, Japanese and Korean letters, and few for other scripts, so the
app asks for itself, on Linux only: Windows and macOS draw these scripts
with fonts of their own, and the phones' systems too.

- **How MyGo picks fallback fonts** (read in MyGo 0.11.1,
  `internal/text/pango_linux.go`): Pango lays text out, and fontconfig
  finds the fonts and the fallback for what a font lacks. MyGo itself asks
  fontconfig only which family it would pick for a language that writes Han
  (`hanFamily`, through `FcFontMatch`). It has no way to tell the app that a
  run of text found no font, so the check is MixMusic's own.
- **The check** (`internal/fontcover`): `Find` tells the scripts of a text,
  from the ranges of the Unicode: Han, kana, hangul, Thai, Devanagari,
  Bengali, Hebrew, Arabic, Ethiopic and emoji. For each script it asks
  fontconfig, loaded with purego as MyGo's text engine loads it, once:
  `FcFontMatch` for the language of the script (`ja` for kana, `ko` for
  hangul, `th`, `hi`, `bn`, `he`, `ar`, `am`; Han counts as covered by a
  font of `zh-cn`, `zh-tw`, `ja` or `ko`), then whether the font it picks
  lists the language, as `fc-list :lang=ja` does; for emoji, whether the
  font picked for U+1F600 has it. The answer is kept for the run, and the
  question runs off the interface's thread (`Watch`). In the Flatpak,
  fontconfig sees the sandbox's fonts, which are the ones MixMusic draws
  with.
- **Where the shell looks** (`missingfont.go`): a track row's title,
  artists and album, the track that plays, and each line of lyrics, in the
  main window, while `fontNotice` (Settings › Desktop) is on. A script is
  asked about once, never once for each row.
- **The toast**: once for each kind of letters in a run (`Watch.Take`),
  with the action **How to fix**, which opens Troubleshooting. It names the
  package of the system, from the `ID` and `ID_LIKE` of `/etc/os-release`
  (`DistroOf`), or gives the general advice for another system.
- **The packages**, by distribution, as their package search pages list
  them (checked on 2026-12-09):
  - Debian and Ubuntu: `fonts-noto-cjk`; `fonts-noto-core` for Thai,
    Devanagari, Bengali, Hebrew, Arabic and Ethiopic (its file list has
    their Noto Sans); `fonts-noto-color-emoji`
    (packages.debian.org, packages.ubuntu.com).
  - Fedora: `google-noto-sans-cjk-vf-fonts`, one package for each script
    as `google-noto-sans-thai-vf-fonts`, and `google-noto-color-emoji-fonts`
    (packages.fedoraproject.org).
  - Arch: `noto-fonts-cjk`; `noto-fonts` for the other scripts (its file
    list has their Noto Sans); `noto-fonts-emoji` (archlinux.org/packages).
  - openSUSE: `google-noto-sans-cjk-fonts`, one package for each script as
    `google-noto-sans-thai-fonts`, and `google-noto-coloremoji-fonts`
    (download.opensuse.org's Tumbleweed repository).
