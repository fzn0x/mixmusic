- Settings › Desktop › Network › DNS over HTTPS looks up the names
  MixMusic connects to through Cloudflare, Google, Quad9, AdGuard's
  resolver that filters nothing, or one of your own, where a network
  blocks YouTube or Spotify by DNS. It covers every request, keeps each
  answer for its time to live, and applies from the next connection. A
  resolver that fails fails the request, naming it, with no fallback to
  the system's DNS; yt-dlp and web pages keep the system's DNS (#661).
