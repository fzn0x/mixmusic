- Track rows and the player bar now show a muted cached mark when a
  track's chosen version is kept in the offline cache, distinct from
  downloads even while Merge with downloads is on. Without downloads,
  track and episode lists reserve the mark's column only when any row of
  the list is cached, so rows stay aligned as the list scrolls without
  adding a blank column to uncached lists (#1363).
