- Pause or lower the music while another app plays sound on macOS 14.2
  and later and on Linux with PulseAudio or PipeWire too: there an app
  counts while it holds a sound stream open, however quiet, as telling
  how loud it plays would mean recording it, so nothing is recorded and
  macOS asks for no permission. MixMusic's own sound, macOS's services,
  Linux's event sounds and the Spotify app while Spotify Connect plays on
  it never count (#671).
