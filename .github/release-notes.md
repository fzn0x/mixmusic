## Install

| System | Download |
| --- | --- |
| **Windows** 10 and 11 | [Installer](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-windows-amd64-setup.exe), or [for Arm](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-windows-arm64-setup.exe). Without installing: [portable zip](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-windows-amd64-portable.zip), or [for Arm](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-windows-arm64-portable.zip) |
| **macOS** 13 and later | [Disk image](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-macos13-universal.dmg), Apple silicon and Intel |
| **Debian** 13 and **Ubuntu** 24.04, and later | [`.deb`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-gtk4-amd64.deb), or [for Arm64](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-gtk4-arm64.deb) |
| **Fedora** 40 and **openSUSE**, and later | [`.rpm`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-gtk4-amd64.rpm), or [for Arm64](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-gtk4-arm64.rpm) |
| **Any Linux** with GTK 4.14 and WebKitGTK 6.0 or later | [AppImage](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-gtk4-amd64.AppImage), or [for Arm64](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-gtk4-arm64.AppImage): make it executable and open it |
| **Flatpak**, x64 | [`.flatpak`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-amd64.flatpak), then `flatpak install ./mixmusic-{version}-linux-amd64.flatpak` |
| **Flatpak**, Arm64 | [`.flatpak`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-arm64.flatpak), then `flatpak install ./mixmusic-{version}-linux-arm64.flatpak` |
| **Android** 8 and later | [For every phone](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android.apk), or smaller: [arm64-v8a](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-arm64-v8a.apk) for nearly every phone, [armeabi-v7a](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-armeabi-v7a.apk) for older ones, [x86_64](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-x86_64.apk) for Chromebooks |
| **Android TV** | [For every TV](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-tv.apk), or smaller: [armeabi-v7a](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-tv-armeabi-v7a.apk) for most boxes and sticks, [arm64-v8a](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-tv-arm64-v8a.apk), [x86_64](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-tv-x86_64.apk) |
| **iPhone and iPad**, iOS 17 and later | [IPA](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-ios.ipa), which AltStore Classic, SideStore or Sideloadly installs with your own Apple ID, a free one too: [how to](https://mixmusic.functionx.dev/docs/getting-started/#install). AltStore Classic and SideStore also update it, from the source `https://github.com/{repo}/releases/latest/download/mixmusic-altstore.json` |

Already using MixMusic? It offers this version in Settings › About. MixMusic 0.5.14 and earlier on macOS and Linux can't install it from there: download it here once, and later versions update as before. Any Linux also takes `mixmusic-{version}-linux-gtk4-<arch>.tar.gz` with [`install.sh`](https://github.com/{repo}/releases/download/{tag}/install.sh).

**First launch on macOS.** The app isn't notarized yet: open it once from System Settings › Privacy & Security › Open Anyway.

**First launch on Windows.** The installer isn't signed yet: if SmartScreen warns, choose More info › Run anyway.

**Playing music.** YouTube Music needs no account. Spotify plays with your own Spotify account, free or Premium: the [Spotify guide](https://mixmusic.functionx.dev/docs/spotify/) tells how.

## Links

- [Website](https://mixmusic.functionx.dev) and [docs](https://mixmusic.functionx.dev/docs/)
- [Privacy](https://mixmusic.functionx.dev/docs/data-and-privacy/): what MixMusic keeps and what it sends
- [Troubleshooting](https://mixmusic.functionx.dev/docs/troubleshooting/) and [report a problem](https://github.com/{repo}/issues/new/choose)
- [Every change in this version](https://github.com/{repo}/blob/{tag}/CHANGELOG.md)
- Verify your download with `SHA256SUMS`

## Build

Every file here was built by GitHub Actions, in [run {run}](https://github.com/{repo}/actions/runs/{run}) from commit `{commit}`.
