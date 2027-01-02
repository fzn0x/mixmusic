import { defineConfig } from "mygo-cli";
import pkg from "./package.json" with { type: "json" };

// The music files the file manager offers MixMusic to open, in its Open
// with (#645): every kind the library takes, but .mp4, which mostly holds
// video. Each has its registered MIME type, which Linux tells files by: a
// type of the x- tree MyGo would define as MixMusic's own. WebM's and
// AIFF's have none registered (#555): audio/webm and audio/aiff are the
// names outside the x- tree that systems know them by. Monkey's Audio has
// none outside it: Linux knows it as audio/x-ape, by the same extension
// MyGo defines it with again (#1929). The tests keep
// them those of the library (openwith_test.go).
const musicFiles = [
  { ext: ["mp3"], name: "MP3 audio", mimeType: "audio/mpeg" },
  { ext: ["flac"], name: "FLAC audio", mimeType: "audio/flac" },
  { ext: ["ape"], name: "Monkey's Audio", mimeType: "audio/x-ape" },
  { ext: ["ogg", "oga", "opus"], name: "Ogg audio", mimeType: "audio/ogg" },
  { ext: ["m4a", "m4b"], name: "MPEG-4 audio", mimeType: "audio/mp4" },
  { ext: ["3gp", "3ga"], name: "3GPP audio", mimeType: "audio/3gpp" },
  { ext: ["aac"], name: "AAC audio", mimeType: "audio/aac" },
  { ext: ["wav", "wave"], name: "WAV audio", mimeType: "audio/vnd.wave" },
  { ext: ["aif", "aiff", "aifc"], name: "AIFF audio", mimeType: "audio/aiff" },
  { ext: ["webm", "weba"], name: "WebM audio", mimeType: "audio/webm" },
  { ext: ["mka"], name: "Matroska audio", mimeType: "audio/matroska" },
];

// The Discord application an iPhone's or an iPad's build shows the status
// as (#1151): DISCORD_APP_ID as it's built, the ID of the builder's own
// application, with Discord's Social SDK (MIXMUSIC_DISCORD_SDK). Linking
// the user's account, Discord's page of the application sends them back
// through the URL scheme discord-<ID>, from the Discord app, or from a
// sheet of Discord's site; discordphone's Swift reads the ID from that
// scheme. A build without it links no account, and shows no Discord rows.
// A value that is no ID, a number of 15 to 22 digits, stops the build, as
// .github/scripts/discordapp.sh does.
const discordApp = (process.env.DISCORD_APP_ID ?? "").replace(/\s/g, "");
if (discordApp !== "" && !/^[0-9]{15,22}$/.test(discordApp)) {
  throw new Error("DISCORD_APP_ID is no Discord application ID, a number of 15 to 22 digits.");
}

const config = defineConfig({
  name: "MixMusic",
  // The slug names the update archives, the Windows installer and the disk
  // image, which desktop-apps.yml and .github/scripts/package.sh look for
  // by name. It is MyGo's default for "MixMusic": pinned so it can't move.
  slug: "mixmusic",
  identifier: "app.mixmusic.desktop",
  version: pkg.version,
  copyright: "© 2026 MixMusic contributors",
  // The icon that `mygo build` makes each platform's icons of. It isn't
  // in resources/, MyGo's place for it by default: `mygo build` ships every
  // file there beside the app, which reads none as it runs (#303). iPhones
  // and iPads round an icon's corners themselves and show its clear margin
  // white, so .github/scripts/build.sh gives them one without: MyGo has no
  // icon of iOS's own to set.
  icon: process.env.MIXMUSIC_IOS_ICON === "1" ? "brand/ios-icon.png" : "brand/icon.png",
  // The app's Go package.
  main: "./client",
  // MyGo draws the windows itself, in Go (client/): the only pages are that of MixMusic's own Spotify device, public/spotify.html, and that
  // of the picture of music videos, public/video.html with video.js, which
  // `mygo build` embeds as they are. They call Go without a generated
  // client, so `mygo dev` writes it out of the way.
  frontendDist: "public",
  bindings: ".mygo/bindings.ts",
  i18n: { dir: "locales", source: "en" },
  out: "build",
  urlSchemes: ["mixmusic"],
  // MixMusic opens them as a player, and takes over the default player of
  // none: Windows lists it under the types' OpenWithProgids, and Linux's
  // desktop entry among the apps that open them, and macOS, as the
  // infoPlist below says.
  fileAssociations: musicFiles.map((f) => ({ ...f, role: "Viewer" as const })),
  // Apps update themselves from the releases of the repository, signed with
  // the key whose public half is here (the secret one is the
  // MYGO_UPDATER_PRIVATE_KEY secret of the release workflow).
  updates: {
    publicKey: "y/g7m+MircfXqdGupUFNygznyyR/Y41D1YAOYw41ISU=",
    github: "fzn0x/mixmusic",
  },
  // The release workflow signs with the certificate of its secrets, which
  // it puts in a keychain of its own: `mygo build` signs the app with the
  // hardened runtime and a timestamp, and, with a Developer ID and the App
  // Store Connect key, has Apple notarize the disk image and staples the
  // ticket to both. A certificate of our own, self-signed, only signs.
  // MixMusic's one entitlement is the microphone's, audio-input, without
  // which the hardened runtime gives it no microphone: Identify a song
  // hears the room through it, only during a take the user starts (#638).
  // It needs no other: it isn't sandboxed, uses no camera, sends no Apple
  // events and loads only the system's frameworks; its plugins run in
  // sobek, which makes no machine code, and its web pages in WebKit's own
  // processes. Without the secrets, as on a contributor's Mac, the app is
  // signed ad hoc.
  macos: {
    signingIdentity: process.env.MACOS_SIGNING_IDENTITY || undefined,
    // The plist of that entitlement alone.
    entitlements: "packaging/macos/entitlements.plist",
    notarize: process.env.NOTARY_KEYCHAIN
      ? { keychainProfile: "mixmusic-notary", keychain: process.env.NOTARY_KEYCHAIN }
      : undefined,
    // macOS asks the user before MixMusic finds cast devices, or MixMusic
    // on other computers (remote control), on the network, and plays on
    // them or controls them, with this reason. macOS hides the services
    // NSBonjourServices doesn't name: FCast receivers announce theirs as
    // _fcast._tcp.
    infoPlist: {
      NSLocalNetworkUsageDescription: "MixMusic finds the speakers and TVs on your network, such as Chromecasts, Nest speakers, DLNA renderers and FCast receivers, to play on them, and MixMusic on your other computers, to control it.",
      // And before the visualizer first hears Spotify in MixMusic, which
      // WebKit's own process plays: through a tap of that process, which
      // macOS counts as recording what other apps play; or before a take
      // of Identify a song first hears this computer, through a global
      // tap.
      NSAudioCaptureUsageDescription: "MixMusic hears the Spotify tracks it plays, for its visualizer, the moving cover and the plugins' analyser, and never records or sends them. Only when you start Identify a song, it hears what this computer plays, and sends up to 12 seconds of it to AudD or ACRCloud, the service of your key, to name the song.",
      // And before a take of Identify a song first hears the room through
      // the microphone (#638), as macOS asks once for each app.
      NSMicrophoneUsageDescription: "Only when you start Identify a song from the microphone, MixMusic hears the room through it, and sends up to 12 seconds of the sound to AudD or ACRCloud, the service of your key, to name the song. It never records otherwise.",
      NSBonjourServices: ["_googlecast._tcp", "_mixmusic._tcp", "_fcast._tcp"],
      // The music files, in place of those MyGo writes of
      // fileAssociations, whose rank is Default: a rank of Alternate
      // offers MixMusic in Open With, and keeps the system's player the
      // one that opens them.
      CFBundleDocumentTypes: musicFiles.map((f) => ({
        CFBundleTypeName: f.name,
        CFBundleTypeRole: "Viewer",
        LSHandlerRank: "Alternate",
        CFBundleTypeExtensions: f.ext,
        CFBundleTypeMIMETypes: [f.mimeType],
      })),
    },
  },
  // The workflow's code signing certificate, whose password is
  // MYGO_WINDOWS_CERTIFICATE_PASSWORD: osslsigncode signs the app, the
  // installer and its uninstaller with it, timestamped. Unsigned without it.
  windows: {
    certificate: process.env.WINDOWS_CERTIFICATE_FILE || undefined,
  },
  linux: {
    comment: "Spotify, YouTube Music, your own music and radio in one player",
    categories: ["AudioVideo", "Audio", "Player"],
    command: "mixmusic",
    // MixMusic plays through PulseAudio, which PipeWire serves too, or
    // ALSA, and keeps sign-ins in the keyring libsecret. GTK 4.14 and
    // WebKitGTK 6.0, which MyGo depends on, show the window and Google's
    // sign-in to YouTube Music. The tray icon needs no library: MyGo
    // serves it on D-Bus.
    // MyGo asks for GTK 4.6 alone, with which screen readers get nothing.
    depends: ["libgtk-4-1 (>= 4.14)", "libpulse0 | libasound2 | libasound2t64", "libsecret-1-0"],
  },
  // iPhone and iPad (docs/architecture/phones.md). Each key that phones'
  // tasks need is here from the start, so that those changes keep out of
  // this file.
  ios: {
    // `bash .github/scripts/build.sh ios/arm64` makes the release's IPA
    // (#1463), with no signature and no provisioning profile: AltStore,
    // SideStore or Sideloadly signs it with the user's own Apple ID as it
    // installs it.
    // `bun run dev -- -platform ios -device` signs its own build still.
    distribution: "unsigned",
    // The mini player opens in a window of the system's own on iPad,
    // beside MixMusic's and other apps' (#913, WindowOptions.OwnScene).
    multipleWindows: true,
    // Music goes on with the screen locked and in other apps.
    backgroundModes: ["audio"],
    // Both ways on iPhones, MyGo's default: iOS never turns to one left out
    // here, and the lyrics stage turns on its side (#916) where phones
    // otherwise stay upright (#895, with mygo.SetOrientations). iPads turn
    // every way.
    orientations: ["portrait", "landscape"],
    // While MixMusic starts: its rings on the black of its icon's tile,
    // which tools/phoneicons draws from brand/icon.png (#908).
    launchScreen: { background: "#000000", image: "brand/launch.png" },
    infoPlist: {
      // MixMusic on a phone controls MixMusic on a computer, and plays on
      // the Chromecasts and FCast receivers (#1303), which it finds on the
      // network: iOS asks first, with this reason. It hides the services
      // NSBonjourServices doesn't name, as macOS does.
      NSLocalNetworkUsageDescription: "MixMusic finds the Chromecasts, Nest speakers and FCast receivers on your network, to play on them, and MixMusic on your computers, to control it.",
      NSBonjourServices: ["_googlecast._tcp", "_mixmusic._tcp", "_fcast._tcp"],
      // The pages of web views reach those over plain HTTP.
      NSAppTransportSecurity: { NSAllowsLocalNetworking: true },
      // Identify a song hears the phone's microphone (#1305), as iOS asks
      // once, with this reason.
      NSMicrophoneUsageDescription: "Only when you start Identify a song, MixMusic hears the room through the microphone, and sends up to 12 seconds of the sound to AudD or ACRCloud, the service of your key, to name the song. It never records otherwise.",
      // MixMusic's folder in the Files app, where the songs it plays from
      // the phone go, opened in place.
      UIFileSharingEnabled: true,
      LSSupportsOpeningDocumentsInPlace: true,
    },
  },
  // Android phones and tablets. MyGo declares INTERNET, the network's
  // state and notifications (POST_NOTIFICATIONS) itself.
  android: {
    // The package Android knows MixMusic by: an APK installs over one of
    // the same package and key alone.
    identifier: "app.mixmusic",
    // The launchers' icon, which they mask and move: the rings, which
    // tools/phoneicons draws from brand/icon.png, on the black of its tile;
    // and the same black while MixMusic starts (#908).
    adaptiveIcon: { foreground: "brand/android-foreground.png", background: "#000000" },
    splash: "#000000",
    // The release workflow signs the APK with MixMusic's upload key, the
    // keystore of its ANDROID_KEYSTORE secret, whose passwords are
    // MYGO_ANDROID_KEYSTORE_PASSWORD and MYGO_ANDROID_KEY_PASSWORD
    // (CONTRIBUTING.md). Each release must: Android installs an update
    // signed otherwise only after the user uninstalls the app. Without
    // it, as in CI and on a contributor's computer, the debug key signs.
    keystore: process.env.ANDROID_KEYSTORE_FILE || undefined,
    keyAlias: "upload",
    // The release's APK of every chip stores its native libraries
    // compressed (#1078): it holds three chips' libraries, about 70 MB
    // each, so it's a third of the size to download, and the installer
    // extracts its own chip's alone. Each chip's APK keeps its library
    // uncompressed, which Android loads straight from the APK.
    extractNativeLibs: process.env.MIXMUSIC_ANDROID_COMPRESSED_LIBS === "1",
    permissions: [
      // Music goes on in the background, in a media playback service.
      "FOREGROUND_SERVICE",
      "FOREGROUND_SERVICE_MEDIA_PLAYBACK",
      "WAKE_LOCK",
      // The songs on the phone (#902): READ_MEDIA_AUDIO from Android 13,
      // READ_EXTERNAL_STORAGE on 8 to 12, which later ones ignore.
      "READ_MEDIA_AUDIO",
      "READ_EXTERNAL_STORAGE",
      // Finding MixMusic on computers, and cast speakers and TVs, with
      // multicast DNS and SSDP.
      "CHANGE_WIFI_MULTICAST_STATE",
      // Exclusive mode on a USB DAC, bit-perfect (#1198): Android 14's
      // setPreferredMixerAttributes needs it, which Android grants without
      // asking.
      "MODIFY_AUDIO_SETTINGS",
      // Identify a song hears the microphone (#1305), asked for when first
      // used, and only while a take runs.
      "RECORD_AUDIO",
    ],
  },
});

// With a Discord application, an iPhone's build opens its scheme beside
// MixMusic's own, in place of the list MyGo writes of urlSchemes, and asks
// iOS to let it find the Discord app, by its scheme discord, which the SDK
// opens Discord's page in where it's installed.
if (discordApp !== "") {
  config.ios = {
    ...config.ios,
    infoPlist: {
      ...config.ios?.infoPlist,
      CFBundleURLTypes: [
        { CFBundleURLName: config.identifier, CFBundleURLSchemes: config.urlSchemes },
        { CFBundleURLName: `${config.identifier}.discord`, CFBundleURLSchemes: [`discord-${discordApp}`] },
      ],
      LSApplicationQueriesSchemes: ["discord"],
    },
  };
}

export default config;
