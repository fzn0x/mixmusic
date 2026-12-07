- A cast device plays the next track without a gap: a Google Cast device,
  or an FCast receiver of version 4, holds the track that plays and up to
  99 after it in a queue of its own, which follows MixMusic's queue a
  moment after it changes, and MixMusic follows the device as it goes on
  by itself, without loading the track again. A DLNA renderer gets the
  next track ahead as it changes too. A device that turns its queue down
  plays one track at a time, as before (#553).
