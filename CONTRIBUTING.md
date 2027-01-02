# Contributing
<!-- docs: group=project order=10 -->

Thank you for helping. There are three ways in: themes and plugins for the
community registry, fixes and features of the app, and reports of what does
not work.

## Themes and plugins

[community/README.md](community/README.md) tells how to share a theme or a
plugin: a pull request adding one folder.

## The app

You need [Go](https://go.dev/dl/) 1.27.3 or later and [Bun](https://bun.sh) 1.4 or later, which reads `bun.lock`.

```sh
git clone https://github.com/fzn0x/mixmusic
cd mixmusic
bun install
bun run dev
```

`bun run dev` builds the app, starts it, and rebuilds it as you edit it.
Development builds keep their data apart from an installed MixMusic, under
the name `MixMusic Dev`.

MixMusic is built with [MyGo](https://github.com/egoist/mygo), at the
version go.mod names. `bun run dev` and `bun run build` run the MyGo CLI of
`package.json`, which has to be that version. Go runs the same CLI without
Bun, and the commands below that name `mygo` run it so:

```sh
go run github.com/egoist/mygo/cmd/mygo@$(go list -m -f '{{.Version}}' github.com/egoist/mygo) dev
```

On a Mac, `bun run build` makes an app for that Mac's chip alone, and tells it
to take the updates of the release's app, which is for both
([tools/ownbuild](tools/ownbuild)). A build that Go runs isn't told so, and
refuses them.

MyGo needs no C compiler or development packages: it loads the system's
libraries as the app runs. On Linux, that is GTK 4.14 or later, WebKitGTK
6.0 and a Vulkan driver, with PulseAudio (or PipeWire's) or ALSA for sound
and `libsecret` for the keyring: on Debian 13 and Ubuntu 24.04 or later,
`sudo apt install libgtk-4-1 libwebkitgtk-6.0-4 mesa-vulkan-drivers libpulse0 libsecret-1-0`;
on Fedora 40 or later, `sudo dnf install gtk4 webkitgtk6.0 mesa-vulkan-drivers pulseaudio-libs libsecret`.
Older systems, as Ubuntu 22.04 and Debian 12, have older GTK and WebKitGTK:
use a newer system, or a container or virtual machine of one. The tray icon
goes over D-Bus and needs no library. macOS needs version 13 or later.

A copy you build has no Discord application of MixMusic's: Discord's
Developer Terms keep an application's ID out of open-source code, so only
the release's builds link one in, from the `DISCORD_APP_ID` secret (see
[Signing and Homebrew](#signing-and-homebrew)). Your copy shows nothing on
Discord until you paste the ID of an application of your own in Settings ›
Desktop, as [docs/desktop.md](docs/desktop.md#your-own-discord-application)
tells. To link yours into a build instead, set `DISCORD_APP_ID` to its ID
for `.github/scripts/build.sh` or `.github/scripts/android-build.sh`,
which pass it on as
`MYGO_LDFLAGS="-X github.com/fzn0x/mixmusic/internal/settings.DefaultDiscordAppID=<ID>"`;
`bun run build` takes that `MYGO_LDFLAGS`, and `bun run dev` none.
Never commit an application's ID.

For phones and tablets, `mygo doctor` says which tools a computer
has, and how to get those it lacks. On any system with the Android SDK,
its NDK and a JDK from 17 on, `bun run dev -- -platform android` runs
MixMusic in the emulator, or on a phone `adb` reaches, and
`bun run build -- -platform android/arm64` builds an APK. iPhone and iPad
need a Mac with Xcode: `bun run dev -- -platform ios` runs MixMusic in the
simulator, or on a device with `-device`.
[Phones and tablets](docs/architecture/phones.md) tells how MixMusic
builds for them, and what CI checks there.

An Android build shows what plays on Discord only with Discord's Social
SDK (#1151), which Discord's terms keep out of this repository. Download
it with a Discord developer account: in Discord's
[developer portal](https://discord.com/developers/applications), an
application of yours, its Social SDK page's form, then Downloads. Unzip
it, and set `MIXMUSIC_DISCORD_SDK` to that folder, which holds
`lib/release/discord_partner_sdk.aar` and `License-Notices.txt`, for
`bun run build` or `bun run dev`, with a JDK from 17 to 21, as Prefab
stops on newer ones; CMake from the Android SDK Manager builds the
module's C. Without it, the APK has no Discord rows, and the
TV build never takes it. Never commit the SDK here, nor share it apart
from the app. The release's, the betas' and the nightly's APKs and IPA
take it from a private repository with a read-only key: step 7 of
[Signing and Homebrew](#signing-and-homebrew) tells what it holds, and how
a newer SDK goes there. [License](docs/license.md#mixmusic-for-android-with-discords-social-sdk)
tells what that means for the APK.

An iPhone or iPad build shows what plays on Discord with the same SDK,
for a Discord account its user links (#1151), and as the Discord
application whose ID the build holds: MixMusic's own in the release's,
the betas' and the nightly's IPA, and one of yours in a build you make, as
MixMusic's ID stays out of the source. In
Discord's [developer portal](https://discord.com/developers/applications),
on your application's OAuth2 page, add the redirect
`discord-<ID>:/authorize/callback`, with your application's ID, and turn
on Public Client, as MixMusic has no server to exchange the code; send
its Social SDK page's form, then download the SDK from Downloads, as for
Android. Unzip it, and on the Mac build with `DISCORD_APP_ID` set to the
ID and `MIXMUSIC_DISCORD_SDK` to the SDK's folder, which holds
`lib/release/discord_partner_sdk.xcframework` and `License-Notices.txt`:

```sh
DISCORD_APP_ID=<ID> MIXMUSIC_DISCORD_SDK=~/discord_social_sdk bun run dev -- -platform ios -device "<its name>"
```

That signs the app with your Apple ID and installs it. With
`bash .github/scripts/build.sh ios/arm64` in place of `bun run dev` and
what follows, you get an unsigned IPA, as the release's is, for a
sideloading tool to sign and install
([Getting started](docs/getting-started.md#install)).

`mygo.config.ts` registers the scheme `discord-<ID>`, which Discord's page
sends the user back through, and lets MixMusic find the Discord app;
`internal/discordphone/swift/Package.swift` adds the SDK's xcframework,
which the app embeds, and the module's shim over it.
Without both variables, the build leaves the SDK out, and the app has no
Discord rows. Never commit the SDK, nor your application's ID. The SDK's
warnings and errors go to the app's standard error, which Xcode's console
shows.
[License](docs/license.md#mixmusic-for-iphone-and-ipad-with-discords-social-sdk)
tells what that means for the app.

Before you open a pull request:

```sh
gofmt -l .                      # prints nothing
go vet ./... && GOOS=linux go vet ./... && GOOS=darwin go vet ./...
bun run build:plugins           # the community plugins' JavaScript, which tests run
go test ./...
bun run typecheck
go run ./tools/registry -check
```

[docs/architecture](docs/architecture/README.md) tells where things live. A few
rules keep the project healthy:

- **Every system.** Changes must build for macOS, Windows and Linux; `GOOS=linux go vet ./...` and `GOOS=darwin go vet ./...` check them from Windows.
- **The ASIO® package is GPL only.** `internal/audio/asio` translates
  Steinberg's ASIO SDK under the GPL, version 3, and takes contributions
  under it only, never under the MIT license: don't copy from it into other
  files. Only files built for `windows && (amd64 || arm64) && !noasio`
  import it, so that `GOOS=windows go vet -tags noasio ./...` and
  `GOOS=windows GOARCH=arm64 go vet -tags noasio ./...` build MixMusic
  without it, under either licence. ASIO is a registered trademark of Steinberg Media
  Technologies GmbH.
  <img src="docs/trademarks/ASIO-compatible-logo-Steinberg-TM-BW.svg" width="150" class="trademark" alt="The ASIO Compatible logo. ASIO is a registered trademark of Steinberg Media Technologies GmbH.">
- **The theme contract is public.** Community themes set the tokens of
  [docs/themes.md](docs/themes.md): colors, fonts and a radius. Rename or
  remove one only with a plan for the themes that set it, and document new
  ones there.
- **The plugin API is public.** Change `internal/plugins/api.js`,
  `sdk/index.d.ts` and [docs/plugins.md](docs/plugins.md) together; the
  typecheck checks the community's plugins against the types.
- **Tests do not need the network.** Parsers are tested on recorded
  responses in `testdata/`; live tests run only with `MIXMUSIC_LIVE=1`.
  The Opus decoder's conformance test runs when `OPUS_TESTVECTORS` names
  the folder of the
  [RFC 8251 test vectors](https://opus-codec.org/static/testvectors/opus_testvectors-rfc8251.tar.gz),
  which CI downloads. The tests that open the audio device, silently, run
  only with `MIXMUSIC_AUDIO=1`, which CI sets on Linux and macOS, and those that compare the native engine's
  sound with Chromium's Web Audio when `MIXMUSIC_BROWSER` names a Chromium
  browser, as `msedge.exe`.
- **Honest errors.** When a service refuses something, say what and how to
  get past it, in the words of the interface.

## Keeping changes apart

Many pull requests are open at once, and one that merges shouldn't make the
others conflict. So a feature lives in files of its own: adding one touches
those files and a few new ones, not a shared list or a shared struct.

Each pull request branches off main, and only main merges into it. One
built on another's branch carries the other's changes a second time once
that one is squashed into main, and conflicts: a pull request that needs
another waits for it to merge. CI's Overlap check ([tools/overlap](tools/overlap/main.go))
merges the pull request with each other open one, as text, in seconds, and
fails on a conflict, naming the other and the files. The pull request pushed
last changes so that they don't touch the same lines, as below, or waits for
the other to merge. Drafts aren't in the set. Two that pass alone can still
fail together, as when one changes a function the other's new code calls:
main's CI, which runs everything after each merge, finds those. The tool's
`-build` still builds and tests the whole set, run by hand.

- **Settings.** A setting lives in its section's struct in
  `internal/settings`, in that section's file, such as `Playback` in
  `internal/settings/playback.go`, with its default in `defaultPlayback()`
  and its clean-up in the section's `clean` beside it. Each field has a doc
  comment of its own, so a new field never makes gofmt re-align the ones
  beside it. `settings.json` stays flat: the sections are embedded. A
  literal names the section, as in
  `settings.Settings{Playback: settings.Playback{Volume: 1}}`: editors'
  gopls doesn't read a section's field set on `Settings` itself, which
  Go 1.27 compiles, and a test keeps it so. Add the key to
  `testdata/full.json` with a value that isn't its default, and rewrite
  `testdata/default.json` with
  `go test ./internal/settings -run TestDefaultFile -update`.
- **The settings page.** A setting's row lives in its feature's file, as
  `settings_surround.go` does, and registers itself from `init()` with
  `addSettings(place, order, build)`: a place is a tab, as `"playback"`,
  or a group, as `soundRows`. Orders go up in tens, so a new row slots in
  between. Two rows at the same order stop MixMusic at start-up, so the
  tests catch it; the second to merge takes another number. Nothing edits
  a central list or switch.
- **Options, not arguments.** When a function or an interface method would
  take one more argument, give it an options struct whose zero value keeps
  what it does today, and add a field, as `audio.Cue` does for how a track
  starts. Don't add bool or positional arguments to interfaces that tests
  fake.
- **Test fakes.** Fakes embed the do-nothing doubles of
  `internal/player/playertest` (`Services`, `Stream` and `Device`), and
  override only what the test needs. A new method on one of the player's
  interfaces goes there too, doing nothing.
- **Tests.** A feature's tests go in a test file of their own, named after
  the feature, such as `speed_test.go`, not at the end of a shared one.
- **Docs.** Each part's docs are a file of their own in
  [docs/architecture](docs/architecture/README.md), which nothing lists by
  hand. A feature that is a part of its own, such as podcasts, gets a new
  file there; one that adds to a part goes in that part's file, beside
  what it's nearest to.
- **Settings docs.** A new setting gets a line of its own in its group of
  [docs/settings.md](docs/settings.md), beside the closest one, not at the
  end.
- **Beside, not at the end.** Where a change has to add to something
  shared, such as a field of `app.Options`, a check of a condition or an
  item of a list, it goes beside the ones it's nearest to. The end, and
  the top, are where every other change adds too.
- **The changelog.** A change people will notice adds a file of its own to
  changelog.d, as [Commits](#commits) tells.
- **Small files.** Keep files small, and name them after what they hold.
  Split a file when two features that have nothing to do with each other
  keep editing it.

## How the interface behaves

What the interface shows and what a press does are settled before the code.
A feature people see starts with a list in its issue:

- **What shows, in each state:** while it loads, once it came, with nothing
  to show, after a refusal, offline.
- **With what else:** each setting and choice that decides the same part of
  the window, on and off.
- **Where:** each place it shows in, as the now playing page, the full-screen
  player, the mini player and a phone's sheet, and what is left as the user
  goes from one to another.
- **The way back** from each press.

Its tests go through that list. What none of them can try is named in the
pull request, and tried before a release.

What a press does:

- **A control tells what shows.** A switch that reads on, a choice that
  reads chosen and a button that says "Show the cover" agree with the page
  at that moment.
- **There and back.** Pressing a switch twice, or choosing something and
  then what was chosen before, brings back the window and the settings as
  they were. What can't go back by design, as a dislike that plays the next
  song, is named in the test with the reason.
- **What the user chose shows.** Where several settings decide the same part
  of the window, one order between them is written where the code picks, as
  a music video's picture, an album's moving clip, then the cover. A choice
  made for one song or one page holds over the setting for all of them.
- **The same in every place.** The now playing page, the full-screen player
  and a phone's sheet show the same for the same state, and what can be
  chosen in one can be taken back in it. What shows in one place, hides, then
  shows in another has that one's place and size.

What the window shows:

- **Each state is whole.** Whatever was pressed, each control has a name and
  stays within the window, from a phone 320 wide to a wide screen. What a
  press brings wraps or shrinks rather than run past the side.
- **Messages say what MixMusic knows.** Write "Couldn't find a video", not
  "There is no video". A refusal tells who refused and what to do.
- **Nothing shows is a state too.** A part with nothing to show tells why, or
  goes, and never stays blank.

[client/behaviour_test.go](client/behaviour_test.go) holds the app's pages to
the parts of it that a test can try on any control. `TestControlsThereAndBack`
opens the pages of `accessPaths` as a computer 1280 wide and a phone 320 wide
show them, and presses each switch and each choice that shows beside its
others, those that another one brings among them. After each press the control
tells it, a setting is saved and the window is whole, and after the way back
the window and the settings are as they were. A new switch or choice of those
pages is tried with no test of its own. These need one: a drop-down list, a
slider, a field, a control that stays off until another page's setting is on,
and a page that `accessPaths` lacks, unless you add it there.

`TestCoverOrPicture` shows how to try what settings decide together: the cover
or the music video's picture, with both settings of the videos on and off and
a song's own choice, on the now playing page, in the full-screen player and on
a phone's sheet. A feature like it gets a test like it.

A test of the interface presses what the user presses and reads what the
window shows, by its words and names (`tt.Find`, `tt.AccessNamed`), not only
the setting or the field behind it. A fix starts with a test that follows the
report's steps and fails without it. A rule that picks among a service's
answers, as which video is a song's, is tried on answers the service gave,
those it should turn down among them. These tests draw no web view and no
part of the system's own: a feature with one is also run in the app, on each
system it differs on.

## When CI fails

CI tries again what fails for a reason that isn't the change's, so that
a red check means something is wrong:

- **Flaky tests.** CI runs the Go tests with
  [tools/gotest](tools/gotest/main.go), which runs a test that fails
  again, up to 3 more times. One that passes then is reported as flaky:
  a warning on the run, and a line in its summary. Look into it all the
  same. The website's page checks run again up to twice, and
  Playwright's report shows those that pass then as flaky.
- **Downloads.** Installs and downloads try again, waiting longer each
  time: Go's modules, Bun's and npm's packages, the browsers, Homebrew,
  Docker images and files fetched with curl for up to 30 or 45 minutes
  (`.github/scripts/retry.sh`), and Nix and its binary cache for up to 45
  (`nix-retry.sh` and the install-nix action).
- **Whole runs.** A run of CI, Linux app, Site pages, Pages, Cloudflare or
  Flathub that fails runs its failed jobs again by itself, waiting longer
  each time, for up to 5 hours (`rerun.yml`). Jobs GitHub cancelled before
  any runner took them, as when its macOS runners run short, run again
  past the 5 hours.

A failure that's left after all that is real: a test or a step that
fails every time it's tried. Fix it rather than run it again.

## Commits

Commits follow [Conventional Commits](https://www.conventionalcommits.org),
one change per commit:

```
feat(player): crossfade between tracks
fix(youtube): read albums without a year
docs: explain the plugin storage
```

Types: `feat`, `fix`, `perf`, `refactor`, `docs`, `test`, `build`, `ci`,
`chore`. Scopes name the part changed: `app`, `player`, `ui`, `theme`,
`themes`, `plugins`, `youtube`, `spotify`, `stream`, `match`, `lyrics`,
`library`, `addons`, `community`, `sdk`, `tools`.

A change people will notice also gets an entry in the changelog: a file in
[changelog.d](changelog.d/README.md), in the folder of its section as
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) has them (`added`,
`changed`, `removed`, `fixed` and so on), named after its issue, such as
`changelog.d/fixed/101-stream-retry.md`. It holds the entry as
[CHANGELOG.md](CHANGELOG.md) has them, a Markdown list item. Pull requests
don't edit CHANGELOG.md itself, so they never conflict over it;
`go run ./tools/changelog -print` shows the entries of the next release.

## Releases

1. Run `go run ./tools/changelog`, which folds the entries of changelog.d
   into `## [Unreleased]` in CHANGELOG.md and deletes them. Rename
   `## [Unreleased]` to `## [x.y.z] - YYYY-MM-DD`, add an empty
   `## [Unreleased]` above it, and update the links at the foot of the file.
2. Write the release's page, `.github/releases/vx.y.z.md`: a sentence or
   two, then a banner, then a short summary in plain words, with no issue
   numbers, as [.github/releases/README.md](.github/releases/README.md)
   tells.
3. Set `version` in package.json to `x.y.z`, write what's new on Android
   for [the store listing](#the-store-listing), and commit them as
   `chore: release vx.y.z`.
4. Tag the commit and push it with the tag:

   ```sh
   git tag -a vx.y.z -m "MixMusic vx.y.z"
   git push origin main vx.y.z
   ```

The tag runs [the release workflow](.github/workflows/release.yml). Before
anything builds, it checks that the tag, package.json and CHANGELOG.md agree,
that the release has a page that names no issue and links nothing a
release page can't reach, and that the `DISCORD_APP_ID` secret is set and
is an ID. Then it builds the apps of every system, and
publishes the release with its page, the install, links and build sections
of [.github/release-notes.md](.github/release-notes.md), and `SHA256SUMS`. To
build a tag again, run the workflow from the Actions tab with the tag.

A dry run tries the workflow of a branch, before it holds a release, on
the branch's own code: it builds and signs every download as a release
would, keeps them as the run's artifacts, and publishes nothing. Give it
package.json's version as the tag. Without the upload key, it signs the
APK with a key of its own, which it throws away, and without
`DISCORD_APP_ID` it builds without MixMusic's Discord application, and
the IPA without Discord's SDK. The phones' APKs
still need Discord's SDK, through the secret `DISCORD_SDK_DEPLOY_KEY`, as
a release's do: without it, as in a fork, they fail.

```sh
gh workflow run release.yml --ref <branch> -f tag=v<version> -f dry_run=true
```

The [website](site/templates/index.html)'s download buttons take the files of
the release that the template's `version` names, or, when GitHub's API
tells another as the latest, of that one. Once a release is published, set
`version` to it, for when the API does not answer, and the same number in
the two texts of `site/i18n` that say it; not before, as its files aren't
there yet. The files' names are those of the
[release notes](.github/release-notes.md), which a test compares.

The release has four APKs for Android phones and tablets, one of every
chip and one of each chip, and four of the TV build, signed with
MixMusic's upload key (see
[Signing and Homebrew](#signing-and-homebrew)): when their job fails, or
the key isn't there, the release goes out without them, and their line
leaves the release notes.

The release has an unsigned IPA for iPhone and iPad (#1463), from
[ios-ipa.yml](.github/workflows/ios-ipa.yml), which the betas and the
nightly build with too, and `mixmusic-altstore.json`, the source that
AltStore Classic and SideStore install and update MixMusic from, which
[tools/altstore](tools/altstore) writes from that IPA. No secret signs
them: the user's own Apple ID does, on their device. When the job fails,
the release goes out without the IPA, with the source of the release
before it, and the line of both leaves the release notes; running the
failed jobs again adds them.
[Phones and tablets](docs/architecture/phones.md#releases) tells what the
job checks.

The release has a Flatpak for each architecture too, which the workflow
packs from the Linux build's x64 and Arm64 archives (see
[The Flatpak](#the-flatpak)). Their releases come from CHANGELOG.md's
headings, so they need no step of their own; when one's job fails, the
release goes out without it, and running the failed jobs again adds it.

Installed apps update themselves from the latest release. Its update files are
signed with the key whose public half is `updates.publicKey` in
[mygo.config.ts](mygo.config.ts); the secret half is the repository's
`MYGO_UPDATER_PRIVATE_KEY` secret, which the workflow signs with. Without it, the
release has no update files and apps stay on the version they have.

The update files name a patch from each of the releases before, up to three,
which their copies download in place of the whole app. The build makes them from
those releases' archives, on Linux and macOS with a `mygo` that
[tools/mygocli](tools/mygocli) builds, as their files' names aren't MyGo's. When
a system has no patch from the release before, a dry run fails, and a release
goes out with a warning on its run's page.

### The store listing

[fastlane/metadata/android](fastlane/metadata/android) holds what F-Droid's
apps show of MixMusic, a folder for each language, in the layout
[F-Droid reads](https://f-droid.org/docs/All_About_Descriptions_Graphics_and_Screenshots/):

- `title.txt`, `short_description.txt` and `full_description.txt`, of 50, 80
  and 4,000 characters at most. The description takes a little HTML, such as
  `<b>`, and no links. It says only what MixMusic does on a phone.
- `changelogs/<versionCode>.txt`, what's new on Android in a version, in 500
  characters at most. The versionCode is the version's major × 10000 +
  minor × 100 + patch: 514 for 0.5.14. Each release adds the English one; a
  language without its own shows that.
- `images/icon.png`, which `go run ./tools/phoneicons` draws, and the
  screenshots, `images/phoneScreenshots/1.png` to `9.png`, PNG or JPEG:
  F-Droid takes no WebP.

A README in another language comes with a listing in it. F-Droid cuts what is
too long and skips a file it doesn't know, without a word, so
`go run ./tools/storelisting` checks all this, and so does CI.

MixMusic's own F-Droid repository, [fzn0x/fdroid](https://github.com/fzn0x/fdroid),
shows this listing, from the newest release's tag, with the APKs for every
chip of the last three releases. It looks for a new release every hour, so
the release workflow does nothing for it;
`gh workflow run publish.yml -R fzn0x/fdroid` has it look at once. The
READMEs, the docs and [its page](https://mixmusic.functionx.dev/fdroid/) give
its address, and `docs/fdroid.png` holds it as a code: `go run ./tools/fdroid`
prints the one and draws the other, and its test keeps them alike.

GitHub Pages holds its files, at `https://fzn0x.github.io/fdroid/repo`, and
[site/worker.mjs](site/worker.mjs) passes them on at
`https://mixmusic.functionx.dev/fdroid/repo`, the address to give. F-Droid
follows no redirects, and a listener's app may know only one of the two, so
both have to work for good: neither `fzn0x.github.io` nor that repository gets
a domain of its own.

### Signing and Homebrew

The workflow signs and notarizes the macOS app, signs the Windows apps and
installers, makes the Android APKs, signed with MixMusic's upload key, and
updates the Homebrew cask, each once its secrets are in the repository;
without them it says so in a notice and skips that part, but
`DISCORD_APP_ID`, without which a tag's release stops: the apps go out
unsigned, as before, and the release has no APK, which the debug key must
never sign. The macOS certificate signs alone, with a
certificate of our own, or with the notary key, with a Developer ID; any
other part of the macOS secrets stops the build. `mygo build` signs,
before it makes the update archives, so that updates install the signed
app too: see the comments of [mygo.config.ts](mygo.config.ts) and of the
workflow.

| Secret | What it holds |
|---|---|
| `MACOS_CERTIFICATE` | the certificate that signs the macOS app and its private key, as a `.p12`, in base64: a Developer ID Application certificate, or one of our own, self-signed |
| `MACOS_CERTIFICATE_PASSWORD` | the password of the `.p12` |
| `APPLE_API_KEY` | an App Store Connect API key, the `AuthKey_<key ID>.p8` file as it is, which notarizes, with a Developer ID only |
| `APPLE_API_KEY_ID`, `APPLE_API_ISSUER` | its key ID and its issuer ID |
| `WINDOWS_CERTIFICATE` | a code signing certificate and its private key, as a `.pfx`, in base64 |
| `WINDOWS_CERTIFICATE_PASSWORD` | its password, if it has one |
| `ANDROID_KEYSTORE` | the keystore of MixMusic's upload key, whose alias is `upload`, in base64 |
| `ANDROID_KEYSTORE_PASSWORD` | the keystore's password |
| `ANDROID_KEY_PASSWORD` | the key's own password, if it has one apart from the keystore's |
| `HOMEBREW_TAP_TOKEN` | a token that can write to `fzn0x/homebrew-tap` |
| `AUR_SSH_PRIVATE_KEY` | the private SSH key of the AUR account that maintains `mixmusic-bin` |
| `DISCORD_APP_ID` | the ID of MixMusic's Discord application, which the release's and the beta's builds link in, as Discord's status names it; the release stops without it |
| `DISCORD_SDK_DEPLOY_KEY` | the private half of the read-only deploy key of `fzn0x/mixmusic-discord-sdk`, the private repository that holds Discord's Social SDK for the Android, iPhone and iPad builds |
| `REGISTRY_DEPLOY_KEY` | the private half of this repository's deploy key that may write, which the Registry workflow pushes the marketplace's list to main with |

What only the maintainer can do, once:

1. **macOS.** In the [Apple Developer Program](https://developer.apple.com/programs/),
   create a Developer ID Application certificate, and export it with its
   key from Keychain Access as a `.p12` with a password. In App Store
   Connect › Users and Access › Integrations, create a team API key with
   the Developer role. Then:

   ```sh
   base64 -i developer-id.p12 | gh secret set MACOS_CERTIFICATE
   gh secret set MACOS_CERTIFICATE_PASSWORD
   gh secret set APPLE_API_KEY < AuthKey_XXXXXXXXXX.p8
   gh secret set APPLE_API_KEY_ID
   gh secret set APPLE_API_ISSUER
   ```

   Without the Apple Developer Program, a certificate of our own signs
   instead, which costs nothing. Gatekeeper doesn't know it, so macOS
   still asks before the app's first launch, as the README tells, but the
   Keychain knows each update for the app it replaces, as it can't of an
   app signed ad hoc, and stops asking for the Spotify sign-in after
   every update. Keep the certificate: another one asks once more. Make it
   with OpenSSL 1.1 or LibreSSL, whose `.p12` macOS reads (OpenSSL 3 needs
   `-legacy`), and put it in place of the Developer ID:

   ```sh
   cat > cert.cnf <<'EOF'
   [req]
   distinguished_name = dn
   x509_extensions = ext
   prompt = no
   [dn]
   CN = MixMusic self-signed release
   [ext]
   basicConstraints = critical, CA:FALSE
   keyUsage = critical, digitalSignature
   extendedKeyUsage = critical, codeSigning
   EOF
   openssl req -x509 -newkey rsa:3072 -sha256 -days 3650 -nodes -keyout key.pem -out cert.pem -config cert.cnf
   openssl pkcs12 -export -inkey key.pem -in cert.pem -name "MixMusic self-signed release" -out signing.p12
   base64 -i signing.p12 | gh secret set MACOS_CERTIFICATE
   gh secret set MACOS_CERTIFICATE_PASSWORD
   ```
2. **Windows.** Get a code signing certificate that comes as a `.pfx`,
   then:

   ```sh
   base64 -w0 code-signing.pfx | gh secret set WINDOWS_CERTIFICATE
   gh secret set WINDOWS_CERTIFICATE_PASSWORD
   ```

   Most certificates sold today keep their key on a hardware token or in a
   signing service, and never come as a `.pfx`: those sign with MyGo's
   `windows.signCommand` instead, which takes a step of its own. SmartScreen
   may still warn about a new certificate until it has a reputation.
3. **Homebrew.** Create the public repository `fzn0x/homebrew-tap`, and a
   fine-grained personal access token for it alone with Contents: Read and
   write, then `gh secret set HOMEBREW_TAP_TOKEN`. The next release writes
   `Casks/mixmusic.rb` there, for `brew install --cask fzn0x/tap/mixmusic`.
4. **The AUR.** Make an account on the [AUR](https://aur.archlinux.org),
   and a key of its own for the workflow alone, with no passphrase. Add
   the public key to the account's SSH Public Key, then:

   ```sh
   ssh-keygen -t ed25519 -N "" -C "mixmusic release" -f aur
   gh secret set AUR_SSH_PRIVATE_KEY < aur
   ```

   The next release pushes `mixmusic-bin` there, from
   [packaging/aur](packaging/aur) with `tools/aur`, for
   `yay -S mixmusic-bin`. It installs the files of the release's `.deb`,
   and MixMusic tells it by pacman's database: it offers no download, as
   pacman updates it. Pre-releases stay off the AUR.
5. **Android.** Make MixMusic's upload key with `keytool`, which comes
   with any JDK, free, and give it a strong password when it asks:

   ```sh
   keytool -genkeypair -keystore mixmusic-upload.jks -storetype PKCS12 -alias upload -keyalg RSA -keysize 4096 -validity 10000 -dname "CN=MixMusic"
   base64 -w0 mixmusic-upload.jks | gh secret set ANDROID_KEYSTORE
   gh secret set ANDROID_KEYSTORE_PASSWORD
   ```

   A PKCS12 keystore gives the key the keystore's password, so
   `ANDROID_KEY_PASSWORD` stays unset. Keep the keystore and its password
   in two safe places, apart from the repository: every APK must be
   signed with this key, since Android installs one signed otherwise only
   after the user uninstalls MixMusic, and what it kept with it. Its
   certificate's SHA-256, which `keytool -list -v -keystore
   mixmusic-upload.jks` prints, is what Google's
   [developer verification](https://developer.android.com/developer-verification)
   asks for to register the package `app.mixmusic`. As of 2026, that
   covers apps from Google Play and the other participating stores in a
   few countries, not APKs from a release page; Google plans to widen it
   in 2027.

6. **Discord.** The status on Discord names MixMusic's Discord
   application, whose ID the source never holds (Discord's Developer
   Terms, 2(d)). Copy the **Application ID** from its General Information
   page in Discord's
   [developer portal](https://discord.com/developers/applications), then:

   ```sh
   gh secret set DISCORD_APP_ID
   ```

   `.github/scripts/discordapp.sh` links it into every build of the
   release and the beta. A release stops without it, as its apps would
   show nothing on Discord; a dry run says so in a notice and builds
   without it.

   The IPA for iPhone and iPad signs its user in to Discord as this
   application, with no server of MixMusic's to keep a secret. So on its
   OAuth2 page, turn on **Public Client**, add the redirect
   `discord-<Application ID>:/authorize/callback`, and save. Without
   them, **link Discord** ends in an error there.
7. **Discord's Social SDK.** The Android, iPhone and iPad builds read it
   from the private repository `fzn0x/mixmusic-discord-sdk`, with a deploy key that can read
   that repository alone, so their jobs' tokens never need to write here
   (#1473). It holds two packs of the SDK, made from the download in
   [The app](#the-app), each a folder `discord_social_sdk` with `include`,
   `License-Notices.txt` and the library in `lib/release`:
   `discord-sdk-android-<version>.zip` with `discord_partner_sdk.aar`, and
   `discord-sdk-ios-<version>.zip` with
   `discord_partner_sdk.xcframework`, its parts for iPhone, iPad and their
   simulator alone.
   [discord-sdk.sh](.github/scripts/discord-sdk.sh) names both and pins
   their SHA-256, for every workflow. For a newer SDK, commit its packs
   beside the old ones, change the script's version and sums, and remove
   the old zips only once main's script names the new ones. The key, in Git Bash on Windows or a terminal on
   macOS or Linux, with no passphrase:

   ```sh
   ssh-keygen -t ed25519 -N "" -C "mixmusic android builds" -f sdk
   gh repo deploy-key add sdk.pub -R fzn0x/mixmusic-discord-sdk --title "MixMusic's Android builds"
   gh secret set DISCORD_SDK_DEPLOY_KEY -R fzn0x/mixmusic < sdk
   ```

   Then delete `sdk` and `sdk.pub`. A key added without `--allow-write`
   only reads. `gh` ties the key to its own sign-in: revoking GitHub CLI's
   access removes the key, and the next build stops at the SDK step. A key
   added in the repository's Settings › Deploy keys, with write access
   unchecked, has no such tie. To replace the key, make a new one the same
   way, then remove the old one with `gh repo deploy-key list` and
   `gh repo deploy-key delete`.
8. **The marketplace's list.** MixMusic reads it from main's
   `community/registry-2.json`, which the Registry workflow writes once a
   pull request's add-ons are merged, so that a theme sent from the
   website's Make a theme page, whose pull request doesn't write it, is
   listed too ([registry-main.sh](.github/scripts/registry-main.sh)). It
   pushes to main with a deploy key that may write, which main's ruleset
   lets by without its checks: the workflow's own token can't push there,
   and its pushes would start no CI. The key, the same way as in step 7:

   ```sh
   ssh-keygen -t ed25519 -N "" -C "mixmusic registry" -f registry
   gh repo deploy-key add registry.pub -R fzn0x/mixmusic --allow-write --title "The Registry workflow"
   gh secret set REGISTRY_DEPLOY_KEY -R fzn0x/mixmusic < registry
   ```

   Then delete `registry` and `registry.pub`, and in Settings › Rules ›
   Rulesets, open main's ruleset and add **Deploy keys** to its bypass
   list, as **Always allow** (the REST API's bypass actor `DeployKey`).
   Every deploy key of this repository then pushes past main's checks:
   keep this one the only one. Without the key, while main's list is
   behind, the workflow fails before it publishes anything, and says so:
   the registry branch never holds files main's list doesn't name. Once the
   key is in, run the Registry workflow by hand (Actions › Registry › Run
   workflow) for what merged meanwhile. A pull request that changes
   `registry-2.json` itself writes it as `go run ./tools/registry` does:
   CI checks it with `-check -exact`.

The first signed release: check on a Mac and on Windows that it opens
without a warning, and that `brew install`, `brew upgrade` and
`brew uninstall` work, and on Arch that `yay -S mixmusic-bin` installs a
MixMusic whose Settings › About says "AUR package", and on an Android
phone that the APK installs, and later that the next release's installs
over it. Then take "(coming soon)" out of the README's AUR row. Then take "not notarized yet" and "not signed yet"
out of the README's first launch, docs/troubleshooting.md and the
website, its FAQ in site/data/faq.toml too. The
release notes and the cask's caveats leave them out by themselves.

## Beta builds

To let listeners try a change before it ships, on Android, iPhone, iPad,
Windows, macOS or Linux, start the Beta workflow by hand, with the branch, tag or commit to build:

```
gh workflow run beta.yml -f ref=<branch, tag or commit>
```

With `-f dry_run=true` it builds the beta and publishes nothing: its files
are the run's artifacts.

[beta.yml](.github/workflows/beta.yml) builds the phone APKs as the release
does, in [android-apks.yml](.github/workflows/android-apks.yml), signed with
the same upload key (`ANDROID_KEYSTORE` and
`ANDROID_KEYSTORE_PASSWORD`, see [Signing and Homebrew](#signing-and-homebrew)),
so a beta installs over the app and keeps its data, and with MixMusic's
Discord application (`DISCORD_APP_ID`) and Discord's Social SDK, which the
job clones from a private repository with a read-only key
(`DISCORD_SDK_DEPLOY_KEY`). Its token only reads, since the build runs
others' packages. Only the APKs built with the SDK leave that job: no
artifact or cache holds the SDK itself. The IPA for iPhone and iPad comes
the same way from [ios-ipa.yml](.github/workflows/ios-ipa.yml), unsigned
as the release's is.

The apps for Windows, macOS and Linux come from
[desktop-apps.yml](.github/workflows/desktop-apps.yml), which release.yml
builds with too, so a test build is signed and packed as a release is. It
gets no `MYGO_UPDATER_PRIVATE_KEY`, the key of the update files that
installed copies take: only the release passes it, and
[test-files.sh](.github/scripts/test-files.sh) stops a test build that has
update files. The `.deb` and the `.rpm` carry the version as
`0.5.15~beta.<UTC minute>`, which dpkg and rpm order before 0.5.15: the
script checks that too.

The workflow publishes a GitHub
pre-release tagged `beta-<date>-<short commit>`, never marked Latest, with
the downloads, SHA256SUMS and notes that name the ref, the commit and the pull
requests since the latest release. The tag doesn't start the release
workflow (which wants `v*`), and MixMusic's updater reads only
`releases/latest`, which GitHub never answers with a pre-release, so no
installed app is offered a beta. The newest five betas stay, and older ones
and their tags are deleted.

Testers download the newest one at https://mixmusic.functionx.dev/beta
([site/templates/beta.html](site/templates/beta.html)), which reads GitHub's
releases API in the browser, or from the pre-releases on GitHub. A beta's
APKs carry the next release's version as a beta's,
`0.5.15-beta.<UTC minute>` after 0.5.14
([test-version.sh](.github/scripts/test-version.sh)), so their versionCode
is the next release's: it installs over the beta, and the latest release
doesn't. The next is the latest release's patch plus one, or what a run
names with `-f next=0.6.0`, which holds for the betas and nightlies after
it until that release ships: a lower one wouldn't install over what
testers have. The page and the notes say how to go back: on Android,
uninstall, then install the release; on a computer, install the release
over it.

### The nightly

[nightly.yml](.github/workflows/nightly.yml) builds main's phone APKs, its
IPA and its apps for computers the
same way, with android-apks.yml, ios-ipa.yml and desktop-apps.yml, every day at 19:37 UTC, and publishes them
as one pre-release tagged `nightly`, never marked Latest. A scheduled run
builds nothing when main hasn't moved since the nightly's commit. Its files
keep their names (`mixmusic-nightly-android-arm64-v8a.apk` and the others,
`SHA256SUMS`), so `releases/download/nightly/<name>` always gives the
newest. The release stays published while its files are replaced: the new
ones go up under other names, then each takes its old one's place, so the
links keep answering, and nobody who watches the releases hears of it each
night. The commit a nightly holds is the one its notes' `Commit:` line
names; its tag is made with the first nightly and never moves, since a tag
that moved would stop `git pull --tags` in every clone that has it, so the
release's source code archives are the first nightly's. A run never
publishes a commit older than the one the nightly holds. The APKs carry
the next release's version as a nightly's, `0.5.15-nightly.<UTC minute>`, which the notes name, so the updater offers the
next release to a nightly listener as to anyone else. The /beta page shows
the nightly above the newest beta, with a badge that has Obtainium follow
it: `go run ./tools/obtainium` prints the badge's link. Obtainium takes the
nightly's version from its title, and reads the newest 100 releases alone,
pre-releases among them: the nightly keeps the date of the first one, so
Obtainium stops seeing it once 100 others are newer. Start one by hand on
main with `gh workflow run nightly.yml`; a run by hand always builds. A failed
nightly isn't rerun, as the other publishing workflows aren't: the
published one stays, and the next day's run builds again. The nightly
replaces its files in place, so it needs the repository's releases to stay
mutable: with immutable releases turned on, it fails.

## The website

The [website](site/templates/index.html) and the docs' pages are built with
[Zola](https://www.getzola.org) from `site/` and `docs/` (see
[site/zola.toml](site/zola.toml)), and go out to two places whenever what
they're built from changes on main:

- [pages.yml](.github/workflows/pages.yml) publishes them to GitHub Pages,
  at https://fzn0x.github.io/mixmusic/.
- [cloudflare.yml](.github/workflows/cloudflare.yml) builds them again with
  `--base-url https://mixmusic.functionx.dev` and deploys them to that
  domain as the Worker of [site/wrangler.jsonc](site/wrangler.jsonc), which
  serves the built files, and the F-Droid repository's
  ([site/worker.mjs](site/worker.mjs)). It needs two secrets in the repository: a
  Cloudflare API token as `CLOUDFLARE_API_TOKEN`, made from the "Edit
  Cloudflare Workers" template with the functionx.dev zone in it, and the
  account's ID as `CLOUDFLARE_ACCOUNT_ID`. Pull requests that change the
  site check the Worker without deploying it, and keep the built site as
  their `site-cloudflare` artifact.

Before Zola, [tools/sitethemes](tools/sitethemes) makes the pages of the
[Themes page](https://mixmusic.functionx.dev/themes/): one for each theme of
`builtin/themes` and `community/themes`, read as MixMusic reads them, so that a
theme it refuses fails the build, and `site/data/themes.json`, each theme's look,
which the [Make a theme](https://mixmusic.functionx.dev/make-a-theme/) page starts
from. Each is dated by the commit that added its
`theme.json`, from git's history. The workflows check out one commit, so they
clone main's history beside it, without its files' contents, and name it with
`-history`. A change to a theme, or to the theme reader in `internal/addons`,
deploys the site too. To build the site yourself:
`go run ./tools/sitedocs && go run ./tools/sitethemes && zola --root site build`.

After Zola, [tools/sitefinish](tools/sitefinish) finishes the site:

- **The landing page in each language** of the README's translations, at
  `/hi/`, `/zh-cn/`, `/id/`, `/ur/` (right to left), `/pt-br/`, `/bn/`,
  `/ru/`, `/am/` and `/ha/`. It replaces each piece of the English page with its
  translation from `site/i18n/<language>.json`, keyed by its English.
  [site/i18n/strings.json](site/i18n/strings.json) lists every piece, with
  where it is. The working copies of the player, on the laptop and on the
  phone in front of it, and the made-up queue keep their English
  (`translate="no"`). The docs
  stay in English.
- **The Themes pages in each language**, at `/<language>/themes/` and
  `/<language>/themes/<id>/`, the same way. A theme's own words, its name,
  description, author, tags and licence, stay as its author wrote them
  (`translate="no" lang="en"`). Within a piece, such an element reads as a
  placeholder, `{kept_a}`, so one translation serves every theme: a
  translation keeps each, alone in its element as the English has it, and
  may move it where its grammar puts it.
- **The alternates search engines read**: each translated page's `hreflang`
  links, canonical address and Open Graph locale, the language menus, and
  the sitemap.
- **`llms.txt` and `llms-full.txt`**, for AI agents: what MixMusic is, and
  every page of the docs.

After changing the words of the landing page or the Themes pages, build the
site with its themes' pages (`go run ./tools/sitethemes` before Zola), run
`go run ./tools/sitefinish -extract` to update strings.json, and translate
what changed in each language's file (`go test ./tools/sitefinish` checks
that each translation keeps its piece's tags and placeholders). A piece
without a translation shows in English, and the build says how many each
language lacks.

## The Flatpak

[packaging/flatpak](packaging/flatpak) packs the app of the Linux build
into a Flatpak, `io.github.fzn0x.mixmusic`, on the GNOME runtime, with the
the layer shell's library (`gtk4-layer-shell`) and Node.js
from the SDK's extension, for x64 and Arm64: the manifest takes the
Linux archive of the architecture it builds for. CI builds both on every
pull request, each on a runner of its architecture, installs them and
starts MixMusic in them; its `flatpak-amd64` and `flatpak-arm64`
artifacts are the bundles. To build it on Linux, with
[Flatpak](https://flatpak.org/setup/) and
`flatpak install flathub org.flatpak.Builder`, on x64 (on Arm64, the
same with `arm64` for `amd64`):

```sh
bun run build -- -platform linux/amd64
mkdir -p packaging/flatpak/dist
cp build/linux-amd64/mixmusic-*-linux-amd64.tar.gz packaging/flatpak/dist/mixmusic-linux-amd64.tar.gz
go run ./tools/metainfo -o packaging/flatpak/dist/io.github.fzn0x.mixmusic.metainfo.xml
flatpak run org.flatpak.Builder --user --install --install-deps-from=flathub --force-clean \
  build/flatpak packaging/flatpak/io.github.fzn0x.mixmusic.yml
flatpak run io.github.fzn0x.mixmusic
```

`flatpak run --log-session-bus io.github.fzn0x.mixmusic` shows what the
sandbox refuses on the session bus. GNOME runtimes get about a year of
support: the manifest's `runtime-version`, the `gnome-<version>` image of
ci.yml and release.yml, and the Node.js extension's branch move together;
the image must be published for both architectures, as Flathub's are.

## Translations of the interface

Every word of the interface is a message of
[locales/en.json](locales/en.json), which the app says through package
`locales`, generated of the catalogs as `locales/catalog_gen.go`. A pull
request that adds or changes a text adds or changes its English message
alone, and runs `mygo generate`; translators fill in the other
languages. A message a language lacks shows in English:
`go run ./tools/translations` lists them, for the languages of
`locales/more` too, and the release workflow says
them in its warnings. Keys start with their feature, as `accountSettingsSignOut`, and
stay in sorted order. A sentence is one message, with named placeholders
for what goes in it, as `Couldn't invite collaborators to {title}: {error}`,
and a count is a plural, as `{count, plural, one {# song} other {# songs}}`,
so that a translation can order its words. Logs, the failure details
**Copy** puts on the clipboard, requests to the services and the tool
descriptions for AI assistants stay in English.

CI checks the catalogs: a message that doesn't parse, a placeholder or
plural case unlike the English, a key nothing says, keys out of order, or
a stale `catalog_gen.go`. `go test -run TestPseudoLocale ./client` shows the pages
in MyGo's pseudo-language, `en-XA`, and fails on English written in the
code or a sentence joined from pieces; with `MIXMUSIC_RENDER=<folder>` it
saves each page, a third longer, to look for cut words.

## Adding or fixing a language

MixMusic's languages are translated by a machine first, then fixed by the
people who speak them.

- **One file.** A language is one file, named after its BCP 47 tag in its
  canonical form, as `hi.json`, `pt-BR.json` or `zh-Hant.json`: in
  `locales/` for the languages the Windows installer can be in, as
  `locales/de.json`, and in `locales/more/` for the others, as
  `locales/more/hi.json`. A new language starts in `locales/more/`, which
  MixMusic adds as it starts: the Language setting lists it, named in
  itself, and the computer's language picks it. Adding one changes no other
  file, so pull requests that each add a language merge in any order.
  [locales/more/README.md](locales/more/README.md) shows a file,
  and tells how a language moves to `locales/` itself, for the Windows
  installer to be in it.
- **Its messages.** `"@@locale"` comes first, then the keys of en.json it
  translates, in en.json's order. Each keeps English's placeholders, as
  `{title}`, and select cases, and has its language's plural cases, as
  `one`, `few`, `many` and `other` in Russian, with English's exact ones, as
  `=0`. The descriptions in en.json say where a message shows. A message
  the file lacks shows in English.
- **MyGo's words.** The words of the controls and menus, as Copy, Undo and
  Next month, are MyGo's: a language gives them as `mygo.<key>` messages,
  with the keys of MyGo's catalog, `internal/l10n/en.json` in the MyGo
  module that go.mod names. Japanese and Chinese take MyGo's own
  translations, `locales/<tag>/<tag>.json` in that module.
- **Translated by a machine.** A machine's translation says
  `"@@x-machine-translated": true` after `@@locale`, and Settings › About
  then says, in the language, that a machine translated it, with a link
  here. A speaker who has read the whole file and fixed what was wrong
  removes the line, in the pull request of the fixes.
- **Your name.** `"@@x-translators": ["Ada", "Grace"]`, after the lines
  above, names the people who translated the language or fixed it, as
  they want to be named; Settings › About shows them in the language. Add
  yours in the pull request of your translation or fixes.
- **Check it.** `bash .github/scripts/catalogs.sh` runs MyGo's checks of
  each catalog, and `go test ./locales` MixMusic's: the name, `@@locale`,
  messages that parse, keys en.json has, in order, the placeholders and
  the cases. `mygo dev -lang <tag>` runs the app in the language.
- **The pull request.** One that adds or fixes a translation changes its
  file alone, with no entry in changelog.d. CI then checks the catalogs and
  runs the tests of the packages that read them, on Linux alone, rather
  than every check and build; main's CI runs everything after the merge.

## Translations of the README

[README.hi.md](README.hi.md) (Hindi), [README.zh-CN.md](README.zh-CN.md)
(Simplified Chinese), [README.id.md](README.id.md) (Indonesian),
[README.ur.md](README.ur.md) (Urdu), [README.pt-BR.md](README.pt-BR.md)
(Brazilian Portuguese), [README.bn.md](README.bn.md) (Bengali),
[README.ru.md](README.ru.md) (Russian), [README.am.md](README.am.md)
(Amharic) and [README.ha.md](README.ha.md) (Hausa) translate [README.md](README.md), which stays the one that's
current. A pull request
that changes the README needn't change them: say in it which sections
changed, so that a translator can follow. Corrections and new languages are
welcome, as `README.<language code>.md` with a link in each README's
language line, and [a store listing](#the-store-listing) in the language.

## Flathub

[packaging/flathub](packaging/flathub) builds MixMusic from source as
Flathub builds apps, without the network, and the
[flathub workflow](.github/workflows/flathub.yml) builds it the way
Flathub's builder does, with Flathub's linter, when what it's built from
changes, and weekly. After a change of `go.mod` or `go.sum`, run
`go run ./tools/flathub`, which writes `packaging/flathub/go-modules.json`
again; the workflow fails until it's current. Its
[README](packaging/flathub/README.md) tells what the build needs, why it
asks for each permission, and how MixMusic is submitted to Flathub and
kept up to date there. Flathub builds without the repository's secrets,
so its copy has no Discord application of MixMusic's: Discord shows what
plays once the user pastes the ID of their own.

## Reports

Open an [issue](https://github.com/fzn0x/mixmusic/issues) with what you did,
what happened, and what you expected, with your system and MixMusic's
version (Settings › About). If something keeps you from using MixMusic with
a screen reader, a keyboard, large text or less motion, use the
[Accessibility barrier](https://github.com/fzn0x/mixmusic/issues/new?template=accessibility.yml)
form, which asks for no screenshot. For security problems, see
[SECURITY.md](SECURITY.md) instead.

## Conduct

Everyone taking part follows the [code of conduct](CODE_OF_CONDUCT.md).
