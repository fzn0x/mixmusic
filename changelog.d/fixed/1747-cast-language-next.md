- With an Audio language set, a DLNA renderer that goes on to the next song
  plays on. A song with no track in the language, or with one of a region
  of it, no longer starts over (#1747).
- A DLNA renderer that couldn't fetch the next song gets it again, or the
  song after it plays. It stayed silent, and MixMusic showed the song
  playing (#1747).
