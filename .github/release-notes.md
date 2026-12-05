### Get it

| System | Download |
| --- | --- |
| **macOS** 12 and later, Apple silicon and Intel | [`mixmusic-{version}-macos-universal.dmg`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-macos-universal.dmg) |
| **Windows** 10 and 11, x64 | [`mixmusic-{version}-windows-amd64-setup.exe`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-windows-amd64-setup.exe) |
| **Windows** 11 on Arm | [`mixmusic-{version}-windows-arm64-setup.exe`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-windows-arm64-setup.exe) |
| **Windows**, without installing | [`mixmusic-{version}-windows-amd64-portable.zip`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-windows-amd64-portable.zip), or [`-arm64-portable.zip`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-windows-arm64-portable.zip) on Arm |
| **Debian, Ubuntu**, x64 | [`mixmusic-{version}-linux-amd64.deb`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-amd64.deb) |
| **Debian, Ubuntu**, Arm64 | [`mixmusic-{version}-linux-arm64.deb`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-arm64.deb) |
| **Fedora, openSUSE**, x64 | [`mixmusic-{version}-linux-amd64.rpm`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-amd64.rpm) |
| **Fedora, openSUSE**, Arm64 | [`mixmusic-{version}-linux-arm64.rpm`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-arm64.rpm) |
| **Any Linux**, one file | [`mixmusic-{version}-linux-amd64.AppImage`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-amd64.AppImage), or [`-arm64.AppImage`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-arm64.AppImage) on Arm64: make it executable and open it |
| **Any Linux**, sandboxed, x64 | [`mixmusic-{version}-linux-amd64.flatpak`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-amd64.flatpak): `flatpak install ./mixmusic-{version}-linux-amd64.flatpak`, which fetches the GNOME runtime from Flathub the first time |
| **Any Linux**, sandboxed, Arm64 | [`mixmusic-{version}-linux-arm64.flatpak`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-arm64.flatpak): `flatpak install ./mixmusic-{version}-linux-arm64.flatpak`, which fetches the GNOME runtime from Flathub the first time |
| **Android** 8 and later, phones and tablets | [`mixmusic-{version}-android.apk`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android.apk), for every chip, or the smaller one of your phone's chip: [`-arm64-v8a.apk`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-arm64-v8a.apk), nearly every phone since 2017, [`-armeabi-v7a.apk`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-armeabi-v7a.apk), older and low-cost ones, or [`-x86_64.apk`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-x86_64.apk), Chromebooks. Open it on the phone, and let the browser install apps when Android asks; the next one installs over it |
| **Android TV and Google TV** | [`mixmusic-{version}-android-tv.apk`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-tv.apk), for every chip, or the smaller one of your TV's chip: [`-armeabi-v7a.apk`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-tv-armeabi-v7a.apk), most TV boxes and sticks, [`-arm64-v8a.apk`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-tv-arm64-v8a.apk), or [`-x86_64.apk`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-android-tv-x86_64.apk). Install it with a file manager that installs apps, then MixMusic is on the TV's home screen; the next one installs over it |
| **iPhone and iPad**, iOS and iPadOS 17 and later | No download yet: [build it on a Mac](https://github.com/{repo}/blob/{tag}/README.md#phones-and-tablets), with a free Apple ID |
| **Any Linux**, x64 or Arm64 | `mixmusic-{version}-linux-<arch>.tar.gz` and [`install.sh`](https://github.com/{repo}/releases/download/{tag}/install.sh) side by side, then `sh install.sh` |

**First launch on macOS.** The app is not notarized yet: open it once from System Settings › Privacy & Security › Open Anyway, or run `xattr -dr com.apple.quarantine /Applications/MixMusic.app`.

**First launch on Windows.** The installer is not signed yet: if SmartScreen warns, choose More info › Run anyway.

**Playing music.** YouTube Music plays without anything else, apart from a few tracks, such as those made for children, which need yt-dlp: MixMusic installs it for you from Settings › Playback. Spotify needs only your Spotify account, free or Premium: MixMusic signs in with your web session, and Spotify tracks play from their recording on YouTube Music. To play Spotify's own audio, the [setup guide](https://github.com/{repo}/blob/{tag}/docs/spotify.md) walks through an app of your own. The [README](https://github.com/{repo}/blob/{tag}/README.md#install) lists what each system needs.

Verify downloads with `SHA256SUMS`.
