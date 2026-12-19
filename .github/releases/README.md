# Release pages

Each MixMusic release on GitHub shows a short page that people read in a
minute: what this version is about, its best new features, what got better
and what was fixed, how to install it, and where to learn more. This folder
holds those pages, one per version, as `vX.Y.Z.md`. Anyone preparing a
release writes it in the release PR, people and coding agents alike, and the
maintainer approves it there.

The [release workflow](../workflows/release.yml) publishes `vX.Y.Z.md`, then
the Install, Links and Build sections of
[release-notes.md](../release-notes.md), with the run and the commit filled
in, then the Full Changelog link. A release whose page is missing doesn't
start. CHANGELOG.md keeps every change in detail, with its issue: the page
links to it and doesn't repeat it.

## What a page holds

1. **One or two sentences** on what this version is about, first: MixMusic
   shows a release's first paragraph when it offers the update. Call a
   release that only fixes things a hotfix.
2. **A banner image**: MixMusic's own screens, for example the laptop and
   phone of the website's home page, in a 3D view, with the version.
3. **Highlights**: three to six headline features, a bold name and one
   sentence each. The biggest can have an image of their own.
4. **What's new**, **Improved** and **Fixed**: short bullets, grouped by
   area, starting with it: "Playback: …", "Lyrics: …", "Phones: …". Many
   small fixes of one area make one bullet. Leave out tests, CI and changes
   people can't see.

The Install, Links and Build sections come from the template: don't write
them in the page.

## How to write it

- **No issue or pull request numbers**, and no links to them: the page is
  not an index of pull requests. The release workflow refuses a page that
  has `#123`, `owner/repo#123`, `GH-123`, `/pull/123` or `/issues/123`,
  before anything builds.
- **Whole addresses.** Links go to `https://…` addresses or anchors: a
  path relative to this folder works in the PR but not on the release page,
  and the workflow refuses it.
- **Plain words.** One change per bullet, about 20 words at most, saying what
  people get. No code names, file names, settings keys or APIs, and a
  Settings › path only when it is the way to find the feature.
- **Short.** Aim for under 4,000 characters in the page: the template adds
  about 4,400, the links of every download.
- **Wrap freely.** GitHub breaks lines where the file does, so the workflow
  joins each wrapped bullet and paragraph into one line, as it did for
  CHANGELOG.md.
- **Images** are committed in this folder, as `vX.Y.Z-banner.webp` with a
  `.webp.json` sidecar telling where it came from, and named by file alone:
  `![MixMusic X.Y.Z](vX.Y.Z-banner.webp)`. The PR shows them so, and the
  workflow points them at the tag's own commit, which never moves.
- **Only MixMusic's look.** No compared player's name, logo or look. Music
  that shows on a screen is the website's own, Kevin MacLeod's, with the
  covers made for the site.

[v0.5.14.md](v0.5.14.md) is the first page written this way.
