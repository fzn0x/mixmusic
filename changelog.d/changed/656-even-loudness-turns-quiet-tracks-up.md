- Even loudness turns quiet tracks up too, by 6 dB at most, where it
  only turned loud ones down: at the default level of -14 LKFS, a
  recording at -22 LKFS now plays at -16 LKFS. Quiet tracks get louder
  after the update, on purpose; Track info says how far a track is
  turned up, and a higher Loudness level turns more tracks up (#656).
- A peak limiter after the equalizer, the effects and Volume levelling,
  and before the volume, holds every sample just under full scale, so a
  track turned up, an equalizer boost or two loud songs overlapping
  never clip. It reacts at once and lets go over 80 ms, delays nothing,
  and leaves a track that needs nothing as it is. So a crossfade no
  longer turns both songs down halfway: two unrelated songs keep their
  full loudness through it (#656).
