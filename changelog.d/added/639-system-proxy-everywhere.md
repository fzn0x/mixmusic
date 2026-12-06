- On macOS and Linux, MixMusic connects through the proxy set in the
  system's settings, as on Windows: the proxies and setup script of
  System Settings › Network on macOS, GNOME's or KDE's proxy settings on
  Linux. A change applies within 5 seconds, and yt-dlp and updates go the
  same way. `ALL_PROXY` and `NO_PROXY` now hand the choice to the
  environment too, as `HTTPS_PROXY` and `HTTP_PROXY` do (#639).
