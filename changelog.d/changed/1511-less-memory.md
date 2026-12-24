- MixMusic holds less memory: on Windows, about 58 MB in Task Manager
  while a song plays, where it held about 100, and about 42 MB on Home.
  Once all of a song came, it plays from its download or the cache's
  copy on this computer rather than from memory, covers scale down
  without a new buffer each time, and Go collects what's no longer used
  sooner (#1511).
