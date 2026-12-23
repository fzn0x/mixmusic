- When YouTube refuses to send a track's audio again after a new address,
  MixMusic finds it another way, through yt-dlp's full run, rather than
  the same way, which YouTube kept refusing, so the queue no longer stops
  after three such tracks in a row. The message asks you to update yt-dlp
  only while a newer one is out; with the newest, it says to try again in
  a while. The log tells which way found each refused stream (#1520).
