- Exclusive mode on Android plays to a USB DAC bit-perfect through
  MixMusic's own driver where Android itself can't, as before Android 14
  or on a phone with no bit-perfect format for the DAC: Android asks you
  to allow MixMusic to use the DAC each time it's plugged in, and
  MixMusic plays through Android's mixer until you do. It plays DACs of
  USB Audio Class 2 at high speed, asynchronous or adaptive, in 16, 24
  or 32-bit samples at the track's own rate where the DAC takes it, at
  MixMusic's volume: Track info names the USB Audio Class and says
  "bit-perfect at full volume". Unplugged, the music goes on on the
  phone; where the driver can't play to a DAC, Track info says why
  (#1209).
