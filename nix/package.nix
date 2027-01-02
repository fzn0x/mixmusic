# MixMusic for Linux, built from source: the desktop app, at the version of
# package.json, which flake.nix passes on. MyGo needs no C toolchain: it
# draws the windows on the GPU, and loads GTK 4, WebKitGTK 6.0, Vulkan, the
# keyring and the sound libraries as it runs, which the wrapper finds for
# it. The tray goes over D-Bus.
{
  lib,
  buildGoModule,
  go_1_27,
  wrapGAppsHook4,
  copyDesktopItems,
  makeDesktopItem,
  gtk4,
  glib,
  glib-networking,
  gsettings-desktop-schemas,
  cairo,
  pango,
  at-spi2-core,
  gdk-pixbuf,
  libepoxy,
  webkitgtk_6_0,
  libsoup_3,
  gtk4-layer-shell,
  vulkan-loader,
  libsecret,
  libpulseaudio,
  alsa-lib,
  version,
}:

let
  # What MixMusic loads as it runs, by these libraries' names.
  runtimeLibraries = [
    gtk4
    glib
    cairo
    pango
    at-spi2-core
    gdk-pixbuf
    libepoxy
    webkitgtk_6_0
    libsoup_3
    gtk4-layer-shell
    vulkan-loader
    libsecret
    libpulseaudio
    alsa-lib
  ];
in
(buildGoModule.override { go = go_1_27; }) {
  pname = "mixmusic";
  inherit version;

  src = lib.cleanSource ../.;
  # The hash of the Go modules go.sum names: a change of go.sum changes it,
  # and `nix build` then tells the new one. proxyVendor hashes the module
  # cache `go mod download` fills rather than the vendor folder, which holds
  # only the packages imported, so a new import of a module MixMusic already
  # uses leaves it as it is (#839).
  proxyVendor = true;
  vendorHash = "sha256-2X/XWcsvwALtRDa1wN44416V60wyvxnsr9aENqc4zJw=";

  subPackages = [ "client" ];
  env.CGO_ENABLED = "0";
  ldflags = [
    "-s"
    "-w"
  ];
  # CI runs the tests; some of them need the network or a sound card.
  doCheck = false;

  nativeBuildInputs = [
    wrapGAppsHook4
    copyDesktopItems
  ];
  # For the wrapper: GSettings' schemas, and TLS for WebKitGTK's sign-in.
  buildInputs = runtimeLibraries ++ [
    glib-networking
    gsettings-desktop-schemas
  ];

  preFixup = ''
    gappsWrapperArgs+=(--prefix LD_LIBRARY_PATH : "${lib.makeLibraryPath runtimeLibraries}")
  '';

  # Go names the program after its folder.
  postInstall = ''
    mv $out/bin/client $out/bin/mixmusic
    install -Dm644 brand/icon.png $out/share/pixmaps/mixmusic.png
  '';

  desktopItems = [
    (makeDesktopItem {
      name = "mixmusic";
      desktopName = "MixMusic";
      comment = "Spotify, YouTube Music, your own music and radio in one player";
      exec = "mixmusic %U";
      icon = "mixmusic";
      categories = [
        "AudioVideo"
        "Audio"
        "Player"
      ];
      # The music files mygo.config.ts's fileAssociations open (#645),
      # which the Open with of file managers offers MixMusic for, and the
      # links of its scheme.
      mimeTypes = [
        "audio/mpeg"
        "audio/flac"
        "audio/x-ape"
        "audio/ogg"
        "audio/mp4"
        "audio/3gpp"
        "audio/aac"
        "audio/vnd.wave"
        "audio/aiff"
        "audio/webm"
        "audio/matroska"
        "x-scheme-handler/mixmusic"
      ];
    })
  ];

  meta = {
    description = "Spotify, YouTube Music, your own music and radio in one player";
    longDescription = ''
      MixMusic plays Spotify, YouTube Music, your own files, your music
      server (Navidrome, another Subsonic server or Jellyfin), podcasts and
      internet radio from one search, one queue and one library. YouTube
      Music needs no account.

      It has lyrics lit word by word, with translations, a choice of audio
      quality, a 10-band equalizer, crossfade and Automix, downloads,
      casting to Chromecast, DLNA and FCast devices, rooms to listen with
      friends, five layouts, 15 themes, high contrast, and community themes
      and plugins. Every page works by keyboard, and names what it shows for
      screen readers.
    '';
    homepage = "https://github.com/fzn0x/mixmusic";
    license = with lib.licenses; [
      mit
      gpl3Only
    ];
    mainProgram = "mixmusic";
    platforms = lib.platforms.linux;
  };
}
