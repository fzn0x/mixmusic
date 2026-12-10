- Crossfade runs from 0 to 30 seconds in steps of half a second, where
  it ran to 12 whole seconds: "Tracks overlap by 2.5 seconds." In
  settings.json, `crossfade` keeps the whole seconds and the new
  `crossfadeExact` the exact value, so an older MixMusic still reads the
  file (#655).
