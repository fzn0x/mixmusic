- Exclusive mode on Android plays to a USB DAC bit-perfect through
  MixMusic's own driver where Android itself can't, as before Android 14
  or on a phone with no bit-perfect format for the DAC: Android asks you
  to allow MixMusic to use the DAC each time it's plugged in, and
  MixMusic plays through Android's mixer until you do. It plays DACs of
  USB Audio Class 2 and 1, as many cheap USB-C dongles and headsets are,
  asynchronous, adaptive or synchronous, in 16, 24 or 32-bit samples at
  the track's own rate where the DAC takes it, at MixMusic's volume
  times the media volume, so the volume buttons work. A DAC with a
  volume of its own plays both itself, bit-perfect at any volume, never
  louder than MixMusic found it, and gets its level back after. On one
  without, Track info says "bit-perfect at full volume" with both at
  full. Unplugged, the music pauses; a call or another app's music has
  MixMusic let the DAC go at once, and so does the screen going off, or
  leaving or swiping MixMusic away, while paused. MixMusic checks that
  Android takes the DAC back, and says to plug it in again where it
  didn't; after a crash, the next start gives it back. Where the driver
  fails to play to a DAC, it tries again a few times, then Track info
  says why, until the DAC is plugged in again. A DAC it can't play at
  all, as one that tells its rate only through what it records, plays
  through Android's mixer, and Android doesn't ask for it again until
  MixMusic restarts, or Exclusive mode is turned off and on (#1209).
